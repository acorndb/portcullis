import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import {
  databaseAdminGuard,
  pageOf,
  problem,
  requireSession,
  successEnvelope,
  world,
} from "@/shared/mock/admin/state";
import type { FixtureDatasource } from "@/shared/mock/admin/types";

/**
 * /api/v1 database-first mocks (MySQL-backed surface). Kept OUT of
 * baseHandlers() for the same reason as the v1 announcements: the v4
 * conformance gate only accepts v4 operation routes. They mirror the catalog
 * read model (summary + profile + tables + members) closely enough for the
 * mock preview and page tests; catalog-only columns stay null.
 */

interface MockMember {
  user_id: number;
  username: string;
  display_name: string;
  source: string;
  can_query: boolean;
  granted_at?: string;
}

const membersByDatabase = new Map<number, MockMember[]>();

function summaryOf(datasource: FixtureDatasource) {
  return {
    id: datasource.id,
    name: datasource.name,
    engine: datasource.engine,
    compatibility_mode: datasource.compatibility_mode,
    deployment_kind: datasource.deployment_kind,
    host: datasource.host,
    port: datasource.port,
    database_name: datasource.database_name ?? undefined,
    enabled: datasource.enabled,
    credential_status: datasource.credential_status,
    tls_verified: datasource.tls !== null,
    referenced_by_flow_count: datasource.referenced_by_flow_count,
    version: datasource.version,
    created_at: datasource.created_at,
    updated_at: datasource.updated_at,
    can_query: true,
    can_export: false,
  };
}

function datasourceByID(id: number): FixtureDatasource | undefined {
  return [...world.datasources.values()].find((row) => row.id === id);
}

const V1 = "*/api/v1/databases";

export function v1DatabaseHandlers(): HttpHandler[] {
  return [
    http.get(V1, ({ request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const q = url.searchParams.get("q") ?? "";
      const rows = [...world.datasources.values()]
        .filter((row) => q === "" || row.name.toLowerCase().includes(q.toLowerCase()))
        .sort((a, b) => a.name.localeCompare(b.name))
        .map(summaryOf);
      const limit = url.searchParams.get("limit");
      return HttpResponse.json(
        successEnvelope(pageOf(rows, limit === null ? null : Number(limit), url.searchParams.get("after"))),
      );
    }),

    http.get(`${V1}/:databaseId/tables`, ({ request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const limit = url.searchParams.get("limit");
      return HttpResponse.json(
        successEnvelope(pageOf([], limit === null ? null : Number(limit), url.searchParams.get("after"))),
      );
    }),

    http.get(`${V1}/:databaseId/members`, ({ params }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const databaseID = Number(params.databaseId);
      return HttpResponse.json(
        successEnvelope({ items: membersByDatabase.get(databaseID) ?? [] }),
      );
    }),

    http.post(`${V1}/:databaseId/members`, async ({ params, request }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const databaseID = Number(params.databaseId);
      const body = (await request.json()) as { user_id?: number };
      const owner = body.user_id === undefined ? undefined : world.users.get(body.user_id);
      const fallback = body.user_id === undefined ? "" : String(body.user_id);
      const row: MockMember = {
        user_id: body.user_id ?? 0,
        username: owner?.username ?? fallback,
        display_name: owner?.display_name ?? fallback,
        source: "admin",
        can_query: true,
        granted_at: new Date().toISOString(),
      };
      membersByDatabase.set(databaseID, [...(membersByDatabase.get(databaseID) ?? []), row]);
      return HttpResponse.json(successEnvelope({ member: row }));
    }),

    http.delete(`${V1}/:databaseId/members/:userId`, ({ params, request }) => {
      const guard = databaseAdminGuard(request);
      if (guard !== null) return guard;
      const databaseID = Number(params.databaseId);
      const userId = Number(params.userId);
      membersByDatabase.set(
        databaseID,
        (membersByDatabase.get(databaseID) ?? []).filter((row) => row.user_id !== userId),
      );
      return HttpResponse.json(successEnvelope({}));
    }),

    http.get(`${V1}/:databaseId`, ({ params }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const datasource = datasourceByID(Number(params.databaseId));
      if (datasource === undefined) {
        return problem(404, "not found", "database not found");
      }
      return HttpResponse.json(successEnvelope({ database: summaryOf(datasource) }));
    }),
  ];
}
