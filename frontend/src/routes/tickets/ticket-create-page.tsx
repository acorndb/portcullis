import { useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { ArrowLeft, Check, Play, TriangleAlert } from "lucide-react";
import type {
  DatabaseSummary,
  PrecheckStatement,
  WorkOrderDetail,
} from "@/api/generated/client-v1/schemas";
import { appToast as toast } from "@/shared/components/shadcn-dashboard/sonner/sonner-08";
import {
  useCreateWorkOrderMutation,
  usePrecheckWorkOrderMutation,
  useSubmitWorkOrderMutation,
  useUpdateWorkOrderMutation,
  useWorkOrderDatabaseOptions,
  useWorkOrderQuery,
} from "@/features/workorders/use-workorders";
import { NativeSelect } from "@/shared/components/native-select";
import { PageHeader, PageLayout } from "@/shared/components/page-layout";
import { Badge } from "@/shared/components/ui/badge";
import { Button } from "@/shared/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/components/ui/card";
import { EmptyState } from "@/shared/components/status/empty-state";
import { LoadingState } from "@/shared/components/status/loading-state";
import { cn } from "@/shared/lib/utils";

/**
 * Work-order creation and draft editing. Every save creates or updates a
 * state=draft order; "运行预审" also saves the draft (the review result must
 * match the stored SQL), and submission freezes the latest run.
 */

type OrderType = "ddl" | "dml" | "export";

function detectKind(sql: string): "ddl" | "dml" {
  return /^\s*(alter|create|drop|truncate|rename)\b/i.test(sql) ? "ddl" : "dml";
}

function toScheduledAt(timing: "immediate" | "scheduled", raw: string): string | undefined {
  if (timing !== "scheduled" || raw === "") return undefined;
  const parsed = new Date(raw);
  if (Number.isNaN(parsed.getTime())) return undefined;
  return parsed.toISOString();
}

function initialOrderType(order: WorkOrderDetail | undefined, fallback: OrderType): OrderType {
  if (order === undefined) return fallback;
  if (order.order_type === "data_export") return "export";
  return order.sql_kind === "dml" ? "dml" : "ddl";
}

export default function TicketCreatePage() {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const draftIdParam = params.get("draft");
  const draftId = draftIdParam === null ? null : Number(draftIdParam);
  const databasesQuery = useWorkOrderDatabaseOptions();
  const draftQuery = useWorkOrderQuery(draftId ?? 0, draftId !== null);

  if (draftId !== null && (draftQuery.isPending || databasesQuery.isPending)) {
    return (
      <PageLayout data-testid="ticket-create-page">
        <LoadingState variant="page" />
      </PageLayout>
    );
  }
  if (draftId !== null && draftQuery.isError) {
    return (
      <PageLayout data-testid="ticket-create-page">
        <EmptyState title={t("workOrder.draftLoadFailed")} />
      </PageLayout>
    );
  }

  return (
    <TicketForm
      draftId={draftId}
      initial={draftQuery.data}
      databases={databasesQuery.data ?? []}
      defaultType={params.get("type") === "export" ? "export" : "ddl"}
      defaultDatabaseId={
        params.get("database") === null ? null : Number(params.get("database"))
      }
    />
  );
}

function TicketForm({
  draftId: initialDraftId,
  initial,
  databases,
  defaultType,
  defaultDatabaseId,
}: {
  draftId: number | null;
  initial: WorkOrderDetail | undefined;
  databases: DatabaseSummary[];
  defaultType: OrderType;
  defaultDatabaseId: number | null;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const createMutation = useCreateWorkOrderMutation();
  const updateMutation = useUpdateWorkOrderMutation();
  const precheckMutation = usePrecheckWorkOrderMutation();
  const submitMutation = useSubmitWorkOrderMutation();

  const [draftId, setDraftId] = useState<number | null>(initialDraftId);
  const [draftVersion, setDraftVersion] = useState(initial?.version ?? 1);
  const [databaseId, setDatabaseId] = useState<number | null>(
    initial?.databases[0]?.id ?? defaultDatabaseId,
  );
  const [orderType, setOrderType] = useState<OrderType>(initialOrderType(initial, defaultType));
  const [reason, setReason] = useState(initial?.reason ?? "");
  const [timing, setTiming] = useState<"immediate" | "scheduled">(
    initial?.scheduled_at !== undefined ? "scheduled" : "immediate",
  );
  const [scheduledFor, setScheduledFor] = useState(
    initial?.scheduled_at !== undefined ? initial.scheduled_at.slice(0, 16) : "",
  );
  const [sql, setSql] = useState(initial?.sql_text ?? "");
  const [statements, setStatements] = useState<PrecheckStatement[] | null>(null);
  const [blocking, setBlocking] = useState(0);
  const [warnings, setWarnings] = useState(0);

  const effectiveDatabaseId = databaseId ?? databases[0]?.id ?? null;
  const detected = detectKind(sql);

  const draftBody = (databaseIdValue: number) => ({
    order_type: orderType === "export" ? "data_export" : "sql_change",
    database_id: databaseIdValue,
    reason: reason.trim() === "" ? undefined : reason,
    sql_text: sql.trim() === "" ? undefined : sql,
    scheduled_at: toScheduledAt(timing, scheduledFor),
  });

  const ensureDraft = async (): Promise<{ id: number }> => {
    if (effectiveDatabaseId === null) {
      throw new Error(t("workOrder.noDatabase"));
    }
    if (draftId === null) {
      const order = await createMutation.mutateAsync(draftBody(effectiveDatabaseId));
      setDraftId(order.id);
      setDraftVersion(order.version);
      return { id: order.id };
    }
    const order = await updateMutation.mutateAsync({
      id: draftId,
      version: draftVersion,
      body: draftBody(effectiveDatabaseId),
    });
    setDraftVersion(order.version);
    return { id: order.id };
  };

  const runPrecheck = async (): Promise<void> => {
    if (sql.trim() === "") {
      toast.error(t("dbFirst.create.noSql"));
      return;
    }
    try {
      const draft = await ensureDraft();
      const result = await precheckMutation.mutateAsync({ id: draft.id, sqlText: sql });
      setStatements(result.statements);
      setBlocking(result.summary.blocking_count);
      setWarnings(result.summary.warning_count);
      if (orderType !== "export") {
        setOrderType(detected);
      }
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("workOrder.precheckFailed"));
    }
  };

  const saveDraft = async (): Promise<void> => {
    try {
      const draft = await ensureDraft();
      const updated = new URLSearchParams();
      updated.set("draft", String(draft.id));
      void navigate(`/tickets/new?${updated.toString()}`, { replace: true });
      toast.success(t("workOrder.savedDraft"));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("workOrder.savedDraft"));
    }
  };

  const submit = async (): Promise<void> => {
    try {
      const draft = await ensureDraft();
      await submitMutation.mutateAsync(draft.id);
      toast.success(t("workOrder.submitted"));
      void navigate(`/tickets/${draft.id}`);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("workOrder.submitFailed"));
    }
  };

  const busy =
    createMutation.isPending ||
    updateMutation.isPending ||
    precheckMutation.isPending ||
    submitMutation.isPending;

  const passing = statements?.filter((item) => item.findings.length === 0).length ?? 0;

  return (
    <PageLayout data-testid="ticket-create-page">
      <PageHeader
        title={t("dbFirst.create.title")}
        description={t("dbFirst.create.subtitle")}
        actions={
          <Button variant="ghost" size="sm" nativeButton={false} render={<Link to="/tickets" />}>
            <ArrowLeft className="size-4" aria-hidden="true" />
            {t("dbFirst.detail.back")}
          </Button>
        }
      />

      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("dbFirst.create.info")}</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="flex flex-col gap-1.5 text-sm">
              <span className="font-medium">{t("dbFirst.create.database")}</span>
              <NativeSelect
                value={effectiveDatabaseId === null ? "" : String(effectiveDatabaseId)}
                disabled={databases.length === 0}
                onChange={(event) => {
                  setDatabaseId(event.target.value === "" ? null : Number(event.target.value));
                }}
              >
                {databases.length === 0 ? (
                  <option value="">{t("workOrder.noDatabase")}</option>
                ) : (
                  databases.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name} · {item.engine}
                    </option>
                  ))
                )}
              </NativeSelect>
            </label>
            <label className="flex flex-col gap-1.5 text-sm">
              <span className="font-medium">{t("dbFirst.create.type")}</span>
              <NativeSelect
                value={orderType}
                onChange={(event) => {
                  setOrderType(event.target.value as OrderType);
                }}
              >
                <option value="ddl">{t("dbFirst.tickets.typeDdl")}</option>
                <option value="dml">{t("dbFirst.tickets.typeDml")}</option>
                <option value="export">{t("dbFirst.tickets.typeExport")}</option>
              </NativeSelect>
              {sql.trim() !== "" && orderType !== "export" && (
                <span className="text-muted-foreground text-xs">
                  {t("dbFirst.create.detectedHint", {
                    type: detected === "ddl" ? t("dbFirst.tickets.typeDdl") : t("dbFirst.tickets.typeDml"),
                  })}
                </span>
              )}
            </label>
          </div>

          <label className="flex flex-col gap-1.5 text-sm">
            <span className="font-medium">{t("dbFirst.create.reason")}</span>
            <textarea
              value={reason}
              onChange={(event) => {
                setReason(event.target.value);
              }}
              rows={3}
              className="border-input bg-background rounded-md border px-3 py-2 text-sm"
              placeholder={t("dbFirst.create.reasonPlaceholder")}
            />
          </label>

          <div className="flex flex-col gap-2">
            <span className="text-sm font-medium">{t("dbFirst.create.timing")}</span>
            <div className="grid gap-2 sm:grid-cols-2">
              {(["immediate", "scheduled"] as const).map((value) => (
                <button
                  key={value}
                  type="button"
                  onClick={() => {
                    setTiming(value);
                  }}
                  className={cn(
                    "rounded-lg border px-4 py-3 text-left text-sm",
                    timing === value ? "border-primary bg-primary/5" : "border-border",
                  )}
                >
                  <span className="font-medium">
                    {value === "immediate" ? t("dbFirst.create.immediate") : t("dbFirst.create.scheduled")}
                  </span>
                  <span className="text-muted-foreground mt-1 block text-xs">
                    {value === "immediate" ? t("dbFirst.create.immediateHint") : t("dbFirst.create.scheduledHint")}
                  </span>
                </button>
              ))}
            </div>
            {timing === "scheduled" && (
              <input
                type="datetime-local"
                value={scheduledFor}
                onChange={(event) => {
                  setScheduledFor(event.target.value);
                }}
                className="border-input bg-background h-9 w-fit rounded-md border px-2 text-sm"
              />
            )}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-2">
          <CardTitle className="text-base">SQL</CardTitle>
          {orderType !== "export" && (
            <Badge variant="outline" className="font-normal">
              {detected === "ddl" ? t("dbFirst.tickets.typeDdl") : t("dbFirst.tickets.typeDml")}
            </Badge>
          )}
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          <textarea
            value={sql}
            onChange={(event) => {
              setSql(event.target.value);
            }}
            rows={8}
            spellCheck={false}
            className="bg-muted/30 w-full resize-y rounded-md border p-3 font-mono text-xs leading-relaxed outline-none"
            placeholder={t("dbFirst.create.sqlPlaceholder")}
          />
          <div className="flex items-center gap-2">
            <Button variant="outline" size="sm" disabled={busy} onClick={() => void runPrecheck()}>
              <Play className="size-3.5" aria-hidden="true" />
              {t("dbFirst.create.precheck")}
            </Button>
            <span className="text-muted-foreground text-xs">{t("dbFirst.create.precheckHint")}</span>
          </div>
        </CardContent>
      </Card>

      {statements !== null && (
        <Card>
          <CardHeader className="flex flex-row items-center justify-between gap-2">
            <CardTitle className="text-base">{t("dbFirst.create.precheckResult")}</CardTitle>
            <span className="text-muted-foreground text-xs">
              {t("dbFirst.create.precheckSummary", {
                total: statements.length,
                pass: passing,
                warn: warnings,
              })}
            </span>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-4 text-xs">
              <span>{t("dbFirst.create.summaryAll", { count: statements.length })}</span>
              <span className="text-tone-emerald">{t("dbFirst.create.summaryPass", { count: passing })}</span>
              <span className="text-tone-amber">{t("dbFirst.create.summaryWarn", { count: warnings })}</span>
              <span className="text-muted-foreground">{t("dbFirst.create.summaryBlock", { count: blocking })}</span>
            </div>
            {statements.map((statement) => (
              <div key={statement.statement_ordinal} className="border-border flex flex-col gap-1 rounded-lg border p-3">
                <div className="flex items-center gap-2">
                  <span className="text-muted-foreground font-mono text-xs">{statement.statement_ordinal}</span>
                  <Badge variant="outline" className="font-normal">
                    {statement.statement_kind === "ddl" ? t("dbFirst.tickets.typeDdl") : t("dbFirst.tickets.typeDml")}
                  </Badge>
                  {statement.blocked ? (
                    <Badge variant="outline" className="border-tone-rose/30 bg-tone-rose/12 text-tone-rose font-normal">
                      <TriangleAlert className="size-3" aria-hidden="true" />
                      {t("dbFirst.create.summaryBlock", { count: blocking })}
                    </Badge>
                  ) : statement.findings.length === 0 ? (
                    <Badge
                      variant="outline"
                      className="border-tone-emerald/30 bg-tone-emerald/12 text-tone-emerald font-normal"
                    >
                      <Check className="size-3" aria-hidden="true" />
                      {t("dbFirst.create.pass")}
                    </Badge>
                  ) : (
                    <Badge variant="outline" className="border-tone-amber/30 bg-tone-amber/12 text-tone-amber font-normal">
                      <TriangleAlert className="size-3" aria-hidden="true" />
                      {t("dbFirst.create.warn")}
                    </Badge>
                  )}
                </div>
                {statement.findings.length === 0 ? (
                  <p className="text-muted-foreground text-xs">{t("dbFirst.create.passHint")}</p>
                ) : (
                  <ul className="text-muted-foreground flex flex-col gap-1 text-xs">
                    {statement.findings.map((finding) => (
                      <li key={finding.id}>
                        <span className="text-foreground font-medium">{finding.title}</span> · {finding.message}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ))}
          </CardContent>
        </Card>
      )}

      <div className="flex flex-wrap items-center justify-end gap-2">
        <Button variant="outline" disabled={busy} onClick={() => void saveDraft()}>
          {t("dbFirst.create.saveDraft")}
        </Button>
        <Button disabled={busy} onClick={() => void submit()}>
          {t("dbFirst.create.submit")}
        </Button>
      </div>
    </PageLayout>
  );
}
