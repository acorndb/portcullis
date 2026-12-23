#!/usr/bin/env node
// Verifies the two first-release locales stay in lockstep: identical key sets,
// non-empty string values, and identical interpolation placeholder sets.
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const LOCALES = ["zh-CN", "en-US"];
const LOCALE_DIR = path.join(ROOT, "src/shared/i18n/locales");

function flatten(value, prefix = "", out = new Map()) {
  for (const [key, child] of Object.entries(value)) {
    const full = prefix === "" ? key : `${prefix}.${key}`;
    if (child !== null && typeof child === "object" && !Array.isArray(child)) {
      flatten(child, full, out);
    } else {
      out.set(full, child);
    }
  }
  return out;
}

function placeholders(text) {
  return [...String(text).matchAll(/\{\{\s*([^{}]+?)\s*\}\}/g)]
    .map((match) => match[1].trim())
    .sort()
    .join(",");
}

const catalogs = new Map();
for (const locale of LOCALES) {
  const file = path.join(LOCALE_DIR, `${locale}.json`);
  catalogs.set(locale, flatten(JSON.parse(readFileSync(file, "utf8"))));
}

const errors = [];
const allKeys = new Set();
for (const catalog of catalogs.values()) {
  for (const key of catalog.keys()) allKeys.add(key);
}

for (const key of [...allKeys].sort()) {
  for (const locale of LOCALES) {
    const catalog = catalogs.get(locale);
    if (!catalog.has(key)) {
      errors.push(`missing [${locale}] ${key}`);
      continue;
    }
    const value = catalog.get(key);
    if (typeof value !== "string" || value.trim() === "") {
      errors.push(`empty or non-string [${locale}] ${key}`);
    }
  }
  if (catalogs.get("zh-CN").has(key) && catalogs.get("en-US").has(key)) {
    const zh = placeholders(catalogs.get("zh-CN").get(key));
    const en = placeholders(catalogs.get("en-US").get(key));
    if (zh !== en) {
      errors.push(`placeholder mismatch ${key}: zh-CN [${zh}] vs en-US [${en}]`);
    }
  }
}

if (errors.length > 0) {
  console.error(`i18n check failed (${errors.length}):`);
  for (const error of errors.slice(0, 50)) console.error(`  - ${error}`);
  process.exit(1);
}
console.log(`i18n check passed (${allKeys.size} keys, locales: ${LOCALES.join(", ")})`);
