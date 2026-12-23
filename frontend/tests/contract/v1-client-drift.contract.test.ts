import { describe, expect, it } from "vitest";
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { BUSINESS_ERROR_CATALOG, SUCCESS_ERR_CODE } from "@/api/generated/projections/business-error-catalog";
import { OPERATION_ERROR_PROFILES } from "@/api/generated/projections/operation-error-profiles";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const FRONTEND = path.resolve(HERE, "..", "..");
const REPO = path.resolve(FRONTEND, "..");

function collectGeneratedExports(dir: string): Set<string> {
  const out = new Set<string>();
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      for (const name of collectGeneratedExports(full)) out.add(name);
    } else if (entry.name.endsWith(".ts")) {
      const text = readFileSync(full, "utf8");
      for (const match of text.matchAll(/export const (\w+)\s*=/g)) {
        if (match[1] !== undefined) out.add(match[1]);
      }
    }
  }
  return out;
}

interface ErrorEntry {
  err_code: number;
  name: string;
  retryability: string;
  domain: string;
  message: string;
}

describe("v1 contract drift gates", () => {
  it("binds every OpenAPI operationId to a generated client-v1 function and URL builder", () => {
    const openapi = readFileSync(path.join(REPO, "idl/api/portcullis-v1.yaml"), "utf8");
    const operations = [...openapi.matchAll(/\boperationId:\s*([A-Za-z0-9_]+)/g)]
      .map((match) => match[1])
      .filter((value): value is string => value !== undefined);
    expect(operations.length).toBeGreaterThan(0);
    const exported = collectGeneratedExports(path.join(FRONTEND, "src/api/generated/client-v1"));
    const missing: string[] = [];
    for (const operation of operations) {
      const capitalized = operation.charAt(0).toUpperCase() + operation.slice(1);
      if (!exported.has(operation)) missing.push(`${operation} (function)`);
      if (!exported.has(`get${capitalized}Url`)) missing.push(`get${capitalized}Url (URL builder)`);
    }
    expect(missing).toEqual([]);
  });

  it("keeps the generated error catalog in sync with idl/contracts/error-codes.json", () => {
    const source = JSON.parse(
      readFileSync(path.join(REPO, "idl/contracts/error-codes.json"), "utf8"),
    ) as { business_errors: ErrorEntry[] };
    expect(SUCCESS_ERR_CODE).toBe(0);
    expect(Object.keys(BUSINESS_ERROR_CATALOG.errors)).toHaveLength(source.business_errors.length);
    for (const entry of source.business_errors) {
      const generated = BUSINESS_ERROR_CATALOG.errors[String(entry.err_code)];
      expect(generated?.name).toBe(entry.name);
      expect(generated?.retryability).toBe(entry.retryability);
      expect(generated?.domain).toBe(entry.domain);
    }
  });

  it("keeps operation error profiles in sync with idl/contracts/operation-error-profiles.json", () => {
    const source = JSON.parse(
      readFileSync(path.join(REPO, "idl/contracts/operation-error-profiles.json"), "utf8"),
    ) as { profiles: Record<string, unknown> };
    expect(Object.keys(OPERATION_ERROR_PROFILES.profiles).sort()).toEqual(
      Object.keys(source.profiles).sort(),
    );
  });
});
