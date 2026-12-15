// Package assistant implements the v1 Database AI Assistant application
// service. Sessions and messages live in MySQL; DML/DDL drafts are ordinary
// t_work_orders drafts; precheck and submission reuse the v1 work-order
// pipeline.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/acorndb/portcullis/backend/biz/service/dbvisibility"
	"github.com/acorndb/portcullis/backend/biz/service/workorders"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	assistantmodel "github.com/acorndb/portcullis/backend/internal/models/assistant"
	"github.com/acorndb/portcullis/backend/internal/models/workorder"
)

const (
	MaxActiveSessionsPerUser = 50
	MaxMessagesPerSession    = 100
	SessionRetention         = 30 * 24 * time.Hour
	maxContentBytes          = 16384
	maxTitleRunes            = 200

	defaultTitleZH = "新对话"
	defaultTitleEN = "New chat"
)

// ProviderClient is the chat-completion transport.
type ProviderClient interface {
	Complete(ctx context.Context, ep assistantmodel.ProviderEndpoint, system, user string) (*assistantmodel.ChatResult, error)
}

// WorkOrders is the v1 work-order capability used for draft/precheck/submit.
type WorkOrders interface {
	CreateDraft(ctx context.Context, caller workorders.Caller, in workorders.CreateInput) (*workorder.Order, error)
	UpdateDraft(ctx context.Context, caller workorders.Caller, orderID int64, in workorders.CreateInput, expectVersion int64) (*workorder.Order, error)
	Precheck(ctx context.Context, caller workorders.Caller, orderID int64, sqlText string) (*workorder.Precheck, bool, error)
	Submit(ctx context.Context, caller workorders.Caller, orderID int64) (*workorders.Detail, error)
	Get(ctx context.Context, caller workorders.Caller, orderID int64) (*workorders.Detail, error)
}

// MemberLister and CreatedByLister are the v1 database-visibility ports.
type MemberLister = dbvisibility.MemberLister
type CreatedByLister = dbvisibility.CreatedByLister

// Deps aggregates the assistant service dependencies.
type Deps struct {
	Repo      *assistantmodel.Repo
	Catalog   *assistantmodel.CatalogReader
	Crypter   *crypto.Crypter
	Providers ProviderClient
	// FallbackProvider is used when no enabled t_ai_providers row exists; it is
	// the bootstrap path until the provider admin surface lands.
	FallbackProvider *assistantmodel.ProviderEndpoint
	WorkOrders       WorkOrders
	Members          dbvisibility.MemberLister
	Created          dbvisibility.CreatedByLister
	Now              func() time.Time
}

// Service is the v1 AI assistant application service.
type Service struct {
	repo       *assistantmodel.Repo
	catalog    *assistantmodel.CatalogReader
	crypter    *crypto.Crypter
	providers  ProviderClient
	fallback   *assistantmodel.ProviderEndpoint
	workOrders WorkOrders
	members    dbvisibility.MemberLister
	created    dbvisibility.CreatedByLister
	now        func() time.Time
}

// New constructs the assistant service.
func New(deps Deps) (*Service, error) {
	if deps.Repo == nil || deps.Catalog == nil || deps.Crypter == nil {
		return nil, errors.New("assistant: missing repository, catalog, or crypter")
	}
	providers := deps.Providers
	if providers == nil {
		providers = assistantmodel.NewProviderClient()
	}
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		repo:       deps.Repo,
		catalog:    deps.Catalog,
		crypter:    deps.Crypter,
		providers:  providers,
		fallback:   deps.FallbackProvider,
		workOrders: deps.WorkOrders,
		members:    deps.Members,
		created:    deps.Created,
		now:        now,
	}, nil
}

// CreateSessionInput is the session creation payload.
type CreateSessionInput struct {
	Title            string
	ActiveDatabaseID *int64
	ActiveSchemaName *string
	OutputLocale     string
}

// SendMessageInput is one user turn.
type SendMessageInput struct {
	SessionID         int64
	Content           string
	CapabilityHint    string
	OutputLocale      string
	DatabaseID        *int64
	SchemaName        *string
	TargetTable       *string
	SelectedDraftID   *int64
	InputSQL          *string
	ExecutionPlanText *string
	OnStreamEvent     func(StreamEvent)
}

// StreamEvent is one SSE progress frame.
type StreamEvent struct {
	Event string
	Data  any
}

// PrecheckDraftInput binds a precheck to the exact draft revision.
type PrecheckDraftInput struct {
	SessionID      int64
	DraftID        int64
	Revision       int64
	SQLHMAC        string
	OutputLocale   string
	IdempotencyKey string
}

// SubmitDraftOrderInput submits a prechecked draft as a work order.
type SubmitDraftOrderInput struct {
	SessionID             int64
	DraftID               int64
	RunID                 int64
	Revision              int64
	SQLHMAC               string
	Title                 string
	Description           *string
	RequestedScheduledFor *time.Time
	RollbackEnabled       *bool
	IdempotencyKey        string
}

// CreateSession creates a session bound to the caller.
func (s *Service) CreateSession(ctx context.Context, actor assistantmodel.Actor, in CreateSessionInput) (*assistantmodel.SessionView, error) {
	now := s.now().UTC()
	active, err := s.repo.CountActiveSessions(ctx, actor.UserID, now)
	if err != nil {
		return nil, err
	}
	if active >= MaxActiveSessionsPerUser {
		return nil, bizerr.SystemCapacityExhausted("每个用户最多保留 50 个活跃会话，请先删除旧会话")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = defaultTitle(in.OutputLocale)
	}
	if len([]rune(title)) > maxTitleRunes {
		title = string([]rune(title)[:maxTitleRunes])
	}
	env, err := s.sealTitle(nil, title)
	if err != nil {
		return nil, err
	}
	row := &assistantmodel.SessionModel{
		UserID:           actor.UserID,
		TitleCiphertext:  env.Ciphertext,
		TitleNonce:       env.Nonce,
		TitleKeyID:       env.KeyID,
		TitleAlgorithm:   env.Algorithm,
		State:            string(assistantmodel.SessionStateActive),
		ActiveDatabaseID: in.ActiveDatabaseID,
		ActiveSchemaName: normalizeOptional(in.ActiveSchemaName),
		ExpiresAt:        now.Add(SessionRetention),
		Version:          1,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.repo.CreateSession(ctx, row); err != nil {
		return nil, err
	}
	return s.sessionView(row, title), nil
}

// ListSessions returns one page of the caller's active sessions.
func (s *Service) ListSessions(ctx context.Context, actor assistantmodel.Actor, limit int, after string) ([]assistantmodel.SessionView, *string, error) {
	if limit <= 0 || limit > 200 {
		limit = MaxActiveSessionsPerUser
	}
	rows, next, err := s.repo.ListSessions(ctx, actor.UserID, limit, after)
	if err != nil {
		return nil, nil, err
	}
	out := make([]assistantmodel.SessionView, 0, len(rows))
	for i := range rows {
		title, terr := s.openTitle(&rows[i])
		if terr != nil {
			title = defaultTitle("")
		}
		out = append(out, *s.sessionView(&rows[i], title))
	}
	return out, next, nil
}

// GetSessionDetail returns the decrypted session with its messages and drafts.
func (s *Service) GetSessionDetail(ctx context.Context, actor assistantmodel.Actor, sessionID int64) (*assistantmodel.SessionDetailView, error) {
	sess, err := s.loadOwnedSession(ctx, actor.UserID, sessionID)
	if err != nil {
		return nil, err
	}
	title, err := s.openTitle(sess)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListMessages(ctx, sess.ID, actor.UserID)
	if err != nil {
		return nil, err
	}
	detail := &assistantmodel.SessionDetailView{
		Session:  *s.sessionView(sess, title),
		Messages: make([]assistantmodel.MessageView, 0, len(rows)),
		Drafts:   make([]assistantmodel.SQLDraftView, 0),
	}
	for i := range rows {
		view, verr := s.messageView(&rows[i])
		if verr != nil {
			continue
		}
		detail.Messages = append(detail.Messages, *view)
		if view.SQLDraft != nil {
			detail.Drafts = append(detail.Drafts, *view.SQLDraft)
		}
	}
	return detail, nil
}

// DeleteSession soft-deletes a session under the If-Match version.
func (s *Service) DeleteSession(ctx context.Context, actor assistantmodel.Actor, sessionID int64, version int64) error {
	sess, err := s.loadOwnedSession(ctx, actor.UserID, sessionID)
	if err != nil {
		return err
	}
	if sess.Version != version {
		return bizerr.Concurrent()
	}
	return s.repo.DeleteSession(ctx, sessionID, actor.UserID, version)
}

// CancelMessageStream returns the current assistant message state.
func (s *Service) CancelMessageStream(ctx context.Context, actor assistantmodel.Actor, sessionID, messageID int64) (*assistantmodel.MessageView, error) {
	if _, err := s.loadOwnedSession(ctx, actor.UserID, sessionID); err != nil {
		return nil, err
	}
	row, err := s.repo.GetMessage(ctx, sessionID, messageID, actor.UserID)
	if err != nil {
		return nil, err
	}
	return s.messageView(row)
}

func (s *Service) loadOwnedSession(ctx context.Context, userID, sessionID int64) (*assistantmodel.SessionModel, error) {
	row, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if row.UserID != userID || row.State != string(assistantmodel.SessionStateActive) || !row.ExpiresAt.After(s.now().UTC()) {
		return nil, bizerr.NotFound()
	}
	return row, nil
}

func (s *Service) sealTitle(sessionID any, title string) (crypto.Envelope, error) {
	return s.crypter.SealColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "t_ai_assistant_sessions", PrimaryKey: sessionID, Column: "title",
	}, []byte(title))
}

func (s *Service) openTitle(row *assistantmodel.SessionModel) (string, error) {
	plain, err := s.crypter.OpenColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "t_ai_assistant_sessions", PrimaryKey: row.ID, Column: "title",
	}, crypto.Envelope{
		Ciphertext: row.TitleCiphertext,
		Nonce:      row.TitleNonce,
		KeyID:      row.TitleKeyID,
		Algorithm:  row.TitleAlgorithm,
	})
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) sealMessageContent(messageID any, content string) (crypto.Envelope, error) {
	return s.crypter.SealColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "t_ai_assistant_messages", PrimaryKey: messageID, Column: "content",
	}, []byte(content))
}

func (s *Service) openMessageContent(row *assistantmodel.MessageModel) (string, error) {
	plain, err := s.crypter.OpenColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "t_ai_assistant_messages", PrimaryKey: row.ID, Column: "content",
	}, crypto.Envelope{
		Ciphertext: row.ContentCiphertext,
		Nonce:      row.ContentNonce,
		KeyID:      row.ContentKeyID,
		Algorithm:  row.ContentAlgorithm,
	})
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) sealDraft(messageID any, draft *assistantmodel.SQLDraftView) (crypto.Envelope, error) {
	raw, err := json.Marshal(draft)
	if err != nil {
		return crypto.Envelope{}, err
	}
	return s.crypter.SealColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "t_ai_assistant_messages", PrimaryKey: messageID, Column: "draft",
	}, raw)
}

func (s *Service) openDraft(row *assistantmodel.MessageModel) (*assistantmodel.SQLDraftView, error) {
	if len(row.DraftCiphertext) == 0 || row.DraftKeyID == nil {
		return nil, nil
	}
	alg := ""
	if row.DraftAlgorithm != nil {
		alg = *row.DraftAlgorithm
	}
	plain, err := s.crypter.OpenColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table: "t_ai_assistant_messages", PrimaryKey: row.ID, Column: "draft",
	}, crypto.Envelope{
		Ciphertext: row.DraftCiphertext,
		Nonce:      row.DraftNonce,
		KeyID:      *row.DraftKeyID,
		Algorithm:  alg,
	})
	if err != nil {
		return nil, err
	}
	var draft assistantmodel.SQLDraftView
	if err := json.Unmarshal(plain, &draft); err != nil {
		return nil, err
	}
	return &draft, nil
}

func (s *Service) sessionView(row *assistantmodel.SessionModel, title string) *assistantmodel.SessionView {
	return &assistantmodel.SessionView{
		ID:                  row.ID,
		UserID:              row.UserID,
		Title:               title,
		State:               row.State,
		ActiveDatabaseID:    row.ActiveDatabaseID,
		ActiveSchemaName:    row.ActiveSchemaName,
		SelectedDraftID:     row.SelectedDraftID,
		CompactedThroughSeq: 0,
		ExpiresAt:           row.ExpiresAt.UTC().Format(time.RFC3339),
		Version:             row.Version,
		CreatedAt:           row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:           row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Service) messageView(row *assistantmodel.MessageModel) (*assistantmodel.MessageView, error) {
	content, err := s.openMessageContent(row)
	if err != nil {
		return nil, err
	}
	draft, err := s.openDraft(row)
	if err != nil {
		return nil, err
	}
	return &assistantmodel.MessageView{
		ID:          row.ID,
		SessionID:   row.SessionID,
		Sequence:    row.Sequence,
		Role:        row.Role,
		Capability:  row.Capability,
		State:       row.State,
		Content:     content,
		Citations:   []assistantmodel.CitationView{},
		SQLDraft:    draft,
		FailureCode: row.FailureCode,
		CreatedAt:   row.CreatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func defaultTitle(locale string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		return defaultTitleEN
	}
	return defaultTitleZH
}

func isDefaultTitle(title string) bool {
	trimmed := strings.TrimSpace(title)
	return trimmed == "" || trimmed == defaultTitleZH || trimmed == defaultTitleEN
}

func normalizeOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func firstNonEmpty(values ...*string) string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return strings.TrimSpace(*value)
		}
	}
	return ""
}

func truncateRunes(text string, limit int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}
