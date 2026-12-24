import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import i18next from "@/shared/i18n";
import QueryConsolePage from "./query-console-page";

const toastError = vi.fn();

const consoleFixtures = vi.hoisted(() => ({
  databases: [
    {
      id: "db-1",
      name: "demo_shop",
      engine: "mysql",
      compatibility_mode: "mysql",
      database_name: "demo_shop",
    },
  ],
  schemas: [{ name: "demo_shop" }],
  tableSchemas: [] as string[],
  executeCalls: [] as Array<{ schemaName: string; statements: string[] }>,
  executionSeq: 0,
}));

beforeEach(() => {
  consoleFixtures.databases = [
    {
      id: "db-1",
      name: "demo_shop",
      engine: "mysql",
      compatibility_mode: "mysql",
      database_name: "demo_shop",
    },
  ];
  consoleFixtures.schemas = [{ name: "demo_shop" }];
  consoleFixtures.tableSchemas = [];
  consoleFixtures.executeCalls = [];
  consoleFixtures.executionSeq = 0;
  toastError.mockClear();
});

vi.mock("@/shared/components/shadcn-dashboard/sonner/sonner-08", () => ({
  appToast: {
    info: vi.fn(),
    error: (...args: unknown[]) => {
      toastError(...args);
    },
    success: vi.fn(),
  },
}));

// jsdom cannot host the lazy Monaco chunk; the established stub swaps in a
// controlled textarea (query-pages test precedent).
vi.mock("@/features/review/sql-editor-panel", () => ({
  SqlEditorPanel: ({
    value,
    onChange,
    "data-testid": testId,
  }: {
    value: string;
    onChange: (sql: string) => void;
    "data-testid"?: string;
  }) => (
    <textarea
      value={value}
      onChange={(event) => {
        onChange(event.target.value);
      }}
      data-testid={testId ?? "sql-editor-stub"}
    />
  ),
}));

const columns = [
  {
    schema_name: "demo_shop",
    table_name: "products",
    column_name: "sku",
    ordinal: 1,
    data_type: "varchar(64)",
    nullable: false,
    masked: false,
    column_key: "PRI",
    column_default: "",
    extra: "",
    comment: "商品名称",
  },
  {
    schema_name: "demo_shop",
    table_name: "products",
    column_name: "price",
    ordinal: 2,
    data_type: "decimal(10,2)",
    nullable: false,
    masked: false,
    column_key: "",
    column_default: "",
    extra: "",
    comment: "",
  },
  {
    schema_name: "demo_shop",
    table_name: "products",
    column_name: "created_at",
    ordinal: 3,
    data_type: "datetime",
    nullable: false,
    masked: false,
    column_key: "",
    column_default: "",
    extra: "",
    comment: "",
  },
];

vi.mock("@/features/query/use-query-console", () => ({
  useQueryConsoleDatabases: () => ({
    data: consoleFixtures.databases,
    isPending: false,
    error: null,
  }),
  useDatabaseSchemas: () => ({ data: consoleFixtures.schemas }),
  useDatabaseTables: (_databaseId: number, schemaName: string) => {
    consoleFixtures.tableSchemas.push(schemaName);
    return {
      data: [
        { schema_name: "demo_shop", table_name: "products", relation_kind: "table" },
        { schema_name: "demo_shop", table_name: "orders", relation_kind: "table" },
      ],
      error: null,
    };
  },
  useQueryTableDetail: () => ({
    data: {
      schema_name: "demo_shop",
      table_name: "products",
      columns,
      indexes: [
        { name: "PRIMARY", unique: true, primary: true, columns: ["sku"], included_columns: [], expression_count: 0, prefix_lengths: [] },
      ],
    },
    error: null,
  }),
  useQueryExecutionHistory: () => ({ data: [], error: null }),
  useExecuteQueryBatch: () => ({
    mutate: (
      input: { schemaName: string; statements: string[] },
      options?: { onSuccess?: (pages: unknown[]) => void },
    ) => {
      consoleFixtures.executeCalls.push(input);
      const pages = input.statements.map((_, index) => {
        consoleFixtures.executionSeq += 1;
        return {
        execution_id: consoleFixtures.executionSeq,
        columns: [{ name: `col_${String(index + 1)}`, type: "string" }],
        rows_json: JSON.stringify([[`row_${String(index + 1)}`]]),
        page: { next_cursor: null, has_more: false },
        elapsed_ms: 5,
        };
      });
      options?.onSuccess?.(pages);
    },
    isPending: false,
  }),
  useFetchQueryPage: () => ({ mutate: vi.fn(), isPending: false }),
  parseResultRows: (page: { rows_json?: string } | undefined): unknown[][] => {
    if (page?.rows_json === undefined || page.rows_json === "") return [];
    const parsed: unknown = JSON.parse(page.rows_json);
    return Array.isArray(parsed) ? (parsed as unknown[][]) : [];
  },
}));

function renderConsole(): void {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/query"]}>
        <Routes>
          <Route path="/query" element={<QueryConsolePage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

async function clickFormat(): Promise<void> {
  await userEvent.click(screen.getByRole("button", { name: i18next.t("dbFirst.query.format") }));
}

describe("database-first SQL console editor", () => {
  it("formats the draft with the SQL formatter", async () => {
    renderConsole();
    const editor = await screen.findByTestId("query-sql-editor");
    await userEvent.clear(editor);
    await userEvent.type(editor, "select * from customers");

    await clickFormat();

    expect(editor).toHaveValue("SELECT\n  *\nFROM\n  customers");
  });

  it("keeps an unparseable draft untouched and reports the failure", async () => {
    renderConsole();
    const editor = await screen.findByTestId("query-sql-editor");
    await userEvent.clear(editor);
    await userEvent.type(editor, "select * from t where a = 'unterminated");

    await clickFormat();

    expect(editor).toHaveValue("select * from t where a = 'unterminated");
    expect(toastError).toHaveBeenCalledWith(i18next.t("dbFirst.query.formatFailed"));
  });

  it("loads a preview query into the editor when a table is picked", async () => {
    renderConsole();
    const editor = await screen.findByTestId("query-sql-editor");

    await userEvent.click(screen.getByRole("button", { name: /products/ }));

    expect(editor).toHaveValue("select * from products limit 100;");
  });

  it("expands a table into its columns with type marks, PK tag and comments", async () => {
    renderConsole();
    await screen.findByTestId("query-sql-editor");

    await userEvent.click(screen.getByRole("button", { name: /products/ }));

    expect(screen.getByText("列 (3)")).toBeInTheDocument();
    expect(screen.getAllByText("sku").length).toBeGreaterThan(0);
    expect(screen.getAllByText("主键").length).toBeGreaterThan(0);
    expect(screen.getByText("— 商品名称")).toBeInTheDocument();
    expect(screen.getByText("索引 (1)")).toBeInTheDocument();
    expect(screen.getByText("PRIMARY")).toBeInTheDocument();
    expect(screen.getAllByText("123").length).toBeGreaterThan(0);
    expect(screen.getAllByText("ABC").length).toBeGreaterThan(0);
  });

  it("filters the table list by name", async () => {
    renderConsole();
    await screen.findByTestId("query-sql-editor");

    await userEvent.type(
      screen.getByPlaceholderText(i18next.t("dbFirst.query.searchTables")),
      "prod",
    );

    expect(screen.getByRole("button", { name: /products/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /orders/ })).not.toBeInTheDocument();
  });

  it("uses the configured MySQL database without a Schema selector", async () => {
    consoleFixtures.databases = [
      {
        id: "db-1",
        name: "订单核心库",
        engine: "mysql",
        compatibility_mode: "mysql",
        database_name: "demo_orders",
      },
    ];
    consoleFixtures.schemas = [
      { name: "demo_growth" },
      { name: "demo_orders" },
      { name: "demo_archive" },
    ];
    renderConsole();
    await screen.findByTestId("query-sql-editor");

    expect(
      screen.queryByRole("combobox", { name: i18next.t("dbFirst.query.schema") }),
    ).not.toBeInTheDocument();
    expect(consoleFixtures.tableSchemas).toContain("demo_orders");
  });

  it("shows the Schema selector for PostgreSQL and defaults to public", async () => {
    consoleFixtures.databases = [
      {
        id: "db-1",
        name: "报表分析库",
        engine: "postgresql",
        compatibility_mode: "postgresql",
        database_name: "demo_reports",
      },
    ];
    consoleFixtures.schemas = [{ name: "analytics" }, { name: "public" }];
    renderConsole();
    await screen.findByTestId("query-sql-editor");

    const schemaSelect = screen.getByRole("combobox", {
      name: i18next.t("dbFirst.query.schema"),
    });
    expect(schemaSelect).toHaveValue("public");
    expect(consoleFixtures.tableSchemas).toContain("public");
  });

  it("executes each statement separately and renders a tab per result", async () => {
    renderConsole();
    const editor = await screen.findByTestId("query-sql-editor");
    await userEvent.clear(editor);
    await userEvent.type(
      editor,
      "select * from demo_shop.products limit 1; select * from demo_shop.orders limit 1; select * from demo_shop.products limit 2",
    );

    await userEvent.click(screen.getByRole("button", { name: i18next.t("dbFirst.query.run") }));

    expect(consoleFixtures.executeCalls).toHaveLength(1);
    expect(consoleFixtures.executeCalls[0]?.statements).toEqual([
      "select * from demo_shop.products limit 1",
      "select * from demo_shop.orders limit 1",
      "select * from demo_shop.products limit 2",
    ]);
    expect(screen.getByRole("tab", { name: "demo_shop.products" })).toBeVisible();
    expect(screen.getByRole("tab", { name: "demo_shop.orders" })).toBeVisible();
    expect(screen.getByRole("tab", { name: "demo_shop.products 2" })).toBeVisible();
    expect(screen.getByTestId("query-result-table-1")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("tab", { name: "demo_shop.orders" }));
    expect(screen.getByTestId("query-result-table-2")).toBeInTheDocument();
  });

  it("keeps results from repeated runs as separate tabs", async () => {
    renderConsole();
    const editor = await screen.findByTestId("query-sql-editor");
    await userEvent.clear(editor);
    await userEvent.type(editor, "select * from demo_shop.products");
    await userEvent.click(screen.getByRole("button", { name: i18next.t("dbFirst.query.run") }));

    await userEvent.clear(editor);
    await userEvent.type(editor, "select * from demo_shop.orders");
    await userEvent.click(screen.getByRole("button", { name: i18next.t("dbFirst.query.run") }));
    await userEvent.click(screen.getByRole("button", { name: i18next.t("dbFirst.query.run") }));

    expect(screen.getByRole("tab", { name: "demo_shop.products" })).toBeVisible();
    expect(screen.getByRole("tab", { name: "demo_shop.orders" })).toBeVisible();
    expect(screen.getByRole("tab", { name: "demo_shop.orders 2" })).toBeVisible();
    expect(screen.getByTestId("query-result-table-3")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("tab", { name: "demo_shop.products" }));
    expect(screen.getByTestId("query-result-table-1")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("tab", { name: "demo_shop.orders" }));
    expect(screen.getByTestId("query-result-table-2")).toBeInTheDocument();
  });

  it("renders no result tab strip for a single statement", async () => {
    renderConsole();
    const editor = await screen.findByTestId("query-sql-editor");
    await userEvent.clear(editor);
    await userEvent.type(editor, "select * from demo_shop.products");

    await userEvent.click(screen.getByRole("button", { name: i18next.t("dbFirst.query.run") }));

    expect(consoleFixtures.executeCalls[0]?.statements).toEqual([
      "select * from demo_shop.products",
    ]);
    expect(screen.queryByRole("tab")).not.toBeInTheDocument();
    expect(screen.getByTestId("query-result-table-1")).toBeInTheDocument();
  });
});
