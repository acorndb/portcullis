import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { useQueryClient } from "@tanstack/react-query";
import { Download, Loader2, Play, Sparkles, Wand2, Terminal } from "lucide-react";
import type { DatabaseSummary, QueryResultPage, QuerySchema } from "@/api/generated/client-v1/schemas";
import { ResultGrid, type ResultTabState } from "@/features/query/result-grid";
import { buildResultTabLabels, splitSqlStatements } from "@/features/query/query-sql-utils";
import {
  parseResultRows,
  useDatabaseSchemas,
  useDatabaseTables,
  useQueryTableDetail,
  useExecuteQueryBatch,
  useFetchQueryPage,
  useQueryConsoleDatabases,
  useQueryExecutionHistory,
} from "@/features/query/use-query-console";
import {
  LazySqlEditorPanel,
  type SqlCompletionCatalog,
} from "@/features/review/lazy-sql-editor-panel";
import { TableTree, type ConsoleTable } from "@/routes/query/table-tree";
import { describeError, describeErrorText } from "@/shared/api/error-display";
import { appToast as toast } from "@/shared/components/shadcn-dashboard/sonner/sonner-08";
import { NativeSelect } from "@/shared/components/native-select";
import { PageHeader, PageLayout } from "@/shared/components/page-layout";
import { Button } from "@/shared/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/components/ui/card";
import { Tabs, TabsList, TabsTrigger } from "@/shared/components/ui/tabs";
import { TransitionPanel } from "@/shared/components/ui/transition-panel";
import { MAX_BATCH_STATEMENTS } from "@/shared/lib/sql-highlight";
import { formatSql } from "@/shared/lib/sql-format";
import { formatTimestamp } from "@/shared/lib/timezones";

/**
 * Database-first SQL console: pick a database, browse its schemas/tables/columns,
 * run SQL and review results and execution history. The flow/session vocabulary
 * never appears in the UI; the backend keeps the session internal.
 */

const DEFAULT_SQL = [
  "select o.id, o.status, o.total_amount, c.name as customer_name, o.created_at",
  "from orders o",
  "join customers c on c.id = o.customer_id",
  "where o.created_at >= '2026-11-01'",
  "order by o.created_at desc",
  "limit 100;",
].join("\n");

function resultTabOf(page: QueryResultPage, title: string): ResultTabState {
  return {
    executionId: page.execution_id,
    title,
    columns: page.columns,
    rows: parseResultRows(page),
    nextCursor: page.page.next_cursor ?? null,
    elapsedMs: page.elapsed_ms,
    exhausted: !page.page.has_more,
  };
}

function ResultPanel({
  tab,
  continuationError,
  loading,
  onLoadMore,
}: {
  tab: ResultTabState;
  continuationError: string | null;
  loading: boolean;
  onLoadMore: (executionId: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2">
      <ResultGrid tab={tab} continuationError={continuationError} />
      {!tab.exhausted && tab.nextCursor !== null && (
        <div className="flex justify-center">
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              onLoadMore(tab.executionId);
            }}
            disabled={loading}
          >
            {loading ? <Loader2 className="size-3.5 animate-spin" aria-hidden="true" /> : null}
            {t("dbFirst.query.loadMore")}
          </Button>
        </div>
      )}
    </div>
  );
}

/** MySQL defaults to the datasource database; PostgreSQL prefers the public schema. */
function defaultSchema(database: DatabaseSummary | null, schemas: QuerySchema[]): string {
  if (database === null) return "";
  const names = schemas.map((schema) => schema.name);
  if (database.compatibility_mode === "postgresql") {
    return names.includes("public") ? "public" : (names[0] ?? "");
  }
  return database.database_name !== undefined && names.includes(database.database_name)
    ? database.database_name
    : (names[0] ?? "");
}

export default function QueryConsolePage() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [params, setParams] = useSearchParams();

  const databasesQuery = useQueryConsoleDatabases(true);
  const databases = databasesQuery.data ?? [];
  const requestedId = params.get("database") ?? "";
  const requestedNumber = requestedId === "" ? null : Number(requestedId);
  const database =
    databases.find((item) => item.id === requestedNumber) ?? databases[0] ?? null;
  const databaseId = database?.id ?? 0;

  const [schemaOverride, setSchemaOverride] = useState("");
  const [activeTable, setActiveTable] = useState<string | null>(params.get("table"));
  const [sql, setSql] = useState(DEFAULT_SQL);
  // Programmatic drafts (table pick, format) reach the Monaco model through
  // loadValue; plain value changes only seed the editor at mount.
  const [sqlLoad, setSqlLoad] = useState<{ text: string; nonce: number } | null>(null);
  const [tabs, setTabs] = useState<ResultTabState[]>([]);
  const [activeTabId, setActiveTabId] = useState<number | null>(null);
  const [continuationErrors, setContinuationErrors] = useState<Record<number, string | null>>({});

  const schemasQuery = useDatabaseSchemas(databaseId, database !== null);
  const schemas = schemasQuery.data ?? [];
  const schema = schemaOverride !== "" ? schemaOverride : defaultSchema(database, schemas);

  const tablesQuery = useDatabaseTables(databaseId, schema, database !== null);
  const tables = tablesQuery.data ?? [];
  const tableDetailQuery = useQueryTableDetail(databaseId, schema, activeTable ?? "", activeTable !== null);
  const columns = tableDetailQuery.data?.columns ?? [];
  const indexes = tableDetailQuery.data?.indexes ?? [];
  const historyQuery = useQueryExecutionHistory(databaseId, database !== null);
  const history = historyQuery.data ?? [];

  const execute = useExecuteQueryBatch(databaseId);
  const fetchPage = useFetchQueryPage();

  const treeTables: ConsoleTable[] = tables.map((table) => ({
    name: table.table_name,
    columns:
      table.table_name === activeTable
        ? columns.map((column) => ({
            name: column.column_name,
            dataType: column.data_type,
            comment: column.comment,
            primaryKey: column.column_key === "PRI",
          }))
        : [],
    indexes:
      table.table_name === activeTable
        ? indexes.map((index) => ({
            name: index.name,
            unique: index.unique,
            primary: index.primary,
            columns: index.columns,
          }))
        : [],
  }));

  const completionCatalog: SqlCompletionCatalog = {
    schemas: schema === "" ? [] : [schema],
    tables: tables.map((table) => ({ schema, name: table.table_name })),
    columns: columns.map((column) => ({ schema, table: column.table_name, name: column.column_name })),
  };

  const applySql = (text: string) => {
    setSql(text);
    setSqlLoad((current) => ({ text, nonce: (current?.nonce ?? 0) + 1 }));
  };

  const formatDraft = () => {
    try {
      applySql(formatSql(sql, database?.compatibility_mode === "postgresql" ? "postgresql" : "mysql"));
    } catch {
      toast.error(t("dbFirst.query.formatFailed"));
    }
  };

  const clearResults = () => {
    setTabs([]);
    setActiveTabId(null);
    setContinuationErrors({});
  };

  const selectDatabase = (nextId: number) => {
    const updated = new URLSearchParams(params);
    updated.set("database", String(nextId));
    updated.delete("table");
    setSchemaOverride("");
    setActiveTable(null);
    clearResults();
    setParams(updated, { replace: true });
  };

  const selectSchema = (nextSchema: string) => {
    setSchemaOverride(nextSchema);
    setActiveTable(null);
    clearResults();
  };

  const run = () => {
    if (database === null || schema === "") {
      toast.error(t("dbFirst.query.noSchema"));
      return;
    }
    const parsed = splitSqlStatements(sql);
    const statements =
      parsed.length > 1 && parsed.length <= MAX_BATCH_STATEMENTS ? parsed : [sql];
    const existingLabels = tabs.flatMap((tab) => (tab.title === undefined ? [] : [tab.title]));
    const existingCount = existingLabels.length;
    const labels = buildResultTabLabels(
      statements.map((statement) => ({ sql: statement, schemaName: schema })),
      (index) => t("query.result.tabTitle", { index: existingCount + index + 1 }),
      existingLabels,
    );
    execute.mutate(
      { schemaName: schema, statements },
      {
        onSuccess: (pages) => {
          const nextTabs = pages.map((page, index) =>
            resultTabOf(page, labels[index] ?? t("query.result.tabTitle", { index: existingCount + index + 1 })),
          );
          setTabs((current) => [...current, ...nextTabs]);
          setActiveTabId(nextTabs[0]?.executionId ?? null);
          void queryClient.invalidateQueries({ queryKey: ["v1", "query", "history", databaseId] });
        },
        onError: (error) => {
          toast.error(describeErrorText(describeError(error, "executeQuery")));
        },
      },
    );
  };

  const loadMore = (executionId: number) => {
    const target = tabs.find((tab) => tab.executionId === executionId);
    if (target === undefined || target.nextCursor === null) return;
    fetchPage.mutate(
      { databaseId, executionId, cursor: target.nextCursor },
      {
        onSuccess: (page) => {
          setTabs((current) =>
            current.map((tab) =>
              tab.executionId === executionId
                ? {
                    ...tab,
                    rows: [...tab.rows, ...parseResultRows(page)],
                    nextCursor: page.page.next_cursor ?? null,
                    exhausted: !page.page.has_more,
                  }
                : tab,
            ),
          );
          setContinuationErrors((current) => ({ ...current, [executionId]: null }));
        },
        onError: (error) => {
          setContinuationErrors((current) => ({
            ...current,
            [executionId]: describeErrorText(describeError(error, "fetchQueryPage")),
          }));
        },
      },
    );
  };

  const activeTab = tabs.find((tab) => tab.executionId === activeTabId) ?? tabs[0];
  const activeElapsedMs = activeTab?.elapsedMs ?? 0;

  return (
    <PageLayout data-testid="query-console-page">
      <PageHeader title={t("dbFirst.query.title")} />

      <div className="grid gap-4 lg:grid-cols-[16rem_minmax(0,1fr)]">
        <Card className="h-fit">
          <CardHeader className="gap-2">
            <CardTitle className="text-sm">{t("dbFirst.query.database")}</CardTitle>
            <NativeSelect
              aria-label={t("dbFirst.query.database")}
              value={database === null ? "" : String(database.id)}
              onChange={(event) => {
                selectDatabase(Number(event.target.value));
              }}
              disabled={databases.length === 0}
            >
              {databases.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </NativeSelect>
            <p className="text-muted-foreground text-xs">{t("dbFirst.query.permissionHint")}</p>
            {database?.compatibility_mode === "postgresql" && schemas.length > 1 && (
              <label className="flex flex-col gap-1">
                <span className="text-muted-foreground text-xs">{t("dbFirst.query.schema")}</span>
                <NativeSelect
                  aria-label={t("dbFirst.query.schema")}
                  value={schema}
                  onChange={(event) => {
                    selectSchema(event.target.value);
                  }}
                >
                  {schemas.map((item) => (
                    <option key={item.name} value={item.name}>
                      {item.name}
                    </option>
                  ))}
                </NativeSelect>
              </label>
            )}
          </CardHeader>
          <CardContent>
            {databasesQuery.isPending ? (
              <p className="text-muted-foreground text-sm">{t("dbFirst.query.loading")}</p>
            ) : databasesQuery.error ? (
              <p className="text-tone-rose text-sm">
                {describeErrorText(describeError(databasesQuery.error, "listDatabases"))}
              </p>
            ) : databases.length === 0 ? (
              <p className="text-muted-foreground text-sm">{t("dbFirst.query.noDatabase")}</p>
            ) : tablesQuery.error ? (
              <p className="text-tone-rose text-sm">
                {describeErrorText(describeError(tablesQuery.error, "listQueryTables"))}
              </p>
            ) : (
              <TableTree
                tables={treeTables}
                activeTable={activeTable}
                onSelectTable={(table) => {
                  setActiveTable(table.name);
                  applySql(`select * from ${table.name} limit 100;`);
                }}
              />
            )}
          </CardContent>
        </Card>

        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <CardHeader className="flex flex-row items-center justify-between gap-2">
              <CardTitle className="flex items-center gap-2 text-sm">
                <Terminal className="size-4" aria-hidden="true" />
                {t("dbFirst.query.editor")}
              </CardTitle>
              <div className="flex flex-wrap items-center gap-2">
                <Button size="sm" variant="outline" onClick={formatDraft}>
                  <Wand2 className="size-3.5" aria-hidden="true" />
                  {t("dbFirst.query.format")}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    toast.info(t("dbFirst.query.aiProvisional"));
                  }}
                >
                  <Sparkles className="size-3.5" aria-hidden="true" />
                  {t("dbFirst.query.aiAssistant")}
                </Button>
                <Button size="sm" onClick={run} disabled={execute.isPending || database === null}>
                  {execute.isPending ? (
                    <Loader2 className="size-3.5 animate-spin" aria-hidden="true" />
                  ) : (
                    <Play className="size-3.5" aria-hidden="true" />
                  )}
                  {t("dbFirst.query.run")}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  nativeButton={false}
                  render={<Link to={`/tickets/new?type=export&database=${databaseId}`} />}
                >
                  <Download className="size-3.5" aria-hidden="true" />
                  {t("dbFirst.detail.export")}
                </Button>
              </div>
            </CardHeader>
            <CardContent>
              <LazySqlEditorPanel
                value={sql}
                onChange={setSql}
                loadValue={sqlLoad}
                completionCatalog={completionCatalog}
                onRunShortcut={run}
                className="h-80"
                data-testid="query-sql-editor"
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="flex flex-row items-center justify-between">
              <CardTitle className="text-sm">{t("dbFirst.query.result")}</CardTitle>
              {tabs.length > 0 && (
                <span className="text-muted-foreground text-xs">
                  {t("dbFirst.query.resultSucceeded", { elapsed: activeElapsedMs })}
                </span>
              )}
            </CardHeader>
            <CardContent>
              {tabs.length === 0 ? (
                <p className="text-muted-foreground text-sm">{t("dbFirst.query.resultEmpty")}</p>
              ) : tabs.length === 1 && tabs[0] !== undefined ? (
                <ResultPanel
                  tab={tabs[0]}
                  continuationError={continuationErrors[tabs[0].executionId] ?? null}
                  loading={fetchPage.isPending}
                  onLoadMore={loadMore}
                />
              ) : (
                <Tabs
                  value={activeTabId === null ? "" : String(activeTabId)}
                  onValueChange={(value) => {
                    setActiveTabId(Number(value));
                  }}
                  className="gap-3"
                >
                  <TabsList className="-my-1 w-full justify-start overflow-x-auto overflow-y-hidden py-1">
                    {tabs.map((tab, index) => (
                      <TabsTrigger
                        key={tab.executionId}
                        value={String(tab.executionId)}
                        className="font-mono text-xs"
                      >
                        {tab.title ?? t("query.result.tabTitle", { index: index + 1 })}
                      </TabsTrigger>
                    ))}
                  </TabsList>
                  <TransitionPanel
                    activeIndex={Math.max(
                      0,
                      tabs.findIndex((tab) => tab.executionId === activeTabId),
                    )}
                  >
                    {tabs.map((tab) => (
                      <div key={tab.executionId}>
                        <ResultPanel
                          tab={tab}
                          continuationError={continuationErrors[tab.executionId] ?? null}
                          loading={fetchPage.isPending}
                          onLoadMore={loadMore}
                        />
                      </div>
                    ))}
                  </TransitionPanel>
                </Tabs>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-sm">{t("dbFirst.query.history")}</CardTitle>
            </CardHeader>
            <CardContent>
              {history.length === 0 ? (
                <p className="text-muted-foreground text-sm">{t("dbFirst.query.historyEmpty")}</p>
              ) : (
                <ul className="divide-border flex flex-col divide-y">
                  {history.map((entry) => (
                    <li key={entry.id} className="flex items-center justify-between gap-3 py-2 text-xs">
                      <span className="text-muted-foreground shrink-0">
                        {formatTimestamp(entry.created_at)}
                      </span>
                      <span className="min-w-0 flex-1 truncate font-mono">{entry.sql}</span>
                      <span
                        className={
                          entry.state === "succeeded" ? "text-tone-emerald" : "text-tone-rose"
                        }
                      >
                        {entry.state === "succeeded"
                          ? t("dbFirst.query.success")
                          : t("dbFirst.query.failed")}
                      </span>
                      <span className="text-muted-foreground shrink-0 tabular-nums">
                        {entry.elapsed_ms ?? 0}ms
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </PageLayout>
  );
}
