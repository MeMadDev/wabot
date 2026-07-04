"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, storeUrl, type BotConfig, type DashboardStats, type Site, type Order, type CustomerSummary } from "@/lib/api";
import { supabase } from "@/lib/supabase";
import DailyBrief from "@/components/DailyBrief";

/* ── stat card ──────────────────────────────────────────────────────────── */
function StatCard({
  label,
  value,
  icon,
  accent,
  href,
  sub,
}: {
  label: string;
  value: number | string | undefined;
  icon: React.ReactNode;
  accent?: boolean;
  href?: string;
  sub?: string;
}) {
  const inner = (
    <div
      className="rounded-2xl p-5 flex items-start justify-between gap-3 transition-all"
      style={{
        backgroundColor: accent ? "rgba(84, 72, 217,0.08)" : "var(--bg-card)",
        border: `1px solid ${accent ? "rgba(84, 72, 217,0.25)" : "var(--border)"}`,
      }}
    >
      <div>
        <p className="text-sm mb-1" style={{ color: "var(--text-muted)" }}>{label}</p>
        <p className="text-3xl font-bold" style={{ color: accent ? "var(--brand)" : "var(--text-primary)" }}>
          {value ?? "—"}
        </p>
        {sub && <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>{sub}</p>}
      </div>
      <div
        className="w-10 h-10 rounded-xl flex items-center justify-center shrink-0"
        style={{ backgroundColor: accent ? "rgba(84, 72, 217,0.15)" : "var(--bg-hover)" }}
      >
        {icon}
      </div>
    </div>
  );
  return href ? <Link href={href}>{inner}</Link> : inner;
}

/* ── channel status card ─────────────────────────────────────────────────── */
function ChannelCard({
  icon,
  label,
  status,
  statusColor,
  href,
  locked,
  lockedLabel = "Coming soon",
}: {
  icon: React.ReactNode;
  label: string;
  status: string;
  statusColor: string;
  href: string;
  locked?: boolean;
  lockedLabel?: string;
}) {
  return (
    <div
      className="rounded-2xl p-4 flex flex-col gap-3 transition-all"
      style={{
        backgroundColor: "var(--bg-card)",
        border: "1px solid var(--border)",
        opacity: locked ? 0.7 : 1,
      }}
    >
      <div className="flex items-start justify-between">
        {icon}
        <span
          className="text-[11px] font-semibold px-2 py-0.5 rounded-full"
          style={{ backgroundColor: `${statusColor}18`, color: statusColor }}
        >
          {status}
        </span>
      </div>
      <div>
        <p className="text-sm font-semibold text-white">{label}</p>
      </div>
      <Link
        href={locked ? "#" : href}
        onClick={locked ? (e) => e.preventDefault() : undefined}
        className="text-xs font-medium transition-colors"
        style={{ color: locked ? "var(--text-muted)" : "var(--brand)" }}
      >
        {locked ? lockedLabel : "Open →"}
      </Link>
    </div>
  );
}

/* ── quick action button ─────────────────────────────────────────────────── */
function QuickAction({
  href,
  label,
  icon,
}: {
  href: string;
  label: string;
  icon: React.ReactNode;
}) {
  return (
    <Link
      href={href}
      className="flex items-center gap-3 px-4 py-3 rounded-xl text-sm font-medium transition-all hover:opacity-90"
      style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
    >
      <span style={{ color: "var(--brand)" }}>{icon}</span>
      {label}
    </Link>
  );
}

/* ── link row (Your Links card) ──────────────────────────────────────────── */
function LinkRow({
  icon,
  label,
  url,
  empty,
  onCopy,
  copiedLabel,
}: {
  icon: React.ReactNode;
  label: string;
  url: string;
  empty?: React.ReactNode;
  onCopy?: () => void;
  copiedLabel?: boolean;
}) {
  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--text-secondary)" }}>
        <span style={{ color: "var(--brand)" }}>{icon}</span>
        {label}
      </div>
      {url ? (
        <div className="flex gap-2">
          <div
            className="flex-1 rounded-xl px-3 py-2 font-mono text-xs break-all"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border-soft)" }}
          >
            {url}
          </div>
          <button
            onClick={onCopy}
            className="shrink-0 min-h-11 sm:min-h-0 rounded-xl px-3 text-xs font-medium transition-all hover:opacity-90"
            style={{ backgroundColor: copiedLabel ? "#10b981" : "var(--bg-hover)", color: copiedLabel ? "#fff" : "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            {copiedLabel ? "Copied" : "Copy"}
          </button>
          <Link
            href={url}
            target="_blank"
            className="shrink-0 min-h-11 sm:min-h-0 rounded-xl px-3 grid place-items-center transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            title="Open"
          >
            <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M10 6H6a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2v-4M14 4h6m0 0v6m0-6L10 14" />
            </svg>
          </Link>
        </div>
      ) : (
        <div className="text-xs" style={{ color: "var(--text-muted)" }}>{empty}</div>
      )}
    </div>
  );
}

/* ── page ────────────────────────────────────────────────────────────────── */
export default function Dashboard() {
  const [bots, setBots] = useState<BotConfig[] | null>(null);
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [site, setSite] = useState<Site | null>(null);
  const [orders, setOrders] = useState<Order[]>([]);
  const [customers, setCustomers] = useState<CustomerSummary[]>([]);
  const [userName, setUserName] = useState<string>("there");
  const [businessName, setBusinessName] = useState<string>("");
  const [isAdmin, setIsAdmin] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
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
  const isActive = bot && !bot.disabled;
  const notConnected = !bot?.phone_number_id || bot.phone_number_id.startsWith("REPLACE_");

  // Shareable links
  const origin = typeof window !== "undefined" ? window.location.origin : "";
  const chatLink = botId ? `${origin}/chat/${botId}` : "";
  const websiteLink = site?.published && site.slug ? storeUrl(site.slug) : "";
  const waNumber = (bot?.whatsapp_number ?? "").replace(/\D/g, "");
  const waLink = waNumber ? `https://wa.me/${waNumber}` : "";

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
  // ── The Daily Business Brief — yesterday's numbers, computed from real orders.
  const startToday = new Date();
  startToday.setHours(0, 0, 0, 0);
  const startTodayMs = startToday.getTime();
  const startYestMs = startTodayMs - 86400000;
  const orderMs = (o: Order) => new Date(o.created_at).getTime();
  const paid = (o: Order) => o.payment_status === "paid";
  const sumPaid = (list: Order[]) => list.filter(paid).reduce((s, o) => s + (o.amount || 0), 0);
  const yesterdayOrders = orders.filter((o) => orderMs(o) >= startYestMs && orderMs(o) < startTodayMs);
  const todayOrders = orders.filter((o) => orderMs(o) >= startTodayMs);
  const hasOrderHistory = orders.length > 0;
  const rupees = (paise: number) => `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;

  // Win-back: customers with at least one order but no activity in 30 days.
  const staleMs = Date.now() - 30 * 86400000;
  const winBack = customers.filter((c) => c.orders > 0 && c.last_activity && new Date(c.last_activity).getTime() < staleMs).length;
  if (loaded && winBack > 0)
    todos.push({ key: "winback", text: `${winBack} ${winBack === 1 ? "customer hasn't" : "customers haven't"} bought in 30 days — win them back.`, href: "/customers?segment=winback", cta: "View", tone: "golive" });

  const toneOrder = { urgent: 0, golive: 1, setup: 2 } as const;
  todos.sort((a, b) => toneOrder[a.tone] - toneOrder[b.tone]);

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-8 animate-fade-up">

      {/* Admin banner — only visible to platform admins */}
      {isAdmin && (
        <Link
          href="/admin"
          className="flex items-center justify-between gap-3 rounded-2xl px-5 py-3 transition-all hover:opacity-90"
          style={{ background: "linear-gradient(135deg, rgba(84, 72, 217,0.15), rgba(139,92,246,0.10))", border: "1px solid rgba(84, 72, 217,0.3)" }}
        >
          <div className="flex items-center gap-3">
            <svg className="w-5 h-5 text-orange-400 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
            </svg>
            <div>
              <p className="text-sm font-semibold" style={{ color: "var(--brand)" }}>Platform Admin</p>
              <p className="text-xs" style={{ color: "var(--text-muted)" }}>Manage users, plans, and all bots</p>
            </div>
          </div>
          <span className="text-sm font-medium shrink-0" style={{ color: "var(--brand)" }}>Open Admin →</span>
        </Link>
      )}

      {/* Welcome */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          {businessName ? (
            <>
              <h1 className="text-2xl font-bold text-white">{businessName}</h1>
              <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
                Welcome back, <span style={{ color: "var(--brand)" }}>{userName}</span> — here&apos;s what&apos;s happening today.
              </p>
            </>
          ) : (
            <>
              <h1 className="text-2xl font-bold text-white">
                Welcome back, <span style={{ color: "var(--brand)" }}>{userName}</span>!
              </h1>
              <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
                Here&apos;s what&apos;s happening with your business today.
              </p>
            </>
          )}
        </div>
        {!botId && (
          <Link
            href="/setup"
            className="flex items-center gap-2 px-5 py-2.5 rounded-xl text-sm font-semibold text-white transition-all hover:opacity-90 shrink-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            + Set up your AI bot
          </Link>
        )}
      </div>

      {/* The Brain — AI summary + approve-first recommended actions. */}
      <DailyBrief />

      {/* Daily Business Brief — yesterday's numbers + what needs you today */}
      {loaded && (
        <div className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <svg className="w-4 h-4" style={{ color: "var(--brand)" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01" />
              </svg>
              <h2 className="text-sm font-semibold text-white">Your daily brief</h2>
            </div>
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>
              {new Date().toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "short" })}
            </span>
          </div>

          {/* Yesterday / today snapshot (real numbers from orders) */}
          {hasOrderHistory && (
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
              {[
                { l: "Yesterday", v: rupees(sumPaid(yesterdayOrders)), s: `${yesterdayOrders.length} ${yesterdayOrders.length === 1 ? "order" : "orders"}` },
                { l: "Today so far", v: rupees(sumPaid(todayOrders)), s: `${todayOrders.length} ${todayOrders.length === 1 ? "order" : "orders"}` },
                { l: "Customers", v: String(customers.length), s: "all time" },
                { l: "Needs reply", v: String(needsReply), s: needsReply ? "waiting" : "all clear" },
              ].map((x) => (
                <div key={x.l} className="min-w-0 rounded-xl px-3 py-2.5" style={{ backgroundColor: "var(--bg-hover)" }}>
                  <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>{x.l}</p>
                  <p className="truncate text-lg font-bold tabular-nums" style={{ color: "var(--text-primary)" }}>{x.v}</p>
                  <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>{x.s}</p>
                </div>
              ))}
            </div>
          )}

          {/* What needs you today */}
          <div className="space-y-2">
            <p className="text-[11px] font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>What needs you today</p>
            {todos.length === 0 ? (
              <div className="flex items-center gap-3 rounded-xl px-4 py-3" style={{ backgroundColor: "rgba(16,185,129,0.08)", border: "1px solid rgba(16,185,129,0.18)" }}>
                <span className="text-lg">✅</span>
                <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                  You&apos;re all caught up. SmartSeller is handling things — check back tomorrow.
                </p>
              </div>
            ) : (
              <div className="space-y-2">
                {todos.map((t) => {
                  const color = t.tone === "urgent" ? "#f59e0b" : t.tone === "golive" ? "var(--brand)" : "var(--text-muted)";
                  const setup = t.tone === "setup";
                  return (
                    <div
                      key={t.key}
                      className="flex items-center justify-between gap-3 rounded-xl px-4 py-3"
                      style={{ backgroundColor: "var(--bg-hover)", borderLeft: `3px solid ${color}` }}
                    >
                      <p className="text-sm" style={{ color: "var(--text-secondary)" }}>{t.text}</p>
                      <Link
                        href={t.href}
                        className="inline-flex min-h-11 items-center sm:min-h-0 shrink-0 text-xs font-semibold px-3 py-1.5 rounded-lg transition-all hover:opacity-90"
                        style={setup
                          ? { backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                          : { backgroundColor: "var(--brand)", color: "#fff" }}
                      >
                        {t.cta} →
                      </Link>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Stats */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <StatCard
          label="Conversations"
          value={stats?.conversations}
          href={botId ? `/bots/${botId}/chats` : undefined}
          sub="Total conversations"
          icon={
            <svg className="w-5 h-5 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
            </svg>
          }
        />
        <StatCard
          label="Products"
          value={stats?.products}
          href="/products"
          sub="In your catalogue"
          icon={
            <svg className="w-5 h-5 text-violet-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
            </svg>
          }
        />
        <StatCard
          label="Orders & Enquiries"
          value={stats ? ((stats.commerce_orders ?? stats.orders ?? 0) + (stats.enquiries ?? 0)) : undefined}
          href="/orders"
          sub="Web + WhatsApp orders & enquiries"
          icon={
            <svg className="w-5 h-5 text-emerald-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M3 3h2l.4 2M7 13h10l4-8H5.4M7 13L5.4 5M7 13l-2.293 2.293c-.63.63-.184 1.707.707 1.707H17m0 0a2 2 0 100 4 2 2 0 000-4zm-8 2a2 2 0 11-4 0 2 2 0 014 0z" />
            </svg>
          }
        />
        <StatCard
          label="Needs Reply"
          value={stats?.needs_reply}
          href={botId ? `/bots/${botId}/orders` : undefined}
          sub="Unhandled orders & enquiries"
          accent={!!stats?.needs_reply}
          icon={
            <svg className="w-5 h-5 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M15 17h5l-1.405-1.405A2.032 2.032 0 0118 14.158V11a6.002 6.002 0 00-4-5.659V5a2 2 0 10-4 0v.341C7.67 6.165 6 8.388 6 11v3.159c0 .538-.214 1.055-.595 1.436L4 17h5m6 0v1a3 3 0 11-6 0v-1m6 0H9" />
            </svg>
          }
        />
      </div>

      {/* Bot link + Quick actions row */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">

        {/* Your links */}
        <div
          className="rounded-2xl p-5 space-y-4"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="flex items-center gap-2">
            <svg className="w-4 h-4 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M13.828 10.172a4 4 0 00-5.656 0l-4 4a4 4 0 105.656 5.656l1.102-1.101m-.758-4.899a4 4 0 005.656 0l4-4a4 4 0 00-5.656-5.656l-1.1 1.1" />
            </svg>
            <h2 className="text-sm font-semibold text-white">Your Links</h2>
          </div>

          {botId ? (
            <div className="space-y-4">
              {/* Website */}
              <LinkRow
                label="Website"
                url={websiteLink}
                onCopy={() => copyLink("site", websiteLink)}
                copiedLabel={copiedKey === "site"}
                icon={
                  <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
                  </svg>
                }
                empty={
                  <>
                    No published website yet.{" "}
                    <Link href="/website" style={{ color: "var(--brand)" }}>Set up your website →</Link>
                  </>
                }
              />
              {/* WhatsApp */}
              <LinkRow
                label="WhatsApp"
                url={waLink}
                onCopy={() => copyLink("wa", waLink)}
                copiedLabel={copiedKey === "wa"}
                icon={
                  <svg className="w-3.5 h-3.5" fill="currentColor" viewBox="0 0 24 24">
                    <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884" />
                  </svg>
                }
                empty={
                  <>
                    No WhatsApp number added.{" "}
                    <Link href={`/bots/${botId}/settings`} style={{ color: "var(--brand)" }}>Add it in Settings →</Link>
                  </>
                }
              />
              {/* Bot chat (web) */}
              <LinkRow
                label="Bot chat link"
                url={chatLink}
                onCopy={() => copyLink("chat", chatLink)}
                copiedLabel={copiedKey === "chat"}
                icon={
                  <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                  </svg>
                }
              />
            </div>
          ) : (
            <div className="text-sm" style={{ color: "var(--text-muted)" }}>
              Set up your AI bot first to get your shareable links.
            </div>
          )}
        </div>

        {/* Quick actions */}
        <div
          className="rounded-2xl p-5 space-y-3"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <h2 className="text-sm font-semibold text-white">Quick Actions</h2>
          <div className="space-y-2">
            {botId ? (
              <>
                <QuickAction
                  href={`/bots/${botId}/chats`}
                  label="View Conversations"
                  icon={
                    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
                    </svg>
                  }
                />
                <QuickAction
                  href="/products"
                  label="Manage Products"
                  icon={
                    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
                    </svg>
                  }
                />
                <QuickAction
                  href={`/bots/${botId}/settings`}
                  label="Edit AI Prompt"
                  icon={
                    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
                    </svg>
                  }
                />
                <QuickAction
                  href={`/bots/${botId}/test`}
                  label="Test Your Bot"
                  icon={
                    <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M14.752 11.168l-3.197-2.132A1 1 0 0010 9.87v4.263a1 1 0 001.555.832l3.197-2.132a1 1 0 000-1.664z" />
                      <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                    </svg>
                  }
                />
              </>
            ) : (
              <QuickAction
                href="/setup"
                label="Set up your first AI bot"
                icon={
                  <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M12 4v16m8-8H4" />
                  </svg>
                }
              />
            )}
          </div>
        </div>
      </div>

      {/* Channel status cards — 4 pillars */}
      <div>
        <h2 className="text-sm font-semibold text-white mb-4">Your Channels</h2>
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <ChannelCard
            label="WhatsApp AI"
            status={isActive ? "Active" : bot ? "Disabled" : "Not set up"}
            statusColor={isActive ? "#10b981" : bot ? "#5448d9" : "#64748b"}
            href={botId ? `/bots/${botId}` : "/setup"}
            icon={
              <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "rgba(37,211,102,0.12)" }}>
                <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 24 24" style={{ color: "#25D366" }}>
                  <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z" />
                </svg>
              </div>
            }
          />
          <ChannelCard
            label="Website"
            status={site?.published ? "Live" : site?.exists ? "Draft" : "Not set up"}
            statusColor={site?.published ? "#10b981" : site?.exists ? "#5448d9" : "#64748b"}
            href="/website"
            icon={
              <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "rgba(59,130,246,0.12)" }}>
                <svg className="w-5 h-5 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                  <path strokeLinecap="round" strokeLinejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
                </svg>
              </div>
            }
          />
          <ChannelCard
            label="Instagram"
            status="Available"
            statusColor="#ec4899"
            href="/instagram"
            locked
            lockedLabel="Unlock →"
            icon={
              <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ background: "linear-gradient(135deg,rgba(139,92,246,0.2),rgba(236,72,153,0.2))" }}>
                <svg className="w-5 h-5 text-pink-400" fill="currentColor" viewBox="0 0 24 24">
                  <path d="M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zM12 0C8.741 0 8.333.014 7.053.072 2.695.272.273 2.69.073 7.052.014 8.333 0 8.741 0 12c0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98C8.333 23.986 8.741 24 12 24c3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98C15.668.014 15.259 0 12 0zm0 5.838a6.162 6.162 0 100 12.324 6.162 6.162 0 000-12.324zM12 16a4 4 0 110-8 4 4 0 010 8zm6.406-11.845a1.44 1.44 0 100 2.881 1.44 1.44 0 000-2.881z" />
                </svg>
              </div>
            }
          />
          <ChannelCard
            label="Marketing"
            status="Premium"
            statusColor="#5448d9"
            href="/marketing"
            locked
            icon={
              <div className="w-10 h-10 rounded-xl flex items-center justify-center" style={{ backgroundColor: "rgba(84, 72, 217,0.12)" }}>
                <svg className="w-5 h-5 text-orange-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                  <path strokeLinecap="round" strokeLinejoin="round" d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z" />
                </svg>
              </div>
            }
          />
        </div>
      </div>

    </div>
  );
}
