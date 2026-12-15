//go:build integration

// repository_integration_test.go exercises the MySQL catalog repository against
// a real MySQL instance (PORTCULLIS_TEST_MYSQL_DSN; fail-closed under
// PORTCULLIS_REQUIRE_INTEGRATION).
package catalog

import (
	"context"
	"testing"
	"time"

	"github.com/acorndb/portcullis/backend/internal/testenv"
)

// profileSchema mirrors the t_database metadata columns the owner introduced
// with the t_ prefix; the catalog integration tests only touch the profile row.
var profileSchema = []string{
	`create table if not exists t_database (
		database_id bigint not null auto_increment,
		business_level char(1) null,
		environment varchar(32) null,
		engine_version varchar(64) null,
		charset_name varchar(64) null,
		collation_name varchar(64) null,
		instance_id varchar(128) null,
		region varchar(64) null,
		idc varchar(64) null,
		deployment varchar(64) null,
		zone varchar(64) null,
		binlog_status varchar(32) null,
		sync_mode varchar(32) null,
		expires_at datetime(6) null,
		attributes json null,
		version bigint not null default 1,
		created_at datetime(6) not null,
		updated_at datetime(6) not null,
		primary key (database_id)
	) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`,
}

var testSchema = []string{
	`create table if not exists t_database_table_stats (
		database_id bigint not null,
		table_name varchar(128) not null,
		row_count bigint null,
		size_bytes bigint null,
		last_changed_at datetime(6) null,
		collected_at datetime(6) not null,
		primary key (database_id, table_name)
	) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`,
	`create table if not exists t_database_members (
		id bigint not null auto_increment,
		database_id bigint not null,
		user_id bigint not null,
		username_snapshot varchar(128) null,
		display_name_snapshot varchar(128) null,
		source varchar(16) not null,
		granted_by_user_id bigint null,
		can_query tinyint(1) not null default 1,
		created_at datetime(6) not null,
		primary key (id),
		unique key uk_t_database_members (database_id, user_id)
	) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`,
}

func ptr[T any](v T) *T { return &v }

func TestRepositoryTableStatsPage(t *testing.T) {
	db := testenv.OpenTestMySQL(t, testSchema...)
	repo := NewRepository(db)
	ctx := context.Background()
	databaseID := int64(1001)
	t.Cleanup(func() {
		_ = db.Where("database_id = ?", databaseID).Delete(&TableStatModel{}).Error
	})

	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, name := range []string{"orders", "customers", "invoices"} {
		row := TableStatModel{
			DatabaseID: databaseID, Name: name, RowCount: ptr(int64(10)),
			SizeBytes: ptr(int64(1024)), LastChangedAt: &now, CollectedAt: now,
		}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}

	first, err := repo.TableStatsPage(ctx, databaseID, 2, "")
	if err != nil {
		t.Fatalf("TableStatsPage: %v", err)
	}
	if len(first) != 2 || first[0].Name != "customers" || first[1].Name != "invoices" {
		t.Fatalf("first page = %+v, want customers,invoices ordered by name", first)
	}

	rest, err := repo.TableStatsPage(ctx, databaseID, 2, "invoices")
	if err != nil {
		t.Fatalf("second TableStatsPage: %v", err)
	}
	if len(rest) != 1 || rest[0].Name != "orders" {
		t.Fatalf("second page = %+v, want orders", rest)
	}
}

func TestRepositoryMembersOrderCreatorFirst(t *testing.T) {
	db := testenv.OpenTestMySQL(t, testSchema...)
	repo := NewRepository(db)
	ctx := context.Background()
	databaseID := int64(1001)
	t.Cleanup(func() {
		_ = db.Where("database_id = ?", databaseID).Delete(&MemberModel{}).Error
	})

	base := time.Now().UTC().Truncate(time.Microsecond)
	rows := []MemberModel{
		{DatabaseID: databaseID, UserID: 2001, Source: "admin", CanQuery: true, CreatedAt: base.Add(2 * time.Hour)},
		{DatabaseID: databaseID, UserID: 2002, Source: "creator", CanQuery: true, CreatedAt: base},
		{DatabaseID: databaseID, UserID: 2003, Source: "owner", CanQuery: true, CreatedAt: base.Add(time.Hour)},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seed member: %v", err)
		}
	}

	members, err := repo.Members(ctx, databaseID)
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	if len(members) != 3 || members[0].Source != "creator" {
		t.Fatalf("members = %+v, want the creator row first", members)
	}
	// Remaining grants keep grant-time order.
	if members[1].Source != "owner" || members[2].Source != "admin" {
		t.Fatalf("members = %+v, want owner then admin by grant time", members)
	}
}

func TestRepositoryMemberWritePath(t *testing.T) {
	db := testenv.OpenTestMySQL(t, testSchema...)
	repo := NewRepository(db)
	ctx := context.Background()
	databaseID := int64(1001)
	userID := int64(2002)
	t.Cleanup(func() {
		_ = db.Where("database_id = ?", databaseID).Delete(&MemberModel{}).Error
	})

	row := MemberModel{
		DatabaseID: databaseID, UserID: userID,
		Source: "admin", CanQuery: true, CreatedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
	if err := repo.AddMember(ctx, &row); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	got, err := repo.GetMember(ctx, databaseID, userID)
	if err != nil || got.UserID != userID || got.Source != "admin" || !got.CanQuery {
		t.Fatalf("GetMember = %+v, %v", got, err)
	}
	if err := repo.AddMember(ctx, &row); err != ErrMemberExists {
		t.Fatalf("duplicate AddMember err = %v, want ErrMemberExists", err)
	}
	if err := repo.DeleteMember(ctx, databaseID, userID); err != nil {
		t.Fatalf("DeleteMember: %v", err)
	}
	if _, err := repo.GetMember(ctx, databaseID, userID); err != ErrMemberNotFound {
		t.Fatalf("GetMember after delete err = %v, want ErrMemberNotFound", err)
	}
	if err := repo.DeleteMember(ctx, databaseID, userID); err != ErrMemberNotFound {
		t.Fatalf("second DeleteMember err = %v, want ErrMemberNotFound", err)
	}
}

func TestRepositoryProfilesByDatabaseIDs(t *testing.T) {
	db := testenv.OpenTestMySQL(t, profileSchema...)
	repo := NewRepository(db)
	ctx := context.Background()
	databaseID := int64(1001)
	t.Cleanup(func() {
		_ = db.Where("database_id = ?", databaseID).Delete(&ProfileModel{}).Error
	})

	level := "C"
	environment := "staging"
	now := time.Now().UTC().Truncate(time.Microsecond)
	row := ProfileModel{
		DatabaseID: databaseID, BusinessLevel: &level, Environment: &environment,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed profile: %v", err)
	}

	profiles, err := repo.ProfilesByDatabaseIDs(ctx, []int64{databaseID, 9999})
	if err != nil {
		t.Fatalf("ProfilesByDatabaseIDs: %v", err)
	}
	got := profiles[databaseID]
	if got == nil || got.BusinessLevel == nil || *got.BusinessLevel != "C" ||
		got.Environment == nil || *got.Environment != "staging" {
		t.Fatalf("profile = %+v", got)
	}
	if len(profiles) != 1 {
		t.Fatalf("profiles = %d, want only the seeded row", len(profiles))
	}
}
