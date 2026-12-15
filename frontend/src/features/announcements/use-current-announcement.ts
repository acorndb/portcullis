import { useQuery } from "@tanstack/react-query";
import { getCurrentAnnouncement } from "@/api/generated/client-v1/announcements/announcements";
import type { AnnouncementPublication } from "@/api/generated/client-v1/schemas";
import { unwrapV1 } from "@/shared/api/mutator";

/**
 * The published system announcement, or null when none is live. Reads the
 * /api/v1 MySQL-backed surface (the v4 route was retired together with the
 * MySQL announcement tables). The client renders the server-sanitized
 * HTML as-is; the sanitizer authority stays server-side.
 */
export function useCurrentAnnouncementQuery(enabled: boolean) {
  return useQuery({
    queryKey: ["announcements", "current"],
    queryFn: async () => {
      const payload = await unwrapV1<{ announcement?: AnnouncementPublication | null }>(
        getCurrentAnnouncement(),
      );
      return payload.announcement ?? null;
    },
    enabled,
    staleTime: 60_000,
  });
}
