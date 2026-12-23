#!/usr/bin/env node
// Verifies the Portcullis business semantic text tokens keep WCAG 2.1 AA
// contrast (>= 4.5:1) against --card in both :root and .dark. Token values are
// parsed from src/app/styles/global.css; only oklch(...) and var(...) aliases
// are understood so a new colour syntax fails loudly instead of silently
// disabling the check.
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const CSS_PATH = path.join(ROOT, "src/app/styles/global.css");
const MIN_CONTRAST = 4.5;
// Text-safe semantic token families (see the global.css §4 comment). Chart
// series are excluded: they are categorical fills, not text.
const TOKEN_PREFIXES = ["--risk-", "--exec-", "--state-", "--tone-"];

const css = readFileSync(CSS_PATH, "utf8");

function extractBlock(selector) {
  const marker = `${selector} {`;
  const start = css.indexOf(marker);
  if (start < 0) throw new Error(`selector ${selector} not found in ${CSS_PATH}`);
  let depth = 0;
  let bodyStart = -1;
  for (let i = start + marker.length - 1; i < css.length; i += 1) {
    if (css[i] === "{") {
      depth += 1;
      if (depth === 1) bodyStart = i + 1;
    } else if (css[i] === "}") {
      depth -= 1;
      if (depth === 0) return css.slice(bodyStart, i);
    }
  }
  throw new Error(`unbalanced block for ${selector}`);
}

function parseVars(body) {
  const vars = new Map();
  const cleaned = body.replace(/\/\*[\s\S]*?\*\//g, "");
  for (const match of cleaned.matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/gi)) {
    vars.set(match[1].trim(), match[2].trim());
  }
  return vars;
}

function resolveVar(vars, value, depth = 0) {
  if (depth > 8) return value;
  const match = /^var\(\s*(--[a-z0-9-]+)\s*\)$/i.exec(value);
  if (!match) return value;
  return resolveVar(vars, vars.get(match[1]) ?? value, depth + 1);
}

function oklchToLinearSrgb(value) {
  const match = /^oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*[\d.]+)?\s*\)$/.exec(value);
  if (!match) return null;
  const [l, c, h] = [Number(match[1]), Number(match[2]), Number(match[3])];
  const hue = (h * Math.PI) / 180;
  const a = c * Math.cos(hue);
  const b = c * Math.sin(hue);
  const l_ = l + 0.3963377774 * a + 0.2158037573 * b;
  const m_ = l - 0.1055613458 * a - 0.0638541728 * b;
  const s_ = l - 0.0894841775 * a - 1.291485548 * b;
  const L = l_ ** 3;
  const M = m_ ** 3;
  const S = s_ ** 3;
  const clamp = (x) => Math.min(1, Math.max(0, x));
  return [
    clamp(4.0767416621 * L - 3.3077115913 * M + 0.2309699292 * S),
    clamp(-1.2684380046 * L + 2.6097574011 * M - 0.3413193965 * S),
    clamp(-0.0041960863 * L - 0.7034186147 * M + 1.707614701 * S),
  ];
}

function relativeLuminance([r, g, b]) {
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrastRatio(fg, bg) {
  const a = relativeLuminance(fg);
  const b = relativeLuminance(bg);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

const errors = [];
let checked = 0;
for (const selector of [":root", ".dark"]) {
  const vars = parseVars(extractBlock(selector));
  const cardValue = resolveVar(vars, vars.get("--card") ?? "");
  const card = oklchToLinearSrgb(cardValue);
  if (card === null) {
    errors.push(`${selector}: --card is not a resolvable oklch() colour (got "${cardValue}")`);
    continue;
  }
  for (const [name, raw] of vars) {
    if (!TOKEN_PREFIXES.some((prefix) => name.startsWith(prefix))) continue;
    // `*-fill` tokens are badge backgrounds, not text colours.
    if (name.endsWith("-fill")) continue;
    const value = resolveVar(vars, raw);
    const colour = oklchToLinearSrgb(value);
    if (colour === null) {
      errors.push(`${selector} ${name}: unsupported colour syntax "${value}"`);
      continue;
    }
    const ratio = contrastRatio(colour, card);
    checked += 1;
    if (ratio < MIN_CONTRAST) {
      errors.push(`${selector} ${name}: contrast ${ratio.toFixed(2)} < ${MIN_CONTRAST} against --card`);
    }
  }
}

if (errors.length > 0) {
  console.error(`token contrast check failed (${errors.length}):`);
  for (const error of errors) console.error(`  - ${error}`);
  process.exit(1);
}
console.log(`token contrast check passed (${checked} token/theme pairs >= ${MIN_CONTRAST}:1 against --card)`);
