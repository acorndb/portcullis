import { afterEach, describe, expect, it } from "vitest";
import {
  DEV_VIEW_AS_HEADER,
  getDevViewAs,
  normalizeDevViewAsRole,
  resetDevViewAs,
  setDevViewAs,
  useDevViewAs,
} from "./dev-view-as";

afterEach(() => {
  resetDevViewAs();
  window.localStorage.clear();
  window.sessionStorage.clear();
});

describe("dev-view-as (D18 in-memory role downgrade preview)", () => {
  it("accepts only the role presets and refuses privilege escalation", () => {
    expect(normalizeDevViewAsRole("user")).toBe("user");
    expect(normalizeDevViewAsRole("DBA")).toBe("dba");
    expect(normalizeDevViewAsRole("admin")).toBe("none");
    expect(normalizeDevViewAsRole("approver")).toBe("none");
    expect(normalizeDevViewAsRole("executor")).toBe("none");
    expect(normalizeDevViewAsRole("super")).toBe("none");
    expect(normalizeDevViewAsRole(null)).toBe("none");
  });

  it("updates in-memory store and global header bridge without touching web storage", () => {
    expect(getDevViewAs()).toBe("none");
    expect(DEV_VIEW_AS_HEADER).toBe("X-Portcullis-Dev-View-As");

    setDevViewAs("dba");
    expect(getDevViewAs()).toBe("dba");
    expect((globalThis as Record<string, unknown>).__PORTCULLIS_DEV_VIEW_AS__).toBe("dba");
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);

    setDevViewAs("admin");
    expect(getDevViewAs()).toBe("none");
    expect((globalThis as Record<string, unknown>).__PORTCULLIS_DEV_VIEW_AS__).toBeUndefined();
  });

  it("captures the real role when a preview starts and clears it on reset", () => {
    setDevViewAs("user", "admin");
    expect(useDevViewAs.getState().baseRole).toBe("admin");

    // Switching between previews keeps the originally captured base role.
    setDevViewAs("dba", "user");
    expect(useDevViewAs.getState().baseRole).toBe("admin");

    setDevViewAs("none");
    expect(useDevViewAs.getState().baseRole).toBeNull();
  });
});
