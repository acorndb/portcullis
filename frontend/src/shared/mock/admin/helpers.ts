import { validateDatasourceWrite as validateDatasourceWriteStrict } from "@/shared/mock/admin-validation";
import { nowIsoSeconds as now } from "@/shared/mock/kit";
import { PURPOSES, SETTINGS_FIELD_IMPACT } from "./ids";
import { configHash, world } from "./state";
import type { CredentialLike, FixtureDatasource, FixtureUser } from "./types";

export function engineModeOK(engine: string, mode: string): boolean {
  if (engine === "mysql" || engine === "tidb" || engine === "oceanbase") return mode === "mysql";
  if (engine === "postgresql") return mode === "postgresql";
  if (engine === "polardb") return mode === "mysql" || mode === "postgresql";
  return false;
}

export const validateDatasourceWrite = (body: Record<string, unknown>): string | null =>
  validateDatasourceWriteStrict(body, PURPOSES, engineModeOK);

export function testPurposeOfWrite(body: Record<string, unknown>): string {
  return PURPOSES.includes(body.test_purpose as (typeof PURPOSES)[number])
    ? (body.test_purpose as string)
    : "review";
}

export function applyCredentialReplacement(
  oldCredentials: FixtureDatasource["credentials"],
  credentials: CredentialLike[],
): FixtureDatasource["credentials"] | string {
  const next: FixtureDatasource["credentials"] = {};
  for (const credential of credentials) {
    const purpose = credential.purpose as (typeof PURPOSES)[number];
    const password = credential.password?.value ?? "";
    if (password !== "") {
      next[purpose] = { username: credential.username ?? "", password };
      continue;
    }
    const sourcePurpose = credential.reuse_credential_purpose as (typeof PURPOSES)[number] | undefined;
    if (sourcePurpose == null) return "credential requires an explicit mode";
    const source = oldCredentials[sourcePurpose];
    if (source === undefined) {
      return sourcePurpose === purpose
        ? "keep requires an existing credential for the purpose"
        : "reuse credential source is not configured";
    }
    if (sourcePurpose === purpose) {
      next[purpose] = { ...source };
      continue;
    }
    next[purpose] = { username: credential.username ?? "", password: source.password };
  }
  return next;
}

export function userView(user: FixtureUser): Omit<FixtureUser, "activeOrderCount" | "templateReferenceCount"> {
  const { activeOrderCount: _activeOrderCount, templateReferenceCount: _templateReferenceCount, ...view } = user;
  return view;
}

export function deletionImpactOf(user: FixtureUser) {
  const blockers: { code: string; count: number }[] = [];
  if (user.is_builtin_admin) blockers.push({ code: "builtin_admin_immutable", count: 1 });
  if (user.activeOrderCount > 0) blockers.push({ code: "active_orders", count: user.activeOrderCount });
  if (user.templateReferenceCount > 0) {
    blockers.push({ code: "referenced_by_template", count: user.templateReferenceCount });
  }
  return {
    user_id: user.id,
    can_delete: blockers.length === 0,
    blockers,
    flow_actor_references: user.templateReferenceCount,
    permission_group_memberships: 0,
    active_query_grants: 0,
    active_query_sessions: 0,
    historical_snapshots_preserved: true,
    calculated_at: now(),
  };
}

export function datasourceView(ds: FixtureDatasource) {
  const { credentials: _credentials, capabilities: _capabilities, tls: _tls, ...view } = ds;
  void _credentials;
  void _capabilities;
  return { ...view, tls_verified: _tls !== null };
}

export function tlsFromWrite(body: Record<string, unknown>): FixtureDatasource["tls"] {
  const tls = body.tls as
    | { ca_pem?: { value: string } | null; client_cert_pem?: { value: string } | null; client_key_pem?: { value: string } | null }
    | null
    | undefined;
  if (tls == null) return null;
  return {
    ca: tls.ca_pem?.value ?? "",
    cert: tls.client_cert_pem?.value ?? "",
    key: tls.client_key_pem?.value ?? "",
  };
}

export function credentialStatus(ds: FixtureDatasource): Record<string, boolean> {
  const status: Record<string, boolean> = {};
  for (const purpose of PURPOSES) {
    status[purpose] = ds.credentials[purpose] !== undefined;
  }
  return status;
}

export function touchedCredentialPurposes(ds: FixtureDatasource): void {
  ds.credential_status = credentialStatus(ds);
}

type SettingsMap = Record<string, unknown>;

function canonicalSettings(value: SettingsMap): string {
  return JSON.stringify(value, Object.keys(value).sort());
}

function proposedSha256(proposed: SettingsMap): string {
  return configHash(canonicalSettings(proposed)).repeat(8).slice(0, 64);
}

function impactTokenBinding(namespace: string, sha: string, currentVersion: number): string {
  return configHash(namespace, sha, String(currentVersion), "admin-session");
}

export function diffChangedPaths(current: SettingsMap, proposed: SettingsMap): string[] {
  const paths: string[] = [];
  for (const key of Object.keys(proposed)) {
    if (JSON.stringify(current[key]) !== JSON.stringify(proposed[key])) {
      paths.push(`/${key}`);
    }
  }
  return paths;
}

function impactEffectKind(namespace: string): string {
  switch (namespace) {
    case "query":
      return "active_query_grants";
    case "execution":
      return "scheduled_executions";
    case "ai-budget":
      return "running_reviews";
    default:
      return "future_operations";
  }
}

function effectConsequence(impact: string): string {
  if (impact === "high" || impact === "immediate") return "applies_immediately";
  if (impact.startsWith("next_")) return "applies_on_next_operation";
  return "unchanged";
}

export function assessImpact(
  namespace: string,
  currentVersion: number,
  proposed: SettingsMap,
) {
  const current = world.settings.get(namespace);
  if (current === undefined) return null;
  const changedPaths = diffChangedPaths(current.settings, proposed);
  const impacts = SETTINGS_FIELD_IMPACT[namespace] ?? {};
  const effects = changedPaths.map((path) => {
    const impact = impacts[path.slice(1)] ?? "next_operation";
    return {
      kind: impactEffectKind(namespace),
      count: 0,
      consequence: effectConsequence(impact),
    };
  });
  const level = changedPaths.some((path) => {
    const impact = impacts[path.slice(1)];
    return impact === "high" || impact === "immediate";
  })
    ? "high"
    : "low";
  const sha = proposedSha256(proposed);
  const expiresAt = new Date(Date.now() + 300_000).toISOString();
  const token = `${impactTokenBinding(namespace, sha, currentVersion)}${configHash(namespace, sha, String(currentVersion), "admin-session", "impact-token-round-2")}|${String(Date.now() + 300_000)}`;
  world.impactTokens.set(token, sha);
  return {
    namespace,
    current_version: currentVersion,
    proposed_settings_sha256: sha,
    impact: { level, changed_paths: changedPaths, effects },
    impact_token: token,
    expires_at: expiresAt,
  };
}

export function verifyImpactToken(
  token: string,
  namespace: string,
  proposed: SettingsMap,
  currentVersion: number,
): boolean {
  const parts = token.split("|");
  if (parts.length !== 2) return false;
  const [binding, expiry] = parts;
  if (Number(expiry) < Date.now()) {
    world.impactTokens.delete(token);
    return false;
  }
  const boundSha = world.impactTokens.get(token);
  if (boundSha === undefined) return false;
  world.impactTokens.delete(token);
  const proposedSha = proposedSha256(proposed);
  const expected =
    impactTokenBinding(namespace, proposedSha, currentVersion) +
    configHash(namespace, proposedSha, String(currentVersion), "admin-session", "impact-token-round-2");
  return boundSha === proposedSha && binding === expected;
}
