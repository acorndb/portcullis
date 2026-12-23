import { describe, expect, it } from "vitest";
import { filterNavGroups, isNavItemActive, NAV_GROUPS } from "./nav-model";

describe("navigation IA (end-state capability map, 2026-12-01)", () => {
  it("declares flat monitoring entries and collapsible groups in order", () => {
    expect(NAV_GROUPS.map((group) => group.labelKey)).toEqual([
      undefined,
      "nav.group.workspace",
      undefined,
      undefined,
      undefined,
      undefined,
      "nav.group.backup",
      "nav.group.ops",
      "nav.group.admin",
    ]);
  });

  it("工作台 contains SQL 查询 and 工单管理", () => {
    const workspaceItems = NAV_GROUPS.find((group) => group.labelKey === "nav.group.workspace")?.items.map(
      (item) => item.labelKey,
    );
    expect(workspaceItems).toEqual(["nav.query", "nav.tickets"]);
  });

  it("alerts, dashboards, performance and diagnostics are flat top-level entries", () => {
    const flatItems = NAV_GROUPS.filter((group) => group.labelKey === undefined).flatMap((group) =>
      group.items.map((item) => item.labelKey),
    );
    expect(flatItems).toEqual([
      "nav.home",
      "nav.observability.alerts",
      "nav.observability.dashboards",
      "nav.observability.performance",
      "nav.observability.diagnostics",
    ]);
  });

  it("运维管理 starts with 日志服务, keeps the operations entries and ends with 数据库管理; 备份恢复 is two dba entries outside /admin", () => {
    const opsItems = NAV_GROUPS.find((group) => group.labelKey === "nav.group.ops")?.items.map(
      (item) => item.labelKey,
    );
    expect(opsItems).toEqual([
      "nav.ops.logs",
      "nav.ops.inspections",
      "nav.ops.playbooks",
      "nav.ops.collection",
      "nav.admin.datasources",
    ]);
    const databaseItem = NAV_GROUPS.find((group) => group.labelKey === "nav.group.ops")?.items.find(
      (item) => item.labelKey === "nav.admin.datasources",
    );
    expect(databaseItem?.to).toBe("/admin/databases");
    expect(databaseItem?.visibility).toBe("dba");
    const backupGroup = NAV_GROUPS.find((group) => group.labelKey === "nav.group.backup");
    expect(backupGroup?.items.map((item) => item.labelKey)).toEqual(["nav.backup", "nav.restore"]);
    for (const item of backupGroup?.items ?? []) {
      expect(item.visibility).toBe("dba");
      expect(item.to.startsWith("/admin")).toBe(false);
    }
    expect(backupGroup?.items.map((item) => item.to)).toEqual(["/backup", "/restore"]);
  });

  it("系统管理 keeps admin entries plus 审计记录 — 数据库管理 moved to 运维管理", () => {
    const adminItems = NAV_GROUPS.find((group) => group.labelKey === "nav.group.admin")?.items.map(
      (item) => item.labelKey,
    );
    expect(adminItems).toEqual([
      "nav.admin.users",
      "nav.admin.announcements",
      "nav.auditRecords",
      "nav.admin.settings",
    ]);
    expect(adminItems).not.toContain("nav.admin.datasources");
    expect(adminItems).not.toContain("nav.admin.diagnostics");
  });

  it("every unimplemented entry is disabled, and only those are", () => {
    const disabled = NAV_GROUPS.flatMap((group) => group.items)
      .filter((item) => item.disabled)
      .map((item) => item.labelKey);
    expect(disabled).toEqual([
      "nav.observability.alerts",
      "nav.observability.dashboards",
      "nav.observability.performance",
      "nav.backup",
      "nav.restore",
      "nav.ops.logs",
      "nav.ops.inspections",
      "nav.ops.playbooks",
      "nav.ops.collection",
    ]);
  });

  it("has no AI group and no chat route — v4 has no chat shell", () => {
    expect(NAV_GROUPS.some((group) => (group.labelKey ?? "").toLowerCase().includes("ai"))).toBe(false);
    const flat = NAV_GROUPS.flatMap((group) => group.items);
    expect(flat.some((item) => item.to.includes("chat"))).toBe(false);
  });

  it("everything outside the user-facing entries is admin- or dba-visible only", () => {
    const userVisible = new Set([
      "nav.home",
      "nav.query",
      "nav.tickets",
      "nav.observability.alerts",
      "nav.observability.dashboards",
      "nav.observability.performance",
      "nav.observability.diagnostics",
      "nav.auditRecords",
    ]);
    for (const item of NAV_GROUPS.flatMap((group) => group.items)) {
      if (!userVisible.has(item.labelKey)) {
        expect(["admin", "dba"]).toContain(item.visibility);
      }
    }
  });
});

describe("filterNavGroups", () => {
  it("shows only user-visible entries to a plain user", () => {
    const visibleKeys = filterNavGroups(NAV_GROUPS, "user").flatMap((group) =>
      group.items.map((item) => item.labelKey),
    );
    expect(visibleKeys).toEqual([
      "nav.home",
      "nav.query",
      "nav.tickets",
      "nav.observability.alerts",
      "nav.observability.dashboards",
      "nav.observability.performance",
      "nav.observability.diagnostics",
      "nav.auditRecords",
    ]);
  });

  it("shows every group to admin", () => {
    const visible = filterNavGroups(NAV_GROUPS, "admin");
    expect(visible).toHaveLength(NAV_GROUPS.length);
  });

  it("shows the dba entries to dba and admin but not to a plain user", () => {
    const keys = (role: "admin" | "dba" | "user") =>
      filterNavGroups(NAV_GROUPS, role).flatMap((group) => group.items.map((item) => item.labelKey));
    expect(keys("dba")).toContain("nav.admin.datasources");
    expect(keys("dba")).toContain("nav.backup");
    expect(keys("admin")).toContain("nav.admin.datasources");
    expect(keys("admin")).toContain("nav.backup");
    expect(keys("user")).not.toContain("nav.admin.datasources");
    expect(keys("user")).not.toContain("nav.backup");
    expect(keys("user")).not.toContain("nav.admin.settings");
  });

  it("gives dba only the database entry inside 运维管理", () => {
    const opsGroup = filterNavGroups(NAV_GROUPS, "dba").find(
      (group) => group.labelKey === "nav.group.ops",
    );
    expect(opsGroup?.items.map((item) => item.labelKey)).toEqual(["nav.admin.datasources"]);
  });

  it("drops a group entirely when all of its entries are filtered out", () => {
    const backupGroup = NAV_GROUPS.find((candidate) => candidate.labelKey === "nav.group.backup");
    if (!backupGroup) throw new Error("backup group missing from NAV_GROUPS");
    const singleDbaGroup = [{ labelKey: "nav.group.backup", items: backupGroup.items }];
    expect(filterNavGroups(singleDbaGroup, "user")).toEqual([]);
  });
});

describe("isNavItemActive", () => {
  const allItems = NAV_GROUPS.flatMap((group) => group.items);

  it.each<[string, string]>([
    ["/workspace", "nav.home"],
    ["/tickets", "nav.tickets"],
    ["/tickets/new", "nav.tickets"],
    ["/tickets/ord-1", "nav.tickets"],
    // Legacy change/approval routes remain highlighted under the unified work-order entry.
    ["/changes/mine", "nav.tickets"],
    ["/changes/orders/ord-1", "nav.tickets"],
    ["/approvals/changes", "nav.tickets"],
    ["/approvals/query-access", "nav.tickets"],
    ["/records", "nav.auditRecords"],
    ["/query", "nav.query"],
    ["/query/sessions/qs-1", "nav.query"],
    ["/databases/db-1", "nav.query"],
    ["/diagnostics", "nav.observability.diagnostics"],
    ["/backup", "nav.backup"],
    ["/restore", "nav.restore"],
    ["/admin/databases", "nav.admin.datasources"],
    ["/admin/databases/db-1", "nav.admin.datasources"],
    ["/admin/settings", "nav.admin.settings"],
    ["/admin/settings/general", "nav.admin.settings"],
    ["/admin/settings/execution/", "nav.admin.settings"],
    ["/admin/identity-providers", "nav.admin.settings"],
    ["/admin/identity-providers/oidc-1", "nav.admin.settings"],
  ])("highlights exactly %s -> %s", (pathname, expectedLabelKey) => {
    const activeKeys = allItems
      .filter((item) => isNavItemActive(item, pathname))
      .map((item) => item.labelKey);
    expect(activeKeys).toEqual([expectedLabelKey]);
  });

  it.each([
    "/",
    "/profile",
    "/admin/settings-extra",
    "/admin/identity-providers-v2",
    "/query-other",
    "/records-backup",
    "/approvals-extra",
    "/changes-old",
    "/tickets-old",
    "/databases-old",
  ])("does not false-match sibling path %s on segment boundaries", (pathname) => {
    const activeKeys = allItems
      .filter((item) => isNavItemActive(item, pathname))
      .map((item) => item.labelKey);
    expect(activeKeys).toEqual([]);
  });
});
