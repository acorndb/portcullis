#!/usr/bin/env node
// Builds the inventory of MSW mock routes under src/shared/mock and verifies
// every handler mounts a /api/v1 path. `--check` compares against the
// checked-in mock-routes.json without writing.
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const MOCK_DIR = path.join(ROOT, "src/shared/mock");
const OUT = path.join(ROOT, "mock-routes.json");
const checkOnly = process.argv.includes("--check");

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else if (/\.tsx?$/.test(entry.name) && !entry.name.endsWith(".test.ts")) out.push(full);
  }
  return out;
}

function stripComments(text) {
  return text
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/(^|[^:])\/\/[^\n]*/g, "$1");
}

function findFirstArg(text, openParenIndex) {
  let depth = 0;
  let quote = null;
  for (let i = openParenIndex; i < text.length; i += 1) {
    const ch = text[i];
    if (quote !== null) {
      if (ch === "\\") i += 1;
      else if (ch === quote) quote = null;
      continue;
    }
    if (ch === '"' || ch === "'" || ch === "`") {
      quote = ch;
      continue;
    }
    if (ch === "(" || ch === "[" || ch === "{") depth += 1;
    if (ch === ")" || ch === "]" || ch === "}") depth -= 1;
    if (ch === "," && depth === 1) return text.slice(openParenIndex + 1, i).trim();
    if (ch === ")" && depth === 0) return text.slice(openParenIndex + 1, i).trim();
  }
  throw new Error("unterminated http handler call");
}

function resolveExpression(expr, constants) {
  expr = expr.trim();
  const literal = /^(["'`])([\s\S]*)\1$/.exec(expr);
  if (literal) {
    if (literal[1] === "`") {
      return literal[2].replace(/\$\{([^}]+)\}/g, (_, name) => constants.get(name.trim()) ?? `\${${name}}`);
    }
    return literal[2];
  }
  if (constants.has(expr)) return constants.get(expr);
  const call = /^(v1Route|v1|route)\(\s*(["'`])([^"'`]+)\2\s*\)$/.exec(expr);
  if (call) return `*/api/v1${call[3]}`;
  if (expr.startsWith("/api/v1")) return `*/${expr}`;
  throw new Error(`unresolved route expression: ${expr}`);
}

const routes = new Map();
const failures = [];
for (const file of walk(MOCK_DIR)) {
  const text = stripComments(readFileSync(file, "utf8"));
  const constants = new Map();
  for (const match of text.matchAll(/\bconst\s+([A-Za-z_$][\w$]*)\s*=\s*(["'`])([^"'`]*)\2\s*;/g)) {
    constants.set(match[1], match[3]);
  }
  for (const match of text.matchAll(/http\.(get|post|put|patch|delete)\s*\(/g)) {
    const arg = findFirstArg(text, match.index + match[0].length - 1);
    try {
      const resolved = resolveExpression(arg, constants).replace(/^\*/, "");
      if (!/^\/api\/v1(\/|$)/.test(resolved)) {
        throw new Error(`route does not target /api/v1: ${resolved}`);
      }
      const key = `${match[1].toUpperCase()} ${resolved}`;
      routes.set(key, { method: match[1].toUpperCase(), path: resolved });
    } catch (error) {
      failures.push(`${path.relative(ROOT, file)}: ${error.message}`);
    }
  }
}

if (failures.length > 0) {
  console.error(`mock route scan failed (${failures.length}):`);
  for (const failure of failures) console.error(`  - ${failure}`);
  process.exit(1);
}

const inventory = {
  generated_by: "pnpm check:mock-routes (scripts/generate-mock-routes.mjs)",
  routes: [...routes.values()].sort((a, b) =>
    a.path === b.path ? a.method.localeCompare(b.method) : a.path.localeCompare(b.path),
  ),
};
const serialized = `${JSON.stringify(inventory, null, 2)}\n`;

if (checkOnly) {
  if (!existsSync(OUT) || readFileSync(OUT, "utf8") !== serialized) {
    console.error("mock-routes.json is stale; regenerate with node scripts/generate-mock-routes.mjs");
    process.exit(1);
  }
  console.log(`mock routes check passed (${inventory.routes.length} routes)`);
} else {
  writeFileSync(OUT, serialized);
  console.log(`mock routes written (${inventory.routes.length} routes)`);
}
