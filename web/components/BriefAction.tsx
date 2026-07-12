"use client";

import Link from "next/link";
import type { Recommendation, RecLane } from "@/lib/api";

// One recommended action, in two shapes that share ALL logic (§8 hierarchy contract):
//   • "hero"  — the one decisive card (chip + big title + rationale + CTA/panel)
//   • "row"   — a quiet, flat compact line (urgency dot + title + compact CTA/✕)
// Both expand the SAME send-flow panel inline (replacing the action row). The panel is
// lane-agnostic here — it renders purely off `state.phase`; the parent (DailyBrief) picks
// the idle CTA + handlers by lane. S3 wires the REAL send flow (BRAIN_V2_S3 spec):
//   campaign: idle → building → review → preparing → ready-to-send → sending → sent
//             (or review → preparing → template_needed handoff)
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
  | "building"        // campaign: draftRecommendation in flight
  | "review"          // campaign: draft ready — editable message + audience, Continue to send
  | "preparing"       // campaign: sendRecommendation in flight (tag audience, build draft)
  | "ready"           // campaign: campaign built / already linked — review who + Send now
  | "template_needed" // campaign: needs an approved template first (handoff, no dead button)
  | "sending"         // campaign: sendCampaign in flight
  | "sent"            // campaign: ✓ on its way (persists until the next brief regen)
  | "opening";        // inbox: sendRecommendation in flight, then router.push
export type SendState = {
  phase: SendPhase;
  message: string;      // draft (editable in review) / bound message (read-only after)
  count: number;        // audience_count (N)
  sample: string[];     // audience NAME sample (≤5; may be shorter than count)
  campaignId?: string;  // ready / sending
  optedIn?: number;     // ready / sending / sent (M)
  connected?: boolean;  // ready: a WhatsApp number is linked
  alreadyLinked?: boolean;
  err?: string;         // inline error (send failure / inbox-open failure) → retry
};

const CHIP = "inline-flex px-2 py-0.5 rounded-md text-[11px] font-bold uppercase tracking-wide";
const LABEL = "text-[11px] font-semibold uppercase tracking-wide";

// suggestTemplateName turns a rec title into a WhatsApp-legal template name (lowercase +
// underscores) so the Templates builder opens with a sensible name pre-filled.
function suggestTemplateName(rec: Recommendation): string {
  const base = (rec.title || "brain message")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .slice(0, 40);
  return base || "brain_message";
}

const noun = (n: number) => (n === 1 ? "customer" : "customers");
function names(sample: string[], count: number): string {
  if (sample.length === 0) return "";
  return ` (${sample.slice(0, 3).join(", ")}${count > sample.length ? "…" : ""})`;
}

// Primary / secondary button classes — brand + wa-green own their hover via CSS classes
// (brief-btn-*), so :hover fires (an inline base colour would beat a class :hover).
const BTN_PRIMARY = "brief-btn-brand min-h-[44px] w-full rounded-lg px-4 py-2.5 text-sm font-semibold text-white sm:w-auto";
const BTN_WA = "brief-btn-wa min-h-[44px] w-full rounded-lg px-4 py-2.5 text-sm font-semibold text-white sm:w-auto";
const BTN_GHOST = "brief-btn-ghost min-h-[44px] w-full rounded-lg px-4 text-sm font-semibold sm:w-auto";

// SendPanel — the shared inline panel (identical in hero & row). Switches purely on phase.
function SendPanel({
  rec, state, botId, onContinue, onSendNow, onDismiss, onCollapse, onMessageChange, onRetryOpen,
}: {
  rec: Recommendation;
  state: SendState;
  botId: string;
  onContinue: () => void;
  onSendNow: () => void;
  onDismiss: () => void;
  onCollapse: () => void;
  onMessageChange: (message: string) => void;
  onRetryOpen: () => void;
}) {
  const wrap = "mt-3 space-y-2 rounded-lg p-3";
  const wrapStyle = { backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" } as const;
  const muted = { color: "var(--text-muted)" } as const;

  // ── inbox: opening ──────────────────────────────────────────────────────────
  if (state.phase === "opening") {
    if (state.err) {
      return (
        <div className={wrap} style={wrapStyle}>
          <p className="text-xs" style={{ color: "var(--warn)" }}>{state.err}</p>
          <button onClick={onRetryOpen} className={BTN_PRIMARY}>Try again</button>
        </div>
      );
    }
    return <p className="mt-3 text-xs" style={muted}>Opening the conversation…</p>;
  }

  // ── campaign: building / preparing / sending (in-flight lines) ───────────────
  if (state.phase === "building") {
    return <p className="mt-3 text-xs" style={muted}>Writing your message and choosing who to send it to…</p>;
  }
  if (state.phase === "preparing") {
    return <p className="mt-3 text-xs" style={muted}>Getting your campaign ready…</p>;
  }
  if (state.phase === "sending") {
    return <p className="mt-3 text-xs" style={muted}>Sending to {state.optedIn ?? 0} {noun(state.optedIn ?? 0)}…</p>;
  }

  // ── campaign: sent (persists until the next brief regen) ────────────────────
  if (state.phase === "sent") {
    const m = state.optedIn ?? 0;
    return (
      <div className={wrap} style={wrapStyle}>
        <p className="text-sm font-semibold" style={{ color: "var(--emerald)" }}>✓ On its way to {m} {noun(m)}.</p>
        <Link href="/marketing/campaigns" className="inline-block text-xs font-semibold hover:underline" style={{ color: "var(--emerald)" }}>
          Track delivery in Marketing →
        </Link>
      </div>
    );
  }

  // ── campaign: review (editable draft + audience → Continue to send) ─────────
  if (state.phase === "review") {
    return (
      <div className={wrap} style={wrapStyle}>
        <p className={LABEL} style={muted}>Ready to review · {state.count} {noun(state.count)}{names(state.sample, state.count)}</p>
        <textarea
          value={state.message}
          onChange={(e) => onMessageChange(e.target.value)}
          rows={3}
          className="w-full rounded-lg px-3 py-2 text-sm"
          style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
        />
        <p className="text-[10px]" style={muted}>{"{name}"} is replaced with each customer&apos;s name.</p>
        <p className="text-xs" style={{ color: "var(--text-secondary)" }}>We&apos;ll message the {state.count} {noun(state.count)} this applies to.</p>
        {state.err && <p className="text-xs" style={{ color: "var(--warn)" }}>{state.err}</p>}
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <button onClick={onContinue} disabled={!state.message.trim()} className={`${BTN_PRIMARY} disabled:opacity-50`}>
            {state.err ? "Try again" : "Continue to send →"}
          </button>
          <button onClick={onDismiss} className={BTN_GHOST}>Dismiss</button>
        </div>
        <p className="text-[10px]" style={muted}>You&apos;ll see exactly who gets it before anything sends.</p>
      </div>
    );
  }

  // ── campaign: template_needed (one-time approval handoff, no dead button) ────
  if (state.phase === "template_needed") {
    const prefill = encodeURIComponent(state.message);
    const suggest = encodeURIComponent(suggestTemplateName(rec));
    return (
      <div className={wrap} style={wrapStyle}>
        <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>One quick step first.</p>
        <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
          We&apos;ve written your message. WhatsApp requires it to be saved as an approved template before it can be
          sent — a one-time review. After that, SmartSeller reuses it instantly.
        </p>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Link href={`/marketing/templates?prefill=${prefill}&suggest_name=${suggest}`} className={`${BTN_PRIMARY} inline-flex items-center justify-center text-center`}>
            Save the message as a template →
          </Link>
          <button onClick={onCollapse} className={BTN_GHOST}>Not now</button>
        </div>
      </div>
    );
  }

  // ── campaign: ready-to-send (the true opted-in count + the final Send) ──────
  const m = state.optedIn ?? 0;
  const n = state.count;
  const connected = state.connected !== false;
  return (
    <div className={wrap} style={wrapStyle}>
      <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Ready to send.</p>
      {m > 0 ? (
        <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
          {m} of {n} {noun(n)} have opted in to messages.
          {m < n && " The rest haven't opted in, so SmartSeller won't message them."}
        </p>
      ) : (
        <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
          None of these customers have opted in yet — there&apos;s no one to send to.
        </p>
      )}
      {state.message && (
        <p className="whitespace-pre-wrap rounded-lg px-3 py-2 text-sm" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" }}>
          {state.message}
        </p>
      )}
      {state.err && <p className="text-xs" style={{ color: "var(--warn)" }}>{state.err}</p>}

      {m === 0 ? (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Link href="/marketing/contacts" className={`${BTN_PRIMARY} inline-flex items-center justify-center text-center`}>Manage contacts →</Link>
          <button onClick={onCollapse} className={BTN_GHOST}>Not now</button>
        </div>
      ) : !connected ? (
        <>
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <Link href={botId ? `/bots/${botId}/settings` : "/setup"} className={`${BTN_PRIMARY} inline-flex items-center justify-center text-center`}>
              Connect WhatsApp to send →
            </Link>
            <button onClick={onCollapse} className={BTN_GHOST}>Not now</button>
          </div>
          <p className="text-[10px]" style={muted}>Your message and audience are saved — connect a number to send.</p>
        </>
      ) : (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <button onClick={onSendNow} className={BTN_WA}>{state.err ? "Try again" : "Send now"}</button>
          <Link href="/marketing/campaigns" className="min-h-[44px] px-2 text-sm font-semibold hover:underline sm:px-0" style={{ color: "var(--text-secondary)", display: "inline-flex", alignItems: "center" }}>
            View in Marketing →
          </Link>
          <button onClick={onCollapse} className={BTN_GHOST}>Not now</button>
        </div>
      )}
    </div>
  );
}

export default function BriefAction({
  rec, variant, lane, state, botId, ctaLabel, onCta, onContinue, onSendNow, onDismiss, onCollapse, onMessageChange,
}: {
  rec: Recommendation;
  variant: "hero" | "row";
  lane: RecLane;           // lane-resolved by the parent — "billing" = the calm CTA-only cross-sell
  state?: SendState;
  botId: string;
  ctaLabel: string;        // idle primary label — lane-resolved by the parent (Prepare / Go reply → / …)
  onCta: () => void;       // idle primary handler — lane-resolved by the parent
  onContinue: () => void;  // review → preparing (sendRecommendation)
  onSendNow: () => void;   // ready → sending (sendCampaign)
  onDismiss: () => void;   // idle secondary + review "Dismiss"
  onCollapse: () => void;  // ready / template_needed "Not now" (draft persists)
  onMessageChange: (message: string) => void;
}) {
  const t = tierOf(rec.urgency);
  // Cross-sell (billing) is a whisper: the CTA is the calmest affordance (outlined ghost in
  // the hero, muted text in a row), never the loud brand-filled primary. No send panel.
  const billing = lane === "billing";
  const panel = state ? (
    <SendPanel
      rec={rec}
      state={state}
      botId={botId}
      onContinue={onContinue}
      onSendNow={onSendNow}
      onDismiss={onDismiss}
      onCollapse={onCollapse}
      onMessageChange={onMessageChange}
      onRetryOpen={onCta}
    />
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
