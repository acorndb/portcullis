namespace go audit

// AuditEvent is the read-only audit projection. metadata is clipped to a
// bounded allowlist of scalar keys; it never carries nested structures.
struct AuditEvent {
  1: i64 id
  2: string event_type
  3: string actor_kind
  4: optional i64 actor_id
  5: optional string actor_username_snapshot
  6: string resource_type
  7: optional i64 resource_id
  8: string action
  9: string outcome
  10: optional string request_id
  11: map<string, string> metadata
  12: string occurred_at
  13: string expires_at
}

struct PageInfo {
  1: optional string next_cursor
  2: bool has_more
}

struct ListAuditEventsRequest {
  1: optional i32 limit (api.query="limit")
  2: optional string after (api.query="after")
}

struct ListAuditEventsResponse {
  1: list<AuditEvent> items
  2: PageInfo page
}

service AuditService {
  ListAuditEventsResponse ListAuditEvents(1: ListAuditEventsRequest req) (api.get="/api/v1/audit-events")
}
