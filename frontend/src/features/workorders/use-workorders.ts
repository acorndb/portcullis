import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { listDatabases } from "@/api/generated/client-v1/databases/databases";
import {
  createWorkOrder,
  decideWorkOrder,
  deleteWorkOrder,
  getWorkOrder,
  getWorkOrderPrecheckResults,
  getWorkOrderSummary,
  listWorkOrders,
  precheckWorkOrder,
  submitWorkOrder,
  updateWorkOrder,
} from "@/api/generated/client-v1/workorders/workorders";
import type {
  DatabaseSummary,
  ListWorkOrdersParams,
  PrecheckStatement,
  ReviewSummary,
  WorkOrderDetail,
  WorkOrderPrecheckResult,
  WorkOrderSummary,
  WorkordersPageInfo,
} from "@/api/generated/client-v1/schemas";
import type {
  CreateWorkOrderBody,
  UpdateWorkOrderBody,
} from "@/api/generated/client-v1/schemas";
import { ifMatchHeader, unwrapV1 } from "@/shared/api/mutator";

/**
 * /api/v1 work-order reads and writes. The list is cursor-paged; a draft has no
 * display_number until submission, and the precheck result of the newest run is
 * what the detail page shows.
 */

export interface WorkOrderPage {
  items: WorkOrderSummary[];
  page: WorkordersPageInfo;
}

export interface WorkOrderPrecheckResults {
  results: WorkOrderPrecheckResult[];
}

export interface WorkOrderSummaryCounts {
  pending_approval_count: number;
  pending_execution_count: number;
}

function invalidateOrder(queryClient: ReturnType<typeof useQueryClient>, id?: number): void {
  void queryClient.invalidateQueries({ queryKey: ["work-orders"] });
  if (id !== undefined) {
    void queryClient.invalidateQueries({ queryKey: ["work-orders", id] });
  }
}

export function useWorkOrdersQuery(params: ListWorkOrdersParams, enabled = true) {
  return useQuery({
    queryKey: ["work-orders", "list", params],
    queryFn: () =>
      unwrapV1<WorkOrderPage>(listWorkOrders(params)),
    enabled,
  });
}

export function useWorkOrderQuery(id: number, enabled = true) {
  return useQuery({
    queryKey: ["work-orders", id],
    queryFn: async () => {
      const payload = await unwrapV1<{ order: WorkOrderDetail }>(getWorkOrder(id));
      return payload.order;
    },
    enabled: enabled && id > 0,
  });
}

export function useWorkOrderSummaryQuery(enabled = true) {
  return useQuery({
    queryKey: ["work-orders", "summary"],
    queryFn: () => unwrapV1<WorkOrderSummaryCounts>(getWorkOrderSummary()),
    enabled,
  });
}

export function useWorkOrderPrecheckResultsQuery(id: number, enabled: boolean) {
  return useQuery({
    queryKey: ["work-orders", id, "precheck-results"],
    queryFn: () =>
      unwrapV1<WorkOrderPrecheckResults>(getWorkOrderPrecheckResults(id)),
    enabled: enabled && id > 0,
  });
}

/** Databases the caller may file a work order against (v1 catalog). */
export function useWorkOrderDatabaseOptions(enabled = true) {
  return useQuery({
    queryKey: ["databases", "work-order-options"],
    queryFn: async () => {
      const payload = await unwrapV1<{ items: DatabaseSummary[] }>(
        listDatabases({ limit: 200 }),
      );
      return payload.items;
    },
    enabled,
    staleTime: 60_000,
  });
}

export function useCreateWorkOrderMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateWorkOrderBody) => {
      const payload = await unwrapV1<{ order: WorkOrderDetail }>(createWorkOrder(body));
      return payload.order;
    },
    onSuccess: (order) => {
      invalidateOrder(queryClient, order.id);
    },
  });
}

export function useUpdateWorkOrderMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { id: number; version: number; body: UpdateWorkOrderBody }) => {
      const payload = await unwrapV1<{ order: WorkOrderDetail }>(
        updateWorkOrder(input.id, input.body, ifMatchHeader(input.version)),
      );
      return payload.order;
    },
    onSuccess: (order) => {
      invalidateOrder(queryClient, order.id);
    },
  });
}

export function useSubmitWorkOrderMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => {
      const payload = await unwrapV1<{ order: WorkOrderDetail }>(submitWorkOrder(id));
      return payload.order;
    },
    onSuccess: (order) => {
      invalidateOrder(queryClient, order.id);
    },
  });
}

export function useDeleteWorkOrderMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => {
      await unwrapV1<Record<string, never>>(deleteWorkOrder(id));
    },
    onSuccess: () => {
      invalidateOrder(queryClient);
    },
  });
}

export interface PrecheckResponse {
  statements: PrecheckStatement[];
  summary: ReviewSummary;
  truncated: boolean;
  precheck_id: number;
}

export function usePrecheckWorkOrderMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { id: number; sqlText: string }) => {
      return unwrapV1<PrecheckResponse>(
        precheckWorkOrder({ work_order_id: input.id, sql_text: input.sqlText }),
      );
    },
    onSuccess: (_result, input) => {
      invalidateOrder(queryClient, input.id);
    },
  });
}

export function useDecideWorkOrderMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { id: number; decision: "approved" | "rejected"; comment?: string }) => {
      const payload = await unwrapV1<{ order: WorkOrderDetail }>(
        decideWorkOrder(input.id, { decision: input.decision, comment: input.comment }),
      );
      return payload.order;
    },
    onSuccess: (order) => {
      invalidateOrder(queryClient, order.id);
    },
  });
}
