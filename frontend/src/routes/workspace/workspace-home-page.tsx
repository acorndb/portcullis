import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { ArrowRight, Check, Megaphone } from "lucide-react";
import { useSession } from "@/features/auth/session-provider";
import { useCurrentAnnouncementQuery } from "@/features/announcements/use-current-announcement";
import { useHomeQuery } from "@/features/home/use-home";
import { useDatabasesQuery } from "@/features/databases/use-databases";
import { databaseEngineLabel, databaseLevel } from "@/features/databases/formatters";
import { PageHeader, PageLayout } from "@/shared/components/page-layout";
import { Badge } from "@/shared/components/ui/badge";
import { Button } from "@/shared/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/shared/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/shared/components/ui/table";
import { TablePagination } from "@/shared/components/ui/table-pagination";
import { LoadingState } from "@/shared/components/status/loading-state";
import { useCursorPage } from "@/shared/lib/cursor-page";
import { formatTimestamp } from "@/shared/lib/timezones";
import { cn } from "@/shared/lib/utils";

/**
 * Database-first home: announcement block, the caller's databases (v1 catalog,
 * cursor-paged) and the pending-work counters (dashboard read).
 */

const ANNOUNCEMENT_WINDOW_DAYS = 7;
const DATABASE_PAGE_SIZE = 10;

function isWithinDays(iso: string, days: number): boolean {
  const time = Date.parse(iso);
  if (Number.isNaN(time)) return false;
  return Date.now() - time <= days * 24 * 60 * 60 * 1000;
}

const LEVEL_TONE: Record<"A" | "B" | "C", string> = {
  A: "bg-tone-rose/12 text-tone-rose border-tone-rose/30",
  B: "bg-tone-amber/12 text-tone-amber border-tone-amber/30",
  C: "bg-tone-sky/12 text-tone-sky border-tone-sky/30",
};

function OwnerAvatar({ name }: { name: string }) {
  return (
    <span
      className="bg-primary/10 text-primary flex size-7 shrink-0 items-center justify-center rounded-full text-xs font-medium"
      aria-hidden="true"
    >
      {name.slice(0, 1)}
    </span>
  );
}

function DatabaseLevelBadge({ level }: { level: "A" | "B" | "C" | null }) {
  const { t } = useTranslation();
  if (level === null) {
    return <span className="text-muted-foreground">—</span>;
  }
  return (
    <Badge variant="outline" className={cn("font-normal", LEVEL_TONE[level])}>
      {t("dbFirst.detail.levelShort", { level })}
    </Badge>
  );
}

export default function WorkspaceHomePage() {
  const { t } = useTranslation();
  const { user } = useSession();
  const announcement = useCurrentAnnouncementQuery(true);
  const home = useHomeQuery(true).data;
  const pendingExecutionOrders = home?.pending_execution_orders ?? [];
  const myGrants = home?.my_grants ?? [];
  const recentOrders = home?.recent_orders ?? [];
  const pager = useCursorPage(DATABASE_PAGE_SIZE);
  const databasesQuery = useDatabasesQuery({
    limit: pager.pageSize,
    after: pager.after === "" ? undefined : pager.after,
  });
  const databases = databasesQuery.data?.items ?? [];
  const hasMoreDatabases = databasesQuery.data?.page.has_more ?? false;
  const publication = announcement.data ?? null;
  const recentAnnouncement =
    publication !== null && isWithinDays(publication.published_at, ANNOUNCEMENT_WINDOW_DAYS)
      ? publication
      : null;

  const todoCards = [
    {
      key: "approval",
      label: t("dbFirst.home.todoApproval"),
      count: home?.pending_approval_count,
      to: "/tickets?tab=approvals",
    },
    {
      key: "execution",
      label: t("dbFirst.home.todoExecution"),
      count: home?.pending_execution_count,
      to: "/tickets?tab=mine&scope=execution",
    },
  ];

  const orderTypeLabel = (type: string): string => {
    switch (type) {
      case "sql_change":
        return t("workOrder.type.sqlChange");
      case "data_export":
        return t("workOrder.type.dataExport");
      default:
        return t("workOrder.type.databaseAccess");
    }
  };

  return (
    <PageLayout data-testid="workspace-page">
      <PageHeader title={t("dbFirst.home.title")} />

      {recentAnnouncement !== null && (
        <Card className="border-primary/30 bg-primary/[0.03]">
          <CardHeader className="flex flex-row items-center justify-between gap-3">
            <CardTitle className="flex items-center gap-2 text-base">
              <Megaphone className="text-primary size-4" aria-hidden="true" />
              {t("dbFirst.home.announcements")}
              <Badge variant="outline" className="bg-tone-amber/12 text-tone-amber border-tone-amber/30 font-normal">
                {t("dbFirst.home.important")}
              </Badge>
            </CardTitle>
            {user?.can_access_admin === true && (
              <Link
                to="/admin/announcements"
                className="text-primary inline-flex items-center gap-1 text-sm hover:underline"
              >
                {t("dbFirst.home.viewAll")}
                <ArrowRight className="size-3.5" aria-hidden="true" />
              </Link>
            )}
          </CardHeader>
          <CardContent>
            <div className="flex flex-col gap-2" data-testid="home-announcement">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-base font-semibold">{recentAnnouncement.revision.title}</span>
                <span className="text-muted-foreground text-xs">
                  {t("dbFirst.home.publishedAt", { time: formatTimestamp(recentAnnouncement.published_at) })}
                </span>
              </div>
              {/* Server-sanitized HTML (sanitizer_policy_version recorded on the revision). */}
              <div
                className="text-muted-foreground prose-sm max-w-3xl text-sm leading-relaxed"
                dangerouslySetInnerHTML={{ __html: recentAnnouncement.revision.sanitized_html }}
              />
            </div>
          </CardContent>
        </Card>
      )}

      <Card className="overflow-hidden">
        <CardHeader className="flex flex-row items-center gap-2">
          <CardTitle className="text-base">{t("dbFirst.home.databases")}</CardTitle>
          <Badge variant="secondary" className="font-normal">
            {databases.length}
          </Badge>
        </CardHeader>
        {databasesQuery.isLoading ? (
          <LoadingState />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("dbFirst.home.colName")}</TableHead>
                <TableHead>{t("dbFirst.home.colEngine")}</TableHead>
                <TableHead>{t("dbFirst.home.colVersion")}</TableHead>
                <TableHead>{t("dbFirst.home.colOwner")}</TableHead>
                <TableHead>{t("dbFirst.home.colLevel")}</TableHead>
                <TableHead>{t("dbFirst.home.colPermission")}</TableHead>
                <TableHead>{t("dbFirst.home.colLastUsed")}</TableHead>
                <TableHead className="text-right">{t("dbFirst.home.colAction")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {databases.map((database) => {
                const ownerName = database.owner?.display_name ?? "—";
                return (
                  <TableRow key={database.id}>
                    <TableCell>
                      <span className="font-medium">{database.name}</span>
                    </TableCell>
                    <TableCell>{databaseEngineLabel(database.engine)}</TableCell>
                    <TableCell className="font-mono text-xs">{database.engine_version ?? "—"}</TableCell>
                    <TableCell>
                      <span className="flex items-center gap-2">
                        <OwnerAvatar name={ownerName} />
                        {ownerName}
                      </span>
                    </TableCell>
                    <TableCell>
                      <DatabaseLevelBadge level={databaseLevel(database.business_level)} />
                    </TableCell>
                    <TableCell>
                      {database.can_query ? (
                        <Badge variant="outline" className="bg-tone-emerald/12 text-tone-emerald border-tone-emerald/30 font-normal">
                          <Check className="size-3" aria-hidden="true" />
                          {t("dbFirst.home.canQuery")}
                        </Badge>
                      ) : (
                        <span className="text-muted-foreground">{t("dbFirst.home.noAccess")}</span>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">
                      {formatTimestamp(database.last_used_at)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="link"
                        size="sm"
                        className="h-auto p-0"
                        nativeButton={false}
                        render={<Link to={`/databases/${database.id}`} />}
                      >
                        {t("dbFirst.home.view")}
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
        <TablePagination
          busy={databasesQuery.isFetching && databasesQuery.isPlaceholderData}
          page={pager.pageNo}
          hasMore={hasMoreDatabases}
          isFirst={pager.pageNo === 1}
          onPrev={pager.goPrev}
          onNext={() => {
            pager.pushCursor(databasesQuery.data?.page.next_cursor ?? null);
          }}
          pageSize={pager.pageSize}
          onPageSizeChange={pager.setPageSize}
          testIdPrefix="home-databases"
          rowsOnPage={databases.length}
        />
      </Card>

      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-3">
          <CardTitle className="text-base">{t("dbFirst.home.todo")}</CardTitle>
          <Link to="/tickets" className="text-primary text-sm hover:underline">
            {t("dbFirst.home.todoAction")}
          </Link>
        </CardHeader>
        <CardContent className="grid gap-3 sm:grid-cols-3">
          {todoCards.map((card) => (
            <Link
              key={card.key}
              to={card.to}
              className="border-border hover:bg-muted/40 flex items-center justify-between rounded-lg border px-4 py-3 transition-colors"
            >
              <span className="text-sm">{card.label}</span>
              <span className="text-lg font-semibold tabular-nums">
                {card.count === undefined ? "—" : t("dbFirst.home.todoCount", { count: card.count })}
              </span>
            </Link>
          ))}
        </CardContent>
      </Card>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card data-testid="home-pending-execution">
          <CardHeader>
            <CardTitle className="text-base">{t("dbFirst.home.pendingExecutionTitle")}</CardTitle>
          </CardHeader>
          <CardContent>
            {pendingExecutionOrders.length === 0 ? (
              <p className="text-muted-foreground text-sm">{t("dbFirst.home.noPendingExecution")}</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {pendingExecutionOrders.map((order) => (
                  <li key={order.id} className="flex items-center justify-between gap-3">
                    <Link to={`/tickets/${order.id}`} className="truncate text-sm hover:underline">
                      {order.display_number ?? "—"}
                      {order.primary_database !== undefined ? ` · ${order.primary_database.name}` : ""}
                    </Link>
                    <Badge variant="outline" className="font-normal">
                      {orderTypeLabel(order.order_type)}
                    </Badge>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card data-testid="home-my-grants">
          <CardHeader>
            <CardTitle className="text-base">{t("dbFirst.home.myGrantsTitle")}</CardTitle>
          </CardHeader>
          <CardContent>
            {myGrants.length === 0 ? (
              <p className="text-muted-foreground text-sm">{t("dbFirst.home.noGrants")}</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {myGrants.map((grant) => (
                  <li key={grant.database_id} className="flex flex-col gap-0.5">
                    <Link to={`/databases/${grant.database_id}`} className="truncate text-sm hover:underline">
                      {grant.name}
                    </Link>
                    <span className="text-muted-foreground text-xs">
                      {t(`dbFirst.home.grantSource.${grant.source}`)}
                      {" · "}
                      {t("dbFirst.home.grantedAt", { time: formatTimestamp(grant.granted_at) })}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <Card data-testid="home-recent-activity">
          <CardHeader>
            <CardTitle className="text-base">{t("dbFirst.home.recentActivityTitle")}</CardTitle>
          </CardHeader>
          <CardContent>
            {recentOrders.length === 0 ? (
              <p className="text-muted-foreground text-sm">{t("dbFirst.home.noRecent")}</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {recentOrders.map((order) => (
                  <li key={order.id} className="flex items-center justify-between gap-3">
                    <Link to={`/tickets/${order.id}`} className="truncate text-sm hover:underline">
                      {order.display_number ?? "—"}
                      {order.primary_database !== undefined ? ` · ${order.primary_database.name}` : ""}
                    </Link>
                    <span className="text-muted-foreground text-xs">
                      {t(`workOrder.state.${order.state}` as never)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </PageLayout>
  );
}
