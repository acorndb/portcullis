import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { fixtureId, nowIsoSeconds as now } from "@/shared/mock/kit";
import {
  applyCredentialReplacement,
  datasourceView,
  testPurposeOfWrite,
  tlsFromWrite,
  touchedCredentialPurposes,
  validateDatasourceWrite,
} from "./helpers";
import { PURPOSES } from "./ids";
import {
  databaseAdminGuard,
  businessError,
  matchesQ,
  mockLatencyMs,
  pageOf,
  searchOf,
  sleep,
  successEnvelope,
  taskResponse,
  versionMismatch,
  world,
} from "./state";
import type { CredentialLike, FixtureDatasource } from "./types";

/**
 * Datasource fixtures shared by the v4 and v1 mock mounts. The route builder
 * keeps one implementation; the connection test always returns the async task
 * shape because both surfaces create the same task and the client polls it.
 */
export function adminDatasourceHandlers(route: (relativePath: string) => string | RegExp): HttpHandler[] {
  return [
    http.get(route("/admin/databases"), async ({ request }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const limit = url.searchParams.get("limit");
      const after = url.searchParams.get("after");
      const engine = url.searchParams.get("engine");
      const compatibilityMode = url.searchParams.get("compatibility_mode");
      const credentialMode = url.searchParams.get("credential_mode");
      const referenced = url.searchParams.get("referenced");
      const items = [...world.datasources.values()]
        .filter((ds) => engine === null || ds.engine === engine)
        .filter((ds) => compatibilityMode === null || ds.compatibility_mode === compatibilityMode)
        .filter((ds) => {
          if (credentialMode === null) return true;
          const readWrite = ds.credentials.execution !== undefined;
          return (credentialMode === "read_write") === readWrite;
        })
        .filter((ds) => {
          if (referenced === null) return true;
          const isReferenced = ds.referenced_by_flow_count > 0;
          return (referenced === "true") === isReferenced;
        })
        .filter((ds) => matchesQ([ds.name, ds.host], searchOf(url)))
        .map(datasourceView);
      await sleep(mockLatencyMs());
      return HttpResponse.json(successEnvelope(pageOf(items, limit === null ? null : Number(limit), after)));
    }),

    http.post(route("/admin/databases"), async ({ request }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const body = (await request.json().catch(() => null)) as Record<string, unknown> | null;
      if (body === null) return businessError(1001, "body is required");
      const validationError = validateDatasourceWrite(body);
      if (validationError !== null) return businessError(1001, validationError);
      const duplicate = [...world.datasources.values()].some((ds) => ds.name === body.name);
      if (duplicate) return businessError(1005, "datasource name already exists");
      const applied = applyCredentialReplacement({}, body.credentials as CredentialLike[]);
      if (typeof applied === "string") return businessError(1001, applied);
      const tls = tlsFromWrite(body);
      const ts = now();
      const id = fixtureId();
      const ds: FixtureDatasource = {
        id,
        name: body.name as string,
        engine: body.engine as string,
        compatibility_mode: body.compatibility_mode as string,
        deployment_kind: body.deployment_kind as string,
        host: typeof body.host === "string" ? body.host : "",
        port: Number(body.port ?? 0),
        database_name: (body.database_name as string | null) ?? null,
        enabled: Boolean(body.enabled),
        test_purpose: testPurposeOfWrite(body),
        credential_status: {},
        referenced_by_flow_count: 0,
        version: 1,
        created_at: ts,
        updated_at: ts,
        credentials: applied,
        tls,
        capabilities: null,
      };
      touchedCredentialPurposes(ds);
      world.datasources.set(id, ds);
      return HttpResponse.json(successEnvelope(datasourceView(ds)));
    }),

    http.get(route("/admin/databases/:datasourceId"), ({ request, params }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const ds = world.datasources.get(Number(params.datasourceId));
      if (ds === undefined) return businessError(1002, "datasource not found");
      return HttpResponse.json(successEnvelope(datasourceView(ds)));
    }),

    http.put(route("/admin/databases/:datasourceId"), async ({ request, params }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const ds = world.datasources.get(Number(params.datasourceId));
      if (ds === undefined) return businessError(1002, "datasource not found");
      if (versionMismatch(request, ds.version)) return businessError(1004, "version mismatch");
      const body = (await request.json().catch(() => null)) as Record<string, unknown> | null;
      if (body === null) return businessError(1001, "body is required");
      const validationError = validateDatasourceWrite(body);
      if (validationError !== null) return businessError(1001, validationError);
      const duplicate = [...world.datasources.values()].some(
        (other) => other.id !== ds.id && other.name === body.name,
      );
      if (duplicate) return businessError(1005, "datasource name already exists");
      const applied = applyCredentialReplacement(ds.credentials, body.credentials as CredentialLike[]);
      if (typeof applied === "string") return businessError(1001, applied);
      ds.tls = tlsFromWrite(body);
      if (typeof body.name === "string" && body.name !== "") ds.name = body.name;
      ds.engine = body.engine as string;
      ds.compatibility_mode = body.compatibility_mode as string;
      ds.deployment_kind = body.deployment_kind as string;
      if (typeof body.host === "string") ds.host = body.host;
      if (typeof body.port === "number") ds.port = body.port;
      if (typeof body.enabled === "boolean") ds.enabled = body.enabled;
      if ("database_name" in body) ds.database_name = (body.database_name as string | null) ?? null;
      ds.test_purpose = testPurposeOfWrite(body);
      ds.credentials = applied;
      ds.version += 1;
      ds.updated_at = now();
      touchedCredentialPurposes(ds);
      return HttpResponse.json(successEnvelope(datasourceView(ds)));
    }),

    http.delete(route("/admin/databases/:datasourceId"), ({ request, params }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const ds = world.datasources.get(Number(params.datasourceId));
      if (ds === undefined) return businessError(1002, "datasource not found");
      if (versionMismatch(request, ds.version)) return businessError(1004, "version mismatch");
      if (ds.referenced_by_flow_count > 0) {
        return businessError(1107, "datasource is still referenced by flows");
      }
      world.datasources.delete(ds.id);
      return HttpResponse.json(successEnvelope(null));
    }),

    http.post(route("/admin/databases/:datasourceId/connection-tests"), async ({ params, request }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const ds = world.datasources.get(Number(params.datasourceId));
      if (ds === undefined) return businessError(1002, "datasource not found");
      const body = (await request.json().catch(() => null)) as { purpose?: string } | null;
      if (body === null || !PURPOSES.includes(body.purpose as (typeof PURPOSES)[number])) {
        return businessError(1001, "connection test purpose is required");
      }
      const credentialMissing = ds.credentials[body.purpose as (typeof PURPOSES)[number]] === undefined;
      const unreachableTarget = (ds.host === "127.0.0.1" && ds.port >= 59000) || ds.host.endsWith(".invalid");
      const failed = credentialMissing || unreachableTarget;
      return taskResponse(
        "admin_connection_test",
        `/admin/databases/${String(ds.id)}/capabilities`,
        () => {
          if (failed) return;
          const ts = now();
          ds.capabilities = {
            database_id: ds.id,
            detected_version: ds.engine === "postgresql" ? "16.3" : "8.0.36",
            identity_fingerprint: `${ds.engine}:${ds.name}:inst-stable`,
            capabilities: {
              change_review: true,
              execution: ds.engine !== "postgresql",
              query: true,
              export: true,
              gh_ost: false,
            },
            checked_at: ts,
          };
        },
        failed,
      );
    }),

    http.get(route("/admin/databases/:datasourceId/capabilities"), ({ request, params }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const ds = world.datasources.get(Number(params.datasourceId));
      if (ds === undefined) return businessError(1002, "datasource not found");
      if (ds.capabilities === null) return businessError(1002, "capabilities not probed yet");
      return HttpResponse.json(successEnvelope(ds.capabilities));
    }),
  ];
}
