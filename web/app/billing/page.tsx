"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import Script from "next/script";
import { supabase } from "@/lib/supabase";
import { api, type ProductPrice, type BotConfig, type Entitlement, type BillingOverview, type WhatsAppUsage } from "@/lib/api";
import { SUPPORT_EMAIL } from "@/lib/config";
import MySubscription from "@/components/billing/MySubscription";
import { PRODUCTS, PRODUCT_MAP, ALL_ACCESS, type Product, type ProductSku } from "@/lib/products";
import CheckoutModal, { type CheckoutItem } from "@/components/CheckoutModal";
import Alert from "@/components/Alert";
import { termTotal, perMonth, termLine, savingPct } from "@/lib/pricing";
import "@/lib/razorpay"; // window.Razorpay type (Checkout.js loads via <Script> below)

type Period = "monthly" | "quarterly" | "yearly";


const STATE_BADGE: Record<string, { label: string; bg: string; text: string }> = {
  active: { label: "Live", bg: "rgba(16,185,129,0.14)", text: "#10b981" },
  test: { label: "Testing — free", bg: "rgba(59,130,246,0.14)", text: "#60a5fa" },
  past_due: { label: "Renewal due", bg: "rgba(234,179,8,0.14)", text: "#eab308" },
  canceled: { label: "Canceled", bg: "rgba(100,116,139,0.14)", text: "#94a3b8" },
  none: { label: "Not added", bg: "rgba(100,116,139,0.12)", text: "#94a3b8" },
};

// Short pillar names for the All-Access channel chips (mirrors site Pricing).
const SHORT: Record<string, string> = {
  website: "Website",
  whatsapp: "WhatsApp",
  reviews: "Reviews",
  instagram: "Instagram",
  marketing: "Marketing",
};

function rupees(paise?: number) {
  return paise == null ? "—" : `₹${Math.round(paise / 100).toLocaleString("en-IN")}`;
}

/** % saved on the annual plan vs the monthly plan. Both figures are per-month
 *  rates, so it's simply how much lower the annual monthly rate is (0 if none). */
function periodSavePct(p: ProductPrice | undefined, period: Period): number {
  return savingPct(p, period);
}

function fmtDate(iso?: string) {
  return iso ? new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" }) : "";
}

type Tone = "default" | "light" | "muted";

function CheckIcon({ tone = "default" }: { tone?: Tone }) {
  const stroke = tone === "light" ? "rgba(255,255,255,0.85)" : tone === "muted" ? "var(--text-muted)" : "#10b981";
  return (
    <svg className="mt-0.5 h-4 w-4 shrink-0" fill="none" viewBox="0 0 24 24" style={{ stroke }} strokeWidth={2.5}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
    </svg>
  );
}

// ── "What you get" checklist (shared card internals, mirrors site Pricing) ─────
// On the mobile stack long lists collapse behind "See everything included" so
// cards stay compact in a vertical flow; nothing is removed — every fact stays
// one tap away. Desktop always shows the full list.
const COLLAPSED_COUNT = 5;

function IncludedList({ items, tone = "default", collapsible = false }: { items: readonly string[]; tone?: Tone; collapsible?: boolean }) {
  const [open, setOpen] = useState(false);
  // Only collapse when it hides ≥2 rows — a "+1 more" button is worse than the row.
  const canCollapse = collapsible && items.length > COLLAPSED_COUNT + 1;
  const shown = canCollapse && !open ? items.slice(0, COLLAPSED_COUNT) : items;
  return (
    <>
      <ul className="mt-3 space-y-2">
        {shown.map((f) => (
          <li
            key={f}
            className={`flex items-start gap-2.5 text-sm leading-relaxed ${tone === "light" ? "text-white/90" : ""}`}
            style={tone === "light" ? undefined : { color: tone === "muted" ? "var(--text-muted)" : "var(--text-secondary)" }}
          >
            <CheckIcon tone={tone} />
            <span>{f}</span>
          </li>
        ))}
      </ul>
      {canCollapse && (
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          className="mt-1 min-h-11 self-start text-left text-sm font-semibold"
          style={{ color: tone === "light" ? "#fff" : "var(--brand)" }}
        >
          {open ? "Show less" : `See everything included (+${items.length - COLLAPSED_COUNT} more)`}
        </button>
      )}
    </>
  );
}

// ── The 5 channels as chips (on the All-Access gradient) ───────────────────────
type Chip = { sku: string; name: string; icon: string; soon: boolean };

function ChannelChips({ chips, small = false }: { chips: Chip[]; small?: boolean }) {
  return (
    <div className={`flex flex-wrap ${small ? "mt-4 gap-1" : "mt-5 gap-2"}`}>
      {chips.map((c) => (
        <span
          key={c.sku}
          className={`inline-flex items-center shadow-sm ${small ? "gap-1 rounded-lg px-1.5 py-0.5 text-[11px] font-medium" : "gap-1.5 rounded-xl px-3 py-1.5 text-sm font-medium"}`}
          style={{ backgroundColor: "#fff", color: "var(--slate)" }}
        >
          <span aria-hidden>{c.icon}</span>
          {c.name}
          {c.soon && (
            <span className="rounded-full px-1.5 py-px text-[9px] font-bold uppercase tracking-wide" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
              Soon
            </span>
          )}
        </span>
      ))}
    </div>
  );
}

// ── All-Access CTA — the SAME actions as before, per bundle state ──────────────
// active → static "Active ✓"; past_due → Renew now (same confirm→Razorpay flow);
// none → "Go live with everything" (openConfirm("all_access")).
function AllAccessCta({ state, endDate, billed, busy, soon, canCancel, cancelScheduled, onCancel, onGo }: { state: string; endDate?: string; billed?: string; busy: boolean; soon?: boolean; canCancel?: boolean; cancelScheduled?: boolean; onCancel?: () => void; onGo: () => void }) {
  if (state === "active") {
    return (
      <>
        <span className="block w-full rounded-xl bg-white/20 px-6 py-3 text-center text-sm font-semibold text-white">Active ✓</span>
        {cancelScheduled ? (
          <p className="mt-2 text-center text-xs text-white/80">
            Cancels {fmtDate(endDate)} — you keep access until then
          </p>
        ) : (
          <>
            {endDate && (
              <p className="mt-2 text-center text-xs text-white/80">
                Renews {fmtDate(endDate)} · billed {billed || "monthly"}
              </p>
            )}
            {canCancel && (
              <button onClick={onCancel} disabled={busy} className="mt-1 w-full text-center text-xs text-white/70 underline transition-opacity hover:opacity-80 disabled:opacity-50">
                {busy ? "…" : "Cancel plan"}
              </button>
            )}
          </>
        )}
      </>
    );
  }
  // Not live yet (price-book status) and not already owned → announce, don't sell.
  if (soon) {
    return (
      <p className="rounded-xl border border-dashed border-white/40 px-6 py-3 text-center text-sm font-medium text-white/90">
        Coming soon — every channel in one plan
      </p>
    );
  }
  if (state === "past_due") {
    return (
      <>
        <button
          onClick={onGo}
          disabled={busy}
          className="block min-h-11 w-full rounded-xl bg-white px-6 py-3 text-sm font-semibold transition-all hover:bg-white/90 disabled:opacity-60"
          style={{ color: "var(--brand)" }}
        >
          {busy ? "…" : "Renew now →"}
        </button>
        <p className="mt-2 text-center text-xs text-white">⚠ Renewal was due {fmtDate(endDate)} — renew to keep every channel live</p>
      </>
    );
  }
  return (
    <>
      <button
        onClick={onGo}
        disabled={busy}
        className="block min-h-11 w-full rounded-xl bg-white px-6 py-3 text-sm font-semibold transition-all hover:bg-white/90 disabled:opacity-60"
        style={{ color: "var(--brand)" }}
      >
        {busy ? "…" : "Go live with everything"}
      </button>
      <p className="mt-2 text-center text-xs text-white/70">One payment · every channel unlocked</p>
    </>
  );
}

/** Soft depth overlays shared by the All-Access banner + card (decorative only). */
function GradientDepth() {
  return (
    <div aria-hidden className="pointer-events-none absolute inset-0">
      <div className="absolute -inset-x-10 -top-32 h-64" style={{ background: "radial-gradient(60% 80% at 32% 0%, rgba(255,255,255,0.20), transparent 70%)" }} />
      <div className="absolute inset-x-0 bottom-0 h-1/2" style={{ background: "linear-gradient(to top, rgba(18,10,54,0.35), transparent)" }} />
    </div>
  );
}

type AaProps = {
  chips: Chip[];
  priceText: string;
  per: string;
  hint: string;
  savePct: number;
  soon: boolean;
  state: string;
  endDate?: string;
  billed?: string;
  busy: boolean;
  canCancel: boolean;
  cancelScheduled: boolean;
  onCancel: () => void;
  onGo: () => void;
};

/** Desktop (lg+) All-Access banner — the headline offer, site-Pricing style. */
function AllAccessBanner(a: AaProps) {
  return (
    <div className="on-dark relative overflow-hidden rounded-2xl p-6 sm:p-8" style={{ background: "var(--brand-gradient)", boxShadow: "0 25px 50px -12px var(--brand-glow)" }}>
      <GradientDepth />
      <div className="relative z-10 flex flex-col gap-8 lg:flex-row lg:items-center lg:justify-between">
        <div className="max-w-2xl">
          <div className="inline-block rounded-full bg-white/20 px-3 py-1 text-xs font-bold tracking-wide text-white">{a.soon ? "COMING SOON" : "EVERYTHING INCLUDED"}</div>
          <h2 className="mt-3 text-2xl font-bold text-white">{ALL_ACCESS.name}</h2>
          <p className="mt-1 text-sm text-white/80">{ALL_ACCESS.tagline}</p>
          <ChannelChips chips={a.chips} />
          <ul className="mt-6 grid grid-cols-1 gap-x-6 gap-y-2.5 sm:grid-cols-2">
            {ALL_ACCESS.included.map((f) => (
              <li key={f} className="flex items-start gap-2 text-sm leading-relaxed text-white/90">
                <CheckIcon tone="light" />
                <span>{f}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="shrink-0 text-center lg:min-w-55">
          {a.savePct > 0 && <div className="mb-2 inline-block rounded-full bg-white/15 px-3 py-1 text-xs font-semibold text-white">Save {a.savePct}% vs channels bought separately</div>}
          <div className="flex items-baseline justify-center gap-1">
            <span className="text-5xl font-bold tracking-tight text-white">{a.priceText}</span>
            <span className="text-white/70">/{a.per}</span>
          </div>
          {a.hint && <p className="mt-1 text-sm text-white/80">{a.hint}</p>}
          <div className="mt-5">
            <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} soon={a.soon} canCancel={a.canCancel} cancelScheduled={a.cancelScheduled} onCancel={a.onCancel} onGo={a.onGo} />
          </div>
        </div>
      </div>
    </div>
  );
}

/** All-Access as a mobile card — the banner condensed to card format. */
function AllAccessCard(a: AaProps) {
  return (
    <div className="on-dark relative flex h-full flex-col overflow-hidden rounded-2xl p-6" style={{ background: "var(--brand-gradient)", boxShadow: "0 25px 50px -12px var(--brand-glow)" }}>
      <GradientDepth />
      <div className="relative z-10 flex h-full flex-col">
        <div className="flex items-start justify-between gap-3">
          <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-white/15 text-xl" aria-hidden>
            ✨
          </span>
          <span className="inline-flex shrink-0 items-center rounded-full bg-white/20 px-2.5 py-0.5 text-[11px] font-bold tracking-wide text-white">{a.soon ? "COMING SOON" : "EVERYTHING INCLUDED"}</span>
        </div>

        <h3 className="mt-4 text-lg font-bold text-white">{ALL_ACCESS.name}</h3>
        <p className="mt-0.5 min-h-10 text-sm text-white/80">{ALL_ACCESS.tagline}</p>

        <div className="mt-4 flex items-baseline gap-1.5">
          <span className="text-3xl font-bold tracking-tight text-white">{a.priceText}</span>
          <span className="text-sm font-medium text-white/70">/{a.per}</span>
        </div>
        {a.hint && <p className="mt-1 text-xs text-white/70">{a.hint}</p>}
        {a.savePct > 0 && <p className="mt-2 self-start rounded-full bg-white/15 px-2.5 py-0.5 text-[11px] font-bold text-white">Save {a.savePct}% vs channels bought separately</p>}

        <ChannelChips chips={a.chips} small />

        <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-white/70">What you get</p>
        <IncludedList items={ALL_ACCESS.included} tone="light" collapsible />

        <div className="mt-auto pt-6">
          <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} soon={a.soon} canCancel={a.canCancel} cancelScheduled={a.cancelScheduled} onCancel={a.onCancel} onGo={a.onGo} />
        </div>
      </div>
    </div>
  );
}

// ── Per-product card — site Pricing anatomy, CRM entitlement states ────────────
type Cfg = { ok: boolean; text: string; href?: string } | null;

function ProductCard({
  p,
  soon,
  state,
  priceText,
  per,
  sub,
  savePct,
  endDate,
  billed,
  cfg,
  busy,
  collapsible = false,
  canCancel,
  cancelScheduled,
  onTryFree,
  onGoLive,
  onRenew,
  onCancel,
}: {
  p: Product;
  soon: boolean;
  state: string;
  priceText: string;
  per: string;
  sub: string;
  savePct: number;
  endDate?: string;
  billed?: string;
  cfg: Cfg;
  busy: boolean;
  collapsible?: boolean;
  canCancel: boolean;
  cancelScheduled: boolean;
  onTryFree: () => void;
  onGoLive: () => void;
  onRenew: () => void;
  onCancel: () => void;
}) {
  const badge = STATE_BADGE[state] ?? STATE_BADGE.none;
  return (
    <div
      className="flex h-full flex-col rounded-2xl p-5 transition-all duration-300 sm:p-6 lg:hover:-translate-y-1"
      style={{
        backgroundColor: soon ? "var(--bg-card-alt)" : "var(--bg-card)",
        border: `1px solid ${state === "active" ? "rgba(16,185,129,0.3)" : "var(--border)"}`,
      }}
    >
      <div className="flex items-start justify-between gap-3">
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl text-2xl" style={{ backgroundColor: "var(--bg-app)" }} aria-hidden>
          {p.icon}
        </span>
        <span
          className="shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold"
          style={soon ? { backgroundColor: "var(--brand-soft)", color: "var(--brand)" } : { backgroundColor: badge.bg, color: badge.text }}
        >
          {soon ? "Coming soon" : badge.label}
        </span>
      </div>

      <h3 className="mt-4 text-lg font-bold" style={{ color: soon ? "var(--text-secondary)" : "var(--text-primary)" }}>
        {p.name}
      </h3>
      {/* min-h keeps every card's price row on the same baseline across the set. */}
      <p className="mt-0.5 min-h-10 text-sm" style={{ color: "var(--text-muted)" }}>
        {p.tagline}
      </p>

      {!soon && (
        <>
          <div className="mt-3 flex items-baseline gap-1.5">
            <span className="text-3xl font-bold tracking-tight" style={{ color: "var(--text-primary)" }}>
              {priceText}
            </span>
            <span className="text-sm font-medium" style={{ color: "var(--text-muted)" }}>
              /{per}
            </span>
            {savePct > 0 && (
              <span className="ml-1 rounded-full px-2 py-0.5 text-[11px] font-bold" style={{ backgroundColor: "rgba(16,185,129,0.12)", color: "#10b981" }}>
                save {savePct}%
              </span>
            )}
          </div>
          {/* Yearly shows the effective per-month rate above; this keeps the real
              yearly commitment honest right underneath. */}
          <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>{sub}</p>
        </>
      )}

      {/* Equal-height rows: leftover height splits across these two spacers
          instead of pooling into one visible void above the CTA. */}
      <div aria-hidden className="grow" />
      <p className="mt-5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
        {soon ? "What's coming" : "What you get"}
      </p>
      <IncludedList items={p.included} tone={soon ? "muted" : "default"} collapsible={collapsible} />
      <div aria-hidden className="grow" />

      {/* Tenure / renewal date for a paid product */}
      {(state === "active" || state === "past_due") && endDate && (
        <p className="mt-4 text-xs" style={{ color: "var(--text-muted)" }}>
          {cancelScheduled ? "Access until " : state === "past_due" ? "⚠ Renewal was due " : "Active until "}
          <strong style={{ color: "var(--text-secondary)" }}>{fmtDate(endDate)}</strong>
          {cancelScheduled ? " · won't renew" : ` · billed ${billed || "monthly"}`}
        </p>
      )}

      {/* Config status for a live product (the next step to actually use it) */}
      {cfg && (
        <div
          className="mt-3 flex items-center gap-2 rounded-lg px-3 py-2 text-xs"
          style={{ backgroundColor: cfg.ok ? "rgba(16,185,129,0.08)" : "rgba(234,179,8,0.10)", color: cfg.ok ? "#10b981" : "#eab308" }}
        >
          <span>{cfg.ok ? "✓" : "⚠"}</span>
          <span className="flex-1">{cfg.text}</span>
          {cfg.href && (
            <Link href={cfg.href} className="shrink-0 font-semibold underline">
              Set up
            </Link>
          )}
        </div>
      )}

      {/* CTA — the SAME action per state as before (Try free / Go live / Renew / Live) */}
      <div className="pt-5">
        {soon ? (
          <p className="rounded-xl border border-dashed px-4 py-3 text-center text-xs font-medium" style={{ borderColor: "var(--border)", color: "var(--text-muted)" }}>
            Included in All-Access the moment it launches
          </p>
        ) : state === "active" ? (
          <>
            <div className="w-full rounded-xl py-3 text-center text-sm font-semibold" style={{ color: "#10b981", backgroundColor: "rgba(16,185,129,0.10)" }}>
              Live ✓
            </div>
            {canCancel && !cancelScheduled && (
              <button
                onClick={onCancel}
                disabled={busy}
                className="mt-2 w-full text-center text-xs underline transition-opacity hover:opacity-80 disabled:opacity-50"
                style={{ color: "var(--text-muted)" }}
              >
                {busy ? "…" : "Cancel plan"}
              </button>
            )}
          </>
        ) : state === "past_due" ? (
          <>
            <button
              onClick={onRenew}
              disabled={busy}
              className="min-h-11 w-full rounded-xl py-3 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy ? "…" : "Renew now →"}
            </button>
            <p className="mt-2 text-center text-xs" style={{ color: "#eab308" }}>
              Renew to keep it live — nothing is deleted
            </p>
          </>
        ) : state === "test" ? (
          <>
            <button
              onClick={onGoLive}
              disabled={busy}
              className="min-h-11 w-full rounded-xl py-3 text-sm font-semibold text-white transition-all hover:opacity-90 disabled:opacity-60"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {busy ? "…" : "Go live →"}
            </button>
            <p className="mt-2 text-center text-xs" style={{ color: "var(--text-muted)" }}>
              {p.live}
            </p>
          </>
        ) : (
          <>
            <button
              onClick={onTryFree}
              disabled={busy}
              className="min-h-11 w-full rounded-xl py-3 text-sm font-semibold transition-all hover:opacity-90 disabled:opacity-60"
              style={{ color: "var(--brand)", backgroundColor: "var(--brand-soft)" }}
            >
              {busy ? "…" : "Try free →"}
            </button>
            <p className="mt-2 text-center text-xs" style={{ color: "var(--text-muted)" }}>
              {p.test}
            </p>
          </>
        )}
      </div>
    </div>
  );
}

// ── The page ────────────────────────────────────────────────────────────────────
export default function Billing() {
  const [prices, setPrices] = useState<Record<string, ProductPrice>>({});
  const [ents, setEnts] = useState<Record<string, Entitlement>>({});
  const [waBot, setWaBot] = useState<BotConfig | null>(null);
  const [period, setPeriod] = useState<Period>("monthly");
  const [busy, setBusy] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [autoGo, setAutoGo] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<CheckoutItem | null>(null);
  const [buyer, setBuyer] = useState<{ name: string; email: string }>({ name: "", email: "" });
  const [overview, setOverview] = useState<BillingOverview | null>(null);
  const [usage, setUsage] = useState<WhatsAppUsage | null>(null);

  const refreshOverview = () => {
    api.billingOverview().then(setOverview).catch(() => {});
    api.getWhatsAppUsage().then(setUsage).catch(() => {});
  };
  const scrollToPlans = () => document.getElementById("plans")?.scrollIntoView({ behavior: "smooth", block: "start" });
  const manageHref = (sku: string) =>
    sku === "whatsapp" ? (waBot ? `/bots/${waBot.id}` : "/setup") : sku === "all_access" ? "/" : `/${sku}`;
  const paymentsOffMsg = `Online payment isn't enabled yet — contact us at ${SUPPORT_EMAIL} and we'll set up your plan.`;

  useEffect(() => {
    const go = new URLSearchParams(window.location.search).get("go");
    if (go) setAutoGo(go);
    supabase.auth.getUser().then(({ data }) => {
      const u = data.user;
      if (u) setBuyer({ name: (u.user_metadata?.business_name as string) || "", email: u.email || "" });
    });
  }, []);

  // Build the checkout summary for a product and open the branded confirm modal.
  // The ACTUAL charge: monthly = the per-month autopay rate; yearly = the
  // discounted per-month rate × 12, charged once.
  const openConfirm = (sku: string) => {
    const paise = termTotal(prices[sku], period); // the exact total charged for this plan
    const isBundle = sku === "all_access";
    if (paise <= 0) {
      setMsg("This plan isn't available for this product — choose another billing option.");
      return;
    }
    if (overview && !overview.can_buy) {
      setMsg(paymentsOffMsg);
      return;
    }
    setMsg(null);
    setConfirm({
      sku,
      name: isBundle ? ALL_ACCESS.name : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? sku),
      icon: isBundle ? "✨" : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.icon ?? "🚀"),
      pricePaise: paise,
      period,
      features: isBundle ? [...ALL_ACCESS.features] : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.features ?? []),
    });
  };

  // Bulletproof load: each call has its own fallback, and loading ALWAYS ends.
  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [p, e, bots, ov, u] = await Promise.all([
          api.listProductPrices().catch(() => ({ products: [] as ProductPrice[] })),
          api.myProducts().catch(() => ({ entitlements: [] as Entitlement[] })),
          api.listBots().catch(() => [] as BotConfig[]),
          api.billingOverview().catch(() => null),
          api.getWhatsAppUsage().catch(() => null),
        ]);
        if (!alive) return;
        setOverview(ov);
        setUsage(u);
        const pm: Record<string, ProductPrice> = {};
        (p.products ?? []).forEach((x) => (pm[x.sku] = x));
        setPrices(pm);
        const em: Record<string, Entitlement> = {};
        (e.entitlements ?? []).forEach((x) => (em[x.sku] = x));
        setEnts(em);
        setWaBot(bots.find((b) => !b.disabled) ?? bots[0] ?? null);
      } catch (err) {
        if (alive) setLoadErr((err as Error).message);
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => { alive = false; };
  }, []);

  const addProduct = async (sku: string) => {
    setBusy(sku); setMsg(null);
    try {
      await api.seedMyProducts([sku]);
      setEnts((p) => ({ ...p, [sku]: { sku, state: "test" } }));
    } catch (e) { setMsg((e as Error).message); } finally { setBusy(null); }
  };

  // Cancel a monthly autopay plan at the end of the current paid cycle — access
  // stays until then, nothing is deleted.
  const cancelPlan = async (sku: string) => {
    const ent = ents[sku];
    const until = ent?.current_period_end ? fmtDate(ent.current_period_end) : "the end of your paid period";
    const label = sku === "all_access" ? "All-Access" : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? "this plan");
    if (!window.confirm(`Cancel ${label}? It won't renew, but you keep full access until ${until}. Nothing is deleted.`)) return;
    setBusy(sku); setMsg(null);
    try {
      await api.billingCancel(sku);
      setEnts((p) => ({ ...p, [sku]: { ...(p[sku] ?? { sku, state: "active" }), cancel_at_period_end: true } }));
      setMsg(`${label} will cancel on ${until}. You keep access until then.`);
    } catch (e) { setMsg((e as Error).message); } finally { setBusy(null); }
  };

  const startCheckout = async (sku: string) => {
    setMsg(null); setBusy(sku);
    try {
      if (!window.Razorpay) throw new Error("Payment is still loading — try again in a moment.");
      const co = await api.billingCheckout(sku, period);
      const name = sku === "all_access" ? "All-Access" : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? "Your product");
      // Monthly opens Razorpay as a subscription (autopay mandate); yearly as a
      // one-time order. The two modes differ only in these id fields.
      const opts: Record<string, unknown> = {
        key: co.key_id,
        currency: co.currency,
        name: "SmartSeller",
        description: `${name} · ${period === "monthly" ? "Monthly (auto-renews)" : period === "quarterly" ? "3 months" : "Yearly"} plan`,
        prefill: { name: buyer.name, email: buyer.email },
        theme: { color: "#5448d9", backdrop_color: "#110E1C" },
        handler: async (resp: unknown) => {
          const r = resp as { razorpay_order_id?: string; razorpay_subscription_id?: string; razorpay_payment_id: string; razorpay_signature: string };
          try {
            await api.billingVerify({
              sku, period,
              razorpay_order_id: r.razorpay_order_id,
              razorpay_subscription_id: r.razorpay_subscription_id,
              razorpay_payment_id: r.razorpay_payment_id,
              razorpay_signature: r.razorpay_signature,
            });
            const end = new Date();
            if (period === "monthly") end.setMonth(end.getMonth() + 1);
            else if (period === "quarterly") end.setMonth(end.getMonth() + 3);
            else end.setFullYear(end.getFullYear() + 1);
            setEnts((p) => ({ ...p, [sku]: { sku, state: "active", period, current_period_end: end.toISOString() } }));
            refreshOverview();
            setMsg(
              period === "monthly"
                ? `You're live! 🎉 ${name} is active — billed monthly, auto-renews.`
                : `You're live! 🎉 ${name} is active until ${end.toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" })}.`,
            );
          } catch (e) { setMsg((e as Error).message); } finally { setBusy(null); }
        },
        modal: { ondismiss: () => { setMsg("Payment cancelled."); setBusy(null); } },
      };
      if (co.mode === "subscription") opts.subscription_id = co.razorpay_subscription_id;
      else { opts.order_id = co.razorpay_order_id; opts.amount = co.amount; }
      const rzp = new window.Razorpay(opts);
      rzp.on("payment.failed", (resp: unknown) => {
        const r = resp as { error?: { description?: string } };
        setMsg("Payment failed. " + (r.error?.description ?? "Please try again."));
        setBusy(null);
      });
      rzp.open();
    } catch (e) { setMsg((e as Error).message); setBusy(null); }
  };

  useEffect(() => {
    if (!autoGo || loading) return;
    const aaActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
    const state = aaActive ? "active" : ents[autoGo]?.state;
    if (state !== "active" && prices[autoGo]) openConfirm(autoGo);
    setAutoGo(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoGo, loading]);

  // Every plan shows its effective PER-MONTH price big, with the real total and
  // saving underneath ("₹8,999 a year · one payment · save ₹2,989").
  const priceFor = (sku: string) => termTotal(prices[sku], period);
  const per = "mo";
  const bigPaise = (sku: string) => perMonth(prices[sku], period);
  const subFor = (sku: string) => termLine(prices[sku], period);
  // Only offer a billing period some buyable product actually has a price for —
  // setting a period's price to 0 in /admin/pricing removes it from this toggle.
  const offered = (p: Period) =>
    p === "monthly" ||
    [...PRODUCTS.map((x) => x.sku as string), "all_access"].some(
      (s) => (prices[s]?.status ?? "live") === "live" && termTotal(prices[s], p) > 0,
    );
  const periods = (["monthly", "quarterly", "yearly"] as Period[]).filter(offered);
  const allAccessActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
  const aaState = ents["all_access"]?.state ?? "none";
  const aaPeriodPaise = priceFor("all_access");

  // Config status for a live product (what the owner still needs to do to actually use it).
  const configStatus = (sku: string, state: string): Cfg => {
    if (state !== "active" && state !== "past_due") return null;
    if (sku === "whatsapp") {
      if (waBot?.whatsapp_connected && waBot?.phone_number_id) return { ok: true, text: "Connected to WhatsApp" };
      return { ok: false, text: "Not connected yet — add your Phone Number ID & token", href: waBot ? `/bots/${waBot.id}/settings` : "/setup" };
    }
    return null;
  };

  // Live vs coming-soon partition — the price book's status wins over the code
  // default; "hidden" products drop out of the page entirely.
  const statusOf = (sku: string) => prices[sku]?.status ?? PRODUCT_MAP[sku as ProductSku]?.status ?? "live";
  const isSoon = (sku: string) => statusOf(sku) === "coming_soon";
  const visible = PRODUCTS.filter((p) => statusOf(p.sku) !== "hidden");
  const liveList = visible.filter((p) => !isSoon(p.sku));
  const soonList = visible.filter((p) => isSoon(p.sku));
  // All-Access respects its own status too — shown "Coming soon", not buyable, when set so.
  const aaStatus = prices["all_access"]?.status ?? "live";
  const aaSoon = aaStatus === "coming_soon" || aaStatus === "hidden";

  // Everything computed from the LIVE price book — never hard-coded numbers.
  const maxSavePct = (p: Period) =>
    Math.max(0, ...[...liveList.map((x) => x.sku as string), ...(aaSoon ? [] : ["all_access"])].map((s) => periodSavePct(prices[s], p)));
  const alaCartePaise = liveList.reduce((s, p) => s + (priceFor(p.sku) ?? 0), 0);
  const aaSavePct = !aaSoon && aaPeriodPaise && alaCartePaise > aaPeriodPaise ? Math.round((1 - aaPeriodPaise / alaCartePaise) * 100) : 0;
  const aaHint = termLine(prices["all_access"], period);

  const chips: Chip[] = visible.map((p) => ({ sku: p.sku, name: SHORT[p.sku] ?? p.name, icon: p.icon, soon: isSoon(p.sku) }));

  // A plan is cancellable only if it's the workspace's OWN monthly autopay
  // subscription (yearly one-time plans, and products granted via All-Access,
  // have no subscription to cancel).
  const cancelScheduledFor = (sku: string) => !!ents[sku]?.cancel_at_period_end;
  const canCancelPlan = (sku: string) => {
    const e = ents[sku];
    return !!e && (e.state === "active" || e.state === "past_due") && e.period === "monthly" && !e.cancel_at_period_end;
  };

  const aaProps: AaProps = {
    chips,
    priceText: rupees(bigPaise("all_access")),
    per,
    hint: aaHint,
    savePct: aaSavePct,
    soon: aaSoon,
    state: aaState,
    endDate: ents["all_access"]?.current_period_end,
    billed: ents["all_access"]?.period,
    busy: busy === "all_access",
    canCancel: canCancelPlan("all_access"),
    cancelScheduled: cancelScheduledFor("all_access"),
    onCancel: () => cancelPlan("all_access"),
    onGo: () => openConfirm("all_access"),
  };

  const productCard = (p: Product, collapsible: boolean) => {
    const soon = isSoon(p.sku);
    const state = allAccessActive ? "active" : (ents[p.sku]?.state ?? "none");
    return (
      <ProductCard
        key={p.sku}
        p={p}
        soon={soon}
        state={state}
        priceText={rupees(bigPaise(p.sku))}
        per={per}
        sub={subFor(p.sku)}
        savePct={periodSavePct(prices[p.sku], period)}
        endDate={allAccessActive ? ents["all_access"]?.current_period_end : ents[p.sku]?.current_period_end}
        billed={(allAccessActive ? ents["all_access"]?.period : ents[p.sku]?.period) || "monthly"}
        cfg={configStatus(p.sku, state)}
        busy={busy === p.sku}
        collapsible={collapsible}
        canCancel={canCancelPlan(p.sku)}
        cancelScheduled={cancelScheduledFor(p.sku)}
        onTryFree={() => addProduct(p.sku)}
        onGoLive={() => openConfirm(p.sku)}
        onRenew={() => openConfirm(p.sku)}
        onCancel={() => cancelPlan(p.sku)}
      />
    );
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-6 animate-fade-up">
      <Script src="https://checkout.razorpay.com/v1/checkout.js" strategy="afterInteractive" />

      <div>
        <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Subscriptions</h1>
        <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Your plan, message usage and payments — and every plan you can switch to.</p>
      </div>

      {msg && (
        <div className="sticky top-2 z-20">
          <Alert variant="info" dismissible onDismiss={() => setMsg(null)}>{msg}</Alert>
        </div>
      )}

      {!loading && (
        <MySubscription
          overview={overview}
          usage={usage}
          ents={ents}
          prices={prices}
          busySku={busy}
          manageHref={manageHref}
          onChangePlan={scrollToPlans}
          onCancel={cancelPlan}
          onUsage={(u) => { setUsage(u); refreshOverview(); }}
        />
      )}

      <div id="plans" className="flex scroll-mt-4 items-start justify-between gap-4 flex-wrap pt-4">
        <div>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Plans</h2>
          <p className="text-sm mt-0.5" style={{ color: "var(--text-muted)" }}>Try any product free. Pay only when you go live.</p>
        </div>
        <div className="inline-flex rounded-xl p-1" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          {periods.map((p) => (
            <button
              key={p}
              onClick={() => setPeriod(p)}
              className="inline-flex min-h-11 items-center justify-center sm:min-h-0 rounded-lg px-4 py-1.5 text-sm font-semibold transition-all"
              style={period === p ? { backgroundColor: "var(--brand)", color: "#fff" } : { color: "var(--text-muted)" }}
            >
              {p === "monthly" ? "Monthly" : p === "quarterly" ? "3 months" : "Yearly"}
              {p !== "monthly" && maxSavePct(p) > 0 && (
                <span
                  className="ml-1.5 rounded-full px-1.5 py-0.5 text-[10px] font-bold"
                  style={period === p ? { backgroundColor: "rgba(255,255,255,0.2)", color: "#fff" } : { backgroundColor: "rgba(16,185,129,0.12)", color: "#10b981" }}
                >
                  save {maxSavePct(p)}%
                </span>
              )}
            </button>
          ))}
        </div>
      </div>

      {loadErr && (
        <Alert variant="error" dismissible onDismiss={() => setLoadErr(null)} action={{ label: "Retry", onClick: () => location.reload() }}>
          Couldn&apos;t load your subscriptions: {loadErr}.
        </Alert>
      )}

      {loading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="rounded-2xl h-56 animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))}
        </div>
      ) : (
        <>
          {/* ── Mobile / tablet (<lg): simple vertical stack — All-Access first
              (featured), then live products, then coming-soon. Normal scroll. */}
          <div className="lg:hidden space-y-4">
            <p className="text-center text-sm" style={{ color: "var(--text-muted)" }}>
              <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>All-Access</span> unlocks every channel
            </p>
            <AllAccessCard {...aaProps} />
            {[...liveList, ...soonList].map((p) => productCard(p, true))}
          </div>

          {/* ── Desktop (lg+): All-Access banner + card grid (site Pricing layout). */}
          <div className="hidden lg:block space-y-6">
            <AllAccessBanner {...aaProps} />

            <p className="text-center text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
              Or activate only the channels you need
            </p>

            <div className="grid grid-cols-3 gap-4 items-stretch">
              {[...liveList, ...soonList].map((p) => productCard(p, false))}
            </div>
          </div>

          {/* Trust strip — matches the promises made on the marketing site. */}
          <div className="flex flex-wrap items-center justify-center gap-x-5 gap-y-2 pt-1">
            {["Free to build & test", "Pay only to go live", "Nothing charged automatically"].map((t) => (
              <span key={t} className="inline-flex items-center gap-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                <CheckIcon /> {t}
              </span>
            ))}
          </div>
        </>
      )}

      <CheckoutModal
        item={confirm}
        busy={busy === confirm?.sku}
        onClose={() => setConfirm(null)}
        onPay={() => {
          const sku = confirm?.sku;
          setConfirm(null);
          if (sku) startCheckout(sku);
        }}
      />
    </div>
  );
}
