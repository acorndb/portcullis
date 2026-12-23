//go:build integration

package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/testenv"

	"github.com/acorndb/portcullis/backend/biz/service/identity"
	identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"
)

const identityMySQLDDL = `
create table if not exists t_users (
    id bigint not null auto_increment,
    username varchar(64) not null,
    password_hash text null,
    display_name varchar(255) not null,
    email varchar(320) null,
    is_builtin_admin tinyint(1) not null default 0,
    role varchar(16) not null default 'user',
    version bigint not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    -- Generated flag: MySQL has no partial unique index, so the single builtin
    -- administrator is enforced by a unique key that ignores ordinary rows.
    builtin_admin_flag tinyint(1) generated always as (
        case when is_builtin_admin then 1 else null end
    ) stored,
    primary key (id),
    unique key uk_t_users_username (username),
    unique key uk_t_users_single_builtin_admin (builtin_admin_flag),
    constraint chk_t_users_admin_identity check (is_builtin_admin = 0 or username = 'admin'),
    constraint chk_t_users_admin_role check (is_builtin_admin = 0 or role = 'admin'),
    constraint chk_t_users_role check (role in ('user', 'admin')),
    constraint chk_t_users_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const identitySessionMySQLDDL = `
create table if not exists t_auth_sessions (
    id bigint not null auto_increment,
    user_id bigint not null,
    token_hash char(64) not null,
    csrf_hash char(64) not null,
    created_at datetime(6) not null,
    last_seen_at datetime(6) not null,
    expires_at datetime(6) not null,
    revoked_at datetime(6) null,
    revoke_reason varchar(64) null,
    primary key (id),
    unique key uk_t_auth_sessions_token_hash (token_hash),
    key idx_t_auth_sessions_active_user (user_id, expires_at),
    constraint chk_t_auth_sessions_revoke_pair check ((revoked_at is null) = (revoke_reason is null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const identitySecurityMySQLDDL = `
create table if not exists t_admin_login_security (
    user_id bigint not null,
    failed_attempts smallint not null default 0,
    locked_at datetime(6) null,
    updated_at datetime(6) not null,
    primary key (user_id),
    constraint chk_t_admin_login_security_attempts check (failed_attempts between 0 and 5),
    constraint chk_t_admin_lock_consistency check ((failed_attempts = 5) = (locked_at is not null))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const identityProviderMySQLDDL = `
create table if not exists t_identity_providers (
    id bigint not null auto_increment,
    provider_key varchar(64) not null,
    provider_kind varchar(16) not null,
    display_name varchar(64) not null,
    enabled tinyint(1) not null default 0,
    configuration json not null,
    configuration_hash char(64) not null,
    secret_ciphertext longblob null,
    secret_nonce longblob null,
    secret_key_id varchar(64) null,
    secret_algorithm varchar(32) null,
    version bigint not null default 1,
    created_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    -- Generated flag: at most one LDAP provider.
    ldap_flag tinyint(1) generated always as (
        case when provider_kind = 'ldap' then 1 else null end
    ) stored,
    primary key (id),
    unique key uk_t_identity_providers_key (provider_key),
    unique key uk_t_identity_providers_single_ldap (ldap_flag),
    constraint chk_t_identity_providers_kind check (provider_kind in ('ldap', 'oidc')),
    constraint chk_t_identity_providers_secret_algorithm check (
        secret_algorithm is null or secret_algorithm = 'aes-256-gcm'
    ),
    constraint chk_t_identity_providers_secret_envelope check (
        (secret_ciphertext is null and secret_nonce is null and secret_key_id is null and secret_algorithm is null)
        or (secret_ciphertext is not null and secret_nonce is not null and secret_key_id is not null and secret_algorithm is not null)
    ),
    constraint chk_t_identity_providers_oidc_secret check (
        provider_kind <> 'oidc' or secret_ciphertext is not null
    ),
    constraint chk_t_identity_providers_version check (version >= 1)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const identityBindingMySQLDDL = `
create table if not exists t_external_identities (
    id bigint not null auto_increment,
    user_id bigint not null,
    provider_kind varchar(16) not null,
    provider_key varchar(64) not null,
    external_subject varchar(255) not null,
    created_at datetime(6) not null,
    primary key (id),
    unique key uk_t_external_identities_subject (provider_kind, provider_key, external_subject),
    constraint chk_t_external_identities_kind check (provider_kind in ('oidc', 'ldap')),
    constraint chk_t_external_identities_not_admin check (external_subject <> 'admin')
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const identityAuditMySQLDDL = `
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

const identityDomainEventMySQLDDL = `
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

const identityOutboxMySQLDDL = `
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

// TestIdentityMySQLRoundTrip proves the identity repository writes and reads the
// t_ prefixed MySQL tables: bootstrap, built-in admin login (session + lockout
// row), session lookup, external-identity binding and the admin user list.
func TestIdentityMySQLRoundTrip(t *testing.T) {
	db := testenv.OpenTestMySQL(t,
		identityMySQLDDL, identitySessionMySQLDDL, identitySecurityMySQLDDL,
		identityProviderMySQLDDL, identityBindingMySQLDDL,
		identityAuditMySQLDDL, identityDomainEventMySQLDDL, identityOutboxMySQLDDL)
	t.Cleanup(func() {
		for _, table := range []string{
			"t_auth_sessions", "t_admin_login_security", "t_external_identities",
			"t_identity_providers", "t_users", "t_audit_events",
			"t_domain_events", "t_outbox_events",
		} {
			db.Exec("delete from " + table)
		}
	})
	recorder, err := auditlog.NewRecorder(db)
	if err != nil {
		t.Fatalf("audit recorder: %v", err)
	}
	repo := identitymodel.NewRepository(db)
	sessions, err := identity.NewSessionStore(repo, time.Hour)
	if err != nil {
		t.Fatalf("session store: %v", err)
	}
	svc, err := identity.NewService(repo, sessions, nil, recorder)
	if err != nil {
		t.Fatalf("identity service: %v", err)
	}
	ctx := context.Background()

	if err := svc.BootstrapAdmin(ctx, "correct-admin-pass-12"); err != nil {
		t.Fatalf("bootstrap admin: %v", err)
	}
	issued, err := svc.LoginLocal(ctx, "admin", "correct-admin-pass-12", identity.RequestMeta{SourceIP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}
	sess, err := sessions.Get(ctx, issued.Token)
	if err != nil {
		t.Fatalf("session lookup: %v", err)
	}
	if !sess.Identity.IsBuiltinAdmin || sess.Identity.Username != "admin" {
		t.Fatalf("unexpected session identity: %+v", sess.Identity)
	}
	external, err := svc.UpsertExternalUser(ctx, "oidc", "corp", "subject-1", "alice", "Alice", "alice@example.com", identity.RequestMeta{})
	if err != nil {
		t.Fatalf("upsert external user: %v", err)
	}
	users, _, err := svc.ListUsers(ctx, 10, "", "", "")
	if err != nil {
		t.Fatalf("list users: %v", err)
	}
	found := false
	for _, u := range users {
		if u.ID == external.ID && u.AuthProvider == "oidc" {
			found = true
		}
	}
	if !found {
		t.Fatalf("external user missing from list: %+v", users)
	}
}
