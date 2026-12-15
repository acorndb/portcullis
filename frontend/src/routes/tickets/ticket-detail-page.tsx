import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { useTranslation } from "react-i18next";
import { ArrowLeft, Check, ChevronDown, X } from "lucide-react";
import type { ApprovalStep, WorkOrderDetail } from "@/api/generated/client-v1/schemas";
import { appToast as toast } from "@/shared/components/shadcn-dashboard/sonner/sonner-08";
import {
  useDecideWorkOrderMutation,
  useDeleteWorkOrderMutation,
  useSubmitWorkOrderMutation,
  useWorkOrderPrecheckResultsQuery,
  useWorkOrderQuery,
} from "@/features/workorders/use-workorders";
import { WorkOrderStateBadge, WorkOrderTypeBadge } from "@/features/workorders/work-order-badges";
import { PageLayout } from "@/shared/components/page-layout";
import { Button } from "@/shared/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/components/ui/card";
import { EmptyState } from "@/shared/components/status/empty-state";
import { LoadingState } from "@/shared/components/status/loading-state";
import { formatTimestamp } from "@/shared/lib/timezones";
import { cn } from "@/shared/lib/utils";

/**
 * Unified work-order detail for every type and state. A draft reopens in the
 * create page; a submitted order shows the frozen SQL, the precheck summary and
 * the approval chain. Per-statement precheck results load on demand.
 */
export default function TicketDetailPage() {
  const { orderId: orderIdParam = "" } = useParams();
  const orderId = Number(orderIdParam);
  const { t } = useTranslation();
  const navigate = useNavigate();
  const orderQuery = useWorkOrderQuery(orderId);
  const submitMutation = useSubmitWorkOrderMutation();
  const deleteMutation = useDeleteWorkOrderMutation();
  const decideMutation = useDecideWorkOrderMutation();
  const [comment, setComment] = useState("");
  const [showDetails, setShowDetails] = useState(false);
  const precheckQuery = useWorkOrderPrecheckResultsQuery(orderId, showDetails);

  if (orderQuery.isLoading) {
    return (
      <PageLayout data-testid="ticket-detail-page">
        <LoadingState variant="page" />
      </PageLayout>
    );
  }
  if (orderQuery.isError || orderQuery.data === undefined) {
    return (
      <PageLayout data-testid="ticket-detail-page">
        <EmptyState title={t("workOrder.notFound")} />
      </PageLayout>
    );
  }

  const order = orderQuery.data;
  const precheckRuns = precheckQuery.data?.results ?? [];
  const latestRun =
    precheckRuns.length === 0 ? undefined : precheckRuns[precheckRuns.length - 1];
  const latestStatements = latestRun === undefined ? [] : latestRun.statements;

  return (
    <PageLayout data-testid="ticket-detail-page">
      <header className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex flex-col gap-1.5">
          <div className="flex items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              className="-ml-2 h-7 px-2"
              nativeButton={false}
              render={<Link to="/tickets" />}
            >
              <ArrowLeft className="size-4" aria-hidden="true" />
              {t("dbFirst.detail.back")}
            </Button>
          </div>
          <h1 className="text-xl font-semibold">{order.display_number ?? t("workOrder.state.draft")}</h1>
          <div className="text-muted-foreground flex flex-wrap items-center gap-2 text-xs">
            <WorkOrderTypeBadge orderType={order.order_type} sqlKind={order.sql_kind} />
            <WorkOrderStateBadge state={order.state} />
            {order.databases[0] !== undefined && (
              <span>
                {order.databases[0].name} · {order.databases[0].engine}
              </span>
            )}
            <span>{t("dbFirst.exportTicket.submittedAt", { time: formatTimestamp(order.created_at) })}</span>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {order.actions.includes("edit") && (
            <Button nativeButton={false} render={<Link to={`/tickets/new?draft=${order.id}`} />}>
              {t("dbFirst.tickets.draftContinue")}
            </Button>
          )}
          {order.actions.includes("submit") && (
            <Button
              disabled={submitMutation.isPending}
              onClick={() => {
                submitMutation.mutate(order.id, {
                  onSuccess: () => {
                    toast.success(t("workOrder.submitted"));
                    void navigate(`/tickets/${order.id}`);
                  },
                });
              }}
            >
              {t("dbFirst.create.submit")}
            </Button>
          )}
          {order.actions.includes("delete") && (
            <Button
              variant="outline"
              disabled={deleteMutation.isPending}
              onClick={() => {
                deleteMutation.mutate(order.id, {
                  onSuccess: () => {
                    toast.success(t("workOrder.deleted"));
                    void navigate("/tickets");
                  },
                });
              }}
            >
              {t("workOrder.deleteDraft")}
            </Button>
          )}
          {order.actions.includes("approve") && (
            <Button
              disabled={decideMutation.isPending}
              onClick={() => {
                decideMutation.mutate(
                  { id: order.id, decision: "approved", comment: comment || undefined },
                  { onSuccess: () => { setComment(""); } },
                );
              }}
            >
              <Check className="size-4" aria-hidden="true" />
              {t("workOrder.approve")}
            </Button>
          )}
          {order.actions.includes("reject") && (
            <Button
              variant="destructive"
              disabled={decideMutation.isPending}
              onClick={() => {
                decideMutation.mutate(
                  { id: order.id, decision: "rejected", comment: comment || undefined },
                  { onSuccess: () => { setComment(""); } },
                );
              }}
            >
              <X className="size-4" aria-hidden="true" />
              {t("workOrder.reject")}
            </Button>
          )}
        </div>
      </header>

      <div className="grid gap-5 xl:grid-cols-12">
        <div className="flex min-w-0 flex-col gap-5 xl:col-span-8">
          <InfoCard order={order} />

          {order.sql_text !== undefined && order.sql_text !== "" && (
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("workOrder.sqlTitle")}</CardTitle>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                <pre className="bg-muted/30 overflow-auto rounded-md p-3 font-mono text-xs leading-relaxed">
                  {order.sql_text}
                </pre>
                {order.review !== undefined ? (
                  <ReviewBlock order={order} onToggleDetails={() => { setShowDetails(true); }} showDetails={showDetails} />
                ) : (
                  <p className="text-muted-foreground text-sm">{t("workOrder.noPrecheck")}</p>
                )}
                {showDetails && (
                  <div className="flex flex-col gap-2">
                    {precheckQuery.isLoading && <LoadingState />}
                    {latestStatements.map((statement) => (
                      <div key={statement.statement_ordinal} className="rounded-md border p-3">
                        <div className="flex items-center gap-2 text-xs">
                          <span className="font-mono">#{statement.statement_ordinal}</span>
                          <span className="text-muted-foreground uppercase">{statement.statement_kind}</span>
                          {statement.blocked && <span className="text-destructive">{t("dbFirst.create.warn")}</span>}
                        </div>
                        {statement.findings.length === 0 ? (
                          <p className="text-muted-foreground mt-1 text-xs">{t("workOrder.noFinding")}</p>
                        ) : (
                          <ul className="mt-2 flex flex-col gap-1 text-xs">
                            {statement.findings.map((finding) => (
                              <li key={finding.id}>
                                <span className="font-medium">{finding.title}</span>
                                <span className="text-muted-foreground"> · {finding.message}</span>
                              </li>
                            ))}
                          </ul>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </CardContent>
            </Card>
          )}

          {order.export !== undefined && (
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("dbFirst.exportTicket.file")}</CardTitle>
              </CardHeader>
              <CardContent className="text-sm">
                <p className="font-mono text-xs">{order.export.file_name}</p>
                <p className="text-muted-foreground text-xs">
                  {t("dbFirst.exportTicket.fileMeta", {
                    rows: order.export.row_count,
                    size: `${String(order.export.size_bytes)} B`,
                  })}
                </p>
              </CardContent>
            </Card>
          )}

          {order.actions.includes("approve") && (
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("workOrder.comment")}</CardTitle>
              </CardHeader>
              <CardContent>
                <textarea
                  className="border-input bg-background min-h-20 w-full rounded-md border p-2 text-sm"
                  value={comment}
                  onChange={(event) => {
                    setComment(event.target.value);
                  }}
                />
              </CardContent>
            </Card>
          )}
        </div>

        <div className="flex flex-col gap-5 xl:col-span-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("dbFirst.exportTicket.approvalProgress")}</CardTitle>
            </CardHeader>
            <CardContent>
              {order.approval_steps.length === 0 ? (
                <p className="text-muted-foreground text-sm">{t("workOrder.noPrecheck")}</p>
              ) : (
                <ol className="flex flex-col gap-4">
                  {order.approval_steps.map((step) => (
                    <StepRow key={step.position} step={step} />
                  ))}
                </ol>
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </PageLayout>
  );
}

function InfoCard({ order }: { order: WorkOrderDetail }) {
  const { t } = useTranslation();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t("dbFirst.detailInfo.title")}</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-x-8 gap-y-2 text-sm sm:grid-cols-2">
        <Row label={t("dbFirst.detailInfo.type")} value={typeLabel(t, order)} />
        <Row
          label={t("dbFirst.detailInfo.database")}
          value={order.databases[0] !== undefined ? `${order.databases[0].name} · ${order.databases[0].engine}` : "—"}
        />
        <Row label={t("dbFirst.tickets.colSubmitter")} value={order.submitter_display_name || order.submitter_username} />
        <Row label={t("dbFirst.create.reason")} value={order.reason || "—"} />
        <Row
          label={t("dbFirst.detailInfo.expectedAt")}
          value={order.scheduled_at !== undefined ? formatTimestamp(order.scheduled_at) : t("dbFirst.create.immediate")}
        />
      </CardContent>
    </Card>
  );
}

function ReviewBlock({
  order,
  showDetails,
  onToggleDetails,
}: {
  order: WorkOrderDetail;
  showDetails: boolean;
  onToggleDetails: () => void;
}) {
  const { t } = useTranslation();
  const review = order.review;
  if (review === undefined) return null;
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm">
        {t("workOrder.reviewSummary", {
          total: review.statement_count,
          blocking: review.blocking_count,
          warnings: review.warning_count,
        })}
      </p>
      {review.hints.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {review.hints.map((hint) => (
            <span key={hint} className="bg-muted rounded-full px-2 py-0.5 text-xs">
              {hint}
            </span>
          ))}
        </div>
      )}
      <Button
        variant="outline"
        size="sm"
        className="w-fit"
        onClick={onToggleDetails}
        disabled={showDetails}
      >
        <ChevronDown className={cn("size-4", showDetails && "rotate-180")} aria-hidden="true" />
        {t("workOrder.precheckDetail")}
      </Button>
    </div>
  );
}

function StepRow({ step }: { step: ApprovalStep }) {
  const { t } = useTranslation();
  const decider = step.decided_by_display_name;
  const actorNames = step.actors.map((actor) => actor.display_name || actor.username).join("、");
  const tone =
    step.state === "approved" ? "bg-tone-emerald" : step.state === "rejected" ? "bg-tone-rose" : "bg-tone-amber";
  const decidedLabel =
    step.state === "pending"
      ? t("workOrder.stepState.pending")
      : step.decided_at !== undefined
        ? t("dbFirst.exportTicket.stepApproved", { time: formatTimestamp(step.decided_at) })
        : "";
  return (
    <li className="flex gap-3">
      <span className={cn("mt-1 size-2.5 shrink-0 rounded-full", tone)} aria-hidden="true" />
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="text-sm font-medium">
          {t(`workOrder.stepState.${step.state}`, { defaultValue: step.state })}
          {actorNames !== "" && ` · ${actorNames}`}
          {decider !== undefined && decider !== "" && ` · ${decider}`}
        </span>
        {decidedLabel !== "" && (
          <span className="text-muted-foreground text-xs">{decidedLabel}</span>
        )}
        {step.comment !== undefined && step.comment !== "" && (
          <span className="text-muted-foreground text-xs">“{step.comment}”</span>
        )}
      </div>
    </li>
  );
}

function typeLabel(
  t: (key: string) => string,
  order: WorkOrderDetail,
): string {
  if (order.order_type === "data_export") return t("dbFirst.tickets.typeExport");
  if (order.sql_kind === "ddl") return t("dbFirst.tickets.typeDdl");
  if (order.sql_kind === "dml") return t("dbFirst.tickets.typeDml");
  return t("workOrder.type.sqlChange");
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-4">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className="text-right">{value}</dd>
    </div>
  );
}
