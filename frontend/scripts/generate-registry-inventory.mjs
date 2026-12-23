#!/usr/bin/env node
// Pins the locked registry output (src/shared/components/ui/** and
// src/shared/hooks/**) by file hash. `--check` verifies the checked-in
// registry-inventory.json without writing.
import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const INVENTORY = path.join(ROOT, "registry-inventory.json");
const DIRS = ["src/shared/components/ui", "src/shared/hooks"];
const checkOnly = process.argv.includes("--check");

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(full));
    else out.push(full);
  }
  return out;
}

const files = DIRS.flatMap((dir) => walk(path.join(ROOT, dir)))
  .map((file) => {
    const data = readFileSync(file);
    return {
      path: path.relative(ROOT, file).replaceAll(path.sep, "/"),
      bytes: data.length,
      sha256: createHash("sha256").update(data).digest("hex"),
    };
  })
  .sort((a, b) => a.path.localeCompare(b.path));

const inventory = {
  generated_by: "pnpm check:registry (scripts/generate-registry-inventory.mjs)",
  entries: files,
};
const serialized = `${JSON.stringify(inventory, null, 2)}\n`;

if (checkOnly) {
  if (!existsSync(INVENTORY) || readFileSync(INVENTORY, "utf8") !== serialized) {
    console.error("registry inventory is stale; regenerate with node scripts/generate-registry-inventory.mjs");
    process.exit(1);
  }
  console.log(`registry inventory check passed (${files.length} entries)`);
} else {
  writeFileSync(INVENTORY, serialized);
  console.log(`registry inventory written (${files.length} entries)`);
}
