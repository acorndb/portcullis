#!/usr/bin/env node
// Forbids raw colour literals in product source outside the design-token
// stylesheet. Brand marks (inline SVG gradients) and the token CSS files are
// the only intentional exceptions.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SRC = path.join(ROOT, "src");
const ALLOWLIST = new Set(
  [
    "src/app/styles/global.css",
    "src/app/styles/shadcn-tailwind.css",
    "src/app/shell/brand-logo.tsx",
  ].map((p) => path.join(ROOT, p)),
);
const RAW_COLOR = /#[0-9a-fA-F]{3,8}\b|(?:rgba?|hsla?|oklch)\(/;

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules") continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      out.push(...walk(full));
    } else if (/\.(ts|tsx|css)$/.test(entry.name)) {
      out.push(full);
    }
  }
  return out;
}

function isExcluded(file) {
  const rel = path.relative(ROOT, file).replaceAll(path.sep, "/");
  return (
    ALLOWLIST.has(file) ||
    /\.(test|spec)\./.test(rel) ||
    rel.includes("shared/mock/") ||
    rel.startsWith("src/api/generated/") ||
    rel.startsWith("src/shared/components/ui/") ||
    rel.startsWith("src/shared/hooks/")
  );
}

const violations = [];
for (const file of walk(SRC)) {
  if (isExcluded(file)) continue;
  const lines = readFileSync(file, "utf8").split("\n");
  lines.forEach((line, index) => {
    const trimmed = line.trim();
    if (trimmed.startsWith("//") || trimmed.startsWith("*") || trimmed.startsWith("/*")) return;
    if (RAW_COLOR.test(line)) {
      violations.push(`${path.relative(ROOT, file)}:${index + 1}: ${trimmed}`);
    }
  });
}

if (violations.length > 0) {
  console.error(`raw colour scan failed (${violations.length}):`);
  for (const violation of violations) console.error(`  - ${violation}`);
  process.exit(1);
}
console.log("raw colour scan passed (no raw colour literals outside design tokens)");
