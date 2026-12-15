// Package announcement is the announcement model layer: row projections, the
// MySQL repository, and the markdown sanitizer shared by the legacy dashboard
// service and the /api/v1 announcement service.
package announcement

import (
	"errors"
	"time"
)

// ErrNotFound reports a missing revision or an unpublished announcement.
var ErrNotFound = errors.New("announcement: not found")

// ErrConflict reports an announcement publication optimistic-lock failure.
var ErrConflict = errors.New("announcement: version conflict")

// Allowed revision categories (prototype: 维护 / 发布 / 安全).
const (
	CategoryMaintenance = "maintenance"
	CategoryRelease     = "release"
	CategorySecurity    = "security"
)

// RevisionRow maps to announcement_revisions.
type RevisionRow struct {
	ID                int64
	RevisionNumber    int64
	Title             string
	Category          string
	Pinned            bool
	MarkdownSource    string
	SanitizedHTML     string
	ContentSHA256     string
	SanitizerPolicy   string
	CreatedByUserID   int64
	CreatedByUsername string
	CreatedAt         time.Time
}

// PublicationRow maps to the announcement_publication singleton pointer.
type PublicationRow struct {
	RevisionID      int64
	PublishedByID   int64
	PublishedByUser string
	PublishedAt     time.Time
	Version         int64
}
