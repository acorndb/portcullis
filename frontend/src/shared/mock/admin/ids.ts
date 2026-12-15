export const PURPOSES = ["review", "query", "execution"] as const;

export const SETTING_NAMESPACES = ["general", "query", "execution", "ai-budget", "branding"] as const;

/** Per-field impact vocabulary from settings-namespaces.json (machine authority). */
export const SETTINGS_FIELD_IMPACT: Record<string, Record<string, string>> = {
  general: { registration_enabled: "immediate", system_timezone: "next_operation", default_locale: "next_session" },
  query: {
    approval_enabled: "high",
    default_timeout_ms: "next_query",
    maximum_approved_access_duration_minutes: "next_request",
    max_result_rows: "next_query",
  },
  execution: { restriction_enabled: "high", windows: "high", osc: "high" },
  "ai-budget": {
    enforced: "immediate",
    currency: "next_reservation",
    daily_budget_minor: "next_reservation",
    alert_threshold_percent: "next_usage_entry",
  },
  branding: { product_name: "immediate", login_description: "next_session", logo_asset_id: "next_page_load", favicon_asset_id: "next_page_load" },
};

export const DEFAULT_SETTINGS: Record<string, Record<string, unknown>> = {
  general: { registration_enabled: false, system_timezone: "Asia/Shanghai", default_locale: "zh-CN", public_base_url: "" },
  query: { approval_enabled: true, default_timeout_ms: 30000, maximum_approved_access_duration_minutes: 43200, max_result_rows: 1000 },
  execution: { restriction_enabled: false, windows: [], osc: { tool: "none", defaults: {} } },
  "ai-budget": { enforced: false, currency: "USD", daily_budget_minor: 10000, alert_threshold_percent: 80, input_price_per_million_minor: 0, output_price_per_million_minor: 0 },
  branding: { product_name: "Portcullis", login_description: "", logo_asset_id: null, favicon_asset_id: null },
};

export const TASK_QUEUED_TO_RUNNING_MS = 300;
export const TASK_RUNNING_TO_DONE_MS = 600;

export const ADMIN_FIXTURE_TASK_TIMING = {
  QUEUED_TO_RUNNING_MS: TASK_QUEUED_TO_RUNNING_MS,
  RUNNING_TO_DONE_MS: TASK_RUNNING_TO_DONE_MS,
};

export const SEED_ADMIN_ID = "admin";

export const ADMIN_FIXTURE_DATASOURCE_MYSQL_ID = 1;
export const ADMIN_FIXTURE_DATASOURCE_PG_ID = 2;

export const ADMIN_FIXTURE_USER_ADMIN_ID = 1;
export const ADMIN_FIXTURE_USER_MEMBER_ID = 2;
export const ADMIN_FIXTURE_USER_BLOCKED_ID = 3;

export const ADMIN_FIXTURE_REVISION_PUBLISHED_ID = 1;
export const ADMIN_FIXTURE_LDAP_ID = 1;
