"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import Script from "next/script";
import { supabase } from "@/lib/supabase";
import { api, type ProductPrice, type BotConfig, type Entitlement } from "@/lib/api";
import { PRODUCTS, PRODUCT_MAP, ALL_ACCESS, type Product, type ProductSku } from "@/lib/products";
import CheckoutModal, { type CheckoutItem } from "@/components/CheckoutModal";

type Period = "monthly" | "yearly";

declare global {
  interface Window {
    Razorpay?: new (options: Record<string, unknown>) => { open: () => void; on: (e: string, cb: (r: unknown) => void) => void };
  }
}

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

/** % saved by paying yearly instead of 12× monthly (0 when there's no real saving). */
function yearlySavePct(monthlyPaise?: number, yearlyPaise?: number): number {
  if (!monthlyPaise || !yearlyPaise || yearlyPaise >= monthlyPaise * 12) return 0;
  return Math.round((1 - yearlyPaise / (monthlyPaise * 12)) * 100);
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
// On the mobile carousel long lists collapse behind "See everything included" so
// all cards keep a comparable height; nothing is removed — every fact stays one
// tap away. Desktop always shows the full list.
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
function AllAccessCta({ state, endDate, billed, busy, onGo }: { state: string; endDate?: string; billed?: string; busy: boolean; onGo: () => void }) {
  if (state === "active") {
    return (
      <>
        <span className="block w-full rounded-xl bg-white/20 px-6 py-3 text-center text-sm font-semibold text-white">Active ✓</span>
        {endDate && (
          <p className="mt-2 text-center text-xs text-white/80">
            Renews {fmtDate(endDate)} · billed {billed || "monthly"}
          </p>
        )}
      </>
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
  state: string;
  endDate?: string;
  billed?: string;
  busy: boolean;
  onGo: () => void;
};

/** Desktop (lg+) All-Access banner — the headline offer, site-Pricing style. */
function AllAccessBanner(a: AaProps) {
  return (
    <div className="on-dark relative overflow-hidden rounded-2xl p-6 sm:p-8" style={{ background: "var(--brand-gradient)", boxShadow: "0 25px 50px -12px var(--brand-glow)" }}>
      <GradientDepth />
      <div className="relative z-10 flex flex-col gap-8 lg:flex-row lg:items-center lg:justify-between">
        <div className="max-w-2xl">
          <div className="inline-block rounded-full bg-white/20 px-3 py-1 text-xs font-bold tracking-wide text-white">EVERYTHING INCLUDED</div>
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
            <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} onGo={a.onGo} />
          </div>
        </div>
      </div>
    </div>
  );
}

/** All-Access as a mobile-deck card — the banner condensed to card format. */
function AllAccessCard(a: AaProps) {
  return (
    <div className="on-dark relative flex h-full flex-col overflow-hidden rounded-2xl p-6" style={{ background: "var(--brand-gradient)", boxShadow: "0 25px 50px -12px var(--brand-glow)" }}>
      <GradientDepth />
      <div className="relative z-10 flex h-full flex-col">
        <div className="flex items-start justify-between gap-3">
          <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-white/15 text-xl" aria-hidden>
            ✨
          </span>
          <span className="inline-flex shrink-0 items-center rounded-full bg-white/20 px-2.5 py-0.5 text-[11px] font-bold tracking-wide text-white">EVERYTHING INCLUDED</span>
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
          <AllAccessCta state={a.state} endDate={a.endDate} billed={a.billed} busy={a.busy} onGo={a.onGo} />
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
  savePct,
  endDate,
  billed,
  cfg,
  busy,
  collapsible = false,
  onTryFree,
  onGoLive,
  onRenew,
}: {
  p: Product;
  soon: boolean;
  state: string;
  priceText: string;
  per: string;
  savePct: number;
  endDate?: string;
  billed?: string;
  cfg: Cfg;
  busy: boolean;
  collapsible?: boolean;
  onTryFree: () => void;
  onGoLive: () => void;
  onRenew: () => void;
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
          {state === "past_due" ? "⚠ Renewal was due " : "Active until "}
          <strong style={{ color: "var(--text-secondary)" }}>{fmtDate(endDate)}</strong>
          {" · billed "}
          {billed || "monthly"}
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
          <div className="w-full rounded-xl py-3 text-center text-sm font-semibold" style={{ color: "#10b981", backgroundColor: "rgba(16,185,129,0.10)" }}>
            Live ✓
          </div>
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

// ── Mobile / tablet swipe deck (site Pricing carousel, adapted to the CRM) ─────
// One card ~78vw (cap 340px) snap-centered; both neighbours peek ≈25px; the
// nearest-to-centre card renders full-opacity + lifted, off-centre cards dim +
// scale down. Scroll-driven dots with 44px targets. Reduced-motion-safe.
function MobileDeck({ slides, featuredIndex }: { slides: { key: string; label: string; node: React.ReactNode }[]; featuredIndex: number }) {
  const trackRef = useRef<HTMLDivElement>(null);
  const scrollRaf = useRef<number | null>(null);
  const [active, setActive] = useState(featuredIndex);

  /** Center card `i` in the scrollport. behavior "auto" = instant (no animation). */
  const centerCard = useCallback((i: number, smooth: boolean) => {
    const track = trackRef.current;
    const card = track?.children[i] as HTMLElement | undefined;
    if (!track || !card) return;
    const left = card.offsetLeft - (track.clientWidth - card.clientWidth) / 2;
    track.scrollTo({ left, behavior: smooth ? "smooth" : "auto" });
  }, []);

  // On mount, start the deck centered on the featured All-Access card (instant
  // scroll position, never animated → reduced-motion-safe).
  useEffect(() => {
    centerCard(featuredIndex, false);
  }, [centerCard, featuredIndex]);

  // Scroll-driven slide indicator — passive listener, work throttled to one rAF.
  useEffect(() => {
    const track = trackRef.current;
    if (!track) return;
    const onScroll = () => {
      if (scrollRaf.current !== null) return;
      scrollRaf.current = requestAnimationFrame(() => {
        scrollRaf.current = null;
        const center = track.scrollLeft + track.clientWidth / 2;
        let best = 0;
        let bestDist = Infinity;
        Array.from(track.children).forEach((el, i) => {
          const c = el as HTMLElement;
          const d = Math.abs(c.offsetLeft + c.clientWidth / 2 - center);
          if (d < bestDist) {
            bestDist = d;
            best = i;
          }
        });
        setActive(best);
      });
    };
    track.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      track.removeEventListener("scroll", onScroll);
      if (scrollRaf.current !== null) cancelAnimationFrame(scrollRaf.current);
    };
  }, []);

  const goTo = useCallback(
    (i: number) => {
      const reduce = typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      centerCard(i, !reduce);
    },
    [centerCard],
  );

  return (
    <>
      <div
        ref={trackRef}
        aria-roledescription="carousel"
        aria-label="Subscription plans"
        className="flex snap-x snap-mandatory items-stretch gap-4 overflow-x-auto overscroll-x-contain px-[calc((100vw-min(78vw,340px))/2)] pb-8 pt-2 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
      >
        {slides.map((s, i) => (
          <div key={s.key} className="w-[78vw] max-w-[340px] shrink-0 snap-center snap-always">
            {/* Transform on an INNER wrapper so scroll-snap geometry never shifts
                mid-animation; scale is motion-safe only — reduced-motion users get
                the dim (a state, not motion) with no animation. */}
            <div
              className={`h-full rounded-2xl motion-safe:transition-[transform,opacity,box-shadow] motion-safe:duration-300 motion-safe:ease-out ${
                i === active ? "opacity-100 shadow-[0_30px_60px_-30px_rgba(15,23,42,0.35)]" : "opacity-60 motion-safe:scale-[0.95]"
              }`}
            >
              {s.node}
            </div>
          </div>
        ))}
      </div>

      {/* Slide indicator — scroll-driven dots, 44px touch targets. */}
      <div className="flex items-center justify-center" role="tablist" aria-label="Go to plan">
        {slides.map((s, i) => (
          <button key={s.key} type="button" role="tab" aria-selected={i === active} aria-label={`Go to ${s.label}`} onClick={() => goTo(i)} className="grid h-11 w-11 place-items-center">
            <span
              className="block rounded-full motion-safe:transition-all motion-safe:duration-300"
              style={i === active ? { height: 8, width: 24, backgroundColor: "var(--brand)" } : { height: 8, width: 8, backgroundColor: "var(--border)" }}
            />
          </button>
        ))}
      </div>
    </>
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

  useEffect(() => {
    const go = new URLSearchParams(window.location.search).get("go");
    if (go) setAutoGo(go);
    supabase.auth.getUser().then(({ data }) => {
      const u = data.user;
      if (u) setBuyer({ name: (u.user_metadata?.business_name as string) || "", email: u.email || "" });
    });
  }, []);

  // Build the checkout summary for a product and open the branded confirm modal.
  const openConfirm = (sku: string) => {
    const paise = (period === "monthly" ? prices[sku]?.monthly_paise : prices[sku]?.yearly_paise) ?? 0;
    const isBundle = sku === "all_access";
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
        const [p, e, bots] = await Promise.all([
          api.listProductPrices().catch(() => ({ products: [] as ProductPrice[] })),
          api.myProducts().catch(() => ({ entitlements: [] as Entitlement[] })),
          api.listBots().catch(() => [] as BotConfig[]),
        ]);
        if (!alive) return;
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

  const startCheckout = async (sku: string) => {
    setMsg(null); setBusy(sku);
    try {
      if (!window.Razorpay) throw new Error("Payment is still loading — try again in a moment.");
      const co = await api.billingCheckout(sku, period);
      const rzp = new window.Razorpay({
        key: co.key_id,
        order_id: co.razorpay_order_id,
        amount: co.amount,
        currency: co.currency,
        name: "SmartSeller",
        description: `${sku === "all_access" ? "All-Access" : (PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? sku)} · ${period === "monthly" ? "Monthly" : "Yearly"} plan`,
        prefill: { name: buyer.name, email: buyer.email },
        theme: { color: "#5448d9", backdrop_color: "#110E1C" },
        handler: async (resp: unknown) => {
          const r = resp as { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string };
          try {
            await api.billingVerify({ sku, period, razorpay_order_id: r.razorpay_order_id, razorpay_payment_id: r.razorpay_payment_id, razorpay_signature: r.razorpay_signature });
            const end = new Date();
            if (period === "yearly") end.setFullYear(end.getFullYear() + 1); else end.setDate(end.getDate() + 30);
            setEnts((p) => ({ ...p, [sku]: { sku, state: "active", period, current_period_end: end.toISOString() } }));
            setMsg(`You're live! 🎉 ${PRODUCT_MAP[sku as keyof typeof PRODUCT_MAP]?.name ?? "Your product"} is active until ${end.toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" })}.`);
          } catch (e) { setMsg((e as Error).message); } finally { setBusy(null); }
        },
        modal: { ondismiss: () => { setMsg("Payment cancelled."); setBusy(null); } },
      });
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

  const priceFor = (sku: string) => (period === "monthly" ? prices[sku]?.monthly_paise : prices[sku]?.yearly_paise);
  const per = period === "monthly" ? "mo" : "yr";
  const allAccessActive = ents["all_access"]?.state === "active" || ents["all_access"]?.state === "past_due";
  const aaState = ents["all_access"]?.state ?? "none";
  const aaPaise = period === "monthly" ? prices["all_access"]?.monthly_paise : prices["all_access"]?.yearly_paise;
  const aaYearlyPaise = prices["all_access"]?.yearly_paise;

  // Config status for a live product (what the owner still needs to do to actually use it).
  const configStatus = (sku: string, state: string): Cfg => {
    if (state !== "active" && state !== "past_due") return null;
    if (sku === "whatsapp") {
      if (waBot?.whatsapp_connected && waBot?.phone_number_id) return { ok: true, text: "Connected to WhatsApp" };
      return { ok: false, text: "Not connected yet — add your Phone Number ID & token", href: waBot ? `/bots/${waBot.id}/settings` : "/setup" };
    }
    return null;
  };

  // Live vs coming-soon partition — the price book's status wins over the code default.
  const isSoon = (sku: string) => (prices[sku]?.status ?? PRODUCT_MAP[sku as ProductSku]?.status) === "coming_soon";
  const liveList = PRODUCTS.filter((p) => !isSoon(p.sku));
  const soonList = PRODUCTS.filter((p) => isSoon(p.sku));

  // Everything computed from the LIVE price book — never hard-coded numbers.
  const maxYearlyPct = Math.max(
    yearlySavePct(prices["all_access"]?.monthly_paise, prices["all_access"]?.yearly_paise),
    ...liveList.map((p) => yearlySavePct(prices[p.sku]?.monthly_paise, prices[p.sku]?.yearly_paise)),
  );
  const alaCartePaise = liveList.reduce((s, p) => s + (priceFor(p.sku) ?? 0), 0);
  const aaSavePct = aaPaise && alaCartePaise > aaPaise ? Math.round((1 - aaPaise / alaCartePaise) * 100) : 0;
  const aaHint = aaYearlyPaise
    ? period === "yearly"
      ? `≈ ₹${Math.round(aaYearlyPaise / 100 / 12).toLocaleString("en-IN")}/mo, billed yearly`
      : `or ${rupees(aaYearlyPaise)}/year`
    : "";

  const chips: Chip[] = PRODUCTS.map((p) => ({ sku: p.sku, name: SHORT[p.sku] ?? p.name, icon: p.icon, soon: isSoon(p.sku) }));

  const aaProps: AaProps = {
    chips,
    priceText: rupees(aaPaise),
    per,
    hint: aaHint,
    savePct: aaSavePct,
    state: aaState,
    endDate: ents["all_access"]?.current_period_end,
    billed: ents["all_access"]?.period,
    busy: busy === "all_access",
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
        priceText={rupees(priceFor(p.sku))}
        per={per}
        savePct={period === "yearly" ? yearlySavePct(prices[p.sku]?.monthly_paise, prices[p.sku]?.yearly_paise) : 0}
        endDate={allAccessActive ? ents["all_access"]?.current_period_end : ents[p.sku]?.current_period_end}
        billed={(allAccessActive ? ents["all_access"]?.period : ents[p.sku]?.period) || "monthly"}
        cfg={configStatus(p.sku, state)}
        busy={busy === p.sku}
        collapsible={collapsible}
        onTryFree={() => addProduct(p.sku)}
        onGoLive={() => openConfirm(p.sku)}
        onRenew={() => openConfirm(p.sku)}
      />
    );
  };

  // Mobile deck order — All-Access in the middle, featured (site Pricing pattern).
  const mobileOrder: (Product | "bundle")[] = [...liveList.slice(0, 2), "bundle", ...liveList.slice(2), ...soonList];
  const featuredIndex = mobileOrder.indexOf("bundle");
  const slides = mobileOrder.map((entry) =>
    entry === "bundle"
      ? { key: "all_access", label: ALL_ACCESS.name, node: <AllAccessCard {...aaProps} /> }
      : { key: entry.sku, label: entry.name, node: productCard(entry, true) },
  );

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-5xl mx-auto space-y-6 animate-fade-up">
      <Script src="https://checkout.razorpay.com/v1/checkout.js" strategy="afterInteractive" />

      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Subscriptions</h1>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>Try any product free. Pay only when you go live.</p>
        </div>
        <div className="inline-flex rounded-xl p-1" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          {(["monthly", "yearly"] as Period[]).map((p) => (
            <button
              key={p}
              onClick={() => setPeriod(p)}
              className="inline-flex min-h-11 items-center justify-center sm:min-h-0 rounded-lg px-4 py-1.5 text-sm font-semibold transition-all"
              style={period === p ? { backgroundColor: "var(--brand)", color: "#fff" } : { color: "var(--text-muted)" }}
            >
              {p === "monthly" ? "Monthly" : "Yearly"}
              {p === "yearly" && maxYearlyPct > 0 && (
                <span
                  className="ml-1.5 rounded-full px-1.5 py-0.5 text-[10px] font-bold"
                  style={period === p ? { backgroundColor: "rgba(255,255,255,0.2)", color: "#fff" } : { backgroundColor: "rgba(16,185,129,0.12)", color: "#10b981" }}
                >
                  save up to {maxYearlyPct}%
                </span>
              )}
            </button>
          ))}
        </div>
      </div>

      {msg && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(84, 72, 217,0.08)", border: "1px solid rgba(84, 72, 217,0.2)", color: "var(--brand)" }}>{msg}</div>
      )}
      {loadErr && (
        <div className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}>
          Couldn&apos;t load your subscriptions: {loadErr}. <button onClick={() => location.reload()} className="underline font-semibold">Retry</button>
        </div>
      )}

      {loading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="rounded-2xl h-56 animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
          ))}
        </div>
      ) : (
        <>
          {/* ── Mobile / tablet (<lg): swipeable snap deck, All-Access centered &
              featured. Full-bleed on purpose (negative margins escape the page
              padding); the track is the one intentional horizontal scroller. */}
          <div className="lg:hidden -mx-4 sm:-mx-6">
            <p className="mb-2 text-center text-sm" style={{ color: "var(--text-muted)" }}>
              Swipe to compare — <span className="font-semibold" style={{ color: "var(--text-secondary)" }}>All-Access</span> unlocks every channel
            </p>
            <MobileDeck slides={slides} featuredIndex={featuredIndex} />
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
