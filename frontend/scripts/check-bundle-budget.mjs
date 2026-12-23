#!/usr/bin/env node
// Measures the built production bundle and maintains bundle-budget.json.
// Default mode records the current sizes (review the diff before committing
// an increase); `--no-write` fails when the build exceeds the recorded budget.
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const DIST = path.join(ROOT, "dist");
const BUDGET = path.join(ROOT, "bundle-budget.json");
const verifyOnly = process.argv.includes("--no-write");

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else out.push(full);
  }
  return out;
}

if (!existsSync(DIST)) {
  console.error("dist/ not found; run `pnpm build` before the bundle check");
  process.exit(1);
}

let jsBytes = 0;
let cssBytes = 0;
for (const file of walk(DIST)) {
  if (!/\.(js|css)$/.test(file)) continue;
  const gz = gzipSync(readFileSync(file)).length;
  if (file.endsWith(".js")) jsBytes += gz;
  else cssBytes += gz;
}
const current = {
  generated_by: "pnpm check:bundle (scripts/check-bundle-budget.mjs)",
  js_gzip_bytes: jsBytes,
  css_gzip_bytes: cssBytes,
  total_gzip_bytes: jsBytes + cssBytes,
};

if (verifyOnly) {
  if (!existsSync(BUDGET)) {
    console.error("bundle-budget.json missing; run `pnpm check:bundle` after reviewing bundle sizes");
    process.exit(1);
  }
  const budget = JSON.parse(readFileSync(BUDGET, "utf8"));
  const over = [];
  for (const key of ["js_gzip_bytes", "css_gzip_bytes", "total_gzip_bytes"]) {
    if (typeof budget[key] === "number" && current[key] > budget[key]) {
      over.push(`${key}: ${current[key]} > budget ${budget[key]}`);
    }
  }
  if (over.length > 0) {
    console.error("bundle budget exceeded:");
    for (const line of over) console.error(`  - ${line}`);
    process.exit(1);
  }
  console.log(
    `bundle budget check passed (js ${current.js_gzip_bytes} B gz, css ${current.css_gzip_bytes} B gz)`,
  );
} else {
  writeFileSync(BUDGET, `${JSON.stringify(current, null, 2)}\n`);
  console.log(
    `bundle budget written (js ${current.js_gzip_bytes} B gz, css ${current.css_gzip_bytes} B gz)`,
  );
}
