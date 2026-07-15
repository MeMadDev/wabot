"use client";

import { useEffect, useState } from "react";
import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";
import { BrandIcon } from "@/components/BrandIcons";
import { PRODUCTS, DEFAULT_PRICES, fetchLivePrices, type LivePrices } from "@/lib/products";

// The concise recap right after the live demo (v2.1): the visitor has just SEEN
// SmartSeller work, so this section only names the five channels it runs — small
// icon + name + one outcome line each, scannable in seconds on a phone. Sourced
// from the single product list (lib/products.ts) so the site, pricing, and CRM
// never disagree (TEAM R1). Live vs coming-soon comes from the SAME admin price
// book the Pricing section reads — so the badges can never contradict the prices.

function StatusPill({ live }: { live: boolean }) {
  return live ? (
    <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700">
      <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" /> Live now
    </span>
  ) : (
    <span className="inline-flex shrink-0 items-center rounded-full bg-orange-50 px-2.5 py-0.5 text-[11px] font-semibold text-orange-700">
      Coming soon
    </span>
  );
}

export default function Deliverables() {
  // Seed with the code defaults (SSR-correct, no flash), then swap in the live
  // admin status. "hidden" products drop out of the grid entirely.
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
  const visible = PRODUCTS.filter((p) => prices.statusBySku[p.sku] !== "hidden");

  // Softly brand-tinted band (bg-orange-50): between the demo's paper-warm and
  // DailyBrief's white so no two neighbouring bands share a colour.
  return (
    <section id="what-it-does" className="bg-orange-50 py-16 sm:py-20">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="What SmartSeller does for you"
            title={
              <>
                Everything a growing business needs.
                <br />
                <span className="text-gradient">Handled.</span>
              </>
            }
            sub={
              <>
                That was SmartSeller working. It runs five channels for you — Website, WhatsApp
                and Reviews live today; Instagram and Marketing next — 24/7, like a full team,
                without the cost.
              </>
            }
            className="mb-10 sm:mb-12"
          />
        </Reveal>

        <RevealGroup
          stagger={0.05}
          className="mx-auto grid max-w-4xl grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-3"
        >
          {visible.map((p) => {
            const live = prices.statusBySku[p.sku] === "live";
            return (
              <RevealItem key={p.sku} className="h-full">
                <div
                  className={`flex h-full flex-col rounded-xl border p-4 transition-colors sm:p-5 ${
                    live
                      ? "border-slate-200 bg-white hover:border-orange-200"
                      : "border-slate-200 bg-slate-50/60"
                  }`}
                >
                  <div className="mb-3 flex items-start justify-between gap-2">
                    <span className="grid h-9 w-9 shrink-0 place-items-center rounded-lg bg-slate-50">
                      <BrandIcon name={p.sku} className="h-5 w-5 sm:h-6 sm:w-6" />
                    </span>
                    <StatusPill live={live} />
                  </div>
                  <h3 className="text-sm font-bold text-slate-900 sm:text-base">{p.name}</h3>
                  <p className="mt-1 text-xs leading-snug text-slate-500 sm:text-sm">{p.outcome}</p>
                </div>
              </RevealItem>
            );
          })}

          {/* The unifying idea — one SmartSeller, one customer — fills the sixth cell. */}
          <RevealItem className="h-full">
            <div className="grain relative flex h-full flex-col justify-center overflow-hidden rounded-xl bg-ink p-4 text-white sm:p-5">
              <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
              <div className="relative">
                <h3 className="text-sm font-bold leading-snug sm:text-base">
                  One SmartSeller. One customer.
                </h3>
                <p className="mt-1 text-xs leading-snug text-slate-400 sm:text-sm">
                  Add a product once — it powers all five channels.
                </p>
                <p className="mt-2.5 inline-flex items-center gap-2 text-xs font-semibold text-[#23b486]">
                  <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" /> Everything connected
                </p>
              </div>
            </div>
          </RevealItem>
        </RevealGroup>

        <Reveal className="mt-8 text-center">
          <p className="text-sm font-medium text-slate-600 sm:text-base">
            And you&apos;re always in control — step in anytime, into any conversation.
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
