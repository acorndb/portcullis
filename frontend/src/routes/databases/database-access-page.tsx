import { useState } from "react";
import { Link, useParams } from "react-router";
import { useTranslation } from "react-i18next";
import { Settings, UserPlus } from "lucide-react";
import type { DatabaseMember } from "@/api/generated/client-v1/schemas";
import { appToast as toast } from "@/shared/components/shadcn-dashboard/sonner/sonner-08";
import { useSession } from "@/features/auth/session-provider";
import { useUsers } from "@/features/admin/use-admin-identity";
import {
  useDatabaseMembersQuery,
  useDatabaseQuery,
  useGrantDatabaseMemberMutation,
  useRevokeDatabaseMemberMutation,
} from "@/features/databases/use-databases";
import { databaseEngineLabel } from "@/features/databases/formatters";
import { PageLayout } from "@/shared/components/page-layout";
import { Badge } from "@/shared/components/ui/badge";
import { Button } from "@/shared/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/shared/components/ui/dialog";
import { Input } from "@/shared/components/ui/input";
import { ScrollArea } from "@/shared/components/ui/scroll-area";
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
import { formatTimestamp } from "@/shared/lib/timezones";
import { cn } from "@/shared/lib/utils";

/**
 * Database owner & member grants from /api/v1/databases/{id}/members. Revoking
 * a grant is admin-guarded server-side; creator/owner rows are intrinsic and
 * stay non-revocable. Granting a new member needs a user picker, which moves to
 * the user directory surface in the next batch.
 */
export default function DatabaseAccessPage() {
  const { t } = useTranslation();
  const { databaseId: databaseIdParam = "" } = useParams();
  const databaseId = Number(databaseIdParam);
  const { user } = useSession();
  const detailQuery = useDatabaseQuery(databaseId);
  const membersQuery = useDatabaseMembersQuery(databaseId, detailQuery.data !== undefined);
  const revokeMutation = useRevokeDatabaseMemberMutation(databaseId);
  const grantMutation = useGrantDatabaseMemberMutation(databaseId);
  const [confirming, setConfirming] = useState<number | null>(null);
  const [grantOpen, setGrantOpen] = useState(false);
  const [userSearch, setUserSearch] = useState("");
  const [selectedUser, setSelectedUser] = useState<number | null>(null);
  const usersQuery = useUsers(grantOpen && user?.can_access_admin === true, {
    limit: 50,
    q: userSearch.trim() === "" ? undefined : userSearch.trim(),
  });

  if (detailQuery.isLoading) {
    return (
      <PageLayout data-testid="database-access-page">
        <LoadingState variant="page" />
      </PageLayout>
    );
  }
  if (detailQuery.isError || detailQuery.data === undefined) {
    return (
      <PageLayout>
        <EmptyState title={t("dbFirst.exportTicket.notFound")} />
      </PageLayout>
    );
  }

  const database = detailQuery.data.database;
  const members = membersQuery.data?.items ?? [];
  const owner = membersQuery.data?.owner ?? database.owner;
  const isAdmin = user?.can_access_admin === true;
  const engine = databaseEngineLabel(database.engine);
  const candidates = (usersQuery.data?.items ?? []).filter(
    (candidate) => !members.some((member) => member.user_id === candidate.id),
  );
  const sourceLabel: Record<string, string> = {
    creator: t("dbFirst.detail.memberSourceCreator"),
    owner: t("dbFirst.detail.memberSourceOwner"),
    admin: t("dbFirst.detail.memberSourceAdmin"),
  };

  const revoke = (member: DatabaseMember): void => {
    if (confirming !== member.user_id) {
      setConfirming(member.user_id);
      return;
    }
    setConfirming(null);
    revokeMutation.mutate(member.user_id, {
      onSuccess: () => {
        toast.success(t("workOrder.deleted"));
      },
      onError: () => {
        toast.error(t("workOrder.loadFailed"));
      },
    });
  };

  return (
    <PageLayout data-testid="database-access-page">
      <header className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex flex-col gap-1">
          <h1 className="text-xl font-semibold">
            {engine} · {database.name}
          </h1>
          <p className="text-muted-foreground text-xs">{t("dbFirst.detail.ownerNote")}</p>
        </div>
        <div className="flex gap-2">
          <Button
            variant="outline"
            onClick={() => {
              toast.info(t("dbFirst.detail.configRequiresChange"));
            }}
          >
            <Settings className="size-4" aria-hidden="true" />
            {t("dbFirst.detail.editConfig")}
          </Button>
          <Button
            disabled={!isAdmin}
            onClick={() => {
              setGrantOpen(true);
            }}
          >
            <UserPlus className="size-4" aria-hidden="true" />
            {t("dbFirst.detail.grantMember")}
          </Button>
        </div>
      </header>

      <Card className="overflow-hidden">
        <CardHeader className="flex flex-row items-center gap-2">
          <CardTitle className="text-base">{t("dbFirst.detail.members")}</CardTitle>
          <Badge variant="secondary" className="font-normal">
            {members.length}
          </Badge>
        </CardHeader>
        {membersQuery.isLoading ? (
          <LoadingState />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("dbFirst.detail.memberColName")}</TableHead>
                <TableHead>{t("dbFirst.detail.memberColSource")}</TableHead>
                <TableHead>{t("dbFirst.detail.memberColPermission")}</TableHead>
                <TableHead>{t("dbFirst.detail.memberColGranted")}</TableHead>
                <TableHead className="text-right">{t("dbFirst.tickets.colOps")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {members.map((member) => {
                const intrinsic = member.source === "creator" || member.source === "owner";
                return (
                  <TableRow key={member.user_id}>
                    <TableCell>
                      <span className="flex items-center gap-2">
                        <span className="bg-primary/10 text-primary flex size-7 items-center justify-center rounded-full text-xs">
                          {member.display_name.slice(0, 1)}
                        </span>
                        <span className="flex flex-col">
                          <span className="text-sm">{member.display_name}</span>
                          <span className="text-muted-foreground text-xs">{member.username}</span>
                        </span>
                      </span>
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">
                      {sourceLabel[member.source] ?? member.source}
                    </TableCell>
                    <TableCell>
                      {member.can_query ? (
                        <Badge variant="outline" className="bg-tone-emerald/12 text-tone-emerald border-tone-emerald/30 font-normal">
                          {t("dbFirst.home.canQuery")}
                        </Badge>
                      ) : (
                        <span className="text-muted-foreground text-xs">{t("dbFirst.home.noAccess")}</span>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">
                      {formatTimestamp(member.granted_at)}
                    </TableCell>
                    <TableCell className="text-right">
                      {isAdmin && !intrinsic && (
                        <Button
                          variant="link"
                          size="sm"
                          className="h-auto p-0"
                          disabled={revokeMutation.isPending}
                          onClick={() => {
                            revoke(member);
                          }}
                        >
                          {confirming === member.user_id
                            ? t("workOrder.deleteDraft")
                            : t("dbFirst.detail.memberRemove")}
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
        <div className="text-muted-foreground border-t px-4 py-3 text-xs">
          {t("dbFirst.detail.memberFooter")}
        </div>
      </Card>

      <div className="grid gap-5 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("dbFirst.detail.connection")}</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-2 text-sm">
            <Row
              label={t("dbFirst.detail.jdbc")}
              value={`${database.host}:${String(database.port)}${database.database_name === undefined ? "" : `/${database.database_name}`}`}
            />
            <Row label={t("dbFirst.detail.charset")} value={detailQuery.data.profile?.charset_name ?? null} />
            <Row
              label={t("dbFirst.detail.tableCount")}
              value={database.table_count === undefined ? null : String(database.table_count)}
            />
            {owner !== undefined && (
              <Row
                label={t("dbFirst.detail.owner")}
                value={`${owner.display_name} · ${owner.username}`}
              />
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("dbFirst.detail.manageOps")}</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-2 text-sm">
            <span className="text-muted-foreground text-xs">{t("dbFirst.detail.manageRequiresApproval")}</span>
            <Link to="/tickets/new" className="text-primary hover:underline">
              {t("dbFirst.detail.editConfig")}
            </Link>
            <span className="text-primary">{t("dbFirst.detail.deleteRequiresApproval")}</span>
            <Link to="/records" className="text-primary hover:underline">
              {t("dbFirst.detail.openAudit")}
            </Link>
          </CardContent>
        </Card>
      </div>
      {grantOpen && (
        <Dialog
          open
          onOpenChange={(next) => {
            if (!next) {
              setGrantOpen(false);
              setUserSearch("");
              setSelectedUser(null);
            }
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("dbFirst.detail.grantMember")}</DialogTitle>
              <DialogDescription>{t("dbFirst.detail.ownerNote")}</DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-2">
              <Input
                value={userSearch}
                placeholder={t("workOrder.searchUser")}
                onChange={(event) => {
                  setUserSearch(event.target.value);
                }}
              />
              <ScrollArea className="max-h-64 rounded-md border">
                <div className="flex flex-col">
                  {candidates.length === 0 ? (
                    <p className="text-muted-foreground p-3 text-sm">{t("workOrder.noUser")}</p>
                  ) : (
                    candidates.map((candidate) => (
                      <button
                        key={candidate.id}
                        type="button"
                        onClick={() => {
                          setSelectedUser(candidate.id);
                        }}
                        className={cn(
                          "hover:bg-muted/50 flex items-center justify-between px-3 py-2 text-left text-sm",
                          selectedUser === candidate.id && "bg-primary/5",
                        )}
                      >
                        <span>{candidate.display_name}</span>
                        <span className="text-muted-foreground text-xs">{candidate.username}</span>
                      </button>
                    ))
                  )}
                </div>
              </ScrollArea>
            </div>
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => {
                  setGrantOpen(false);
                  setUserSearch("");
                  setSelectedUser(null);
                }}
              >
                {t("workOrder.cancel")}
              </Button>
              <Button
                disabled={selectedUser === null || grantMutation.isPending}
                onClick={() => {
                  if (selectedUser === null) return;
                  grantMutation.mutate(
                    { user_id: selectedUser },
                    {
                      onSuccess: () => {
                        toast.success(t("workOrder.savedDraft"));
                        setGrantOpen(false);
                        setUserSearch("");
                        setSelectedUser(null);
                      },
                      onError: () => {
                        toast.error(t("workOrder.loadFailed"));
                      },
                    },
                  );
                }}
              >
                {t("workOrder.grant")}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </PageLayout>
  );
}

function Row({ label, value }: { label: string; value: string | null }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-baseline justify-between gap-4">
      <span className="text-muted-foreground text-xs">{label}</span>
      <span className={value === null ? "text-muted-foreground" : ""}>
        {value ?? t("dbFirst.detail.notCollected")}
      </span>
    </div>
  );
}
