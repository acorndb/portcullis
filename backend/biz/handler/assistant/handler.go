// Package assistant implements the /api/v1 Database AI Assistant surface.
//
// Sessions are user-scoped and never execute SQL: DML/DDL drafts are ordinary
// work-order drafts and can only leave through the v1 precheck and submission
// gates. All orchestration stays in biz/service/assistant; this package only
// binds the v1 contract and streams SSE progress when the caller sends
// Accept: text/event-stream.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/assistant"
	assistantapp "github.com/acorndb/portcullis/backend/biz/service/assistant"
	"github.com/acorndb/portcullis/backend/internal/authorization"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	assistantdomain "github.com/acorndb/portcullis/backend/internal/models/assistant"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/hertzsse"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// Handler serves the /api/v1 AI assistant endpoints.
type Handler struct {
	assistant *assistantapp.Service
}

// NewHandler constructs the v1 assistant handler.
func NewHandler(assistant *assistantapp.Service) *Handler {
	return &Handler{assistant: assistant}
}

func actorOf(c *app.RequestContext) assistantdomain.Actor {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		return assistantdomain.Actor{}
	}
	return assistantdomain.Actor{
		UserID:         id.UserID,
		Username:       id.Username,
		IsBuiltinAdmin: authorization.Classify(id) == authorization.ActorBuiltinAdmin,
	}
}

func resolveLocale(c *app.RequestContext, explicit *string) string {
	if explicit != nil && strings.TrimSpace(*explicit) != "" {
		return strings.TrimSpace(*explicit)
	}
	return string(c.GetHeader("Accept-Language"))
}

// ListAssistantSessions returns one page of the caller's active sessions.
func (h *Handler) ListAssistantSessions(ctx context.Context, c *app.RequestContext) {
	after, ok := httpapi.RequireCursor(c)
	if !ok {
		return
	}
	items, next, err := h.assistant.ListSessions(httpctx.From(c), actorOf(c), httpapi.IntQuery(c, "limit", 50), after)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	httpapi.WritePage(c, items, next)
}

// CreateAssistantSession creates a session bound to the caller.
func (h *Handler) CreateAssistantSession(ctx context.Context, c *app.RequestContext) {
	var req model.CreateAssistantSessionRequest
	if c.Request.Header.ContentLength() > 0 {
		if err := httpbind.JSON(c, &req); err != nil {
			httpapi.Validation(c, "Invalid request body")
			return
		}
	}
	if req.ActiveDatabaseID != nil && *req.ActiveDatabaseID <= 0 {
		httpapi.Validation(c, "Invalid active_database_id")
		return
	}
	title := ""
	if req.Title != nil {
		title = *req.Title
	}
	view, err := h.assistant.CreateSession(httpctx.From(c), actorOf(c), assistantapp.CreateSessionInput{
		Title:            title,
		ActiveDatabaseID: req.ActiveDatabaseID,
		ActiveSchemaName: req.ActiveSchemaName,
		OutputLocale:     resolveLocale(c, nil),
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, view)
}

// GetAssistantSession returns the decrypted session with messages and drafts.
func (h *Handler) GetAssistantSession(ctx context.Context, c *app.RequestContext) {
	sessionID, ok := httpapi.IDParam(c, "session_id")
	if !ok {
		return
	}
	view, err := h.assistant.GetSessionDetail(httpctx.From(c), actorOf(c), sessionID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.WriteSuccess(c, view)
}

// DeleteAssistantSession removes a session under If-Match optimistic concurrency.
func (h *Handler) DeleteAssistantSession(ctx context.Context, c *app.RequestContext) {
	sessionID, ok := httpapi.IDParam(c, "session_id")
	if !ok {
		return
	}
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	if err := h.assistant.DeleteSession(httpctx.From(c), actorOf(c), sessionID, version); err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.EmptyAssistantResponse{})
}

// SendAssistantMessage processes one turn, optionally streaming SSE events.
func (h *Handler) SendAssistantMessage(ctx context.Context, c *app.RequestContext) {
	sessionID, ok := httpapi.IDParam(c, "session_id")
	if !ok {
		return
	}
	var req model.SendAssistantMessageRequest
	if err := httpbind.JSON(c, &req); err != nil {
		httpapi.Validation(c, "Invalid request body")
		return
	}
	for name, value := range map[string]*int64{
		"database_id":       req.DatabaseID,
		"selected_draft_id": req.SelectedDraftID,
	} {
		if value != nil && *value <= 0 {
			httpapi.Validation(c, "Invalid "+name)
			return
		}
	}
	hint := ""
	if req.CapabilityHint != nil {
		hint = *req.CapabilityHint
	}
	wantsSSE := strings.Contains(strings.ToLower(string(c.GetHeader("Accept"))), "text/event-stream")
	var stream *hertzsse.Stream
	writeSSEFrame := func(event string, data any) {
		if stream == nil {
			stream = hertzsse.NewStream(c)
		}
		payload, _ := json.Marshal(data)
		_ = stream.WriteRaw(fmt.Sprintf("event: %s\ndata: %s\n\n", event, string(payload)))
	}
	var onStream func(assistantapp.StreamEvent)
	if wantsSSE {
		onStream = func(ev assistantapp.StreamEvent) { writeSSEFrame(ev.Event, ev.Data) }
	}
	res, err := h.assistant.SendMessage(httpctx.From(c), actorOf(c), assistantapp.SendMessageInput{
		SessionID:         sessionID,
		Content:           req.Content,
		CapabilityHint:    hint,
		OutputLocale:      resolveLocale(c, req.OutputLocale),
		DatabaseID:        req.DatabaseID,
		SchemaName:        req.SchemaName,
		TargetTable:       req.TargetTable,
		SelectedDraftID:   req.SelectedDraftID,
		InputSQL:          req.InputSQL,
		ExecutionPlanText: req.ExecutionPlanText,
		OnStreamEvent:     onStream,
	})
	if err != nil {
		if wantsSSE && stream != nil {
			writeStreamError(writeSSEFrame, err)
			return
		}
		response.RespondErr(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	if wantsSSE {
		writeSSEFrame("done", res)
		return
	}
	response.WriteSuccess(c, res)
}

func writeStreamError(writeSSEFrame func(string, any), err error) {
	var ce *bizerr.CodedError
	if errors.As(err, &ce) {
		message := ce.Message
		if message == "" {
			message = "Business operation failed"
		}
		writeSSEFrame("error", map[string]any{
			"err_code": ce.Code,
			"err_name": ce.Name,
			"message":  message,
			"meta":     ce.Meta,
		})
		return
	}
	writeSSEFrame("error", map[string]any{
		"err_code": 5000,
		"err_name": "INTERNAL_ERROR",
		"message":  "Service temporarily unavailable; please try again later",
	})
}

// CancelAssistantMessageStream returns the current message state.
func (h *Handler) CancelAssistantMessageStream(ctx context.Context, c *app.RequestContext) {
	sessionID, ok := httpapi.IDParam(c, "session_id")
	if !ok {
		return
	}
	messageID, ok := httpapi.IDParam(c, "message_id")
	if !ok {
		return
	}
	view, err := h.assistant.CancelMessageStream(httpctx.From(c), actorOf(c), sessionID, messageID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, view)
}

// PrecheckAssistantSqlDraft starts the v1 precheck for a draft revision.
func (h *Handler) PrecheckAssistantSqlDraft(ctx context.Context, c *app.RequestContext) {
	sessionID, ok := httpapi.IDParam(c, "session_id")
	if !ok {
		return
	}
	draftID, ok := httpapi.IDParam(c, "draft_id")
	if !ok {
		return
	}
	var req model.PrecheckAssistantSqlDraftRequest
	if err := httpbind.JSON(c, &req); err != nil || req.Revision < 1 || strings.TrimSpace(req.SQLHmac) == "" {
		httpapi.Validation(c, "Invalid precheck request")
		return
	}
	res, err := h.assistant.PrecheckDraft(httpctx.From(c), actorOf(c), assistantapp.PrecheckDraftInput{
		SessionID:      sessionID,
		DraftID:        draftID,
		Revision:       req.Revision,
		SQLHMAC:        req.SQLHmac,
		OutputLocale:   resolveLocale(c, req.OutputLocale),
		IdempotencyKey: strings.TrimSpace(string(c.GetHeader("Idempotency-Key"))),
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, res)
}

// SubmitAssistantSqlDraftOrder submits a prechecked draft as a work order.
func (h *Handler) SubmitAssistantSqlDraftOrder(ctx context.Context, c *app.RequestContext) {
	sessionID, ok := httpapi.IDParam(c, "session_id")
	if !ok {
		return
	}
	draftID, ok := httpapi.IDParam(c, "draft_id")
	if !ok {
		return
	}
	key, ok := httpapi.IdemKey(c)
	if !ok {
		return
	}
	var req model.SubmitAssistantSqlDraftOrderRequest
	if err := httpbind.JSON(c, &req); err != nil || req.Revision < 1 || req.RunID <= 0 {
		httpapi.Validation(c, "Invalid submission request")
		return
	}
	var requested *time.Time
	if req.RequestedScheduledFor != nil && *req.RequestedScheduledFor != "" {
		t, perr := time.Parse(time.RFC3339, *req.RequestedScheduledFor)
		if perr != nil {
			httpapi.Validation(c, "Invalid requested_scheduled_for format")
			return
		}
		requested = &t
	}
	orderView, err := h.assistant.SubmitDraftOrder(httpctx.From(c), actorOf(c), assistantapp.SubmitDraftOrderInput{
		SessionID:             sessionID,
		DraftID:               draftID,
		RunID:                 req.RunID,
		Revision:              req.Revision,
		SQLHMAC:               req.SQLHmac,
		Title:                 req.Title,
		Description:           req.Description,
		RequestedScheduledFor: requested,
		RollbackEnabled:       req.RollbackEnabled,
		IdempotencyKey:        key,
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, orderView)
}
