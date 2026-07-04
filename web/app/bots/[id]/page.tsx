"use client";

import { useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { api, type BotConfig, type BotStats, type Product } from "@/lib/api";

function formatTokens(n: number): string {
  if (n >= 1000) return `${(n / 1000).toFixed(n >= 10000 ? 0 : 1)}k`;
  return String(n);
}

function StatCard({
  label,
  value,
  accent,
  href,
}: {
  label: string;
  value?: number | string;
  accent?: boolean;
  href?: string;
}) {
  const card = (
    <div
      className="rounded-2xl p-4 text-center transition-all"
      style={{
        backgroundColor: accent ? "rgba(84, 72, 217,0.08)" : "var(--bg-card)",
        border: `1px solid ${accent ? "rgba(84, 72, 217,0.3)" : "var(--border)"}`,
      }}
    >
      <div
        className="text-2xl font-bold"
        style={{ color: accent ? "var(--brand)" : "var(--text-primary)" }}
      >
        {value ?? "—"}
      </div>
      <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>{label}</div>
    </div>
  );
  return href ? <Link href={href}>{card}</Link> : card;
}

function ActionCard({
  href,
  title,
  desc,
  badge,
  icon,
  accent,
}: {
  href: string;
  title: string;
  desc: string;
  badge?: string;
  icon: React.ReactNode;
  accent: string;
}) {
  return (
    <Link
      href={href}
      className="action-card group relative flex items-start gap-4 overflow-hidden rounded-2xl p-4 transition-all hover:-translate-y-0.5"
      style={{
        backgroundColor: "var(--bg-card)",
        border: "1px solid var(--border)",
        // expose the accent so the hover border (CSS) can pick it up
        ["--card-accent" as string]: accent,
      }}
    >
      {/* accent wash that fades in on hover */}
      <span
        className="pointer-events-none absolute inset-0 opacity-0 transition-opacity group-hover:opacity-100"
        style={{ background: `linear-gradient(135deg, ${accent}14, transparent 60%)` }}
      />
      <div
        className="relative grid h-11 w-11 shrink-0 place-items-center rounded-xl transition-transform group-hover:scale-105"
        style={{ backgroundColor: `${accent}1f`, color: accent }}
      >
        {icon}
      </div>
      <div className="relative min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="font-semibold text-white text-sm">{title}</span>
          {badge && (
            <span
              className="rounded-full text-[11px] font-medium px-2 py-0.5"
              style={{ backgroundColor: `${accent}1f`, color: accent }}
            >
              {badge}
            </span>
          )}
        </div>
        <p className="mt-0.5 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>{desc}</p>
      </div>
      <span
        className="relative shrink-0 self-center text-lg transition-all group-hover:translate-x-0.5"
        style={{ color: accent }}
      >
        →
      </span>
    </Link>
  );
}

export default function Overview() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [bot, setBot] = useState<BotConfig | null>(null);
  const [stats, setStats] = useState<BotStats | null>(null);
  const [products, setProducts] = useState<Product[] | null>(null);
  const [waState, setWaState] = useState<string | null>(null); // whatsapp entitlement
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.getBot(id).then(setBot).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    api.botStats(id).then(setStats).catch(() => {});
    api.listCatalogue().then(setProducts).catch(() => {});
    api.myProducts().then((r) => {
      const all = r.entitlements.find((e) => e.sku === "all_access");
      const wa = r.entitlements.find((e) => e.sku === "whatsapp");
      if (all && (all.state === "active" || all.state === "past_due")) setWaState(all.state);
      else setWaState(wa?.state ?? "none");
    }).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  const planBadge =
    waState === "active" ? { label: "Live · paid", bg: "rgba(16,185,129,0.14)", text: "#10b981" }
    : waState === "past_due" ? { label: "Renewal due", bg: "rgba(234,179,8,0.14)", text: "#eab308" }
    : waState === "test" ? { label: "Free trial", bg: "rgba(59,130,246,0.14)", text: "#60a5fa" }
    : null;

  const onToggle = async () => {
    if (!bot) return;
    try {
      await api.updateBot(id, { ...bot, disabled: !bot.disabled });
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  const onDelete = async () => {
    if (!bot || !confirm(`Delete "${bot.name}"? This cannot be undone.`)) return;
    try {
      await api.deleteBot(id);
      router.push("/");
    } catch (e) {
      alert((e as Error).message);
    }
  };

  if (error && !bot) return <p className="text-sm" style={{ color: "#f87171" }}>{error}</p>;
  if (!bot) return <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>;

  const notConnected =
    !bot.phone_number_id || bot.phone_number_id.startsWith("REPLACE_");
  const productCount = products?.length ?? 0;

  return (
    <div className="space-y-6">

      {/* Status bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {planBadge && (
            <span className="rounded-full px-2.5 py-1 text-xs font-semibold inline-flex items-center gap-1.5" style={{ backgroundColor: planBadge.bg, color: planBadge.text }}>
              {planBadge.label}
              {waState === "test" && (
                <Link href="/billing?go=whatsapp" className="underline" style={{ color: planBadge.text }}>Go live</Link>
              )}
            </span>
          )}
          <span
            className="rounded-full px-2.5 py-1 text-xs font-semibold"
            style={{
              backgroundColor: bot.disabled ? "rgba(100,116,139,0.15)" : "rgba(16,185,129,0.12)",
              color: bot.disabled ? "#94a3b8" : "#10b981",
            }}
          >
            {bot.disabled ? "Disabled" : "Active"}
          </span>
          {notConnected && (
            <span
              className="rounded-full px-2.5 py-1 text-xs font-medium"
              style={{ backgroundColor: "rgba(84, 72, 217,0.1)", color: "#5448d9" }}
            >
              WhatsApp not connected
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <button
            onClick={onToggle}
            className="min-h-11 rounded-xl px-3 py-2 font-medium transition-all hover:opacity-80 sm:min-h-0"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            {bot.disabled ? "Enable" : "Disable"}
          </button>
          <Link
            href={`/bots/${id}/settings`}
            className="inline-flex min-h-11 items-center rounded-xl px-3 py-2 font-medium text-white transition-all hover:opacity-90 sm:min-h-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Edit settings
          </Link>
          <button
            onClick={onDelete}
            className="min-h-11 rounded-xl px-3 py-2 font-medium transition-all sm:min-h-0"
            style={{ color: "#f87171", border: "1px solid rgba(248,113,113,0.2)" }}
          >
            Delete
          </button>
        </div>
      </div>

      {/* Contextual callout */}
      {notConnected ? (
        <div
          className="rounded-2xl px-5 py-4 flex items-start gap-3"
          style={{ backgroundColor: "rgba(84, 72, 217,0.08)", border: "1px solid rgba(84, 72, 217,0.2)" }}
        >
          <svg className="w-5 h-5 text-orange-400 shrink-0 mt-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
          <div>
            <p className="text-sm font-semibold text-orange-300 mb-1">Try your bot, then connect WhatsApp</p>
            <p className="text-sm" style={{ color: "var(--text-muted)" }}>
              Your bot is ready to talk. <Link href={`/bots/${id}/test`} className="text-orange-400 underline">Try it in Test chat</Link> first — then connect a WhatsApp number from{" "}
              <Link href={`/bots/${id}/settings`} className="text-orange-400 underline">Settings</Link> to go live.
            </p>
          </div>
        </div>
      ) : bot.disabled ? (
        <div
          className="rounded-2xl px-5 py-4 flex items-start gap-3"
          style={{ backgroundColor: "rgba(100,116,139,0.08)", border: "1px solid rgba(100,116,139,0.2)" }}
        >
          <svg className="w-5 h-5 text-slate-400 shrink-0 mt-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
          </svg>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            This bot is disabled — it ignores all incoming messages. Click <strong className="text-white">Enable</strong> above when you&apos;re ready.
          </p>
        </div>
      ) : productCount === 0 ? (
        <div
          className="rounded-2xl px-5 py-4 flex items-start gap-3"
          style={{ backgroundColor: "rgba(59,130,246,0.08)", border: "1px solid rgba(59,130,246,0.2)" }}
        >
          <svg className="w-5 h-5 text-blue-400 shrink-0 mt-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            Add your products so the bot can show real prices and photos.{" "}
            <Link href="/products" className="text-blue-400 underline">Add products →</Link>
          </p>
        </div>
      ) : (
        <div
          className="rounded-2xl px-5 py-4 flex items-start gap-3"
          style={{ backgroundColor: "rgba(16,185,129,0.08)", border: "1px solid rgba(16,185,129,0.2)" }}
        >
          <svg className="w-5 h-5 text-emerald-400 shrink-0 mt-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
          <p className="text-sm text-emerald-300">Your bot is live and answering messages on WhatsApp.</p>
        </div>
      )}

      {/* Stats */}
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-3" style={{ color: "var(--text-muted)" }}>At a glance</p>
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
          <StatCard label="Chats" value={stats?.conversations} href={`/bots/${id}/chats`} />
          <StatCard label="Orders" value={stats?.orders} href={`/bots/${id}/orders`} />
          <StatCard label="Enquiries" value={stats?.enquiries} href={`/bots/${id}/orders`} />
          <StatCard
            label="Needs reply"
            value={stats?.needs_reply}
            accent={!!stats?.needs_reply}
            href={`/bots/${id}/orders`}
          />
          <StatCard
            label="Tokens"
            value={stats ? formatTokens(stats.tokens) : undefined}
          />
        </div>
      </div>

      {/* Manage cards */}
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider mb-3" style={{ color: "var(--text-muted)" }}>Manage</p>
        <div className="grid gap-3 sm:grid-cols-2">
          <ActionCard
            href={`/bots/${id}/chats`}
            title="Conversations"
            desc="Read chats and reply to customers as the business."
            badge={stats?.needs_reply ? `${stats.needs_reply} need reply` : undefined}
            accent="#3b82f6"
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
              </svg>
            }
          />
          <ActionCard
            href={`/bots/${id}/orders`}
            title="Orders & Enquiries"
            desc="Everything the bot captured — mark items handled."
            badge={(stats?.orders || stats?.enquiries) ? `${(stats?.orders ?? 0) + (stats?.enquiries ?? 0)} total` : undefined}
            accent="#10b981"
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z" />
              </svg>
            }
          />
          <ActionCard
            href="/products"
            title="Products & Services"
            desc="Your shared catalogue — exact prices & photos, used by every channel."
            badge={productCount ? `${productCount} items` : "add some"}
            accent="#8b5cf6"
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
              </svg>
            }
          />
          <ActionCard
            href={`/bots/${id}/settings`}
            title="AI Prompt & Templates"
            desc="Bot name, WhatsApp number, behaviour prompt & canned replies."
            accent="#5448d9"
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M9.663 17h4.673M12 3v1m6.364 1.636l-.707.707M21 12h-1M4 12H3m3.343-5.657l-.707-.707m2.828 9.9a5 5 0 117.072 0l-.548.547A3.374 3.374 0 0014 18.469V19a2 2 0 11-4 0v-.531c0-.895-.356-1.754-.988-2.386l-.548-.547z" />
              </svg>
            }
          />
        </div>
      </div>

      {/* Details */}
      <div
        className="rounded-2xl p-5 space-y-4 text-sm"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {bot.phone_number_id && (
          <div>
            <p className="text-xs font-medium mb-1" style={{ color: "var(--text-muted)" }}>WhatsApp Phone Number ID</p>
            <p className="font-mono text-xs" style={{ color: "var(--text-secondary)" }}>{bot.phone_number_id}</p>
          </div>
        )}
        {bot.model && (
          <div>
            <p className="text-xs font-medium mb-1" style={{ color: "var(--text-muted)" }}>Model</p>
            <p style={{ color: "var(--text-secondary)" }}>{bot.model}</p>
          </div>
        )}
        <div>
          <p className="text-xs font-medium mb-2" style={{ color: "var(--text-muted)" }}>
            Templates ({bot.templates?.length ?? 0})
          </p>
          {bot.templates && bot.templates.length > 0 ? (
            <div className="flex flex-wrap gap-2">
              {bot.templates.map((t) => (
                <span
                  key={t.name}
                  className="rounded-full text-xs px-2.5 py-0.5"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}
                >
                  {t.name} · {t.type || "text"}
                </span>
              ))}
            </div>
          ) : (
            <p style={{ color: "var(--text-muted)" }}>
              No templates — the AI handles every message.{" "}
              <Link href={`/bots/${id}/settings`} style={{ color: "var(--brand)" }}>Add some</Link>.
            </p>
          )}
        </div>
        <div>
          <p className="text-xs font-medium mb-2" style={{ color: "var(--text-muted)" }}>Behaviour prompt</p>
          <pre
            className="max-h-48 overflow-auto whitespace-pre-wrap rounded-xl p-3 text-xs"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border-soft)" }}
          >
            {bot.system_prompt || "—"}
          </pre>
        </div>
      </div>
    </div>
  );
}
