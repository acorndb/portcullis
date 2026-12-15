package announcement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// maxRevisionRetries bounds revision-number allocation retries when concurrent
// creates collide on the unique revision number.
const maxRevisionRetries = 5

// revisionRecord is the gorm projection of announcement_revisions.
type revisionRecord struct {
	ID                int64     `gorm:"column:id;primaryKey"`
	RevisionNumber    int64     `gorm:"column:revision_number"`
	Title             string    `gorm:"column:title"`
	Category          string    `gorm:"column:category"`
	Pinned            bool      `gorm:"column:pinned"`
	MarkdownSource    string    `gorm:"column:markdown_source"`
	SanitizedHTML     string    `gorm:"column:sanitized_html"`
	ContentSHA256     string    `gorm:"column:content_sha256"`
	SanitizerPolicy   string    `gorm:"column:sanitizer_policy_version"`
	CreatedByUserID   int64     `gorm:"column:created_by_user_id_snapshot"`
	CreatedByUsername string    `gorm:"column:created_by_username_snapshot"`
	CreatedAt         time.Time `gorm:"column:created_at"`
}

func (revisionRecord) TableName() string { return "t_announcement_revisions" }

// publicationRecord is the gorm projection of the announcement_publication singleton row.
type publicationRecord struct {
	Singleton       bool      `gorm:"column:singleton;primaryKey"`
	RevisionID      int64     `gorm:"column:announcement_revision_id"`
	PublishedByID   int64     `gorm:"column:published_by_user_id_snapshot"`
	PublishedByUser string    `gorm:"column:published_by_username_snapshot"`
	PublishedAt     time.Time `gorm:"column:published_at"`
	Version         int64     `gorm:"column:version"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
}

func (publicationRecord) TableName() string { return "t_announcement_publication" }

// Repository owns every statement backing the announcement domain (MySQL metadata store).
type Repository struct {
	db *gorm.DB
}

// NewRepository binds the announcement repository to the metadata MySQL handle.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// CreateRevision inserts a revision with the next allocated revision number.
// Allocation reads MAX+1 and the unique revision_number arbitrates concurrent
// creates: the loser retries instead of handing out a duplicate number.
func (r *Repository) CreateRevision(ctx context.Context, row *RevisionRow) error {
	rec := revisionRecordOf(row)
	var lastErr error
	for attempt := 0; attempt < maxRevisionRetries; attempt++ {
		next, err := r.nextRevisionNumber(ctx)
		if err != nil {
			return err
		}
		rec.RevisionNumber = next
		err = r.db.WithContext(ctx).Create(&rec).Error
		if err == nil {
			row.ID = rec.ID
			row.RevisionNumber = next
			return nil
		}
		if !errors.Is(err, gorm.ErrDuplicatedKey) {
			return err
		}
		lastErr = err
	}
	return fmt.Errorf("announcement: allocate revision number: %w", lastErr)
}

func (r *Repository) nextRevisionNumber(ctx context.Context) (int64, error) {
	var agg struct {
		Next int64 `gorm:"column:next"`
	}
	err := r.db.WithContext(ctx).Model(&revisionRecord{}).
		Select("coalesce(max(revision_number), 0) + 1 as next").Scan(&agg).Error
	if err != nil {
		return 0, err
	}
	return agg.Next, nil
}

// GetRevision loads one revision by id.
func (r *Repository) GetRevision(ctx context.Context, revisionID int64) (*RevisionRow, error) {
	var rec revisionRecord
	if err := r.db.WithContext(ctx).Where("id = ?", revisionID).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return revisionRowOf(&rec), nil
}

// ListRevisions lists revisions newest first. afterRevision>0 is an exclusive
// keyset cursor on revision_number; the caller asks for one extra row to detect
// a next page.
func (r *Repository) ListRevisions(ctx context.Context, limit int, afterRevision int64) ([]RevisionRow, error) {
	query := r.db.WithContext(ctx).Model(&revisionRecord{}).Order("revision_number desc").Limit(limit)
	if afterRevision > 0 {
		query = query.Where("revision_number < ?", afterRevision)
	}
	var records []revisionRecord
	if err := query.Find(&records).Error; err != nil {
		return nil, err
	}
	out := make([]RevisionRow, 0, len(records))
	for i := range records {
		out = append(out, *revisionRowOf(&records[i]))
	}
	return out, nil
}

// Publication loads the singleton publication pointer; ErrNotFound means unpublished.
func (r *Repository) Publication(ctx context.Context) (*PublicationRow, error) {
	var rec publicationRecord
	if err := r.db.WithContext(ctx).Where("singleton = ?", true).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &PublicationRow{
		RevisionID:      rec.RevisionID,
		PublishedByID:   rec.PublishedByID,
		PublishedByUser: rec.PublishedByUser,
		PublishedAt:     rec.PublishedAt,
		Version:         rec.Version,
	}, nil
}

// Publish moves the singleton pointer to revisionID under an optimistic lock.
// The insert branch always yields version 1; the update branch requires the
// persisted version to equal expectVersion and yields expectVersion+1. The
// returned value is the persisted version read back from the table.
func (r *Repository) Publish(ctx context.Context, revisionID, actorID int64, actorUsername string, expectVersion int64, now time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Model(&publicationRecord{}).
		Where("singleton = ? AND version = ?", true, expectVersion).
		Updates(map[string]any{
			"announcement_revision_id":       revisionID,
			"published_by_user_id_snapshot":  actorID,
			"published_by_username_snapshot": actorUsername,
			"published_at":                   now,
			"updated_at":                     now,
			"version":                        gorm.Expr("version + 1"),
		})
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		// No row matched: either nothing is published yet (insert) or expectVersion is stale.
		rec := publicationRecord{
			Singleton:       true,
			RevisionID:      revisionID,
			PublishedByID:   actorID,
			PublishedByUser: actorUsername,
			PublishedAt:     now,
			Version:         1,
			UpdatedAt:       now,
		}
		if err := r.db.WithContext(ctx).Create(&rec).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return 0, ErrConflict
			}
			return 0, err
		}
	}
	var current publicationRecord
	if err := r.db.WithContext(ctx).Select("version").
		Where("singleton = ?", true).First(&current).Error; err != nil {
		return 0, err
	}
	return current.Version, nil
}

func revisionRecordOf(row *RevisionRow) revisionRecord {
	return revisionRecord{
		ID:                row.ID,
		RevisionNumber:    row.RevisionNumber,
		Title:             row.Title,
		Category:          row.Category,
		Pinned:            row.Pinned,
		MarkdownSource:    row.MarkdownSource,
		SanitizedHTML:     row.SanitizedHTML,
		ContentSHA256:     row.ContentSHA256,
		SanitizerPolicy:   row.SanitizerPolicy,
		CreatedByUserID:   row.CreatedByUserID,
		CreatedByUsername: row.CreatedByUsername,
		CreatedAt:         row.CreatedAt,
	}
}

func revisionRowOf(rec *revisionRecord) *RevisionRow {
	return &RevisionRow{
		ID:                rec.ID,
		RevisionNumber:    rec.RevisionNumber,
		Title:             rec.Title,
		Category:          rec.Category,
		Pinned:            rec.Pinned,
		MarkdownSource:    rec.MarkdownSource,
		SanitizedHTML:     rec.SanitizedHTML,
		ContentSHA256:     rec.ContentSHA256,
		SanitizerPolicy:   rec.SanitizerPolicy,
		CreatedByUserID:   rec.CreatedByUserID,
		CreatedByUsername: rec.CreatedByUsername,
		CreatedAt:         rec.CreatedAt,
	}
}
