// Package announcement implements the /api/v1 announcement application service:
// input validation, sanitize -> hash -> append revision, and the optimistic-lock
// publish of the singleton publication pointer.
package announcements

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	announcementmodel "github.com/acorndb/portcullis/backend/internal/models/announcement"
	"github.com/acorndb/portcullis/backend/pkg/pagination"
)

// Limits mirror the legacy announcement surface (title 200, markdown 20000).
const (
	maxTitleLength    = 200
	maxMarkdownLength = 20000
)

// Repo is the announcement persistence port (owned by internal/models/announcement).
type Repo interface {
	CreateRevision(ctx context.Context, row *announcementmodel.RevisionRow) error
	GetRevision(ctx context.Context, revisionID int64) (*announcementmodel.RevisionRow, error)
	ListRevisions(ctx context.Context, limit int, afterRevision int64) ([]announcementmodel.RevisionRow, error)
	Publication(ctx context.Context) (*announcementmodel.PublicationRow, error)
	Publish(ctx context.Context, revisionID, actorID int64, actorUsername string, expectVersion int64, now time.Time) (int64, error)
}

// Service implements the announcement use cases.
type Service struct {
	repo Repo
	now  func() time.Time
}

// New builds the announcement service over the given persistence port.
func New(repo Repo) *Service {
	return &Service{repo: repo, now: time.Now}
}

// Now returns the service clock (publish timestamps are read from the persisted row afterwards).
func (s *Service) Now() time.Time { return s.now() }

// RevisionView is the wire projection of one revision.
type RevisionView struct {
	ID                int64
	RevisionNumber    int64
	Title             string
	Category          string
	Pinned            bool
	SanitizedHTML     string
	ContentSHA256     string
	SanitizerPolicy   string
	CreatedByUsername string
	CreatedAt         time.Time
}

// PublicationView is the wire projection of the published announcement.
type PublicationView struct {
	Revision            RevisionView
	PublishedByUsername string
	PublishedAt         time.Time
	Version             int64
}

// CreateInput carries the validated create-revision request.
type CreateInput struct {
	Title          string
	Category       string
	Pinned         bool
	MarkdownSource string
	ActorID        int64
	ActorUsername  string
}

// ValidationError reports a create request that violates the announcement contract.
type ValidationError struct{ Reason string }

func (e *ValidationError) Error() string { return "announcement: " + e.Reason }

// IsValidationError reports whether err is an announcement validation failure.
func IsValidationError(err error) bool {
	var target *ValidationError
	return errors.As(err, &target)
}

// CreateRevision validates the request, sanitizes the markdown, and appends an
// immutable revision. Existing revisions are never mutated.
func (s *Service) CreateRevision(ctx context.Context, in CreateInput) (*RevisionView, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" || len([]rune(title)) > maxTitleLength {
		return nil, &ValidationError{Reason: "title must be 1..200 characters"}
	}
	if !validCategory(in.Category) {
		return nil, &ValidationError{Reason: "category must be maintenance, release or security"}
	}
	markdown := in.MarkdownSource
	if markdown == "" || len(markdown) > maxMarkdownLength {
		return nil, &ValidationError{Reason: "markdown_source must be 1..20000 bytes"}
	}
	sanitized := announcementmodel.SanitizeMarkdown(markdown)
	if sanitized == "" {
		return nil, &ValidationError{Reason: "markdown_source produced empty content"}
	}
	sum := sha256.Sum256([]byte(markdown))
	row := &announcementmodel.RevisionRow{
		Title:             title,
		Category:          in.Category,
		Pinned:            in.Pinned,
		MarkdownSource:    markdown,
		SanitizedHTML:     sanitized,
		ContentSHA256:     hex.EncodeToString(sum[:]),
		SanitizerPolicy:   announcementmodel.SanitizerPolicyVersion,
		CreatedByUserID:   in.ActorID,
		CreatedByUsername: in.ActorUsername,
		CreatedAt:         s.now().UTC(),
	}
	if err := s.repo.CreateRevision(ctx, row); err != nil {
		return nil, err
	}
	view := revisionViewOf(row)
	return &view, nil
}

// ListRevisions returns newest-first revisions plus the next keyset cursor
// (revision_number). afterRevision <= 0 means the first page.
func (s *Service) ListRevisions(ctx context.Context, limit int, afterRevision int64) ([]RevisionView, *string, error) {
	limit = pagination.ClampLimit(limit, 50, 100)
	rows, err := s.repo.ListRevisions(ctx, limit+1, afterRevision)
	if err != nil {
		return nil, nil, err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		cursor := strconv.FormatInt(rows[len(rows)-1].RevisionNumber, 10)
		next = &cursor
	}
	out := make([]RevisionView, 0, len(rows))
	for i := range rows {
		out = append(out, revisionViewOf(&rows[i]))
	}
	return out, next, nil
}

// Current returns the published announcement; (nil, nil) means unpublished.
func (s *Service) Current(ctx context.Context) (*PublicationView, error) {
	pub, err := s.repo.Publication(ctx)
	if err != nil {
		if errors.Is(err, announcementmodel.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if pub == nil {
		return nil, nil
	}
	rev, err := s.repo.GetRevision(ctx, pub.RevisionID)
	if err != nil {
		return nil, err
	}
	return &PublicationView{
		Revision:            revisionViewOf(rev),
		PublishedByUsername: pub.PublishedByUser,
		PublishedAt:         pub.PublishedAt.UTC(),
		Version:             pub.Version,
	}, nil
}

// Publish moves the publication pointer to revisionID under the caller's
// expected version. The returned view carries the persisted version.
func (s *Service) Publish(ctx context.Context, revisionID, actorID int64, actorUsername string, expectVersion int64) (*PublicationView, error) {
	rev, err := s.repo.GetRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	version, err := s.repo.Publish(ctx, revisionID, actorID, actorUsername, expectVersion, now)
	if err != nil {
		return nil, err
	}
	return &PublicationView{
		Revision:            revisionViewOf(rev),
		PublishedByUsername: actorUsername,
		PublishedAt:         now,
		Version:             version,
	}, nil
}

func validCategory(category string) bool {
	switch category {
	case announcementmodel.CategoryMaintenance,
		announcementmodel.CategoryRelease,
		announcementmodel.CategorySecurity:
		return true
	default:
		return false
	}
}

func revisionViewOf(row *announcementmodel.RevisionRow) RevisionView {
	return RevisionView{
		ID:                row.ID,
		RevisionNumber:    row.RevisionNumber,
		Title:             row.Title,
		Category:          row.Category,
		Pinned:            row.Pinned,
		SanitizedHTML:     row.SanitizedHTML,
		ContentSHA256:     row.ContentSHA256,
		SanitizerPolicy:   row.SanitizerPolicy,
		CreatedByUsername: row.CreatedByUsername,
		CreatedAt:         row.CreatedAt.UTC(),
	}
}
