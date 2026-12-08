"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { LOGIN_URL } from "@/lib/config";
import { PETS_PRICING } from "@/lib/pets";
import {
  BILLED_MONTHLY_LINE,
  fetchPlanRows,
  formatRupees,
  moneyFromRow,
  paidOnceLine,
  perMonth,
  saving,
  savingLabel,
  savingPct,
  termTotal,
  tryHref,
  type Money,
} from "@/lib/products";
import { PawSticker } from "./BrandMark";
import { Icon } from "./Icons";

// Prices come ONLY from the live price book (the `whatsapp` SKU — what a pet shop
// buys today). No code fallback: while loading we show shimmer slots, and if the
// book can't be read (error, no row, all terms 0, or >8 s) we point to the app.

const TIMEOUT_MS = 8000;

type State = { kind: "loading" } | { kind: "ready"; money: Money } | { kind: "failed" };
type Term = (typeof PETS_PRICING.terms)[number];

function CheckRow({ text, dark }: { text: string; dark: boolean }) {
  return (
    <li className="flex items-start gap-2 text-sm">
      <Icon name="check" className={`mt-0.5 h-4 w-4 shrink-0 ${dark ? "text-pet-mint" : "text-pet-green-deep"}`} />
      <span className={dark ? "text-white/90" : "text-pet-ink"}>{text}</span>
    </li>
  );
}

function PlanCard({ term, money }: { term: Term; money: Money | null }) {
  const dark = term.billing === "yearly";
  const total = money ? termTotal(money, term.billing) : 0;
  const save = money ? saving(money, term.billing) : 0;
  const line = term.billing === "monthly" ? BILLED_MONTHLY_LINE : money ? paidOnceLine(total, term.billing) : "";

  return (
    <div
      className={`group relative flex h-full flex-col rounded-[24px] border-2 p-5 transition-all duration-200 focus-within:ring-2 focus-within:ring-pet-coral-deep motion-safe:hover:-translate-y-1 hover:pet-shadow-float sm:p-6 ${
        dark ? "border-pet-ink bg-pet-ink text-white" : "border-pet-line-soft bg-white text-pet-ink"
      }`}
    >
      {dark && (
        <span
          className="absolute -top-3 -right-3 flex h-11 w-11 rotate-6 items-center justify-center rounded-2xl border-4 border-white bg-pet-coral"
          aria-hidden="true"
        >
          <PawSticker className="h-5 w-5 text-white" />
        </span>
      )}
      <div className="mb-2 empty:hidden md:min-h-[26px] md:empty:block">
        {term.badge && (
          <span
            className={`inline-block rounded-full px-2.5 py-0.5 font-pet-mono text-[10px] font-bold uppercase ${
              dark ? "bg-pet-gold text-pet-ink" : "bg-pet-ink text-white"
            }`}
          >
            {term.badge}
          </span>
        )}
      </div>
      <h3 className="font-pet-display text-xl font-extrabold">{term.name}</h3>
      <p className={`font-pet-mono text-[11px] font-semibold ${dark ? "text-white/70" : "text-pet-ink-muted"}`}>{term.mono}</p>

      <div className="mt-4 flex items-baseline gap-1">
        {money ? (
          <>
            <span className="font-pet-display text-4xl font-extrabold md:text-4xl lg:text-[44px]">
              {formatRupees(perMonth(money, term.billing))}
            </span>
            <span className={`text-sm font-semibold ${dark ? "text-white/70" : "text-pet-ink-muted"}`}>{PETS_PRICING.perMonth}</span>
          </>
        ) : (
          <span className="pet-shimmer motion-safe:animate-pet-shimmer inline-block h-10 w-36 rounded-xl" aria-hidden="true" />
        )}
      </div>
      <p className={`mt-1 text-sm md:min-h-[40px] ${dark ? "text-white/80" : "text-pet-ink-muted"}`}>
        {money ? line : <span className="pet-shimmer motion-safe:animate-pet-shimmer inline-block h-4 w-44 rounded" aria-hidden="true" />}
      </p>
      <div className="mt-2 empty:hidden md:min-h-[28px] md:empty:block">
        {money && save > 0 && (
          <span className="inline-block rounded-full bg-pet-green-soft px-2.5 py-1 text-xs font-bold text-pet-green-deep">
            {savingLabel(save, savingPct(money, term.billing))}
          </span>
        )}
      </div>

      <ul className="mt-4 space-y-2 md:hidden lg:block">
        {PETS_PRICING.bullets.map((b) => (
          <CheckRow key={b} text={b} dark={dark} />
        ))}
      </ul>

      <div className="mt-auto pt-6">
        <a
          href={tryHref("whatsapp")}
          className={`flex min-h-[48px] w-full items-center justify-center rounded-full text-sm font-bold transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep focus-visible:ring-offset-2 ${
            dark
              ? "bg-pet-coral-deep text-white hover:bg-pet-coral-dark"
              : "border-2 border-pet-line-warm bg-pet-soft text-pet-ink hover:border-pet-ink"
          }`}
        >
          {PETS_PRICING.cta}
        </a>
        <p className={`mt-2 text-center text-xs ${dark ? "text-white/70" : "text-pet-ink-muted"}`}>{PETS_PRICING.ctaNote}</p>
      </div>
    </div>
  );
}

export default function PetsPricing() {
  const [state, setState] = useState<State>({ kind: "loading" });
  const attempt = useRef(0);

  const load = useCallback((fresh: boolean) => {
    const id = ++attempt.current;
    setState({ kind: "loading" });
    const timer = window.setTimeout(() => {
      setState((s) => (s.kind === "loading" && attempt.current === id ? { kind: "failed" } : s));
    }, TIMEOUT_MS);
    fetchPlanRows({ fresh })
      .then((rows) => {
        const row = rows.find((r) => r.sku === "whatsapp");
        const money = row ? moneyFromRow(row) : null;
        const usable = money && PETS_PRICING.terms.some((t) => termTotal(money, t.billing) > 0);
        if (attempt.current !== id) return;
        // A late success still swaps in quietly after the timeout.
        setState(usable ? { kind: "ready", money } : { kind: "failed" });
      })
      .catch(() => {
        if (attempt.current === id) setState({ kind: "failed" });
      })
      .finally(() => window.clearTimeout(timer));
  }, []);

  useEffect(() => {
    load(false);
  }, [load]);

  const money = state.kind === "ready" ? state.money : null;
  const terms = money ? PETS_PRICING.terms.filter((t) => termTotal(money, t.billing) > 0) : PETS_PRICING.terms;
  const cols = terms.length === 3 ? "md:grid-cols-3" : terms.length === 2 ? "md:grid-cols-2" : "";

  return (
    <section id="pricing" className="bg-pet-soft py-14 sm:py-20" aria-labelledby="pets-pricing-title">
      <div className="mx-auto max-w-5xl px-4 sm:px-6 lg:px-8">
        <div className="mx-auto mb-10 max-w-2xl text-center">
          <p className="font-pet-mono text-xs font-bold tracking-[0.14em] text-pet-coral-deep">{PETS_PRICING.eyebrow}</p>
          <h2 id="pets-pricing-title" className="mt-2 text-3xl leading-tight font-extrabold text-pet-ink sm:text-4xl">
            {PETS_PRICING.title}
          </h2>
          <p className="mt-3 text-sm text-pet-ink-muted sm:text-base">{PETS_PRICING.sub}</p>
        </div>

        {state.kind === "failed" ? (
          <div className="mx-auto max-w-md rounded-[24px] border-2 border-pet-line-soft bg-white p-6 text-center">
            <h3 className="font-pet-display text-xl font-extrabold text-pet-ink">{PETS_PRICING.failTitle}</h3>
            <p className="mt-2 text-sm text-pet-ink-muted">{PETS_PRICING.failBody}</p>
            <div className="mt-5 flex flex-col gap-2 sm:flex-row sm:justify-center">
              <a
                href={tryHref("whatsapp")}
                className="inline-flex min-h-[48px] items-center justify-center rounded-full bg-pet-coral-deep px-6 text-sm font-bold text-white hover:bg-pet-coral-dark"
              >
                {PETS_PRICING.cta}
              </a>
              <button
                type="button"
                onClick={() => load(true)}
                className="inline-flex min-h-[48px] cursor-pointer items-center justify-center rounded-full border-2 border-pet-line-warm bg-pet-soft px-6 text-sm font-bold text-pet-ink hover:border-pet-ink"
              >
                {PETS_PRICING.retry}
              </button>
            </div>
          </div>
        ) : (
          <div
            className={`mx-auto grid grid-cols-1 gap-5 lg:gap-6 ${cols}`}
            aria-busy={state.kind === "loading"}
            aria-label={state.kind === "loading" ? PETS_PRICING.loadingLabel : undefined}
          >
            {terms.map((t) => (
              <PlanCard key={t.billing} term={t} money={money} />
            ))}
          </div>
        )}

        <div className="mt-10 rounded-[24px] border border-pet-line-soft bg-white p-5 sm:p-6">
          <h3 className="font-pet-display text-lg font-extrabold text-pet-ink">{PETS_PRICING.includesTitle}</h3>
          <ul className="mt-3 grid gap-2 md:grid-cols-2">
            {PETS_PRICING.includes.map((b) => (
              <CheckRow key={b} text={b} dark={false} />
            ))}
          </ul>
        </div>

        <p className="mt-6 text-center text-xs text-pet-ink-muted">{PETS_PRICING.metaNote}</p>
        <p className="mt-1 text-center text-xs text-pet-ink-muted">
          {PETS_PRICING.loginLead}{" "}
          <a href={LOGIN_URL} className="inline-flex min-h-[44px] items-center px-1 font-bold text-pet-ink underline-offset-2 hover:underline">
            {PETS_PRICING.loginLabel}
          </a>
        </p>
      </div>
    </section>
  );
}
