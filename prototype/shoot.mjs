import { createRequire } from "node:module";
import path from "node:path";
import fs from "node:fs";

const require = createRequire(
  "/Users/zhengyukun/Gopath/src/github.com/acorndb/portcullis/frontend/package.json",
);
const { chromium } = require("@playwright/test");

const pages = [
  ["index.html", 900],
  ["home.html", 900],
  ["query-console.html", 900],
  ["query-switch.html", 900],
  ["query-empty.html", 900],
  ["workbench-tickets.html", 900],
  ["ticket-detail-change.html", 1120],
  ["ticket-detail-export.html", 1120],
  ["database-detail.html", 1520],
  ["submit-ticket.html", 1420],
  ["export-ticket.html", 900],
  ["export-approval.html", 900],
  ["datasource-access.html", 900],
  ["backup.html", 900],
  ["restore.html", 900],
];

const outDir = path.resolve("screenshots");
fs.mkdirSync(outDir, { recursive: true });

const browser = await chromium.launch({ channel: "chrome" });
const context = await browser.newContext({
  viewport: { width: 1440, height: 900 },
  deviceScaleFactor: 2,
  locale: "zh-CN",
});
const page = await context.newPage();

for (const [file, height] of pages) {
  await page.setViewportSize({ width: 1440, height });
  const url = `http://127.0.0.1:4310/${file}`;
  await page.goto(url, { waitUntil: "networkidle" });
  await page.waitForTimeout(250);
  const out = path.join(outDir, file.replace(".html", ".png"));
  await page.screenshot({ path: out });
  console.log("shot", out, `1440x${height}`);
}

await browser.close();
