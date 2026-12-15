import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { requireSession, successEnvelope, world } from "@/shared/mock/admin/state";
import { v1WorkOrderSnapshot } from "@/shared/mock/v1-workorders";

/**
 * /api/v1 home mock: composes the same in-memory work-order store and admin
 * datasource world the other v1 mocks use, so the mock preview stays
 * consistent. Kept out of baseHandlers() like the other v1 handlers.
 */
export function v1HomeHandlers(): HttpHandler[] {
  return [
    http.get("*/api/v1/home", () => {
      const guard = requireSession();
      if (guard !== null) return guard;

      const orders = v1WorkOrderSnapshot();
      const pendingApproval = orders.filter((order) => order.state === "pending_approval");
      const pendingExecution = orders.filter((order) => order.state === "pending_execution");
      const recent = [...orders]
        .sort((a, b) => b.updated_at.localeCompare(a.updated_at))
        .slice(0, 5);
      const grants = [...world.datasources.values()].slice(0, 3).map((datasource) => ({
        database_id: datasource.id,
        name: datasource.name,
        engine: datasource.engine,
        source: "creator",
        granted_at: datasource.created_at,
        can_query: true,
      }));

      return HttpResponse.json(
        successEnvelope({
          pending_approval_count: pendingApproval.length,
          pending_execution_count: pendingExecution.length,
          pending_execution_orders: pendingExecution.slice(0, 5),
          my_grants: grants,
          recent_orders: recent,
        }),
      );
    }),
  ];
}
