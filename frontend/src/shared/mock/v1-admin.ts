import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { adminFixtureTask } from "@/shared/mock/admin-fixture";
import { adminDatasourceHandlers } from "@/shared/mock/admin/datasource-handlers";
import { adminSettingsHandlers } from "@/shared/mock/admin/settings-handlers";
import {
  adminUserHandlers,
  identityProviderHandlers,
} from "@/shared/mock/admin/identity-handlers";
import { businessError, successEnvelope } from "@/shared/mock/admin/state";

/**
 * /api/v1 admin mocks (users, identity providers, datasources, settings, async tasks).
 * They reuse the same stateful fixtures as the v4 surface through
 * route-parameterized factories; the v1 identity connection test returns the
 * synchronous stages/outcome projection while datasource probes keep the async
 * task shape and poll the shared task store.
 */

const v1 = (path: string): string => `*/api/v1${path}`;

function taskHandler(): HttpHandler {
  return http.get(v1("/tasks/:taskId"), ({ params }) => {
    const task = adminFixtureTask(Number(params.taskId));
    if (task !== null) return HttpResponse.json(successEnvelope({ ...task }));
    return businessError(1002, "task not found");
  });
}

export function v1AdminHandlers(): HttpHandler[] {
  return [
    taskHandler(),
    ...adminUserHandlers(v1),
    ...identityProviderHandlers(v1, () =>
      HttpResponse.json(
        successEnvelope({ stages: ["load_secret", "connect", "bind"], outcome: "succeeded" }),
      ),
    ),
    ...adminDatasourceHandlers(v1),
    ...adminSettingsHandlers(v1),
  ];
}
