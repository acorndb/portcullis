package announcements

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	announcementmodel "github.com/acorndb/portcullis/backend/internal/models/announcement"
)

type fakeRepo struct {
	rows      []announcementmodel.RevisionRow
	rowsLimit int
	public    *announcementmodel.PublicationRow
	published *announcementmodel.PublicationRow
	pubErr    error
	createErr error
}

func (f *fakeRepo) CreateRevision(ctx context.Context, row *announcementmodel.RevisionRow) error {
	if f.createErr != nil {
		return f.createErr
	}
	row.RevisionNumber = int64(len(f.rows) + 1)
	f.rows = append(f.rows, *row)
	return nil
}

func (f *fakeRepo) GetRevision(ctx context.Context, revisionID int64) (*announcementmodel.RevisionRow, error) {
	for i := range f.rows {
		if f.rows[i].ID == revisionID {
			return &f.rows[i], nil
		}
	}
	return nil, announcementmodel.ErrNotFound
}

func (f *fakeRepo) ListRevisions(ctx context.Context, limit int, afterRevision int64) ([]announcementmodel.RevisionRow, error) {
	f.rowsLimit = limit
	var out []announcementmodel.RevisionRow
	for i := len(f.rows) - 1; i >= 0; i-- {
		if afterRevision > 0 && f.rows[i].RevisionNumber >= afterRevision {
			continue
		}
		out = append(out, f.rows[i])
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeRepo) Publication(ctx context.Context) (*announcementmodel.PublicationRow, error) {
	if f.pubErr != nil {
		return nil, f.pubErr
	}
	if f.public == nil {
		return nil, announcementmodel.ErrNotFound
	}
	return f.public, nil
}

func (f *fakeRepo) Publish(ctx context.Context, revisionID, actorID int64, actorUsername string, expectVersion int64, now time.Time) (int64, error) {
	if f.pubErr != nil {
		return 0, f.pubErr
	}
	f.published = &announcementmodel.PublicationRow{
		RevisionID: revisionID, PublishedByID: actorID, PublishedByUser: actorUsername,
		PublishedAt: now, Version: expectVersion + 1,
	}
	return expectVersion + 1, nil
}

func fixedNow() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }

func newTestService(repo Repo) *Service {
	s := New(repo)
	s.now = fixedNow
	return s
}

func TestCreateRevisionValidation(t *testing.T) {
	base := CreateInput{Title: "t", Category: announcementmodel.CategoryMaintenance, MarkdownSource: "body"}
	cases := []struct {
		name  string
		input CreateInput
	}{
		{"empty title", func() CreateInput { in := base; in.Title = "   "; return in }()},
		{"long title", func() CreateInput { in := base; in.Title = strings.Repeat("t", maxTitleLength+1); return in }()},
		{"bad category", func() CreateInput { in := base; in.Category = "notice"; return in }()},
		{"empty markdown", func() CreateInput { in := base; in.MarkdownSource = ""; return in }()},
		{"long markdown", func() CreateInput {
			in := base
			in.MarkdownSource = strings.Repeat("x", maxMarkdownLength+1)
			return in
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestService(&fakeRepo{})
			_, err := svc.CreateRevision(context.Background(), tc.input)
			if !IsValidationError(err) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
		})
	}
}

func TestCreateRevisionSanitizesAndHashes(t *testing.T) {
	repo := &fakeRepo{}
	svc := newTestService(repo)
	view, err := svc.CreateRevision(context.Background(), CreateInput{
		Title: "  maintenance  ", Category: announcementmodel.CategoryMaintenance,
		Pinned: true, MarkdownSource: "- step `SELECT 1`", ActorID: 1, ActorUsername: "alice",
	})
	if err != nil {
		t.Fatalf("CreateRevision: %v", err)
	}
	if view.Title != "maintenance" || !view.Pinned || view.Category != announcementmodel.CategoryMaintenance {
		t.Fatalf("view = %+v", view)
	}
	if !strings.Contains(view.SanitizedHTML, "<code>SELECT 1</code>") {
		t.Fatalf("sanitized html = %q", view.SanitizedHTML)
	}
	if len(view.ContentSHA256) != 64 || view.SanitizerPolicy != announcementmodel.SanitizerPolicyVersion {
		t.Fatalf("hash/policy = %q/%q", view.ContentSHA256, view.SanitizerPolicy)
	}
	if view.RevisionNumber != 1 || view.CreatedByUsername != "alice" || !view.CreatedAt.Equal(fixedNow()) {
		t.Fatalf("view = %+v", view)
	}
}

func TestListRevisionsPaginates(t *testing.T) {
	repo := &fakeRepo{}
	svc := newTestService(repo)
	for i := 0; i < 3; i++ {
		if _, err := svc.CreateRevision(context.Background(), CreateInput{
			Title: "t", Category: announcementmodel.CategoryRelease, MarkdownSource: "body",
		}); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	items, next, err := svc.ListRevisions(context.Background(), 2, 0)
	if err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	if repo.rowsLimit != 3 {
		t.Fatalf("repo limit = %d, want limit+1 = 3", repo.rowsLimit)
	}
	if len(items) != 2 || next == nil || *next != "2" {
		t.Fatalf("page = %d items, next %v", len(items), next)
	}

	second, next, err := svc.ListRevisions(context.Background(), 2, 2)
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second) != 1 || next != nil || second[0].RevisionNumber != 1 {
		t.Fatalf("second page = %+v next %v", second, next)
	}
}

func TestListRevisionsClampsLimit(t *testing.T) {
	repo := &fakeRepo{}
	svc := newTestService(repo)
	if _, _, err := svc.ListRevisions(context.Background(), 5000, 0); err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	if repo.rowsLimit > 101 {
		t.Fatalf("limit not clamped: repo got %d", repo.rowsLimit)
	}
}

func TestCurrentUnpublished(t *testing.T) {
	svc := newTestService(&fakeRepo{})
	view, err := svc.Current(context.Background())
	if err != nil || view != nil {
		t.Fatalf("Current = %v, %v; want nil, nil", view, err)
	}
}

func TestCurrentPublished(t *testing.T) {
	repo := &fakeRepo{
		rows: []announcementmodel.RevisionRow{{ID: 1, RevisionNumber: 1, Title: "live"}},
		public: &announcementmodel.PublicationRow{
			RevisionID: 1, PublishedByUser: "admin", PublishedAt: fixedNow(), Version: 3,
		},
	}
	view, err := newTestService(repo).Current(context.Background())
	if err != nil || view == nil {
		t.Fatalf("Current = %v, %v", view, err)
	}
	if view.Revision.Title != "live" || view.Version != 3 || view.PublishedByUsername != "admin" {
		t.Fatalf("view = %+v", view)
	}
}

func TestPublishErrors(t *testing.T) {
	repo := &fakeRepo{rows: []announcementmodel.RevisionRow{{ID: 1, RevisionNumber: 1}}}
	svc := newTestService(repo)

	if _, err := svc.Publish(context.Background(), 999, 1, "alice", 1); !errors.Is(err, announcementmodel.ErrNotFound) {
		t.Fatalf("missing revision err = %v, want ErrNotFound", err)
	}

	repo.pubErr = announcementmodel.ErrConflict
	if _, err := svc.Publish(context.Background(), 1, 1, "alice", 1); !errors.Is(err, announcementmodel.ErrConflict) {
		t.Fatalf("conflict err = %v, want ErrConflict", err)
	}
}

func TestPublishReturnsPersistedVersion(t *testing.T) {
	repo := &fakeRepo{rows: []announcementmodel.RevisionRow{{ID: 1, RevisionNumber: 1, Title: "live"}}}
	view, err := newTestService(repo).Publish(context.Background(), 1, 1, "alice", 2)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if view.Version != 3 || view.PublishedByUsername != "alice" || !view.PublishedAt.Equal(fixedNow()) {
		t.Fatalf("view = %+v", view)
	}
}
