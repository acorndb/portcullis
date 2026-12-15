import { create } from "zustand";
import {
  DEV_VIEW_AS_HEADER,
  normalizeDevViewAsRole,
  type DevViewAsRole,
} from "@/shared/dev/dev-view-as";

/**
 * Mock identity dimension (D9, §18.44):
 * - `owner`: all-role real actor used by default in dev (`pnpm dev`) and static demo.
 * - `henry`: ordinary non-admin user (default in Vitest and Playwright E2E).
 * - `reviewer-a`: frozen approval-step actor.
 * - `executor-a`: frozen execution-step actor.
 *
 * Ids mirror the MySQL auto-increment user keys.
 */
export type MockIdentity = "owner" | "henry" | "reviewer-a" | "executor-a";

export interface MockIdentityUser {
  id: number;
  username: string;
}

export const MOCK_IDENTITIES: Record<MockIdentity, MockIdentityUser> = {
  owner: { id: 1, username: "owner" },
  henry: { id: 2, username: "henry" },
  "reviewer-a": { id: 3, username: "reviewer-a" },
  "executor-a": { id: 4, username: "executor-a" },
};

/** Stable role-slot ids for fixture seeding (frozen snapshots and flow templates). */
export const MOCK_IDENTITY_IDS = {
  owner: MOCK_IDENTITIES.owner.id,
  submitter: MOCK_IDENTITIES.henry.id,
  reviewer: MOCK_IDENTITIES["reviewer-a"].id,
  executor: MOCK_IDENTITIES["executor-a"].id,
} as const;

export const IDENTITY_STORAGE_KEY = "portcullis-mock-identity";

export function isMockIdentity(raw: unknown): raw is MockIdentity {
  return raw === "owner" || raw === "henry" || raw === "reviewer-a" || raw === "executor-a";
}

export function defaultMockIdentity(): MockIdentity {
  return import.meta.env.MODE === "development" || import.meta.env.VITE_DEMO_MODE === "true"
    ? "owner"
    : "henry";
}

export function readStoredIdentity(): MockIdentity {
  const value = localStorage.getItem(IDENTITY_STORAGE_KEY);
  return isMockIdentity(value) ? value : defaultMockIdentity();
}

/** Identity of the current session, read per request. */
export function currentIdentity(): MockIdentityUser {
  return MOCK_IDENTITIES[readStoredIdentity()];
}

export function currentIdentityId(): number {
  return currentIdentity().id;
}

/** Username for a known fixture identity id; unknown ids stay explicit (`unknown-<id>`). */
export function identityUsernameOf(userId: number): string {
  const found = Object.values(MOCK_IDENTITIES).find((identity) => identity.id === userId);
  return found?.username ?? `unknown-${String(userId)}`;
}

export const useMockIdentity = create<{ identity: MockIdentity }>(() => ({
  identity: defaultMockIdentity(),
}));

export function setMockIdentity(identity: MockIdentity): void {
  localStorage.setItem(IDENTITY_STORAGE_KEY, identity);
  useMockIdentity.setState({ identity });
  window.dispatchEvent(new CustomEvent("portcullis:mock-identity"));
}

/** Read dev-only downgrade preset from the request header; ignored outside `DEV`. */
export function readDevViewAs(request?: Request): DevViewAsRole {
  if (!import.meta.env.DEV) return "none";
  return normalizeDevViewAsRole(request?.headers.get(DEV_VIEW_AS_HEADER));
}

/** True only when the active identity holds admin capability and is not downgraded via D18. */
export function effectiveCanAccessAdmin(behavior: string, request?: Request): boolean {
  if (behavior === "expired") return false;
  const baseAdmin = behavior === "admin" || readStoredIdentity() === "owner";
  if (!baseAdmin) return false;
  return readDevViewAs(request) === "none";
}

/**
 * Database management admits the dba preview in addition to admin. It is a
 * narrower gate than admin so a dba preview cannot reach users/announcements.
 */
export function effectiveCanManageDatabases(behavior: string, request?: Request): boolean {
  if (behavior === "expired") return false;
  if (effectiveCanAccessAdmin(behavior, request)) return true;
  const baseAdmin = behavior === "admin" || readStoredIdentity() === "owner";
  return baseAdmin && readDevViewAs(request) === "dba";
}

/** Effective account role after the dev preview, matching the backend middleware rules. */
export function effectiveRole(behavior: string, request?: Request): "admin" | "dba" | "user" {
  if (effectiveCanAccessAdmin(behavior, request)) return "admin";
  if (effectiveCanManageDatabases(behavior, request)) return "dba";
  return "user";
}

/** Strict identity equality check — never grants cross-user slots. */
export function holdsActorSlot(userId: number): boolean {
  return userId === currentIdentityId();
}
