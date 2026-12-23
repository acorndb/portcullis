#!/usr/bin/env node
// Rule 5: animations and transitions stay on the compositor. Product code may
// transition transform/opacity/filter/colour properties (including standalone
// `translate`/`scale`/`rotate`), never layout properties such as width,
// height, insets, margin/padding or grid templates. Locked registry output
// (src/shared/components/ui, src/shared/hooks) is pinned separately and
// excluded here, matching the eslint boundary.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SRC = path.join(ROOT, "src");
const LAYOUT_PROPERTIES = new Set([
  "width",
  "height",
  "inline-size",
  "block-size",
  "min-width",
  "min-height",
  "max-width",
  "max-height",
  "top",
  "right",
  "bottom",
  "left",
  "inset",
  "inset-block",
  "inset-inline",
  "margin",
  "margin-top",
  "margin-right",
  "margin-bottom",
  "margin-left",
  "padding",
  "padding-top",
  "padding-right",
  "padding-bottom",
  "padding-left",
  "gap",
  "row-gap",
  "column-gap",
  "flex-basis",
  "font-size",
  "line-height",
  "border-width",
  "grid-template-columns",
  "grid-template-rows",
]);

export function findMotionViolations(text) {
  const violations = [];
  if (/transition-all\b/.test(text)) {
    violations.push("transition-all transitions every property, including layout properties");
  }
  for (const match of text.matchAll(/transition-\[([^\]]+)\]/g)) {
    const properties = match[1]
      .split(",")
      .map((prop) => prop.trim().toLowerCase())
      .filter(Boolean);
    const layout = properties.filter((prop) => LAYOUT_PROPERTIES.has(prop));
    if (layout.length > 0) {
      violations.push(`transition-[${match[1]}] includes layout properties: ${layout.join(", ")}`);
    }
  }
  return violations;
}

function selfTest() {
  const cases = [
    ["transition-[opacity,scale,translate]", 0],
    ["transition-[color,background-color,scale]", 0],
    ["transition-[height]", 1],
    ["transition-[width,opacity]", 1],
    ["transition-all", 1],
  ];
  for (const [sample, expected] of cases) {
    const got = findMotionViolations(sample).length;
    if (got !== expected) {
      throw new Error(`scan-motion self-test failed for "${sample}": expected ${expected}, got ${got}`);
    }
  }
  console.log(`scan-motion self-test passed (${cases.length} cases)`);
}

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.(ts|tsx|css)$/.test(entry.name)) out.push(full);
  }
  return out;
}

function main() {
  if (process.argv.includes("--self-test")) {
    selfTest();
    return;
  }
  const violations = [];
  for (const file of walk(SRC)) {
    const relPath = path.relative(ROOT, file).replaceAll(path.sep, "/");
    if (
      /\.(test|spec)\./.test(relPath) ||
      relPath.startsWith("src/api/generated/") ||
      relPath.startsWith("src/shared/mock/") ||
      relPath.startsWith("src/shared/components/ui/") ||
      relPath.startsWith("src/shared/hooks/")
    ) {
      continue;
    }
    const text = readFileSync(file, "utf8");
    for (const violation of findMotionViolations(text)) {
      violations.push(`${relPath}: ${violation}`);
    }
  }
  if (violations.length > 0) {
    console.error(`motion scan failed (${violations.length}):`);
    for (const violation of violations) console.error(`  - ${violation}`);
    process.exit(1);
  }
  console.log("motion scan passed (compositor-only transitions)");
}

if (import.meta.url === `file://${process.argv[1]}`) {
  main();
}
