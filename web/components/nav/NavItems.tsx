"use client";

// The sidebar's row components: a top-level item, an indented sub-item, and a collapsible
// section. Colours come from the --nav-* tokens in globals.css (defaults = the core CRM's
// values; a vertical such as pet mode re-points them).
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState } from "react";
import { useSidebar } from "@/components/SidebarContext";
import { IconChevron, IconLock } from "@/components/nav/NavIcons";

/* ── Sidebar nav item ─────────────────────────────────────────────────────── */
export function NavItem({
  href,
  icon,
  label,
  badge,
  chip,
  locked,
  lockedHref,
  lockedNote,
  exact,
  activePrefix,
}: {
  href: string;
  icon: React.ReactNode;
  label: string;
  badge?: string;
  /** Small mono status chip (e.g. "Soon"); replaces the lock icon when both apply. */
  chip?: string;
  locked?: boolean;
  /** Where a locked item still goes (upsell / explainer). Without it the click is a no-op. */
  lockedHref?: string;
  /** Why it's locked, read by screen readers: "<label>, <note>" (e.g. "early access"). */
  lockedNote?: string;
  exact?: boolean;
  /** Also lit on these route roots (e.g. the pet WhatsApp item on /bots and /broadcasts). */
  activePrefix?: string[];
}) {
  const pathname = usePathname();
  const { collapsed } = useSidebar();
  const active =
    (exact ? pathname === href : pathname === href || pathname.startsWith(href + "/") || pathname.startsWith(href)) ||
    !!activePrefix?.some((p) => pathname.startsWith(p));

  return (
    <Link
      href={locked ? lockedHref ?? "#" : href}
      title={label}
      aria-label={locked && lockedNote ? `${label}, ${lockedNote}` : undefined}
      className={`flex items-center gap-3 px-3 py-3 lg:py-2.5 rounded-xl text-sm font-medium transition-all duration-150 group ${
        collapsed ? "lg:justify-center lg:gap-0 lg:px-0" : ""
      } ${
        active
          ? "text-white"
          : locked
          ? `text-(--nav-locked-fg) ${lockedHref ? "cursor-pointer" : "cursor-not-allowed"}`
          : "text-(--nav-fg) hover:text-white hover:bg-white/5"
      }`}
      style={active ? { backgroundColor: "var(--nav-bg-active)", color: "var(--nav-fg-active)" } : {}}
      onClick={locked && !lockedHref ? (e) => e.preventDefault() : undefined}
    >
      <span
        className={`relative ${locked ? "text-(--nav-locked-fg)" : active ? "" : "text-(--nav-sub-fg) group-hover:text-slate-300"}`}
        style={active ? { color: "var(--nav-icon-active)" } : {}}
      >
        {icon}
        {/* collapsed rail: badge becomes a dot on the icon */}
        {badge && !locked && (
          <span
            className={`absolute -right-1 -top-1 hidden h-2 w-2 rounded-full ${collapsed ? "lg:block" : ""}`}
            style={{ backgroundColor: "var(--nav-dot)" }}
          />
        )}
      </span>
      <span className={`flex-1 ${collapsed ? "lg:hidden" : ""}`}>{label}</span>
      {chip && (
        <span
          className={`pet-mono rounded-full px-1.5 py-0.5 ${collapsed ? "lg:hidden" : ""}`}
          style={{ backgroundColor: "var(--nav-chip-bg)", color: "var(--nav-fg)", fontSize: "10px" }}
        >
          {chip}
        </span>
      )}
      {locked && !chip && <span className={collapsed ? "lg:hidden" : ""}><IconLock /></span>}
      {badge && !locked && (
        <span
          className={`rounded-full text-white text-[10px] font-bold px-1.5 py-0.5 min-w-[18px] text-center ${collapsed ? "lg:hidden" : ""}`}
          style={{ backgroundColor: "var(--nav-count-bg)" }}
        >
          {badge}
        </span>
      )}
    </Link>
  );
}

/* ── Sub-nav item (indented) ──────────────────────────────────────────────── */
export function SubNavItem({
  href,
  label,
  badge,
  badgeTone = "brand",
  badgeTitle,
  locked,
  exact,
}: {
  href: string;
  label: string;
  badge?: string;
  badgeTitle?: string; // what the number counts (tooltip + screen readers)
  // "brand" = the ambient orange used for "needs reply" etc; "danger" = a
  // visually distinct red for something that needs urgent attention (hot leads),
  // so the two badge kinds never look like the same signal.
  badgeTone?: "brand" | "danger";
  locked?: boolean;
  exact?: boolean;
}) {
  const pathname = usePathname();
  // exact: highlight ONLY on the precise path (so a section "Overview" at /bots/{id}
  // doesn't stay lit on /bots/{id}/chats etc.). Non-exact keeps child routes lit.
  const active = exact ? pathname === href : pathname === href || pathname.startsWith(href + "/");

  return (
    <Link
      href={locked ? "#" : href}
      onClick={locked ? (e) => e.preventDefault() : undefined}
      className={`flex items-center gap-2.5 pl-10 pr-3 py-3 lg:py-2 rounded-lg text-sm transition-all duration-150 ${
        active
          ? "font-medium"
          : locked
          ? "text-slate-700 cursor-not-allowed"
          : "text-(--nav-sub-fg) hover:text-slate-200"
      }`}
      style={active ? { color: "var(--nav-coral-on-ink)" } : {}}
    >
      <span
        className={`w-1 h-1 rounded-full shrink-0 ${active ? "" : "bg-slate-700"}`}
        style={active ? { backgroundColor: "var(--nav-coral-on-ink)" } : {}}
      />
      <span className="flex-1">{label}</span>
      {locked && <IconLock />}
      {badge && !locked && (
        <span
          className="rounded-full text-[10px] font-semibold px-1.5 py-0.5"
          title={badgeTitle}
          aria-label={badgeTitle}
          style={
            badgeTone === "danger"
              ? { backgroundColor: "var(--danger-soft)", color: "var(--danger)" }
              : { backgroundColor: "var(--nav-badge-bg)", color: "var(--nav-badge-fg)" }
          }
        >
          {badge}
        </span>
      )}
    </Link>
  );
}

/* ── Collapsible section ─────────────────────────────────────────────────── */
export function NavSection({
  icon,
  label,
  defaultOpen,
  activePrefix,
  locked,
  lockedHref,
  // A section's badge lives on its children (e.g. the "Leads" sub-item's count),
  // which are hidden entirely on the collapsed icon-only rail — so without this,
  // a collapsed WhatsApp icon would give no hint that something inside needs
  // attention. `dot` surfaces that as a small indicator on the icon itself,
  // same pattern as NavItem's collapsed badge dot.
  dot,
  dotTone = "brand",
  children,
}: {
  icon: React.ReactNode;
  label: string;
  defaultOpen?: boolean;
  activePrefix?: string | string[];
  locked?: boolean;
  lockedHref?: string;
  dot?: boolean;
  dotTone?: "brand" | "danger";
  children?: React.ReactNode;
}) {
  const pathname = usePathname();
  const router = useRouter();
  const { collapsed, isDesktop, expand } = useSidebar();
  // A section can own more than one route root (e.g. WhatsApp owns /bots AND the
  // workspace-scoped /broadcasts area) — light up on any of them.
  const prefixes = activePrefix ? (Array.isArray(activePrefix) ? activePrefix : [activePrefix]) : [];
  const isActivePath = prefixes.some((p) => pathname.startsWith(p));
  const [open, setOpen] = useState(defaultOpen || isActivePath);

  const onClick = () => {
    // A locked pillar is an upsell — clicking it goes to Subscriptions.
    if (locked) {
      if (lockedHref) router.push(lockedHref);
      return;
    }
    // On the desktop rail there's no room for sub-items — a click expands the
    // sidebar and opens the section instead of toggling in place.
    if (collapsed && isDesktop) {
      expand();
      setOpen(true);
      return;
    }
    setOpen((o) => !o);
  };

  return (
    <div>
      <button
        onClick={onClick}
        title={label}
        className={`w-full flex items-center gap-3 px-3 py-3 lg:py-2.5 rounded-xl text-sm font-medium transition-all duration-150 ${
          collapsed ? "lg:justify-center lg:gap-0 lg:px-0" : ""
        } ${
          isActivePath
            ? ""
            : locked
            ? `text-(--nav-locked-fg) ${lockedHref ? "cursor-pointer" : "cursor-not-allowed"}`
            : "text-(--nav-fg) hover:text-white hover:bg-white/5"
        }`}
        style={isActivePath ? { backgroundColor: "var(--nav-bg-active)", color: "var(--nav-fg-active)" } : {}}
      >
        <span
          className={`relative ${isActivePath ? "" : locked ? "text-(--nav-locked-fg)" : "text-(--nav-sub-fg)"}`}
          style={isActivePath ? { color: "var(--nav-icon-active)" } : {}}
        >
          {icon}
          {dot && !locked && (
            <span
              className={`absolute -right-1 -top-1 hidden h-2 w-2 rounded-full ${collapsed ? "lg:block" : ""}`}
              style={{ backgroundColor: dotTone === "danger" ? "var(--danger)" : "var(--brand)" }}
            />
          )}
        </span>
        <span className={`flex-1 text-left ${collapsed ? "lg:hidden" : ""}`}>{label}</span>
        <span className={collapsed ? "lg:hidden" : ""}>{locked ? <IconLock /> : <IconChevron open={!!open} />}</span>
      </button>
      {open && !locked && (
        <div className={`mt-0.5 space-y-0.5 ${collapsed ? "lg:hidden" : ""}`}>{children}</div>
      )}
    </div>
  );
}
