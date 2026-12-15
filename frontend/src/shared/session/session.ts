import type { SessionRole } from "@/app/shell/nav-model";
import type { GetCurrentUserResponse } from "@/api/generated/client-v1/schemas";

type CurrentUser = GetCurrentUserResponse;

/**
 * Presentation-layer view of the authenticated identity, derived from the
 * generated `CurrentUser` contract (GET /users/me). The server session cookie
 * is the only auth boundary: `role` drives navigation visibility and
 * `can_access_admin` drives route guards — never a client-side authorization
 * decision.
 */
export interface SessionUser {
  displayName: string;
  /** Account role declared by GET /users/me; drives which nav entries render. */
  role: SessionRole;
  canAccessAdmin: boolean;
}

/**
 * The generated contract currently declares role as user|admin; the backend
 * will emit dba once the account model gains that value. Read it defensively
 * so the nav starts honouring dba without a contract regeneration.
 */
function declaredRole(currentUser: CurrentUser): string {
  const raw = (currentUser as { role?: unknown }).role;
  return typeof raw === "string" ? raw : "";
}

function roleOf(currentUser: CurrentUser): SessionRole {
  const declared = declaredRole(currentUser);
  if (currentUser.is_builtin_admin || currentUser.can_access_admin || declared === "admin") {
    return "admin";
  }
  return declared === "dba" ? "dba" : "user";
}

/**
 * The nav IA filter stays a presentation concern: entries are filtered by the
 * server-declared account role, and business relationships (approver/executor)
 * are resolved per resource inside the pages.
 */
export function sessionRole(user: SessionUser): SessionRole {
  return user.role;
}

export function toSessionUser(currentUser: CurrentUser): SessionUser {
  return {
    displayName: currentUser.display_name,
    role: roleOf(currentUser),
    canAccessAdmin: currentUser.can_access_admin,
  };
}

export function sessionRoleFromCurrentUser(currentUser: CurrentUser | null): SessionRole {
  if (currentUser === null) return "user";
  return sessionRole(toSessionUser(currentUser));
}
