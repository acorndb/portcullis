namespace go databases

// DatabaseSummary is the list-row and detail projection of a database.
struct DatabaseSummary {
  1: i64 id
  2: string name
  3: string engine
  4: string compatibility_mode
  5: string deployment_kind
  6: string host
  7: i32 port
  8: optional string database_name
  9: bool enabled
  10: map<string, bool> credential_status
  11: bool tls_verified
  12: i64 referenced_by_flow_count
  13: i64 version
  14: string created_at
  15: string updated_at
  16: optional DatabaseOwner owner
  17: optional string business_level
  18: optional string environment
  19: bool can_query
  20: bool can_export
  21: optional string last_used_at
  22: optional i64 table_count
  23: optional string engine_version
}

struct PageInfo {
  1: optional string next_cursor
  2: bool has_more
}

struct ListDatabasesRequest {
  1: optional string q (api.query="q")
  2: optional i32 limit (api.query="limit")
  3: optional string after (api.query="after")
}

struct ListDatabasesResponse {
  1: list<DatabaseSummary> items
  2: PageInfo page
}

struct GetDatabaseRequest {
  1: i64 database_id (api.path="database_id")
}

// DatabaseProfile is the database-detail metadata; every field stays null until
// collection/CMDB integration populates it.
struct DatabaseProfile {
  1: optional string business_level
  2: optional string environment
  3: optional string charset_name
  4: optional string collation_name
  5: optional string instance_id
  6: optional string region
  7: optional string idc
  8: optional string deployment
  9: optional string zone
  10: optional string binlog_status
  11: optional string sync_mode
  12: optional string expires_at
  13: i64 version
}

struct GetDatabaseResponse {
  1: DatabaseSummary database
  2: optional DatabaseProfile profile
}

// DatabaseOwner is the catalog owner snapshot shown on the database-first
// surfaces; null until ownership is recorded.
struct DatabaseOwner {
  1: i64 user_id
  2: string display_name
  3: string username
  4: string created_at
}

// DatabaseTable is one catalog table with its latest collected statistics;
// the statistic fields are null until the collector has run.
struct DatabaseTable {
  1: string name
  2: optional i64 row_count
  3: optional i64 size_bytes
  4: optional string last_changed_at
}

struct ListDatabaseTablesRequest {
  1: i64 database_id (api.path="database_id")
  2: optional i32 limit (api.query="limit")
  3: optional string after (api.query="after")
}

struct ListDatabaseTablesResponse {
  1: list<DatabaseTable> items
  2: PageInfo page
}

// DatabaseMember is one query grant on the database; source records how the
// grant originated (creator | owner | admin).
struct DatabaseMember {
  1: i64 user_id
  2: string display_name
  3: string username
  4: string source
  5: bool can_query
  6: optional string granted_at
}

struct ListDatabaseMembersRequest {
  1: i64 database_id (api.path="database_id")
}

struct ListDatabaseMembersResponse {
  1: list<DatabaseMember> items
  2: optional DatabaseOwner owner
}

struct CreateDatabaseMemberRequest {
  1: i64 database_id (api.path="database_id")
  2: i64 user_id (api.body="user_id")
}

struct CreateDatabaseMemberResponse {
  1: DatabaseMember member
}

struct DeleteDatabaseMemberRequest {
  1: i64 database_id (api.path="database_id")
  2: i64 user_id (api.path="user_id")
}

struct DeleteDatabaseMemberResponse {
}

// ---- SQL query surface ---------------------------------------------------
// Metadata reads, SQL execution and result paging against one database. The
// flow/session vocabulary stays internal: the server manages one
// database-scoped session per user, so the client never sends or receives a
// session id.

// QuerySchema is one schema (database) visible on the target instance.
struct QuerySchema {
  1: string name
}

struct ListQuerySchemasRequest {
  1: i64 database_id (api.path="database_id")
}

struct ListQuerySchemasResponse {
  1: list<QuerySchema> items
}

// QueryTable is one relation in a schema.
struct QueryTable {
  1: string schema_name
  2: string table_name
  3: string relation_kind
}

struct ListQueryTablesRequest {
  1: i64 database_id (api.path="database_id")
  2: string schema_name (api.query="schema_name")
}

struct ListQueryTablesResponse {
  1: list<QueryTable> items
}

// QueryColumn is one column with its live masked flag (evaluated against the
// sensitive-column vocabulary on every read).
struct QueryColumn {
  1: string schema_name
  2: string table_name
  3: string column_name
  4: i32 ordinal
  5: string data_type
  6: bool nullable
  7: bool masked
  8: string column_key
  9: string column_default
  10: string extra
  11: string comment
}

// QueryIndex is one index of the table. Expression key parts are counted
// rather than exposed as text (the raw definition stays behind the provider
// metadata boundary).
struct QueryIndex {
  1: string name
  2: bool unique
  3: bool primary
  4: list<string> columns
  5: list<string> included_columns
  6: i32 expression_count
  7: list<i32> prefix_lengths
}

// QueryTableDetail is the table inspector payload: columns (with their live
// masked flags) and indexes in one read.
struct QueryTableDetail {
  1: string schema_name
  2: string table_name
  3: list<QueryColumn> columns
  4: list<QueryIndex> indexes
}

struct GetQueryTableRequest {
  1: i64 database_id (api.path="database_id")
  2: string table_name (api.path="table_name")
  3: string schema_name (api.query="schema_name")
}

// ExecuteQueryRequest is a semicolon-separated batch of pure SELECT statements
// (at most 16; the result is the last statement's result set).
struct ExecuteQueryRequest {
  1: i64 database_id (api.path="database_id")
  2: string schema_name (api.body="schema_name")
  3: string sql (api.body="sql")
  4: optional i32 timeout_ms (api.body="timeout_ms")
  5: optional i32 page_size (api.body="page_size")
}

struct QueryResultColumn {
  1: string name
  2: string type
}

// QueryResultPage is the first or next result page. rows_json is the JSON
// encoding of the row array: thrift has no arbitrary-value cell type, and a
// string list would lose NULL and numeric typing that the grid/export need.
struct QueryResultPage {
  1: i64 execution_id
  2: list<QueryResultColumn> columns
  3: string rows_json
  4: PageInfo page
  5: i64 elapsed_ms
}

struct FetchQueryResultPageRequest {
  1: i64 database_id (api.path="database_id")
  2: i64 execution_id (api.path="execution_id")
  3: string cursor (api.query="cursor")
  4: optional string purpose (api.query="purpose")
  5: optional i32 page_size (api.query="page_size")
}

struct CancelQueryExecutionRequest {
  1: i64 database_id (api.path="database_id")
  2: i64 execution_id (api.path="execution_id")
}

struct CancelQueryExecutionResponse {
  1: i64 execution_id
  2: string state
}

struct QueryExecutionSummary {
  1: i64 id
  2: i64 database_id
  3: string sql
  4: string state
  5: optional i64 elapsed_ms
  6: string created_at
}

struct ListQueryExecutionsRequest {
  1: i64 database_id (api.path="database_id")
  2: optional i32 limit (api.query="limit")
  3: optional string after (api.query="after")
}

struct ListQueryExecutionsResponse {
  1: list<QueryExecutionSummary> items
  2: PageInfo page
}

service DatabaseService {
  ListDatabasesResponse ListDatabases(1: ListDatabasesRequest req) (api.get="/api/v1/databases")
  GetDatabaseResponse GetDatabase(1: GetDatabaseRequest req) (api.get="/api/v1/databases/:database_id")
  ListDatabaseTablesResponse ListDatabaseTables(1: ListDatabaseTablesRequest req) (api.get="/api/v1/databases/:database_id/tables")
  ListDatabaseMembersResponse ListDatabaseMembers(1: ListDatabaseMembersRequest req) (api.get="/api/v1/databases/:database_id/members")
  CreateDatabaseMemberResponse CreateDatabaseMember(1: CreateDatabaseMemberRequest req) (api.post="/api/v1/databases/:database_id/members")
  DeleteDatabaseMemberResponse DeleteDatabaseMember(1: DeleteDatabaseMemberRequest req) (api.delete="/api/v1/databases/:database_id/members/:user_id")
  ListQuerySchemasResponse ListQuerySchemas(1: ListQuerySchemasRequest req) (api.get="/api/v1/databases/:database_id/metadata/schemas")
  ListQueryTablesResponse ListQueryTables(1: ListQueryTablesRequest req) (api.get="/api/v1/databases/:database_id/metadata/tables")
  QueryTableDetail GetQueryTable(1: GetQueryTableRequest req) (api.get="/api/v1/databases/:database_id/metadata/tables/:table_name")
  QueryResultPage ExecuteQuery(1: ExecuteQueryRequest req) (api.post="/api/v1/databases/:database_id/query")
  QueryResultPage FetchQueryPage(1: FetchQueryResultPageRequest req) (api.get="/api/v1/databases/:database_id/query/executions/:execution_id/pages")
  CancelQueryExecutionResponse CancelQueryExecution(1: CancelQueryExecutionRequest req) (api.post="/api/v1/databases/:database_id/query/executions/:execution_id/cancellation")
  ListQueryExecutionsResponse ListQueryExecutions(1: ListQueryExecutionsRequest req) (api.get="/api/v1/databases/:database_id/query/history")
}
