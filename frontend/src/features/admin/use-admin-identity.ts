import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import {
  createUser,
  deleteUser,
  getUserDeletionImpact,
  listUsers,
  resetUserPassword,
  updateUser,
} from "@/api/generated/client-v1/admin/admin";
import {
  createIdentityProvider,
  deleteIdentityProvider,
  listIdentityProviders,
  replaceIdentityProvider,
  testIdentityProviderConnection,
} from "@/api/generated/client-v1/admin/admin";
import type {
  AdminUser,
  CreateIdentityProviderBody,
  CreateUserBody,
  IdentityProvider,
  IdentityProviderConnectionTest,
  ListAdminUsersResponse,
  ListIdentityProvidersResponse,
  ReplaceIdentityProviderBody,
  ResetUserPasswordBody,
  UpdateUserBody,
  UserDeletionImpact,
} from "@/api/generated/client-v1/schemas";
import { PAGE_LIMIT, useResourceMutation } from "@/features/admin/use-admin-mutation";
import { ifMatchHeader, unwrapV1 } from "@/shared/api/mutator";
import { normalizePage } from "@/shared/lib/cursor-page";

// ---- users ---------------------------------------------------------------

export function useUsers(enabled: boolean, paging?: {
  limit?: number;
  after?: string;
  q?: string;
  /** RCP-20261105 per-column filter: kind narrows by account type, ANDed with q. */
  kind?: "builtin_admin" | "local_user";
}) {
  return useQuery({
    queryKey: ["admin", "users", paging?.after ?? "", paging?.limit ?? 0, paging?.q ?? "", paging?.kind ?? ""],
    queryFn: async () =>
      normalizePage(
        await unwrapV1<ListAdminUsersResponse>(
          listUsers({
            limit: paging?.limit ?? PAGE_LIMIT,
            after: paging?.after || undefined,
            q: paging?.q || undefined,
            kind: paging?.kind,
          }),
        ),
      ),
    placeholderData: keepPreviousData,
    enabled,
  });
}

export function useCreateUser() {
  return useResourceMutation({
    mutationFn: (body: CreateUserBody) => unwrapV1<AdminUser>(createUser(body)),
    invalidateKeys: [["admin", "users"]],
    when: "settled",
  });
}

export function useUpdateUser() {
  return useResourceMutation({
    mutationFn: (input: { userId: number; version: number; body: UpdateUserBody }) =>
      unwrapV1<AdminUser>(updateUser(input.userId, input.body, ifMatchHeader(input.version))),
    invalidateKeys: [["admin", "users"]],
    when: "settled",
  });
}

export function useResetUserPassword() {
  return useResourceMutation({
    mutationFn: async (input: { userId: number; body: ResetUserPasswordBody }) => {
      await unwrapV1<unknown>(resetUserPassword(input.userId, input.body));
    },
    invalidateKeys: [["admin", "users"]],
    when: "settled",
  });
}

export function useDeleteUser() {
  return useResourceMutation({
    mutationFn: async (input: { userId: number; version: number }) => {
      await unwrapV1<unknown>(deleteUser(input.userId, ifMatchHeader(input.version)));
    },
    invalidateKeys: [["admin", "users"]],
    when: "settled",
  });
}

export function useDeletionImpact(userId: number, enabled: boolean) {
  return useQuery({
    queryKey: ["admin", "users", userId, "deletion-impact"],
    queryFn: () => unwrapV1<UserDeletionImpact>(getUserDeletionImpact(userId)),
    enabled,
  });
}

// ---- identity providers ------------------------------------------------------

export function useIdentityProviders(enabled: boolean, paging?: { limit: number; after?: string }) {
  return useQuery({
    queryKey: ["admin", "identity-providers", paging?.after ?? "", paging?.limit ?? 0],
    queryFn: async () =>
      normalizePage(
        await unwrapV1<ListIdentityProvidersResponse>(
          listIdentityProviders({
            limit: paging?.limit ?? PAGE_LIMIT,
            after: paging?.after || undefined,
          }),
        ),
      ),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useCreateIdentityProvider() {
  return useResourceMutation({
    mutationFn: (body: CreateIdentityProviderBody) =>
      unwrapV1<IdentityProvider>(createIdentityProvider(body)),
    invalidateKeys: [["admin", "identity-providers"]],
    when: "settled",
  });
}

export function useReplaceIdentityProvider() {
  return useResourceMutation({
    mutationFn: (input: { providerId: number; version: number; body: ReplaceIdentityProviderBody }) =>
      unwrapV1<IdentityProvider>(
        replaceIdentityProvider(input.providerId, input.body, ifMatchHeader(input.version)),
      ),
    invalidateKeys: [["admin", "identity-providers"]],
    when: "settled",
  });
}

export function useDeleteIdentityProvider() {
  return useResourceMutation({
    mutationFn: async (input: { providerId: number; version: number }) => {
      await unwrapV1<unknown>(deleteIdentityProvider(input.providerId, ifMatchHeader(input.version)));
    },
    invalidateKeys: [["admin", "identity-providers"]],
    when: "settled",
  });
}

export function useTestIdentityProviderConnection() {
  return useMutation({
    mutationFn: (providerId: number) =>
      unwrapV1<IdentityProviderConnectionTest>(testIdentityProviderConnection(providerId)),
  });
}
