import { useTranslation } from "react-i18next";
import { Badge } from "@/shared/components/ui/badge";
import { cn } from "@/shared/lib/utils";

/**
 * Type and state chips for the /api/v1 work-order read model. Drafts have no
 * sql_kind until the first precheck, so the type falls back to the generic
 * SQL-change label.
 */

export function WorkOrderTypeBadge({ orderType, sqlKind }: { orderType: string; sqlKind?: string }) {
  const { t } = useTranslation();
  if (orderType === "data_export") {
    return (
      <Badge variant="outline" className="border-tone-sky/30 bg-tone-sky/12 text-tone-sky font-normal">
        {t("dbFirst.tickets.typeExport")}
      </Badge>
    );
  }
  if (sqlKind === "ddl") {
    return (
      <Badge variant="outline" className="border-tone-violet/30 bg-tone-violet/12 text-tone-violet font-normal">
        {t("dbFirst.tickets.typeDdl")}
      </Badge>
    );
  }
  if (sqlKind === "dml") {
    return (
      <Badge variant="outline" className="border-tone-emerald/30 bg-tone-emerald/12 text-tone-emerald font-normal">
        {t("dbFirst.tickets.typeDml")}
      </Badge>
    );
  }
  return (
    <Badge variant="outline" className="font-normal">
      {t("workOrder.type.sqlChange")}
    </Badge>
  );
}

const STATE_TONE: Record<string, string> = {
  draft: "text-muted-foreground",
  pending_approval: "border-tone-amber/30 bg-tone-amber/12 text-tone-amber",
  pending_execution: "border-tone-sky/30 bg-tone-sky/12 text-tone-sky",
  executing: "border-tone-indigo/30 bg-tone-indigo/12 text-tone-indigo",
  completed: "border-tone-emerald/30 bg-tone-emerald/12 text-tone-emerald",
  rejected: "border-tone-rose/30 bg-tone-rose/12 text-tone-rose",
};

export function WorkOrderStateBadge({ state }: { state: string }) {
  const { t } = useTranslation();
  return (
    <Badge variant="outline" className={cn("font-normal", STATE_TONE[state])}>
      {t(`workOrder.state.${state}`, { defaultValue: state })}
    </Badge>
  );
}
