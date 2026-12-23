#!/usr/bin/env node
// Writes the deterministic contract manifest binding v1 sources and generated
// frontend artifacts by SHA-256. `--check` verifies the manifest is current
// without writing.
import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const REPO = path.resolve(ROOT, "..");
const MANIFEST = path.join(ROOT, "src/api/generated/contract-manifest.json");
const checkOnly = process.argv.includes("--check");

function hashFile(file) {
  return createHash("sha256").update(readFileSync(file)).digest("hex");
}

function hashDir(dir) {
  const hash = createHash("sha256");
  const files = [];
  (function walk(current) {
    for (const entry of readdirSync(current, { withFileTypes: true }).sort((a, b) =>
      a.name.localeCompare(b.name),
    )) {
      const full = path.join(current, entry.name);
      if (entry.isDirectory()) walk(full);
      else files.push(full);
    }
  })(dir);
  for (const file of files) {
    hash.update(path.relative(dir, file).replaceAll(path.sep, "/"));
    hash.update("\0");
    hash.update(readFileSync(file));
    hash.update("\0");
  }
  return hash.digest("hex");
}

function entry(relPath) {
  const full = path.join(REPO, relPath);
  return { path: relPath, sha256: hashDir(full) };
}
function fileEntry(relPath) {
  const full = path.join(REPO, relPath);
  return { path: relPath, sha256: hashFile(full) };
}

const manifest = {
  contract_version: 2,
  generation_command: "pnpm api:generate",
  sources: {
    thrift: entry("idl/thrift"),
    openapi: fileEntry("idl/api/portcullis-v1.yaml"),
    error_codes: fileEntry("idl/contracts/error-codes.json"),
    operation_error_profiles: fileEntry("idl/contracts/operation-error-profiles.json"),
  },
  outputs: {
    typescript_client: entry("frontend/src/api/generated/client-v1"),
    business_error_catalog: fileEntry(
      "frontend/src/api/generated/projections/business-error-catalog.ts",
    ),
    operation_error_profiles: fileEntry(
      "frontend/src/api/generated/projections/operation-error-profiles.ts",
    ),
  },
};
const serialized = `${JSON.stringify(manifest, null, 2)}\n`;

if (checkOnly) {
  if (!existsSync(MANIFEST) || readFileSync(MANIFEST, "utf8") !== serialized) {
    console.error("contract manifest is stale; run `pnpm api:generate`");
    process.exit(1);
  }
  console.log("contract manifest check passed");
} else {
  writeFileSync(MANIFEST, serialized);
  console.log("contract manifest written");
}
