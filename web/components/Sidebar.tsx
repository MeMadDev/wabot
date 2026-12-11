"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import { supabase } from "@/lib/supabase";
import { api, primaryBot, type BotConfig } from "@/lib/api";
import { deriveOwned } from "@/lib/entitlements";
import { BOT_SETTINGS_LABEL, capBadge, hotLeadsLabel, NAV, needsReplyLabel, PET_INBOX_PREFIXES, type NavItemEntry, type NavItemKey } from "@/lib/nav";
import { invalidateConnectWhatsApp } from "@/lib/connectWhatsApp";
import { PET_BILL, PET_HOME } from "@/lib/pets";
import { onInboxUpdated } from "@/lib/inboxEvents";
import { clearVerticalCache, isLightOnly, readCachedVertical, savedTheme, THEME_KEY } from "@/lib/vertical";
import { MENU_BUTTON_ID, useSidebar } from "@/components/SidebarContext";
import { useVertical } from "@/components/VerticalProvider";
import { BrandMark } from "@/components/Logo";
import { PetMark, PetWordmark } from "@/components/pets/PetMark";
import { IconBell, IconPawPrint, IconPencil, IconReceipt, IconToday } from "@/components/pets/PetIcons";
import { NavItem, NavSection, SubNavItem } from "@/components/nav/NavItems";
import NotificationBell from "@/components/pwa/NotificationBell";
import { turnOffThisDevice } from "@/components/pwa/pushClient";
import {
  IconAdmin,
  IconBilling,
  IconClose,
  IconCollapse,
  IconConnections,
  IconCustomers,
  IconDashboard,
  IconHelp,
  IconInstagram,
  IconLogout,
  IconMarketing,
  IconMoon,
  IconOrders,
  IconPlus,
  IconProducts,
  IconReviews,
  IconSettings,
  IconSun,
  IconWebsite,
  IconWhatsApp,
} from "@/components/nav/NavIcons";

const STATS_DEBOUNCE_MS = 300;
const FOCUSABLE = 'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])';

/* ── Main Sidebar ─────────────────────────────────────────────────────────── */
export default function Sidebar() {
  const router = useRouter();
  const { collapsed, toggleCollapsed, expand, mobileOpen, setMobileOpen, isDesktop, setShellData } = useSidebar();
  const { vertical, isPet, granted, loading: verticalLoading } = useVertical();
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
  // false during SSR + hydration: the WhatsApp group renders open (the desktop default),
  // then remounts collapsed on phones (see the whatsapp renderer).
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);

  // Which pillars this workspace owns (test/active). all_access unlocks everything.
  // Re-runnable so a freshly-seeded entitlement (signup ProductBootstrap) or a
  // go-live purchase unlocks the sidebar WITHOUT a manual refresh.
  const loadOwned = useCallback(() => {
    api.myProducts()
      .then((r) => setOwned(deriveOwned(r.entitlements)))
      .catch(() => setOwned(new Set()));
  }, []);

  // Load the active mode's bot (prefer the enabled one). Re-runs when a bot is created
  // ("bots:updated"), on navigation into /bots/*, and when the mode changes, so the
  // WhatsApp links always point at this mode's bot. An empty list clears the bot, and
  // only the latest call may set it, so a slow answer from the old mode never wins.
  const botCall = useRef(0);
  const loadBots = useCallback(() => {
    const call = ++botCall.current;
    api.listBots().then((bots) => {
      if (call === botCall.current) setBot(primaryBot(bots));
    }).catch(() => {});
  }, []);
  // A mode switch: drop the old mode's bot at once (no stale link while the list loads).
  const onModeChange = useCallback(() => {
    setBot(null);
    invalidateConnectWhatsApp();
    loadBots();
  }, [loadBots]);

  useEffect(() => {
    supabase.auth.getSession().then(({ data }) =>
      setEmail(data.session?.user?.email ?? null)
    );
    const { data: sub } = supabase.auth.onAuthStateChange((_e, session) =>
      setEmail(session?.user?.email ?? null)
    );
    loadBots();
    api.adminMe().then((me) => setIsAdmin(me.is_admin)).catch(() => {});
    loadOwned();
    // Re-fetch entitlements when they change (seed at signup / paid go-live), and the
    // bot when one is created (so the WhatsApp section opens without a page refresh).
    window.addEventListener("entitlements:updated", loadOwned);
    window.addEventListener("bots:updated", loadBots);
    window.addEventListener("vertical:updated", onModeChange);

    // read saved theme (a light-only vertical keeps <html> light without touching the choice)
    const saved = savedTheme();
    setTheme(saved);
    if (!isLightOnly(readCachedVertical())) document.documentElement.setAttribute("data-theme", saved);

    return () => {
      sub.subscription.unsubscribe();
      window.removeEventListener("entitlements:updated", loadOwned);
      window.removeEventListener("bots:updated", loadBots);
      window.removeEventListener("vertical:updated", onModeChange);
    };
  }, [loadOwned, loadBots, onModeChange]);

  // Needs-reply / hot-lead counts (sidebar + phone bottom tabs). Refetched when the inbox
  // changes (reply, photo, template, Mark handled), on a push, when the tab comes back and
  // on navigation into the inbox or pet pages. Debounced; only the latest answer lands.
  const statsTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const statsCall = useRef(0);
  const refreshStats = useCallback(() => {
    clearTimeout(statsTimer.current);
    statsTimer.current = setTimeout(() => {
      const call = ++statsCall.current;
      api.dashboardStats().then((s) => {
        if (call !== statsCall.current) return;
        setNeedsReply(s.needs_reply ?? 0);
        setHotLeads(s.hot_leads ?? 0);
      }).catch(() => {});
    }, STATS_DEBOUNCE_MS);
  }, []);
  useEffect(() => {
    refreshStats();
    const offInbox = onInboxUpdated(refreshStats);
    const onVisible = () => {
      if (document.visibilityState === "visible") refreshStats();
    };
    const onSwMessage = (e: MessageEvent) => {
      if (e.data?.type === "push") refreshStats();
    };
    document.addEventListener("visibilitychange", onVisible);
    navigator.serviceWorker?.addEventListener("message", onSwMessage);
    return () => {
      offInbox();
      document.removeEventListener("visibilitychange", onVisible);
      navigator.serviceWorker?.removeEventListener("message", onSwMessage);
      clearTimeout(statsTimer.current);
    };
  }, [refreshStats]);

  // The mode can also change without that event (a later status refresh, e.g. on
  // "entitlements:updated", reports another mode): re-list when the known mode changes.
  const seenVertical = useRef<typeof vertical | undefined>(undefined);
  useEffect(() => {
    if (verticalLoading) return;
    if (seenVertical.current !== undefined && seenVertical.current !== vertical) onModeChange();
    seenVertical.current = vertical;
  }, [vertical, verticalLoading, onModeChange]);

  // Safety net: if we land on a /bots/* route without a loaded bot yet (e.g. straight
  // after setup), fetch it so the sub-nav fills in.
  const pathname = usePathname();
  useEffect(() => {
    if (!bot && pathname.startsWith("/bots/")) loadBots();
  }, [pathname, bot, loadBots]);
  useEffect(() => {
    if (pathname.startsWith("/bots/") || pathname === PET_HOME || pathname.startsWith(`${PET_HOME}/`)) refreshStats();
  }, [pathname, refreshStats]);

  // Mobile drawer (below lg): focus moves in, Tab stays inside, Esc closes, and focus
  // returns to the bottom tabs' More button on close.
  const asideRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!mobileOpen || isDesktop) return;
    const aside = asideRef.current;
    closeRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setMobileOpen(false);
        return;
      }
      if (e.key !== "Tab" || !aside) return;
      const items = Array.from(aside.querySelectorAll<HTMLElement>(FOCUSABLE)).filter((el) => el.offsetParent !== null);
      if (items.length === 0) return;
      const first = items[0];
      const last = items[items.length - 1];
      const active = document.activeElement;
      if (!aside.contains(active) || (e.shiftKey ? active === first : active === last)) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.getElementById(MENU_BUTTON_ID)?.focus();
    };
  }, [mobileOpen, isDesktop, setMobileOpen]);

  const toggleTheme = () => {
    const next = theme === "dark" ? "light" : "dark";
    setTheme(next);
    try {
      localStorage.setItem(THEME_KEY, next);
      document.documentElement.setAttribute("data-theme", next);
    } catch {}
  };

  const signOut = async () => {
    clearVerticalCache();
    // This phone stops getting the account's pings (needs the session, so before sign-out).
    await turnOffThisDevice(false);
    await supabase.auth.signOut();
    router.replace("/login");
  };

  const botId = bot?.id;
  // Lock a pillar only once entitlements have loaded (owned !== null) and it's absent.
  const locked = (sku: string) => owned !== null && !owned.has(sku);
  // Pet tools lock until SmartSeller switches them on (the page itself offers the free trial).
  const toolLocked = isPet && !verticalLoading && !granted;
  const navConfig = vertical ?? "standard";

  // The phone bottom tabs read these instead of fetching them again.
  const whatsappLocked = locked("whatsapp");
  useEffect(() => {
    setShellData({ botId, needsReply, hotLeads, whatsappLocked });
  }, [botId, needsReply, hotLeads, whatsappLocked, setShellData]);

  const Mark = isPet ? <PetMark className="h-8 w-8" /> : <BrandMark className="h-8 w-8 shrink-0" />;

  // One renderer per menu key; lib/nav.ts decides which appear and in what order.
  const petItem = (e: NavItemEntry, icon: React.ReactNode) => (
    <NavItem
      href={e.href!}
      icon={icon}
      label={e.label}
      chip={e.chip}
      exact={e.exact}
      locked={e.tool && toolLocked}
      lockedHref={e.href}
      lockedNote="free trial not started"
    />
  );
  const renderers: Record<NavItemKey, (e: NavItemEntry) => React.ReactNode> = {
    dashboard: (e) => <NavItem href={e.href!} icon={<IconDashboard />} label={e.label} exact={e.exact} />,

    // Products — the shared catalogue, powers every channel (Phase F.5)
    products: (e) => <NavItem href={e.href!} icon={<IconProducts />} label={e.label} exact={e.exact} />,

    // Orders — website orders & bookings (Phase G1.5)
    orders: (e) => <NavItem href={e.href!} icon={<IconOrders />} label={e.label} exact={e.exact} />,

    // Customers — unified profile per person, across every channel (Customer 360).
    // Non-exact so the /customers/[phone] profile keeps the nav highlighted.
    customers: (e) => <NavItem href={e.href!} icon={<IconCustomers />} label={e.label} />,

    // Connections — the connector hub (external store + courier). LOCKED for
    // Phase 1 (WhatsApp-only launch, founder 2026-12-06): shown with a lock and
    // routed to Subscriptions like the other coming-soon pillars.
    connections: (e) => <NavItem href={e.href!} icon={<IconConnections />} label={e.label} locked lockedHref="/billing" />,

    // Website (Phase G1)
    website: (e) => (
      <NavSection icon={<IconWebsite />} label={e.label} activePrefix={["/website"]} locked={locked("website")} lockedHref="/billing">
        <SubNavItem href="/website" label="Overview" />
        <SubNavItem href="/website/editor" label="Design / Editor" />
        <SubNavItem href="/website/discounts" label="Discounts" />
        {/* Payments: partner integration, admin-only in the initial phase. */}
        {isAdmin && <SubNavItem href="/payments" label="Payments" />}
      </NavSection>
    ),

    // Reviews — Google reputation collection via QR
    reviews: (e) => (
      <NavSection icon={<IconReviews />} label={e.label} activePrefix="/reviews" locked={locked("reviews")} lockedHref="/billing">
        <SubNavItem href="/reviews" label="Overview" />
        <SubNavItem href="/reviews/feedback" label="Feedback" />
        <SubNavItem href="/reviews/settings" label="Connect Google" />
      </NavSection>
    ),

    // WhatsApp — owns the bot-scoped tabs AND the workspace-scoped /broadcasts area.
    whatsapp: (e) => {
      const conversations = botId && (
        <SubNavItem
          href={`/bots/${botId}/chats`}
          label="Conversations"
          badge={needsReply > 0 ? capBadge(needsReply) : undefined}
          badgeTitle={needsReply > 0 ? needsReplyLabel(needsReply) : undefined}
        />
      );
      const leads = botId && (
        <SubNavItem
          href={`/bots/${botId}/orders`}
          label="Leads"
          badge={hotLeads > 0 ? capBadge(hotLeads) : undefined}
          badgeTitle={hotLeads > 0 ? hotLeadsLabel(hotLeads) : undefined}
          badgeTone="danger"
        />
      );
      // Pet mode: one item, no open group, so Products, Orders, Billing, Settings and Help
      // stay above the fold at 1440×800. The bot's own pages sit in tabs under the page
      // header (PetBotTabs); Broadcasts is a card on Overview.
      if (isPet) {
        return (
          <NavItem
            href={botId ? `/bots/${botId}/chats` : "/setup"}
            icon={<IconWhatsApp />}
            label={e.label}
            badge={needsReply > 0 ? capBadge(needsReply) : undefined}
            locked={locked("whatsapp")}
            lockedHref="/billing"
            activePrefix={PET_INBOX_PREFIXES}
          />
        );
      }
      // Phones and tablets: the group starts collapsed (7 sub-items push Subscriptions,
      // Settings and Help below the fold) unless the current route is inside it, which
      // NavSection opens on its own. The key remounts it once the breakpoint is known.
      return (
        <NavSection
          key={isDesktop ? "desktop" : mounted ? "phone" : "ssr"}
          icon={<IconWhatsApp />}
          label={e.label}
          defaultOpen={!locked("whatsapp") && (isDesktop || !mounted)}
          activePrefix={["/bots", "/broadcasts"]}
          locked={locked("whatsapp")}
          lockedHref="/billing"
          dot={needsReply > 0 || hotLeads > 0}
          dotTone={hotLeads > 0 ? "danger" : "brand"}
        >
          {botId ? (
            <>
              <SubNavItem href={`/bots/${botId}`} label="Overview" exact />
              {conversations}
              {leads}
              <SubNavItem href="/broadcasts" label="Broadcasts" />
              <SubNavItem href={`/bots/${botId}/teach`} label="Teach your bot" />
              <SubNavItem href={`/bots/${botId}/settings`} label={BOT_SETTINGS_LABEL.standard} />
              <SubNavItem href={`/bots/${botId}/test`} label="Test Chat" />
            </>
          ) : (
            <SubNavItem href="/setup" label="Set up your bot" />
          )}
        </NavSection>
      );
    },

    // Instagram — entitlement-gated (locked teaser until the workspace owns it)
    instagram: (e) => (
      <NavSection icon={<IconInstagram />} label={e.label} activePrefix="/instagram" locked={locked("instagram")} lockedHref="/billing">
        <SubNavItem href="/instagram" label="Overview" />
      </NavSection>
    ),

    // Marketing — the paid-ads pillar (Meta/Google Ads + Analytics). Coming soon:
    // the lock reads as "not available yet" and the click opens the teaser page
    // (not an entitlement upsell, so lockedHref points at /marketing, not billing).
    marketing: (e) => <NavSection icon={<IconMarketing />} label={e.label} activePrefix="/marketing" locked lockedHref="/marketing" />,

    // Platform Admin — opens the dedicated admin panel in its own tab
    admin: (e) =>
      isAdmin && (
        <a
          href={e.href}
          target="_blank"
          rel="noopener noreferrer"
          title={e.label}
          className={`group flex items-center gap-3 px-3 py-3 lg:py-2.5 rounded-xl text-sm font-medium transition-all duration-150 text-(--nav-fg) hover:text-white hover:bg-white/5 ${collapsed ? "lg:justify-center lg:gap-0 lg:px-0" : ""}`}
        >
          <span className="text-slate-500 group-hover:text-slate-300"><IconAdmin /></span>
          <span className={`flex-1 ${collapsed ? "lg:hidden" : ""}`}>{e.label}</span>
          <svg className={`w-3.5 h-3.5 text-slate-600 group-hover:text-slate-400 ${collapsed ? "lg:hidden" : ""}`} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M10 6H6a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2v-4M14 4h6m0 0v6m0-6L10 14" />
          </svg>
        </a>
      ),

    billing: (e) => <NavItem href={e.href!} icon={<IconBilling />} label={e.label} exact={e.exact} />,
    settings: (e) => <NavItem href={e.href!} icon={<IconSettings />} label={e.label} />,
    help: (e) => <NavItem href={e.href!} icon={<IconHelp />} label={e.label} />,

    pet_today: (e) => petItem(e, <IconToday />),
    pet_bill: (e) => petItem(e, <IconReceipt />),
    pet_customers: (e) => petItem(e, <IconPawPrint />),
    pet_reminders: (e) => petItem(e, <IconBell />),
    pet_templates: (e) => <NavItem href={e.href!} icon={<IconPencil />} label={e.label} locked={locked("whatsapp")} lockedHref="/billing" />,
  };

  // Below lg the closed drawer is also invisible (after its slide), so its links leave the
  // Tab order and the accessibility tree.
  return (
    <aside
      ref={asideRef}
      className={`fixed lg:sticky top-0 left-0 z-50 lg:z-auto flex h-screen supports-[height:100dvh]:h-dvh shrink-0 flex-col ${isPet ? "overflow-hidden" : "overflow-y-auto"} transition-[transform,width,visibility] duration-200 ease-out w-72 ${
        collapsed ? "lg:w-[76px]" : "lg:w-60"
      } ${mobileOpen ? "translate-x-0" : "-translate-x-full max-lg:invisible lg:translate-x-0"}${isPet ? " on-ink" : ""}`}
      style={{ backgroundColor: "var(--bg-sidebar)", borderRight: "1px solid rgba(255,255,255,0.06)" }}
    >
      {/* Logo + collapse / close controls */}
      <div className={`px-3 pb-5 pt-[max(1.25rem,env(safe-area-inset-top))] flex items-center gap-2.5 shrink-0 ${collapsed ? "lg:flex-col lg:gap-3" : ""}`}>
        {/* collapsed desktop rail: the mark itself expands the sidebar */}
        {collapsed && (
          <button onClick={expand} title="Expand sidebar" data-shell-vertical={navConfig} className="hidden lg:block">
            {Mark}
          </button>
        )}
        {/* mobile + expanded-desktop: full logo */}
        <div data-shell-vertical={navConfig} className={`flex items-center gap-2.5 min-w-0 ${collapsed ? "lg:hidden" : ""}`}>
          {Mark}
          {isPet ? (
            <PetWordmark />
          ) : (
            <span className="text-base font-bold text-white truncate" style={{ letterSpacing: "-0.02em" }}>
              SmartSeller
            </span>
          )}
        </div>
        {/* desktop: bell (phones have it in the top bar) + collapse toggle; on the rail the bell sits under the mark */}
        <div className={`hidden lg:flex items-center ${collapsed ? "" : "ml-auto -mr-1"}`}>
          <NotificationBell placement="sidebar" />
          {!collapsed && (
            <button
              onClick={toggleCollapsed}
              title="Collapse sidebar"
              className="grid h-8 w-8 place-items-center rounded-lg text-slate-500 hover:text-slate-200 hover:bg-white/5 transition-colors"
            >
              <IconCollapse collapsed={collapsed} />
            </button>
          )}
        </div>
        {/* mobile close */}
        <button
          ref={closeRef}
          onClick={() => setMobileOpen(false)}
          title="Close menu"
          aria-label="Close menu"
          className="-my-1.5 -mr-1.5 ml-auto lg:hidden grid h-11 w-11 place-items-center rounded-lg text-slate-400 hover:text-white hover:bg-white/5 transition-colors"
        >
          <IconClose />
        </button>
      </div>

      {/* Nav */}
      {/* Pet mode pins the New bill CTA + user row: only the menu scrolls. */}
      <nav data-shell-vertical={navConfig} className={`flex-1 px-3 space-y-0.5 pb-4${isPet ? " min-h-0 overflow-y-auto" : ""}`}>
        {NAV[navConfig].map((e, i) => (
          <Fragment key={`${e.key}-${i}`}>
            {e.key === "divider" ? (
              <div className="my-2" style={{ borderTop: "1px solid rgba(255,255,255,0.06)" }} />
            ) : e.key === "heading" ? (
              // Group label (pet mode, the 12px .pet-mono label). Hidden on the collapsed rail.
              <p
                className={`pet-mono px-3 pb-1 pt-4 first:pt-1 ${collapsed ? "lg:hidden" : ""}`}
                style={{ color: "var(--nav-sub-fg)" }}
              >
                {e.label}
              </p>
            ) : (
              renderers[e.key](e)
            )}
          </Fragment>
        ))}
      </nav>

      {/* Bottom CTA: "+ New bill" in pet mode (once the tools are granted); otherwise
          "Set up your bot" until a bot exists. */}
      {isPet ? (
        granted && (
          <div className="shrink-0 px-3 pb-3">
            <Link
              href={PET_BILL}
              title="New bill"
              className={`pet-btn-primary pet-btn-ink-lg flex h-11 items-center justify-center gap-2 w-full rounded-full text-sm font-semibold ${
                collapsed ? "lg:px-0" : ""
              }`}
            >
              <IconPlus />
              <span className={collapsed ? "lg:hidden" : ""}>New bill</span>
            </Link>
          </div>
        )
      ) : (
        !botId && (
          <div className="px-3 pb-3">
            <Link
              href="/setup"
              title="Set up your bot"
              className={`flex items-center justify-center gap-2 w-full min-h-11 lg:min-h-0 py-2.5 rounded-xl text-sm font-semibold text-white transition-all ${
                collapsed ? "lg:px-0" : ""
              }`}
              style={{ backgroundColor: "var(--brand)" }}
            >
              <IconPlus />
              <span className={collapsed ? "lg:hidden" : ""}>Set up your bot</span>
            </Link>
          </div>
        )
      )}

      {/* User row + theme toggle + sign out */}
      <div
        className="px-3 pt-3 shrink-0 space-y-2"
        style={{ borderTop: "1px solid rgba(255,255,255,0.06)", paddingBottom: "max(0.75rem, env(safe-area-inset-bottom))" }}
      >
        {/* Theme toggle — hidden in a light-only vertical (pet mode, v1) */}
        {!isLightOnly(vertical) && (
          <button
            onClick={toggleTheme}
            title={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
            className={`w-full flex items-center gap-2.5 px-3 min-h-11 lg:min-h-0 py-2 rounded-xl text-xs font-medium text-slate-400 hover:text-slate-200 hover:bg-white/5 transition-all ${
              collapsed ? "lg:justify-center lg:px-0" : ""
            }`}
          >
            {theme === "dark" ? <IconSun /> : <IconMoon />}
            <span className={collapsed ? "lg:hidden" : ""}>{theme === "dark" ? "Light mode" : "Dark mode"}</span>
          </button>
        )}

        {/* Email + sign out */}
        {email && (
          <div className={`flex items-center justify-between gap-2 ${collapsed ? "lg:flex-col lg:gap-2" : ""}`}>
            <div className="flex items-center gap-2 min-w-0">
              <div
                className="w-7 h-7 rounded-full flex items-center justify-center text-white text-xs font-bold shrink-0"
                style={{ backgroundColor: "var(--fab-ink-bg)" }}
                title={email}
              >
                {email[0].toUpperCase()}
              </div>
              <span className={`text-xs text-slate-400 truncate ${collapsed ? "lg:hidden" : ""}`}>{email}</span>
            </div>
            <button
              onClick={signOut}
              title="Sign out"
              aria-label="Sign out"
              className="shrink-0 grid h-11 w-11 lg:h-auto lg:w-auto place-items-center lg:p-1.5 rounded-lg text-slate-500 hover:text-red-400 hover:bg-red-400/10 transition-colors"
            >
              <IconLogout />
            </button>
          </div>
        )}
      </div>
    </aside>
  );
}
