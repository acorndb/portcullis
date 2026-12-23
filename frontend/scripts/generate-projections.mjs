#!/usr/bin/env node
// Generates the frontend contract projections from idl/contracts/*.json:
//   error-codes.json                 -> projections/business-error-catalog.ts
//   operation-error-profiles.json    -> projections/operation-error-profiles.ts
import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const REPO = path.resolve(ROOT, "..");
const OUT_DIR = path.join(ROOT, "src/api/generated/projections");

const HEADER = (source) =>
  `// GENERATED FILE — do not edit by hand.\n` +
  `// Source: ${source} (hash-bound in src/api/generated/contract-manifest.json)\n` +
  `// Regenerate with: pnpm api:generate\n`;

function indentBlock(value) {
  return JSON.stringify(value, null, 2).replace(/\n/g, "\n  ");
}

const catalog = JSON.parse(
  readFileSync(path.join(REPO, "idl/contracts/error-codes.json"), "utf8"),
);
const errors = {};
for (const item of [...catalog.business_errors].sort((a, b) => a.err_code - b.err_code)) {
  errors[String(item.err_code)] = {
    name: item.name,
    retryability: item.retryability,
    domain: item.domain,
  };
}
const catalogSource = `${HEADER("idl/contracts/error-codes.json")}export const SUCCESS_ERR_CODE: number = 0;

export const BUSINESS_HTTP_STATUS: number = 200;

export interface BusinessErrorCatalogEntry {
  name: string;
  retryability: string;
  domain: string;
}

export const BUSINESS_ERROR_CATALOG: {
  errors: Record<string, BusinessErrorCatalogEntry>;
} = {
  errors: ${indentBlock(errors)},
} as const;
`;

const profilesJson = JSON.parse(
  readFileSync(path.join(REPO, "idl/contracts/operation-error-profiles.json"), "utf8"),
);
const profileSource = `${HEADER("idl/contracts/operation-error-profiles.json")}export interface OperationErrorProfile {
  err_codes: number[];
  operations: string[];
}

export const OPERATION_ERROR_PROFILES: {
  profiles: Record<string, OperationErrorProfile>;
  semantics: {
    unlistedBusinessErrorIsContractViolation: boolean;
  };
} = {
  profiles: ${indentBlock(profilesJson.profiles)},
  semantics: ${indentBlock(profilesJson.semantics)},
} as const;
`;

writeFileSync(path.join(OUT_DIR, "business-error-catalog.ts"), catalogSource);
writeFileSync(path.join(OUT_DIR, "operation-error-profiles.ts"), profileSource);
console.log("projections generated from idl/contracts");
