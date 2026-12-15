namespace go users

// Current-user self-service reads. The handlers delegate to the identity
// service; operation ids match the authorization policy (getCurrentUser,
// changeMyPassword).

struct GetCurrentUserRequest {
}

struct GetCurrentUserResponse {
  1: i64 id
  2: string username
  3: string display_name
  4: optional string email
  5: bool is_builtin_admin
  6: optional string role
  7: i64 version
  8: string created_at
  9: string updated_at
  10: bool can_access_admin
  11: optional string auth_provider
  12: optional string system_timezone
}

struct ChangeMyPasswordRequest {
  1: string old_password (api.body="old_password")
  2: string new_password (api.body="new_password")
}

struct ChangeMyPasswordResponse {
}

service UserService {
  GetCurrentUserResponse GetCurrentUser(1: GetCurrentUserRequest req) (api.get="/api/v1/users/me")
  ChangeMyPasswordResponse ChangeMyPassword(1: ChangeMyPasswordRequest req) (api.post="/api/v1/users/me/password")
}
