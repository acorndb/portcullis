import { create } from "zustand";
import type { SessionRole } from "@/app/shell/nav-model";

/**
 * Development-only role-preview state (D18).
 *
 * The toolbar only offers account-role presets ("user", "dba"); the preview
 * never touches per-order approver/executor relationships, which stay
 * server-computed from the frozen actor slots.
 *
 * Purely in-memory (no localStorage or sessionStorage) so perspective overrides
 * never leak to browser storage and only attenuate privileges on top of the
 * active authenticated identity. Production builds strip the UI loader and
 * request header injection via `import.meta.env.DEV`, and the Go backend rejects
 * or ignores the header outside development mode.
 */
export type DevViewAsRole = "none" | "user" | "dba";

export const DEV_VIEW_AS_HEADER = "X-Portcullis-Dev-View-As";

const VALID_PRESETS: ReadonlySet<DevViewAsRole> = new Set(["none", "user", "dba"]);

const GLOBAL_KEY = "__PORTCULLIS_DEV_VIEW_AS__";

function publishGlobal(role: DevViewAsRole): void {
  const target = globalThis as Record<string, unknown>;
  if (role === "none") {
    Reflect.deleteProperty(target, GLOBAL_KEY);
  } else {
    target[GLOBAL_KEY] = role;
  }
}

export function normalizeDevViewAsRole(raw: unknown): DevViewAsRole {
  if (typeof raw !== "string") return "none";
  const normalized = raw.trim().toLowerCase() as DevViewAsRole;
  return VALID_PRESETS.has(normalized) ? normalized : "none";
}

interface DevViewAsState {
  role: DevViewAsRole;
  /**
   * Real account role captured when the preview starts, so the toolbar keeps
   * offering every lower preset after /users/me has been downgraded. Null while
   * no preview is active.
   */
  baseRole: SessionRole | null;
}

export const useDevViewAs = create<DevViewAsState>(() => ({
  role: "none",
  baseRole: null,
}));

export function getDevViewAs(): DevViewAsRole {
  return useDevViewAs.getState().role;
}

export function setDevViewAs(next: string, activeRole?: SessionRole): DevViewAsRole {
  const safe = normalizeDevViewAsRole(next);
  publishGlobal(safe);
  useDevViewAs.setState((state) => ({
    role: safe,
    baseRole: safe === "none" ? null : (state.baseRole ?? activeRole ?? null),
  }));
  return safe;
}

export function resetDevViewAs(): void {
  publishGlobal("none");
  useDevViewAs.setState({ role: "none", baseRole: null });
}
