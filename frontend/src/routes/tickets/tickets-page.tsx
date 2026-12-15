import { Link, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { Plus } from "lucide-react";
import type { WorkOrderSummary } from "@/api/generated/client-v1/schemas";
import { useWorkOrdersQuery } from "@/features/workorders/use-workorders";
import { WorkOrderStateBadge, WorkOrderTypeBadge } from "@/features/workorders/work-order-badges";
import { PageHeader, PageLayout } from "@/shared/components/page-layout";
import { Button } from "@/shared/components/ui/button";
import { Badge } from "@/shared/components/ui/badge";
import { Tabs, TabsList, TabsTrigger } from "@/shared/components/ui/tabs";
import { TablePagination } from "@/shared/components/ui/table-pagination";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/shared/components/ui/table";
import { EmptyState } from "@/shared/components/status/empty-state";
import { LoadingState } from "@/shared/components/status/loading-state";
import { useCursorPage } from "@/shared/lib/cursor-page";
import { formatTimestamp } from "@/shared/lib/timezones";

/**
 * Unified work-order management page backed by /api/v1/work-orders. Drafts are
 * ordinary rows in state=draft: they have no display number and their action
 * opens the create page in edit mode.
 */

type TicketTab = "mine" | "approvals";
type TicketType = "all" | "ddl" | "dml" | "export";

const TABS: TicketTab[] = ["mine", "approvals"];

function parseTab(raw: string | null): TicketTab {
  return TABS.find((tab) => tab === raw) ?? "mine";
}

function parseType(raw: string | null): TicketType {
  switch (raw) {
    case "ddl":
    case "dml":
    case "export":
      return raw;
    default:
      return "all";
  }
}

function OrderTable({ orders, empty }: { orders: WorkOrderSummary[]; empty: string }) {
  const { t } = useTranslation();
  if (orders.length === 0) {
    return <EmptyState title={empty} />;
  }
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("dbFirst.tickets.colNumber")}</TableHead>
          <TableHead>{t("dbFirst.tickets.colType")}</TableHead>
          <TableHead>{t("dbFirst.tickets.colDatabase")}</TableHead>
          <TableHead>{t("dbFirst.tickets.colEngine")}</TableHead>
          <TableHead>{t("dbFirst.tickets.colSubmitter")}</TableHead>
          <TableHead>{t("dbFirst.tickets.colCreated")}</TableHead>
          <TableHead>{t("dbFirst.tickets.colState")}</TableHead>
          <TableHead className="text-right">{t("dbFirst.tickets.colOps")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {orders.map((order) => (
          <TableRow key={order.id}>
            <TableCell className="font-mono text-xs">{order.display_number ?? "—"}</TableCell>
            <TableCell>
              <WorkOrderTypeBadge orderType={order.order_type} sqlKind={order.sql_kind} />
            </TableCell>
            <TableCell>{order.primary_database?.name ?? t("dbFirst.tickets.noDatabase")}</TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {order.primary_database?.engine ?? t("dbFirst.tickets.noDatabase")}
            </TableCell>
            <TableCell>{order.submitter_display_name || order.submitter_username || "—"}</TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {formatTimestamp(order.created_at)}
            </TableCell>
            <TableCell>
              <WorkOrderStateBadge state={order.state} />
            </TableCell>
            <TableCell className="text-right">
              <Button
                variant="link"
                size="sm"
                className="h-auto p-0"
                nativeButton={false}
                render={
                  <Link
                    to={
                      order.state === "draft"
                        ? `/tickets/new?draft=${order.id}`
                        : `/tickets/${order.id}`
                    }
                  />
                }
              >
                {order.state === "draft"
                  ? t("dbFirst.tickets.draftContinue")
                  : t("dbFirst.tickets.view")}
              </Button>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

export default function TicketsPage() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const tab = parseTab(params.get("tab"));
  const type = parseType(params.get("type"));
  const pager = useCursorPage(20);

  const query = useWorkOrdersQuery({
    scope: tab,
    limit: pager.pageSize,
    after: pager.after || undefined,
    order_type: type === "export" ? "data_export" : undefined,
    sql_kind: type === "ddl" || type === "dml" ? type : undefined,
  });
  const orders = query.data?.items ?? [];
  const hasMore = query.data?.page.has_more ?? false;
  const nextCursor = query.data?.page.next_cursor;

  const setTab = (next: TicketTab) => {
    const updated = new URLSearchParams(params);
    updated.set("tab", next);
    setParams(updated, { replace: true });
    pager.reset();
  };
  const setType = (next: TicketType) => {
    const updated = new URLSearchParams(params);
    if (next === "all") updated.delete("type");
    else updated.set("type", next);
    setParams(updated, { replace: true });
    pager.reset();
  };

  return (
    <PageLayout data-testid="tickets-page">
      <PageHeader
        title={t("dbFirst.tickets.title")}
        actions={
          <Button nativeButton={false} render={<Link to="/tickets/new" />}>
            <Plus className="size-4" aria-hidden="true" />
            {t("dbFirst.tickets.create")}
          </Button>
        }
      />

      <Tabs
        value={tab}
        onValueChange={(next: string) => {
          setTab(parseTab(next));
        }}
      >
        <TabsList className="flex w-full justify-start overflow-x-auto overflow-y-hidden">
          <TabsTrigger value="mine">
            {t("dbFirst.tickets.tabMine")}
            <Badge variant="secondary" className="ml-2 h-4 px-1.5 text-[10px] font-normal">
              {orders.length}
            </Badge>
          </TabsTrigger>
          <TabsTrigger value="approvals">{t("dbFirst.tickets.tabApprovals")}</TabsTrigger>
        </TabsList>
      </Tabs>

      {tab === "mine" && (
        <div className="flex flex-wrap gap-2">
          {(["all", "ddl", "dml", "export"] as TicketType[]).map((candidate) => (
            <Button
              key={candidate}
              variant={type === candidate ? "default" : "outline"}
              size="sm"
              onClick={() => {
                setType(candidate);
              }}
            >
              {candidate === "all"
                ? t("dbFirst.tickets.allTypes")
                : candidate === "ddl"
                  ? t("dbFirst.tickets.typeDdl")
                  : candidate === "dml"
                    ? t("dbFirst.tickets.typeDml")
                    : t("dbFirst.tickets.typeExport")}
            </Button>
          ))}
        </div>
      )}

      <div className="overflow-hidden rounded-xl border">
        {query.isLoading ? (
          <LoadingState />
        ) : query.isError ? (
          <EmptyState title={t("workOrder.loadFailed")} />
        ) : (
          <OrderTable orders={orders} empty={t("dbFirst.tickets.empty")} />
        )}
        <TablePagination
          page={pager.pageNo}
          hasMore={hasMore}
          isFirst={pager.pageNo === 1}
          onPrev={pager.goPrev}
          onNext={() => {
            pager.pushCursor(nextCursor ?? null);
          }}
          pageSize={pager.pageSize}
          onPageSizeChange={pager.setPageSize}
          busy={query.isFetching}
          rowsOnPage={orders.length}
          testIdPrefix="tickets"
        />
      </div>
    </PageLayout>
  );
}
