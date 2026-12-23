import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import {
  executeQuery,
  fetchQueryPage,
  getQueryTable,
  listDatabases,
  listQueryExecutions,
  listQuerySchemas,
  listQueryTables,
} from "@/api/generated/client-v1/databases/databases";
import type {
  ListDatabasesResponse,
  ListQueryExecutionsResponse,
  ListQuerySchemasResponse,
  ListQueryTablesResponse,
  QueryResultPage,
  QueryTableDetail,
} from "@/api/generated/client-v1/schemas";
import { unwrapV1 } from "@/shared/api/mutator";

/**
 * Server-state hooks for the database-first SQL console. Everything goes
 * through the /api/v1 IDL-generated client; the console never sees the
 * internal query session.
 */

const HISTORY_PAGE_SIZE = 20;

export function useQueryConsoleDatabases(enabled: boolean) {
  return useQuery({
    queryKey: ["v1", "query", "databases"],
    queryFn: async () => {
      const result = await unwrapV1<ListDatabasesResponse>(listDatabases({ limit: 200 }));
      return result.items;
    },
    enabled,
    staleTime: 60_000,
  });
}

export function useDatabaseSchemas(databaseId: number, enabled: boolean) {
  return useQuery({
    queryKey: ["v1", "query", "schemas", databaseId],
    queryFn: async () => {
      const result = await unwrapV1<ListQuerySchemasResponse>(listQuerySchemas(databaseId));
      return result.items;
    },
    enabled,
    staleTime: 5 * 60_000,
  });
}

export function useDatabaseTables(databaseId: number, schemaName: string, enabled: boolean) {
  return useQuery({
    queryKey: ["v1", "query", "tables", databaseId, schemaName],
    queryFn: async () => {
      const result = await unwrapV1<ListQueryTablesResponse>(
        listQueryTables(databaseId, { schema_name: schemaName }),
      );
      return result.items;
    },
    enabled: enabled && schemaName !== "",
    staleTime: 5 * 60_000,
    placeholderData: keepPreviousData,
  });
}

export function useQueryTableDetail(
  databaseId: number,
  schemaName: string,
  tableName: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["v1", "query", "table", databaseId, schemaName, tableName],
    queryFn: async () => {
      const result = await unwrapV1<QueryTableDetail>(
        getQueryTable(databaseId, tableName, { schema_name: schemaName }),
      );
      return result;
    },
    enabled: enabled && schemaName !== "" && tableName !== "",
    staleTime: 5 * 60_000,
  });
}

export function useExecuteQueryBatch(databaseId: number) {
  return useMutation({
    mutationFn: async (input: { schemaName: string; statements: string[] }) => {
      const pages: QueryResultPage[] = [];
      for (const statement of input.statements) {
        const page = await unwrapV1<QueryResultPage>(
          executeQuery(databaseId, {
            schema_name: input.schemaName,
            sql: statement,
            page_size: 100,
          }),
        );
        pages.push(page);
      }
      return pages;
    },
  });
}

export function useFetchQueryPage() {
  return useMutation({
    mutationFn: async (input: { databaseId: number; executionId: number; cursor: string }) => {
      const result = await unwrapV1<QueryResultPage>(
        fetchQueryPage(input.databaseId, input.executionId, {
          cursor: input.cursor,
          purpose: "display",
        }),
      );
      return result;
    },
  });
}

export function useQueryExecutionHistory(databaseId: number, enabled: boolean) {
  return useQuery({
    queryKey: ["v1", "query", "history", databaseId],
    queryFn: async () => {
      const result = await unwrapV1<ListQueryExecutionsResponse>(
        listQueryExecutions(databaseId, { limit: HISTORY_PAGE_SIZE }),
      );
      return result.items;
    },
    enabled,
    staleTime: 15_000,
  });
}

/** rows_json preserves NULL and numeric typing; the grid consumes JSON values. */
export function parseResultRows(page: QueryResultPage | undefined): unknown[][] {
  if (page === undefined || page.rows_json === "") return [];
  try {
    const parsed: unknown = JSON.parse(page.rows_json);
    return Array.isArray(parsed) ? (parsed as unknown[][]) : [];
  } catch {
    return [];
  }
}

/** Unique sensitive-column flags for the columns currently shown. */
