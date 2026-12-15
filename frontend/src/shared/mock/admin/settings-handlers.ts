import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { nowIsoSeconds as now } from "@/shared/mock/kit";
import { applySettingsToBridge } from "@/shared/mock/settings-bridge";
import { assessImpact, diffChangedPaths, verifyImpactToken } from "./helpers";
import { DEFAULT_SETTINGS, SEED_ADMIN_ID, SETTINGS_FIELD_IMPACT } from "./ids";
import { adminGuard, businessError, successEnvelope, versionMismatch, world } from "./state";

/**
 * Settings fixtures shared by the v4 and v1 mounts. The route builder keeps one
 * implementation; the per-namespace values stay dynamic on the wire because the
 * server validates them per namespace.
 */
export function adminSettingsHandlers(route: (relativePath: string) => string | RegExp): HttpHandler[] {
  return [
    http.get(route("/admin/settings/:namespace"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const ns = String(params.namespace);
      const current = world.settings.get(ns);
      if (current === undefined) return businessError(1002, "unknown settings namespace");
      return HttpResponse.json(
        successEnvelope({
          namespace: ns,
          schema_version: 1,
          settings: current.settings,
          version: current.version,
          updated_by: current.updated_by,
          updated_at: current.updated_at,
        }),
      );
    }),

    http.post(route("/admin/settings/:namespace/impact-assessments"), async ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const ns = String(params.namespace);
      if (world.settings.get(ns) === undefined) return businessError(1002, "unknown settings namespace");
      const body = (await request.json().catch(() => null)) as { settings?: Record<string, unknown> } | null;
      if (body === null || body.settings === undefined) return businessError(1001, "settings are required");
      const current = world.settings.get(ns);
      if (current === undefined) return businessError(1002, "unknown settings namespace");
      const assessment = assessImpact(ns, current.version, body.settings);
      if (assessment === null) return businessError(1002, "unknown settings namespace");
      return HttpResponse.json(successEnvelope(assessment));
    }),

    http.put(route("/admin/settings/:namespace"), async ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const ns = String(params.namespace);
      const current = world.settings.get(ns);
      if (current === undefined) return businessError(1002, "unknown settings namespace");
      if (versionMismatch(request, current.version)) return businessError(1004, "version mismatch");
      const body = (await request.json().catch(() => null)) as
        | { settings?: Record<string, unknown>; impact_token?: string | null }
        | null;
      if (body === null || body.settings === undefined) return businessError(1001, "settings are required");
      const proposedKeys = Object.keys(body.settings);
      const declaredKeys = Object.keys(DEFAULT_SETTINGS[ns] as object);
      const unknown = proposedKeys.filter((key) => !declaredKeys.includes(key));
      if (unknown.length > 0) return businessError(1001, `unknown settings fields: ${unknown.join(", ")}`);
      const changedPaths = diffChangedPaths(current.settings, body.settings);
      const impacts = SETTINGS_FIELD_IMPACT[ns] ?? {};
      const high = changedPaths.some((path) => {
        const impact = impacts[path.slice(1)];
        return impact === "high" || impact === "immediate";
      });
      if (high) {
        if (body.impact_token === undefined || body.impact_token === null || body.impact_token === "") {
          return businessError(1011, "impact confirmation required for a high-impact change");
        }
        const valid = verifyImpactToken(body.impact_token, ns, body.settings, current.version);
        if (!valid) return businessError(1011, "impact token invalid, expired or already consumed");
      }
      current.settings = Object.assign({}, DEFAULT_SETTINGS[ns], body.settings);
      applySettingsToBridge(ns, body.settings);
      current.version += 1;
      current.updated_by = SEED_ADMIN_ID;
      current.updated_at = now();
      const revisions = world.revisions.get(ns) ?? [];
      revisions.unshift({
        namespace: ns,
        version: current.version,
        changed_by: SEED_ADMIN_ID,
        changed_at: current.updated_at,
        changed_paths: changedPaths,
        impact_summary: { level: high ? "high" : "low", changed_paths: changedPaths },
      });
      world.revisions.set(ns, revisions);
      return HttpResponse.json(
        successEnvelope({
          namespace: ns,
          schema_version: 1,
          settings: current.settings,
          version: current.version,
          updated_by: current.updated_by,
          updated_at: current.updated_at,
        }),
      );
    }),

    http.get(route("/admin/settings/:namespace/schema"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const ns = String(params.namespace);
      if (world.settings.get(ns) === undefined) return businessError(1002, "unknown settings namespace");
      return HttpResponse.json(
        successEnvelope({
          namespace: ns,
          schema_version: 1,
          json_schema: { type: "object", additionalProperties: false },
          ui_hints: {},
        }),
      );
    }),

    http.get(route("/admin/settings/:namespace/revisions"), ({ params, request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const ns = String(params.namespace);
      const revisions = world.revisions.get(ns);
      if (revisions === undefined) return businessError(1002, "unknown settings namespace");
      const url = new URL(request.url);
      const limit = url.searchParams.get("limit");
      const capped = limit === null ? revisions : revisions.slice(0, Number(limit));
      return HttpResponse.json(
        successEnvelope({
          items: capped,
          page: { next_cursor: null, has_more: false },
        }),
      );
    }),
  ];
}
