// Package audit is the /api/v1 audit read application layer. It projects the
// MySQL t_audit_events rows onto the v1 contract shape.
package audit

import (
	"context"
	"errors"
	"strconv"
	"time"

	auditmodel "github.com/acorndb/portcullis/backend/internal/models/audit"
)

// ErrInvalidCursor reports a non-numeric pagination cursor.
var ErrInvalidCursor = errors.New("audit: invalid cursor")

// Event is the contract projection of one audit row.
type Event struct {
	ID           int64
	EventType    string
	ActorKind    string
	ActorID      *int64
	ActorName    *string
	ResourceType string
	ResourceID   *int64
	Action       string
	Outcome      string
	RequestID    *string
	Metadata     []byte
	OccurredAt   string
	ExpiresAt    string
}

// Service reads audit events.
type Service struct {
	repo *auditmodel.Repository
}

// New constructs a Service.
func New(repo *auditmodel.Repository) *Service {
	return &Service{repo: repo}
}

// List returns one page of audit events after the given cursor.
func (s *Service) List(ctx context.Context, after string, limit int) ([]Event, error) {
	var afterID int64
	if after != "" {
		parsed, err := strconv.ParseInt(after, 10, 64)
		if err != nil || parsed <= 0 {
			return nil, ErrInvalidCursor
		}
		afterID = parsed
	}
	rows, err := s.repo.List(ctx, afterID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for i := range rows {
		out = append(out, Event{
			ID:           rows[i].ID,
			EventType:    rows[i].EventType,
			ActorKind:    rows[i].ActorKind,
			ActorID:      rows[i].ActorID,
			ActorName:    rows[i].ActorName,
			ResourceType: rows[i].ResourceType,
			ResourceID:   rows[i].ResourceID,
			Action:       rows[i].Action,
			Outcome:      rows[i].Outcome,
			RequestID:    rows[i].RequestID,
			Metadata:     rows[i].Metadata,
			OccurredAt:   formatAuditTime(rows[i].OccurredAt),
			ExpiresAt:    formatAuditTime(rows[i].ExpiresAt),
		})
	}
	return out, nil
}

// formatAuditTime renders microsecond UTC timestamps in the contract format.
func formatAuditTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000Z")
}
