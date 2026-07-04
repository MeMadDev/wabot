"use client";

import { useEffect, useState } from "react";
import { SUPPORT_MAILTO } from "@/lib/config";
import {
  PRODUCTS,
  ALL_ACCESS,
  tryHref,
  fetchLivePrices,
  DEFAULT_PRICES,
  type LivePrices,
} from "@/lib/products";
import Reveal from "@/components/Reveal";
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

function CheckIcon({ tone = "emerald" }: { tone?: "emerald" | "light" }) {
  return (
    <svg
      className={`mt-0.5 h-4 w-4 shrink-0 ${tone === "light" ? "text-orange-200" : "text-emerald-500"}`}
      fill="currentColor"
      viewBox="0 0 20 20"
    >
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

export default function Pricing() {
  // Seed with the code defaults (so SSR / pre-fetch shows real numbers, never ₹0),
  // then swap in the live, admin-editable price book from the backend. CountUp rolls
  // each figure up from 0, and re-animates if the live value differs from the default.
  const [prices, setPrices] = useState<LivePrices>(DEFAULT_PRICES);

  useEffect(() => {
    let alive = true;
    fetchLivePrices().then((p) => {
      if (alive) setPrices(p);
    });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <section id="pricing" className="bg-white py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="Pricing"
            title="One SmartSeller. Pay for what you need."
            sub="Pick the channels you want SmartSeller to run and add more anytime. Try everything free; you pay only when you go live. Or take All-Access and unlock all five."
            className="mb-12"
          />
        </Reveal>

        {/* All-Access bundle — the headline offer */}
        <Reveal>
          <div
            className="relative mb-10 overflow-hidden rounded-3xl p-8 shadow-2xl shadow-[#5448d9]/30 sm:p-10"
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
              <div className="max-w-xl">
                <div className="mb-3 inline-block rounded-full bg-white/20 px-3 py-1 text-xs font-bold tracking-wide text-white">
                  BEST VALUE
                </div>
                <h3 className="text-2xl font-bold text-white">{ALL_ACCESS.name}</h3>
                <p className="mt-1 text-orange-100">{ALL_ACCESS.tagline}</p>
                {/* The 5 pillars as visual chips — clearer than a text checklist, and
                    much easier to scan on a phone. */}
                <div className="mt-5 flex flex-wrap gap-2">
                  {PRODUCTS.map((p) => (
                    <span key={p.sku} className="inline-flex items-center gap-1.5 rounded-xl bg-white px-3 py-1.5 text-sm font-medium text-slate-800 shadow-sm">
                      <BrandIcon name={p.sku} className="h-4 w-4" />
                      {SHORT[p.sku] ?? p.name}
                    </span>
                  ))}
                </div>
                <p className="mt-3 flex items-center gap-1.5 text-sm text-orange-100">
                  <CheckIcon tone="light" /> Everything unlocked · one simple renewal
                </p>
              </div>
              <div className="shrink-0 text-center">
                <div className="flex items-baseline justify-center gap-1">
                  <CountUp
                    value={prices.allAccessMonthly}
                    className="text-5xl font-bold tracking-tight text-white"
                  />
                  <span className="text-orange-200">/mo</span>
                </div>
                <p className="mt-1 text-sm text-orange-100">
                  or <CountUp value={prices.allAccessYearly} />/year
                </p>
                <a
                  href={tryHref(...PRODUCTS.filter((p) => p.status === "live").map((p) => p.sku))}
                  className="mt-5 block rounded-xl bg-white px-8 py-3.5 text-center font-semibold text-orange-600 transition-all hover:bg-orange-50"
                >
                  Try Free
                </a>
              </div>
            </div>
          </div>
        </Reveal>

        {/* Modular channels — activate only what you need */}
        <Reveal>
          <p className="mb-6 text-center text-sm font-semibold uppercase tracking-wider text-slate-400">
            Or activate only the channels you need
          </p>
        </Reveal>
        {/* Compact rows — the full feature breakdown lives in the section above, so
            here we keep it to icon · name · price · try. */}
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {PRODUCTS.map((p, i) => {
            const soon = p.status === "coming_soon";
            return (
              <Reveal key={p.sku} delay={i * 0.05}>
                <div className={`flex items-center gap-3.5 rounded-2xl border border-slate-200 bg-white p-4 transition-colors hover:border-slate-300 ${soon ? "opacity-70" : ""}`}>
                  <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-slate-50"><BrandIcon name={p.sku} className="h-6 w-6" /></span>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-baseline justify-between gap-2">
                      <h3 className="truncate text-sm font-bold text-slate-900">{p.name}</h3>
                      {soon ? (
                        <span className="shrink-0 rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-500">Soon</span>
                      ) : (
                        <span className="shrink-0 text-sm font-bold text-slate-900">
                          <CountUp value={prices.bySku[p.sku].monthly} />
                          <span className="text-xs font-medium text-slate-400">/mo</span>
                        </span>
                      )}
                    </div>
                    <p className="mt-0.5 truncate text-xs text-slate-500">{p.outcome}</p>
                    {!soon && (
                      <a href={tryHref(p.sku)} className="mt-0.5 inline-block text-xs font-semibold text-orange-600 hover:underline">
                        Try Free →
                      </a>
                    )}
                  </div>
                </div>
              </Reveal>
            );
          })}
        </div>

        <Reveal>
          <p className="mt-10 text-center text-sm text-slate-500">
            Free to try, no card needed. You pay only when you go live. Need a managed marketing
            service?{" "}
            <a href={SUPPORT_MAILTO} className="font-medium text-orange-600 hover:underline">
              Talk to us →
            </a>
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
