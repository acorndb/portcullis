import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  confirmDatabaseDiagnosticOrderLink,
  getDatabaseDiagnosticStatement,
  getDatabaseDiagnosticsOverview,
  triggerDatabaseDiagnosticSnapshot,
} from "@/api/generated/client-v1/diagnostics/diagnostics";
import { listDatabases } from "@/api/generated/client-v1/databases/databases";
import type {
  ConfirmDatabaseDiagnosticOrderLinkBody,
  DiagnosticStatementDetail,
  DiagnosticsOverview,
  GetDatabaseDiagnosticsOverviewParams,
} from "@/api/generated/client-v1/schemas";
import { unwrapV1 } from "@/shared/api/mutator";

/** Picker row: the catalog identity plus the diagnostics badges. */
export interface DiagnosticDatasourceSummary {
  id: number;
  name: string;
  environment: string;
  engine: string;
  compatibility_mode: string;
  host: string;
  port: number;
  database_name: string | null;
  diagnostics_enabled: boolean;
  state: string;
  probe_state: string;
  interval_seconds: number;
  effective_interval_seconds: number;
  top_n: number;
  last_collected_at: string | null;
}

export interface ConfirmDiagnosticOrderLinkRequest {
  change_order_id: number;
  relation_kind: string;
  target_statement_id?: number | null;
}

export interface DiagnosticOrderLink {
  order_display_no: string;
}

export type TriggerManualDiagnosticsSnapshotResponse = Record<string, unknown>;

/** Visible databases for the picker. The backend already scopes the list to
 * the caller's query grants, so no client-side membership filter is applied. */
export function useDiagnosticDatasources(enabled: boolean) {
  return useQuery({
    queryKey: ["diagnostics", "databases"],
    queryFn: async () => {
      const page = await unwrapV1<{
        items: Array<{
          id: number;
          name: string;
          engine: string;
          compatibility_mode: string;
          host: string;
          port: number;
          database_name?: string | null;
          environment?: string | null;
        }>;
      }>(listDatabases({ limit: 200 }));
      return page.items.map(
        (d): DiagnosticDatasourceSummary => ({
          id: d.id,
          name: d.name,
          environment: d.environment ?? "",
          engine: d.engine,
          compatibility_mode: d.compatibility_mode,
          host: d.host,
          port: d.port,
          database_name: d.database_name ?? null,
          // Diagnostics health is per-database and comes from the overview
          // badges; the picker only needs identity and engine.
          // Diagnostics health is not part of the database summary; the
          // overview response carries the real state/probe badges.
          diagnostics_enabled: false,
          state: "disabled",
          probe_state: "no_samples",
          interval_seconds: 0,
          effective_interval_seconds: 0,
          top_n: 0,
          last_collected_at: null,
        }),
      );
    },
    enabled,
  });
}

export function useDiagnosticsOverview(
  datasourceId: number,
  params: GetDatabaseDiagnosticsOverviewParams & { rangeMinutes?: number },
  enabled: boolean,
) {
  const { rangeMinutes = 60, ...apiParams } = params;
  return useQuery({
    queryKey: [
      "diagnostics",
      datasourceId,
      "overview",
      rangeMinutes,
      apiParams.from ?? "",
      apiParams.to ?? "",
      apiParams.compare_from ?? "",
      apiParams.compare_to ?? "",
      apiParams.sort_by ?? "total_exec_time_ms",
      apiParams.limit ?? 200,
    ],
    queryFn: async () => {
      const effectiveParams = { ...apiParams };
      if (!effectiveParams.from && !effectiveParams.to && rangeMinutes !== 60) {
        const now = Date.now();
        effectiveParams.to = new Date(now).toISOString();
        effectiveParams.from = new Date(now - rangeMinutes * 60_000).toISOString();
      }
      const response = await unwrapV1<{ overview: DiagnosticsOverview }>(
        getDatabaseDiagnosticsOverview(datasourceId, effectiveParams),
      );
      return response.overview;
    },
    placeholderData: keepPreviousData,
    enabled,
  });
}

export function useTriggerManualDiagnosticsSnapshot() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (datasourceId: number) => {
      const response = await unwrapV1<{ snapshot: TriggerManualDiagnosticsSnapshotResponse }>(
        triggerDatabaseDiagnosticSnapshot(datasourceId),
      );
      return response.snapshot;
    },
    onSuccess: (_data, datasourceId) => {
      void queryClient.invalidateQueries({ queryKey: ["diagnostics", datasourceId] });
      void queryClient.invalidateQueries({ queryKey: ["diagnostics", "databases"] });
    },
  });
}

export function useDiagnosticStatementDetail(
  datasourceId: number,
  statementId: number | null,
  params: { from?: string; to?: string },
  enabled: boolean,
) {
  return useQuery({
    queryKey: [
      "diagnostics",
      datasourceId,
      "statements",
      statementId ?? 0,
      params.from ?? "",
      params.to ?? "",
    ],
    queryFn: async () => {
      const response = await unwrapV1<{ statement: DiagnosticStatementDetail }>(
        getDatabaseDiagnosticStatement(datasourceId, statementId ?? 0, params),
      );
      return response.statement;
    },
    enabled: enabled && statementId !== null,
  });
}

export function useConfirmDiagnosticOrderLink() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      datasourceId: number;
      statementId: number;
      body: ConfirmDiagnosticOrderLinkRequest;
    }) => {
      const body: ConfirmDatabaseDiagnosticOrderLinkBody = {
        change_order_id: input.body.change_order_id,
        relation_kind: input.body.relation_kind,
        target_statement_id: input.body.target_statement_id ?? undefined,
      };
      const response = await unwrapV1<{ link: DiagnosticOrderLink }>(
        confirmDatabaseDiagnosticOrderLink(input.datasourceId, input.statementId, body),
      );
      return response.link;
    },
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({
        queryKey: ["diagnostics", variables.datasourceId, "statements", variables.statementId],
      });
    },
  });
}
