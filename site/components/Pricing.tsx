"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { SUPPORT_MAILTO } from "@/lib/config";
import {
  PRODUCTS,
  ALL_ACCESS,
  tryHref,
  fetchLivePrices,
  DEFAULT_PRICES,
  LAUNCH_FLAGSHIP,
  type LivePrices,
  type Money,
  type ProductSku,
  type SiteProduct,
} from "@/lib/products";
import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import CountUp from "@/components/CountUp";
import { BrandIcon } from "@/components/BrandIcons";
import { Container, SectionHeading } from "@/components/ui";

// Short pillar names for the All-Access chips.
const SHORT: Record<string, string> = {
  website: "Website",
  whatsapp: "WhatsApp",
  reviews: "Reviews",
  instagram: "Instagram",
  marketing: "Marketing",
};

type Billing = "monthly" | "quarterly" | "yearly";

function CheckIcon({ tone = "emerald" }: { tone?: "emerald" | "light" | "muted" }) {
  const color =
    tone === "light" ? "text-orange-200" : tone === "muted" ? "text-slate-400" : "text-emerald-500";
  return (
    <svg className={`mt-0.5 h-4 w-4 shrink-0 ${color}`} fill="currentColor" viewBox="0 0 20 20">
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

/** % saved on the annual plan vs the monthly plan. Both inputs are per-month
 *  rates, so it's simply how much lower the annual monthly rate is (0 if none). */
function yearlySavePct(monthly: number, yearly: number): number {
  if (monthly <= 0 || yearly <= 0 || yearly >= monthly) return 0;
  return Math.round((1 - yearly / monthly) * 100);
}

/** The big price shown on every card is ALWAYS per-month. Both stored figures are
 *  per-month already — monthly-plan rate vs the discounted annual-plan rate. */
function perMonth(m: Money, yearly: boolean): number {
  return yearly ? m.yearly : m.monthly;
}

/** The subline under the price: monthly autopays; yearly is charged once a year
 *  as the per-month rate × 12. */
function priceSub(m: Money, yearly: boolean): string {
  return yearly ? `billed annually · ₹${inr(m.yearly * 12)}/yr` : "billed monthly · auto-renews";
}

const inr = (n: number) => n.toLocaleString("en-IN");

// One chip per channel on the All-Access surfaces, with a live/soon marker.
type Chip = { sku: ProductSku; name: string; soon: boolean };

function ChannelChips({ chips, small = false }: { chips: Chip[]; small?: boolean }) {
  return (
    <div className={`flex flex-wrap ${small ? "mt-4 gap-1" : "mt-5 gap-2"}`}>
      {chips.map((c) => (
        <span
          key={c.sku}
          className={`inline-flex items-center bg-white text-slate-800 shadow-sm ${
            small ? "gap-1 rounded-lg px-1.5 py-0.5 text-[11px] font-medium" : "gap-1.5 rounded-xl px-3 py-1.5 text-sm font-medium"
          }`}
        >
          <BrandIcon name={c.sku} className={small ? "h-3.5 w-3.5" : "h-4 w-4"} />
          {c.name}
          {c.soon && (
            <span className="rounded-full bg-orange-100 px-1.5 py-px text-[9px] font-bold uppercase tracking-wide text-orange-600">
              Soon
            </span>
          )}
        </span>
      ))}
    </div>
  );
}

// ── Checklist (shared card internals) ─────────────────────────────────────────
// On the mobile carousel long included-lists collapse behind "See everything
// included" so all cards keep a comparable height; nothing is ever removed —
// every fact stays one tap away. Desktop always shows the full list.
// 5 = every live channel (7 items each) shows exactly 5 rows + "+2 more", so the
// carousel cards read equally dense with no blank belly in shorter cards.
const COLLAPSED_COUNT = 5;

function IncludedList({
  items,
  tone = "emerald",
  collapsible = false,
}: {
  items: readonly string[];
  tone?: "emerald" | "light" | "muted";
  collapsible?: boolean;
}) {
  const [open, setOpen] = useState(false);
  // Only collapse when it hides ≥2 rows — a "+1 more" button is worse than the row.
  const canCollapse = collapsible && items.length > COLLAPSED_COUNT + 1;
  const shown = canCollapse && !open ? items.slice(0, COLLAPSED_COUNT) : items;
  const textColor =
    tone === "light" ? "text-orange-50" : tone === "muted" ? "text-slate-500" : "text-slate-600";
  const btnColor =
    tone === "light" ? "text-white hover:text-orange-100" : "text-orange-600 hover:text-orange-700";
  return (
    <>
      <ul className="mt-3 space-y-2.5">
        {shown.map((f) => (
          <li key={f} className={`flex items-start gap-2.5 text-sm leading-relaxed ${textColor}`}>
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
          className={`mt-1 min-h-[44px] self-start text-left text-sm font-semibold ${btnColor}`}
        >
          {open ? "Show less" : `See everything included (+${items.length - COLLAPSED_COUNT} more)`}
        </button>
      )}
    </>
  );
}

// ── The three card faces (shared by the desktop grid and the mobile carousel) ─

/** A live, purchasable channel card. */
function LiveCard({
  p,
  price,
  yearly,
  quarterly = false,
  collapsible = false,
}: {
  p: SiteProduct;
  price: Money;
  yearly: boolean;
  quarterly?: boolean;
  collapsible?: boolean;
}) {
  const q = price.quarterly ?? 0;
  const savePct = yearlySavePct(price.monthly, price.yearly);
  return (
    <div className="flex h-full flex-col rounded-2xl border border-slate-200 bg-white p-6 transition-all duration-300 hover:-translate-y-1 hover:border-orange-200 hover:shadow-[0_30px_60px_-30px_rgba(15,23,42,0.25)] sm:p-7">
      <div className="flex items-start justify-between gap-3">
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-slate-50">
          <BrandIcon name={p.sku} className="h-6 w-6" />
        </span>
        <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700">
          <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" /> Live now
        </span>
      </div>

      <h3 className="mt-4 text-lg font-bold text-slate-900">{p.name}</h3>
      {/* min-h keeps every card's price row on the same baseline across the set. */}
      <p className="mt-0.5 min-h-10 text-sm text-slate-500">{p.outcome}</p>

      <div className="mt-4 flex items-baseline gap-1.5">
        <CountUp
          value={quarterly ? q : perMonth(price, yearly)}
          className="text-3xl font-bold tracking-tight text-slate-900"
        />
        <span className="text-sm font-medium text-slate-400">{quarterly ? "/3 months" : "/mo"}</span>
        {yearly && savePct > 0 && (
          <span className="ml-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-700">
            save {savePct}%
          </span>
        )}
      </div>
      {/* Monthly autopays; yearly is one payment of the per-month rate × 12. */}
      <p className="mt-1 min-h-4 text-xs text-slate-400">
        {quarterly ? `one payment · ₹${inr(Math.round(q / 3))}/mo · no auto-renew` : priceSub(price, yearly)}
      </p>

      {/* Equal-height rows: any leftover height splits 50/50 across these two
          spacers instead of pooling into one visible void above the CTA. */}
      <div aria-hidden className="grow" />
      <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-slate-400">
        What you get
      </p>
      <IncludedList items={p.included} collapsible={collapsible} />
      <div aria-hidden className="grow" />

      <div className="pt-6">
        <a href={tryHref(p.sku)} className="btn-primary w-full">
          Try Free
        </a>
        <p className="mt-2 text-center text-xs text-slate-400">
          Free to build & test · pay only to go live
        </p>
      </div>
    </div>
  );
}

/** A coming-soon channel card — same honesty, clearly not purchasable yet. */
function SoonCard({ p, collapsible = false }: { p: SiteProduct; collapsible?: boolean }) {
  return (
    <div className="flex h-full flex-col rounded-2xl border border-slate-200 bg-slate-50/60 p-6 transition-colors hover:border-slate-300 sm:p-7">
      <div className="flex items-start justify-between gap-3">
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-white">
          <BrandIcon name={p.sku} className="h-6 w-6" />
        </span>
        <span className="inline-flex shrink-0 items-center rounded-full bg-orange-50 px-2.5 py-0.5 text-[11px] font-semibold text-orange-700">
          Coming soon
        </span>
      </div>

      <h3 className="mt-4 text-lg font-bold text-slate-700">{p.name}</h3>
      <p className="mt-0.5 min-h-10 text-sm text-slate-500">{p.outcome}</p>

      {/* Same two-spacer trick as LiveCard — teaser cards have less content, so
          the extra height reads as even breathing room, not one blank belly. */}
      <div aria-hidden className="grow" />
      <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-slate-400">
        What&apos;s coming
      </p>
      <IncludedList items={p.included} tone="muted" collapsible={collapsible} />
      <div aria-hidden className="grow" />

      <div className="pt-6">
        <p className="rounded-xl border border-dashed border-slate-300 px-4 py-3 text-center text-xs font-medium text-slate-500">
          Included in All-Access the moment it launches
        </p>
      </div>
    </div>
  );
}

/** All-Access as a carousel card — the same gradient-hero elevation as the
 *  desktop banner, condensed to card format for the mobile swipe deck. When the
 *  bundle isn't live (price-book status) it shows "Coming soon", not a CTA. */
function AllAccessCard({
  monthly,
  yearly,
  bundleSavePct,
  isYearly,
  soon,
  chips,
  href,
}: {
  monthly: number;
  yearly: number;
  bundleSavePct: number;
  isYearly: boolean;
  soon: boolean;
  chips: Chip[];
  href: string;
}) {
  return (
    <div
      className="relative flex h-full flex-col overflow-hidden rounded-2xl p-6 shadow-2xl shadow-[#5448d9]/30 ring-1 ring-white/20 sm:p-7"
      style={{ background: "linear-gradient(150deg, #4f43d6 0%, #5b4bdd 45%, #7b42e5 100%)" }}
    >
      {/* Same minimal depth language as the desktop banner — one soft top light
          and a grounding shadow. */}
      <div aria-hidden className="pointer-events-none absolute inset-0">
        <div
          className="absolute -inset-x-10 -top-28 h-56"
          style={{ background: "radial-gradient(60% 80% at 32% 0%, rgba(255,255,255,0.20), transparent 70%)" }}
        />
        <div
          className="absolute inset-x-0 bottom-0 h-1/2"
          style={{ background: "linear-gradient(to top, rgba(18,10,54,0.35), transparent)" }}
        />
      </div>

      <div className="relative z-10 flex h-full flex-col">
        <div className="flex items-start justify-between gap-3">
          <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-white/15">
            <span className="text-xl" aria-hidden>
              ✨
            </span>
          </span>
          <span className="inline-flex shrink-0 items-center rounded-full bg-white/20 px-2.5 py-0.5 text-[11px] font-bold tracking-wide text-white">
            {soon ? "COMING SOON" : "EVERYTHING INCLUDED"}
          </span>
        </div>

        <h3 className="mt-4 text-lg font-bold text-white">{ALL_ACCESS.name}</h3>
        <p className="mt-0.5 min-h-10 text-sm text-orange-100">{ALL_ACCESS.tagline}</p>

        <div className="mt-4 flex items-baseline gap-1.5">
          <CountUp value={perMonth({ monthly, yearly }, isYearly)} className="text-3xl font-bold tracking-tight text-white" />
          <span className="text-sm font-medium text-orange-200">/mo</span>
        </div>
        <p className="mt-1 text-xs text-orange-200">
          {isYearly ? `billed annually · ₹${inr(yearly * 12)}/yr` : "billed monthly · auto-renews"}
        </p>
        {!soon && bundleSavePct > 0 && (
          <p className="mt-2 self-start rounded-full bg-white/15 px-2.5 py-0.5 text-[11px] font-bold text-white">
            Save {bundleSavePct}% vs channels bought separately
          </p>
        )}

        {/* The 5 channels as chips — instantly scannable on a phone. Kept compact:
            this card is the deck's tallest and sets the stretch height for every
            other card, so every saved chip row shrinks the whole deck's voids. */}
        <ChannelChips chips={chips} small />

        <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-orange-200">
          What you get
        </p>
        <IncludedList items={ALL_ACCESS.included} tone="light" collapsible />

        <div className="mt-auto pt-6">
          {soon ? (
            <p className="rounded-xl border border-dashed border-white/40 px-4 py-3 text-center text-xs font-medium text-orange-100">
              Coming soon — every channel in one plan
            </p>
          ) : (
            <>
              <a
                href={href}
                className="block w-full rounded-xl bg-white px-6 py-3.5 text-center font-semibold text-orange-600 transition-all hover:bg-orange-50"
              >
                Try Free
              </a>
              <p className="mt-2 text-center text-xs text-orange-200">No card needed · pay only to go live</p>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

// ── The section ────────────────────────────────────────────────────────────────

export default function Pricing() {
  // Seed with the code defaults (so SSR / pre-fetch shows real numbers, never ₹0),
  // then swap in the live, admin-editable price book from the backend. CountUp rolls
  // each figure up from 0, and re-animates if the live value differs from the default.
  const [prices, setPrices] = useState<LivePrices>(DEFAULT_PRICES);
  const [billing, setBilling] = useState<Billing>("monthly");
  const yearly = billing === "yearly";

  useEffect(() => {
    let alive = true;
    fetchLivePrices().then((p) => {
      if (alive) setPrices(p);
    });
    return () => {
      alive = false;
    };
  }, []);

  // Effective status = the LIVE price book (admin-editable), never the hard-coded
  // SiteProduct.status — so the site can never disagree with the CRM. "hidden" drops out.
  const statusOf = (sku: ProductSku) => prices.statusBySku[sku];
  const visibleProducts = PRODUCTS.filter((p) => statusOf(p.sku) !== "hidden");
  const liveProducts = visibleProducts.filter((p) => statusOf(p.sku) === "live");
  const soonProducts = visibleProducts.filter((p) => statusOf(p.sku) === "coming_soon");
  const allAccessSoon = prices.allAccessStatus !== "live";

  // The 5 channels as chips (with a live/soon marker) for the All-Access surfaces.
  const chips: Chip[] = visibleProducts.map((p) => ({
    sku: p.sku,
    name: SHORT[p.sku] ?? p.name,
    soon: statusOf(p.sku) === "coming_soon",
  }));

  // Everything computed from the LIVE price book — never hard-coded numbers.
  const derived = useMemo(() => {
    // À-la-carte total of the live channels, for the All-Access comparison.
    const alaCarteMonthly = liveProducts.reduce((s, p) => s + prices.bySku[p.sku].monthly, 0);
    const alaCarteYearly = liveProducts.reduce((s, p) => s + prices.bySku[p.sku].yearly, 0);
    const bundle = yearly ? prices.allAccessYearly : prices.allAccessMonthly;
    const alaCarte = yearly ? alaCarteYearly : alaCarteMonthly;
    const bundleSavePct = alaCarte > bundle ? Math.round((1 - bundle / alaCarte) * 100) : 0;
    // The biggest yearly discount across live channels + the bundle (for the toggle hint).
    const maxYearlyPct = Math.max(
      yearlySavePct(prices.allAccessMonthly, prices.allAccessYearly),
      ...liveProducts.map((p) => yearlySavePct(prices.bySku[p.sku].monthly, prices.bySku[p.sku].yearly)),
    );
    return { alaCarte, bundle, bundleSavePct, maxYearlyPct };
  }, [prices, yearly, liveProducts]);

  const allAccessHref = tryHref(...liveProducts.map((p) => p.sku));

  // ── Mobile carousel — live channels first, coming-soon next, All-Access LAST
  // (it's coming-soon at go-live, so it must not be the hero). The deck opens
  // centered on the flagship LIVE card (WhatsApp), falling back to the first live
  // card, else the bundle.
  const mobileOrder: (SiteProduct | "bundle")[] = useMemo(
    () => [...liveProducts, ...soonProducts, "bundle"],
    [liveProducts, soonProducts],
  );
  const featuredEntry = liveProducts.find((p) => p.sku === LAUNCH_FLAGSHIP) ?? liveProducts[0];
  const featuredIndex = featuredEntry ? mobileOrder.indexOf(featuredEntry) : mobileOrder.indexOf("bundle");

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

  // On mount, start the deck centered on the featured (flagship) card. This is an
  // instant scroll position (never animated), so it's reduced-motion-safe. Also seed
  // the active index so the dot indicator starts on the featured card (no stale frame
  // before the scroll listener fires).
  useEffect(() => {
    centerCard(featuredIndex, false);
    setActive(featuredIndex);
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
      const reduce =
        typeof window !== "undefined" &&
        window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      centerCard(i, !reduce);
    },
    [centerCard],
  );

  return (
    <section id="pricing" className="bg-white py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="Pricing"
            title="One SmartSeller. Pay for what you need."
            sub="Pick the channels you want SmartSeller to run and add more anytime. Try everything free; you pay only when you go live. Or take All-Access and unlock all five."
            className="mb-10"
          />
        </Reveal>

        {/* Monthly / Yearly — real yearly prices exist in the price book */}
        <Reveal>
          <div className="mb-10 flex justify-center">
            <div
              role="tablist"
              aria-label="Billing period"
              className="inline-flex items-center rounded-full border border-slate-200 bg-slate-100 p-1"
            >
              {(["monthly", "quarterly", "yearly"] as const)
                .filter(
                  (b) =>
                    b === "monthly" ||
                    liveProducts.some((p) => ((b === "quarterly" ? prices.bySku[p.sku].quarterly : prices.bySku[p.sku].yearly) ?? 0) > 0),
                )
                .map((b) => (
                <button
                  key={b}
                  role="tab"
                  aria-selected={billing === b}
                  onClick={() => setBilling(b)}
                  className={`min-h-[44px] rounded-full px-5 text-sm font-semibold transition-all ${
                    billing === b ? "bg-white text-slate-900 shadow-sm" : "text-slate-500 hover:text-slate-700"
                  }`}
                >
                  {b === "monthly" ? "Monthly" : b === "quarterly" ? "3 months" : "Yearly"}
                  {b === "yearly" && derived.maxYearlyPct > 0 && (
                    <span className="ml-1.5 rounded-full bg-emerald-100 px-1.5 py-0.5 text-[10px] font-bold text-emerald-700">
                      save up to {derived.maxYearlyPct}%
                    </span>
                  )}
                </button>
              ))}
            </div>
          </div>
        </Reveal>
      </Container>

      {/* ── Mobile / tablet: swipeable snap deck, opening centered on the flagship
          live channel; All-Access is the last card. Full-bleed on purpose; the track
          is the ONE intentional horizontal scroller on the page and is self-contained
          (overscroll-x-contain). */}
      <Reveal className="lg:hidden">
        <p className="mb-4 text-center text-sm text-slate-500">
          Swipe to compare — start with{" "}
          <span className="font-semibold text-slate-700">WhatsApp</span>, add channels anytime
        </p>
        {/* Geometry (at 375px): card = 78vw ≈ 293px (cap 340px); track padding =
            (100vw − card)/2 ≈ 41px, so the centered card is exactly centered and
            BOTH neighbours peek by padding − gap(16px) ≈ 25px — clearly "more
            cards" on each side. The active (nearest-to-centre) slide, tracked by
            the existing rAF listener, renders full-opacity + lifted; off-centre
            slides dim + scale down (app-store carousel). The transform lives on an
            INNER wrapper so scroll-snap geometry never shifts mid-animation; scale
            is motion-safe only — reduced-motion users get the dim (a state, not
            motion) with no animation. */}
        <div
          ref={trackRef}
          aria-roledescription="carousel"
          aria-label="Pricing plans"
          className="flex snap-x snap-mandatory items-stretch gap-4 overflow-x-auto overscroll-x-contain scrollbar-none px-[calc((100vw-min(78vw,340px))/2)] pb-10 pt-2"
        >
          {mobileOrder.map((entry, i) => {
            const fx = `h-full rounded-2xl motion-safe:transition-[transform,opacity,box-shadow] motion-safe:duration-300 motion-safe:ease-out ${
              i === active
                ? "opacity-100 shadow-[0_30px_60px_-30px_rgba(15,23,42,0.35)]"
                : "opacity-60 motion-safe:scale-[0.95]"
            }`;
            return entry === "bundle" ? (
              <div key="all-access" className="w-[78vw] max-w-[340px] shrink-0 snap-center snap-always">
                <div className={fx}>
                  <AllAccessCard
                    monthly={prices.allAccessMonthly}
                    yearly={prices.allAccessYearly}
                    bundleSavePct={derived.bundleSavePct}
                    isYearly={yearly}
                    soon={allAccessSoon}
                    chips={chips}
                    href={allAccessHref}
                  />
                </div>
              </div>
            ) : (
              <div key={entry.sku} className="w-[78vw] max-w-[340px] shrink-0 snap-center snap-always">
                <div className={fx}>
                  {statusOf(entry.sku) === "live" ? (
                    <LiveCard p={entry} price={prices.bySku[entry.sku]} yearly={yearly} quarterly={billing === "quarterly"} collapsible />
                  ) : (
                    <SoonCard p={entry} collapsible />
                  )}
                </div>
              </div>
            );
          })}
        </div>

        {/* Slide indicator — scroll-driven dots, 44px touch targets. */}
        <div className="flex items-center justify-center" role="tablist" aria-label="Go to pricing card">
          {mobileOrder.map((entry, i) => {
            const name = entry === "bundle" ? ALL_ACCESS.name : entry.name;
            const isActive = i === active;
            return (
              <button
                key={name}
                type="button"
                role="tab"
                aria-selected={isActive}
                aria-label={`Go to ${name}`}
                onClick={() => goTo(i)}
                className="grid h-11 w-11 place-items-center"
              >
                <span
                  className={`block rounded-full motion-safe:transition-all motion-safe:duration-300 ${
                    isActive ? "h-2 w-6 bg-orange-600" : "h-2 w-2 bg-slate-300"
                  }`}
                />
              </button>
            );
          })}
        </div>
      </Reveal>

      {/* ── Desktop (lg+): the classic grid — All-Access banner + channel cards. */}
      <Container className="hidden lg:block">
        {/* All-Access bundle — the headline offer */}
        <Reveal>
          <div
            className="relative mb-12 overflow-hidden rounded-3xl p-8 shadow-2xl shadow-[#5448d9]/30 sm:p-10"
            style={{ background: "linear-gradient(150deg, #4f43d6 0%, #5b4bdd 45%, #7b42e5 100%)" }}
          >
            {/* Minimal, realistic depth — one soft top light, a grounding shadow, and
                fine grain for a premium matte surface. No shine, no clutter. */}
            <div aria-hidden className="pointer-events-none absolute inset-0">
              <div
                className="absolute -inset-x-10 -top-40 h-80"
                style={{ background: "radial-gradient(60% 80% at 32% 0%, rgba(255,255,255,0.20), transparent 70%)" }}
              />
              <div
                className="absolute inset-x-0 bottom-0 h-1/2"
                style={{ background: "linear-gradient(to top, rgba(18,10,54,0.35), transparent)" }}
              />
              <div
                className="absolute inset-0 opacity-[0.05] mix-blend-overlay"
                style={{ backgroundImage: "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.85' numOctaves='2' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E\")" }}
              />
            </div>

            <div className="relative z-10 flex flex-col gap-8 lg:flex-row lg:items-center lg:justify-between">
              <div className="max-w-2xl">
                <div className="mb-3 inline-block rounded-full bg-white/20 px-3 py-1 text-xs font-bold tracking-wide text-white">
                  {allAccessSoon ? "COMING SOON" : "EVERYTHING INCLUDED"}
                </div>
                <h3 className="text-2xl font-bold text-white">{ALL_ACCESS.name}</h3>
                <p className="mt-1 text-orange-100">{ALL_ACCESS.tagline}</p>
                {/* The 5 channels as visual chips — instantly scannable on a phone. */}
                <ChannelChips chips={chips} />
                {/* Exactly what the bundle adds — spelled out, not implied. */}
                <ul className="mt-6 grid grid-cols-1 gap-x-6 gap-y-2.5 sm:grid-cols-2">
                  {ALL_ACCESS.included.map((f) => (
                    <li key={f} className="flex items-start gap-2 text-sm leading-relaxed text-orange-50">
                      <CheckIcon tone="light" />
                      <span>{f}</span>
                    </li>
                  ))}
                </ul>
              </div>

              <div className="shrink-0 text-center lg:min-w-[220px]">
                {!allAccessSoon && derived.bundleSavePct > 0 && (
                  <div className="mb-2 inline-block rounded-full bg-white/15 px-3 py-1 text-xs font-semibold text-white">
                    Save {derived.bundleSavePct}% vs channels bought separately
                  </div>
                )}
                <div className="flex items-baseline justify-center gap-1">
                  <CountUp value={perMonth({ monthly: prices.allAccessMonthly, yearly: prices.allAccessYearly }, yearly)} className="text-5xl font-bold tracking-tight text-white" />
                  <span className="text-orange-200">/mo</span>
                </div>
                <p className="mt-1 text-sm text-orange-100">
                  {yearly
                    ? `billed annually · ₹${inr(prices.allAccessYearly * 12)}/yr`
                    : "billed monthly · auto-renews"}
                </p>
                {allAccessSoon ? (
                  <p className="mt-5 rounded-xl border border-dashed border-white/40 px-6 py-3.5 text-center text-sm font-medium text-orange-100">
                    Coming soon — every channel in one plan
                  </p>
                ) : (
                  <>
                    <a
                      href={allAccessHref}
                      className="mt-5 block rounded-xl bg-white px-8 py-3.5 text-center font-semibold text-orange-600 transition-all hover:bg-orange-50"
                    >
                      Try Free
                    </a>
                    <p className="mt-2 text-xs text-orange-200">No card needed · pay only to go live</p>
                  </>
                )}
              </div>
            </div>
          </div>
        </Reveal>

        {/* Modular channels — full "what you get" cards so a first-time buyer knows
            exactly what each price buys before paying. */}
        <Reveal>
          <p className="mb-6 text-center text-sm font-semibold uppercase tracking-wider text-slate-400">
            Or activate only the channels you need
          </p>
        </Reveal>

        <RevealGroup stagger={0.07} className="grid grid-cols-3 gap-6">
          {liveProducts.map((p) => (
            <RevealItem key={p.sku} className="h-full">
              <LiveCard p={p} price={prices.bySku[p.sku]} yearly={yearly} quarterly={billing === "quarterly"} />
            </RevealItem>
          ))}
        </RevealGroup>

        {/* Coming-soon channels — same honesty, clearly not purchasable yet. */}
        <RevealGroup stagger={0.07} className="mt-6 grid grid-cols-2 gap-6">
          {soonProducts.map((p) => (
            <RevealItem key={p.sku} className="h-full">
              <SoonCard p={p} />
            </RevealItem>
          ))}
        </RevealGroup>
      </Container>

      <Container>
        {/* Trust strip — only claims made elsewhere on the site (Hero/CTA/FAQ). */}
        <Reveal>
          <div className="mt-12 flex flex-wrap items-center justify-center gap-x-6 gap-y-2.5">
            {[
              "Free to build & test",
              "No card needed",
              "Pay only to go live",
              "Nothing charged automatically",
            ].map((t) => (
              <span key={t} className="inline-flex items-center gap-1.5 text-sm text-slate-500">
                <CheckIcon /> {t}
              </span>
            ))}
          </div>
          <p className="mt-6 text-center text-sm text-slate-500">
            Need a managed marketing service?{" "}
            <a href={SUPPORT_MAILTO} className="font-medium text-orange-600 hover:underline">
              Talk to us →
            </a>
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
