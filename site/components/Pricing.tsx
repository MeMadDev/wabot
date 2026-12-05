"use client";

import { useEffect, useState } from "react";
import { SUPPORT_MAILTO } from "@/lib/config";
import {
  PRODUCTS,
  tryHref,
  fetchLivePrices,
  DEFAULT_PRICES,
  LAUNCH_FLAGSHIP,
  type LivePrices,
  type Billing,
  perMonth,
  saving,
  savingPct,
  termTotal,
} from "@/lib/products";
import Reveal, { RevealGroup, RevealItem } from "@/components/Reveal";
import CountUp from "@/components/CountUp";
import { BrandIcon } from "@/components/BrandIcons";
import { Container, SectionHeading } from "@/components/ui";

// Phase 1 pricing: ONE product (the launch flagship, WhatsApp AI) offered on three
// terms — 1 month, 3 months, 1 year — as three side-by-side plan cards. Every number
// comes from the live, admin-editable price book (fetchLivePrices); a term with no
// price is simply not shown. Other products return here when they go live.

function CheckIcon() {
  return (
    <svg className="mt-0.5 h-4 w-4 shrink-0 text-emerald-500" fill="currentColor" viewBox="0 0 20 20">
      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
    </svg>
  );
}

const rs = (n: number) => `₹${n.toLocaleString("en-IN")}`;

const TERMS: { b: Billing; name: string; months: string; badge?: string }[] = [
  { b: "monthly", name: "Monthly", months: "1 month" },
  { b: "quarterly", name: "3 Months", months: "3 months", badge: "Popular" },
  { b: "yearly", name: "Yearly", months: "12 months", badge: "Best value" },
];

export default function Pricing() {
  // Seed with code defaults (so SSR shows real numbers, never ₹0), then swap in the
  // live price book from the backend.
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

  const product = PRODUCTS.find((p) => p.sku === LAUNCH_FLAGSHIP)!;
  const money = prices.bySku[product.sku];
  const terms = TERMS.filter((t) => termTotal(money, t.b) > 0);
  const highlights = product.included.slice(0, 4);

  return (
    <section id="pricing" className="bg-white py-24">
      <Container>
        <Reveal>
          <SectionHeading
            eyebrow="Pricing"
            title="Simple pricing. Pick your plan."
            sub="One plan, three ways to pay. Build and test free — you pay only when you go live."
            className="mb-12"
          />
        </Reveal>

        <RevealGroup
          stagger={0.07}
          className={`mx-auto grid max-w-5xl grid-cols-1 gap-6 ${terms.length === 3 ? "md:grid-cols-3" : terms.length === 2 ? "md:grid-cols-2" : ""}`}
        >
          {terms.map((t) => {
            const featured = t.b === "yearly";
            const pm = perMonth(money, t.b);
            const total = termTotal(money, t.b);
            const save = saving(money, t.b);
            const pct = savingPct(money, t.b);
            return (
              <RevealItem key={t.b} className="h-full">
                <div
                  className={`relative flex h-full flex-col rounded-2xl p-6 transition-all duration-300 hover:-translate-y-1 sm:p-7 ${
                    featured
                      ? "border-2 border-orange-500 bg-white shadow-[0_30px_60px_-30px_rgba(234,88,12,0.35)]"
                      : "border border-slate-200 bg-white hover:border-orange-200 hover:shadow-[0_30px_60px_-30px_rgba(15,23,42,0.25)]"
                  }`}
                >
                  {t.badge && (
                    <span
                      className={`absolute -top-3 left-1/2 -translate-x-1/2 whitespace-nowrap rounded-full px-3 py-1 text-xs font-bold ${
                        featured ? "bg-orange-500 text-white" : "bg-slate-900 text-white"
                      }`}
                    >
                      {t.badge}
                    </span>
                  )}

                  <div className="flex items-center gap-3">
                    <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-slate-50">
                      <BrandIcon name={product.sku} className="h-5 w-5" />
                    </span>
                    <div>
                      <h3 className="text-lg font-bold text-slate-900">{t.name}</h3>
                      <p className="text-xs text-slate-500">{product.name} · {t.months}</p>
                    </div>
                  </div>

                  <div className="mt-6 flex items-baseline gap-1.5">
                    <CountUp value={pm} className="text-4xl font-bold tracking-tight text-slate-900" />
                    <span className="text-sm font-medium text-slate-400">/month</span>
                  </div>
                  <p className="mt-1 min-h-5 text-sm text-slate-500">
                    {t.b === "monthly" ? "Billed every month · auto-renews" : `${rs(total)} paid once for ${t.months}`}
                  </p>
                  <p className="mt-2 min-h-6">
                    {save > 0 && (
                      <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-bold text-emerald-700">
                        Save {rs(save)} ({pct}%)
                      </span>
                    )}
                  </p>

                  <ul className="mt-5 space-y-2.5">
                    {highlights.map((f) => (
                      <li key={f} className="flex items-start gap-2.5 text-sm leading-relaxed text-slate-600">
                        <CheckIcon />
                        <span>{f}</span>
                      </li>
                    ))}
                  </ul>

                  <div className="mt-auto pt-7">
                    <a
                      href={tryHref(product.sku)}
                      className={featured ? "btn-primary w-full" : "block w-full rounded-xl border border-slate-300 px-6 py-3 text-center font-semibold text-slate-800 transition-all hover:border-orange-400 hover:text-orange-600"}
                    >
                      Try Free
                    </a>
                    <p className="mt-2 text-center text-xs text-slate-400">Pay only when you go live</p>
                  </div>
                </div>
              </RevealItem>
            );
          })}
        </RevealGroup>

        {/* Everything every plan includes — spelled out once, not repeated per card. */}
        <Reveal>
          <div className="mx-auto mt-12 max-w-5xl rounded-2xl border border-slate-200 bg-slate-50/60 p-6 sm:p-8">
            <p className="text-xs font-semibold uppercase tracking-wider text-slate-400">Every plan includes</p>
            <ul className="mt-4 grid grid-cols-1 gap-x-8 gap-y-2.5 sm:grid-cols-2">
              {product.included.map((f) => (
                <li key={f} className="flex items-start gap-2.5 text-sm leading-relaxed text-slate-600">
                  <CheckIcon />
                  <span>{f}</span>
                </li>
              ))}
            </ul>
          </div>
        </Reveal>

        {/* Trust strip — only claims made elsewhere on the site (Hero/CTA/FAQ). */}
        <Reveal>
          <div className="mt-10 flex flex-wrap items-center justify-center gap-x-6 gap-y-2.5">
            {["Free to build & test", "No card needed", "Pay only to go live"].map((t) => (
              <span key={t} className="inline-flex items-center gap-1.5 text-sm text-slate-500">
                <CheckIcon /> {t}
              </span>
            ))}
          </div>
          <p className="mt-6 text-center text-sm text-slate-500">
            Questions about plans?{" "}
            <a href={SUPPORT_MAILTO} className="-my-3 inline-block py-3 font-medium text-orange-600 hover:underline">
              Talk to us →
            </a>
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
