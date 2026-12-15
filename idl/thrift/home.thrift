namespace go home

// Home aggregation: the caller's pending-work counters and the three lists
// the database-first home page renders next to the catalog. The service
// composes the existing work-order and catalog reads instead of adding a
// second aggregation query path.

struct HomeDatabase {
  1: i64 id
  2: string name
  3: string engine
}

struct HomeOrder {
  1: i64 id
  2: optional string display_number
  3: string order_type
  4: optional string sql_kind
  5: string state
  6: optional HomeDatabase primary_database
  7: string created_at
  8: string updated_at
}

struct HomeGrant {
  1: i64 database_id
  2: string name
  3: string engine
  4: string source
  5: string granted_at
  6: bool can_query
}

struct GetHomeRequest {
}

struct GetHomeResponse {
  1: i32 pending_approval_count
  2: i32 pending_execution_count
  3: list<HomeOrder> pending_execution_orders
  4: list<HomeGrant> my_grants
  5: list<HomeOrder> recent_orders
}

service HomeService {
  GetHomeResponse GetHome(1: GetHomeRequest req) (api.get="/api/v1/home")
}
