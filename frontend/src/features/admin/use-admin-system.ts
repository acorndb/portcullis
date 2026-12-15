import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createAnnouncement,
  listAnnouncements,
  publishAnnouncement,
} from "@/api/generated/client-v1/announcements/announcements";
import {
  assessSettingsImpact,
  getSettingsNamespace,
  listSettingsRevisions,
  replaceSettingsNamespace,
} from "@/api/generated/client-v1/admin/admin";
import type {
  AnnouncementPublication,
  AnnouncementRevision,
  ListSettingsRevisionsResponse,
  SettingsImpactAssessment as V1SettingsImpactAssessment,
  SettingsNamespaceView,
} from "@/api/generated/client-v1/schemas";
import type { SettingsValue } from "@/shared/types/settings";
import { PAGE_LIMIT, useResourceMutation } from "@/features/admin/use-admin-mutation";
import { ifMatchHeader, unwrapV1 } from "@/shared/api/mutator";
import { settingsAssessmentOf, settingsNamespaceOf, settingsObjectOf } from "@/shared/api/settings";
import { normalizePage } from "@/shared/lib/cursor-page";
import { setPublicBranding } from "@/shared/lib/branding";
import { setSystemTimezone } from "@/shared/lib/timezones";

// ---- settings --------------------------------------------------------------

export function useSettingsNamespace(namespace: "general" | "query" | "execution" | "ai-budget" | "branding", enabled: boolean) {
  return useQuery({
    queryKey: ["admin", "settings", namespace],
    queryFn: async () => {
      const result = settingsNamespaceOf(
        await unwrapV1<SettingsNamespaceView>(getSettingsNamespace(namespace)),
      );
      if (
        namespace === "general" &&
        typeof (result.settings as { system_timezone?: unknown } | undefined)?.system_timezone === "string"
      ) {
        setSystemTimezone((result.settings as { system_timezone: string }).system_timezone);
      } else if (namespace === "branding") {
        setPublicBranding(result.settings as { product_name?: string; login_description?: string } | undefined);
      }
      return result;
    },
    enabled,
  });
}

export function useSettingsRevisions(
  namespace: "general" | "query" | "execution" | "ai-budget" | "branding",
  enabled: boolean,
  paging?: { limit?: number; after?: string },
) {
  return useQuery({
    queryKey: ["admin", "settings", namespace, "revisions", paging?.after ?? "", paging?.limit ?? 0],
    queryFn: async () =>
      normalizePage(
        await unwrapV1<ListSettingsRevisionsResponse>(
          listSettingsRevisions(namespace, {
            limit: paging?.limit,
            after: paging?.after || undefined,
          }),
        ),
      ),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useAssessSettingsImpact() {
  return useMutation({
    mutationFn: ({
      namespace,
      settings,
    }: {
      namespace: "general" | "query" | "execution" | "ai-budget" | "branding";
      settings: SettingsValue;
    }) =>
      unwrapV1<V1SettingsImpactAssessment>(
        assessSettingsImpact(namespace, { settings: settingsObjectOf(settings) }),
      ).then(settingsAssessmentOf),
  });
}

export function useReplaceSettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      namespace,
      version,
      settings,
      impactToken,
    }: {
      namespace: "general" | "query" | "execution" | "ai-budget" | "branding";
      version: number;
      settings: SettingsValue;
      impactToken: string | null;
    }) =>
      unwrapV1<SettingsNamespaceView>(
        replaceSettingsNamespace(
          namespace,
          { settings: settingsObjectOf(settings), impact_token: impactToken },
          ifMatchHeader(version),
        ),
      ).then(settingsNamespaceOf),
    onSuccess: (data, variables) => {
      queryClient.setQueryData(["admin", "settings", variables.namespace], data);
      if (
        variables.namespace === "general" &&
        typeof (variables.settings as { system_timezone?: unknown }).system_timezone === "string"
      ) {
        setSystemTimezone((variables.settings as { system_timezone: string }).system_timezone);
      } else if (variables.namespace === "branding") {
        setPublicBranding(variables.settings as { product_name?: string; login_description?: string });
        void queryClient.invalidateQueries({ queryKey: ["auth", "providers"] });
      }
      void queryClient.invalidateQueries({ queryKey: ["admin", "settings", variables.namespace] });
      void queryClient.invalidateQueries({ queryKey: ["admin", "settings", variables.namespace, "revisions"] });
      void queryClient.invalidateQueries({ queryKey: ["auth", "session"] });
    },
  });
}

// ---- announcements ---------------------------------------------------------

export function useAnnouncementRevisions(enabled: boolean, paging?: { limit: number; after?: string }) {
  return useQuery({
    queryKey: ["admin", "announcements", paging?.after ?? "", paging?.limit ?? 0],
    queryFn: async () =>
      normalizePage(
        await unwrapV1<{
          items: AnnouncementRevision[];
          page: { next_cursor?: string | null; has_more: boolean };
        }>(
          listAnnouncements({
            limit: paging?.limit ?? PAGE_LIMIT,
            after: paging?.after || undefined,
          }),
        ),
      ),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useCreateAnnouncementRevision() {
  return useResourceMutation({
    mutationFn: (body: {
      title: string;
      markdown_source: string;
      category: string;
      pinned: boolean;
    }) => unwrapV1<{ revision: AnnouncementRevision }>(createAnnouncement(body)),
    invalidateKeys: [["admin", "announcements"]],
    when: "settled",
  });
}

export function usePublishAnnouncement() {
  return useResourceMutation({
    mutationFn: (input: { body: { announcement_revision_id: number }; publicationVersion: number }) =>
      unwrapV1<{ publication: AnnouncementPublication }>(
        publishAnnouncement(input.body, ifMatchHeader(input.publicationVersion)),
      ),
    invalidateKeys: [
      ["admin", "announcements"],
      ["announcements", "current"],
    ],
    when: "settled",
  });
}
