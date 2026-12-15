import type {
  AssistantCitation,
  AssistantMessage,
  AssistantSession,
  AssistantSqlDraft,
  SendAssistantMessageBody,
} from "@/api/generated/client-v1/schemas";
import { currentIdentityId } from "@/shared/mock/identity-store";
import { createMockResponder, nowIso } from "@/shared/mock/kit";

const ASSISTANT_REQUEST_ID = "56565656-5656-4656-8656-565656565656";

/** Deterministic seed ids (numeric, shaped like MySQL auto-increment keys). */
const SEED_SESSION_ID = 1;
const SEED_USER_MSG_ID = 101;
const SEED_ASSISTANT_MSG_ID = 102;
const SEED_DRAFT_ID = 201;
export const SEED_SUBMITTED_ORDER_ID = 301;

export interface MockDatabase {
  id: number;
  name: string;
  engine: string;
}

/** Small deterministic database catalog shared by the assistant fixtures. */
export const MOCK_DATABASES: MockDatabase[] = [
  { id: 1, name: "订单主库", engine: "mysql" },
  { id: 2, name: "订单从库", engine: "mysql" },
  { id: 3, name: "报表分析库", engine: "postgresql" },
  { id: 4, name: "数仓主库", engine: "tidb" },
];

export const DEFAULT_DS: MockDatabase = MOCK_DATABASES[0] ?? { id: 1, name: "订单主库", engine: "mysql" };

export const DEMO_HMAC =
  "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08";

export interface AssistantSessionRecord {
  session: AssistantSession;
  messages: AssistantMessage[];
  drafts: AssistantSqlDraft[];
}

export interface AssistantWorld {
  sessions: Map<number, AssistantSessionRecord>;
  seq: number;
}

export const { successEnvelope, businessErrorPayload: businessError } =
  createMockResponder(ASSISTANT_REQUEST_ID);

function buildSeedWorld(): AssistantWorld {
  const createdAt = "2026-11-19T09:15:00Z";
  const replyAt = "2026-11-19T09:15:06Z";
  const expiresAt = "2026-12-19T09:15:00Z";
  const dsId = DEFAULT_DS.id;
  const dsName = DEFAULT_DS.name;

  const seedDraft: AssistantSqlDraft = {
    id: SEED_DRAFT_ID,
    session_id: SEED_SESSION_ID,
    message_id: SEED_ASSISTANT_MSG_ID,
    revision: 1,
    database_id: dsId,
    database_name: dsName,
    engine: "mysql",
    schema_name: "orders_db",
    statement_kind: "create_index",
    risk_category: "ddl",
    sql_text:
      "CREATE INDEX idx_orders_customer_status_created\n  ON orders_db.orders (customer_id, status, created_at);",
    sql_hmac: DEMO_HMAC,
    referenced_tables: ["orders"],
    assumptions: [
      "orders_db.orders runs on InnoDB (MySQL 8.0) with ALGORITHM=INPLACE online DDL supported.",
      "Filtering predicates consistently lead with customer_id and status before ordering by created_at DESC.",
    ],
    semantic_warnings: [
      "Verify write throughput headroom on orders_db.orders before executing during peak traffic.",
    ],
    next_steps: [
      "Run the formal precheck to verify deterministic rules and online DDL guardrails.",
      "Submit the verified draft directly into the authorized change review workflow.",
    ],
    submission_state: "draft",
    ephemeral_run_id: null,
    submitted_order_id: null,
    submitted_order_display_no: null,
    version: 1,
    created_at: replyAt,
    updated_at: replyAt,
  };

  const seedSession: AssistantSession = {
    id: SEED_SESSION_ID,
    user_id: currentIdentityId(),
    title: "Optimize orders lookup & composite index",
    state: "active",
    active_database_id: dsId,
    active_schema_name: "orders_db",
    selected_draft_id: SEED_DRAFT_ID,
    compacted_through_seq: 0,
    expires_at: expiresAt,
    version: 2,
    created_at: createdAt,
    updated_at: replyAt,
  };

  const userMsg: AssistantMessage = {
    id: SEED_USER_MSG_ID,
    session_id: SEED_SESSION_ID,
    sequence: 1,
    role: "user",
    capability: "sql_optimize",
    state: "completed",
    content:
      "Our order history query `SELECT id, total_cents, status FROM orders WHERE customer_id = ? AND status = 'paid' ORDER BY created_at DESC LIMIT 20` is scanning 180k rows. Can you draft a safe covering index?",
    citations: [],
    sql_draft: null,
    failure_code: null,
    created_at: createdAt,
  };

  const assistantMsg: AssistantMessage = {
    id: SEED_ASSISTANT_MSG_ID,
    session_id: SEED_SESSION_ID,
    sequence: 2,
    role: "assistant",
    capability: "sql_optimize",
    state: "completed",
    content: [
      "### Root Cause Analysis",
      "The existing table only indexes `PRIMARY (id)` and `idx_created_at (created_at)`. Filtering by `customer_id` and `status` triggers a broad range scan plus `Using filesort`.",
      "",
      "### Recommended Index Strategy",
      "1. Place equality predicates (`customer_id`, `status`) first, followed by the sort key (`created_at`) so InnoDB serves `ORDER BY created_at DESC LIMIT 20` via backward index scan with zero filesort.",
      "2. Expected reduction: examined rows drop from **~180,000** to **<= 20** per execution.",
      "",
      "I prepared an online `CREATE INDEX` draft card below. You can run the precheck and advance it straight into a governed work order.",
    ].join("\n"),
    citations: [
      {
        citation_id: "cit-schema-orders",
        title: "Schema Metadata: orders_db.orders",
        source_ref: "schema://orders_db/orders",
        route_path: "/query",
      },
      {
        citation_id: "cit-guide-index-policy",
        title: "Online DDL & Index Review Guidelines",
        source_ref: "docs://review/online-ddl",
        route_path: "/tickets",
      },
    ],
    sql_draft: seedDraft,
    failure_code: null,
    created_at: replyAt,
  };

  const sessions = new Map<number, AssistantSessionRecord>();
  sessions.set(SEED_SESSION_ID, {
    session: seedSession,
    messages: [userMsg, assistantMsg],
    drafts: [seedDraft],
  });

  return { sessions, seq: 1000 };
}

export const assistantState: { world: AssistantWorld } = {
  world: buildSeedWorld(),
};

/** Monotonic numeric id for mock rows created after boot. */
export function nextId(): number {
  assistantState.world.seq += 1;
  return assistantState.world.seq;
}

export function resetAssistantFixture(): void {
  assistantState.world = buildSeedWorld();
}

export function resolveCapability(body: SendAssistantMessageBody): string {
  if (body.capability_hint) return body.capability_hint;
  const lower = body.content.toLowerCase();
  if (
    lower.includes("how") ||
    lower.includes("approval") ||
    lower.includes("workflow") ||
    lower.includes("permission") ||
    lower.includes("flow")
  ) {
    return "platform_help";
  }
  if (
    lower.includes("slow") ||
    lower.includes("index") ||
    lower.includes("explain") ||
    lower.includes("optim") ||
    lower.includes("scan")
  ) {
    return "sql_optimize";
  }
  return "sql_generate";
}

export function buildSimulatedReply(
  capability: string,
  record: AssistantSessionRecord,
  body: SendAssistantMessageBody,
  assistantMsgId: number,
): {
  reasoning: string;
  toolName: string;
  content: string;
  citations: AssistantCitation[];
  draft: AssistantSqlDraft | null;
} {
  const dsId = body.database_id ?? record.session.active_database_id ?? DEFAULT_DS.id;
  const ds = MOCK_DATABASES.find((item) => item.id === dsId) ?? DEFAULT_DS;
  const dsName = ds.name;
  const engine = ds.engine;
  const schemaName = body.schema_name ?? record.session.active_schema_name ?? "orders_db";
  const ts = nowIso();

  if (capability === "platform_help") {
    return {
      toolName: "knowledge_lookup",
      reasoning:
        "Searching the embedded governance handbook for workflow stages, review gates and execution controls.",
      content: [
        "### Change Governance Workflow",
        "1. **Draft & Precheck**: Write or generate SQL in the work-order workbench, then run a precheck before submitting.",
        "2. **Multi-Stage Approval**: Database owners review the change; the submitter is excluded from self-approval.",
        "3. **Safe Execution**: Approved stages execute with a sanitized statement ledger and online DDL guardrails.",
        "",
        "You can inspect active orders in **工单管理** or explore slow queries in **SQL 诊断**.",
      ].join("\n"),
      citations: [
        {
          citation_id: "cit-help-workflow",
          title: "Change Review & Approval Workflow",
          source_ref: "help://change-workflow",
          route_path: "/tickets",
        },
        {
          citation_id: "cit-help-diagnostics",
          title: "SQL Performance Diagnostics Overview",
          source_ref: "help://sql-diagnostics",
          route_path: "/diagnostics",
        },
      ],
      draft: null,
    };
  }

  if (capability === "sql_optimize") {
    const draftId = nextId();
    const draft: AssistantSqlDraft = {
      id: draftId,
      session_id: record.session.id,
      message_id: assistantMsgId,
      revision: 1,
      database_id: dsId,
      database_name: dsName,
      engine,
      schema_name: schemaName,
      statement_kind: "create_index",
      risk_category: "ddl",
      sql_text: `CREATE INDEX idx_orders_merchant_created\n  ON ${schemaName}.orders (merchant_id, created_at DESC);`,
      sql_hmac: DEMO_HMAC,
      referenced_tables: ["orders"],
      assumptions: [
        `Target schema ${schemaName} contains the orders table with merchant_id cardinality > 5%.`,
        "Non-blocking online index build is permitted in the active review policy.",
      ],
      semantic_warnings: [
        "Confirm no redundant composite index already starts with (merchant_id, created_at).",
      ],
      next_steps: [
        "Run the precheck on the SQL draft card below.",
        "Review findings and submit directly into the authorized change flow.",
      ],
      submission_state: "draft",
      ephemeral_run_id: null,
      submitted_order_id: null,
      submitted_order_display_no: null,
      version: 1,
      created_at: ts,
      updated_at: ts,
    };
    return {
      toolName: "schema_inspect",
      reasoning:
        "Inspecting table metadata, selectivity estimates and index definitions in the authorized schema without accessing raw business rows.",
      content: [
        "### Query Optimization Summary",
        "- **Bottleneck**: Leading predicate lacks a matching composite index, causing full index/table scan and temporary sort buffer usage.",
        "- **Fix**: Add a narrow composite index aligned with the equality filter + sort order, and avoid `SELECT *` on wide columns.",
        "",
        "A ready-to-precheck DDL draft is attached below.",
      ].join("\n"),
      citations: [
        {
          citation_id: "cit-opt-schema",
          title: `Schema Inspection: ${schemaName}.orders`,
          source_ref: `schema://${schemaName}/orders`,
          route_path: "/query",
        },
      ],
      draft,
    };
  }

  const draftId = nextId();
  const draft: AssistantSqlDraft = {
    id: draftId,
    session_id: record.session.id,
    message_id: assistantMsgId,
    revision: 1,
    database_id: dsId,
    database_name: dsName,
    engine,
    schema_name: schemaName,
    statement_kind: "alter_table",
    risk_category: "ddl",
    sql_text: `ALTER TABLE ${schemaName}.orders\n  ADD COLUMN fulfillment_channel VARCHAR(32) NOT NULL DEFAULT 'standard'\n  COMMENT 'Order fulfillment channel identifier';`,
    sql_hmac: DEMO_HMAC,
    referenced_tables: ["orders"],
    assumptions: [
      `Target datasource ${dsName} supports instant/online column addition with a constant DEFAULT.`,
      "Column comment satisfies the deterministic DDL audit rules.",
    ],
    semantic_warnings: [
      "Confirm downstream ETL pipelines tolerate the new non-null column with default value.",
    ],
    next_steps: [
      "Run the precheck to validate against the selected route rule set.",
      "Submit to generate a governed work order with frozen review evidence.",
    ],
    submission_state: "draft",
    ephemeral_run_id: null,
    submitted_order_id: null,
    submitted_order_display_no: null,
    version: 1,
    created_at: ts,
    updated_at: ts,
  };

  return {
    toolName: "schema_inspect",
    reasoning:
      "Resolving authorized datasource schema metadata and synthesizing a policy-compliant SQL draft with explicit column defaults and comments.",
    content: [
      "### Generated Governed SQL Draft",
      "I inspected the authorized schema metadata and drafted a policy-compliant DDL statement with an explicit `NOT NULL DEFAULT` value and column `COMMENT` so it passes the deterministic audit rules cleanly.",
      "",
      "Use the draft card below to run the precheck or hand off straight into a work order.",
    ].join("\n"),
    citations: [
      {
        citation_id: "cit-gen-schema",
        title: `Authorized Schema: ${schemaName}`,
        source_ref: `schema://${schemaName}`,
        route_path: "/query",
      },
    ],
    draft,
  };
}
