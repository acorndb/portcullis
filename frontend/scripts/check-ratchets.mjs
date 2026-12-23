#!/usr/bin/env node
// Ratchet baseline for frontend debt markers. Counts may only go down; a new
// occurrence fails the check until the baseline is deliberately updated with
// `node scripts/check-ratchets.mjs --write`.
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SRC = path.join(ROOT, "src");
const BASELINE = path.join(ROOT, "scripts/ratchets.json");

const PATTERNS = {
  eslint_disable: /eslint-disable/g,
  ts_ignore: /@ts-(?:ignore|expect-error)/g,
  as_unknown_as: /as\s+unknown\s+as/g,
  todo_fixme: /\b(?:TODO|FIXME)\b/g,
};

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.(ts|tsx)$/.test(entry.name)) out.push(full);
  }
  return out;
}

function collect() {
  const counts = Object.fromEntries(Object.keys(PATTERNS).map((key) => [key, 0]));
  for (const file of walk(SRC)) {
    const rel = path.relative(ROOT, file).replaceAll(path.sep, "/");
    if (rel.startsWith("src/api/generated/")) continue;
    const text = readFileSync(file, "utf8");
    for (const [key, pattern] of Object.entries(PATTERNS)) {
      counts[key] += [...text.matchAll(pattern)].length;
    }
  }
  return counts;
}

export function compare(baseline, current) {
  const regressions = [];
  for (const [key, count] of Object.entries(current)) {
    const limit = baseline[key];
    if (typeof limit === "number" && count > limit) {
      regressions.push(`${key}: ${count} > baseline ${limit}`);
    }
  }
  return regressions;
}

function selfTest() {
  const regressions = compare({ a: 2 }, { a: 3 });
  if (regressions.length !== 1) throw new Error("self-test: regression not detected");
  if (compare({ a: 2 }, { a: 2 }).length !== 0) throw new Error("self-test: equal counts rejected");
  if (compare({ a: 2 }, { a: 1 }).length !== 0) throw new Error("self-test: reduction rejected");
  console.log("ratchet self-test passed (3 cases)");
}

const current = collect();
if (process.argv.includes("--self-test")) {
  selfTest();
} else if (process.argv.includes("--write")) {
  writeFileSync(BASELINE, `${JSON.stringify(current, null, 2)}\n`);
  console.log(`ratchet baseline written: ${JSON.stringify(current)}`);
} else {
  if (!existsSync(BASELINE)) {
    console.error("scripts/ratchets.json missing; run `node scripts/check-ratchets.mjs --write`");
    process.exit(1);
  }
  const baseline = JSON.parse(readFileSync(BASELINE, "utf8"));
  const regressions = compare(baseline, current);
  if (regressions.length > 0) {
    console.error("ratchet check failed:");
    for (const line of regressions) console.error(`  - ${line}`);
    process.exit(1);
  }
  console.log(`ratchet check passed (${JSON.stringify(current)})`);
}
