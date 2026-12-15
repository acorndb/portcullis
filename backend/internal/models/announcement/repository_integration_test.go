//go:build integration

// repository_integration_test.go exercises the MySQL announcement repository
// against a real MySQL instance. Set PORTCULLIS_TEST_MYSQL_DSN to a disposable
// test database; PORTCULLIS_REQUIRE_INTEGRATION=1 turns a missing DSN into a
// failure instead of a skip (fail-closed).
package announcement

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/internal/testenv"
)

// testSchema mirrors db/mysql/schema.sql for the announcement tables. DDL has
// no model API in gorm; Exec runs one statement per call.
var testSchema = []string{
	`create table if not exists t_announcement_revisions (
		id bigint not null auto_increment,
		revision_number bigint not null,
		title varchar(200) not null,
		category varchar(16) not null,
		pinned tinyint(1) not null default 0,
		markdown_source text not null,
		sanitized_html mediumtext not null,
		content_sha256 char(64) not null,
		sanitizer_policy_version varchar(32) not null,
		created_by_user_id_snapshot bigint not null,
		created_by_username_snapshot varchar(128) null,
		created_at datetime(6) not null,
		primary key (id),
		unique key uk_announcement_revisions_number (revision_number)
	) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`,
	`create table if not exists t_announcement_publication (
		singleton tinyint not null default 1,
		announcement_revision_id bigint not null,
		published_by_user_id_snapshot bigint not null,
		published_by_username_snapshot varchar(128) null,
		published_at datetime(6) not null,
		version bigint not null default 1,
		updated_at datetime(6) not null,
		primary key (singleton)
	) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_0900_ai_ci`,
}

func cleanupTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Where("singleton = ?", true).Delete(&publicationRecord{}).Error; err != nil {
		t.Fatalf("reset publication: %v", err)
	}
}

func seedRevision(t *testing.T, repo *Repository) *RevisionRow {
	t.Helper()
	row := &RevisionRow{
		Title:             "test " + uuid.NewString(),
		Category:          CategoryMaintenance,
		MarkdownSource:    "body",
		SanitizedHTML:     "<p>body</p>",
		ContentSHA256:     strings.Repeat("a", 64),
		SanitizerPolicy:   SanitizerPolicyVersion,
		CreatedByUserID:   1,
		CreatedByUsername: "tester",
		CreatedAt:         time.Now().UTC().Truncate(time.Microsecond),
	}
	if err := repo.CreateRevision(context.Background(), row); err != nil {
		t.Fatalf("CreateRevision: %v", err)
	}
	t.Cleanup(func() {
		_ = repo.db.Where("id = ?", row.ID).Delete(&revisionRecord{}).Error
	})
	return row
}

func TestRepositoryRevisionLifecycle(t *testing.T) {
	db := testenv.OpenTestMySQL(t, testSchema...)
	repo := NewRepository(db)
	ctx := context.Background()

	first := seedRevision(t, repo)
	second := seedRevision(t, repo)
	if second.RevisionNumber != first.RevisionNumber+1 {
		t.Fatalf("revision allocation = %d then %d, want consecutive", first.RevisionNumber, second.RevisionNumber)
	}

	got, err := repo.GetRevision(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetRevision: %v", err)
	}
	if got.Title != first.Title || got.Category != first.Category {
		t.Fatalf("GetRevision = %+v", got)
	}
	if _, err := repo.GetRevision(ctx, 999999); err != ErrNotFound {
		t.Fatalf("missing revision err = %v, want ErrNotFound", err)
	}

	rows, err := repo.ListRevisions(ctx, 2, second.RevisionNumber)
	if err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	for _, row := range rows {
		if row.RevisionNumber >= second.RevisionNumber {
			t.Fatalf("cursor not applied: %+v", row)
		}
	}
	if len(rows) == 0 || rows[0].RevisionNumber != first.RevisionNumber {
		t.Fatalf("ListRevisions = %+v, want newest below cursor first", rows)
	}
}

func TestRepositoryPublishOptimisticLock(t *testing.T) {
	db := testenv.OpenTestMySQL(t, testSchema...)
	cleanupTables(t, db)
	repo := NewRepository(db)
	ctx := context.Background()

	rev := seedRevision(t, repo)
	now := time.Now().UTC().Truncate(time.Microsecond)

	version, err := repo.Publish(ctx, rev.ID, 1, "alice", 0, now)
	if err != nil || version != 1 {
		t.Fatalf("first publish = %d, %v; want version 1", version, err)
	}
	pub, err := repo.Publication(ctx)
	if err != nil || pub.RevisionID != rev.ID || pub.PublishedByUser != "alice" {
		t.Fatalf("Publication = %+v, %v", pub, err)
	}

	version, err = repo.Publish(ctx, rev.ID, 2, "bob", 1, now.Add(time.Minute))
	if err != nil || version != 2 {
		t.Fatalf("second publish = %d, %v; want version 2", version, err)
	}
	if _, err := repo.Publish(ctx, rev.ID, 2, "bob", 1, now); err != ErrConflict {
		t.Fatalf("stale publish err = %v, want ErrConflict", err)
	}
	cleanupTables(t, db)
}

func TestRepositoryRevisionNumberAllocationUnderConcurrency(t *testing.T) {
	repo := NewRepository(testenv.OpenTestMySQL(t, testSchema...))
	ctx := context.Background()

	const workers = 4
	rows := make([]*RevisionRow, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		row := &RevisionRow{
			Title: "concurrent " + uuid.NewString(), Category: CategoryRelease,
			MarkdownSource: "body", SanitizedHTML: "<p>body</p>", ContentSHA256: strings.Repeat("b", 64),
			SanitizerPolicy: SanitizerPolicyVersion, CreatedByUserID: 1,
			CreatedByUsername: "tester", CreatedAt: time.Now().UTC().Truncate(time.Microsecond),
		}
		rows[i] = row
		wg.Add(1)
		go func(r *RevisionRow) {
			defer wg.Done()
			if err := repo.CreateRevision(ctx, r); err != nil {
				t.Errorf("concurrent CreateRevision: %v", err)
			}
		}(row)
	}
	wg.Wait()

	seen := make(map[int64]bool, workers)
	for _, row := range rows {
		if row.RevisionNumber == 0 {
			t.Fatalf("revision number not allocated for %d", row.ID)
		}
		if seen[row.RevisionNumber] {
			t.Fatalf("duplicate revision number %d", row.RevisionNumber)
		}
		seen[row.RevisionNumber] = true
	}
	for _, row := range rows {
		_ = repo.db.Where("id = ?", row.ID).Delete(&revisionRecord{}).Error
	}
}
