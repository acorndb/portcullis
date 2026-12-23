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
const TOP_LEVEL_ITEM_CLASS =
  "h-9 gap-2 px-2 text-[13px] font-medium text-sidebar-foreground group-data-[collapsible=icon]:size-8! group-data-[collapsible=icon]:p-2!";
const CHILD_ITEM_CLASS = "h-8 pr-2 pl-8 text-xs font-normal text-sidebar-foreground/75";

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
  const { state: sidebarState, setOpen } = useSidebar();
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
  const iconRail = sidebarState === "collapsed";
  const groupLabel = group.labelKey === undefined ? "" : t(group.labelKey);
  const openGroupFromRail = () => {
    setCollapsed(false);
    setOpen(true);
  };
  return (
    <SidebarGroup>
      {topLevel ? null : iconRail ? (
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              type="button"
              onClick={openGroupFromRail}
              aria-label={groupLabel}
              title={groupLabel}
              aria-expanded={!collapsed}
              className={TOP_LEVEL_ITEM_CLASS}
            >
              {group.icon === undefined ? null : <group.icon aria-hidden="true" />}
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      ) : (
        <SidebarGroupLabel className="h-9 p-0 text-sidebar-foreground">
          <button
            type="button"
            onClick={toggle}
            aria-expanded={!collapsed}
            className="hover:bg-sidebar-accent hover:text-sidebar-accent-foreground flex h-full w-full items-center gap-2 rounded-md px-2 text-left text-[13px] font-medium"
          >
            {group.icon === undefined ? null : (
              <group.icon className="size-4 shrink-0" aria-hidden="true" />
            )}
            <span className="min-w-0 flex-1 truncate">{groupLabel}</span>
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
      {iconRail && !topLevel ? null : collapsed ? null : (
        <SidebarGroupContent>
          <SidebarMenu>
            {group.items.map((item) => {
              const label = t(item.labelKey);
              if (item.disabled) {
                return (
                  <SidebarMenuItem key={item.to}>
                    <SidebarMenuButton
                      disabled
                      title={t("nav.pending")}
                      className={cn(
                        topLevel ? TOP_LEVEL_ITEM_CLASS : CHILD_ITEM_CLASS,
                        "hover:bg-transparent cursor-not-allowed opacity-50",
                      )}
                    >
                      {topLevel ? <item.icon aria-hidden="true" /> : null}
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
                    className={topLevel ? TOP_LEVEL_ITEM_CLASS : CHILD_ITEM_CLASS}
                  >
                    {topLevel ? <item.icon aria-hidden="true" /> : null}
                    {/* hide-menu lets the icon-mode hover expansion re-show the label */}
                    <span className="hide-menu">{label}</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              );
            })}
          </SidebarMenu>
        </SidebarGroupContent>
      )}
      {group.separatorAfter === true ? (
        <div
          role="separator"
          data-slot="sidebar-section-separator"
          className="bg-sidebar-border mx-2 my-1 h-px shrink-0 group-data-[collapsible=icon]:mx-2"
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
