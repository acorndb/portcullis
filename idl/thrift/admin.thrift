namespace go admin

// Administrative surfaces on /api/v1: users, identity providers and
// databases. Each resource keeps its own service and sub-paths; they share
// one IDL file because they form the admin management group. The handlers
// delegate to the identity and database services; operation ids match the
// authorization policy.

struct PageInfo {
  1: optional string next_cursor
  2: bool has_more
}

struct AdminUser {
  1: i64 id
  2: string username
  3: string display_name
  4: optional string email (api.nullable="true")
  5: bool is_builtin_admin
  6: string role
  7: optional string auth_provider
  8: i64 version
  9: string created_at
  10: string updated_at
}

struct ListAdminUsersRequest {
  1: optional i32 limit (api.query="limit")
  2: optional string after (api.query="after")
  3: optional string q (api.query="q")
  4: optional string kind (api.query="kind")
}

struct ListAdminUsersResponse {
  1: list<AdminUser> items
  2: PageInfo page
}

struct CreateUserRequest {
  1: string username (api.body="username")
  2: string display_name (api.body="display_name")
  3: optional string email (api.body="email", api.nullable="true")
  4: string password (api.body="password")
  5: optional string role (api.body="role")
}

struct UpdateUserRequest {
  1: i64 user_id (api.path="user_id")
  2: optional string display_name (api.body="display_name")
  3: optional string email (api.body="email", api.nullable="true")
  4: optional string role (api.body="role")
  5: optional string if_match (api.header="If-Match")
}

struct ResetUserPasswordRequest {
  1: i64 user_id (api.path="user_id")
  2: string new_password (api.body="new_password")
}

struct EmptyUserResponse {
}

struct DeleteUserRequest {
  1: i64 user_id (api.path="user_id")
  2: optional string if_match (api.header="If-Match")
}

struct GetUserDeletionImpactRequest {
  1: i64 user_id (api.path="user_id")
}

struct DeletionImpactBlocker {
  1: string code
  2: i64 count
}

struct UserDeletionImpact {
  1: i64 user_id
  2: bool can_delete
  3: list<DeletionImpactBlocker> blockers
  4: i64 flow_actor_references
  5: i64 permission_group_memberships
  6: i64 active_query_grants
  7: i64 active_query_sessions
  8: bool historical_snapshots_preserved
  9: string calculated_at
}

struct JsonObject {
}

struct SecretInput {
  1: string value
}

struct IdentityProvider {
  1: i64 id
  2: string provider_key
  3: string provider_kind
  4: string display_name
  5: bool enabled
  6: JsonObject configuration
  7: bool secret_configured
  8: i64 version
  9: string created_at
  10: string updated_at
}

struct ListIdentityProvidersRequest {
  1: optional i32 limit (api.query="limit")
  2: optional string after (api.query="after")
}

struct ListIdentityProvidersResponse {
  1: list<IdentityProvider> items
  2: PageInfo page
}

struct CreateIdentityProviderRequest {
  1: string provider_key (api.body="provider_key")
  2: string provider_kind (api.body="provider_kind")
  3: string display_name (api.body="display_name")
  4: bool enabled (api.body="enabled")
  5: JsonObject configuration (api.body="configuration")
  6: optional SecretInput bind_password (api.body="bind_password", api.nullable="true")
  7: optional SecretInput client_secret (api.body="client_secret", api.nullable="true")
}

struct GetIdentityProviderRequest {
  1: i64 identity_provider_id (api.path="identity_provider_id")
}

struct ReplaceIdentityProviderRequest {
  1: i64 identity_provider_id (api.path="identity_provider_id")
  2: string display_name (api.body="display_name")
  3: bool enabled (api.body="enabled")
  4: JsonObject configuration (api.body="configuration")
  5: optional SecretInput bind_password (api.body="bind_password", api.nullable="true")
  6: optional SecretInput client_secret (api.body="client_secret", api.nullable="true")
  7: optional string if_match (api.header="If-Match")
}

struct EmptyIdentityProviderResponse {
}

struct DeleteIdentityProviderRequest {
  1: i64 identity_provider_id (api.path="identity_provider_id")
  2: optional string if_match (api.header="If-Match")
}

struct TestIdentityProviderConnectionRequest {
  1: i64 identity_provider_id (api.path="identity_provider_id")
}

struct IdentityProviderConnectionTest {
  1: list<string> stages
  2: string outcome
}

struct AdminDatabase {
  1: i64 id
  2: string name
  3: string engine
  4: string compatibility_mode
  5: string deployment_kind
  6: string host
  7: i32 port
  8: optional string database_name (api.nullable="true")
  9: bool enabled
  10: string test_purpose
  11: map<string, bool> credential_status
  12: bool tls_verified
  13: i64 referenced_by_flow_count
  14: i64 version
  15: string created_at
  16: string updated_at
}

struct AdminListDatabasesRequest {
  1: optional i32 limit (api.query="limit")
  2: optional string after (api.query="after")
  3: optional string q (api.query="q")
  4: optional string engine (api.query="engine")
  5: optional string compatibility_mode (api.query="compatibility_mode")
  6: optional string credential_mode (api.query="credential_mode")
  7: optional bool referenced (api.query="referenced")
}

struct AdminListDatabasesResponse {
  1: list<AdminDatabase> items
  2: PageInfo page
}

struct CredentialWrite {
  1: string purpose (api.body="purpose")
  2: optional string username (api.body="username")
  3: optional SecretInput password (api.body="password", api.nullable="true")
  4: optional string reuse_credential_purpose (api.body="reuse_credential_purpose", api.nullable="true")
}

struct AdminDatabaseTLSWrite {
  1: optional SecretInput ca_pem (api.body="ca_pem", api.nullable="true")
  2: optional SecretInput client_cert_pem (api.body="client_cert_pem", api.nullable="true")
  3: optional SecretInput client_key_pem (api.body="client_key_pem", api.nullable="true")
}

struct AdminCreateDatabaseRequest {
  1: string name (api.body="name")
  2: string engine (api.body="engine")
  3: string compatibility_mode (api.body="compatibility_mode")
  4: string deployment_kind (api.body="deployment_kind")
  5: string host (api.body="host")
  6: i32 port (api.body="port")
  7: optional string database_name (api.body="database_name", api.nullable="true")
  8: optional string version_constraint (api.body="version_constraint")
  9: bool enabled (api.body="enabled")
  10: optional string test_purpose (api.body="test_purpose")
  11: list<CredentialWrite> credentials (api.body="credentials")
  12: optional AdminDatabaseTLSWrite tls (api.body="tls", api.nullable="true")
}

struct AdminGetDatabaseRequest {
  1: i64 database_id (api.path="database_id")
}

struct AdminReplaceDatabaseRequest {
  1: i64 database_id (api.path="database_id")
  2: string name (api.body="name")
  3: string engine (api.body="engine")
  4: string compatibility_mode (api.body="compatibility_mode")
  5: string deployment_kind (api.body="deployment_kind")
  6: string host (api.body="host")
  7: i32 port (api.body="port")
  8: optional string database_name (api.body="database_name", api.nullable="true")
  9: optional string version_constraint (api.body="version_constraint")
  10: bool enabled (api.body="enabled")
  11: optional string test_purpose (api.body="test_purpose")
  12: list<CredentialWrite> credentials (api.body="credentials")
  13: optional AdminDatabaseTLSWrite tls (api.body="tls", api.nullable="true")
  14: optional string if_match (api.header="If-Match")
}

struct AdminEmptyDatabaseResponse {
}

struct AdminDeleteDatabaseRequest {
  1: i64 database_id (api.path="database_id")
  2: optional string if_match (api.header="If-Match")
}

struct AsyncTaskProgress {
  1: i64 completed
  2: i64 total
  3: string unit
}

struct AsyncTaskError {
  1: string type
  2: string title
  3: i32 status
  4: string detail
  5: string request_id
}

struct AsyncTask {
  1: i64 id
  2: string kind
  3: string state
  4: AsyncTaskProgress progress
  5: optional AsyncTaskError error
  6: string created_at
  7: string updated_at
}

struct AdminTestDatabaseConnectionRequest {
  1: i64 database_id (api.path="database_id")
  2: string purpose (api.body="purpose")
}

struct AdminDatabaseCapabilities {
  1: i64 database_id
  2: string detected_version
  3: string identity_fingerprint
  4: map<string, bool> capabilities
  5: string checked_at
}

struct AdminGetDatabaseCapabilitiesRequest {
  1: i64 database_id (api.path="database_id")
}

struct SettingsObject {
}

struct SettingsNamespaceView {
  1: string namespace
  2: i32 schema_version
  3: SettingsObject settings
  4: i64 version
  5: string updated_by
  6: string updated_at
}

struct GetSettingsNamespaceRequest {
  1: string namespace (api.path="namespace")
}

struct ReplaceSettingsNamespaceRequest {
  1: string namespace (api.path="namespace")
  2: SettingsObject settings (api.body="settings")
  3: optional string impact_token (api.body="impact_token", api.nullable="true")
  4: optional string if_match (api.header="If-Match")
}

struct SettingsImpactEffect {
  1: string kind
  2: i64 count
  3: string consequence
}

struct SettingsImpactSummary {
  1: string level
  2: list<string> changed_paths
  3: list<SettingsImpactEffect> effects
}

struct SettingsImpactAssessment {
  1: string namespace
  2: i64 current_version
  3: string proposed_settings_sha256
  4: SettingsImpactSummary impact
  5: string impact_token
  6: string expires_at
}

struct AssessSettingsImpactRequest {
  1: string namespace (api.path="namespace")
  2: SettingsObject settings (api.body="settings")
}

struct SettingsSchemaView {
  1: string namespace
  2: i32 schema_version
  3: SettingsObject json_schema
  4: SettingsObject ui_hints
}

struct GetSettingsSchemaRequest {
  1: string namespace (api.path="namespace")
}

struct SettingsRevision {
  1: string namespace
  2: i64 version
  3: string changed_by
  4: string changed_at
  5: list<string> changed_paths
  6: optional SettingsImpactSummary impact_summary
}

struct ListSettingsRevisionsRequest {
  1: string namespace (api.path="namespace")
  2: optional i32 limit (api.query="limit")
  3: optional string after (api.query="after")
}

struct ListSettingsRevisionsResponse {
  1: list<SettingsRevision> items
  2: PageInfo page
}

service AdminUserService {
  ListAdminUsersResponse ListUsers(1: ListAdminUsersRequest req) (api.get="/api/v1/admin/users")
  AdminUser CreateUser(1: CreateUserRequest req) (api.post="/api/v1/admin/users")
  AdminUser UpdateUser(1: UpdateUserRequest req) (api.patch="/api/v1/admin/users/:user_id")
  EmptyUserResponse ResetUserPassword(1: ResetUserPasswordRequest req) (api.post="/api/v1/admin/users/:user_id/password")
  EmptyUserResponse DeleteUser(1: DeleteUserRequest req) (api.delete="/api/v1/admin/users/:user_id")
  UserDeletionImpact GetUserDeletionImpact(1: GetUserDeletionImpactRequest req) (api.get="/api/v1/admin/users/:user_id/deletion-impact")
}

service IdentityProviderService {
  ListIdentityProvidersResponse ListIdentityProviders(1: ListIdentityProvidersRequest req) (api.get="/api/v1/admin/identity-providers")
  IdentityProvider CreateIdentityProvider(1: CreateIdentityProviderRequest req) (api.post="/api/v1/admin/identity-providers")
  IdentityProvider GetIdentityProvider(1: GetIdentityProviderRequest req) (api.get="/api/v1/admin/identity-providers/:identity_provider_id")
  IdentityProvider ReplaceIdentityProvider(1: ReplaceIdentityProviderRequest req) (api.put="/api/v1/admin/identity-providers/:identity_provider_id")
  EmptyIdentityProviderResponse DeleteIdentityProvider(1: DeleteIdentityProviderRequest req) (api.delete="/api/v1/admin/identity-providers/:identity_provider_id")
  IdentityProviderConnectionTest TestIdentityProviderConnection(1: TestIdentityProviderConnectionRequest req) (api.post="/api/v1/admin/identity-providers/:identity_provider_id/connection-tests")
}

service AdminDataBaseService {
  AdminListDatabasesResponse ListAdminDatabases(1: AdminListDatabasesRequest req) (api.get="/api/v1/admin/databases")
  AdminDatabase CreateAdminDatabase(1: AdminCreateDatabaseRequest req) (api.post="/api/v1/admin/databases")
  AdminDatabase GetAdminDatabase(1: AdminGetDatabaseRequest req) (api.get="/api/v1/admin/databases/:database_id")
  AdminDatabase ReplaceAdminDatabase(1: AdminReplaceDatabaseRequest req) (api.put="/api/v1/admin/databases/:database_id")
  AdminEmptyDatabaseResponse DeleteAdminDatabase(1: AdminDeleteDatabaseRequest req) (api.delete="/api/v1/admin/databases/:database_id")
  AsyncTask TestAdminDatabaseConnection(1: AdminTestDatabaseConnectionRequest req) (api.post="/api/v1/admin/databases/:database_id/connection-tests")
  AdminDatabaseCapabilities GetAdminDatabaseCapabilities(1: AdminGetDatabaseCapabilitiesRequest req) (api.get="/api/v1/admin/databases/:database_id/capabilities")
}

service AdminSettingsService {
  SettingsNamespaceView GetSettingsNamespace(1: GetSettingsNamespaceRequest req) (api.get="/api/v1/admin/settings/:namespace")
  SettingsNamespaceView ReplaceSettingsNamespace(1: ReplaceSettingsNamespaceRequest req) (api.put="/api/v1/admin/settings/:namespace")
  SettingsImpactAssessment AssessSettingsImpact(1: AssessSettingsImpactRequest req) (api.post="/api/v1/admin/settings/:namespace/impact-assessments")
  SettingsSchemaView GetSettingsSchema(1: GetSettingsSchemaRequest req) (api.get="/api/v1/admin/settings/:namespace/schema")
  ListSettingsRevisionsResponse ListSettingsRevisions(1: ListSettingsRevisionsRequest req) (api.get="/api/v1/admin/settings/:namespace/revisions")
}

