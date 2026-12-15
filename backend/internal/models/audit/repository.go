// Package audit is the v1 audit read model: one keyset page over the MySQL
// t_audit_events table, newest first.
package audit

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// ErrCursorNotFound reports an unknown pagination cursor.
var ErrCursorNotFound = errors.New("audit: cursor not found")

// Row is the audit event projection.
type Row struct {
	ID           int64     `gorm:"column:id"`
	EventType    string    `gorm:"column:event_type"`
	ActorKind    string    `gorm:"column:actor_kind"`
	ActorID      *int64    `gorm:"column:actor_id"`
	ActorName    *string   `gorm:"column:actor_username_snapshot"`
	ResourceType string    `gorm:"column:resource_type"`
	ResourceID   *int64    `gorm:"column:resource_id"`
	Action       string    `gorm:"column:action"`
	Outcome      string    `gorm:"column:outcome"`
	RequestID    *string   `gorm:"column:request_id"`
	Metadata     []byte    `gorm:"column:metadata"`
	OccurredAt   time.Time `gorm:"column:occurred_at"`
	ExpiresAt    time.Time `gorm:"column:expires_at"`
}

// Repository reads audit events from the MySQL metadata store.
type Repository struct {
	db *gorm.DB
}

// NewRepository constructs a Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// List returns one page of audit events after the given event id cursor.
func (r *Repository) List(ctx context.Context, after int64, limit int) ([]Row, error) {
	q := r.db.WithContext(ctx).Table("t_audit_events").
		Select("id, event_type, actor_kind, actor_id, actor_username_snapshot, " +
			"resource_type, resource_id, action, outcome, request_id, metadata, occurred_at, expires_at")
	if after != 0 {
		var cursor struct {
			OccurredAt time.Time `gorm:"column:occurred_at"`
		}
		if err := r.db.WithContext(ctx).Table("t_audit_events").
			Select("occurred_at").Where("id = ?", after).Limit(1).Find(&cursor).Error; err != nil {
			return nil, err
		}
		if cursor.OccurredAt.IsZero() {
			return nil, ErrCursorNotFound
		}
		q = q.Where("(occurred_at, id) < (?, ?)", cursor.OccurredAt, after)
	}
	var rows []Row
	if err := q.Order("occurred_at desc, id desc").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
