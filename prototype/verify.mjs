import { createRequire } from "node:module";
const require = createRequire(
  "/Users/zhengyukun/Gopath/src/github.com/acorndb/portcullis/frontend/package.json",
);
const { chromium } = require("@playwright/test");

const browser = await chromium.launch({ channel: "chrome" });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
const checks = [];

await page.goto("http://127.0.0.1:4310/workbench-tickets.html", { waitUntil: "networkidle" });
const detailLinks = await page
  .locator('[data-panel="mine"] tbody tr a.link')
  .evaluateAll((nodes) => nodes.map((node) => node.getAttribute("href")));
checks.push(["change rows link to detail", detailLinks.filter((h) => h === "ticket-detail-change.html").length === 5]);
checks.push(["export rows link to detail", detailLinks.filter((h) => h === "ticket-detail-export.html").length === 3]);
checks.push(["workbench shows first page only", (await page.locator('[data-panel="mine"] tbody tr:not([hidden])').count()) === 5]);
const mineTotal = await page.locator('[data-panel="mine"] tbody tr').count();
await page.click('[data-panel="mine"] .pager-pages button[data-page="2"]');
checks.push([
  "workbench page 2 shows the next slice",
  (await page.locator('[data-panel="mine"] tbody tr:not([hidden])').count()) === Math.min(5, mineTotal - 5),
]);
await page.click("text=待我审批 (5)");
checks.push(["tickets tab switches", await page.locator('[data-panel="approvals"]').isVisible()]);
checks.push(["mine tab hides", !(await page.locator('[data-panel="mine"]').isVisible())]);

await page.goto("http://127.0.0.1:4310/query-console.html", { waitUntil: "networkidle" });
await page.selectOption("#db-select", "demo_billing");
checks.push(["database dropdown switches", (await page.locator("#db-select").inputValue()) === "demo_billing"]);
checks.push(["table list follows dropdown", (await page.locator("#table-list").innerText()).includes("invoices")]);

await page.goto("http://127.0.0.1:4310/home.html", { waitUntil: "networkidle" });
checks.push(["home rows link to database detail", (await page.locator("a[href=\"database-detail.html\"]").count()) === 4]);
await page.click('[data-group="workbench"] .nav-group-toggle');
checks.push(["nav group collapses", await page.locator('[data-group="workbench"]').evaluate((el) => el.classList.contains("collapsed"))]);
checks.push(["group badge appears when collapsed", await page.locator('[data-group="workbench"] .group-badge').isVisible()]);
await page.reload({ waitUntil: "networkidle" });
checks.push(["collapse persists across pages", await page.locator('[data-group="workbench"]').evaluate((el) => el.classList.contains("collapsed"))]);
await page.click('[data-group="workbench"] .nav-group-toggle');

await page.goto("http://127.0.0.1:4310/submit-ticket.html", { waitUntil: "networkidle" });
await page.selectOption("#ticket-type", { label: "数据变更（DML）" });
checks.push(["ticket type dropdown", (await page.locator("#ticket-type").inputValue()) === "数据变更（DML）"]);

await page.goto("http://127.0.0.1:4310/backup.html", { waitUntil: "networkidle" });
checks.push(["backup nav entry", await page.locator('[data-group="backup"] a[title="备份"]').isVisible()]);
checks.push(["backup policy cards", (await page.locator(".policy-card").count()) === 3]);
checks.push(["backup list paged", (await page.locator("#backup-table tbody tr:not([hidden])").count()) === 10]);
await page.click('[data-kind-filter="cleanup"]');
checks.push(["backup kind filter", (await page.locator("#backup-table tbody tr:not([hidden])").count()) === 2]);

await page.goto("http://127.0.0.1:4310/restore.html", { waitUntil: "networkidle" });
checks.push(["restore nav entry", await page.locator('[data-group="backup"] a[title="恢复"]').isVisible()]);
checks.push(["restore records listed", (await page.locator("#restore-table tbody tr:not([hidden])").count()) === 6]);
await page.click('[data-kind-filter="failed"]');
checks.push(["restore kind filter", (await page.locator("#restore-table tbody tr:not([hidden])").count()) === 1]);

for (const [name, ok] of checks) console.log(ok ? "PASS" : "FAIL", name);
await browser.close();
process.exit(checks.every(([, ok]) => ok) ? 0 : 1);
