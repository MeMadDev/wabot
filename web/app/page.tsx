"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, storeUrl, type BotConfig, type DashboardStats, type Site, type Order, type CustomerSummary } from "@/lib/api";
import { supabase } from "@/lib/supabase";
import DailyBrief from "@/components/DailyBrief";

/* ── Today's Pulse tile ─────────────────────────────────────────────────── */
function PulseTile({
  label,
  value,
  sub,
  href,
  accent,
}: {
  label: string;
  value: string;
  sub?: string;
  href?: string;
  accent?: boolean;
}) {
  const inner = (
    <div
      className="h-full rounded-2xl px-4 py-3 transition-all"
      style={{
        backgroundColor: accent ? "var(--brand-soft)" : "var(--bg-card)",
        border: `1px solid ${accent ? "rgba(84, 72, 217,0.25)" : "var(--border)"}`,
      }}
    >
      <p className="text-[11px] uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</p>
      <p className="mt-0.5 text-2xl font-bold tabular-nums" style={{ color: accent ? "var(--brand)" : "var(--text-primary)" }}>{value}</p>
      {sub && <p className="truncate text-[11px]" style={{ color: "var(--text-muted)" }}>{sub}</p>}
    </div>
  );
  return href ? <Link href={href} className="block">{inner}</Link> : inner;
}

/* ── Get set up checklist ───────────────────────────────────────────────── */
type SetupStep = { key: string; done: boolean; text: string; href: string };

function SetupChecklist({ steps, done, className = "" }: { steps: SetupStep[]; done: number; className?: string }) {
  return (
    <div
      className={`rounded-2xl p-4 sm:p-5 space-y-3 ${className}`}
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Get set up</h2>
        <span className="rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
          {done} of {steps.length}
        </span>
      </div>
      <div className="space-y-2">
        {steps.map((s) => (
          <Link
            key={s.key}
            href={s.href}
            className="flex min-h-11 items-center gap-3 rounded-xl px-3 py-2.5 transition-all hover:opacity-90 sm:min-h-0"
            style={{ backgroundColor: "var(--bg-hover)" }}
          >
            <span
              className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[10px] font-bold"
              style={s.done
                ? { backgroundColor: "#10b981", color: "#fff" }
                : { border: "1.5px solid var(--border)", color: "var(--text-muted)" }}
            >
              {s.done ? "✓" : ""}
            </span>
            <span className="text-sm" style={{ color: s.done ? "var(--text-muted)" : "var(--text-secondary)" }}>{s.text}</span>
          </Link>
        ))}
      </div>
    </div>
  );
}

/* ── Share icon button (copy-on-tap) ────────────────────────────────────── */
function ShareButton({
  label,
  copied,
  onClick,
  icon,
}: {
  label: string;
  copied: boolean;
  onClick: () => void;
  icon: React.ReactNode;
}) {
  return (
    <button
      onClick={onClick}
      title={copied ? "Copied" : `Copy ${label}`}
      aria-label={copied ? "Copied" : `Copy ${label}`}
      className="grid h-11 w-11 place-items-center rounded-xl transition-all hover:opacity-90"
      style={{
        backgroundColor: "var(--bg-card)",
        border: `1px solid ${copied ? "#10b981" : "var(--border)"}`,
        color: copied ? "#10b981" : "var(--text-secondary)",
      }}
    >
      {copied ? (
        <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
          <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
        </svg>
      ) : icon}
    </button>
  );
}

/* ── relative time for the activity feed ────────────────────────────────── */
function timeAgo(ms: number): string {
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 7 * 86400) return `${Math.floor(s / 86400)}d ago`;
  return new Date(ms).toLocaleDateString("en-IN", { day: "numeric", month: "short" });
}

/* ── page ────────────────────────────────────────────────────────────────── */
export default function Dashboard() {
  const [bots, setBots] = useState<BotConfig[] | null>(null);
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [site, setSite] = useState<Site | null>(null);
  const [ordersData, setOrders] = useState<Order[] | null>(null);
  const [customers, setCustomers] = useState<CustomerSummary[]>([]);
  const [userName, setUserName] = useState<string>("there");
  const [businessName, setBusinessName] = useState<string>("");
  const [isAdmin, setIsAdmin] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [showAllTodos, setShowAllTodos] = useState(false);
  const copyLink = (key: string, text: string) => {
    navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey(null), 2000);
  };

  useEffect(() => {
    api.listBots().then(setBots).catch(() => {});
    api.dashboardStats().then(setStats).catch(() => {});
    api.getWebsite().then(setSite).catch(() => {});
    api.listOrders().then(setOrders).catch(() => {});
    api.listCustomers().then(setCustomers).catch(() => {});
    api.adminMe().then((me) => setIsAdmin(me.is_admin)).catch(() => {});
    supabase.auth.getSession().then(({ data }) => {
      const user = data.session?.user;
      if (user?.email) setUserName(user.email.split("@")[0]);
      // Seed the workspace business name from signup metadata on first sign-in,
      // then show it. The workspace value is the source of truth thereafter.
      const metaName = (user?.user_metadata?.business_name as string | undefined)?.trim();
      api.getWorkspace().then((ws) => {
        if (ws.name) {
          setBusinessName(ws.name);
        } else if (metaName) {
          setBusinessName(metaName);
          api.updateWorkspace(metaName).catch(() => {});
        }
      }).catch(() => {});
    });
  }, []);

  // prefer the first active (non-disabled) bot so the dashboard always matches
  // what the sidebar shows
  const bot = bots
    ? (bots.find((b) => !b.disabled) ?? bots[0] ?? null)
    : null;
  const botId = bot?.id;
  const notConnected = !bot?.phone_number_id || bot.phone_number_id.startsWith("REPLACE_");

  // Shareable links
  const origin = typeof window !== "undefined" ? window.location.origin : "";
  const chatLink = botId ? `${origin}/chat/${botId}` : "";
  const websiteLink = site?.published && site.slug ? storeUrl(site.slug) : "";
  const waNumber = (bot?.whatsapp_number ?? "").replace(/\D/g, "");
  const waLink = waNumber ? `https://wa.me/${waNumber}` : "";

  // Don't gate the page on listOrders — tiles show "—" until it resolves.
  const ordersLoading = ordersData === null;
  const orders = ordersData ?? [];

  // ── "What needs you today" — the next best actions, from data we already have.
  // Manifesto UX law: every screen answers "what should I do next?". (Honest seed of
  // the Daily Business Brief — Step 5 turns this into the full morning brief.)
  const loaded = bots !== null && stats !== null;
  const needsReply = stats?.needs_reply ?? 0;
  type Todo = { key: string; text: string; href: string; cta: string; tone: "urgent" | "golive" | "setup" };
  const todos: Todo[] = [];
  if (loaded) {
    if (!bot) {
      todos.push({ key: "bot", text: "Set up your AI assistant — it'll start answering customers for you.", href: "/setup", cta: "Set up", tone: "setup" });
    } else {
      if (needsReply > 0)
        todos.push({ key: "reply", text: `${needsReply} ${needsReply === 1 ? "customer is" : "customers are"} waiting for a reply.`, href: `/bots/${botId}/chats?needs=1`, cta: "Open", tone: "urgent" });
      if (notConnected)
        todos.push({ key: "wa", text: "Connect your WhatsApp number so SmartSeller can answer customers live.", href: `/bots/${botId}/settings`, cta: "Connect", tone: "golive" });
    }
    if ((stats?.products ?? 0) === 0)
      todos.push({ key: "products", text: "Add your products so SmartSeller can sell them for you.", href: "/products", cta: "Add", tone: "setup" });
    if (site && !site.published)
      todos.push({ key: "site", text: site.exists ? "Publish your website to start getting found on Google." : "Build your website — live in minutes.", href: "/website", cta: site.exists ? "Publish" : "Build", tone: "golive" });
  }
  // ── Today's Pulse — today vs yesterday, computed from real orders.
  const startToday = new Date();
  startToday.setHours(0, 0, 0, 0);
  const startTodayMs = startToday.getTime();
  const startYestMs = startTodayMs - 86400000;
  const orderMs = (o: Order) => new Date(o.created_at).getTime();
  const paid = (o: Order) => o.payment_status === "paid";
  const sumPaid = (list: Order[]) => list.filter(paid).reduce((s, o) => s + (o.amount || 0), 0);
  const yesterdayOrders = orders.filter((o) => orderMs(o) >= startYestMs && orderMs(o) < startTodayMs);
  const todayOrders = orders.filter((o) => orderMs(o) >= startTodayMs);
  const rupees = (paise: number) => `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;

  // Win-back: customers with at least one order but no activity in 30 days.
  const staleMs = Date.now() - 30 * 86400000;
  const winBack = customers.filter((c) => c.orders > 0 && c.last_activity && new Date(c.last_activity).getTime() < staleMs).length;
  if (loaded && winBack > 0)
    todos.push({ key: "winback", text: `${winBack} ${winBack === 1 ? "customer hasn't" : "customers haven't"} bought in 30 days — win them back.`, href: "/customers?segment=winback", cta: "View", tone: "golive" });

  const toneOrder = { urgent: 0, golive: 1, setup: 2 } as const;
  todos.sort((a, b) => toneOrder[a.tone] - toneOrder[b.tone]);

  // Setup-tone rows live in the "Get set up" checklist — Needs You Now is action-only.
  const actionTodos = todos.filter((t) => t.tone !== "setup");
  const visibleTodos = showAllTodos ? actionTodos : actionTodos.slice(0, 5);

  const pendingOrders = orders.filter((o) => o.status === "pending").length;

  // ── Recent activity — interleave orders + conversations, newest first, max 6.
  type Activity = { key: string; kind: "order" | "chat"; title: string; sub?: string; at: number; href: string; alert?: boolean };
  const activities: Activity[] = [];
  orders
    .slice()
    .sort((a, b) => orderMs(b) - orderMs(a))
    .slice(0, 5)
    .forEach((o) => activities.push({
      key: `o-${o.id}`,
      kind: "order",
      title: `${o.kind === "booking" ? "Booking" : "Order"} — ${rupees(o.amount)}`,
      sub: `${o.customer_name || "Customer"} · ${o.status}`,
      at: orderMs(o),
      href: "/orders",
    }));
  (stats?.recent ?? []).slice(0, 5).forEach((c) => activities.push({
    key: `c-${c.bot_id}-${c.wa_id}`,
    kind: "chat",
    title: c.wa_id.startsWith("web:") ? "Web chat" : c.wa_id,
    sub: c.last_message,
    at: new Date(c.last_at).getTime(),
    href: `/bots/${c.bot_id}/chats`,
    alert: c.needs_attention,
  }));
  activities.sort((a, b) => b.at - a.at);
  const feed = activities.slice(0, 6);
  const feedLoading = ordersLoading && stats === null;

  // ── Get set up — the four launch steps; the checklist IS the new-user dashboard.
  const setupSteps: SetupStep[] = [
    { key: "products", done: (stats?.products ?? 0) > 0, text: "Add your products so SmartSeller can sell them for you.", href: "/products" },
    { key: "site", done: !!site?.published, text: site?.exists ? "Publish your website to start getting found on Google." : "Build your website — live in minutes.", href: "/website" },
    { key: "bot", done: !!bot, text: "Set up your AI assistant — it'll start answering customers for you.", href: "/setup" },
    { key: "wa", done: !!bot && !notConnected, text: "Connect your WhatsApp number so SmartSeller can answer customers live.", href: botId ? `/bots/${botId}/settings` : "/setup" },
  ];
  const setupDone = setupSteps.filter((s) => s.done).length;
  const showChecklist = loaded && setupDone < setupSteps.length;

  // Brand-new workspace (no bot, no products, no site): the checklist IS the dashboard.
  const isNewWorkspace = loaded && !bot && (stats?.products ?? 0) === 0 && !site?.exists;

  const hasShare = !!(websiteLink || waLink || chatLink);
  const shareButtons = hasShare && (
    <>
      <span className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Share</span>
      {websiteLink && (
        <ShareButton
          label="website link"
          copied={copiedKey === "site"}
          onClick={() => copyLink("site", websiteLink)}
          icon={
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
            </svg>
          }
        />
      )}
      {waLink && (
        <ShareButton
          label="WhatsApp link"
          copied={copiedKey === "wa"}
          onClick={() => copyLink("wa", waLink)}
          icon={
            <svg className="w-4 h-4" fill="currentColor" viewBox="0 0 24 24">
              <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884" />
            </svg>
          }
        />
      )}
      {chatLink && (
        <ShareButton
          label="chat link"
          copied={copiedKey === "chat"}
          onClick={() => copyLink("chat", chatLink)}
          icon={
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
            </svg>
          }
        />
      )}
    </>
  );

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-5 sm:space-y-6 animate-fade-up">

      {/* Header — business name + date; Share row joins it on desktop */}
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-bold" style={{ color: "var(--text-primary)" }}>
            {businessName || <>Welcome back, <span style={{ color: "var(--brand)" }}>{userName}</span></>}
          </h1>
          <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>
            {new Date().toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "long" })}
            {businessName ? <> · Welcome back, <span style={{ color: "var(--brand)" }}>{userName}</span></> : null}
          </p>
        </div>
        {hasShare && <div className="hidden shrink-0 items-center gap-2 lg:flex">{shareButtons}</div>}
      </div>

      {/* Slim admin banner — only visible to platform admins */}
      {isAdmin && (
        <Link
          href="/admin"
          className="flex items-center justify-between gap-3 rounded-xl px-4 py-2 transition-all hover:opacity-90"
          style={{ backgroundColor: "var(--brand-soft)", border: "1px solid rgba(84, 72, 217,0.25)" }}
        >
          <span className="flex items-center gap-2 text-xs font-semibold" style={{ color: "var(--brand)" }}>
            <svg className="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
            </svg>
            Platform Admin
          </span>
          <span className="shrink-0 text-xs font-medium" style={{ color: "var(--brand)" }}>Open →</span>
        </Link>
      )}

      {isNewWorkspace ? (
        /* Brand-new workspace: the checklist IS the dashboard */
        <>
          <SetupChecklist steps={setupSteps} done={setupDone} />
          <DailyBrief />
        </>
      ) : (
        <>
          {/* Today's Pulse */}
          <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
            <PulseTile
              label="Revenue today"
              value={ordersLoading ? "—" : rupees(sumPaid(todayOrders))}
              sub={ordersLoading ? undefined : `Yesterday ${rupees(sumPaid(yesterdayOrders))}`}
              href="/orders"
            />
            <PulseTile
              label="Orders today"
              value={ordersLoading ? "—" : String(todayOrders.length)}
              sub={ordersLoading ? undefined : `Yesterday ${yesterdayOrders.length}`}
              href="/orders"
            />
            <PulseTile
              label="Needs reply"
              value={stats ? String(needsReply) : "—"}
              sub={stats ? (needsReply ? "customers waiting" : "all clear") : undefined}
              href={botId ? `/bots/${botId}/chats?needs=1` : undefined}
              accent={needsReply > 0}
            />
            <PulseTile
              label="Pending orders"
              value={ordersLoading ? "—" : String(pendingOrders)}
              sub={ordersLoading ? undefined : (pendingOrders ? "awaiting confirmation" : "all confirmed")}
              href="/orders"
            />
          </div>

          {/* Needs you now + Recent activity (left) · DailyBrief + Get set up (right).
              Mobile: wrappers dissolve (contents) and order-* interleaves the four cards. */}
          <div className="flex flex-col gap-5 sm:gap-6 lg:grid lg:grid-cols-12 lg:items-start">
            <div className="contents lg:block lg:col-span-7 lg:space-y-6 lg:[&:has(+div:empty)]:col-span-12">

              {/* Needs you now */}
              <div className="order-1 rounded-2xl p-4 sm:p-5 space-y-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Needs you now</h2>
                {!loaded ? (
                  <div className="space-y-2">
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                  </div>
                ) : actionTodos.length === 0 ? (
                  <div className="flex items-center gap-3 rounded-xl px-4 py-3" style={{ backgroundColor: "rgba(16,185,129,0.08)", border: "1px solid rgba(16,185,129,0.18)" }}>
                    <span className="text-lg">✅</span>
                    <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                      You&apos;re all caught up. SmartSeller is handling things — check back tomorrow.
                    </p>
                  </div>
                ) : (
                  <div className="space-y-2">
                    {visibleTodos.map((t) => {
                      const color = t.tone === "urgent" ? "#f59e0b" : "var(--brand)";
                      return (
                        <Link
                          key={t.key}
                          href={t.href}
                          className="flex min-h-11 items-center justify-between gap-3 rounded-xl px-4 py-3 transition-all hover:opacity-90 sm:min-h-0"
                          style={{ backgroundColor: "var(--bg-hover)", borderLeft: `3px solid ${color}` }}
                        >
                          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{t.text}</p>
                          <span className="shrink-0 text-xs font-semibold" style={{ color: "var(--brand)" }}>{t.cta} →</span>
                        </Link>
                      );
                    })}
                    {actionTodos.length > 5 && !showAllTodos && (
                      <button
                        onClick={() => setShowAllTodos(true)}
                        className="min-h-11 px-1 text-xs font-semibold sm:min-h-0"
                        style={{ color: "var(--text-muted)" }}
                      >
                        Show all ({actionTodos.length})
                      </button>
                    )}
                  </div>
                )}
              </div>

              {/* Recent activity */}
              <div className="order-3 rounded-2xl p-4 sm:p-5 space-y-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Recent activity</h2>
                {feedLoading ? (
                  <div className="space-y-2">
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                    <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
                  </div>
                ) : feed.length === 0 ? (
                  <p className="text-sm" style={{ color: "var(--text-muted)" }}>
                    No activity yet today — new orders and chats will show here.
                  </p>
                ) : (
                  <div className="space-y-2">
                    {feed.map((a) => (
                      <Link
                        key={a.key}
                        href={a.href}
                        className="flex min-h-11 items-center gap-3 rounded-xl px-3 py-2.5 transition-all hover:opacity-90 sm:min-h-0"
                        style={{ backgroundColor: "var(--bg-hover)", borderLeft: `3px solid ${a.alert ? "#f59e0b" : "transparent"}` }}
                      >
                        <span className="shrink-0" style={{ color: "var(--text-muted)" }}>
                          {a.kind === "order" ? (
                            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                              <path strokeLinecap="round" strokeLinejoin="round" d="M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z" />
                            </svg>
                          ) : (
                            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                              <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                            </svg>
                          )}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm" style={{ color: "var(--text-primary)" }}>{a.title}</span>
                          {a.sub && <span className="block truncate text-xs" style={{ color: "var(--text-muted)" }}>{a.sub}</span>}
                        </span>
                        <span className="shrink-0 text-[11px] tabular-nums" style={{ color: "var(--text-muted)" }}>{timeAgo(a.at)}</span>
                      </Link>
                    ))}
                  </div>
                )}
              </div>
            </div>

            {/* Right column: hides itself when both cards are absent; the left column
                detects that via :has() and expands to the full width (no dead gutter). */}
            <div className="contents lg:block lg:col-span-5 lg:space-y-6 lg:empty:hidden [&>*]:order-2">
              <DailyBrief />
              {showChecklist && <SetupChecklist steps={setupSteps} done={setupDone} className="order-4!" />}
            </div>
          </div>

          {/* Share — mobile only (desktop shows it beside the header) */}
          {hasShare && <div className="flex items-center gap-2 lg:hidden">{shareButtons}</div>}
        </>
      )}

    </div>
  );
}
