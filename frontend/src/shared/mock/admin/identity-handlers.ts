import { HttpResponse, http } from "msw";
import type { DefaultBodyType, HttpHandler } from "msw";
import { fixtureId, nowIsoSeconds as now } from "@/shared/mock/kit";
import { deletionImpactOf, userView } from "./helpers";
import {
  adminGuard,
  businessError,
  matchesQ,
  pageOf,
  searchOf,
  successEnvelope,
  versionMismatch,
  world,
} from "./state";
import type { FixtureIdentityProvider, FixtureUser } from "./types";

/**
 * Identity fixtures shared by the v4 and v1 mock mounts. The route builder keeps
 * one implementation while each surface picks its own base path, and the
 * connection-test responder lets v4 keep its async task shape while v1 returns
 * the synchronous stages/outcome projection.
 */
export type AdminMockRoute = (relativePath: string) => string | RegExp;

export type ConnectionTestResponder = (providerId: number) => HttpResponse<DefaultBodyType>;

export function adminUserHandlers(route: AdminMockRoute): HttpHandler[] {
  return [
    http.get(route("/admin/users"), ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const q = searchOf(url);
      const kind = url.searchParams.get("kind");
      const items = [...world.users.values()]
        .filter((user) => kind === null || (kind === "builtin_admin") === user.is_builtin_admin)
        .filter((user) => matchesQ([user.username, user.display_name, user.email], q))
        .sort((a, b) => a.created_at.localeCompare(b.created_at));
      return HttpResponse.json(
        successEnvelope(pageOf(items.map(userView), url.searchParams.get("limit") === null ? null : Number(url.searchParams.get("limit")), url.searchParams.get("after"))),
      );
    }),

    http.post(route("/admin/users"), async ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const body = (await request.json().catch(() => null)) as {
        username?: string;
        display_name?: string;
        email?: string | null;
        password?: string;
      } | null;
      if (
        body === null || typeof body.username !== "string" || body.username.trim() === "" ||
        body.username.length > 64 || typeof body.display_name !== "string" ||
        body.display_name.trim() === "" || body.display_name.length > 128 ||
        typeof body.password !== "string" || body.password.length < 12 || body.password.length > 1024 ||
        (body.email !== null && body.email !== undefined && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(body.email))
      ) {
        return businessError(1001, "validation failed");
      }
      const requestedUsername = body.username ?? "";
      const exists = [...world.users.values()].some(
        (user) => user.username.toLowerCase() === requestedUsername.toLowerCase(),
      );
      if (exists) return businessError(1001, "username already exists");
      const user: FixtureUser = {
        id: fixtureId(),
        username: body.username,
        display_name: body.display_name,
        email: body.email ?? null,
        is_builtin_admin: false,
        auth_provider: "local",
        version: 1,
        created_at: now(),
        updated_at: now(),
        activeOrderCount: 0,
        templateReferenceCount: 0,
      };
      world.users.set(user.id, user);
      return HttpResponse.json(successEnvelope(userView(user)));
    }),

    http.get(route("/admin/users/:userId/deletion-impact"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const user = world.users.get(Number(params.userId));
      if (user === undefined) return businessError(1002, "user not found");
      return HttpResponse.json(successEnvelope(deletionImpactOf(user)));
    }),

    http.patch(route("/admin/users/:userId"), async ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const user = world.users.get(Number(params.userId));
      if (user === undefined) return businessError(1002, "user not found");
      if (versionMismatch(request, user.version)) return businessError(1004, "version mismatch");
      const body = (await request.json().catch(() => null)) as {
        display_name?: string;
        email?: string | null;
      } | null;
      if (body === null || (body.display_name === undefined && body.email === undefined)) {
        return businessError(1001, "nothing to update");
      }
      if (body.email !== null && body.email !== undefined && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(body.email)) {
        return businessError(1001, "email invalid");
      }
      if (body.display_name !== undefined) {
        if (body.display_name.trim() === "" || body.display_name.length > 128) {
          return businessError(1001, "display_name invalid");
        }
        user.display_name = body.display_name;
      }
      if (body.email !== undefined) user.email = body.email;
      user.version += 1;
      user.updated_at = now();
      return HttpResponse.json(successEnvelope(userView(user)));
    }),

    http.post(route("/admin/users/:userId/password"), async ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const user = world.users.get(Number(params.userId));
      if (user === undefined) return businessError(1002, "user not found");
      if (user.is_builtin_admin) return businessError(1103, "builtin admin immutable");
      if (user.auth_provider !== "local") {
        return businessError(1109, "password managed by identity source");
      }
      const body = (await request.json().catch(() => null)) as {
        new_password?: unknown;
      } | null;
      if (
        body === null ||
        typeof body.new_password !== "string" ||
        body.new_password.length < 12 ||
        body.new_password.length > 1024
      ) {
        return businessError(1001, "new_password must be 12 to 1024 characters");
      }
      user.version += 1;
      user.updated_at = now();
      return HttpResponse.json(successEnvelope(null));
    }),

    http.delete(route("/admin/users/:userId"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const user = world.users.get(Number(params.userId));
      if (user === undefined) return businessError(1002, "user not found");
      if (user.is_builtin_admin) return businessError(1103, "builtin admin immutable");
      if (versionMismatch(request, user.version)) return businessError(1004, "version mismatch");
      if (user.activeOrderCount > 0) return businessError(1104, "user has active orders");
      if (user.templateReferenceCount > 0) {
        return businessError(1105, "user referenced by template");
      }
      world.users.delete(user.id);
      return HttpResponse.json(successEnvelope(null));
    }),
  ];
}

export function identityProviderHandlers(
  route: AdminMockRoute,
  connectionTest: ConnectionTestResponder,
): HttpHandler[] {
  return [
    http.get(route("/admin/identity-providers"), ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const url = new URL(request.url);
      const items = [...world.identityProviders.values()].sort((a, b) =>
        a.provider_key.localeCompare(b.provider_key),
      );
      return HttpResponse.json(
        successEnvelope(pageOf(items.map(({ clientSecret: _clientSecret, ...view }) => view), url.searchParams.get("limit") === null ? null : Number(url.searchParams.get("limit")), url.searchParams.get("after"))),
      );
    }),

    http.post(route("/admin/identity-providers"), async ({ request }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const body = (await request.json().catch(() => null)) as Record<string, unknown> | null;
      if (body === null || typeof body.provider_key !== "string") return businessError(1001, "provider_key required");
      const kind = body.provider_kind;
      if (kind !== "ldap" && kind !== "oidc") return businessError(1001, "provider_kind invalid");
      if (kind === "ldap" && [...world.identityProviders.values()].some((p) => p.provider_kind === "ldap")) {
        return businessError(1001, "ldap is a singleton");
      }
      const secret =
        kind === "oidc"
          ? (body.client_secret as { value?: string } | null | undefined)
          : (body.bind_password as { value?: string } | null | undefined);
      if (secret !== null && secret !== undefined && secret.value === "") {
        return businessError(1001, "secret value must not be empty");
      }
      if (secret?.value === undefined) return businessError(1001, "secret required on create");
      const provider: FixtureIdentityProvider = {
        id: fixtureId(),
        provider_key: body.provider_key,
        provider_kind: kind,
        display_name: body.display_name === undefined ? body.provider_key : (body.display_name as string),
        enabled: body.enabled === undefined ? true : (body.enabled as boolean),
        configuration: body.configuration as Record<string, unknown>,
        secret_configured: true,
        version: 1,
        created_at: now(),
        updated_at: now(),
        clientSecret: secret.value,
      };
      world.identityProviders.set(provider.id, provider);
      const { clientSecret: _clientSecret, ...view } = provider;
      return HttpResponse.json(successEnvelope(view));
    }),

    http.get(route("/admin/identity-providers/:providerId"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const provider = world.identityProviders.get(Number(params.providerId));
      if (provider === undefined) return businessError(1002, "provider not found");
      const { clientSecret: _clientSecret, ...view } = provider;
      return HttpResponse.json(successEnvelope(view));
    }),

    http.put(route("/admin/identity-providers/:providerId"), async ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const provider = world.identityProviders.get(Number(params.providerId));
      if (provider === undefined) return businessError(1002, "provider not found");
      if (versionMismatch(request, provider.version)) return businessError(1004, "version mismatch");
      const body = (await request.json().catch(() => null)) as Record<string, unknown> | null;
      if (body === null) return businessError(1001, "body required");
      const secret =
        provider.provider_kind === "oidc"
          ? (body.client_secret as { value: string | null } | null | undefined)
          : (body.bind_password as { value: string | null } | null | undefined);
      if (secret !== null && secret !== undefined && secret.value === "") {
        return businessError(1001, "secret value must not be empty");
      }
      const clearing = secret === null || secret?.value === null;
      if (clearing && provider.provider_kind === "oidc" && provider.enabled) {
        return businessError(1001, "oidc secret cannot be cleared while enabled");
      }
      provider.display_name = body.display_name === undefined ? provider.display_name : (body.display_name as string);
      provider.enabled = body.enabled === undefined ? provider.enabled : (body.enabled as boolean);
      provider.configuration = (body.configuration ?? provider.configuration) as Record<string, unknown>;
      if (secret !== undefined && secret !== null) {
        if (secret.value !== null) {
          provider.clientSecret = secret.value;
          provider.secret_configured = true;
        } else {
          provider.clientSecret = null;
          provider.secret_configured = false;
        }
      }
      provider.version += 1;
      provider.updated_at = now();
      const { clientSecret: _clientSecret, ...view } = provider;
      return HttpResponse.json(successEnvelope(view));
    }),

    http.delete(route("/admin/identity-providers/:providerId"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const provider = world.identityProviders.get(Number(params.providerId));
      if (provider === undefined) return businessError(1002, "provider not found");
      if (provider.enabled) return businessError(1001, "disable before delete");
      if (versionMismatch(request, provider.version)) return businessError(1004, "version mismatch");
      world.identityProviders.delete(provider.id);
      return HttpResponse.json(successEnvelope(null));
    }),

    http.post(route("/admin/identity-providers/:providerId/connection-tests"), ({ request, params }) => {
      const guard = adminGuard(request);
      if (guard !== null) return guard;
      const provider = world.identityProviders.get(Number(params.providerId));
      if (provider === undefined) return businessError(1002, "provider not found");
      return connectionTest(provider.id);
    }),
  ];
}
