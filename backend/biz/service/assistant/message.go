package assistant

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/acorndb/portcullis/backend/biz/service/dbvisibility"
	"github.com/acorndb/portcullis/backend/biz/service/workorders"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	assistantmodel "github.com/acorndb/portcullis/backend/internal/models/assistant"
	"github.com/acorndb/portcullis/backend/internal/models/assistant/help"
	"github.com/acorndb/portcullis/backend/internal/models/workorder"
)

// SendMessage processes one user turn and persists the resulting pair.
func (s *Service) SendMessage(ctx context.Context, actor assistantmodel.Actor, in SendMessageInput) (*assistantmodel.SendMessageResult, error) {
	content := strings.TrimSpace(in.Content)
	if content == "" || len(content) > maxContentBytes {
		return nil, bizerr.Validation("Message content must be non-empty and at most 16384 bytes")
	}
	sess, err := s.loadOwnedSession(ctx, actor.UserID, in.SessionID)
	if err != nil {
		return nil, err
	}
	count, err := s.repo.CountMessages(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	if count+2 > MaxMessagesPerSession {
		return nil, bizerr.SystemCapacityExhausted("单个会话最多 100 条消息，请新建会话继续")
	}
	locale := normalizeLocale(in.OutputLocale)
	emit := func(event string, data any) {
		if in.OnStreamEvent != nil {
			in.OnStreamEvent(StreamEvent{Event: event, Data: data})
		}
	}
	hasInputSQL := strings.TrimSpace(valueOf(in.InputSQL)) != ""
	capability := classifyCapability(content, in.CapabilityHint, hasInputSQL)
	if capability == assistantmodel.CapabilityOutOfScope {
		return nil, bizerr.AssistantOutOfScope("AI 助手只支持平台使用帮助、自然语言生成 SQL、SQL 分析与优化")
	}
	emit("progress", map[string]any{"phase": "preparing"})

	if capability == assistantmodel.CapabilityPlatformHelp {
		return s.runTurn(ctx, actor, sess, in, capability, count == 0, nil, "", nil, locale, emit)
	}

	var databaseID int64
	if in.DatabaseID != nil {
		databaseID = *in.DatabaseID
	}
	if databaseID == 0 && sess.ActiveDatabaseID != nil {
		databaseID = *sess.ActiveDatabaseID
	}
	if databaseID == 0 {
		return s.persistClarify(ctx, actor, sess, in, capability, count == 0, "请先在左上角选择要操作的数据库，再提问。", locale)
	}
	info, err := s.catalog.DatabaseInfo(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	if !actor.IsBuiltinAdmin {
		ok, cerr := dbvisibility.CanQuery(ctx, s.members, s.created, actor.UserID, databaseID)
		if cerr != nil {
			return nil, cerr
		}
		if !ok {
			return nil, bizerr.AssistantDatabaseForbidden()
		}
	}
	schema := firstNonEmpty(in.SchemaName, sess.ActiveSchemaName, stringPtr(info.DefaultSchema))
	targetTable := firstNonEmpty(in.TargetTable)
	if targetTable == "" && !hasInputSQL {
		return s.persistClarify(ctx, actor, sess, in, capability, count == 0, "请先选择目标表，或直接贴入要优化的 SQL。", locale)
	}
	var description *assistantmodel.TableDescription
	if targetTable != "" && schema != "" {
		description, err = s.catalog.Describe(ctx, databaseID, schema, targetTable)
		if err != nil {
			return nil, err
		}
	}
	return s.runTurn(ctx, actor, sess, in, capability, count == 0, info, schema, description, locale, emit)
}

func (s *Service) runTurn(
	ctx context.Context,
	actor assistantmodel.Actor,
	sess *assistantmodel.SessionModel,
	in SendMessageInput,
	capability assistantmodel.Capability,
	firstTurn bool,
	info *assistantmodel.DatabaseInfo,
	schema string,
	description *assistantmodel.TableDescription,
	locale string,
	emit func(string, any),
) (*assistantmodel.SendMessageResult, error) {
	articles := help.RetrieveRelevantArticles(actor, in.Content, "", 4)
	system := help.BuildScopeGateSystemPromptWithLocale(capability, articles, description != nil, locale)
	payload := map[string]any{
		"capability":    capability,
		"output_locale": locale,
		"request":       in.Content,
	}
	if info != nil {
		payload["database"] = map[string]any{
			"name":   info.Name,
			"engine": info.Engine,
			"schema": schema,
		}
	}
	if description != nil {
		payload["table"] = description
	}
	if sql := strings.TrimSpace(valueOf(in.InputSQL)); sql != "" {
		payload["input_sql"] = sql
	}
	if plan := strings.TrimSpace(valueOf(in.ExecutionPlanText)); plan != "" {
		payload["execution_plan"] = plan
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	emit("progress", map[string]any{"phase": "generating"})
	result, err := s.complete(ctx, system, string(raw))
	if err != nil {
		return nil, err
	}
	out := parseSynthesize(result.Content)
	if out.OutOfScope {
		return nil, bizerr.AssistantOutOfScope("AI 助手只支持平台使用帮助、自然语言生成 SQL、SQL 分析与优化")
	}
	reply := strings.TrimSpace(out.AssistantReply)
	if reply == "" {
		reply = strings.TrimSpace(result.Content)
	}

	var draft *assistantmodel.SQLDraftView
	var selectedDraftID *int64
	sqlText := strings.TrimSpace(out.SQL)
	if sqlText != "" && info != nil && !out.NeedsClarify {
		emit("progress", map[string]any{"phase": "validating"})
		draft, selectedDraftID, err = s.prepareDraft(ctx, actor, sess, in, info, schema, sqlText, out)
		if err != nil {
			return nil, err
		}
	}

	citations := help.ResolveCitationsWithLocale(actor, out.CitedArticleIDs, in.Content, locale)
	return s.persistTurn(ctx, actor, sess, in, capability, firstTurn, reply, citations, draft, selectedDraftID, info, schema, locale)
}

func (s *Service) persistClarify(
	ctx context.Context,
	actor assistantmodel.Actor,
	sess *assistantmodel.SessionModel,
	in SendMessageInput,
	capability assistantmodel.Capability,
	firstTurn bool,
	reply string,
	locale string,
) (*assistantmodel.SendMessageResult, error) {
	return s.persistTurn(ctx, actor, sess, in, capability, firstTurn, reply, nil, nil, nil, nil, "", locale)
}

func (s *Service) prepareDraft(
	ctx context.Context,
	actor assistantmodel.Actor,
	sess *assistantmodel.SessionModel,
	in SendMessageInput,
	info *assistantmodel.DatabaseInfo,
	schema, sqlText string,
	out *synthOut,
) (*assistantmodel.SQLDraftView, *int64, error) {
	results, summary, _, err := workorder.RunPrecheck(sqlText, info.Engine)
	if err != nil {
		return nil, nil, bizerr.Validation("模型返回的 SQL 无法解析，请重试或换一种描述")
	}
	readOnly := isReadOnlySQL(sqlText)
	risk := "read_only"
	if !readOnly {
		if workorder.ContainsDDL(results) {
			risk = "ddl"
		} else {
			risk = "dml"
		}
	}
	statementKind := firstKeyword(sqlText)
	mac, err := s.sqlHMAC(sqlText)
	if err != nil {
		return nil, nil, err
	}
	now := s.now().UTC()
	if readOnly {
		draft := &assistantmodel.SQLDraftView{
			SessionID:        sess.ID,
			Revision:         1,
			DatabaseID:       info.ID,
			DatabaseName:     stringPtr(info.Name),
			Engine:           info.Engine,
			SchemaName:       schema,
			StatementKind:    statementKind,
			RiskCategory:     risk,
			SQLText:          sqlText,
			SQLHMAC:          mac,
			Assumptions:      ensureStrings(out.Assumptions),
			NextSteps:        ensureStrings(out.NextSteps),
			SemanticWarnings: ensureStrings(append(out.SemanticWarnings, summary.Hints...)),
			ReferencedTables: referencedTables(sqlText),
			SubmissionState:  "draft",
			Version:          1,
			CreatedAt:        now.Format(time.RFC3339),
			UpdatedAt:        now.Format(time.RFC3339),
		}
		return draft, &draft.ID, nil
	}
	if s.workOrders == nil {
		return nil, nil, bizerr.InvalidState("工单服务未配置，暂时无法生成变更草稿")
	}
	order, err := s.workOrders.CreateDraft(ctx, callerOf(actor), workorders.CreateInput{
		OrderType:  workorder.OrderTypeSQLChange,
		DatabaseID: info.ID,
		Reason:     truncateRunes(in.Content, 200),
		SQLText:    sqlText,
	})
	if err != nil {
		return nil, nil, err
	}
	draft := &assistantmodel.SQLDraftView{
		ID:               order.ID,
		SessionID:        sess.ID,
		Revision:         order.Version,
		DatabaseID:       info.ID,
		DatabaseName:     stringPtr(info.Name),
		Engine:           info.Engine,
		SchemaName:       schema,
		StatementKind:    statementKind,
		RiskCategory:     risk,
		SQLText:          sqlText,
		SQLHMAC:          mac,
		Assumptions:      ensureStrings(out.Assumptions),
		NextSteps:        ensureStrings(out.NextSteps),
		SemanticWarnings: ensureStrings(append(out.SemanticWarnings, summary.Hints...)),
		ReferencedTables: referencedTables(sqlText),
		SubmissionState:  order.State,
		Version:          order.Version,
		CreatedAt:        order.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        order.UpdatedAt.UTC().Format(time.RFC3339),
	}
	return draft, &draft.ID, nil
}

func (s *Service) persistTurn(
	ctx context.Context,
	actor assistantmodel.Actor,
	sess *assistantmodel.SessionModel,
	in SendMessageInput,
	capability assistantmodel.Capability,
	firstTurn bool,
	reply string,
	citations []assistantmodel.CitationView,
	draft *assistantmodel.SQLDraftView,
	selectedDraftID *int64,
	info *assistantmodel.DatabaseInfo,
	schema, locale string,
) (*assistantmodel.SendMessageResult, error) {
	now := s.now().UTC()
	sequence, err := s.repo.MaxSequence(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	userEnv, err := s.sealMessageContent(nil, in.Content)
	if err != nil {
		return nil, err
	}
	assistantEnv, err := s.sealMessageContent(nil, reply)
	if err != nil {
		return nil, err
	}
	userRow := &assistantmodel.MessageModel{
		SessionID: sess.ID, UserID: actor.UserID, Sequence: sequence + 1,
		Role: string(assistantmodel.RoleUser), Capability: string(capability), State: string(assistantmodel.MessageCompleted),
		ContentCiphertext: userEnv.Ciphertext, ContentNonce: userEnv.Nonce,
		ContentKeyID: userEnv.KeyID, ContentAlgorithm: userEnv.Algorithm,
		CreatedAt: now,
	}
	assistantRow := &assistantmodel.MessageModel{
		SessionID: sess.ID, UserID: actor.UserID, Sequence: sequence + 2,
		Role: string(assistantmodel.RoleAssistant), Capability: string(capability), State: string(assistantmodel.MessageCompleted),
		ContentCiphertext: assistantEnv.Ciphertext, ContentNonce: assistantEnv.Nonce,
		ContentKeyID: assistantEnv.KeyID, ContentAlgorithm: assistantEnv.Algorithm,
		CreatedAt: now,
	}
	if draft != nil {
		draft.MessageID = assistantRow.ID
		draft.SessionID = sess.ID
		draft.UpdatedAt = now.Format(time.RFC3339)
		env, derr := s.sealDraft(nil, draft)
		if derr != nil {
			return nil, derr
		}
		assistantRow.DraftCiphertext = env.Ciphertext
		assistantRow.DraftNonce = env.Nonce
		assistantRow.DraftKeyID = &env.KeyID
		assistantRow.DraftAlgorithm = &env.Algorithm
	}
	if err := s.repo.CreateMessage(ctx, userRow); err != nil {
		return nil, err
	}
	if err := s.repo.CreateMessage(ctx, assistantRow); err != nil {
		return nil, err
	}

	title, terr := s.openTitle(sess)
	if terr != nil {
		title = defaultTitle(locale)
	}
	if firstTurn && isDefaultTitle(title) {
		title = truncateRunes(in.Content, 36)
	}
	titleEnv, err := s.sealTitle(sess.ID, title)
	if err != nil {
		return nil, err
	}
	sess.TitleCiphertext = titleEnv.Ciphertext
	sess.TitleNonce = titleEnv.Nonce
	sess.TitleKeyID = titleEnv.KeyID
	sess.TitleAlgorithm = titleEnv.Algorithm
	if info != nil {
		sess.ActiveDatabaseID = &info.ID
	}
	if schema != "" {
		sess.ActiveSchemaName = stringPtr(schema)
	}
	if selectedDraftID != nil {
		sess.SelectedDraftID = selectedDraftID
	}
	sess.UpdatedAt = now
	if err := s.repo.UpdateSession(ctx, sess, sess.Version); err != nil {
		return nil, err
	}

	assistantView := assistantmodel.MessageView{
		SessionID: sess.ID, Sequence: sequence + 2,
		Role: string(assistantmodel.RoleAssistant), Capability: string(capability),
		State: string(assistantmodel.MessageCompleted), Content: reply,
		SQLDraft: draft, CreatedAt: now.Format(time.RFC3339),
	}
	if citations == nil {
		citations = []assistantmodel.CitationView{}
	}
	assistantView.Citations = citations
	userView := assistantmodel.MessageView{
		SessionID: sess.ID, Sequence: sequence + 1,
		Role: string(assistantmodel.RoleUser), Capability: string(capability),
		State: string(assistantmodel.MessageCompleted), Content: in.Content,
		Citations: []assistantmodel.CitationView{}, CreatedAt: now.Format(time.RFC3339),
	}
	return &assistantmodel.SendMessageResult{
		Session:          *s.sessionView(sess, title),
		UserMessage:      userView,
		AssistantMessage: assistantView,
		SQLDraft:         draft,
		ContextCompacted: false,
	}, nil
}

func (s *Service) complete(ctx context.Context, system, user string) (*assistantmodel.ChatResult, error) {
	rows, err := s.repo.EnabledProviders(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if s.fallback != nil {
			return s.providers.Complete(ctx, *s.fallback, system, user)
		}
		return nil, bizerr.AIProviderFailed("尚未配置 AI Provider，请先配置并启用模型服务")
	}
	var lastErr error
	for i := range rows {
		key, kerr := s.openProviderKey(&rows[i])
		if kerr != nil {
			lastErr = kerr
			continue
		}
		res, cerr := s.providers.Complete(ctx, assistantmodel.ProviderEndpoint{
			ID: rows[i].ID, Name: rows[i].Name, BaseURL: rows[i].BaseURL,
			ModelName: rows[i].ModelName, APIKey: key,
		}, system, user)
		if cerr == nil {
			return res, nil
		}
		lastErr = cerr
	}
	if lastErr == nil {
		lastErr = bizerr.AIProviderFailed("没有可用的 AI Provider")
	}
	return nil, bizerr.AIProviderFailed("AI Provider 调用失败，请检查 Provider 配置或稍后重试")
}

func (s *Service) openProviderKey(row *assistantmodel.ProviderModel) (string, error) {
	if len(row.APIKeyCiphertext) == 0 {
		return "", nil
	}
	alg := ""
	if row.APIKeyAlgorithm != nil {
		alg = *row.APIKeyAlgorithm
	}
	keyID := ""
	if row.APIKeyKeyID != nil {
		keyID = *row.APIKeyKeyID
	}
	plain, err := s.crypter.OpenColumn(crypto.PurposeProviderSecret, crypto.ColumnRef{
		Table: "t_ai_providers", PrimaryKey: row.ID, Column: "api_key",
	}, crypto.Envelope{
		Ciphertext: row.APIKeyCiphertext,
		Nonce:      row.APIKeyNonce,
		KeyID:      keyID,
		Algorithm:  alg,
	})
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) sqlHMAC(sqlText string) (string, error) {
	mac, err := s.crypter.HMAC("sql_fingerprint", []byte(sqlText))
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(mac), nil
}

func classifyCapability(content, hint string, hasInputSQL bool) assistantmodel.Capability {
	if hasInputSQL {
		return assistantmodel.CapabilitySQLOptimize
	}
	switch assistantmodel.Capability(strings.TrimSpace(hint)) {
	case assistantmodel.CapabilitySQLOptimize, assistantmodel.CapabilitySQLGenerate, assistantmodel.CapabilityPlatformHelp:
		return assistantmodel.Capability(strings.TrimSpace(hint))
	case assistantmodel.CapabilityOutOfScope:
		return assistantmodel.CapabilityOutOfScope
	}
	low := strings.ToLower(content)
	if containsAny(low, "优化", "slow", "explain", "rewrite", "索引", "执行计划") {
		return assistantmodel.CapabilitySQLOptimize
	}
	if containsAny(low, "生成", "写一条", "select ", "insert ", "update ", "delete ", "create ", "alter ") {
		return assistantmodel.CapabilitySQLGenerate
	}
	return assistantmodel.CapabilityPlatformHelp
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func normalizeLocale(raw string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "en") {
		return "en-US"
	}
	return "zh-CN"
}

func isReadOnlySQL(sqlText string) bool {
	switch firstKeyword(sqlText) {
	case "select", "with", "show", "explain", "desc", "describe":
		return true
	default:
		return false
	}
}

func firstKeyword(sqlText string) string {
	text := strings.TrimSpace(sqlText)
	for text != "" {
		switch {
		case strings.HasPrefix(text, "--"), strings.HasPrefix(text, "#"):
			if idx := strings.IndexByte(text, '\n'); idx >= 0 {
				text = strings.TrimSpace(text[idx+1:])
				continue
			}
			text = ""
		case strings.HasPrefix(text, "/*"):
			if idx := strings.Index(text, "*/"); idx >= 0 {
				text = strings.TrimSpace(text[idx+2:])
				continue
			}
			text = ""
		}
		break
	}
	if text == "" {
		return ""
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(strings.Trim(fields[0], "`\"();"))
}

func referencedTables(sqlText string) []string {
	return []string{}
}

func callerOf(actor assistantmodel.Actor) workorders.Caller {
	return workorders.Caller{UserID: actor.UserID, IsAdmin: actor.IsBuiltinAdmin}
}

func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func stringPtr(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func ensureStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
