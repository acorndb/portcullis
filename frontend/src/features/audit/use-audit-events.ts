import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { listAuditEvents } from "@/api/generated/client-v1/audit/audit";
import type { AuditEvent } from "@/api/generated/client-v1/schemas";
import { unwrapV1 } from "@/shared/api/mutator";

/**
 * /api/v1 audit read (builtin admin). The cursor is the last event id; the
 * page narrows rows client-side because the v1 contract carries no filters.
 */

export interface AuditEventsPage {
  items: AuditEvent[];
  hasMore: boolean;
  nextCursor: string | null;
}

export function useAuditEventsQuery(limit: number, after: string | undefined, enabled: boolean) {
  return useQuery({
    queryKey: ["audit-events", { limit, after }],
    queryFn: async () => {
      const payload = await unwrapV1<{
        items: AuditEvent[];
        page: { has_more: boolean; next_cursor?: string };
      }>(listAuditEvents({ limit, after }));
      return {
        items: payload.items,
        hasMore: payload.page.has_more,
        nextCursor: payload.page.next_cursor ?? null,
      } satisfies AuditEventsPage;
    },
    enabled,
    retry: false,
    placeholderData: keepPreviousData,
  });
}
