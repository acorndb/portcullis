import { HttpResponse, http } from "msw";
import type { HttpHandler } from "msw";
import { pageOf, problem, requireSession, successEnvelope } from "@/shared/mock/admin/state";
import { fixtureId } from "@/shared/mock/kit";

/**
 * /api/v1 work-order mocks: a small in-memory store so the mock preview can
 * create a draft, run a precheck, submit it and approve it without a backend.
 * Kept out of baseHandlers() like the other v1 handlers.
 */

interface MockDatabase {
  id: number;
  name: string;
  engine: string;
}

interface MockActor {
  user_id: number;
  username: string;
  display_name: string;
  role?: string;
}

interface MockStep {
  scope: string;
  position: number;
  state: string;
  actors: MockActor[];
  decided_at?: string;
  decided_by_display_name?: string;
  decision?: string;
  comment?: string;
}

interface MockReview {
  statement_count: number;
  finding_count: number;
  blocking_count: number;
  warning_count: number;
  hints: string[];
}

interface MockRun {
  precheck_id: number;
  sql_hash: string;
  frozen: boolean;
  summary: MockReview;
  statements: unknown[];
  created_at: string;
}

interface MockOrder {
  id: number;
  display_number?: string;
  order_type: string;
  sql_kind?: string;
  state: string;
  reason: string;
  databases: MockDatabase[];
  submitter_user_id: number;
  submitter_username: string;
  submitter_display_name: string;
  sql_text?: string;
  has_ddl?: boolean;
  review?: MockReview;
  approval_steps: MockStep[];
  actions: string[];
  version: number;
  created_at: string;
  updated_at: string;
  runs: MockRun[];
}

const orders = new Map<number, MockOrder>();

/** Home aggregation reads the same in-memory orders as the list/summary mocks. */
export function v1WorkOrderSnapshot() {
  return [...orders.values()].map((order) => ({
    id: order.id,
    display_number: order.display_number,
    order_type: order.order_type,
    sql_kind: order.sql_kind,
    state: order.state,
    primary_database: order.databases[0],
    created_at: order.created_at,
    updated_at: order.updated_at,
    submitter_user_id: order.submitter_user_id,
  }));
}

const SUBMITTER = {
  submitter_user_id: 2,
  submitter_username: "admin",
  submitter_display_name: "Administrator",
};

function now(): string {
  return new Date().toISOString();
}

function emptyReview(statementCount: number): MockReview {
  return {
    statement_count: statementCount,
    finding_count: 0,
    blocking_count: 0,
    warning_count: 0,
    hints: [],
  };
}

function viewOf(order: MockOrder) {
  const { runs: _runs, ...view } = order;
  return view;
}

function summaryOf(order: MockOrder) {
  return {
    id: order.id,
    display_number: order.display_number,
    order_type: order.order_type,
    sql_kind: order.sql_kind,
    state: order.state,
    primary_database: order.databases[0],
    submitter_username: order.submitter_username,
    submitter_display_name: order.submitter_display_name,
    created_at: order.created_at,
    end_time: undefined,
    updated_at: order.updated_at,
    current_step: order.approval_steps.find((step) => step.state === "pending"),
  };
}

const V1 = "*/api/v1/work-order";
const V1S = "*/api/v1/work-orders";

export function v1WorkOrderHandlers(): HttpHandler[] {
  return [
    http.get(`${V1}/summary`, () => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const mine = [...orders.values()];
      return HttpResponse.json(
        successEnvelope({
          pending_approval_count: mine.filter((order) => order.state === "pending_approval").length,
          pending_execution_count: mine.filter((order) => order.state === "pending_execution").length,
        }),
      );
    }),

    http.post(`${V1}/prechecks`, async ({ request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const body = (await request.json()) as { work_order_id?: number; sql_text?: string };
      const order = body.work_order_id === undefined ? undefined : orders.get(body.work_order_id);
      if (order === undefined) {
        return problem(404, "not found", "work order not found");
      }
      const sql = body.sql_text ?? "";
      order.sql_text = sql;
      const summary = emptyReview(sql.trim() === "" ? 0 : sql.split(";").filter((part) => part.trim() !== "").length);
      const run: MockRun = {
        precheck_id: fixtureId(),
        sql_hash: "mock",
        frozen: false,
        summary,
        statements: Array.from({ length: summary.statement_count }, (_, index) => ({
          statement_ordinal: index + 1,
          statement_kind: "dml",
          blocked: false,
          findings: [],
        })),
        created_at: now(),
      };
      order.runs = [...order.runs, run];
      order.review = summary;
      order.updated_at = now();
      return HttpResponse.json(
        successEnvelope({
          statements: run.statements,
          summary,
          truncated: false,
          precheck_id: run.precheck_id,
        }),
      );
    }),

    http.get(V1S, ({ request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const scope = url.searchParams.get("scope") ?? "mine";
      const rows = [...orders.values()]
        .filter((order) => (scope === "approvals" ? order.state === "pending_approval" : true))
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
        .map(summaryOf);
      const limit = url.searchParams.get("limit");
      return HttpResponse.json(
        successEnvelope(pageOf(rows, limit === null ? null : Number(limit), url.searchParams.get("after"))),
      );
    }),

    http.post(V1S, async ({ request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const body = (await request.json()) as {
        order_type?: string;
        database_id?: number;
        reason?: string;
        sql_text?: string;
      };
      const database: MockDatabase = {
        id: body.database_id ?? fixtureId(),
        name: body.database_id === undefined ? "mock-db" : String(body.database_id),
        engine: "mysql",
      };
      const timestamp = now();
      const order: MockOrder = {
        id: fixtureId(),
        order_type: body.order_type ?? "sql_change",
        state: "draft",
        reason: body.reason ?? "",
        databases: [database],
        ...SUBMITTER,
        sql_text: body.sql_text,
        has_ddl: false,
        approval_steps: [],
        actions: ["edit", "submit", "delete"],
        version: 1,
        created_at: timestamp,
        updated_at: timestamp,
        runs: [],
      };
      orders.set(order.id, order);
      return HttpResponse.json(successEnvelope({ order: viewOf(order) }));
    }),

    http.get(`${V1S}/:workOrderId/precheck-results`, ({ params }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const order = orders.get(Number(params.workOrderId));
      if (order === undefined) {
        return problem(404, "not found", "work order not found");
      }
      return HttpResponse.json(successEnvelope({ results: order.runs }));
    }),

    http.post(`${V1S}/:workOrderId/submission`, ({ params }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const order = orders.get(Number(params.workOrderId));
      if (order === undefined) {
        return problem(404, "not found", "work order not found");
      }
      order.display_number = `${new Date().toISOString().slice(0, 10).replace(/-/g, "")}${String(orders.size).padStart(6, "0")}`;
      order.state = "pending_approval";
      order.actions = [];
      order.approval_steps = [
        {
          scope: "order",
          position: 1,
          state: "pending",
          actors: [{ user_id: fixtureId(), username: "approver", display_name: "审批人", role: "admin" }],
        },
      ];
      order.updated_at = now();
      return HttpResponse.json(successEnvelope({ order: viewOf(order) }));
    }),

    http.post(`${V1S}/:workOrderId/approval`, async ({ params, request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const order = orders.get(Number(params.workOrderId));
      if (order === undefined) {
        return problem(404, "not found", "work order not found");
      }
      const body = (await request.json()) as { decision?: string; comment?: string };
      const decision = body.decision === "rejected" ? "rejected" : "approved";
      const step = order.approval_steps.find((candidate) => candidate.state === "pending");
      if (step !== undefined) {
        step.state = decision;
        step.decision = decision;
        step.comment = body.comment;
        step.decided_at = now();
        step.decided_by_display_name = "审批人";
      }
      order.state = decision === "rejected" ? "rejected" : "pending_execution";
      order.updated_at = now();
      return HttpResponse.json(successEnvelope({ order: viewOf(order) }));
    }),

    http.get(`${V1S}/:workOrderId`, ({ params }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const order = orders.get(Number(params.workOrderId));
      if (order === undefined) {
        return problem(404, "not found", "work order not found");
      }
      return HttpResponse.json(successEnvelope({ order: viewOf(order) }));
    }),

    http.put(`${V1S}/:workOrderId`, async ({ params, request }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      const order = orders.get(Number(params.workOrderId));
      if (order === undefined) {
        return problem(404, "not found", "work order not found");
      }
      const body = (await request.json()) as {
        order_type?: string;
        database_id?: number;
        reason?: string;
        sql_text?: string;
      };
      order.order_type = body.order_type ?? order.order_type;
      order.reason = body.reason ?? order.reason;
      order.sql_text = body.sql_text ?? order.sql_text;
      if (body.database_id !== undefined) {
        order.databases = [
          { id: body.database_id, name: String(body.database_id), engine: "mysql" },
        ];
      }
      order.version += 1;
      order.updated_at = now();
      return HttpResponse.json(successEnvelope({ order: viewOf(order) }));
    }),

    http.delete(`${V1S}/:workOrderId`, ({ params }) => {
      const guard = requireSession();
      if (guard !== null) return guard;
      orders.delete(Number(params.workOrderId));
      return HttpResponse.json(successEnvelope({}));
    }),
  ];
}
