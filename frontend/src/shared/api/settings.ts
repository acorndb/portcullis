import type {
  SettingsImpactAssessment as V1SettingsImpactAssessment,
  SettingsNamespaceView,
  SettingsObject,
} from "@/api/generated/client-v1/schemas";
import type {
  SettingsImpactAssessment,
  SettingsNamespace,
  SettingsValue,
} from "@/shared/types/settings";

/**
 * Settings namespaces are typed per namespace on the client but travel as an
 * arbitrary JSON object on the wire (the server validates them). These helpers
 * bridge the untyped v1 payloads to the existing per-namespace form types; they
 * live in the shared API layer so feature code never casts.
 */

export function settingsOf(raw: SettingsObject): SettingsValue {
  return raw as unknown as SettingsValue;
}

export function settingsObjectOf(value: SettingsValue): SettingsObject {
  return value as unknown as SettingsObject;
}

export function settingsNamespaceOf(raw: SettingsNamespaceView): SettingsNamespace {
  return {
    ...(raw as unknown as Omit<SettingsNamespace, "settings">),
    settings: settingsOf(raw.settings),
  };
}

export function settingsAssessmentOf(raw: V1SettingsImpactAssessment): SettingsImpactAssessment {
  return raw as unknown as SettingsImpactAssessment;
}
