namespace go workorders

// Unified work-order surface.
//
// The contract is split into a type-agnostic core (header, state, approval
// chain, allowed actions) and type-specific payload fields. `order_type` is
// the only discriminator: optional groups are populated for the matching
// type and stay unset otherwise. Do not add per-type endpoint families.
//
// Approval steps are shared by every order type: `scope=order` covers export
// approvals, `scope=stage` covers SQL-change stage approvals.
//
// Lifecycle: every order starts as `state=draft`. A draft is editable, has no
// display_number and no approval steps. The submission endpoint transitions the
// same row to `pending_approval` (assigns display_number, freezes the latest
// precheck, creates approval steps); there is no second order row.
//
// Precheck results live in t_sql_ticket_precheck; the order only keeps the
// ordered precheck ids in attributes.precheck_ids. The last id is the current
// result shown on the detail page; submission appends a frozen one.

struct PageInfo {
  1: optional string next_cursor
  2: bool has_more
}

// WorkOrderDatabase is the submit-time database snapshot frozen on the order.
struct WorkOrderDatabase {
  1: i64 id
  2: string name
  3: string engine
}

// ApprovalActor is one candidate approver frozen when the step was created.
struct ApprovalActor {
  1: i64 user_id
  2: string username
  3: string display_name
  4: optional string role
}

// ApprovalStep is one approval level. `scope` is `order` or `stage`;
// `stage_position` is set only for stage-scoped steps.
struct ApprovalStep {
  1: string scope
  2: optional i32 stage_position
  3: i32 position
  4: string state
  5: list<ApprovalActor> actors
  6: optional string decided_at
  7: optional string decided_by_display_name
  8: optional string decision
  9: optional string comment
}

// WorkOrderSummary is the list row projection. display_number is unset for
// drafts; updated_at carries the last draft save and equals created_at for
// submitted orders.
struct WorkOrderSummary {
  1: i64 id
  2: optional string display_number
  3: string order_type
  4: optional string sql_kind
  5: string state
  6: optional WorkOrderDatabase primary_database
  7: string submitter_username
  8: string submitter_display_name
  9: string created_at
  10: optional string end_time
  11: optional ApprovalStep current_step
  12: string updated_at
}

// ReviewSummary is the latest precheck aggregate shown on the detail page.
// hints carries the distinct warning titles rendered as chips next to the
// summary, so the detail page does not need the paged per-statement view.
struct ReviewSummary {
  1: i32 statement_count
  2: i32 finding_count
  3: i32 blocking_count
  4: i32 warning_count
  5: list<string> hints
}

// ExportArtifact is the generated export file. The bytes are served by
// GET /api/v1/work-orders/:work_order_id/file, not by this JSON contract.
struct ExportArtifact {
  1: string file_name
  2: i64 row_count
  3: i64 size_bytes
  4: string created_at
  5: optional string expires_at
}

// WorkOrderDetail is the single detail projection for every order type and
// every state, including drafts (draft detail feeds the edit form).
struct WorkOrderDetail {
  1: i64 id
  2: optional string display_number
  3: string order_type
  4: optional string sql_kind
  5: string state
  6: string reason
  7: list<WorkOrderDatabase> databases
  8: i64 submitter_user_id
  9: string submitter_username
  10: string submitter_display_name
  11: optional string scheduled_at
  12: optional string sql_text
  13: optional bool has_ddl
  14: optional ReviewSummary review
  15: optional ExportArtifact export
  16: optional i64 source_order_id
  17: list<ApprovalStep> approval_steps
  18: list<string> actions
  19: i64 version
  20: string created_at
  21: optional string end_time
  22: string updated_at
}

struct ListWorkOrdersRequest {
  1: optional string scope (api.query="scope")
  2: optional string order_type (api.query="order_type")
  3: optional string state (api.query="state")
  4: optional string sql_kind (api.query="sql_kind")
  5: optional i64 database_id (api.query="database_id")
  6: optional string q (api.query="q")
  7: optional i32 limit (api.query="limit")
  8: optional string after (api.query="after")
}

struct ListWorkOrdersResponse {
  1: list<WorkOrderSummary> items
  2: PageInfo page
}

struct GetWorkOrderRequest {
  1: i64 work_order_id (api.path="work_order_id")
}

struct GetWorkOrderResponse {
  1: WorkOrderDetail order
}

// CreateWorkOrderRequest creates a draft. Only order_type and database_id are
// required so the form can be saved half-finished; submission performs the
// full validation. database_access orders are not accepted yet.
struct CreateWorkOrderRequest {
  1: string order_type (api.body="order_type")
  2: i64 database_id (api.body="database_id")
  3: optional string reason (api.body="reason")
  4: optional string sql_text (api.body="sql_text")
  5: optional string scheduled_at (api.body="scheduled_at")
}

struct CreateWorkOrderResponse {
  1: WorkOrderDetail order
}

// UpdateWorkOrderRequest replaces a draft. The If-Match version guards
// concurrent saves from two tabs.
struct UpdateWorkOrderRequest {
  1: i64 work_order_id (api.path="work_order_id")
  2: string order_type (api.body="order_type")
  3: i64 database_id (api.body="database_id")
  4: optional string reason (api.body="reason")
  5: optional string sql_text (api.body="sql_text")
  6: optional string scheduled_at (api.body="scheduled_at")
  7: optional string if_match (api.header="If-Match")
}

struct UpdateWorkOrderResponse {
  1: WorkOrderDetail order
}

// SubmitWorkOrderRequest runs the full validation, the review engine and the
// approval-step creation for a draft. Repeating it after the row left `draft`
// returns a version conflict instead of creating another order.
struct SubmitWorkOrderRequest {
  1: i64 work_order_id (api.path="work_order_id")
}

struct SubmitWorkOrderResponse {
  1: WorkOrderDetail order
}

struct DeleteWorkOrderRequest {
  1: i64 work_order_id (api.path="work_order_id")
}

struct DeleteWorkOrderResponse {
}

// PrecheckWorkOrderRequest runs the review engine for a draft and persists the
// result, so reopening the order detail always shows the review it was judged
// by. The request also stores the submitted SQL on the draft, keeping the
// persisted findings consistent with the draft content. Submitted orders are
// frozen: running a precheck on them is rejected.
//
// The interactive response is capped at the first 200 statements; the rest are
// paged through ListWorkOrderPrecheckResults.
struct PrecheckWorkOrderRequest {
  1: i64 work_order_id (api.body="work_order_id")
  2: string sql_text (api.body="sql_text")
}

struct WorkOrderReviewFinding {
  1: string id
  2: i32 stage_position
  3: i32 statement_ordinal
  4: string statement_kind
  5: string severity
  6: string category
  7: string rule_code
  8: string title
  9: string message
  10: optional string suggestion
}

struct PrecheckStatement {
  1: i32 statement_ordinal
  2: string statement_kind
  3: bool blocked
  4: list<WorkOrderReviewFinding> findings
}

struct PrecheckWorkOrderResponse {
  1: list<PrecheckStatement> statements
  2: ReviewSummary summary
  3: bool truncated
  4: i64 precheck_id
}

// WorkOrderPrecheckResult is one persisted precheck run. The order stores the
// ordered ids in attributes.precheck_ids, so callers read the runs through the
// endpoint below without knowing the ids; the last entry is the current one.
struct WorkOrderPrecheckResult {
  1: i64 precheck_id
  2: string sql_hash
  3: bool frozen
  4: ReviewSummary summary
  5: list<PrecheckStatement> statements
  6: string created_at
}

struct GetWorkOrderPrecheckResultsRequest {
  1: i64 work_order_id (api.path="work_order_id")
}

struct GetWorkOrderPrecheckResultsResponse {
  1: list<WorkOrderPrecheckResult> results
}

struct DecideWorkOrderRequest {
  1: i64 work_order_id (api.path="work_order_id")
  2: string decision (api.body="decision")
  3: optional string comment (api.body="comment")
}

struct DecideWorkOrderResponse {
  1: WorkOrderDetail order
}

// WorkOrderSummaryRequest returns the caller's pending-work counters for the
// home page: orders waiting for their approval and orders they submitted that
// are waiting for execution.
struct GetWorkOrderSummaryRequest {
}

struct GetWorkOrderSummaryResponse {
  1: i32 pending_approval_count
  2: i32 pending_execution_count
}

service WorkOrderService {
  ListWorkOrdersResponse ListWorkOrders(1: ListWorkOrdersRequest req) (api.get="/api/v1/work-orders")
  GetWorkOrderResponse GetWorkOrder(1: GetWorkOrderRequest req) (api.get="/api/v1/work-orders/:work_order_id")
  CreateWorkOrderResponse CreateWorkOrder(1: CreateWorkOrderRequest req) (api.post="/api/v1/work-orders")
  UpdateWorkOrderResponse UpdateWorkOrder(1: UpdateWorkOrderRequest req) (api.put="/api/v1/work-orders/:work_order_id")
  SubmitWorkOrderResponse SubmitWorkOrder(1: SubmitWorkOrderRequest req) (api.post="/api/v1/work-orders/:work_order_id/submission")
  DeleteWorkOrderResponse DeleteWorkOrder(1: DeleteWorkOrderRequest req) (api.delete="/api/v1/work-orders/:work_order_id")
  PrecheckWorkOrderResponse PrecheckWorkOrder(1: PrecheckWorkOrderRequest req) (api.post="/api/v1/work-order/prechecks")
  GetWorkOrderPrecheckResultsResponse GetWorkOrderPrecheckResults(1: GetWorkOrderPrecheckResultsRequest req) (api.get="/api/v1/work-orders/:work_order_id/precheck-results")
  DecideWorkOrderResponse DecideWorkOrder(1: DecideWorkOrderRequest req) (api.post="/api/v1/work-orders/:work_order_id/approval")
  GetWorkOrderSummaryResponse GetWorkOrderSummary(1: GetWorkOrderSummaryRequest req) (api.get="/api/v1/work-order/summary")
}
