/**
 * Settings → domain behavior bridge (§18.47, owner ruling 2026-10-14): the
 * admin settings fixture and the query/execution domain fixtures own
 * separate mock worlds, so a saved settings row used to change nothing
 * downstream — the forms "lacked actual function". The admin PUT now writes
 * the effective knobs through this tiny shared module (module state, reset
 * naturally on every page load exactly like the fixture worlds), and the
 * domain handlers read it: query approval disabled opens the Q002 direct
 * path, and the execution window restriction rejects begins/schedules with
 * OUTSIDE_EXECUTION_WINDOW (3008) — mirroring the backend preflight
 * (checkExecutionWindow / checkExecutionWindowAt: enabled with an empty
 * window list rejects everything, a malformed window entry is ignored, and
 * the window is a rate limiter, not a security boundary).
 */

export interface MockExecutionWindow {
  days_of_week: string[];
  start_local_time: string;
  end_local_time: string;
}

const DEFAULT_SYSTEM_TIMEZONE = "Asia/Shanghai";
const DEFAULT_PRODUCT_NAME = "Portcullis";

interface SettingsBridgeState {
  systemTimezone: string;
  queryApprovalEnabled: boolean;
  executionRestrictionEnabled: boolean;
  executionWindows: MockExecutionWindow[];
  productName: string;
  loginDescription: string;
}

const STORAGE_KEY = "portcullis-mock-settings-bridge";

function readInitial(): SettingsBridgeState {
  // Persisted like the scenario/auth/identity dimensions: the mock world
  // resets on every page load, but the owner's saved settings knob must
  // survive a refresh (§18.47 follow-up 4).
  const fallback: SettingsBridgeState = {
    systemTimezone: DEFAULT_SYSTEM_TIMEZONE,
    queryApprovalEnabled: true,
    executionRestrictionEnabled: false,
    executionWindows: [],
    productName: DEFAULT_PRODUCT_NAME,
    loginDescription: "",
  };
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw === null) return fallback;
    const parsed = JSON.parse(raw) as Partial<SettingsBridgeState>;
    return {
      systemTimezone:
        typeof parsed.systemTimezone === "string" && parsed.systemTimezone.trim() !== ""
          ? parsed.systemTimezone.trim()
          : DEFAULT_SYSTEM_TIMEZONE,
      queryApprovalEnabled: typeof parsed.queryApprovalEnabled === "boolean" ? parsed.queryApprovalEnabled : true,
      executionRestrictionEnabled:
        typeof parsed.executionRestrictionEnabled === "boolean" ? parsed.executionRestrictionEnabled : false,
      executionWindows: Array.isArray(parsed.executionWindows) ? parsed.executionWindows : [],
      productName:
        typeof parsed.productName === "string" && parsed.productName.trim() !== ""
          ? parsed.productName.trim()
          : DEFAULT_PRODUCT_NAME,
      loginDescription: typeof parsed.loginDescription === "string" ? parsed.loginDescription : "",
    };
  } catch {
    return fallback;
  }
}

export const settingsBridge: SettingsBridgeState = readInitial();

export function mockSystemTimezone(): string {
  return settingsBridge.systemTimezone || DEFAULT_SYSTEM_TIMEZONE;
}

export function mockPublicBranding(): { product_name: string; login_description: string } {
  return {
    product_name: settingsBridge.productName || DEFAULT_PRODUCT_NAME,
    login_description: settingsBridge.loginDescription,
  };
}

function persist(): void {
  try {
    localStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({
        systemTimezone: settingsBridge.systemTimezone,
        queryApprovalEnabled: settingsBridge.queryApprovalEnabled,
        executionRestrictionEnabled: settingsBridge.executionRestrictionEnabled,
        executionWindows: settingsBridge.executionWindows,
        productName: settingsBridge.productName,
        loginDescription: settingsBridge.loginDescription,
      }),
    );
  } catch {
    // Storage unavailable (non-browser): module state only.
  }
}

/** Written by the admin settings PUT; unknown keys are ignored. */
export function applySettingsToBridge(namespace: string, settings: unknown): void {
  if (settings === null || typeof settings !== "object") return;
  const record = settings as Record<string, unknown>;
  if (
    namespace === "general" &&
    typeof record.system_timezone === "string" &&
    record.system_timezone.trim() !== ""
  ) {
    settingsBridge.systemTimezone = record.system_timezone.trim();
    persist();
  }
  if (namespace === "query" && typeof record.approval_enabled === "boolean") {
    settingsBridge.queryApprovalEnabled = record.approval_enabled;
    persist();
  }
  if (namespace === "execution") {
    if (typeof record.restriction_enabled === "boolean") {
      settingsBridge.executionRestrictionEnabled = record.restriction_enabled;
    }
    if (Array.isArray(record.windows)) {
      const windows: MockExecutionWindow[] = [];
      for (const entry of record.windows) {
        if (entry === null || typeof entry !== "object") continue;
        const window = entry as Partial<MockExecutionWindow>;
        if (
          Array.isArray(window.days_of_week) &&
          typeof window.start_local_time === "string" &&
          typeof window.end_local_time === "string"
        ) {
          windows.push({
            days_of_week: window.days_of_week.filter((day): day is string => typeof day === "string"),
            start_local_time: window.start_local_time,
            end_local_time: window.end_local_time,
          });
        }
      }
      settingsBridge.executionWindows = windows;
      persist();
    }
  }
  if (namespace === "branding") {
    if (typeof record.product_name === "string" && record.product_name.trim() !== "") {
      settingsBridge.productName = record.product_name.trim();
    }
    if (typeof record.login_description === "string") {
      settingsBridge.loginDescription = record.login_description.trim();
    }
    persist();
  }
}

/** Test seam: vitest worlds mutate the bridge via PUT handlers; the browser
 * persists across page loads via localStorage instead of resetting. */
export function resetSettingsBridge(): void {
  settingsBridge.systemTimezone = DEFAULT_SYSTEM_TIMEZONE;
  settingsBridge.queryApprovalEnabled = true;
  settingsBridge.executionRestrictionEnabled = false;
  settingsBridge.executionWindows = [];
  settingsBridge.productName = DEFAULT_PRODUCT_NAME;
  settingsBridge.loginDescription = "";
  try {
    localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Storage unavailable: module state reset above.
  }
}
