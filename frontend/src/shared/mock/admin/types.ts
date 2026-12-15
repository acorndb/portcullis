/**
 * In-memory state for the /api/v1 mocks. Entity ids mirror the MySQL
 * auto-increment primary keys: every id is numeric and cursors are stringified
 * on the wire only.
 */

export interface CredentialLike {
  purpose: string;
  username?: string;
  password?: { value: string } | null;
  reuse_credential_purpose?: string | null;
}

export interface FixtureCredential {
  username: string;
  /** Fixture-internal plaintext; never serialized back to any read face. */
  password: string;
}

export interface FixtureDatasourceCapabilities {
  database_id: number;
  detected_version: string;
  identity_fingerprint: string;
  capabilities: Record<string, boolean>;
  checked_at: string;
}

export interface FixtureDatasource {
  id: number;
  name: string;
  engine: string;
  compatibility_mode: string;
  deployment_kind: string;
  host: string;
  port: number;
  database_name: string | null;
  enabled: boolean;
  test_purpose: string;
  credential_status: Record<string, boolean>;
  referenced_by_flow_count: number;
  version: number;
  created_at: string;
  updated_at: string;
  credentials: Record<string, FixtureCredential>;
  tls: { ca: string; cert: string; key: string } | null;
  capabilities: FixtureDatasourceCapabilities | null;
}

export interface FixtureUser {
  id: number;
  username: string;
  display_name: string;
  email: string | null;
  is_builtin_admin: boolean;
  role?: string | null;
  auth_provider: string;
  version: number;
  created_at: string;
  updated_at: string;
  activeOrderCount: number;
  templateReferenceCount: number;
}

export interface FixtureNamespace {
  settings: Record<string, unknown>;
  version: number;
  updated_by: string;
  updated_at: string;
}

export interface FixtureAdminTask {
  id: number;
  kind: string;
  state: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  progress: { completed: number; total: number; unit: string };
  result_ref: string | null;
  error: null | {
    type: string;
    title: string;
    status: number;
    detail: string;
    request_id: string;
  };
  created_at: string;
  updated_at: string;
}

export interface FixtureIdentityProvider {
  id: number;
  provider_key: string;
  provider_kind: "ldap" | "oidc";
  display_name: string;
  enabled: boolean;
  configuration: Record<string, unknown>;
  secret_configured: boolean;
  version: number;
  created_at: string;
  updated_at: string;
  clientSecret: string | null;
}

export interface FixtureAnnouncementRevision {
  id: number;
  revision_number: number;
  title: string;
  sanitized_html: string;
  content_sha256: string;
  sanitizer_policy_version: string;
  created_by_username: string;
  created_at: string;
}

export interface FixtureAuditEvent {
  id: number;
  event_type: string;
  actor_kind: string;
  actor_id: number | null;
  actor_username_snapshot: string | null;
  resource_type: string;
  resource_id: string | null;
  action: string;
  outcome: string;
  request_id: string | null;
  metadata: Record<string, unknown> | null;
  occurred_at: string;
  expires_at: string;
}

export interface AdminWorld {
  datasources: Map<number, FixtureDatasource>;
  settings: Map<string, FixtureNamespace>;
  revisions: Map<string, unknown[]>;
  tasks: Map<number, FixtureAdminTask>;
  impactTokens: Map<string, string>;
  users: Map<number, FixtureUser>;
  announcementRevisions: Map<number, FixtureAnnouncementRevision>;
  announcementPublication: {
    revision_id: number | null;
    version: number;
    published_by: string | null;
    published_at: string | null;
  };
  auditEvents: FixtureAuditEvent[];
  identityProviders: Map<number, FixtureIdentityProvider>;
}
