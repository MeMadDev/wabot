"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import Alert from "@/components/Alert";
import { api, type BotConfig, type BotStats, type Product } from "@/lib/api";
import { whatsappPlan } from "@/lib/entitlements";
import { connectHref } from "@/lib/connectWhatsApp";
import { useVertical } from "@/components/VerticalProvider";
import { BOT_SETTINGS_LABEL } from "@/lib/nav";
import AdminPausedNote, { ADMIN_PAUSED_LABEL } from "./AdminPaused";
import { PET_SHOP_SKU, planDisplayName } from "@/lib/products";

function StatCard({
  label,
  value,
  accent,
  href,
  sub,
}: {
  label: string;
  value?: number | string;
  accent?: boolean;
  href?: string;
  sub?: string;
}) {
  // Pet mode (calm palette): every card is neutral with an ink number.
  const { isPet } = useVertical();
  const tinted = accent && !isPet;
  const card = (
    <div
      className="rounded-2xl p-4 text-center transition-all"
      style={{
        backgroundColor: tinted ? "color-mix(in srgb, var(--brand) 8%, transparent)" : "var(--bg-card)",
        border: `1px solid ${tinted ? "color-mix(in srgb, var(--brand) 30%, transparent)" : "var(--border)"}`,
      }}
    >
      <div
        className="text-2xl font-bold"
        style={{ color: tinted ? "var(--brand)" : "var(--text-primary)" }}
      >
        {value ?? "—"}
      </div>
      <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>{label}</div>
      {sub && <div className="text-[11px] mt-0.5" style={{ color: "var(--text-muted)" }}>{sub}</div>}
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
        style={{ background: `linear-gradient(135deg, color-mix(in srgb, ${accent} 8%, transparent), transparent 60%)` }}
      />
      <div
        className="relative grid h-11 w-11 shrink-0 place-items-center rounded-xl transition-transform group-hover:scale-105"
        style={{ backgroundColor: `color-mix(in srgb, ${accent} 12%, transparent)`, color: accent }}
      >
        {icon}
      </div>
      <div className="relative min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="font-semibold text-white text-sm">{title}</span>
          {badge && (
            <span
              className="rounded-full text-[11px] font-medium px-2 py-0.5"
              style={{ backgroundColor: `color-mix(in srgb, ${accent} 12%, transparent)`, color: accent }}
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
  const { isPet } = useVertical();
  const settingsLabel = BOT_SETTINGS_LABEL[isPet ? "pet_shop" : "standard"];
  // Pet mode: the calm sentence-case label; the standard CRM keeps its uppercase eyebrow.
  const sectionLabelCls = isPet ? "pet-mono mb-3" : "text-xs font-semibold uppercase tracking-wider mb-3";
  const [bot, setBot] = useState<BotConfig | null>(null);
  const [stats, setStats] = useState<BotStats | null>(null);
  const [products, setProducts] = useState<Product[] | null>(null);
  const [waState, setWaState] = useState<string | null>(null); // effective WhatsApp plan state
  const [waViaPets, setWaViaPets] = useState(false); // live through SmartSeller Pets (one price)
  const [error, setError] = useState<string | null>(null);

  const load = () =>
    api.getBot(id).then(setBot).catch((e) => setError(e.message));

  useEffect(() => {
    load();
    api.botStats(id).then(setStats).catch(() => {});
    api.listCatalogue().then(setProducts).catch(() => {});
    api.myProducts().then((r) => {
      const plan = whatsappPlan(r.entitlements);
      setWaState(plan.state);
      setWaViaPets(plan.via === PET_SHOP_SKU);
    }).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  // The plan, not the bot: "live" is said only once a number is connected (the callout
  // below). An admin-granted plan is not "paid", so the label never claims it.
  const planBadge =
    waViaPets ? { label: `${planDisplayName(PET_SHOP_SKU)} plan`, bg: "var(--success-soft)", text: "var(--success)" }
    : waState === "active" ? { label: `${planDisplayName("whatsapp")} plan active`, bg: "var(--success-soft)", text: "var(--success)" }
    : waState === "past_due" ? { label: "Renewal due", bg: "var(--warn-soft)", text: "var(--warn)" }
    : waState === "test" ? { label: "Free trial", bg: "var(--info-soft)", text: "var(--info)" }
    : null;

  const onToggle = async () => {
    if (!bot || bot.admin_paused) return;
    try {
      await api.updateBot(id, { ...bot, disabled: !bot.disabled });
      load();
    } catch (e) {
      alert((e as Error).message);
    }
  };

  if (error && !bot) return <p className="text-sm" style={{ color: "var(--danger)" }}>{error}</p>;
  if (!bot) return <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>;

  const notConnected =
    !bot.phone_number_id || bot.phone_number_id.startsWith("REPLACE_");
  const productCount = products?.length ?? 0;
  // Not replying: turned off by the owner, or paused by a SmartSeller admin.
  const stopped = !!bot.disabled || !!bot.admin_paused;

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
          {/* "Replying" only when it can: a bot without a number replies to no one. */}
          {(stopped || !notConnected) && (
            <span
              className="rounded-full px-2.5 py-1 text-xs font-semibold"
              style={{
                backgroundColor: stopped ? "var(--bg-hover)" : "var(--success-soft)",
                color: stopped ? "var(--text-secondary)" : "var(--success)",
              }}
            >
              {bot.admin_paused ? ADMIN_PAUSED_LABEL : bot.disabled ? "Disabled" : "Replying on WhatsApp"}
            </span>
          )}
          {notConnected && (
            <span
              className="rounded-full px-2.5 py-1 text-xs font-medium"
              style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
            >
              WhatsApp not connected
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 text-sm">
          {/* Disable/Delete were removed from the owner's Overview (founder 2026-12-06).
              Only "Enable" remains, and only for a bot that is already disabled, so an
              owner is never stuck with a bot that ignores every message. */}
          {bot.disabled && !bot.admin_paused && (
            <button
              onClick={onToggle}
              className="min-h-11 rounded-xl px-3 py-2 font-medium transition-all hover:opacity-80 sm:min-h-0"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Enable
            </button>
          )}
          {/* Pet mode: the tabs and the card below already open WhatsApp settings. */}
          {!isPet && (
          <Link
            href={`/bots/${id}/settings`}
            className="inline-flex min-h-11 items-center rounded-xl px-3 py-2 font-medium text-white transition-all hover:opacity-90 sm:min-h-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {settingsLabel}
          </Link>
          )}
        </div>
      </div>

      {/* Contextual callout */}
      {bot.admin_paused ? (
        <AdminPausedNote />
      ) : notConnected ? (
        <Alert variant="warning" title="Try your bot, then connect WhatsApp">
          Your bot is ready to talk.{" "}
          <Link href={`/bots/${id}/test`} className="font-medium underline" style={{ color: "var(--brand)" }}>Try it in Test chat</Link>{" "}
          first — then connect your WhatsApp number in{" "}
          <Link href={connectHref(id)} className="font-medium underline" style={{ color: "var(--brand)" }}>{settingsLabel}</Link>{" "}
          to go live.
        </Alert>
      ) : bot.disabled ? (
        <Alert variant="warning">
          This bot is disabled — it ignores all incoming messages. Click{" "}
          <strong style={{ color: "var(--text-primary)" }}>Enable</strong>{" "}above when you&apos;re ready.
        </Alert>
      ) : productCount === 0 ? (
        <Alert variant="info" action={{ label: "Add products →", href: "/products" }}>
          Add your products so the bot can show real prices and photos.
        </Alert>
      ) : (
        <Alert variant="success">Your bot is live and answering messages on WhatsApp.</Alert>
      )}

      {/* Stats */}
      <div>
        <p className={sectionLabelCls} style={{ color: "var(--text-muted)" }}>At a glance</p>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <StatCard label="Chats" value={stats?.conversations} href={`/bots/${id}/chats`} />
          <StatCard label="Broadcasts sent" value={stats?.broadcasts_sent} href="/broadcasts" />
          {/* Leads = all-time order + enquiry events; the sub-line is the open hot
              leads, the same number as the sidebar's red Leads badge. */}
          <StatCard
            label="Leads (all time)"
            value={stats ? (stats.orders ?? 0) + (stats.enquiries ?? 0) : undefined}
            sub={stats?.hot_leads ? `${stats.hot_leads} hot, open` : undefined}
            href={`/bots/${id}/orders`}
          />
          {/* Conversations waiting — same definition as the dashboard + Conversations list. */}
          <StatCard
            label="Chats need reply"
            value={stats?.needs_reply}
            accent={!!stats?.needs_reply}
            href={`/bots/${id}/chats?needs=1`}
          />
        </div>
      </div>

      {/* Manage cards */}
      <div>
        <p className={sectionLabelCls} style={{ color: "var(--text-muted)" }}>Manage</p>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <ActionCard
            href={`/bots/${id}/chats`}
            title="Conversations"
            desc="Read chats and reply to customers as the business."
            badge={stats?.needs_reply ? `${stats.needs_reply} need reply` : undefined}
            accent={isPet ? "var(--text-secondary)" : "#3b82f6"}
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
              </svg>
            }
          />
          <ActionCard
            href="/broadcasts"
            title="Broadcasts"
            desc={isPet ? "Send an offer to customers who said yes." : "Send template campaigns to your customers on WhatsApp."}
            badge={stats?.broadcasts_sent ? `${stats.broadcasts_sent} sent` : undefined}
            accent={isPet ? "var(--text-secondary)" : "#10b981"}
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M12 19l9 2-9-18-9 18 9-2zm0 0v-8" />
              </svg>
            }
          />
          <ActionCard
            href="/products"
            title="Products & Services"
            desc="Your catalogue — the exact prices & photos your assistant quotes."
            badge={productCount ? `${productCount} items` : "add some"}
            accent={isPet ? "var(--text-secondary)" : "#8b5cf6"}
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4" />
              </svg>
            }
          />
          <ActionCard
            href={`/bots/${id}/settings`}
            title={settingsLabel}
            desc={isPet ? "Your WhatsApp number, the bot's name and how it greets customers." : "Bot name, WhatsApp number, behaviour prompt & canned replies."}
            accent={isPet ? "var(--text-secondary)" : "var(--brand)"}
            icon={
              <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M9.663 17h4.673M12 3v1m6.364 1.636l-.707.707M21 12h-1M4 12H3m3.343-5.657l-.707-.707m2.828 9.9a5 5 0 117.072 0l-.548.547A3.374 3.374 0 0014 18.469V19a2 2 0 11-4 0v-.531c0-.895-.356-1.754-.988-2.386l-.548-.547z" />
              </svg>
            }
          />
        </div>
      </div>

      {/* Details — not in pet mode: WhatsApp settings hides templates and the prompt there
          (Teach your bot is the plain-words place), so "Add some" would lead nowhere. */}
      {!isPet && <div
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
      </div>}
    </div>
  );
}
