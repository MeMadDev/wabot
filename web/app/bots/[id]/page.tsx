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
        backgroundColor: accent ? "rgba(249,115,22,0.08)" : "var(--bg-card)",
        border: `1px solid ${accent ? "rgba(249,115,22,0.3)" : "var(--border)"}`,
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
}: {
  href: string;
  title: string;
  desc: string;
  badge?: string;
}) {
  return (
    <Link
      href={href}
      className="group flex items-start justify-between gap-3 rounded-2xl p-4 transition-all"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div>
        <div className="font-semibold text-white text-sm">{title}</div>
        <p className="mt-0.5 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>{desc}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        {badge && (
          <span
            className="rounded-full text-[11px] font-medium px-2 py-0.5"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}
          >
            {badge}
          </span>
        )}
        <span className="transition-colors" style={{ color: "var(--text-muted)" }}>→</span>
      </div>
    </Link>
  );
}

export default function Overview() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [bot, setBot] = useState<BotConfig | null>(null);
  const [stats, setStats] = useState<BotStats | null>(null);
  const [products, setProducts] = useState<Product[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.getBot(id).then(setBot).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    api.botStats(id).then(setStats).catch(() => {});
    api.listProducts(id).then(setProducts).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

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
        <div className="flex items-center gap-2">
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
              style={{ backgroundColor: "rgba(249,115,22,0.1)", color: "#f97316" }}
            >
              WhatsApp not connected
            </span>
          )}
        </div>
        <div className="flex items-center gap-2 text-sm">
          <button
            onClick={onToggle}
            className="rounded-xl px-3 py-2 font-medium transition-all hover:opacity-80"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            {bot.disabled ? "Enable" : "Disable"}
          </button>
          <Link
            href={`/bots/${id}/settings`}
            className="rounded-xl px-3 py-2 font-medium text-white transition-all hover:opacity-90"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Edit settings
          </Link>
          <button
            onClick={onDelete}
            className="rounded-xl px-3 py-2 font-medium transition-all"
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
          style={{ backgroundColor: "rgba(249,115,22,0.08)", border: "1px solid rgba(249,115,22,0.2)" }}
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
            <Link href={`/bots/${id}/products`} className="text-blue-400 underline">Add products →</Link>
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
          />
          <ActionCard
            href={`/bots/${id}/orders`}
            title="Orders & Enquiries"
            desc="Everything the bot captured — mark items handled."
            badge={(stats?.orders || stats?.enquiries) ? `${(stats?.orders ?? 0) + (stats?.enquiries ?? 0)} total` : undefined}
          />
          <ActionCard
            href={`/bots/${id}/products`}
            title="Products & Services"
            desc="The catalogue the bot quotes — exact prices & photos."
            badge={productCount ? `${productCount} items` : "add some"}
          />
          <ActionCard
            href={`/bots/${id}/settings`}
            title="AI Prompt & Templates"
            desc="Bot name, WhatsApp number, behaviour prompt & canned replies."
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
