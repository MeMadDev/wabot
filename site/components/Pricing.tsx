"use client";

import { useEffect, useMemo, useState } from "react";
import { SUPPORT_MAILTO } from "@/lib/config";
import {
  PRODUCTS,
  ALL_ACCESS,
  tryHref,
  fetchLivePrices,
  DEFAULT_PRICES,
  type LivePrices,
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

type Billing = "monthly" | "yearly";

function CheckIcon({ tone = "emerald" }: { tone?: "emerald" | "light" | "muted" }) {
  const color =
    tone === "light" ? "text-orange-200" : tone === "muted" ? "text-slate-400" : "text-emerald-500";
  return (
    <svg className={`mt-0.5 h-4 w-4 shrink-0 ${color}`} fill="currentColor" viewBox="0 0 20 20">
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

/** % saved by paying yearly instead of 12× monthly (0 when there's no real saving). */
function yearlySavePct(monthly: number, yearly: number): number {
  if (monthly <= 0 || yearly <= 0 || yearly >= monthly * 12) return 0;
  return Math.round((1 - yearly / (monthly * 12)) * 100);
}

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

  const liveProducts = PRODUCTS.filter((p) => p.status === "live");
  const soonProducts = PRODUCTS.filter((p) => p.status === "coming_soon");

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
              {(["monthly", "yearly"] as const).map((b) => (
                <button
                  key={b}
                  role="tab"
                  aria-selected={billing === b}
                  onClick={() => setBilling(b)}
                  className={`min-h-[44px] rounded-full px-5 text-sm font-semibold transition-all ${
                    billing === b ? "bg-white text-slate-900 shadow-sm" : "text-slate-500 hover:text-slate-700"
                  }`}
                >
                  {b === "monthly" ? "Monthly" : "Yearly"}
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
                  BEST VALUE
                </div>
                <h3 className="text-2xl font-bold text-white">{ALL_ACCESS.name}</h3>
                <p className="mt-1 text-orange-100">{ALL_ACCESS.tagline}</p>
                {/* The 5 channels as visual chips — instantly scannable on a phone. */}
                <div className="mt-5 flex flex-wrap gap-2">
                  {PRODUCTS.map((p) => (
                    <span key={p.sku} className="inline-flex items-center gap-1.5 rounded-xl bg-white px-3 py-1.5 text-sm font-medium text-slate-800 shadow-sm">
                      <BrandIcon name={p.sku} className="h-4 w-4" />
                      {SHORT[p.sku] ?? p.name}
                      {p.status === "coming_soon" && (
                        <span className="rounded-full bg-orange-100 px-1.5 py-px text-[9px] font-bold uppercase tracking-wide text-orange-600">
                          Soon
                        </span>
                      )}
                    </span>
                  ))}
                </div>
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
                {derived.bundleSavePct > 0 && (
                  <div className="mb-2 inline-block rounded-full bg-white/15 px-3 py-1 text-xs font-semibold text-white">
                    Save {derived.bundleSavePct}% vs channels bought separately
                  </div>
                )}
                <div className="flex items-baseline justify-center gap-1">
                  <CountUp value={derived.bundle} className="text-5xl font-bold tracking-tight text-white" />
                  <span className="text-orange-200">{yearly ? "/yr" : "/mo"}</span>
                </div>
                <p className="mt-1 text-sm text-orange-100">
                  {yearly ? (
                    <>
                      ≈ ₹{Math.round(prices.allAccessYearly / 12).toLocaleString("en-IN")}/mo, billed yearly
                    </>
                  ) : (
                    <>
                      or <CountUp value={prices.allAccessYearly} />/year
                    </>
                  )}
                </p>
                <a
                  href={allAccessHref}
                  className="mt-5 block rounded-xl bg-white px-8 py-3.5 text-center font-semibold text-orange-600 transition-all hover:bg-orange-50"
                >
                  Try Free
                </a>
                <p className="mt-2 text-xs text-orange-200">No card needed · pay only to go live</p>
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

        <RevealGroup stagger={0.07} className="grid grid-cols-1 gap-6 md:grid-cols-2 lg:grid-cols-3">
          {liveProducts.map((p) => {
            const price = prices.bySku[p.sku];
            const savePct = yearlySavePct(price.monthly, price.yearly);
            return (
              <RevealItem key={p.sku} className="h-full">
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
                  <p className="mt-0.5 text-sm text-slate-500">{p.outcome}</p>

                  <div className="mt-4 flex items-baseline gap-1.5">
                    <CountUp
                      value={yearly ? price.yearly : price.monthly}
                      className="text-3xl font-bold tracking-tight text-slate-900"
                    />
                    <span className="text-sm font-medium text-slate-400">{yearly ? "/yr" : "/mo"}</span>
                    {yearly && savePct > 0 && (
                      <span className="ml-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-700">
                        save {savePct}%
                      </span>
                    )}
                  </div>

                  <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-slate-400">
                    What you get
                  </p>
                  <ul className="mt-3 space-y-2.5">
                    {p.included.map((f) => (
                      <li key={f} className="flex items-start gap-2.5 text-sm leading-relaxed text-slate-600">
                        <CheckIcon />
                        <span>{f}</span>
                      </li>
                    ))}
                  </ul>

                  <a href={tryHref(p.sku)} className="btn-primary mt-6 w-full">
                    Try Free
                  </a>
                  <p className="mt-2 text-center text-xs text-slate-400">
                    Free to build & test · pay only to go live
                  </p>
                </div>
              </RevealItem>
            );
          })}
        </RevealGroup>

        {/* Coming-soon channels — same honesty, clearly not purchasable yet. */}
        <RevealGroup stagger={0.07} className="mt-6 grid grid-cols-1 gap-6 md:grid-cols-2">
          {soonProducts.map((p) => (
            <RevealItem key={p.sku} className="h-full">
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
                <p className="mt-0.5 text-sm text-slate-500">{p.outcome}</p>

                <p className="mt-5 text-xs font-semibold uppercase tracking-wider text-slate-400">
                  What&apos;s coming
                </p>
                <ul className="mt-3 space-y-2.5">
                  {p.included.map((f) => (
                    <li key={f} className="flex items-start gap-2.5 text-sm leading-relaxed text-slate-500">
                      <CheckIcon tone="muted" />
                      <span>{f}</span>
                    </li>
                  ))}
                </ul>

                <p className="mt-6 rounded-xl border border-dashed border-slate-300 px-4 py-3 text-center text-xs font-medium text-slate-500">
                  Included in All-Access the moment it launches
                </p>
              </div>
            </RevealItem>
          ))}
        </RevealGroup>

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
