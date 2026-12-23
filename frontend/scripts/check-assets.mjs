#!/usr/bin/env node
// Verifies the brand/font asset manifest: every listed file exists in the
// working tree with the recorded byte size and SHA-256.
import { createHash } from "node:crypto";
import { readFileSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const MANIFEST = path.join(ROOT, "src/assets/brand/asset-manifest.json");
const manifest = JSON.parse(readFileSync(MANIFEST, "utf8"));

const errors = [];
for (const asset of manifest.assets ?? []) {
  const file = path.join(ROOT, asset.path);
  let bytes;
  try {
    bytes = readFileSync(file);
  } catch {
    errors.push(`${asset.path}: missing`);
    continue;
  }
  const size = statSync(file).size;
  const sha256 = createHash("sha256").update(bytes).digest("hex");
  if (asset.bytes !== undefined && size !== asset.bytes) {
    errors.push(`${asset.path}: bytes ${size} != manifest ${asset.bytes}`);
  }
  if (asset.sha256 !== undefined && sha256 !== asset.sha256) {
    errors.push(`${asset.path}: sha256 ${sha256} != manifest ${asset.sha256}`);
  }
}

if (errors.length > 0) {
  console.error(`asset check failed (${errors.length}):`);
  for (const error of errors) console.error(`  - ${error}`);
  process.exit(1);
}
console.log(`asset check passed (${(manifest.assets ?? []).length} manifest entries)`);
