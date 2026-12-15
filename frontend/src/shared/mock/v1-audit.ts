import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { adminGuard, pageOf, successEnvelope, world } from "@/shared/mock/admin/state";
import type { FixtureAuditEvent } from "@/shared/mock/admin/types";

/**
 * /api/v1 audit read mock, backed by the admin fixture's auditEvents array.
 * metadata is flattened to string values, matching the v1 contract.
 */

function eventOf(event: FixtureAuditEvent) {
  const metadata: Record<string, string> = {};
  for (const [key, value] of Object.entries(event.metadata ?? {})) {
    metadata[key] = String(value);
  }
  return {
    id: event.id,
    event_type: event.event_type,
    actor_kind: event.actor_kind,
    actor_id: event.actor_id ?? undefined,
    actor_username_snapshot: event.actor_username_snapshot ?? undefined,
    resource_type: event.resource_type,
    resource_id: event.resource_id ?? undefined,
    action: event.action,
    outcome: event.outcome,
    request_id: event.request_id ?? undefined,
    metadata,
    occurred_at: event.occurred_at,
    expires_at: event.expires_at,
  };
}

export function v1AuditHandlers(): HttpHandler[] {
  return [
    http.get("*/api/v1/audit-events", ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const items = [...world.auditEvents]
        .sort((a, b) => b.occurred_at.localeCompare(a.occurred_at))
        .map(eventOf);
      const limit = url.searchParams.get("limit");
      return HttpResponse.json(
        successEnvelope(pageOf(items, limit === null ? null : Number(limit), url.searchParams.get("after"))),
      );
    }),
  ];
}
