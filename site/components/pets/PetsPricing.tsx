"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { PETS_PRICING, petsLoginHref, petsSignupHref } from "@/lib/pets";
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

/** SmartSeller Pets — the lead card. No amount: the price isn't published yet. */
function PetsCard() {
  const P = PETS_PRICING.pets;
  return (
    <div className="relative mx-auto flex max-w-2xl flex-col rounded-[24px] border-2 border-pet-ink bg-pet-ink p-6 text-white sm:p-8">
      <span
        className="absolute -top-3 -right-3 flex h-11 w-11 rotate-6 items-center justify-center rounded-2xl border-4 border-white bg-pet-coral"
        aria-hidden="true"
      >
        <PawSticker className="h-5 w-5 text-white" />
      </span>
      <div className="flex flex-wrap items-center gap-2">
        <p className="font-pet-mono text-[11px] font-semibold text-white/70">{P.mono}</p>
        <span className="inline-block rounded-full bg-pet-gold px-2.5 py-0.5 font-pet-mono text-[10px] font-bold text-pet-ink uppercase">{P.badge}</span>
      </div>
      <h3 className="mt-2 font-pet-display text-2xl font-extrabold sm:text-3xl">{P.name}</h3>
      <p className="mt-2 text-base text-white/85">{P.line}</p>
      <ul className="mt-5 grid gap-2 sm:grid-cols-2">
        {P.bullets.map((b) => (
          <CheckRow key={b} text={b} dark />
        ))}
      </ul>
      <div className="mt-6">
        <a
          href={petsSignupHref()}
          className="flex min-h-[48px] w-full items-center justify-center rounded-full bg-pet-coral-deep text-sm font-bold text-white transition-colors hover:bg-pet-coral-dark focus:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-pet-ink sm:w-auto sm:px-8"
        >
          {P.cta}
        </a>
        <p className="mt-2 text-xs text-white/70">{P.ctaNote}</p>
      </div>
    </div>
  );
}

/** One WhatsApp-only term (live price book), kept quieter than the Pets card. */
function PlanCard({ term, money }: { term: Term; money: Money | null }) {
  const total = money ? termTotal(money, term.billing) : 0;
  const save = money ? saving(money, term.billing) : 0;
  const line = term.billing === "monthly" ? BILLED_MONTHLY_LINE : money ? paidOnceLine(total, term.billing) : "";

  return (
    <div className="flex h-full flex-col rounded-[20px] border-2 border-pet-line-soft bg-white p-5 text-pet-ink transition-all duration-200 focus-within:ring-2 focus-within:ring-pet-coral-deep">
      <div className="mb-2 empty:hidden md:min-h-[22px] md:empty:block">
        {term.badge && (
          <span className="inline-block rounded-full bg-pet-ink px-2.5 py-0.5 font-pet-mono text-[10px] font-bold text-white uppercase">{term.badge}</span>
        )}
      </div>
      <h4 className="font-pet-display text-lg font-extrabold">{term.name}</h4>
      <p className="font-pet-mono text-[11px] font-semibold text-pet-ink-muted">{term.mono}</p>

      <div className="mt-3 flex items-baseline gap-1">
        {money ? (
          <>
            <span className="font-pet-display text-3xl font-extrabold">{formatRupees(perMonth(money, term.billing))}</span>
            <span className="text-sm font-semibold text-pet-ink-muted">{PETS_PRICING.perMonth}</span>
          </>
        ) : (
          <span className="pet-shimmer motion-safe:animate-pet-shimmer inline-block h-9 w-32 rounded-xl" aria-hidden="true" />
        )}
      </div>
      <p className="mt-1 text-sm text-pet-ink-muted md:min-h-[40px]">
        {money ? line : <span className="pet-shimmer motion-safe:animate-pet-shimmer inline-block h-4 w-40 rounded" aria-hidden="true" />}
      </p>
      <div className="mt-2 empty:hidden md:min-h-[28px] md:empty:block">
        {money && save > 0 && (
          <span className="inline-block rounded-full bg-pet-green-soft px-2.5 py-1 text-xs font-bold text-pet-green-deep">
            {savingLabel(save, savingPct(money, term.billing))}
          </span>
        )}
      </div>

      <div className="mt-auto pt-5">
        <a
          href={petsSignupHref()}
          className="flex min-h-[48px] w-full items-center justify-center rounded-full border-2 border-pet-line-warm bg-pet-soft text-sm font-bold text-pet-ink transition-colors hover:border-pet-ink focus:outline-none focus-visible:ring-2 focus-visible:ring-pet-coral-deep focus-visible:ring-offset-2"
        >
          {PETS_PRICING.cta}
        </a>
        <p className="mt-2 text-center text-xs text-pet-ink-muted">{PETS_PRICING.ctaNote}</p>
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

        <PetsCard />
        <p className="mx-auto mt-5 max-w-2xl text-center text-sm text-pet-ink-muted">{PETS_PRICING.note}</p>

        <div className="mt-12 sm:mt-14">
          <div className="mx-auto mb-6 max-w-2xl text-center">
            <h3 className="font-pet-display text-xl font-extrabold text-pet-ink sm:text-2xl">{PETS_PRICING.waOnlyTitle}</h3>
            <p className="mt-1 text-sm text-pet-ink-muted">{PETS_PRICING.waOnlySub}</p>
          </div>
          {state.kind === "failed" ? (
            <div className="mx-auto max-w-md rounded-[24px] border-2 border-pet-line-soft bg-white p-6 text-center">
              <h3 className="font-pet-display text-xl font-extrabold text-pet-ink">{PETS_PRICING.failTitle}</h3>
              <p className="mt-2 text-sm text-pet-ink-muted">{PETS_PRICING.failBody}</p>
              <div className="mt-5 flex flex-col gap-2 sm:flex-row sm:justify-center">
                <a
                  href={petsSignupHref()}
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

          <div className="mt-6 rounded-[24px] border border-pet-line-soft bg-white p-5 sm:p-6">
            <h4 className="font-pet-display text-lg font-extrabold text-pet-ink">{PETS_PRICING.includesTitle}</h4>
            <ul className="mt-3 grid gap-2 md:grid-cols-2">
              {PETS_PRICING.includes.map((b) => (
                <CheckRow key={b} text={b} dark={false} />
              ))}
            </ul>
          </div>
        </div>

        <p className="mt-6 text-center text-xs text-pet-ink-muted">{PETS_PRICING.metaNote}</p>
        <p className="mt-1 text-center text-xs text-pet-ink-muted">
          {PETS_PRICING.loginLead}{" "}
          <a href={petsLoginHref()} className="inline-flex min-h-[44px] items-center px-1 font-bold text-pet-ink underline-offset-2 hover:underline">
            {PETS_PRICING.loginLabel}
          </a>
        </p>
      </div>
    </section>
  );
}
