"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { supabase } from "@/lib/supabase";
import { api, type BotConfig } from "@/lib/api";
import { deriveOwned } from "@/lib/entitlements";
import { useSidebar } from "@/components/SidebarContext";
import { BrandMark } from "@/components/Logo";

/* ── Icons ───────────────────────────────────────────────────────────────── */
function IconDashboard() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M3 12l2-2m0 0l7-7 7 7M5 10v10a1 1 0 001 1h3m10-11l2 2m-2-2v10a1 1 0 01-1 1h-3m-6 0a1 1 0 001-1v-4a1 1 0 011-1h2a1 1 0 011 1v4a1 1 0 001 1m-6 0h6" />
    </svg>
  );
}
function IconProducts() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
    </svg>
  );
}
function IconOrders() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z" />
    </svg>
  );
}
function IconCustomers() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M17 20h5v-2a4 4 0 00-3-3.87M9 20H4v-2a4 4 0 013-3.87m6-1.13a4 4 0 10-4-4 4 4 0 004 4zm6 0a3 3 0 10-2.5-4.5" />
    </svg>
  );
}
function IconConnections() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M13.5 6.5l4 4m-9 3l-2 2a3 3 0 004 4l2-2m1-9l2-2a3 3 0 014 4l-2 2m-7 3l4-4" />
    </svg>
  );
}
function IconReviews() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M11.48 3.5l2.07 4.2 4.63.67-3.35 3.27.79 4.61-4.14-2.18-4.14 2.18.79-4.61L4.8 8.37l4.63-.67 2.05-4.2z" />
    </svg>
  );
}
function IconWebsite() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
    </svg>
  );
}
function IconWhatsApp() {
  return (
    <svg className="w-4.5 h-4.5" fill="currentColor" viewBox="0 0 24 24">
      <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
    </svg>
  );
}
function IconInstagram() {
  return (
    <svg className="w-4.5 h-4.5" fill="currentColor" viewBox="0 0 24 24">
      <path d="M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zM12 0C8.741 0 8.333.014 7.053.072 2.695.272.273 2.69.073 7.052.014 8.333 0 8.741 0 12c0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98C8.333 23.986 8.741 24 12 24c3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98C15.668.014 15.259 0 12 0zm0 5.838a6.162 6.162 0 100 12.324 6.162 6.162 0 000-12.324zM12 16a4 4 0 110-8 4 4 0 010 8zm6.406-11.845a1.44 1.44 0 100 2.881 1.44 1.44 0 000-2.881z" />
    </svg>
  );
}
function IconMarketing() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z" />
    </svg>
  );
}
function IconBilling() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M3 10h18M7 15h1m4 0h1m-7 4h12a3 3 0 003-3V8a3 3 0 00-3-3H6a3 3 0 00-3 3v8a3 3 0 003 3z" />
    </svg>
  );
}
function IconSettings() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z" />
      <path strokeLinecap="round" strokeLinejoin="round" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z" />
    </svg>
  );
}
function IconHelp() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M8.228 9c.549-1.165 2.03-2 3.772-2 2.21 0 4 1.343 4 3 0 1.4-1.278 2.575-3.006 2.907-.542.104-.994.54-.994 1.093m0 3h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
    </svg>
  );
}
function IconLogout() {
  return (
    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1" />
    </svg>
  );
}
function IconChevron({ open }: { open: boolean }) {
  return (
    <svg className={`w-3.5 h-3.5 transition-transform duration-200 ${open ? "rotate-90" : ""}`} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M9 5l7 7-7 7" />
    </svg>
  );
}
function IconLock() {
  return (
    <svg className="w-3 h-3" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z" />
    </svg>
  );
}
function IconPlus() {
  return (
    <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M12 4v16m8-8H4" />
    </svg>
  );
}
function IconSun() {
  return (
    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M12 3v1m0 16v1m9-9h-1M4 12H3m15.364-6.364l-.707.707M6.343 17.657l-.707.707m12.728 0l-.707-.707M6.343 6.343l-.707-.707M12 8a4 4 0 100 8 4 4 0 000-8z" />
    </svg>
  );
}
function IconMoon() {
  return (
    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M20.354 15.354A9 9 0 018.646 3.646 9.003 9.003 0 0012 21a9.003 9.003 0 008.354-5.646z" />
    </svg>
  );
}
function IconCollapse({ collapsed }: { collapsed: boolean }) {
  return (
    <svg className={`w-4 h-4 transition-transform duration-200 ${collapsed ? "rotate-180" : ""}`} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M11 19l-7-7 7-7m8 14l-7-7 7-7" />
    </svg>
  );
}
function IconClose() {
  return (
    <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M6 18L18 6M6 6l12 12" />
    </svg>
  );
}
function IconAdmin() {
  return (
    <svg className="w-4.5 h-4.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
    </svg>
  );
}

/* ── Sidebar nav item ─────────────────────────────────────────────────────── */
function NavItem({
  href,
  icon,
  label,
  badge,
  locked,
  lockedHref,
  exact,
}: {
  href: string;
  icon: React.ReactNode;
  label: string;
  badge?: string;
  locked?: boolean;
  lockedHref?: string;
  exact?: boolean;
}) {
  const pathname = usePathname();
  const { collapsed } = useSidebar();
  const active = exact ? pathname === href : pathname === href || pathname.startsWith(href + "/") || pathname.startsWith(href);

  return (
    <Link
      href={locked ? lockedHref ?? "#" : href}
      title={label}
      className={`flex items-center gap-3 px-3 py-3 lg:py-2.5 rounded-xl text-sm font-medium transition-all duration-150 group ${
        collapsed ? "lg:justify-center lg:gap-0 lg:px-0" : ""
      } ${
        active
          ? "text-white"
          : locked
          ? "text-slate-600 cursor-not-allowed"
          : "text-slate-400 hover:text-white hover:bg-white/5"
      }`}
      style={active ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)" } : {}}
      onClick={locked && !lockedHref ? (e) => e.preventDefault() : undefined}
    >
      <span
        className={`relative ${locked ? "text-slate-600" : active ? "" : "text-slate-500 group-hover:text-slate-300"}`}
        style={active ? { color: "var(--brand)" } : {}}
      >
        {icon}
        {/* collapsed rail: badge becomes a dot on the icon */}
        {badge && !locked && (
          <span
            className={`absolute -right-1 -top-1 hidden h-2 w-2 rounded-full ${collapsed ? "lg:block" : ""}`}
            style={{ backgroundColor: "var(--brand)" }}
          />
        )}
      </span>
      <span className={`flex-1 ${collapsed ? "lg:hidden" : ""}`}>{label}</span>
      {locked && <span className={collapsed ? "lg:hidden" : ""}><IconLock /></span>}
      {badge && !locked && (
        <span
          className={`rounded-full text-white text-[10px] font-bold px-1.5 py-0.5 min-w-[18px] text-center ${collapsed ? "lg:hidden" : ""}`}
          style={{ backgroundColor: "var(--brand)" }}
        >
          {badge}
        </span>
      )}
    </Link>
  );
}

/* ── Sub-nav item (indented) ──────────────────────────────────────────────── */
function SubNavItem({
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
          : "text-slate-500 hover:text-slate-200"
      }`}
      style={active ? { color: "var(--brand)" } : {}}
    >
      <span
        className={`w-1 h-1 rounded-full shrink-0 ${active ? "" : "bg-slate-700"}`}
        style={active ? { backgroundColor: "var(--brand)" } : {}}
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
              : { backgroundColor: "var(--brand-soft)", color: "var(--brand)" }
          }
        >
          {badge}
        </span>
      )}
    </Link>
  );
}

/* ── Collapsible section ─────────────────────────────────────────────────── */
function NavSection({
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
            ? "text-slate-600 cursor-not-allowed"
            : "text-slate-400 hover:text-white hover:bg-white/5"
        }`}
        style={isActivePath ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)" } : {}}
      >
        <span
          className={`relative ${isActivePath ? "" : locked ? "text-slate-600" : "text-slate-500"}`}
          style={isActivePath ? { color: "var(--brand)" } : {}}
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

/* ── Main Sidebar ─────────────────────────────────────────────────────────── */
export default function Sidebar() {
  const router = useRouter();
  const { collapsed, toggleCollapsed, expand, mobileOpen, setMobileOpen } = useSidebar();
  const [email, setEmail] = useState<string | null>(null);
  const [bot, setBot] = useState<BotConfig | null>(null);
  const [needsReply, setNeedsReply] = useState(0);
  // Open, high-buying-intent leads (E2) — same predicate as the Leads page's own
  // "🔥 Hot leads" pill (intent='high' AND status='new'), so the two numbers
  // never disagree.
  const [hotLeads, setHotLeads] = useState(0);
  const [theme, setTheme] = useState<"dark" | "light">("light");
  const [isAdmin, setIsAdmin] = useState(false);
  // Owned pillars (test or active). null = still loading (don't lock yet, avoids a flash).
  const [owned, setOwned] = useState<Set<string> | null>(null);

  // Which pillars this workspace owns (test/active). all_access unlocks everything.
  // Re-runnable so a freshly-seeded entitlement (signup ProductBootstrap) or a
  // go-live purchase unlocks the sidebar WITHOUT a manual refresh.
  const loadOwned = useCallback(() => {
    api.myProducts()
      .then((r) => setOwned(deriveOwned(r.entitlements)))
      .catch(() => setOwned(new Set()));
  }, []);

  // Load the workspace's bot (prefer the active one). Extracted so it can re-run when
  // a bot is created (the "bots:updated" event) or on navigation into /bots/* — so the
  // WhatsApp sub-nav appears immediately after setup, not only after a manual refresh.
  const loadBots = useCallback(() => {
    api.listBots().then((bots) => {
      if (bots.length > 0) setBot(bots.find((b) => !b.disabled) ?? bots[0]);
    }).catch(() => {});
  }, []);

  useEffect(() => {
    supabase.auth.getSession().then(({ data }) =>
      setEmail(data.session?.user?.email ?? null)
    );
    const { data: sub } = supabase.auth.onAuthStateChange((_e, session) =>
      setEmail(session?.user?.email ?? null)
    );
    loadBots();
    api.dashboardStats().then((s) => {
      setNeedsReply(s.needs_reply ?? 0);
      setHotLeads(s.hot_leads ?? 0);
    }).catch(() => {});
    api.adminMe().then((me) => setIsAdmin(me.is_admin)).catch(() => {});
    loadOwned();
    // Re-fetch entitlements when they change (seed at signup / paid go-live), and the
    // bot when one is created (so the WhatsApp section opens without a page refresh).
    window.addEventListener("entitlements:updated", loadOwned);
    window.addEventListener("bots:updated", loadBots);

    // read saved theme
    try {
      const saved = (localStorage.getItem("od-theme") as "dark" | "light") || "light";
      setTheme(saved);
      document.documentElement.setAttribute("data-theme", saved);
    } catch {}

    return () => {
      sub.subscription.unsubscribe();
      window.removeEventListener("entitlements:updated", loadOwned);
      window.removeEventListener("bots:updated", loadBots);
    };
  }, [loadOwned, loadBots]);

  // Safety net: if we land on a /bots/* route without a loaded bot yet (e.g. straight
  // after setup), fetch it so the sub-nav fills in.
  const pathname = usePathname();
  useEffect(() => {
    if (!bot && pathname.startsWith("/bots/")) loadBots();
  }, [pathname, bot, loadBots]);

  const toggleTheme = () => {
    const next = theme === "dark" ? "light" : "dark";
    setTheme(next);
    try {
      localStorage.setItem("od-theme", next);
      document.documentElement.setAttribute("data-theme", next);
    } catch {}
  };

  const signOut = async () => {
    await supabase.auth.signOut();
    router.replace("/login");
  };

  const botId = bot?.id;
  // Lock a pillar only once entitlements have loaded (owned !== null) and it's absent.
  const locked = (sku: string) => owned !== null && !owned.has(sku);
  // Cap a sidebar count badge so a busy inbox never blows out the pill's width.
  const capBadge = (n: number) => (n > 99 ? "99+" : String(n));

  const Mark = <BrandMark className="h-8 w-8 shrink-0" />;

  return (
    <aside
      className={`fixed lg:sticky top-0 left-0 z-50 lg:z-auto flex h-screen shrink-0 flex-col overflow-y-auto transition-[transform,width] duration-200 ease-out w-72 ${
        collapsed ? "lg:w-[76px]" : "lg:w-60"
      } ${mobileOpen ? "translate-x-0" : "-translate-x-full lg:translate-x-0"}`}
      style={{ backgroundColor: "var(--bg-sidebar)", borderRight: "1px solid rgba(255,255,255,0.06)" }}
    >
      {/* Logo + collapse / close controls */}
      <div className={`px-3 py-5 flex items-center gap-2.5 shrink-0 ${collapsed ? "lg:flex-col lg:gap-3" : ""}`}>
        {/* collapsed desktop rail: the mark itself expands the sidebar */}
        {collapsed && (
          <button onClick={expand} title="Expand sidebar" className="hidden lg:block">
            {Mark}
          </button>
        )}
        {/* mobile + expanded-desktop: full logo */}
        <div className={`flex items-center gap-2.5 min-w-0 ${collapsed ? "lg:hidden" : ""}`}>
          {Mark}
          <span className="text-base font-bold text-white truncate" style={{ letterSpacing: "-0.02em" }}>
            SmartSeller
          </span>
        </div>
        {/* desktop collapse toggle (only when expanded) */}
        {!collapsed && (
          <button
            onClick={toggleCollapsed}
            title="Collapse sidebar"
            className="ml-auto hidden lg:grid h-8 w-8 place-items-center rounded-lg text-slate-500 hover:text-slate-200 hover:bg-white/5 transition-colors"
          >
            <IconCollapse collapsed={collapsed} />
          </button>
        )}
        {/* mobile close */}
        <button
          onClick={() => setMobileOpen(false)}
          title="Close menu"
          className="ml-auto lg:hidden grid h-8 w-8 place-items-center rounded-lg text-slate-400 hover:text-white hover:bg-white/5 transition-colors"
        >
          <IconClose />
        </button>
      </div>

      {/* Nav */}
      <nav className="flex-1 px-3 space-y-0.5 pb-4">
        <NavItem href="/" icon={<IconDashboard />} label="Dashboard" exact />

        {/* Products — the shared catalogue, powers every channel (Phase F.5) */}
        <NavItem href="/products" icon={<IconProducts />} label="Products" exact />

        {/* Orders — website orders & bookings (Phase G1.5) */}
        <NavItem href="/orders" icon={<IconOrders />} label="Orders" exact />

        {/* Customers — unified profile per person, across every channel (Customer 360).
            Non-exact so the /customers/[phone] profile keeps the nav highlighted. */}
        <NavItem href="/customers" icon={<IconCustomers />} label="Customers" />

        {/* Connections — the connector hub (external store + courier). LOCKED for
            Phase 1 (WhatsApp-only launch, founder 2026-12-06): shown with a lock and
            routed to Subscriptions like the other coming-soon pillars. */}
        <NavItem href="/connector" icon={<IconConnections />} label="Connections" locked lockedHref="/billing" />

        {/* Website (Phase G1) */}
        <NavSection icon={<IconWebsite />} label="Website" activePrefix={["/website"]} locked={locked("website")} lockedHref="/billing">
          <SubNavItem href="/website" label="Overview" />
          <SubNavItem href="/website/editor" label="Design / Editor" />
          <SubNavItem href="/website/discounts" label="Discounts" />
          {/* Payments: partner integration, admin-only in the initial phase. */}
          {isAdmin && <SubNavItem href="/payments" label="Payments" />}
        </NavSection>

        {/* Reviews — Google reputation collection via QR */}
        <NavSection icon={<IconReviews />} label="Reviews" activePrefix="/reviews" locked={locked("reviews")} lockedHref="/billing">
          <SubNavItem href="/reviews" label="Overview" />
          <SubNavItem href="/reviews/feedback" label="Feedback" />
          <SubNavItem href="/reviews/settings" label="Connect Google" />
        </NavSection>

        {/* WhatsApp — owns the bot-scoped tabs AND the workspace-scoped /broadcasts area. */}
        <NavSection
          icon={<IconWhatsApp />}
          label="WhatsApp"
          defaultOpen={!locked("whatsapp")}
          activePrefix={["/bots", "/broadcasts"]}
          locked={locked("whatsapp")}
          lockedHref="/billing"
          dot={needsReply > 0 || hotLeads > 0}
          dotTone={hotLeads > 0 ? "danger" : "brand"}
        >
          {botId ? (
            <>
              <SubNavItem href={`/bots/${botId}`} label="Overview" exact />
              <SubNavItem
                href={`/bots/${botId}/chats`}
                label="Conversations"
                badge={needsReply > 0 ? capBadge(needsReply) : undefined}
                badgeTitle={needsReply > 0 ? `${needsReply} ${needsReply === 1 ? "chat needs" : "chats need"} a reply` : undefined}
              />
              <SubNavItem
                href={`/bots/${botId}/orders`}
                label="Leads"
                badge={hotLeads > 0 ? capBadge(hotLeads) : undefined}
                badgeTitle={hotLeads > 0 ? `${hotLeads} hot ${hotLeads === 1 ? "lead" : "leads"} waiting` : undefined}
                badgeTone="danger"
              />
              <SubNavItem href="/broadcasts" label="Broadcasts" />
              <SubNavItem href={`/bots/${botId}/teach`} label="Teach your bot" />
              <SubNavItem href={`/bots/${botId}/settings`} label="Configuration" />
              <SubNavItem href={`/bots/${botId}/test`} label="Test Chat" />
            </>
          ) : (
            <SubNavItem href="/setup" label="Set up your bot" />
          )}
        </NavSection>

        {/* Instagram — entitlement-gated (locked teaser until the workspace owns it) */}
        <NavSection icon={<IconInstagram />} label="Instagram" activePrefix="/instagram" locked={locked("instagram")} lockedHref="/billing">
          <SubNavItem href="/instagram" label="Overview" />
        </NavSection>

        {/* Marketing — the paid-ads pillar (Meta/Google Ads + Analytics). Coming soon:
            the lock reads as "not available yet" and the click opens the teaser page
            (not an entitlement upsell, so lockedHref points at /marketing, not billing). */}
        <NavSection icon={<IconMarketing />} label="Marketing" activePrefix="/marketing" locked lockedHref="/marketing" />

        {/* Divider */}
        <div className="my-2" style={{ borderTop: "1px solid rgba(255,255,255,0.06)" }} />

        {/* Platform Admin — opens the dedicated admin panel in its own tab */}
        {isAdmin && (
          <a
            href="/admin"
            target="_blank"
            rel="noopener noreferrer"
            title="Admin Panel"
            className={`group flex items-center gap-3 px-3 py-3 lg:py-2.5 rounded-xl text-sm font-medium transition-all duration-150 text-slate-400 hover:text-white hover:bg-white/5 ${collapsed ? "lg:justify-center lg:gap-0 lg:px-0" : ""}`}
          >
            <span className="text-slate-500 group-hover:text-slate-300"><IconAdmin /></span>
            <span className={`flex-1 ${collapsed ? "lg:hidden" : ""}`}>Admin Panel</span>
            <svg className={`w-3.5 h-3.5 text-slate-600 group-hover:text-slate-400 ${collapsed ? "lg:hidden" : ""}`} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M10 6H6a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2v-4M14 4h6m0 0v6m0-6L10 14" />
            </svg>
          </a>
        )}

        <NavItem href="/billing" icon={<IconBilling />} label="Subscriptions" exact />
        <NavItem href="/settings" icon={<IconSettings />} label="Settings" />
        <NavItem href="/help" icon={<IconHelp />} label="Help" />
      </nav>

      {/* New bot button */}
      {!botId && (
        <div className="px-3 pb-3">
          <Link
            href="/setup"
            title="Set up your bot"
            className={`flex items-center justify-center gap-2 w-full py-2.5 rounded-xl text-sm font-semibold text-white transition-all ${
              collapsed ? "lg:px-0" : ""
            }`}
            style={{ backgroundColor: "var(--brand)" }}
          >
            <IconPlus />
            <span className={collapsed ? "lg:hidden" : ""}>Set up your bot</span>
          </Link>
        </div>
      )}

      {/* User row + theme toggle + sign out */}
      <div
        className="px-3 py-3 shrink-0 space-y-2"
        style={{ borderTop: "1px solid rgba(255,255,255,0.06)" }}
      >
        {/* Theme toggle */}
        <button
          onClick={toggleTheme}
          title={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
          className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-xl text-xs font-medium text-slate-400 hover:text-slate-200 hover:bg-white/5 transition-all ${
            collapsed ? "lg:justify-center lg:px-0" : ""
          }`}
        >
          {theme === "dark" ? <IconSun /> : <IconMoon />}
          <span className={collapsed ? "lg:hidden" : ""}>{theme === "dark" ? "Light mode" : "Dark mode"}</span>
        </button>

        {/* Email + sign out */}
        {email && (
          <div className={`flex items-center justify-between gap-2 ${collapsed ? "lg:flex-col lg:gap-2" : ""}`}>
            <div className="flex items-center gap-2 min-w-0">
              <div
                className="w-7 h-7 rounded-full flex items-center justify-center text-white text-xs font-bold shrink-0"
                style={{ backgroundColor: "var(--brand)" }}
                title={email}
              >
                {email[0].toUpperCase()}
              </div>
              <span className={`text-xs text-slate-400 truncate ${collapsed ? "lg:hidden" : ""}`}>{email}</span>
            </div>
            <button
              onClick={signOut}
              title="Sign out"
              className="shrink-0 p-1.5 rounded-lg text-slate-500 hover:text-red-400 hover:bg-red-400/10 transition-colors"
            >
              <IconLogout />
            </button>
          </div>
        )}
      </div>
    </aside>
  );
}
