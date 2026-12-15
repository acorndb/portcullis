// Package audit implements the /api/v1 audit read surface. Rows come from the
// MySQL metadata store.
package audit

import (
	"context"
	"fmt"
	"strconv"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/audit"
	auditsvc "github.com/acorndb/portcullis/backend/biz/service/audit"
	auditmodel "github.com/acorndb/portcullis/backend/internal/models/audit"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Reader reads one page of audit events.
type Reader interface {
	List(ctx context.Context, after string, limit int) ([]auditsvc.Event, error)
}

// Handler serves the /api/v1 audit endpoints.
type Handler struct {
	audit Reader
}

// NewHandler binds the audit reader.
func NewHandler(audit Reader) *Handler {
	return &Handler{audit: audit}
}

// ListAuditEvents returns one page of audit events, newest first. The cursor is
// the last event id.
func (h *Handler) ListAuditEvents(ctx context.Context, c *app.RequestContext) {
	after, ok := httpapi.RequireIDCursor(c)
	if !ok {
		return
	}
	limit := httpapi.IntQuery(c, "limit", defaultLimit)
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	rows, err := h.audit.List(httpctx.From(c), after, limit)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListAuditEventsResponse{
		Items: make([]*model.AuditEvent, 0, len(rows)),
		Page:  &model.PageInfo{HasMore: len(rows) >= limit},
	}
	for i := range rows {
		resp.Items = append(resp.Items, eventOf(&rows[i]))
	}
	if resp.Page.HasMore && len(rows) > 0 {
		cursor := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		resp.Page.NextCursor = &cursor
	}
	response.WriteSuccess(c, resp)
}

func eventOf(row *auditsvc.Event) *model.AuditEvent {
	metadata := make(map[string]string, len(row.Metadata))
	for key, value := range auditmodel.ClipMetadata(row.Metadata) {
		metadata[key] = scalarString(value)
	}
	return &model.AuditEvent{
		ID:                    row.ID,
		EventType:             row.EventType,
		ActorKind:             row.ActorKind,
		ActorID:               row.ActorID,
		ActorUsernameSnapshot: row.ActorName,
		ResourceType:          row.ResourceType,
		ResourceID:            row.ResourceID,
		Action:                row.Action,
		Outcome:               row.Outcome,
		RequestID:             row.RequestID,
		Metadata:              metadata,
		OccurredAt:            row.OccurredAt,
		ExpiresAt:             row.ExpiresAt,
	}
}

func scalarString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		return fmt.Sprint(typed)
	}
}
