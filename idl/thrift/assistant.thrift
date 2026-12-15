namespace go assistant

// Database AI assistant on /api/v1.
//
// Session-scoped conversational surface: platform help, natural-language SQL
// generation, and SQL analysis/optimization. The assistant never executes SQL;
// DML/DDL drafts can only leave the session through the formal precheck and
// change-order submission gates. Timestamps are RFC3339 strings.

struct AssistantCitation {
  1: string citation_id
  2: string title
  3: string source_ref
  4: string route_path (api.nullable = "true")
}

struct AssistantSqlDraft {
  1: i64 id
  2: i64 session_id
  3: i64 message_id
  4: i64 revision
  5: i64 database_id
  6: string database_name (api.nullable = "true")
  8: string engine
  9: string schema_name
  10: string statement_kind
  11: string risk_category
  12: string sql_text
  13: string sql_hmac
  14: list<string> assumptions
  15: list<string> next_steps
  16: list<string> semantic_warnings
  17: list<string> referenced_tables
  18: string submission_state
  19: i64 ephemeral_run_id (api.nullable = "true")
  20: i64 submitted_order_id (api.nullable = "true")
  21: string submitted_order_display_no (api.nullable = "true")
  22: i64 version
  23: string created_at
  24: string updated_at
}

struct AssistantMessage {
  1: i64 id
  2: i64 session_id
  3: i64 sequence
  4: string role
  5: string capability
  6: string state
  7: string content
  8: list<AssistantCitation> citations
  9: AssistantSqlDraft sql_draft (api.nullable = "true")
  10: i32 failure_code (api.nullable = "true")
  11: string created_at
}

struct AssistantSession {
  1: i64 id
  2: i64 user_id
  3: string title
  4: string state
  5: i64 active_database_id (api.nullable = "true")
  7: string active_schema_name (api.nullable = "true")
  8: i64 selected_draft_id (api.nullable = "true")
  9: i64 compacted_through_seq
  10: string expires_at
  11: i64 version
  12: string created_at
  13: string updated_at
}

struct AssistantSessionDetail {
  1: AssistantSession session
  2: list<AssistantMessage> messages
  3: list<AssistantSqlDraft> drafts
}

struct AssistantSendResult {
  1: AssistantSession session
  2: AssistantMessage user_message
  3: AssistantMessage assistant_message
  4: AssistantSqlDraft sql_draft (api.nullable = "true")
  5: bool context_compacted
}

struct AssistantPrecheckResult {
  1: AssistantSqlDraft draft
  2: i64 ephemeral_run_id
  3: string result_ref
}

// AssistantSubmittedOrder is the committed change order after the submission gate.
struct AssistantSubmittedOrder {
  1: i64 id
  2: string display_number
  3: string state
}

struct AssistantPageInfo {
  1: string next_cursor (api.nullable = "true")
  2: bool has_more
}

// ---- Requests and responses ---------------------------------------------

struct ListAssistantSessionsRequest {
  1: optional i32 limit (api.query = "limit")
  2: optional string after (api.query = "after")
}

struct ListAssistantSessionsResponse {
  1: list<AssistantSession> items
  2: AssistantPageInfo page
}

struct CreateAssistantSessionRequest {
  1: optional string title (api.body = "title")
  2: optional i64 active_database_id (api.body = "active_database_id", api.nullable = "true")
  4: optional string active_schema_name (api.body = "active_schema_name", api.nullable = "true")
}

struct GetAssistantSessionRequest {
  1: i64 session_id (api.path = "session_id")
}

struct DeleteAssistantSessionRequest {
  1: i64 session_id (api.path = "session_id")
  2: string if_match (api.header = "If-Match")
}

struct EmptyAssistantResponse {}

struct SendAssistantMessageRequest {
  1: i64 session_id (api.path = "session_id")
  2: string content (api.body = "content")
  3: optional string capability_hint (api.body = "capability_hint")
  4: optional string output_locale (api.body = "output_locale")
  5: optional i64 database_id (api.body = "database_id", api.nullable = "true")
  7: optional string schema_name (api.body = "schema_name", api.nullable = "true")
  8: optional string target_table (api.body = "target_table", api.nullable = "true")
  9: optional i64 selected_draft_id (api.body = "selected_draft_id", api.nullable = "true")
  10: optional string input_sql (api.body = "input_sql", api.nullable = "true")
  11: optional string execution_plan_text (api.body = "execution_plan_text", api.nullable = "true")
}

struct CancelAssistantMessageStreamRequest {
  1: i64 session_id (api.path = "session_id")
  2: i64 message_id (api.path = "message_id")
}

struct PrecheckAssistantSqlDraftRequest {
  1: i64 session_id (api.path = "session_id")
  2: i64 draft_id (api.path = "draft_id")
  4: i64 revision (api.body = "revision")
  5: string sql_hmac (api.body = "sql_hmac")
  6: optional string output_locale (api.body = "output_locale")
  7: string idempotency_key (api.header = "Idempotency-Key")
}

struct SubmitAssistantSqlDraftOrderRequest {
  1: i64 session_id (api.path = "session_id")
  2: i64 draft_id (api.path = "draft_id")
  4: i64 run_id (api.body = "run_id")
  5: i64 revision (api.body = "revision")
  6: string sql_hmac (api.body = "sql_hmac")
  7: string title (api.body = "title")
  8: optional string description (api.body = "description", api.nullable = "true")
  9: optional string requested_scheduled_for (api.body = "requested_scheduled_for", api.nullable = "true")
  10: optional bool rollback_enabled (api.body = "rollback_enabled", api.nullable = "true")
  11: string idempotency_key (api.header = "Idempotency-Key")
}

service AssistantService {
  ListAssistantSessionsResponse ListAssistantSessions(1: ListAssistantSessionsRequest req) (api.get = "/api/v1/ai-assistant/sessions")
  AssistantSession CreateAssistantSession(1: CreateAssistantSessionRequest req) (api.post = "/api/v1/ai-assistant/sessions")
  AssistantSessionDetail GetAssistantSession(1: GetAssistantSessionRequest req) (api.get = "/api/v1/ai-assistant/sessions/:session_id")
  EmptyAssistantResponse DeleteAssistantSession(1: DeleteAssistantSessionRequest req) (api.delete = "/api/v1/ai-assistant/sessions/:session_id")
  AssistantSendResult SendAssistantMessage(1: SendAssistantMessageRequest req) (api.post = "/api/v1/ai-assistant/sessions/:session_id/messages")
  AssistantMessage CancelAssistantMessageStream(1: CancelAssistantMessageStreamRequest req) (api.post = "/api/v1/ai-assistant/sessions/:session_id/messages/:message_id/cancellation")
  AssistantPrecheckResult PrecheckAssistantSqlDraft(1: PrecheckAssistantSqlDraftRequest req) (api.post = "/api/v1/ai-assistant/sessions/:session_id/drafts/:draft_id/prechecks")
  AssistantSubmittedOrder SubmitAssistantSqlDraftOrder(1: SubmitAssistantSqlDraftOrderRequest req) (api.post = "/api/v1/ai-assistant/sessions/:session_id/drafts/:draft_id/order-submissions")
}
