import { Link, useParams } from "react-router";
import { useTranslation } from "react-i18next";
import { Database, Download, Terminal } from "lucide-react";
import type { DatabaseSummary } from "@/api/generated/client-v1/schemas";
import {
  useDatabaseQuery,
  useDatabaseTablesQuery,
} from "@/features/databases/use-databases";
import { databaseEngineLabel, databaseLevel, formatStorageSize } from "@/features/databases/formatters";
import { useWorkOrdersQuery } from "@/features/workorders/use-workorders";
import { WorkOrderStateBadge } from "@/features/workorders/work-order-badges";
import { PageLayout } from "@/shared/components/page-layout";
import { Badge } from "@/shared/components/ui/badge";
import { Button } from "@/shared/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/shared/components/ui/table";
import { TablePagination } from "@/shared/components/ui/table-pagination";
import { EmptyState } from "@/shared/components/status/empty-state";
import { LoadingState } from "@/shared/components/status/loading-state";
import { useCursorPage } from "@/shared/lib/cursor-page";
import { formatTimestamp } from "@/shared/lib/timezones";
import { cn } from "@/shared/lib/utils";

/**
 * Database detail from the /api/v1 catalog: connection and instance metadata
 * (profile), collected table statistics (cursor-paged) and the caller's recent
 * work orders on this database.
 */

function Field({ label, value }: { label: string; value: string | null | undefined }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-baseline justify-between gap-4 py-1.5">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className={cn("text-right text-sm", value == null && "text-muted-foreground")}>
        {value == null || value === "" ? t("dbFirst.detail.notCollected") : value}
      </dd>
    </div>
  );
}

function LevelBadge({ level }: { level: "A" | "B" | "C" | null }) {
  const { t } = useTranslation();
  if (level === null) return <span className="text-muted-foreground">{t("dbFirst.detail.notCollected")}</span>;
  return (
    <Badge
      variant="outline"
      className={cn(
        "font-normal",
        level === "A" && "bg-tone-rose/12 text-tone-rose border-tone-rose/30",
        level === "B" && "bg-tone-amber/12 text-tone-amber border-tone-amber/30",
        level === "C" && "bg-tone-sky/12 text-tone-sky border-tone-sky/30",
      )}
    >
      {t("dbFirst.detail.levelShort", { level })}
    </Badge>
  );
}

function connectionURL(database: DatabaseSummary): string {
  const name = database.database_name === undefined ? "" : `/${database.database_name}`;
  return `${database.engine}://${database.host}:${String(database.port)}${name}`;
}

export default function DatabaseDetailPage() {
  const { t } = useTranslation();
  const { databaseId: databaseIdParam = "" } = useParams();
  const databaseId = Number(databaseIdParam);
  const detailQuery = useDatabaseQuery(databaseId);
  const tablePager = useCursorPage(20);
  const ready = detailQuery.data !== undefined && Number.isFinite(databaseId);
  const tablesQuery = useDatabaseTablesQuery(
    databaseId,
    tablePager.pageSize,
    tablePager.after === "" ? undefined : tablePager.after,
    ready,
  );
  const ordersQuery = useWorkOrdersQuery({ database_id: databaseId, limit: 5 }, ready);

  if (detailQuery.isLoading) {
    return (
      <PageLayout data-testid="database-detail-page">
        <LoadingState variant="page" />
      </PageLayout>
    );
  }
  if (detailQuery.isError || detailQuery.data === undefined) {
    return (
      <PageLayout>
        <EmptyState
          title={t("dbFirst.detail.notCollected")}
          description={t("errors.notFound")}
          action={
            <Button nativeButton={false} render={<Link to="/workspace" />}>
              {t("dbFirst.detail.back")}
            </Button>
          }
        />
      </PageLayout>
    );
  }

  const { database, profile } = detailQuery.data;
  const tables = tablesQuery.data?.items ?? [];
  const orders = ordersQuery.data?.items ?? [];
  const engineLabel = databaseEngineLabel(database.engine);
  const level = databaseLevel(database.business_level);
  const ownerName = database.owner?.display_name ?? "—";

  return (
    <PageLayout data-testid="database-detail-page">
      <header className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div className="flex flex-col gap-2">
          <div className="flex items-center gap-2">
            <span className="bg-primary/10 text-primary flex size-9 items-center justify-center rounded-lg">
              <Database className="size-5" aria-hidden="true" />
            </span>
            <div className="flex flex-col">
              <h1 className="text-xl leading-tight font-semibold">
                {engineLabel} · {database.name}
              </h1>
              <span className="text-muted-foreground font-mono text-xs">
                {engineLabel} {database.engine_version ?? ""} · {database.host}:{database.port}
                {database.table_count === undefined
                  ? ""
                  : ` · ${t("dbFirst.detail.tablesCount", { count: database.table_count })}`}
              </span>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <Badge
              variant="outline"
              className={cn(
                "font-normal",
                database.can_query
                  ? "bg-tone-emerald/12 text-tone-emerald border-tone-emerald/30"
                  : "text-muted-foreground",
              )}
            >
              {database.can_query ? t("dbFirst.home.canQuery") : t("dbFirst.home.noAccess")}
            </Badge>
            <LevelBadge level={level} />
            {database.environment !== undefined && (
              <Badge variant="outline" className="font-normal">
                {database.environment}
              </Badge>
            )}
            <span className="text-muted-foreground">
              {t("dbFirst.detail.owner")} {ownerName}
            </span>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" nativeButton={false} render={<Link to={`/tickets/new?type=export&database=${database.id}`} />}>
            <Download className="size-4" aria-hidden="true" />
            {t("dbFirst.detail.export")}
          </Button>
          <Button variant="outline" nativeButton={false} render={<Link to={`/databases/${database.id}/access`} />}>
            {t("dbFirst.detail.members")}
          </Button>
          <Button nativeButton={false} render={<Link to={`/query?database=${database.id}`} />}>
            <Terminal className="size-4" aria-hidden="true" />
            {t("dbFirst.detail.query")}
          </Button>
        </div>
      </header>

      <div className="grid gap-5 xl:grid-cols-12">
        <div className="flex min-w-0 flex-col gap-5 xl:col-span-8">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("dbFirst.detail.connection")}</CardTitle>
            </CardHeader>
            <CardContent className="grid gap-x-8 sm:grid-cols-2">
              <dl>
                <Field label={t("dbFirst.detail.jdbc")} value={connectionURL(database)} />
                <Field label={t("dbFirst.detail.dbVersion")} value={database.engine_version} />
                <Field label={t("dbFirst.detail.proxyVersion")} value={null} />
              </dl>
              <dl>
                <Field label={t("dbFirst.detail.charset")} value={profile?.charset_name} />
                <Field label={t("dbFirst.detail.collation")} value={profile?.collation_name} />
                <Field
                  label={t("dbFirst.detail.expiresAt")}
                  value={profile?.expires_at === undefined ? t("dbFirst.detail.permanent") : formatTimestamp(profile.expires_at)}
                />
              </dl>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("dbFirst.detail.instance")}</CardTitle>
            </CardHeader>
            <CardContent className="grid gap-x-8 sm:grid-cols-2">
              <dl>
                <Field label={t("dbFirst.detail.dbName")} value={database.database_name} />
                <Field label={t("dbFirst.detail.instanceId")} value={profile?.instance_id} />
                <Field
                  label={t("dbFirst.detail.tableCount")}
                  value={database.table_count === undefined ? null : String(database.table_count)}
                />
                <Field label={t("dbFirst.detail.createdAt")} value={database.owner?.created_at} />
              </dl>
              <dl>
                <Field label={t("dbFirst.detail.region")} value={profile?.region} />
                <Field label={t("dbFirst.detail.idc")} value={profile?.idc} />
                <Field label={t("dbFirst.detail.deployment")} value={profile?.deployment} />
                <Field label={t("dbFirst.detail.zone")} value={profile?.zone} />
                <Field label={t("dbFirst.detail.binlog")} value={profile?.binlog_status} />
                <Field label={t("dbFirst.detail.syncMode")} value={profile?.sync_mode} />
              </dl>
            </CardContent>
          </Card>

          <Card className="overflow-hidden">
            <CardHeader className="flex flex-row items-center gap-2">
              <CardTitle className="text-base">{t("dbFirst.detail.tableList")}</CardTitle>
              <Badge variant="secondary" className="font-normal">
                {tables.length}
              </Badge>
            </CardHeader>
            {tablesQuery.isLoading ? (
              <LoadingState />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("dbFirst.detail.colTable")}</TableHead>
                    <TableHead className="text-right">{t("dbFirst.detail.colRows")}</TableHead>
                    <TableHead className="text-right">{t("dbFirst.detail.colSize")}</TableHead>
                    <TableHead>{t("dbFirst.detail.colLastChange")}</TableHead>
                    <TableHead className="text-right">{t("dbFirst.detail.colOps")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {tables.map((table) => (
                    <TableRow key={table.name}>
                      <TableCell className="font-mono text-xs">{table.name}</TableCell>
                      <TableCell className="text-right tabular-nums">
                        {table.row_count === undefined ? "—" : table.row_count.toLocaleString()}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatStorageSize(table.size_bytes)}</TableCell>
                      <TableCell className="text-muted-foreground text-xs">
                        {formatTimestamp(table.last_changed_at)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="link"
                          size="sm"
                          className="h-auto p-0"
                          nativeButton={false}
                          render={<Link to={`/query?database=${database.id}&table=${table.name}`} />}
                        >
                          {t("dbFirst.detail.queryTable")}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
            <TablePagination
              page={tablePager.pageNo}
              hasMore={tablesQuery.data?.page.has_more ?? false}
              isFirst={tablePager.pageNo === 1}
              onPrev={tablePager.goPrev}
              onNext={() => {
                tablePager.pushCursor(tablesQuery.data?.page.next_cursor ?? null);
              }}
              pageSize={tablePager.pageSize}
              onPageSizeChange={tablePager.setPageSize}
              testIdPrefix="database-tables"
              busy={tablesQuery.isFetching}
              rowsOnPage={tables.length}
            />
          </Card>

          <Card>
            <CardHeader className="flex flex-row items-center justify-between">
              <CardTitle className="text-base">{t("dbFirst.detail.recentOrders")}</CardTitle>
              <Link to={`/tickets?tab=mine`} className="text-primary text-sm hover:underline">
                {t("dbFirst.detail.viewAllOrders")}
              </Link>
            </CardHeader>
            <CardContent>
              {orders.length === 0 ? (
                <p className="text-muted-foreground text-sm">{t("dbFirst.detail.noOrders")}</p>
              ) : (
                <ul className="divide-border flex flex-col divide-y">
                  {orders.map((order) => (
                    <li key={order.id} className="flex items-center justify-between gap-3 py-2">
                      <Link to={`/tickets/${order.id}`} className="min-w-0 truncate text-sm hover:underline">
                        <span className="text-muted-foreground mr-2 font-mono text-xs">
                          {order.display_number ?? t("workOrder.state.draft")}
                        </span>
                        {order.primary_database?.name ?? database.name}
                      </Link>
                      <WorkOrderStateBadge state={order.state} />
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>
        </div>

        <div className="flex flex-col gap-5 xl:col-span-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("dbFirst.detail.myPermissions")}</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2 text-sm">
              <div className="flex items-center justify-between">
                <span>{t("dbFirst.detail.permQuery")}</span>
                <Badge
                  variant="outline"
                  className={cn(
                    "font-normal",
                    database.can_query
                      ? "bg-tone-emerald/12 text-tone-emerald border-tone-emerald/30"
                      : "text-muted-foreground",
                  )}
                >
                  {database.can_query ? t("dbFirst.detail.permQueryAvailable") : t("dbFirst.home.noAccess")}
                </Badge>
              </div>
              <div className="flex items-center justify-between">
                <span>{t("dbFirst.detail.permChange")}</span>
                <span className="text-muted-foreground text-xs">{t("dbFirst.detail.permChangeValue")}</span>
              </div>
              <div className="flex items-center justify-between">
                <span>{t("dbFirst.detail.permExport")}</span>
                <span className="text-muted-foreground text-xs">
                  {database.can_export ? t("dbFirst.exportTicket.download") : t("dbFirst.detail.permExportValue")}
                </span>
              </div>
              <p className="text-muted-foreground pt-2 text-xs">{t("dbFirst.detail.permNote")}</p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("dbFirst.detail.owner")}</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              <div className="flex items-center gap-2">
                <span className="bg-primary/10 text-primary flex size-8 items-center justify-center rounded-full text-sm">
                  {ownerName.slice(0, 1)}
                </span>
                <div className="flex flex-col">
                  <span className="text-sm font-medium">{ownerName}</span>
                  <span className="text-muted-foreground text-xs">
                    {database.owner?.username ?? "—"} · {formatTimestamp(database.owner?.created_at)}
                  </span>
                </div>
              </div>
              <p className="text-muted-foreground text-xs">{t("dbFirst.detail.ownerNote")}</p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("dbFirst.detail.shortcuts")}</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col items-start gap-2 text-sm">
              <Link to={`/query?database=${database.id}`} className="text-primary hover:underline">
                {t("dbFirst.detail.query")}
              </Link>
              <Link to={`/tickets/new?type=export&database=${database.id}`} className="text-primary hover:underline">
                {t("dbFirst.detail.export")}
              </Link>
              <Link to={`/tickets?tab=mine`} className="text-primary hover:underline">
                {t("dbFirst.detail.viewOrders")}
              </Link>
              <Link to={`/records`} className="text-primary hover:underline">
                {t("dbFirst.detail.openAudit")}
              </Link>
            </CardContent>
          </Card>
        </div>
      </div>
    </PageLayout>
  );
}
