import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  createAdminDatabase,
  deleteAdminDatabase,
  getAdminDatabaseCapabilities,
  listAdminDatabases,
  replaceAdminDatabase,
  testAdminDatabaseConnection,
} from "@/api/generated/client-v1/admin/admin";
import { getDatabaseDiagnosticConfig, updateDatabaseDiagnosticConfig } from "@/api/generated/client-v1/diagnostics/diagnostics";
import { getTask } from "@/api/generated/client-v1/tasks/tasks";
import type {
  AdminDatabase,
  AdminDatabaseCapabilities,
  AsyncTask,
  CreateAdminDatabaseBody,
  DatabaseDiagnosticConfig,
  AdminListDatabasesResponse,
  ReplaceAdminDatabaseBody,
  Task,
  UpdateDatabaseDiagnosticConfigBody,
} from "@/api/generated/client-v1/schemas";
import { PAGE_LIMIT, useResourceMutation } from "@/features/admin/use-admin-mutation";
import { isBusinessErrorCode } from "@/shared/api/error-display";
import { ifMatchHeader, unwrapV1 } from "@/shared/api/mutator";
import { normalizePage } from "@/shared/lib/cursor-page";

export function useDatabases(enabled: boolean, paging?: {
  limit?: number;
  after?: string;
  q?: string;
  /** RCP-20261105 per-column filters: all are narrowing conditions, ANDed together and combined with q. */
  engine?: "mysql" | "postgresql" | "tidb" | "oceanbase" | "polardb";
  compatibilityMode?: "mysql" | "postgresql";
  credentialMode?: "read_write" | "read_only";
  referenced?: boolean;
}) {
  return useQuery({
    queryKey: [
      "admin", "databases", paging?.after ?? "", paging?.limit ?? 0, paging?.q ?? "",
      paging?.engine ?? "", paging?.compatibilityMode ?? "", paging?.credentialMode ?? "",
      paging?.referenced === undefined ? "" : String(paging.referenced),
    ],
    queryFn: async () =>
      normalizePage(
        await unwrapV1<AdminListDatabasesResponse>(
          listAdminDatabases({
            limit: paging?.limit ?? PAGE_LIMIT,
            after: paging?.after || undefined,
            q: paging?.q || undefined,
            engine: paging?.engine,
            compatibility_mode: paging?.compatibilityMode,
            credential_mode: paging?.credentialMode,
            referenced: paging?.referenced,
          }),
        ),
      ),
    placeholderData: keepPreviousData,
    enabled,
  });
}

export function useDatabaseCapabilities(databaseId: number, probeKey: number, enabled: boolean) {
  return useQuery({
    // The probe key (the running/finished connection-test task id) makes a
    // re-test fetch fresh facts instead of replaying the previous ones —
    // the query only polls while the probe has not materialized data yet.
    queryKey: ["admin", "databases", databaseId, "capabilities", probeKey],
    queryFn: async () => {
      try {
        return await unwrapV1<AdminDatabaseCapabilities>(getAdminDatabaseCapabilities(databaseId));
      } catch (error) {
        // A missing probe (1002 before the first connection test) is the
        // empty state of this view, not a failure — the query keeps
        // polling until a probe materializes the capabilities.
        if (isBusinessErrorCode(error, "RESOURCE_NOT_FOUND")) {
          return null;
        }
        throw error;
      }
    },
    enabled,
    retry: false,
    refetchInterval: (queryInstance) =>
      queryInstance.state.status === "error" ? false : queryInstance.state.data === null ? 800 : false,
  });
}

export function useCreateDatabase() {
  return useResourceMutation({
    mutationFn: (write: CreateAdminDatabaseBody) => unwrapV1<AdminDatabase>(createAdminDatabase(write)),
    invalidateKeys: [["admin", "databases"]],
  });
}

export function useReplaceDatabase() {
  return useResourceMutation({
    mutationFn: ({ id, version, write }: { id: number; version: number; write: ReplaceAdminDatabaseBody }) =>
      unwrapV1<AdminDatabase>(replaceAdminDatabase(id, write, ifMatchHeader(version))),
    invalidateKeys: (updated) => [
      ["admin", "databases"],
      ["admin", "databases", updated.id],
    ],
  });
}

export function useDeleteDatabase() {
  return useResourceMutation({
    mutationFn: async ({ id, version }: { id: number; version: number }) => {
      await unwrapV1<unknown>(deleteAdminDatabase(id, ifMatchHeader(version)));
      return true;
    },
    invalidateKeys: [["admin", "databases"]],
  });
}

export function useTestDatabaseConnection() {
  return useResourceMutation({
    mutationFn: ({ id, purpose }: { id: number; purpose: "review" | "query" | "execution" }) =>
      unwrapV1<AsyncTask>(testAdminDatabaseConnection(id, { purpose })),
    invalidateKeys: (task) => [["admin", "tasks", task.id]],
  });
}

export function useDatabaseDiagnosticsConfig(databaseId: number, enabled: boolean) {
  return useQuery({
    queryKey: ["admin", "databases", databaseId, "diagnostics-config"],
    queryFn: async () => {
      const payload = await unwrapV1<{ config: DatabaseDiagnosticConfig }>(
        getDatabaseDiagnosticConfig(databaseId),
      );
      return payload.config;
    },
    enabled,
  });
}

export function useUpdateDatabaseDiagnosticsConfig() {
  return useResourceMutation({
    mutationFn: (input: {
      databaseId: number;
      version: number;
      body: UpdateDatabaseDiagnosticConfigBody;
    }) =>
      unwrapV1<{ config: DatabaseDiagnosticConfig }>(
        updateDatabaseDiagnosticConfig(input.databaseId, input.body, ifMatchHeader(input.version)),
      ),
    invalidateKeys: (_data, variables) => [
      ["admin", "databases", variables.databaseId, "diagnostics-config"],
      ["admin", "diagnostics"],
    ],
  });
}

export function useAdminTask(taskId: number | null, enabled: boolean) {
  return useQuery({
    queryKey: ["admin", "tasks", taskId],
    queryFn: () => unwrapV1<Task>(getTask(taskId ?? 0)),
    enabled: enabled && taskId !== null,
    // Terminal task states stop the polling; the capability refetch happens
    // through the succeeded-task effect on the page.
    refetchInterval: (queryInstance) => {
      if (queryInstance.state.status === "error") return false;
      const state = queryInstance.state.data?.state;
      return state === "queued" || state === "running" ? 500 : false;
    },
  });
}
