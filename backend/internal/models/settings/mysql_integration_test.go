//go:build integration

package settings_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	"github.com/acorndb/portcullis/backend/internal/testenv"
)

const settingsMySQLDDL = `
create table if not exists t_system_settings (
    namespace varchar(32) not null,
    schema_version int not null,
    settings json not null,
    version bigint not null default 1,
    updated_by_user_id bigint not null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (namespace)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const auditMySQLDDL = `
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
    constraint chk_t_audit_events_retention
        check (expires_at = date_add(occurred_at, interval 90 day))
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const outboxMySQLDDL = `
create table if not exists t_outbox_events (
    id bigint not null auto_increment,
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
    primary key (id)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

func TestRepositoryMySQLRoundTrip(t *testing.T) {
	db := testenv.OpenTestMySQL(t, settingsMySQLDDL, auditMySQLDDL, outboxMySQLDDL)
	t.Cleanup(func() {
		db.Exec("delete from t_system_settings")
		db.Exec("delete from t_audit_events")
		db.Exec("delete from t_outbox_events")
	})
	repo := settingsmodel.NewRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 1, 2, 3, 0, time.UTC)

	insert := func(expect, version int64, at time.Time) error {
		return repo.ReplaceTx(ctx, "query", "query",
			[]byte(`{"default_timeout_ms":1234}`), 1, "alice", expect, at,
			`{"namespace":"query","version":`+strconv.FormatInt(version, 10)+`,"changed_paths":["default_timeout_ms"],"impact_summary":{}}`,
			`{"namespace":"query"}`)
	}
	if err := insert(0, 1, now); err != nil {
		t.Fatalf("initial replace: %v", err)
	}
	row, err := repo.Load(ctx, "query")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.Namespace != "query" || row.Version != 1 {
		t.Fatalf("unexpected row: %+v", row)
	}
	if err := insert(0, 2, now.Add(time.Second)); !errors.Is(err, settingsmodel.ErrConflict) {
		t.Fatalf("expected conflict on stale version, got %v", err)
	}
	if err := insert(1, 2, now.Add(time.Second)); err != nil {
		t.Fatalf("second replace: %v", err)
	}
	row, err = repo.Load(ctx, "query")
	if err != nil || row.Version != 2 {
		t.Fatalf("after replace: row=%+v err=%v", row, err)
	}

	rows, next, err := repo.ListRevisions(ctx, "query", 10, "")
	if err != nil {
		t.Fatalf("list revisions: %v", err)
	}
	if len(rows) != 2 || next != nil {
		t.Fatalf("unexpected revisions: len=%d next=%v", len(rows), next)
	}
	if rows[0].Version != 2 || rows[1].Version != 1 {
		t.Fatalf("revisions out of order: %+v", rows)
	}
	if len(rows[0].ChangedPaths) == 0 {
		t.Fatal("changed_paths not projected")
	}

	// Timezone read hits the same MySQL table.
	if err := repo.ReplaceTx(ctx, "general", "general",
		[]byte(`{"system_timezone":"UTC"}`), 1, "alice", 0, now,
		`{"namespace":"general","version":1,"changed_paths":[],"impact_summary":{}}`,
		`{"namespace":"general"}`); err != nil {
		t.Fatalf("general replace: %v", err)
	}
	settingsmodel.Invalidate()
	if got := settingsmodel.Name(ctx, db); got != "UTC" {
		t.Fatalf("timezone = %q, want UTC", got)
	}
}
