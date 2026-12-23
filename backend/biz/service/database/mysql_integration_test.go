//go:build integration

package database

import (
	"context"
	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
	"testing"
	"time"

	"github.com/acorndb/portcullis/backend/internal/testenv"
)

const listSearchDatabasesDDL = `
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

const listSearchCredentialsDDL = `
create table if not exists t_database_credentials (
    id bigint not null auto_increment,
    database_id bigint not null,
    purpose varchar(16) not null,
    credential_ciphertext longblob not null,
    credential_nonce varbinary(64) not null,
    credential_key_id varchar(128) not null,
    credential_algorithm varchar(32) not null default 'aes-256-gcm',
    enabled tinyint(1) not null default 1,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    active_purpose varchar(16)
        generated always as (case when enabled then purpose else null end) stored,
    primary key (id),
    unique key uk_t_database_credentials_active (database_id, active_purpose)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const listSearchTLSMaterialsDDL = `
create table if not exists t_database_tls_materials (
    id bigint not null auto_increment,
    database_id bigint not null,
    purpose varchar(16) not null,
    verify_server tinyint(1) not null default 1,
    server_name varchar(255) null,
    material_ciphertext longblob null,
    material_nonce varbinary(64) null,
    material_key_id varchar(128) null,
    material_algorithm varchar(32) null,
    created_at datetime(6) not null,
    updated_at datetime(6) not null,
    primary key (id),
    unique key uk_t_database_tls (database_id, purpose)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

const listSearchWorkOrdersDDL = `
create table if not exists t_work_orders (
    id bigint not null auto_increment,
    primary_database_id bigint null,
    primary key (id)
) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`

// TestListSearchMySQL asserts the name/host search runs on the MySQL metadata
// store and stays case-insensitive through the utf8mb4_0900_ai_ci collation.
func TestListSearchMySQL(t *testing.T) {
	db := testenv.OpenTestMySQL(t,
		listSearchDatabasesDDL, listSearchCredentialsDDL,
		listSearchTLSMaterialsDDL, listSearchWorkOrdersDDL,
	)
	t.Cleanup(func() {
		for _, table := range []string{
			"t_databases", "t_database_credentials", "t_database_tls_materials", "t_work_orders",
		} {
			db.Exec("delete from " + table)
		}
	})

	now := time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC)
	for _, row := range []struct{ name, host string }{
		{"shop-db", "db1.internal"},
		{"billing", "db2.internal"},
	} {
		if err := db.Exec(`
			insert into t_databases (name, engine, compatibility_mode, deployment_kind, host, port,
			    database_name, enabled, test_purpose, version, created_by_user_id, created_at, updated_at)
			values (?, 'mysql', 'mysql', 'native', ?, 3306, ?, 1, 'review', 1, 1, ?, ?)`,
			row.name, row.host, row.name, now, now).Error; err != nil {
			t.Fatalf("seed %s: %v", row.name, err)
		}
	}

	svc := &Service{repo: databasemodel.NewRepository(db)}
	items, _, err := svc.List(context.Background(), 50, "", "SHOP", ListFilters{})
	if err != nil {
		t.Fatalf("List with search: %v", err)
	}
	if len(items) != 1 || items[0].Name != "shop-db" {
		t.Fatalf("search SHOP returned %+v, want only shop-db", items)
	}

	items, _, err = svc.List(context.Background(), 50, "", "db2.internal", ListFilters{})
	if err != nil {
		t.Fatalf("List with host search: %v", err)
	}
	if len(items) != 1 || items[0].Name != "billing" {
		t.Fatalf("host search db2.internal returned %+v, want only billing", items)
	}
}
