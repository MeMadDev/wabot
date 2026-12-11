"use client";

import { useState } from "react";
import Link from "next/link";
import StatusBadge, { GRANTED_STATE, INCLUDED_STATE, PLAN_STATE } from "@/components/StatusBadge";
import type { Product } from "@/lib/products";
import { dateIST } from "@/lib/pets/format";

// One plan card on /billing (site Pricing anatomy, CRM entitlement states) and the
// "What you get" checklist it shares with the All-Access cards.

/** The "save N%" pill (tokens, both themes). */
export const SAVE_PILL = { backgroundColor: "var(--success-soft)", color: "var(--success)" } as const;

type Tone = "default" | "light" | "muted";

export function CheckIcon({ tone = "default" }: { tone?: Tone }) {
  const stroke = tone === "light" ? "rgba(255,255,255,0.85)" : tone === "muted" ? "var(--text-muted)" : "var(--success)";
  return (
    <svg className="mt-0.5 h-4 w-4 shrink-0" fill="none" viewBox="0 0 24 24" style={{ stroke }} strokeWidth={2.5}>
      <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
    </svg>
  );
}

// ── "What you get" checklist (shared card internals, mirrors site Pricing) ─────
// On the mobile stack long lists collapse to the first 3 rows behind "See everything
// included" so cards stay compact in a vertical flow; nothing is removed — every fact
// stays one tap away. Desktop always shows the full list.
const COLLAPSED_COUNT = 3;

export function IncludedList({ items, tone = "default", collapsible = false }: { items: readonly string[]; tone?: Tone; collapsible?: boolean }) {
  const [open, setOpen] = useState(false);
  // Only collapse when it hides ≥2 rows: a "+1 more" button is worse than the row.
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

// ── Per-product card — site Pricing anatomy, CRM entitlement states ────────────
export type Cfg = { ok: boolean; text: string; href?: string; cta?: string } | null;

export default function ProductCard({
  p,
  note,
  includedBy,
  termPicker,
  soon,
  state,
  priceText,
  per,
  sub,
  savePct,
  endDate,
  billed,
  granted = false,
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
  /** A vertical's line under the plan name (e.g. what it doesn't include there). */
  note?: string;
  /** SmartSeller Pets covers this plan: the line to show ("Included in your free trial
   *  until 25 Dec 2026" / "Included in SmartSeller Pets"); `trial` keeps buying it possible. */
  includedBy?: { text: string; trial: boolean };
  /** Billing-term picker shown inside the card (pet mode: it only changes this card). */
  termPicker?: React.ReactNode;
  soon: boolean;
  state: string;
  priceText: string;
  per: string;
  sub: string;
  savePct: number;
  endDate?: string;
  billed?: string;
  /** Given free by an admin: no price, no renewal, nothing to cancel. */
  granted?: boolean;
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
  // Covered by SmartSeller Pets and not bought on its own.
  const covered = !!includedBy && state !== "active" && state !== "past_due";
  const badge = covered ? INCLUDED_STATE : granted ? GRANTED_STATE : (PLAN_STATE[state] ?? PLAN_STATE.none);
  // Nothing to price: covered by Pets (outside a trial) or given free by an admin.
  const hidePrice = (covered && !includedBy?.trial) || granted;
  return (
    <div
      className="flex h-full flex-col rounded-2xl p-5 transition-all duration-300 sm:p-6 lg:hover:-translate-y-1"
      style={{
        backgroundColor: soon ? "var(--bg-card-alt)" : "var(--bg-card)",
        border: `1px solid ${state === "active" ? "var(--success-border)" : "var(--border)"}`,
      }}
    >
      <div className="flex items-start justify-between gap-3">
        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl text-2xl" style={{ backgroundColor: "var(--bg-app)" }} aria-hidden>
          {p.icon}
        </span>
        {soon ? (
          <span className="shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>
            Coming soon
          </span>
        ) : (
          <StatusBadge tone={badge.tone}>{badge.label}</StatusBadge>
        )}
      </div>

      <h3 className="mt-4 text-lg font-bold" style={{ color: soon ? "var(--text-secondary)" : "var(--text-primary)" }}>
        {p.name}
      </h3>
      {note && (
        <p className="mt-0.5 text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>
          {note}
        </p>
      )}
      {/* min-h keeps every card's price row on the same baseline across the set. */}
      <p className="mt-0.5 min-h-10 text-sm" style={{ color: "var(--text-muted)" }}>
        {p.tagline}
      </p>
      {termPicker && !soon && !hidePrice && <div className="mt-3">{termPicker}</div>}

      {!soon && !hidePrice && (
        <>
          <div className="mt-3 flex items-baseline gap-1.5">
            <span className="text-3xl font-bold tracking-tight" style={{ color: "var(--text-primary)" }}>
              {priceText}
            </span>
            <span className="text-sm font-medium" style={{ color: "var(--text-muted)" }}>
              /{per}
            </span>
            {savePct > 0 && (
              <span className="ml-1 rounded-full px-2 py-0.5 text-[11px] font-bold" style={SAVE_PILL}>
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
      {granted && (
        <p className="mt-4 text-xs" style={{ color: "var(--text-muted)" }}>
          Given free by SmartSeller · no end date · nothing to pay
        </p>
      )}
      {!granted && (state === "active" || state === "past_due") && endDate && (
        <p className="mt-4 text-xs" style={{ color: "var(--text-muted)" }}>
          {cancelScheduled ? "Access until " : state === "past_due" ? "⚠ Renewal was due " : "Active until "}
          <strong style={{ color: "var(--text-secondary)" }}>{dateIST(endDate)}</strong>
          {cancelScheduled ? " · won't renew" : ` · billed ${billed || "monthly"}`}
        </p>
      )}

      {/* Config status for a live product (the next step to actually use it) */}
      {cfg && (
        <div
          className="mt-3 flex items-center gap-2 rounded-lg px-3 py-2 text-xs"
          style={{ backgroundColor: cfg.ok ? "var(--success-soft)" : "var(--warn-soft)", color: cfg.ok ? "var(--success)" : "var(--warn)" }}
        >
          <span>{cfg.ok ? "✓" : "⚠"}</span>
          <span className="flex-1">{cfg.text}</span>
          {cfg.href && (
            <Link href={cfg.href} className="shrink-0 font-semibold underline">
              {cfg.cta ?? "Set up"}
            </Link>
          )}
        </div>
      )}

      {covered && (
        <p
          className="mt-4 rounded-lg px-3 py-2 text-xs font-semibold"
          style={{ backgroundColor: "var(--success-soft)", color: "var(--success)" }}
        >
          {includedBy?.text}
        </p>
      )}

      {/* CTA — the SAME action per state as before (Try free / Go live / Renew / Live) */}
      <div className="pt-5">
        {covered && !includedBy?.trial ? null : covered ? (
          <>
            <button
              onClick={onGoLive}
              disabled={busy}
              className="min-h-11 w-full rounded-xl py-3 text-sm font-semibold transition-all hover:bg-(--bg-hover) disabled:opacity-60"
              style={{ color: "var(--text-primary)", border: "1px solid var(--border)" }}
            >
              {busy ? "…" : `Buy ${p.name}`}
            </button>
            <p className="mt-2 text-center text-xs" style={{ color: "var(--text-muted)" }}>
              You don&apos;t need this during your free trial.
            </p>
          </>
        ) : soon ? (
          <p className="rounded-xl border border-dashed px-4 py-3 text-center text-xs font-medium" style={{ borderColor: "var(--border)", color: "var(--text-muted)" }}>
            Included in All-Access the moment it launches
          </p>
        ) : state === "active" ? (
          <>
            <div className="w-full rounded-xl py-3 text-center text-sm font-semibold" style={{ color: "var(--success)", backgroundColor: "var(--success-soft)" }}>
              Plan active ✓
            </div>
            {canCancel && !cancelScheduled && !granted && (
              <button
                onClick={onCancel}
                disabled={busy}
                className="mt-1 min-h-11 w-full text-center text-xs underline transition-opacity hover:opacity-80 disabled:opacity-50"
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
            <p className="mt-2 text-center text-xs" style={{ color: "var(--warn)" }}>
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
