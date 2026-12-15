/**
 * Typed settings payloads for the admin settings forms.
 *
 * The v1 API treats a settings namespace as an opaque JSON object
 * (`SettingsObject`), so the per-namespace shape the forms edit is kept here.
 * This mirrors the retired v4 settings schema; keep it in sync with the backend
 * settings schema whenever a namespace field changes.
 */

export type SettingsNamespaceKey = "general" | "query" | "execution" | "ai-budget" | "branding";

export type GeneralSettingsDefaultLocale = "zh-CN" | "en-US";

export interface GeneralSettings {
  registration_enabled: boolean;
  /** 1..255 */
  system_timezone: string;
  default_locale: GeneralSettingsDefaultLocale;
  /**
   * Controlled system origin used to build "view order" links in outbound
   * notifications. Empty or null means notifications are sent without links.
   * Max 512 characters. Never trust request Host headers for this.
   */
  public_base_url: string | null;
}

export interface QuerySettings {
  approval_enabled: boolean;
  /** 1..300000 */
  default_timeout_ms: number;
  /** 1..525600 */
  maximum_approved_access_duration_minutes: number;
  /** 1..100000 */
  max_result_rows: number;
}

export type ExecutionWindowDaysOfWeekItem =
  | "monday"
  | "tuesday"
  | "wednesday"
  | "thursday"
  | "friday"
  | "saturday"
  | "sunday";

export interface ExecutionWindow {
  /** 1..7 items */
  days_of_week: ExecutionWindowDaysOfWeekItem[];
  /** HH:MM */
  start_local_time: string;
  /** HH:MM */
  end_local_time: string;
  /** Max 200 characters */
  description?: string;
}

export type OscPolicyTool = "none" | "gh-ost" | "pt-osc";

export interface OscOverrides {
  max_load?: string;
  critical_load?: string;
  critical_load_interval_millis?: number;
  critical_load_hibernate_seconds?: number;
  chunk_size?: number;
  dml_batch_size?: number;
  max_lag?: number;
  nice_ratio?: number;
  cut_over_lock_timeout_seconds?: number;
  retries?: number;
  heartbeat_interval_millis?: number;
  exponential_backoff_max_interval?: number;
  exact_rowcount?: boolean;
  concurrent_rowcount?: boolean;
  ok_to_drop_table?: boolean;
  timestamp_old_table?: boolean;
  cut_over_exponential_backoff?: boolean;
  attempt_instant_ddl?: boolean;
}

export interface OscPolicy {
  tool: OscPolicyTool;
  defaults: OscOverrides;
}

export interface ExecutionSettings {
  restriction_enabled: boolean;
  /** Max 14 items */
  windows: ExecutionWindow[];
  osc: OscPolicy;
}

export interface AiBudgetSettings {
  enforced: boolean;
  /** ISO 4217, e.g. CNY */
  currency: string;
  /** >= 1 */
  daily_budget_minor: number;
  /** 1..100 */
  alert_threshold_percent: number;
  /** Minor currency units per 1M input tokens. 0 = flat per-stage estimate. */
  input_price_per_million_minor: number;
  /** Minor currency units per 1M output tokens. 0 = flat per-stage estimate. */
  output_price_per_million_minor: number;
}

export interface BrandingSettings {
  /** 1..64 characters */
  product_name: string;
  /** Max 500 characters */
  login_description: string;
  logo_asset_id: string | null;
  favicon_asset_id: string | null;
}

export type SettingsValue =
  | GeneralSettings
  | QuerySettings
  | ExecutionSettings
  | AiBudgetSettings
  | BrandingSettings;

export type SettingsImpactEffectKind =
  | "active_query_grants"
  | "active_query_sessions"
  | "pending_query_requests"
  | "scheduled_executions"
  | "running_reviews"
  | "future_operations";

export type SettingsImpactEffectConsequence =
  | "revoked"
  | "closed"
  | "unchanged"
  | "revalidated"
  | "applies_immediately"
  | "applies_on_next_operation";

export interface SettingsImpactEffect {
  kind: SettingsImpactEffectKind;
  /** >= 0 */
  count: number;
  consequence: SettingsImpactEffectConsequence;
}

export type SettingsImpactSummaryLevel = "low" | "high";

export interface SettingsImpactSummary {
  level: SettingsImpactSummaryLevel;
  changed_paths: string[];
  effects: SettingsImpactEffect[];
}

export interface SettingsImpactAssessment {
  namespace: SettingsNamespaceKey;
  /** >= 1 */
  current_version: number;
  /** SHA-256 hex */
  proposed_settings_sha256: string;
  impact: SettingsImpactSummary;
  /** 32..2048 characters */
  impact_token: string;
  expires_at: string;
}

export interface SettingsNamespace {
  namespace: SettingsNamespaceKey;
  /** >= 1 */
  schema_version: number;
  settings: SettingsValue;
  /** >= 1 */
  version: number;
  updated_by: string;
  updated_at: string;
}
