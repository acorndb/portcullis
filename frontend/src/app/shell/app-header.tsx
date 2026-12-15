import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { BookOpen, Search } from "lucide-react";
import { SidebarTrigger } from "@/shared/components/ui/sidebar";
import { Button } from "@/shared/components/ui/button";
import { Spinner } from "@/shared/components/ui/spinner";
import { BrandLogo } from "./brand-logo";
import { ThemeToggle } from "./theme-toggle";
import { LanguageToggle } from "./language-toggle";
import { UserMenu } from "./user-menu";

const CommandMenu = lazy(() => import("./command-menu").then((module) => ({ default: module.CommandMenu })));

/**
 * Shell header. Owner ruling 2026-10-23: the bar is a separate surface from
 * the page content — its own border, radius and inset — instead of a
 * full-bleed strip glued to the content by a bottom border, and it carries
 * the command-menu trigger (the reference template's menu search, which
 * spec §5 had excluded until this ruling).
 */
export function AppHeader() {
  const { t } = useTranslation();
  const [commandOpen, setCommandOpen] = useState(false);
  const [commandRequested, setCommandRequested] = useState(false);
  const commandReturnFocus = useRef<HTMLElement | null>(null);
  // Defer the popup code until first use, then retain its mounted dialog so
  // close transitions and focus restoration stay owned by Base UI.
  const openCommandMenu = (trigger: HTMLElement) => {
    commandReturnFocus.current = trigger;
    setCommandRequested(true);
    setCommandOpen(true);
  };

  // Release/version status left the bar on the 2026-12-01 header cleanup
  // (owner: follow OCP — utility links live top-right, version noise goes).

  // ⌘K / Ctrl+K anywhere in the shell toggles the menu; the listener ignores
  // repeats so a held key cannot strobe the dialog open and closed.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "k" || !(event.metaKey || event.ctrlKey)) return;
      event.preventDefault();
      if (event.repeat) return;
      if (!commandOpen) commandReturnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      setCommandRequested(true);
      setCommandOpen((open) => !open);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [commandOpen]);

  return (
    <header className="bg-card relative mx-auto mt-1 mb-0 w-[calc(100%-2rem)] max-w-[1536px] rounded-xl border border-border">
      {/* Floating card (restored 2026-10-23): the shell canvas is flush, the
          bar itself stays a rounded card. `calc(100%-2rem)` + the shared
          1536px cap keep it on the same band as the body column below, so the
          two still share both edges at every width. */}
      <nav
        aria-label={t("shell.headerNav")}
        className="flex items-center gap-2 px-3 py-2 md:h-12 md:py-0"
      >
        <div className="flex items-center gap-2">
          {/* §18.59: align breakpoint with sidebar (ui/sidebar displays at md:flex) — previously lg:hidden
              double-rendered with the sidebar logo between 768~1024px; changing to md:hidden makes them strictly complementary. */}
          <div className="shrink-0 md:hidden">
            <BrandLogo className="max-w-24" />
          </div>
          <SidebarTrigger
            className="btn-circle-hover"
            aria-label={t("shell.toggleSidebar")}
          />
        </div>

        {/* Reference-style search trigger: it looks like a field but is a
            button. The real input lives in the dialog, so the shell never
            steals a keystroke the page below is using. */}
        <Button
          variant="ghost"
          onClick={(event) => {
            openCommandMenu(event.currentTarget);
          }}
          aria-label={t("shell.command.open")}
          aria-keyshortcuts="Control+K Meta+K"
          data-testid="header-command-trigger"
          className="text-muted-foreground ml-1 hidden h-9 w-80 cursor-pointer justify-start gap-2 rounded-md border-0 bg-transparent px-2.5 font-medium hover:bg-transparent hover:text-muted-foreground md:flex lg:w-96"
        >
          <Search className="size-4" aria-hidden />
          <span className="truncate">{t("shell.command.placeholder")}</span>
          <kbd className="border-border/70 ml-auto rounded border px-1.5 py-0.5 font-mono text-[10px]">
            ⌘K
          </kbd>
        </Button>

        <div className="ml-auto flex shrink-0 items-center gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={(event) => {
              openCommandMenu(event.currentTarget);
            }}
            aria-label={t("shell.command.open")}
            className="md:hidden"
          >
            <Search className="size-4" />
          </Button>

          {/* Docs entry (owner 2026-12-01, OCP-style top-right utility cluster):
              the footer's docs link moved here; source/sponsor links and the
              release cluster were retired with the footer. */}
          <a
            href={__DOCS_URL__}
            target="_blank"
            rel="noreferrer noopener"
            className="text-muted-foreground hover:text-foreground hidden items-center gap-1.5 rounded-md px-2 py-1.5 text-[13px] font-medium md:inline-flex"
            data-testid="header-docs"
          >
            <BookOpen className="size-4" aria-hidden />
            {t("shell.docsCenter")}
          </a>

          <ThemeToggle />
          <LanguageToggle />
          <UserMenu />
        </div>
      </nav>
      {commandRequested && (
        <Suspense fallback={<Spinner role="status" aria-label={t("states.loading")} className="absolute top-4 right-4" />}>
          <CommandMenu open={commandOpen} onOpenChange={setCommandOpen} returnFocusRef={commandReturnFocus} />
        </Suspense>
      )}
    </header>
  );
}
