namespace go diagnostics

// SQL performance diagnostics on /api/v1, scoped to one database.
//
// The read surface is available to every user who can query the database
// (t_database_members.can_query or creator/owner). Collection configuration
// and manual snapshots stay on the admin-only operations of the same domain.
// Values mirror the diagnostics service views one-for-one; timestamps are
// RFC3339 strings.

struct DatabaseDiagnosticStatus {
  1: i64 database_id
  2: bool enabled
  3: string state
  4: string probe_state
  5: optional string last_collected_at
  6: optional string last_probe_at
  7: i32 interval_seconds
  8: i32 effective_interval_seconds
}

struct LoadBucketPoint {
  1: string bucket_start
  2: string bucket_end
  3: double total_exec_time_ms
  4: i64 calls
  5: double avg_exec_time_ms
  6: bool reset_detected
}

struct TopStatementItem {
  1: i64 statement_id
  2: string engine_fingerprint
  3: string database_or_schema
  4: optional string template_preview
  5: i64 calls
  6: double total_exec_time_ms
  7: double avg_exec_time_ms
  8: double share_of_total_time
}

struct ScatterPoint {
  1: i64 statement_id
  2: string engine_fingerprint
  3: string database_or_schema
  4: i64 calls
  5: double avg_exec_time_ms
  6: double total_exec_time_ms
  7: i64 rows_examined_or_shared_blks_read
}

struct HeatmapBucketCell {
  1: string bucket_start
  2: double total_exec_time_ms
  3: i64 calls
  4: bool unobserved_below_top_n
}

struct HeatmapSeries {
  1: i64 statement_id
  2: string engine_fingerprint
  3: string database_or_schema
  4: list<HeatmapBucketCell> buckets
}

struct RegressionItem {
  1: i64 statement_id
  2: string engine_fingerprint
  3: string database_or_schema
  4: i64 baseline_calls
  5: double baseline_avg_ms
  6: i64 current_calls
  7: double current_avg_ms
  8: double delta_avg_ms
  9: optional double regression_ratio
  10: bool insufficient_samples
}

struct NewHighLoadItem {
  1: i64 statement_id
  2: string engine_fingerprint
  3: string database_or_schema
  4: i64 current_calls
  5: double current_total_ms
  6: double current_avg_ms
  7: string unobserved_note
}

struct StatementRow {
  1: i64 statement_id
  2: string engine_fingerprint
  3: optional string portcullis_fingerprint
  4: string database_or_schema
  5: string template_status
  6: optional string template_preview
  7: i64 calls
  8: double total_exec_time_ms
  9: double avg_exec_time_ms
  10: i64 rows_examined_or_shared_blks_read
  11: i64 rows_sent_or_rows_returned
  12: double lock_time_ms_or_temp_blks_written
  13: double share_of_total_time
  14: string coverage_mode
  15: string first_seen_at
  16: string last_seen_at
}

// DiagnosticsOverview is the six-chart overview plus the sortable statement
// table for one time window.
struct DiagnosticsOverview {
  1: i64 database_id
  2: string engine
  3: string compatibility_mode
  4: string probe_state
  5: string state
  6: string coverage_mode
  7: string from
  8: string to
  9: optional string compare_from
  10: optional string compare_to
  11: optional string last_collected_at
  12: i32 snapshot_count
  13: list<LoadBucketPoint> load_trend
  14: list<TopStatementItem> top_statements
  15: list<ScatterPoint> scatter_points
  16: list<HeatmapSeries> heatmap
  17: list<RegressionItem> regressions
  18: list<NewHighLoadItem> new_high_load
  19: list<StatementRow> statements
}

struct StatementTrendPoint {
  1: string bucket_start
  2: string bucket_end
  3: i64 calls
  4: double avg_exec_time_ms
  5: double total_exec_time_ms
  6: bool reset_detected
  7: bool unobserved_below_top_n
}

struct StatementCostPoint {
  1: string bucket_start
  2: string bucket_end
  3: i64 rows_examined_or_shared_blks_read
  4: i64 rows_sent_or_rows_returned
  5: double lock_time_ms_or_temp_blks_written
  6: optional i64 shared_blks_hit
}

struct WindowMetrics {
  1: string from
  2: string to
  3: i32 bucket_count
  4: i64 calls
  5: double total_exec_time_ms
  6: double avg_exec_time_ms
}

struct CandidateOrderItem {
  1: i64 change_order_id
  2: string display_no
  3: string title
  4: string state
  5: string executed_at
  6: string relation_hint
  7: optional i64 confirmed_link_id
}

// OrderComparison is the before/after window around the linked change order.
struct OrderComparison {
  1: optional i64 linked_change_order_id
  2: optional string linked_order_display_no
  3: optional string relation_kind
  4: optional string reference_executed_at
  5: bool insufficient_samples
  6: optional WindowMetrics before_window
  7: optional WindowMetrics after_window
  8: list<CandidateOrderItem> candidate_orders_in_window
}

// DiagnosticStatementDetail is the drill-down: summary, template and three
// chart series plus the linked-order comparison.
struct DiagnosticStatementDetail {
  1: i64 statement_id
  2: i64 database_id
  3: string engine
  4: string compatibility_mode
  5: string engine_fingerprint
  6: optional string portcullis_fingerprint
  7: string database_or_schema
  8: string template_status
  9: optional string template_sql
  10: optional string template_note
  11: string coverage_mode
  12: string from
  13: string to
  14: StatementRow summary
  15: map<string, string> cost_unit_notes
  16: list<StatementTrendPoint> trend_series
  17: list<StatementCostPoint> cost_series
  18: OrderComparison order_comparison
}

struct DatabaseDiagnosticConfig {
  1: i64 database_id
  2: bool enabled
  3: i32 interval_seconds
  4: i32 effective_interval_seconds
  5: i32 top_n
  6: string state
  7: string last_probe_state
  8: optional string last_probe_at
  9: optional string last_collected_at
  10: i32 consecutive_failures
  11: optional string paused_reason
  12: i64 version
  13: string updated_at
}

struct DiagnosticSnapshotSummary {
  1: i64 snapshot_id
  2: i64 database_id
  3: string trigger_kind
  4: string probe_state
  5: i32 statement_count
  6: i32 duration_ms
  7: bool reset_detected
  8: bool gap_detected
  9: string sampled_at
}

struct DiagnosticOrderLink {
  1: i64 id
  2: i64 database_id
  3: i64 statement_id
  4: optional i64 target_statement_id
  5: i64 change_order_id
  6: string order_display_no
  7: string relation_kind
  8: optional string order_executed_at
  9: i64 confirmed_by_user_id
  10: string created_at
}

// ---- Requests and responses ---------------------------------------------

struct GetDatabaseDiagnosticStatusRequest {
  1: i64 database_id (api.path="database_id")
}

struct GetDatabaseDiagnosticStatusResponse {
  1: DatabaseDiagnosticStatus status
}

struct GetDatabaseDiagnosticsOverviewRequest {
  1: i64 database_id (api.path="database_id")
  2: optional string from (api.query="from")
  3: optional string to (api.query="to")
  4: optional string compare_from (api.query="compare_from")
  5: optional string compare_to (api.query="compare_to")
  6: optional string sort_by (api.query="sort_by")
  7: optional i32 limit (api.query="limit")
}

struct GetDatabaseDiagnosticsOverviewResponse {
  1: DiagnosticsOverview overview
}

struct GetDatabaseDiagnosticStatementRequest {
  1: i64 database_id (api.path="database_id")
  2: i64 statement_id (api.path="statement_id")
  3: optional string from (api.query="from")
  4: optional string to (api.query="to")
}

struct GetDatabaseDiagnosticStatementResponse {
  1: DiagnosticStatementDetail statement
}

struct ConfirmDatabaseDiagnosticOrderLinkRequest {
  1: i64 database_id (api.path="database_id")
  2: i64 statement_id (api.path="statement_id")
  3: i64 change_order_id (api.body="change_order_id")
  4: string relation_kind (api.body="relation_kind")
  5: optional i64 target_statement_id (api.body="target_statement_id")
}

struct ConfirmDatabaseDiagnosticOrderLinkResponse {
  1: DiagnosticOrderLink link
}

struct GetDatabaseDiagnosticConfigRequest {
  1: i64 database_id (api.path="database_id")
}

struct GetDatabaseDiagnosticConfigResponse {
  1: DatabaseDiagnosticConfig config
}

struct UpdateDatabaseDiagnosticConfigRequest {
  1: i64 database_id (api.path="database_id")
  2: bool enabled (api.body="enabled")
  3: i32 interval_seconds (api.body="interval_seconds")
  4: i32 top_n (api.body="top_n")
  5: optional bool resume_from_pause (api.body="resume_from_pause")
  6: optional string if_match (api.header="If-Match")
}

struct UpdateDatabaseDiagnosticConfigResponse {
  1: DatabaseDiagnosticConfig config
}

struct TriggerDatabaseDiagnosticSnapshotRequest {
  1: i64 database_id (api.path="database_id")
}

struct TriggerDatabaseDiagnosticSnapshotResponse {
  1: DiagnosticSnapshotSummary snapshot
}

service DiagnosticsService {
  GetDatabaseDiagnosticStatusResponse GetDatabaseDiagnosticStatus(1: GetDatabaseDiagnosticStatusRequest req) (api.get="/api/v1/databases/:database_id/diagnostics/status")
  GetDatabaseDiagnosticsOverviewResponse GetDatabaseDiagnosticsOverview(1: GetDatabaseDiagnosticsOverviewRequest req) (api.get="/api/v1/databases/:database_id/diagnostics/overview")
  GetDatabaseDiagnosticStatementResponse GetDatabaseDiagnosticStatement(1: GetDatabaseDiagnosticStatementRequest req) (api.get="/api/v1/databases/:database_id/diagnostics/statements/:statement_id")
  ConfirmDatabaseDiagnosticOrderLinkResponse ConfirmDatabaseDiagnosticOrderLink(1: ConfirmDatabaseDiagnosticOrderLinkRequest req) (api.post="/api/v1/databases/:database_id/diagnostics/statements/:statement_id/order-links")
  GetDatabaseDiagnosticConfigResponse GetDatabaseDiagnosticConfig(1: GetDatabaseDiagnosticConfigRequest req) (api.get="/api/v1/databases/:database_id/diagnostics/config")
  UpdateDatabaseDiagnosticConfigResponse UpdateDatabaseDiagnosticConfig(1: UpdateDatabaseDiagnosticConfigRequest req) (api.put="/api/v1/databases/:database_id/diagnostics/config")
  TriggerDatabaseDiagnosticSnapshotResponse TriggerDatabaseDiagnosticSnapshot(1: TriggerDatabaseDiagnosticSnapshotRequest req) (api.post="/api/v1/databases/:database_id/diagnostics/snapshots")
}
