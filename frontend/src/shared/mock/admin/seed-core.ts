import { nowIsoSeconds as now } from "@/shared/mock/kit";
import { settingsBridge } from "@/shared/mock/settings-bridge";
import {
  ADMIN_FIXTURE_DATASOURCE_MYSQL_ID,
  ADMIN_FIXTURE_DATASOURCE_PG_ID,
  ADMIN_FIXTURE_LDAP_ID,
  ADMIN_FIXTURE_REVISION_PUBLISHED_ID,
  ADMIN_FIXTURE_USER_ADMIN_ID,
  ADMIN_FIXTURE_USER_BLOCKED_ID,
  ADMIN_FIXTURE_USER_MEMBER_ID,
  DEFAULT_SETTINGS,
  SEED_ADMIN_ID,
  SETTING_NAMESPACES,
} from "./ids";
import { world } from "./state";

function seededSettingsFor(ns: string): Record<string, unknown> {
  const base = structuredClone(DEFAULT_SETTINGS[ns]) as Record<string, unknown>;
  if (ns === "query") {
    return { ...base, approval_enabled: settingsBridge.queryApprovalEnabled };
  }
  if (ns === "execution") {
    return {
      ...base,
      restriction_enabled: settingsBridge.executionRestrictionEnabled,
      windows: structuredClone(settingsBridge.executionWindows),
    };
  }
  return base;
}

export function seedAdminFixture(): void {
  const ts = now();

  world.datasources.set(ADMIN_FIXTURE_DATASOURCE_MYSQL_ID, {
    id: ADMIN_FIXTURE_DATASOURCE_MYSQL_ID,
    name: "prod-order-mysql",
    engine: "mysql",
    compatibility_mode: "mysql",
    deployment_kind: "native",
    host: "10.0.0.11",
    port: 3306,
    database_name: null,
    enabled: true,
    test_purpose: "review",
    credential_status: { review: true, query: true, execution: true },
    referenced_by_flow_count: 0,
    version: 3,
    created_at: ts,
    updated_at: ts,
    credentials: {
      review: { username: "review_ro", password: "revpw-1" },
      query: { username: "query_ro", password: "qrypw-1" },
      execution: { username: "exec_rw", password: "execpw-1" },
    },
    tls: null,
    capabilities: {
      database_id: ADMIN_FIXTURE_DATASOURCE_MYSQL_ID,
      detected_version: "8.0.36",
      identity_fingerprint: "mysql:prod-order-mysql:inst-77",
      capabilities: { change_review: true, execution: true, query: true, export: true, gh_ost: true },
      checked_at: ts,
    },
  });
  world.datasources.set(ADMIN_FIXTURE_DATASOURCE_PG_ID, {
    id: ADMIN_FIXTURE_DATASOURCE_PG_ID,
    name: "analytics-pg",
    engine: "postgresql",
    compatibility_mode: "postgresql",
    deployment_kind: "cloud",
    host: "10.0.0.12",
    port: 5432,
    database_name: "analytics",
    enabled: true,
    test_purpose: "review",
    credential_status: { review: true, query: true },
    referenced_by_flow_count: 0,
    version: 1,
    created_at: ts,
    updated_at: ts,
    credentials: {
      review: { username: "review_ro", password: "revpw-2" },
      query: { username: "query_ro", password: "qrypw-2" },
    },
    tls: null,
    capabilities: null,
  });

  world.users.set(ADMIN_FIXTURE_USER_ADMIN_ID, {
    id: ADMIN_FIXTURE_USER_ADMIN_ID,
    username: "admin",
    display_name: "Administrator",
    email: null,
    is_builtin_admin: true,
    role: "admin",
    auth_provider: "local",
    version: 1,
    created_at: ts,
    updated_at: ts,
    activeOrderCount: 0,
    templateReferenceCount: 0,
  });
  world.users.set(ADMIN_FIXTURE_USER_MEMBER_ID, {
    id: ADMIN_FIXTURE_USER_MEMBER_ID,
    username: "henry",
    display_name: "Henry Zhang",
    email: "henry@example.com",
    is_builtin_admin: false,
    role: "user",
    auth_provider: "local",
    version: 1,
    created_at: ts,
    updated_at: ts,
    activeOrderCount: 2,
    templateReferenceCount: 0,
  });
  world.users.set(ADMIN_FIXTURE_USER_BLOCKED_ID, {
    id: ADMIN_FIXTURE_USER_BLOCKED_ID,
    username: "blocked-user",
    display_name: "Blocked User",
    email: null,
    is_builtin_admin: false,
    role: "user",
    auth_provider: "ldap",
    version: 1,
    created_at: ts,
    updated_at: ts,
    activeOrderCount: 0,
    templateReferenceCount: 1,
  });

  for (const ns of SETTING_NAMESPACES) {
    world.settings.set(ns, {
      settings: seededSettingsFor(ns),
      version: 1,
      updated_by: SEED_ADMIN_ID,
      updated_at: ts,
    });
    world.revisions.set(ns, []);
  }

  world.identityProviders.set(ADMIN_FIXTURE_LDAP_ID, {
    id: ADMIN_FIXTURE_LDAP_ID,
    provider_key: "corp-ldap",
    provider_kind: "ldap",
    display_name: "Corp LDAP",
    enabled: true,
    configuration: { host: "ldap.example.com", port: 389, base_dn: "dc=example,dc=com" },
    secret_configured: true,
    version: 1,
    created_at: ts,
    updated_at: ts,
    clientSecret: "****-****-******",
  });

  world.announcementRevisions.set(ADMIN_FIXTURE_REVISION_PUBLISHED_ID, {
    id: ADMIN_FIXTURE_REVISION_PUBLISHED_ID,
    revision_number: 1,
    title: "平台升级通知",
    sanitized_html: "<p>本周末 02:00-04:00 进行元数据库升级，期间查询台只读。</p>",
    content_sha256: "seed",
    sanitizer_policy_version: "mock-sanitizer-1",
    created_by_username: SEED_ADMIN_ID,
    created_at: ts,
  });
  world.announcementPublication = {
    revision_id: ADMIN_FIXTURE_REVISION_PUBLISHED_ID,
    version: 1,
    published_by: SEED_ADMIN_ID,
    published_at: ts,
  };

  world.auditEvents = [
    {
      id: 1,
      event_type: "auth.login",
      actor_kind: "user",
      actor_id: ADMIN_FIXTURE_USER_ADMIN_ID,
      actor_username_snapshot: "admin",
      resource_type: "session",
      resource_id: null,
      action: "login",
      outcome: "succeeded",
      request_id: null,
      metadata: { method: "local" },
      occurred_at: ts,
      expires_at: ts,
    },
    {
      id: 2,
      event_type: "database.create",
      actor_kind: "user",
      actor_id: ADMIN_FIXTURE_USER_ADMIN_ID,
      actor_username_snapshot: "admin",
      resource_type: "database",
      resource_id: String(ADMIN_FIXTURE_DATASOURCE_MYSQL_ID),
      action: "create",
      outcome: "succeeded",
      request_id: null,
      metadata: { name: "prod-order-mysql" },
      occurred_at: ts,
      expires_at: ts,
    },
  ];
}

export function resetAdminFixture(): void {
  world.datasources.clear();
  world.settings.clear();
  world.revisions.clear();
  world.tasks.clear();
  world.impactTokens.clear();
  world.users.clear();
  world.announcementRevisions.clear();
  world.announcementPublication = { revision_id: null, version: 1, published_by: null, published_at: null };
  world.auditEvents = [];
  world.identityProviders.clear();
  seedAdminFixture();
}

seedAdminFixture();
