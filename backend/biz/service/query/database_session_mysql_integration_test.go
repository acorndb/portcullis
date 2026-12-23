//go:build integration

package query

import (
	"context"
	"testing"
	"time"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	query "github.com/acorndb/portcullis/backend/internal/models/query"
	"github.com/acorndb/portcullis/backend/internal/testenv"
	"github.com/acorndb/portcullis/backend/internal/testkit"
)

const databaseSessionMySQLDDL = `
create table if not exists t_databases (
    id bigint not null auto_increment,
    name varchar(128) not null,
    engine varchar(16) not null,
    compatibility_mode varchar(16) not null,
    deployment_kind varchar(16) not null default 'native',
    host varchar(255) not null,
    port int not null,
    database_name varchar(255) null,
    version_constraint varchar(128) null,
    enabled tinyint(1) not null default 1,
    test_purpose varchar(16) not null default 'review',
    identity_fingerprint char(64) null,
    metadata json null,
    version bigint not null default 1,
    created_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_databases_name (name),
    key idx_t_databases_created_by (created_by_user_id),
    constraint chk_t_databases_engine
        check (engine in ('mysql', 'postgresql', 'tidb', 'oceanbase', 'polardb')),
    constraint chk_t_databases_mode check (compatibility_mode in ('mysql', 'postgresql')),
    constraint chk_t_databases_kind check (deployment_kind in ('native', 'cloud')),
    constraint chk_t_databases_port check (port between 1 and 65535),
    constraint chk_t_databases_purpose
        check (test_purpose in ('review', 'query', 'execution'))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const querySessionsMySQLDDL = `
create table if not exists t_query_sessions (
    id bigint not null auto_increment,
    user_id_snapshot bigint not null,
    username_snapshot varchar(255) not null,
    flow_id_snapshot char(36) null,
    database_id bigint null,
    flow_name_snapshot varchar(255) not null,
    grant_id char(36) null,
    approval_required_snapshot tinyint(1) not null,
    state varchar(16) not null,
    version bigint not null default 1,
    created_at datetime(6) not null,
    last_seen_at datetime(6) not null,
    closed_at datetime(6) null,
    close_reason varchar(255) null,
    primary key (id),
    key idx_t_query_sessions_active_user (user_id_snapshot, last_seen_at desc),
    key idx_t_query_sessions_active_database (user_id_snapshot, database_id, last_seen_at desc),
    constraint chk_t_query_sessions_state check (state in (
        'active', 'closed', 'revoked', 'expired', 'user_deleted'
    )),
    constraint chk_t_query_sessions_version check (version >= 1),
    constraint chk_t_query_sessions_grant_mode check (
        (approval_required_snapshot = 1 and grant_id is not null)
        or (approval_required_snapshot = 0 and grant_id is null)
    ),
    constraint chk_t_query_sessions_close_pair check (
        (state = 'active' and closed_at is null and close_reason is null)
        or (state <> 'active' and closed_at is not null and close_reason is not null)
    ),
    constraint chk_t_query_sessions_scope check (
        (database_id is null and flow_id_snapshot is not null)
        or (database_id is not null and flow_id_snapshot is null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const querySessionCapabilitiesMySQLDDL = `
create table if not exists t_query_session_capabilities (
    session_id bigint not null,
    datasource_id bigint not null,
    datasource_name_snapshot varchar(255) not null,
    datasource_identity_fingerprint char(64) not null,
    state varchar(24) not null,
    can_query tinyint(1) not null,
    can_export tinyint(1) not null,
    primary key (session_id, datasource_id),
    constraint chk_t_query_session_capabilities_state check (state in (
        'active', 'datasource_unavailable', 'identity_changed'
    )),
    constraint chk_t_query_session_capabilities_fingerprint
        check (datasource_identity_fingerprint regexp '^[0-9a-f]{64}$'),
    constraint chk_t_query_session_capabilities_query check (can_query = 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const queryExecutionsMySQLDDL = `
create table if not exists t_query_executions (
    id bigint not null auto_increment,
    session_id bigint not null,
    user_id_snapshot bigint not null,
    datasource_id bigint not null,
    query_payload_ciphertext longblob not null,
    query_payload_nonce varbinary(64) not null,
    query_payload_key_id varchar(128) not null,
    query_payload_algorithm varchar(32) not null,
    sql_hmac char(64) not null,
    fingerprint_hmac char(64) not null,
    state varchar(16) not null,
    timeout_ms int not null,
    elapsed_ms int null,
    streamed_row_count bigint not null default 0,
    business_err_code int null,
    failure_name varchar(255) null,
    created_at datetime(6) not null,
    finished_at datetime(6) null,
    primary key (id),
    key idx_t_query_executions_session (session_id, created_at desc, id desc),
    key idx_t_query_executions_running (state, id),
    constraint chk_t_query_executions_state check (state in (
        'running', 'succeeded', 'failed', 'cancelled', 'timed_out', 'result_unknown'
    )),
    constraint chk_t_query_executions_algorithm
        check (query_payload_algorithm = 'aes-256-gcm'),
    constraint chk_t_query_executions_hmac
        check (sql_hmac regexp '^[0-9a-f]{64}$' and fingerprint_hmac regexp '^[0-9a-f]{64}$'),
    constraint chk_t_query_executions_timeout check (timeout_ms between 1 and 300000),
    constraint chk_t_query_executions_elapsed check (elapsed_ms is null or elapsed_ms >= 0),
    constraint chk_t_query_executions_rows check (streamed_row_count >= 0),
    constraint chk_t_query_executions_code
        check (business_err_code is null or business_err_code between 1000 and 9999),
    constraint chk_t_query_executions_time_consistency check (
        (state = 'running' and finished_at is null and elapsed_ms is null)
        or (state <> 'running' and finished_at is not null and elapsed_ms is not null)
    ),
    constraint chk_t_query_executions_failure_fields check (
        (state = 'succeeded' and business_err_code is null and failure_name is null)
        or (state in ('failed', 'cancelled', 'timed_out', 'result_unknown')
            and business_err_code is not null and failure_name is not null)
        or (state = 'running' and business_err_code is null and failure_name is null)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const queryCursorsMySQLDDL = `
create table if not exists t_query_cursors (
    id bigint not null auto_increment,
    execution_id bigint not null,
    cursor_token_hash char(64) not null,
    owner_instance_id varchar(128) not null,
    fence_token bigint not null default 1,
    purpose varchar(16) not null,
    cursor_state_ciphertext longblob not null,
    cursor_state_nonce varbinary(64) not null,
    cursor_state_key_id varchar(128) not null,
    cursor_state_algorithm varchar(32) not null,
    next_page_number bigint not null,
    created_at datetime(6) not null,
    expires_at datetime(6) not null,
    absolute_expires_at datetime(6) not null,
    consumed_at datetime(6) null,
    primary key (id),
    unique key uk_t_query_cursors_token (cursor_token_hash),
    key idx_t_query_cursors_expiry (expires_at),
    key idx_t_query_cursors_owner (owner_instance_id, consumed_at, expires_at),
    constraint chk_t_query_cursors_purpose check (purpose in ('display', 'export')),
    constraint chk_t_query_cursors_algorithm
        check (cursor_state_algorithm = 'aes-256-gcm'),
    constraint chk_t_query_cursors_fence check (fence_token >= 1),
    constraint chk_t_query_cursors_page check (next_page_number >= 1),
    constraint chk_t_query_cursors_owner_length
        check (length(owner_instance_id) between 1 and 128),
    constraint chk_t_query_cursors_token_hash
        check (cursor_token_hash regexp '^[0-9a-f]{64}$'),
    constraint chk_t_query_cursors_expiry_window check (
        expires_at > created_at
        and expires_at <= absolute_expires_at
        and absolute_expires_at = date_add(created_at, interval 6 hour)
    )
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const eventStoreMySQLDDL = `
create table if not exists t_audit_events (
    id bigint not null auto_increment,
    event_type varchar(128) not null,
    actor_kind varchar(16) not null,
    actor_id bigint null,
    actor_username_snapshot varchar(255) null,
    resource_type varchar(128) not null,
    resource_id bigint null,
    action varchar(128) not null,
    outcome varchar(16) not null,
    request_id char(36) null,
    source_ip varchar(64) null,
    user_agent varchar(512) null,
    metadata json not null,
    occurred_at datetime(6) not null,
    expires_at datetime(6) not null,
    primary key (id),
    key idx_t_audit_events_time (occurred_at desc, id desc),
    key idx_t_audit_events_expiry (expires_at),
    key idx_t_audit_events_resource (resource_type, resource_id, occurred_at desc),
    constraint chk_t_audit_events_actor_kind
        check (actor_kind in ('user', 'system', 'worker', 'cli')),
    constraint chk_t_audit_events_outcome
        check (outcome in ('succeeded', 'denied', 'failed')),
    constraint chk_t_audit_events_retention
        check (expires_at = date_add(occurred_at, interval 90 day))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const domainEventsMySQLDDL = `
create table if not exists t_domain_events (
    id bigint not null auto_increment,
    event_type varchar(128) not null,
    envelope_type varchar(128) not null default 'unknown',
    subject varchar(255) not null,
    sequence bigint not null,
    correlation_id char(36) not null,
    causation_id char(36) null,
    actor json not null,
    event_data json not null,
    state varchar(32) null,
    target_user_ids json null,
    notify_admins tinyint(1) not null default 0,
    occurred_at datetime(6) not null,
    primary key (id),
    unique key uk_t_domain_events_subject_sequence (subject, sequence),
    key idx_t_domain_events_subject (subject, sequence),
    constraint chk_t_domain_events_sequence check (sequence >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const outboxEventsMySQLDDL = `
create table if not exists t_outbox_events (
    id bigint not null auto_increment,
    -- Source domain event nullable because some writes (settings) publish an
    -- outbox row without a domain event.
    domain_event_id bigint null,
    event_type varchar(128) not null,
    subject varchar(255) not null,
    payload json not null,
    occurred_at datetime(6) not null,
    available_at datetime(6) not null,
    published_at datetime(6) null,
    delivery_attempts int not null default 0,
    last_failure_name varchar(255) null,
    lease_owner varchar(128) null,
    lease_expires_at datetime(6) null,
    primary key (id),
    key idx_t_outbox_events_domain_event (domain_event_id),
    key idx_t_outbox_events_ready (available_at, id),
    constraint chk_t_outbox_events_attempts check (delivery_attempts >= 0),
    constraint chk_t_outbox_events_lease
        check ((lease_owner is null) = (lease_expires_at is null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

type alwaysMember struct{}

func (alwaysMember) CanQueryDatabase(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type stubDirectory struct{}

func (stubDirectory) UserExists(context.Context, int64) (bool, error) { return true, nil }
func (stubDirectory) IsBuiltinAdmin(context.Context, int64) (bool, error) {
	return false, nil
}

func TestDatabaseSessionMySQLRoundTrip(t *testing.T) {
	db := testenv.OpenTestMySQL(t,
		databaseSessionMySQLDDL, querySessionsMySQLDDL, querySessionCapabilitiesMySQLDDL,
		queryExecutionsMySQLDDL, queryCursorsMySQLDDL,
		eventStoreMySQLDDL, domainEventsMySQLDDL, outboxEventsMySQLDDL,
	)
	t.Cleanup(func() {
		for _, table := range []string{
			"t_query_sessions", "t_query_session_capabilities", "t_query_executions",
			"t_query_cursors", "t_databases", "audit_events", "domain_events", "outbox_events",
		} {
			db.Exec("delete from " + table)
		}
	})
	recorder, err := auditlog.NewRecorder(db)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewServices(query.NewRepository(db), testkit.NewCrypter(t), recorder)
	if err != nil {
		t.Fatal(err)
	}
	svc.MetadataDB = query.NewRepository(db)
	svc.DatabaseMembers = alwaysMember{}
	svc.UserDirectory = stubDirectory{}
	svc.instance = "test-instance"
	now := time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)
	svc.nowFunc = func() time.Time { return now }
	ctx := context.Background()

	const (
		userID   = int64(1)
		database = int64(2)
		fp       = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	)
	if err := db.Exec(`
		insert into t_databases (id, name, engine, compatibility_mode, deployment_kind, host, port,
		    database_name, version_constraint, enabled, test_purpose, identity_fingerprint, metadata,
		    version, created_by_user_id, created_at, updated_at)
		values (?, 'demo', 'mysql', 'mysql', 'native', '127.0.0.1', 3306, 'demo', '8.0', 1,
		    'query', ?, '{}', 1, ?, ?, ?)`,
		database, fp, userID, now, now).Error; err != nil {
		t.Fatalf("seed database: %v", err)
	}

	actor := Actor{UserID: userID, Username: "alice"}
	session, err := svc.EnsureDatabaseSession(ctx, DatabaseSessionInput{
		Actor: actor, DatabaseID: database, CanExport: true,
	})
	if err != nil {
		t.Fatalf("ensure session: %v", err)
	}
	if session.ID == 0 || len(session.Capabilities) != 1 || session.Capabilities[0].DatabaseID != database {
		t.Fatalf("unexpected session: %+v", session)
	}
	again, err := svc.EnsureDatabaseSession(ctx, DatabaseSessionInput{
		Actor: actor, DatabaseID: database, CanExport: true,
	})
	if err != nil || again.ID != session.ID {
		t.Fatalf("expected session reuse, got %+v err=%v", again, err)
	}

	// A succeeded execution with a sealed SQL payload is projected into history.
	env, err := svc.Crypter.SealColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "query_executions", PrimaryKey: int64(901), Column: "query_payload",
	}, []byte("select 1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`
		insert into t_query_executions (id, session_id, user_id_snapshot, datasource_id,
		    query_payload_ciphertext, query_payload_nonce, query_payload_key_id, query_payload_algorithm,
		    sql_hmac, fingerprint_hmac, state, timeout_ms, elapsed_ms, streamed_row_count, created_at, finished_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'succeeded', 30000, 5, 1, ?, ?)`,
		901, session.ID, userID, database,
		env.Ciphertext, env.Nonce, env.KeyID, env.Algorithm,
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		now.Add(-time.Minute), now.Add(-time.Minute)).Error; err != nil {
		t.Fatalf("seed execution: %v", err)
	}
	history, next, err := svc.ListDatabaseExecutions(ctx, actor, database, 10, "")
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 || next != nil || history[0].SQL != "select 1" || history[0].State != "succeeded" {
		t.Fatalf("unexpected history: %+v next=%v", history, next)
	}

	// Cancelling a running execution rewrites state/elapsed with MySQL syntax.
	if err := db.Exec(`
		insert into t_query_executions (id, session_id, user_id_snapshot, datasource_id,
		    query_payload_ciphertext, query_payload_nonce, query_payload_key_id, query_payload_algorithm,
		    sql_hmac, fingerprint_hmac, state, timeout_ms, streamed_row_count, created_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'running', 30000, 0, ?)`,
		902, session.ID, userID, database,
		env.Ciphertext, env.Nonce, env.KeyID, env.Algorithm,
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		now.Add(-2*time.Second)).Error; err != nil {
		t.Fatalf("seed running execution: %v", err)
	}
	state, err := svc.CancelExecution(ctx, actor, database, 902)
	if err != nil || state != "cancelled" {
		t.Fatalf("cancel: state=%q err=%v", state, err)
	}
	var cancelled query.QueryExecutionModel
	if err := db.Where("id = ?", 902).First(&cancelled).Error; err != nil {
		t.Fatalf("reload cancelled: %v", err)
	}
	if cancelled.State != "cancelled" || cancelled.ElapsedMS == nil || *cancelled.ElapsedMS != 2000 {
		t.Fatalf("unexpected cancelled row: state=%s elapsed=%v", cancelled.State, cancelled.ElapsedMS)
	}
}
