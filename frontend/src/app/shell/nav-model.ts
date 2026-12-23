import {
  Activity,
  BellRing,
  BookMarked,
  ClipboardCheck,
  Database,
  DatabaseBackup,
  FileText,
  Gauge,
  House,
  Logs,
  Megaphone,
  Radar,
  RotateCcw,
  ScrollText,
  Settings,
  Stethoscope,
  Terminal,
  Users,
  type LucideIcon,
} from "lucide-react";

/**
 * First-level navigation information architecture, aligned with the
 * database-first prototype (2026-12-01) and the end-state capability map:
 * 首页 / 工作台 / 观测诊断 (all users) / 运维管理 / 备份恢复 (dba) /
 * 系统管理 (admin, bottom).
 *
 * Presentation-layer visibility is NOT an authorization boundary — the backend
 * remains default-deny.
 */
export type NavVisibility = "all" | "dba" | "admin";

export interface NavItem {
  /** i18n key under nav.* */
  labelKey: string;
  to: string;
  icon: LucideIcon;
  visibility: NavVisibility;
  /** Additional route prefixes (outside `to` sub-paths) that keep this entry highlighted. */
  activePrefixes?: readonly string[];
  /**
   * True while the destination page does not exist yet: the sidebar renders a
   * non-navigable button and the command menu skips the entry.
   */
  disabled?: boolean;
}

export interface NavGroup {
  /** The unlabeled top group renders without a heading. */
  labelKey?: string;
  items: NavItem[];
}

export const NAV_GROUPS: NavGroup[] = [
  {
    items: [{ labelKey: "nav.home", to: "/workspace", icon: House, visibility: "all" }],
  },
  {
    labelKey: "nav.group.workspace",
    items: [
      { labelKey: "nav.query", to: "/query", activePrefixes: ["/query/sessions", "/databases"], icon: Terminal, visibility: "all" },
      { labelKey: "nav.tickets", to: "/tickets", activePrefixes: ["/changes", "/approvals"], icon: FileText, visibility: "all" },
    ],
  },
  {
    labelKey: "nav.group.observability",
    items: [
      { labelKey: "nav.observability.alerts", to: "/observability/alerts", icon: BellRing, visibility: "all", disabled: true },
      { labelKey: "nav.observability.dashboards", to: "/observability/dashboards", icon: Activity, visibility: "all", disabled: true },
      { labelKey: "nav.observability.performance", to: "/observability/performance", icon: Gauge, visibility: "all", disabled: true },
      // The page still runs on the admin-only build until the user-scoped
      // reader lands, so non-admins hit the 403 page.
      { labelKey: "nav.observability.diagnostics", to: "/diagnostics", icon: Stethoscope, visibility: "all" },
    ],
  },
  {
    labelKey: "nav.group.ops",
    items: [
      { labelKey: "nav.ops.logs", to: "/admin/ops/logs", icon: Logs, visibility: "admin", disabled: true },
      { labelKey: "nav.ops.inspections", to: "/admin/ops/inspections", icon: ClipboardCheck, visibility: "admin", disabled: true },
      { labelKey: "nav.ops.playbooks", to: "/admin/ops/playbooks", icon: BookMarked, visibility: "admin", disabled: true },
      { labelKey: "nav.ops.collection", to: "/admin/ops/collection", icon: Radar, visibility: "admin", disabled: true },
      // Database management belongs to the DBA operations surface, not to the
      // system-configuration group.
      { labelKey: "nav.admin.datasources", to: "/admin/databases", icon: Database, visibility: "dba" },
    ],
  },
  {
    // Backup and restore are two dba entries; neither lives under the /admin prefix.
    labelKey: "nav.group.backup",
    items: [
      { labelKey: "nav.backup", to: "/backup", icon: DatabaseBackup, visibility: "dba", disabled: true },
      { labelKey: "nav.restore", to: "/restore", icon: RotateCcw, visibility: "dba", disabled: true },
    ],
  },
  {
    labelKey: "nav.group.admin",
    items: [
      { labelKey: "nav.admin.users", to: "/admin/users", icon: Users, visibility: "admin" },
      { labelKey: "nav.admin.announcements", to: "/admin/announcements", icon: Megaphone, visibility: "admin" },
      { labelKey: "nav.auditRecords", to: "/records", icon: ScrollText, visibility: "all" },
      {
        labelKey: "nav.admin.settings",
        to: "/admin/settings",
        activePrefixes: ["/admin/identity-providers"],
        icon: Settings,
        visibility: "admin",
      },
    ],
  },
];

export type SessionRole = "admin" | "dba" | "user";

function normalizePathname(pathname: string): string {
  return pathname.replace(/\/+$/, "") || "/";
}

function matchesRoutePrefix(pathname: string, prefix: string): boolean {
  const normalizedPath = normalizePathname(pathname);
  const normalizedPrefix = normalizePathname(prefix);
  if (normalizedPrefix === "/") {
    return normalizedPath === "/";
  }
  return (
    normalizedPath === normalizedPrefix ||
    normalizedPath.startsWith(`${normalizedPrefix}/`)
  );
}

/** Match the item's own sub-paths and any configured sibling route prefixes on path segment boundaries. */
export function isNavItemActive(
  item: Pick<NavItem, "to" | "activePrefixes">,
  pathname: string,
): boolean {
  const candidates = item.activePrefixes
    ? [item.to, ...item.activePrefixes]
    : [item.to];
  return candidates.some((prefix) => matchesRoutePrefix(pathname, prefix));
}

export function filterNavGroups(groups: NavGroup[], role: SessionRole): NavGroup[] {
  const isVisible = (item: NavItem) =>
    item.visibility === "all" || item.visibility === role || role === "admin";
  return groups
    .map((group) => ({
      ...group,
      items: group.items.filter(isVisible),
    }))
    // A group whose every entry is filtered out does not render its heading.
    .filter((group) => group.items.length > 0);
}
