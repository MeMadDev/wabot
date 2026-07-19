"use client";

import Link from "next/link";
import Alert from "@/components/Alert";
import type { Recommendation, RecLane } from "@/lib/api";

// One recommended action, in two shapes that share ALL logic (§8 hierarchy contract):
//   • "hero"  — the one decisive card (chip + big title + rationale + CTA/panel)
//   • "row"   — a quiet, flat compact line (urgency dot + title + compact CTA/✕)
// Both expand the SAME send-flow panel inline (replacing the action row). The panel is
// lane-agnostic here — it renders purely off `state.phase`; the parent (DailyBrief) picks
// the idle CTA + handlers by lane. The campaign lane runs the Brain campaign loop:
//   campaign: idle → drafting → template_drafted (SmartSeller wrote it → open in builder)
//   inbox:    idle → opening → navigate (handled by the parent's router.push)
//   none:     idle → (parent acknowledges + removes; no panel)

// ── Urgency tier → rank + colour mapping (spec §4) ─────────────────────────────
// The tier is the ONLY colour signal; buttons stay --brand regardless. Live-green
// (--emerald) is reserved for the proof strip + send-success, never a tier.
export type Urgency = "do_now" | "today" | "this_week";
export const TIER: Record<Urgency, {
  label: string;
  rank: number;
  chipBg: string;
  chipText: string;
  accent: string; // hero left accent bar; "" = none (calm)
  dot: string; // secondary-row urgency dot
}> = {
  do_now:    { label: "Do now",    rank: 0, chipBg: "var(--warn-soft)",  chipText: "var(--warn)",       accent: "var(--warn)",  dot: "var(--warn)" },
  today:     { label: "Today",     rank: 1, chipBg: "var(--brand-soft)", chipText: "var(--brand)",      accent: "var(--brand)", dot: "var(--brand)" },
  this_week: { label: "This week", rank: 2, chipBg: "var(--bg-hover)",   chipText: "var(--text-muted)", accent: "",             dot: "var(--text-muted)" },
};
// tierOf tolerates an unexpected/absent urgency (falls back to the calm "today" tier).
export function tierOf(u: string | undefined): (typeof TIER)[Urgency] {
  return TIER[u as Urgency] ?? TIER.today;
}

// SendState is the per-recommendation send-flow state, owned by DailyBrief and rendered
// here. Absent = idle (show the CTA). Every terminal state has a real next step (§0: no
// dead buttons). Fields are populated per phase (see the union of shapes each phase uses).
export type SendPhase =
  | "opening"          // inbox: sendRecommendation in flight, then router.push
  | "drafting"         // campaign: draftTemplateFromRec in flight (one LLM call)
  | "template_drafted";// campaign: SmartSeller wrote the message → review it in the builder
export type SendState = {
  phase: SendPhase;
  count: number;         // audience_count (N)
  sample: string[];      // audience NAME sample (≤5; may be shorter than count)
  optedIn?: number;      // opted_in_count (M)
  campaignId?: string;   // the segment-wired draft campaign
  templateId?: string;   // the drafted template
  builderUrl?: string;   // "/broadcasts/templates?open=<template_id>"
  segmentTitle?: string; // the smart-audience segment's owner-facing title
  mode?: "template_drafted" | "ready";
  err?: string;          // inline error (draft/inbox-open failure) → retry
};

const CHIP = "inline-flex px-2 py-0.5 rounded-md text-[11px] font-bold uppercase tracking-wide";

const noun = (n: number) => (n === 1 ? "customer" : "customers");

// Primary / secondary button classes — brand owns its hover via a CSS class (brief-btn-*),
// so :hover fires (an inline base colour would beat a class :hover).
const BTN_PRIMARY = "brief-btn-brand min-h-[44px] w-full rounded-lg px-4 py-2.5 text-sm font-semibold text-white sm:w-auto";
const BTN_GHOST = "brief-btn-ghost min-h-[44px] w-full rounded-lg px-4 text-sm font-semibold sm:w-auto";

// SendPanel — the shared inline panel (identical in hero & row). Switches purely on phase.
function SendPanel({
  state, onCollapse, onRetry,
}: {
  state: SendState;
  onCollapse: () => void;
  onRetry: () => void;
}) {
  const wrap = "mt-3 space-y-2 rounded-lg p-3";
  const wrapStyle = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" } as const;
  const muted = { color: "var(--text-muted)" } as const;

  // ── inbox: opening / campaign: drafting (in-flight, with a retriable error) ──
  if (state.phase === "opening" || state.phase === "drafting") {
    if (state.err) {
      return (
        <div className={wrap} style={wrapStyle}>
          <Alert variant="error" size="sm">{state.err}</Alert>
          <button onClick={onRetry} className={BTN_PRIMARY}>Try again</button>
        </div>
      );
    }
    return (
      <p className="mt-3 text-xs" style={muted}>
        {state.phase === "opening" ? "Opening the conversation…" : "SmartSeller is writing your message…"}
      </p>
    );
  }

  // ── campaign: template_drafted — SmartSeller wrote it, owner reviews it in the builder ──
  const n = state.count;
  const seg = (state.segmentTitle ?? "").toLowerCase();
  const eg = state.sample.length
    ? `For e.g. ${state.sample.slice(0, 3).join(", ")}${state.sample.length > 3 || n > state.sample.length ? "…" : ""}`
    : "";
  const ready = state.mode === "ready";
  return (
    <div className={wrap} style={wrapStyle}>
      <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
        SmartSeller wrote a WhatsApp message for your {n}{seg ? ` ${seg}` : ""} {noun(n)}
      </p>
      {eg && <p className="text-xs" style={muted}>{eg}</p>}
      <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
        {ready ? "It's ready — review it and send when you like." : "Review it and make it yours."}
      </p>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <Link href={state.builderUrl || "/broadcasts/templates"} className={`${BTN_PRIMARY} inline-flex items-center justify-center text-center`}>
          Open in builder →
        </Link>
        {ready && (
          <Link href="/broadcasts/campaigns" className="min-h-[44px] px-2 text-sm font-semibold hover:underline sm:px-0" style={{ color: "var(--text-secondary)", display: "inline-flex", alignItems: "center" }}>
            View in Broadcasts →
          </Link>
        )}
        <button onClick={onCollapse} className={BTN_GHOST}>Not now</button>
      </div>
    </div>
  );
}

export default function BriefAction({
  rec, variant, lane, state, ctaLabel, onCta, onDismiss, onCollapse,
}: {
  rec: Recommendation;
  variant: "hero" | "row";
  lane: RecLane;           // lane-resolved by the parent — "billing" = the calm CTA-only cross-sell
  state?: SendState;
  ctaLabel: string;        // idle primary label — lane-resolved by the parent (Draft it for me / Go reply → / …)
  onCta: () => void;       // idle primary handler — lane-resolved by the parent (also the panel retry)
  onDismiss: () => void;   // idle secondary
  onCollapse: () => void;  // template_drafted "Not now" (the draft persists)
}) {
  const t = tierOf(rec.urgency);
  // Cross-sell (billing) is a whisper: the CTA is the calmest affordance (outlined ghost in
  // the hero, muted text in a row), never the loud brand-filled primary. No send panel.
  const billing = lane === "billing";
  const panel = state ? (
    <SendPanel state={state} onCollapse={onCollapse} onRetry={onCta} />
  ) : null;

  // ── HERO — the one raised, bordered, accented card (§7) ──────────────────────
  if (variant === "hero") {
    return (
      <div
        className="rounded-xl p-4"
        style={{
          backgroundColor: "var(--bg-hover)",
          border: "1px solid var(--border)",
          // borderLeft key is set AFTER border so it wins on the left side (accent bar).
          ...(t.accent ? { borderLeft: `4px solid ${t.accent}` } : {}),
          ...(rec.urgency === "do_now" ? { boxShadow: "0 8px 24px -14px rgba(245,158,11,0.35)" } : {}),
        }}
      >
        <span className={CHIP} style={{ backgroundColor: t.chipBg, color: t.chipText }}>{t.label}</span>
        <h3 className="mt-2 text-lg font-bold tracking-tight line-clamp-2 sm:text-xl" style={{ color: "var(--text-primary)" }}>{rec.title}</h3>
        {rec.rationale && <p className="mt-1 text-sm line-clamp-3" style={{ color: "var(--text-secondary)" }}>{rec.rationale}</p>}
        {panel ?? (
          <div className="mt-3 flex flex-col gap-2 sm:flex-row sm:items-center">
            <button
              onClick={onCta}
              className={billing ? BTN_GHOST : BTN_PRIMARY}
              style={billing ? { border: "1px solid var(--border)" } : undefined}
            >
              {ctaLabel}
            </button>
            <button onClick={onDismiss} className={BTN_GHOST}>Dismiss</button>
          </div>
        )}
      </div>
    );
  }

  // ── ROW — a quiet, flat compact line (§8). No fill; the hero stays dominant. ──
  return (
    <div className="rounded-xl px-3 py-2.5">
      <div className="flex min-h-11 items-center gap-3">
        <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: t.dot }} aria-hidden />
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{rec.title}</p>
          {rec.rationale && <p className="truncate text-xs" style={{ color: "var(--text-muted)" }}>{rec.rationale}</p>}
        </div>
        {!state && (
          <>
            <button onClick={onCta} className="min-h-11 shrink-0 px-1 text-[11px] font-semibold transition-opacity hover:opacity-80" style={{ color: billing ? "var(--text-secondary)" : "var(--brand)" }}>
              {ctaLabel}
            </button>
            <button onClick={onDismiss} aria-label="Dismiss" className="grid h-11 w-11 shrink-0 place-items-center text-base leading-none" style={{ color: "var(--text-muted)" }}>
              ✕
            </button>
          </>
        )}
      </div>
      {panel}
    </div>
  );
}
