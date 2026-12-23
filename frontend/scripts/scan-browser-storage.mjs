#!/usr/bin/env node
// Guards browser storage posture: literal storage keys are namespaced
// (`portcullis.*` / `portcullis-*`) apart from the shadcn theme key, storage
// never receives secret-looking values, and document.cookie writes stay in the
// locked registry / transport files.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SRC = path.join(ROOT, "src");
const ALLOWED_LITERAL_KEYS = new Set(["vite-ui-theme"]);
const COOKIE_WRITE_ALLOWLIST = new Set([
  "src/shared/api/mutator.ts",
  "src/shared/components/ui/sidebar.tsx",
]);
const SECRET_VALUE = /\.setItem\(\s*[^)]*\b(?:token|password|secret|credential|csrf)\b/i;

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.(ts|tsx)$/.test(entry.name)) out.push(full);
  }
  return out;
}

const violations = [];
for (const file of walk(SRC)) {
  const rel = path.relative(ROOT, file).replaceAll(path.sep, "/");
  if (
    /\.(test|spec)\./.test(rel) ||
    rel.startsWith("src/api/generated/") ||
    rel.startsWith("src/shared/mock/")
  ) {
    continue;
  }
  const lines = readFileSync(file, "utf8").split("\n");
  lines.forEach((line, index) => {
    const where = `${rel}:${index + 1}`;
    for (const match of line.matchAll(
      /(?:window\.)?(?:localStorage|sessionStorage)\.(?:getItem|setItem|removeItem)\(\s*(["'`])([^"'`]+)\1/g,
    )) {
      const key = match[2];
      if (!/^portcullis([.-]|$)/.test(key) && !ALLOWED_LITERAL_KEYS.has(key)) {
        violations.push(`${where}: storage key "${key}" must be namespaced under portcullis`);
      }
    }
    if (SECRET_VALUE.test(line)) {
      violations.push(`${where}: secret-looking value written to web storage`);
    }
    if (/document\.cookie\s*=/.test(line) && !COOKIE_WRITE_ALLOWLIST.has(rel)) {
      violations.push(`${where}: document.cookie write outside the allowed session transport`);
    }
  });
}

if (violations.length > 0) {
  console.error(`browser storage scan failed (${violations.length}):`);
  for (const violation of violations) console.error(`  - ${violation}`);
  process.exit(1);
}
console.log("browser storage scan passed");
