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
import { Container, SectionHeading } from "@/components/ui";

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
            title="Pay per product. Try everything free."
            sub="Each pillar is its own product. Build and test it free — pay only when you go live. Or get the All-Access bundle and unlock everything."
            className="mb-12"
          />
        </Reveal>

        {/* All-Access bundle — the headline offer */}
        <Reveal>
          <div
            className="relative mb-10 overflow-hidden rounded-3xl p-8 shadow-2xl shadow-[#5448d9]/40 sm:p-10"
            style={{ background: "linear-gradient(135deg, #5448d9 0%, #6a47e1 48%, #7b42e5 100%)" }}
          >
            {/* Animated, premium background — "all five pillars working together for you". */}
            <div aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden">
              {/* drifting aurora orbs */}
              <div className="animate-drift absolute -left-20 -top-24 h-72 w-72 rounded-full bg-violet-300/30 blur-3xl" />
              <div
                className="animate-drift absolute -bottom-28 right-4 h-80 w-80 rounded-full bg-indigo-300/25 blur-3xl"
                style={{ animationDelay: "-8s", animationDuration: "20s" }}
              />
              <div
                className="animate-float absolute right-1/3 top-2 h-44 w-44 rounded-full bg-fuchsia-400/20 blur-2xl"
                style={{ animationDelay: "-3s" }}
              />
              {/* fine dot grid for texture */}
              <div
                className="absolute inset-0 opacity-[0.12]"
                style={{ backgroundImage: "radial-gradient(circle, #fff 1px, transparent 1px)", backgroundSize: "22px 22px" }}
              />
              {/* the five pillars, faint + gently floating — they all come together here */}
              {[
                { e: "🌐", c: "left-[6%] top-[16%]", d: "0s" },
                { e: "💬", c: "left-[26%] top-[64%]", d: "-1.5s" },
                { e: "⭐", c: "left-[46%] top-[10%]", d: "-3s" },
                { e: "📸", c: "left-[63%] top-[58%]", d: "-1s" },
                { e: "📣", c: "left-[80%] top-[22%]", d: "-2.5s" },
              ].map((p) => (
                <span key={p.e} className={`animate-float absolute ${p.c} text-3xl opacity-[0.16] sm:text-4xl`} style={{ animationDelay: p.d }}>
                  {p.e}
                </span>
              ))}
              {/* top sheen + slow diagonal light sweep */}
              <div className="absolute inset-x-0 top-0 h-1/2 bg-gradient-to-b from-white/10 to-transparent" />
              <div className="animate-sheen absolute inset-y-0 -left-1/4 w-1/3 bg-gradient-to-r from-transparent via-white/15 to-transparent" />
            </div>

            <div className="relative z-10 flex flex-col gap-8 lg:flex-row lg:items-center lg:justify-between">
              <div className="max-w-xl">
                <div className="mb-3 inline-block rounded-full bg-white/20 px-3 py-1 text-xs font-bold tracking-wide text-white">
                  BEST VALUE
                </div>
                <h3 className="text-2xl font-bold text-white">{ALL_ACCESS.name}</h3>
                <p className="mt-1 text-orange-100">{ALL_ACCESS.tagline}</p>
                <ul className="mt-5 grid gap-2 sm:grid-cols-2">
                  {ALL_ACCESS.features.map((f) => (
                    <li key={f} className="flex items-start gap-2 text-sm text-white">
                      <CheckIcon tone="light" />
                      <span>{f}</span>
                    </li>
                  ))}
                </ul>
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

        {/* Per-product à la carte */}
        <Reveal>
          <p className="mb-6 text-center text-sm font-semibold uppercase tracking-wider text-slate-400">
            Or pick only the products you need — pay per product
          </p>
        </Reveal>
        <div className="grid grid-cols-1 items-start gap-6 sm:grid-cols-2 lg:grid-cols-3">
          {PRODUCTS.map((p, i) => {
            const soon = p.status === "coming_soon";
            return (
              <Reveal key={p.sku} delay={i * 0.08} className="h-full">
                <div
                  className={`relative flex h-full flex-col rounded-2xl border border-slate-200 bg-white p-7 ${
                    soon ? "opacity-80" : ""
                  }`}
                >
                  <div className="mb-4 flex items-center justify-between">
                    <span className="text-3xl" aria-hidden>{p.icon}</span>
                    {soon ? (
                      <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-semibold text-slate-500">
                        Coming soon
                      </span>
                    ) : (
                      <span className="text-sm font-semibold text-slate-500">
                        <CountUp value={prices.bySku[p.sku].monthly} />
                        <span className="text-slate-400">/mo</span>
                      </span>
                    )}
                  </div>
                  <h3 className="text-lg font-bold text-slate-900">{p.name}</h3>
                  <p className="mt-1 text-sm text-slate-500">{p.tagline}</p>

                  <ul className="mb-6 mt-5 flex-1 space-y-3">
                    {p.features.map((f) => (
                      <li key={f} className="flex items-start gap-3 text-sm">
                        <CheckIcon />
                        <span className="text-slate-700">{f}</span>
                      </li>
                    ))}
                  </ul>

                  {soon ? (
                    <span className="block rounded-xl border border-slate-200 py-3 text-center text-sm font-semibold text-slate-400">
                      Coming soon
                    </span>
                  ) : (
                    <a
                      href={tryHref(p.sku)}
                      className="block rounded-xl bg-slate-900 py-3 text-center font-semibold text-white transition-all hover:bg-slate-800"
                    >
                      Try Free
                    </a>
                  )}
                </div>
              </Reveal>
            );
          })}
        </div>

        <p className="mt-10 text-center text-sm text-slate-500">
          Free to try, no card needed — pay only when you go live. Need a managed marketing service?{" "}
          <a href={SUPPORT_MAILTO} className="font-medium text-orange-600 hover:underline">
            Talk to us →
          </a>
        </p>
      </Container>
    </section>
  );
}
