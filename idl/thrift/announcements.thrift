namespace go announcements

// AnnouncementRevision is the append-only revision projection shared by the
// admin history list and the published announcement.
struct AnnouncementRevision {
  1: i64 id
  2: i64 revision_number
  3: string title
  4: string category
  5: bool pinned
  6: string sanitized_html
  7: string content_sha256
  8: string sanitizer_policy_version
  9: string created_by_username
  10: string created_at
}

struct AnnouncementPublication {
  1: AnnouncementRevision revision
  2: string published_by_username
  3: string published_at
  4: i64 version
}

struct PageInfo {
  1: optional string next_cursor
  2: bool has_more
}

struct ListAnnouncementsRequest {
  1: optional i32 limit (api.query="limit")
  2: optional string after (api.query="after")
}

struct ListAnnouncementsResponse {
  1: list<AnnouncementRevision> items
  2: PageInfo page
}

struct GetCurrentAnnouncementRequest {
}

struct GetCurrentAnnouncementResponse {
  1: optional AnnouncementPublication announcement
}

struct CreateAnnouncementRequest {
  1: string title (api.body="title")
  2: string category (api.body="category")
  3: bool pinned (api.body="pinned")
  4: string markdown_source (api.body="markdown_source")
}

struct CreateAnnouncementResponse {
  1: AnnouncementRevision revision
}

struct PublishAnnouncementRequest {
  1: i64 announcement_revision_id (api.body="announcement_revision_id")
  2: optional string if_match (api.header="If-Match")
}

struct PublishAnnouncementResponse {
  1: AnnouncementPublication publication
}

service AnnouncementService {
  GetCurrentAnnouncementResponse GetCurrentAnnouncement(1: GetCurrentAnnouncementRequest req) (api.get="/api/v1/announcements/current")
  ListAnnouncementsResponse ListAnnouncements(1: ListAnnouncementsRequest req) (api.get="/api/v1/announcements")
  CreateAnnouncementResponse CreateAnnouncement(1: CreateAnnouncementRequest req) (api.post="/api/v1/announcements")
  PublishAnnouncementResponse PublishAnnouncement(1: PublishAnnouncementRequest req) (api.put="/api/v1/announcements/publication")
}
