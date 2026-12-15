import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, describe, expect, it } from "vitest";
import "@/shared/i18n";
import { SidebarProvider } from "@/shared/components/ui/sidebar";
import { ThemeProvider } from "@/app/providers/theme-provider";
import { SessionProvider } from "@/features/auth/session-provider";
import { AppHeader } from "./app-header";
/**
 * The header (owner 2026-12-01, OCP-style) carries only utility entries on the
 * right: docs centre, theme, language, account. Version/release status left
 * the bar with the retired footer.
 */

function renderHeader() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <MemoryRouter initialEntries={["/workspace"]}>
      <QueryClientProvider client={queryClient}>
        <SessionProvider>
          <ThemeProvider>
            <SidebarProvider>
              <AppHeader />
            </SidebarProvider>
          </ThemeProvider>
        </SessionProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  );
}

afterEach(() => {
  window.localStorage.removeItem("vite-ui-theme");
});

describe("AppHeader utility cluster", () => {
  it("offers the docs centre top-right and no version noise", () => {
    renderHeader();
    const docs = screen.getByTestId("header-docs");
    expect(docs).toHaveAttribute("href", __DOCS_URL__);
    expect(screen.queryByTestId("header-release")).not.toBeInTheDocument();
    expect(screen.queryByText(/\u5df2\u662f\u6700\u65b0/)).not.toBeInTheDocument();
  });
});

describe("AppHeader command shortcut", () => {
  it("ignores keys that are not ⌘K/ctrl+K and plain k without modifiers", () => {
    renderHeader();
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "j", metaKey: true }));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "k" }));
    expect(screen.queryByRole("dialog", { name: /\u547d\u4ee4/ })).not.toBeInTheDocument();
  });
});
