import { lazy } from "react";
import { createBrowserRouter, Navigate, Outlet } from "react-router";
import { ROUTE_ALIAS_MAP } from "@/shared/lib/route-aliases";
import { BlankLayout } from "@/app/layouts/blank-layout";
import { FullLayout } from "@/app/layouts/full-layout";
import {
  RedirectIfAuthenticated,
  RequireAdminCapability,
  RequireDbaOrAdmin,
  RequireSession,
} from "@/app/router/guards";
import { Loadable } from "@/app/router/loadable";

// Route-level code splitting is a machine gate (migration contract §8):
// every page is lazy and the admin bundle must not enter the first screen.
const LoginPage = lazy(() => import("@/routes/login/login-page"));

// The workspace home replaced the previous dashboard wholesale (owner ruling
// 2026-10-23); the /workspace/preview A/B route was retired with it.
const WorkspaceHomePage = lazy(() => import("@/routes/workspace/workspace-home-page"));
const ProfilePage = lazy(() => import("@/routes/profile/profile-page"));
const AuditRecordsPage = lazy(() => import("@/routes/records/audit-records-page"));
const QueryConsolePage = lazy(() => import("@/routes/query/query-console-page"));
const AdminUsersPage = lazy(() => import("@/routes/admin/admin-users-page"));
const AdminAnnouncementsPage = lazy(() => import("@/routes/admin/admin-announcements-page"));
const AdminIdentityProvidersPage = lazy(() => import("@/routes/admin/admin-identity-providers-page"));
const AdminSettingsNamespacePage = lazy(() => import("@/routes/admin/admin-settings-page"));
const AdminDatabasesPage = lazy(() => import("@/routes/admin/admin-databases-page"));
const DiagnosticsPage = lazy(() => import("@/routes/diagnostics/diagnostics-page"));
const TicketsPage = lazy(() => import("@/routes/tickets/tickets-page"));
const TicketCreatePage = lazy(() => import("@/routes/tickets/ticket-create-page"));
const TicketDetailPage = lazy(() => import("@/routes/tickets/ticket-detail-page"));
const DatabaseDetailPage = lazy(() => import("@/routes/databases/database-detail-page"));
const DatabaseAccessPage = lazy(() => import("@/routes/databases/database-access-page"));
const NotFoundPage = lazy(() => import("@/routes/not-found"));
const ForbiddenPage = lazy(() => import("@/routes/forbidden"));

export const appRouter = createBrowserRouter([
  {
    path: "/login",
    element: (
      <BlankLayout>
        <RedirectIfAuthenticated>{Loadable(LoginPage)}</RedirectIfAuthenticated>
      </BlankLayout>
    ),
  },
  {
    path: "/",
    element: (
      <RequireSession>
        <FullLayout />
      </RequireSession>
    ),
    children: [
      { index: true, element: <Navigate to="/workspace" replace /> },
      { path: "workspace", element: Loadable(WorkspaceHomePage) },
      // Database-first work-order surface (prototype 2026-11-30). The legacy
      // /changes/* and /approvals/* routes stay mounted while their pages are
      // folded into these tabs.
      { path: "tickets", element: Loadable(TicketsPage) },
      { path: "tickets/new", element: Loadable(TicketCreatePage) },
      { path: "tickets/:orderId", element: Loadable(TicketDetailPage) },
      { path: "databases/:databaseId", element: Loadable(DatabaseDetailPage) },
      { path: "databases/:databaseId/access", element: Loadable(DatabaseAccessPage) },
      { path: "changes/new", element: <Navigate to="/tickets/new" replace /> },
      { path: "changes/drafts/:draftId", element: <Navigate to="/tickets" replace /> },
      { path: "changes/mine", element: <Navigate to="/tickets?tab=mine" replace /> },
      {
        path: "changes/orders/:orderId",
        element: Loadable(TicketDetailPage),
      },
      { path: "approvals/changes", element: <Navigate to="/tickets?tab=approvals" replace /> },
      { path: "approvals/query-access", element: <Navigate to="/tickets?tab=approvals" replace /> },
      {
        // owner ruling 2026-10-31 (self-review/self-execute button split): the order detail entry from the approval queue
        // uses approval context — the detail page shows only Approve/Reject accordingly; /changes/orders/:id from My Orders
        // shows only Withdraw/Void (mutually exclusive when one user holds both roles).
        path: "approvals/orders/:orderId",
        element: Loadable(TicketDetailPage),
      },
      {
        path: "records",
        element: Loadable(AuditRecordsPage),
      },
      {
        path: "profile",
        element: Loadable(ProfilePage),
      },
      {
        path: "query",
        element: Loadable(QueryConsolePage),
      },
      {
        // Legacy flow-based entry; the database-first console replaced it.
        path: "query/flows",
        element: <Navigate to="/query" replace />,
      },
      {
        path: "query/sessions/:sessionId",
        element: <Navigate to="/query" replace />,
      },
      { path: "diagnostics", element: Loadable(DiagnosticsPage) },
      // Legacy admin path stays a redirect so existing links keep working.
      {
        path: "admin/diagnostics",
        element: <Navigate to="/diagnostics" replace />,
      },
      {
        // The settings family splits per namespace (migration contract §2).
        path: "admin/settings",
        element: <Navigate to="/admin/settings/general" replace />,
      },
      {
        // Database management is a DBA surface: dba or system administrator.
        element: (
          <RequireDbaOrAdmin>
            <Outlet />
          </RequireDbaOrAdmin>
        ),
        children: [
          { path: "admin/databases", element: Loadable(AdminDatabasesPage) },
        ],
      },
      {
        // Admin surfaces exist only behind the server-declared
        // `can_access_admin` capability (GET /users/me) — the guard is a
        // presentation boundary, the backend stays the authorization decision.
        element: (
          <RequireAdminCapability>
            <Outlet />
          </RequireAdminCapability>
        ),
        children: [
          { path: "admin/users", element: Loadable(AdminUsersPage) },

          { path: "admin/settings/:namespace", element: Loadable(AdminSettingsNamespacePage) },
          { path: "admin/announcements", element: Loadable(AdminAnnouncementsPage) },
          // Legacy LDAP/OIDC settings rebuilt as the identity provider surface (migration contract §2).
          { path: "admin/identity-providers", element: Loadable(AdminIdentityProvidersPage) },
        ],
      },
      // Alias redirects for contract/help knowledge-base routes so links never 404.
      ...Object.entries(ROUTE_ALIAS_MAP).map(([alias, target]) => ({
        path: alias.slice(1),
        element: <Navigate to={target} replace />,
      })),
    ],
  },
  { path: "/403", element: Loadable(ForbiddenPage) },
  { path: "*", element: <Navigate to="/404" replace /> },
  { path: "/404", element: Loadable(NotFoundPage) },
]);
