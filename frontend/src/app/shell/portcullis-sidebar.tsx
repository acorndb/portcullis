import { useEffect, useRef, useState } from "react";
import { Link, useLocation } from "react-router";
import { useTranslation } from "react-i18next";
import { ChevronDown } from "lucide-react";
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  useSidebar,
} from "@/shared/components/ui/sidebar";
import { filterNavGroups, isNavItemActive, NAV_GROUPS, type NavGroup } from "./nav-model";
import { sessionRoleFromCurrentUser } from "@/shared/session/session";
import { useSession } from "@/features/auth/session-provider";
import { cn } from "@/shared/lib/utils";
import { BrandLogo } from "./brand-logo";

const COLLAPSED_GROUPS_KEY = "portcullis.nav.collapsed.groups";

/** Collapsed-group state survives reloads; unavailable storage degrades to session-only. */
function readCollapsedGroups(): Record<string, boolean> {
  if (typeof window === "undefined") return {};
  try {
    const raw = window.localStorage.getItem(COLLAPSED_GROUPS_KEY);
    if (raw === null) return {};
    const parsed: unknown = JSON.parse(raw);
    if (parsed === null || typeof parsed !== "object") return {};
    const out: Record<string, boolean> = {};
    for (const [key, value] of Object.entries(parsed)) {
      if (value === true) out[key] = true;
    }
    return out;
  } catch {
    return {};
  }
}

function writeCollapsedGroups(groups: Record<string, boolean>): void {
  try {
    window.localStorage.setItem(COLLAPSED_GROUPS_KEY, JSON.stringify(groups));
  } catch {
    // Private mode / quota errors: collapsing still works for this session.
  }
}

function SidebarGroupSection({ group }: { group: NavGroup }) {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const [collapsed, setCollapsed] = useState(
    () => group.labelKey !== undefined && readCollapsedGroups()[group.labelKey] === true,
  );

  const toggle = () => {
    const next = !collapsed;
    setCollapsed(next);
    if (group.labelKey === undefined) return;
    const nextStored: Record<string, boolean> = {};
    for (const [key, value] of Object.entries(readCollapsedGroups())) {
      if (key !== group.labelKey) nextStored[key] = value;
    }
    if (next) nextStored[group.labelKey] = true;
    writeCollapsedGroups(nextStored);
  };

  const topLevel = group.labelKey === undefined;
  return (
    <SidebarGroup className={topLevel ? "pb-0" : undefined}>
      {topLevel ? null : (
        <SidebarGroupLabel className="p-0 text-[11px] font-semibold tracking-wide text-sidebar-foreground/60 uppercase">
          <button
            type="button"
            onClick={toggle}
            aria-expanded={!collapsed}
            className="hover:text-foreground flex w-full items-center justify-between gap-2 rounded-md px-2 py-1 text-left"
          >
            <span>{t(group.labelKey ?? "")}</span>
            <ChevronDown
              className={cn(
                "size-3.5 shrink-0 transition-transform duration-150",
                collapsed && "-rotate-90",
              )}
              aria-hidden="true"
            />
          </button>
        </SidebarGroupLabel>
      )}
      {collapsed ? null : (
        <SidebarGroupContent>
          <div
            className={cn(
              topLevel
                ? undefined
                : "border-sidebar-border/80 ml-2.5 border-l pl-2.5 group-data-[collapsible=icon]:ml-0 group-data-[collapsible=icon]:border-l-0 group-data-[collapsible=icon]:pl-0",
            )}
          >
            <SidebarMenu>
              {group.items.map((item) => {
                const label = t(item.labelKey);
                if (item.disabled) {
                  return (
                    <SidebarMenuItem key={item.to}>
                      <SidebarMenuButton
                        disabled
                        title={t("nav.pending")}
                        className="hover:bg-transparent cursor-not-allowed opacity-50"
                      >
                        <item.icon />
                        <span className="hide-menu">{label}</span>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  );
                }
                return (
                  <SidebarMenuItem key={item.to}>
                    <SidebarMenuButton
                      render={<Link to={item.to} />}
                      isActive={isNavItemActive(item, pathname)}
                      className={
                        topLevel
                          ? "h-9 px-2 text-[13px] font-semibold group-data-[collapsible=icon]:size-8! group-data-[collapsible=icon]:p-2! [&_svg]:size-[18px]"
                          : undefined
                      }
                    >
                      {/* Top-level shortcuts are text-only when expanded; the icon returns on the collapsed rail. */}
                      <item.icon className={topLevel ? "hidden group-data-[collapsible=icon]:block" : undefined} />
                      {/* hide-menu lets the icon-mode hover expansion re-show the label */}
                      <span className="hide-menu">{label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                );
              })}
            </SidebarMenu>
          </div>
        </SidebarGroupContent>
      )}
      {topLevel ? (
        <div
          role="separator"
          data-slot="sidebar-top-separator"
          className="bg-sidebar-border mx-2 mt-1 mb-0.5 h-px shrink-0 group-data-[collapsible=icon]:mx-2"
        />
      ) : null}
    </SidebarGroup>
  );
}

/**
 * Hover expansion for the collapsed icon rail (owner ruling 2026-09-02,
 * matching the frozen template's behavior): entering the collapsed rail
 * REALLY expands the sidebar — a CSS-only width fight against the collapsed
 * size utilities' !important inside Tailwind's layer is unwinnable — and
 * leaving the expanded menu collapses it back, but only when the expansion
 * was hover-initiated.
 */
function SidebarHoverEffects() {
  const { setOpen } = useSidebar();
  const hoverOpenedRef = useRef(false);
  useEffect(() => {
    const container = document.querySelector("[data-slot='sidebar-container']");
    if (!container) return undefined;
    const enter = () => {
      if (container.closest("[data-collapsible='icon']")) {
        hoverOpenedRef.current = true;
        setOpen(true);
      }
    };
    const leave = () => {
      if (hoverOpenedRef.current) {
        hoverOpenedRef.current = false;
        setOpen(false);
      }
    };
    container.addEventListener("mouseenter", enter);
    container.addEventListener("mouseleave", leave);
    return () => {
      container.removeEventListener("mouseenter", enter);
      container.removeEventListener("mouseleave", leave);
    };
  }, [setOpen]);
  return null;
}

/**
 * Portcullis sidebar, independently written against the frozen template's
 * vertical sidebar (variant="inset", collapsible="icon", hover expansion via
 * the data-sidebar-type mechanism in global.css). Groups and entries follow
 * the §5.1 navigation baseline; the "AI" group is deliberately absent — v4
 * has no chat shell.
 */
export function PortcullisSidebar(props: React.ComponentProps<typeof Sidebar>) {
  const { user } = useSession();
  const groups = filterNavGroups(NAV_GROUPS, sessionRoleFromCurrentUser(user));
  return (
    <Sidebar
      variant="inset"
      collapsible="icon"
      side="left"
      className="sidebar-box p-0! **:data-[slot=sidebar-inner]:bg-background **:data-[slot=sidebar-inner]:border-r **:data-[slot=sidebar-inner]:border-border group-data-[state=collapsed]:hover:ring-1 group-data-[state=collapsed]:hover:ring-border"
      {...props}
    >
      <SidebarHeader className="flex flex-row items-center px-3 pt-2 pb-0 group-data-[state=collapsed]:justify-center group-data-[state=collapsed]:px-2.5">
        <BrandLogo />
      </SidebarHeader>
      <SidebarContent>
        {groups.map((group) => (
          <SidebarGroupSection key={group.labelKey ?? group.items[0]?.to ?? "group"} group={group} />
        ))}
      </SidebarContent>
      <SidebarHoverEffects />
    </Sidebar>
  );
}
