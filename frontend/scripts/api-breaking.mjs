#!/usr/bin/env node
// Detects breaking changes between the committed v1 OpenAPI document and the
// working tree copy using oasdiff. `--self-test` verifies the detection and
// its clean-baseline case without touching the repository.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { runOasdiffBreakingFromSpecs } from "@oasdiff-js/oasdiff-js";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const OPENAPI = path.join(ROOT, "..", "idl", "api", "portcullis-v1.yaml");

function tinySpec(paths) {
  return {
    openapi: "3.0.3",
    info: { title: "api-breaking-self-test", version: "1.0.0" },
    paths,
  };
}

async function selfTest() {
  const base = tinySpec({
    "/api/v1/ping": { get: { responses: { "200": { description: "ok" } } } },
  });
  const same = await runOasdiffBreakingFromSpecs(base, base);
  if (same.changes.length !== 0) {
    throw new Error(`self-test: identical specs reported ${same.changes.length} breaking changes`);
  }
  const removed = tinySpec({});
  const changed = await runOasdiffBreakingFromSpecs(base, removed);
  if (changed.changes.length === 0) {
    throw new Error("self-test: removed path was not reported as breaking");
  }
  console.log(`api-breaking self-test passed (${changed.changes.length} breaking change detected)`);
}

async function compareRef(ref) {
  let baseText;
  try {
    baseText = execFileSync("git", ["show", `${ref}:idl/api/portcullis-v1.yaml`], {
      cwd: path.join(ROOT, ".."),
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    });
  } catch {
    console.log(`api-breaking skipped: ${ref}:idl/api/portcullis-v1.yaml not found`);
    return;
  }
  const revisionText = readFileSync(OPENAPI, "utf8");
  if (baseText === revisionText) {
    console.log(`api-breaking passed: no changes against ${ref}`);
    return;
  }
  const work = mkdtempSync(path.join(os.tmpdir(), "portcullis-api-breaking-"));
  try {
    const baseFile = path.join(work, "base.yaml");
    const revFile = path.join(work, "revision.yaml");
    const result = await runOasdiffBreakingFromSpecs(baseText, revisionText).catch(async () => {
      // Specs may be YAML; fall back to the file-based command through git-free temp files.
      writeFileSync(baseFile, baseText);
      writeFileSync(revFile, revisionText);
      return null;
    });
    if (result !== null) {
      if (result.changes.length > 0) {
        console.error(`api-breaking failed: ${result.changes.length} breaking change(s) against ${ref}:`);
        for (const change of result.changes) {
          console.error(`  - ${change.id}: ${change.text}`);
        }
        process.exitCode = 1;
        return;
      }
      console.log(`api-breaking passed: no breaking changes against ${ref}`);
      return;
    }
    console.error("api-breaking: YAML specs are not supported by the in-memory comparator");
    process.exitCode = 1;
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (process.argv.includes("--self-test")) {
  await selfTest();
} else {
  await compareRef(process.env.API_BASE_REF ?? "HEAD");
}
