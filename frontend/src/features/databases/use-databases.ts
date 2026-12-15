import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createDatabaseMember,
  deleteDatabaseMember,
  getDatabase,
  listDatabaseMembers,
  listDatabaseTables,
  listDatabases,
} from "@/api/generated/client-v1/databases/databases";
import type {
  CreateDatabaseMemberBody,
  DatabaseMember,
  DatabaseOwner,
  DatabaseProfile,
  DatabaseSummary,
  DatabaseTable,
  DatabasesPageInfo,
  ListDatabasesParams,
} from "@/api/generated/client-v1/schemas";
import { unwrapV1 } from "@/shared/api/mutator";

/**
 * /api/v1 database-first reads and member grants. The list is cursor-paged and
 * already carries the catalog-backed columns (owner, level, environment,
 * engine version, caller query permission).
 */

export interface DatabasePage {
  items: DatabaseSummary[];
  page: DatabasesPageInfo;
}

export interface DatabaseDetail {
  database: DatabaseSummary;
  profile?: DatabaseProfile;
}

export interface DatabaseTablePage {
  items: DatabaseTable[];
  page: DatabasesPageInfo;
}

export interface DatabaseMemberPage {
  items: DatabaseMember[];
  owner?: DatabaseOwner;
}

export function useDatabasesQuery(params: ListDatabasesParams, enabled = true) {
  return useQuery({
    queryKey: ["databases", "list", params],
    queryFn: () => unwrapV1<DatabasePage>(listDatabases(params)),
    enabled,
  });
}

export function useDatabaseQuery(id: number, enabled = true) {
  return useQuery({
    queryKey: ["databases", id],
    queryFn: () => unwrapV1<DatabaseDetail>(getDatabase(id)),
    enabled: enabled && id > 0,
  });
}

export function useDatabaseTablesQuery(
  id: number,
  limit: number,
  after: string | undefined,
  enabled = true,
) {
  return useQuery({
    queryKey: ["databases", id, "tables", { limit, after }],
    queryFn: () =>
      unwrapV1<DatabaseTablePage>(
        listDatabaseTables(id, { limit, after: after === "" ? undefined : after }),
      ),
    enabled: enabled && id > 0,
  });
}

export function useDatabaseMembersQuery(id: number, enabled = true) {
  return useQuery({
    queryKey: ["databases", id, "members"],
    queryFn: () => unwrapV1<DatabaseMemberPage>(listDatabaseMembers(id)),
    enabled: enabled && id > 0,
  });
}

function invalidateDatabases(queryClient: ReturnType<typeof useQueryClient>, id: number): void {
  void queryClient.invalidateQueries({ queryKey: ["databases", id] });
  void queryClient.invalidateQueries({ queryKey: ["databases", "list"] });
}

export function useGrantDatabaseMemberMutation(databaseId: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateDatabaseMemberBody) =>
      unwrapV1<{ member: DatabaseMember }>(createDatabaseMember(databaseId, body)),
    onSuccess: () => {
      invalidateDatabases(queryClient, databaseId);
    },
  });
}

export function useRevokeDatabaseMemberMutation(databaseId: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (userId: number) =>
      unwrapV1<Record<string, never>>(deleteDatabaseMember(databaseId, userId)),
    onSuccess: () => {
      invalidateDatabases(queryClient, databaseId);
    },
  });
}
