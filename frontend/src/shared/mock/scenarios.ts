import type { HttpHandler } from "msw";
import type { SetupWorker } from "msw/browser";
import type { SetupServer } from "msw/node";
import { assistantFixtureHandlers } from "@/shared/mock/assistant/handlers";
import { v1AdminHandlers } from "@/shared/mock/v1-admin";
import { v1AnnouncementHandlers } from "@/shared/mock/v1-announcements";
import { v1AuditHandlers } from "@/shared/mock/v1-audit";
import { v1AuthMockHandlers } from "@/shared/mock/auth-handlers";
import { v1DatabaseHandlers } from "@/shared/mock/v1-databases";
import { v1HomeHandlers } from "@/shared/mock/v1-home";
import { v1WorkOrderHandlers } from "@/shared/mock/v1-workorders";

/**
 * MSW handler set for the /api/v1 mock world. The v4 surface was retired, so
 * the former scenario layer is a no-op kept for the shared boot sites.
 */
export const DEMO_REQUEST_ID = "22222222-2222-4222-8222-222222222222";

export function v1Handlers(): HttpHandler[] {
  return [
    ...v1AuthMockHandlers(),
    ...v1HomeHandlers(),
    ...v1AnnouncementHandlers(),
    ...v1DatabaseHandlers(),
    ...v1WorkOrderHandlers(),
    ...v1AuditHandlers(),
    ...v1AdminHandlers(),
    ...assistantFixtureHandlers(),
  ];
}

export function baseHandlers(): HttpHandler[] {
  return [];
}

/** Vitest: scenario overrides retired with the v4 fixture world. */
export function applyScenarioToServer(_server: SetupServer, _scenario: string): void {}

/** Browser dev/e2e: scenario overrides retired with the v4 fixture world. */
export function applyScenarioToWorker(_worker: SetupWorker, _scenario: string): void {}
