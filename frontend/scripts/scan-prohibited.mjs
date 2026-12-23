#!/usr/bin/env node
// Mirrors the repo's prohibited-pattern rules as a standalone gate:
//   - no naked `absolute z-50` overlay positioning (Base UI / usePortalAnchor)
//   - no `as unknown as` type escapes in feature/route code
//   - no bare fetch() outside the shared transport / SSE / dev-dimension files
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SRC = path.join(ROOT, "src");
const FETCH_ALLOWLIST = new Set(
  [
    "src/shared/api/mutator.ts",
    "src/features/assistant/use-assistant.ts",
    "src/shared/mock/client-dimensions.ts",
  ].map((p) => path.join(ROOT, p)),
);

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.(ts|tsx)$/.test(entry.name)) out.push(full);
  }
  return out;
}

function rel(file) {
  return path.relative(ROOT, file).replaceAll(path.sep, "/");
}

const violations = [];
for (const file of walk(SRC)) {
  const relPath = rel(file);
  if (
    /\.(test|spec)\./.test(relPath) ||
    relPath.startsWith("src/api/generated/") ||
    relPath.startsWith("src/shared/mock/") ||
    relPath.startsWith("src/shared/components/ui/")
  ) {
    continue;
  }
  const text = readFileSync(file, "utf8");
  const lines = text.split("\n");
  const isFeatureOrRoute = relPath.startsWith("src/features/") || relPath.startsWith("src/routes/");
  lines.forEach((line, index) => {
    const where = `${relPath}:${index + 1}`;
    if (/\babsolute\b[^"'`]*\bz-50\b|\bz-50\b[^"'`]*\babsolute\b/.test(line)) {
      violations.push(`${where}: naked absolute z-50 overlay (use Base UI or createPortal + usePortalAnchor)`);
    }
    if (isFeatureOrRoute && /\bas\s+unknown\s+as\b/.test(line)) {
      violations.push(`${where}: 'as unknown as' type escape in feature/route code`);
    }
    if (
      !FETCH_ALLOWLIST.has(file) &&
      !relPath.startsWith("src/shared/components/ui/") &&
      /(?:^|[^\w.])fetch\s*\(/.test(line) &&
      !/^\s*\/\//.test(line)
    ) {
      violations.push(`${where}: direct fetch() outside the shared API transport`);
    }
  });
}

if (violations.length > 0) {
  console.error(`prohibited-pattern scan failed (${violations.length}):`);
  for (const violation of violations) console.error(`  - ${violation}`);
  process.exit(1);
}
console.log("prohibited-pattern scan passed");
