"use client";

import { useEffect, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { api, formatINR, primaryBot, recLane, type Brief, type IntelAgent, type Recommendation } from "@/lib/api";
import Alert from "./Alert";
import BriefAction, { type SendState, tierOf, TIER, type Urgency } from "./BriefAction";

// The Brain's "reply to waiting customers" recommendation: the dashboard draws the same
// fact as its own row, so the brief drops it while that row shows.
const REPLY_WAITING_CAPABILITY = "reply_enquiry";

// ── selectBrief — pure, unit-testable ranking (spec §9) ────────────────────────
// Rank by urgency tier, then by impact (stable tie-break). Splits the sorted list
// into hero / two secondary / overflow, and flags the "healthy" all-`this_week` case.
const RANK: Record<Urgency, number> = { do_now: 0, today: 1, this_week: 2 };
export function selectBrief(recs: Recommendation[]) {
  const rankOf = (u: Recommendation["urgency"]) => RANK[u] ?? 1; // unknown urgency ⇒ "today"
  const sorted = [...recs].sort(
    (a, b) => rankOf(a.urgency) - rankOf(b.urgency) || b.impact_score - a.impact_score,
  );
  const healthy = sorted.length > 0 && sorted.every((r) => r.urgency === "this_week");
  return { hero: sorted[0] ?? null, secondary: sorted.slice(1, 3), more: sorted.slice(3), healthy };
}

// chainSteps builds the ThinkingChain labels from the REAL agent roster (§6): enabled
// agents in position order, wrapped by read → ground → write. Falls back to the five
// seed specialists (incl. Customer Care, previously missing) when the roster is empty.
const FALLBACK_AGENTS = ["Customer Care", "Retention Specialist", "Sales Specialist", "Insights Analyst", "Marketing Strategist"];
function chainSteps(agents: IntelAgent[] | null): string[] {
  const roster = (agents ?? []).filter((a) => a.enabled).sort((a, b) => a.position - b.position).map((a) => a.name);
  const names = roster.length > 0 ? roster : FALLBACK_AGENTS;
  return ["Reading your business data", ...names.map((n) => `${n} analysing`), "Grounding & ranking", "Writing your brief"];
}

// ThinkingChain animates the multi-agent analysis flowing step-by-step while the engine
// runs server-side (a single API call, so the 850ms-paced steps are illustrative). Only
// the label source changed (§6) — the ✓/ping/number dot styling is preserved.
function ThinkingChain({ steps }: { steps: string[] }) {
  const [step, setStep] = useState(0);
  useEffect(() => {
    const t = setInterval(() => setStep((s) => Math.min(s + 1, steps.length - 1)), 850);
    return () => clearInterval(t);
  }, [steps.length]);
  return (
    <div className="space-y-2">
      {steps.map((label, i) => {
        const done = i < step, active = i === step;
        return (
          <div key={label} className="flex items-center gap-3 transition-opacity duration-300" style={{ opacity: i <= step ? 1 : 0.35 }}>
            <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[10px]"
              style={{ backgroundColor: done ? "var(--brand)" : active ? "var(--brand-soft)" : "var(--bg-hover)", color: done ? "#fff" : "var(--brand)" }}>
              {done ? "✓" : active ? <span className="inline-block h-2 w-2 animate-ping rounded-full" style={{ backgroundColor: "var(--brand)" }} /> : i + 1}
            </span>
            <span className="text-sm" style={{ color: active ? "var(--text-primary)" : "var(--text-muted)", fontWeight: active ? 600 : 400 }}>{label}</span>
          </div>
        );
      })}
    </div>
  );
}

// MoreBlock — the "Show N more" overflow (§5.3). Grouping lives ONLY here: the expanded
// remainder is grouped under small tier headers (dot + label), never at the top.
const GROUP_ORDER: Urgency[] = ["do_now", "today", "this_week"];
function MoreBlock({
  overflow, open, onToggle, renderAction,
}: {
  overflow: Recommendation[];
  open: boolean;
  onToggle: () => void;
  renderAction: (r: Recommendation, variant: "hero" | "row") => ReactNode;
}) {
  if (overflow.length === 0) return null;
  const groups = GROUP_ORDER
    .map((u) => ({ u, items: overflow.filter((r) => (TIER[r.urgency as Urgency] ? r.urgency : "today") === u) }))
    .filter((g) => g.items.length > 0);
  return (
    <div>
      <button onClick={onToggle} className="min-h-11 w-full text-xs font-semibold" style={{ color: "var(--text-muted)" }}>
        {open ? "Show less" : `Show ${overflow.length} more`}
      </button>
      {open && (
        <div className="mt-2 space-y-3">
          {groups.map((g) => (
            <div key={g.u} className="space-y-2">
              <div className="flex items-center gap-2">
                <span className="h-2 w-2 rounded-full" style={{ backgroundColor: tierOf(g.u).dot }} aria-hidden />
                <span className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>{tierOf(g.u).label}</span>
              </div>
              <div className="space-y-2">{g.items.map((r) => renderAction(r, "row"))}</div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

// DailyBrief renders the Brain's output: a synthesized morning summary + the ranked,
// approve-first recommended actions (one decisive hero, two quiet rows, the rest folded
// away). It degrades silently when the engine is off.
// reassure: the dashboard has loaded today's numbers and nothing is waiting, so the brief
// may say "on top of things" / "all caught up". quietHero: the dashboard already shows the
// customers-waiting row with the screen's one filled button, so the Brain's own reply
// recommendation is dropped (no duplicate) and the hero renders as a quiet row.
export default function DailyBrief({ reassure = false, quietHero = false }: { reassure?: boolean; quietHero?: boolean } = {}) {
  const router = useRouter();
  const [brief, setBrief] = useState<Brief | null>(null);
  const [agents, setAgents] = useState<IntelAgent[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [slowLoad, setSlowLoad] = useState(false); // initial load still pending >1.5s → thinking
  const [refreshing, setRefreshing] = useState(false);
  // send: per-recommendation send-flow state (keyed by rec.id); absent = idle CTA.
  const [send, setSend] = useState<Record<string, SendState>>({});
  const [botId, setBotId] = useState(""); // first non-disabled bot — connect link + inbox fallback
  const [showMore, setShowMore] = useState(false);
  // The owner's growth goal (workspaces.growth_goals) steers every recommendation. It
  // is owner/admin-set data that can go stale (e.g. a business type changed), so it is
  // shown here with an inline editor rather than silently reset.
  const [goalDraft, setGoalDraft] = useState<string | null>(null); // non-null = editing
  const [goalSaved, setGoalSaved] = useState<string | null>(null); // last saved value this session
  const [goalBusy, setGoalBusy] = useState(false);
  const [goalErr, setGoalErr] = useState<string | null>(null);

  // patch/clear one rec's send-flow state.
  const setState = (id: string, s: SendState | null) =>
    setSend((m) => { if (!s) { const n = { ...m }; delete n[id]; return n; } return { ...m, [id]: s }; });

  useEffect(() => {
    const slow = setTimeout(() => setSlowLoad(true), 1500);
    api.getBrief().then(setBrief).catch(() => setBrief({ enabled: false })).finally(() => {
      setLoading(false);
      clearTimeout(slow);
    });
    // Roster for the ThinkingChain labels (§6); on failure chainSteps uses the seed names.
    api.getIntelAgents().then(setAgents).catch(() => setAgents([]));
    // Resolve the workspace's first active bot once — the "Connect WhatsApp to send" link
    // target + the inbox-lane fallback when /send returns an empty bot_id.
    api.listBots().then((bs) => setBotId(primaryBot(bs)?.id ?? "")).catch(() => {});
    return () => clearTimeout(slow);
  }, []);

  async function saveGoal() {
    if (goalDraft === null) return;
    setGoalBusy(true);
    setGoalErr(null);
    try {
      await api.updateIntelGoals(goalDraft.trim());
      setGoalSaved(goalDraft.trim());
      setGoalDraft(null);
    } catch (e) {
      setGoalErr((e as Error).message);
    } finally {
      setGoalBusy(false);
    }
  }

  async function refresh() {
    setRefreshing(true);
    setShowMore(false);
    setSend({}); // a fresh brief = fresh recs; drop any stale in-panel send state
    try {
      setBrief(await api.refreshBrief());
    } catch { /* keep the old brief */ } finally {
      setRefreshing(false);
    }
  }

  // ── Send-flow handlers ──────────────────────────────────────────────────────
  // Campaign lane (Brain campaign loop): "Draft it for me" → draftTemplateFromRec. ONE LLM
  // call writes a WhatsApp message, saves it as a template, and wires a segment-audience
  // draft campaign — then hands off to the builder for the one-time WhatsApp approval.
  async function draftTemplate(r: Recommendation) {
    setState(r.id, { phase: "drafting", count: 0, sample: [] });
    try {
      const res = await api.draftTemplateFromRec(r.id);
      setState(r.id, {
        phase: "template_drafted",
        count: res.audience_count,
        sample: res.audience_sample ?? [],
        optedIn: res.opted_in_count,
        campaignId: res.campaign_id,
        templateId: res.template_id,
        builderUrl: res.builder_url,
        segmentTitle: res.segment?.title ?? "",
        mode: res.mode,
      });
    } catch (e) {
      // 402 rides the global paywall event (fired in req()); other errors → inline Alert + retry.
      setState(r.id, { phase: "drafting", count: 0, sample: [], err: (e as Error).message });
    }
  }

  // Inbox lane: one decisive navigate. sendRecommendation marks executed + returns where
  // to go + the drafted reply, which rides as a starting reply/quick-reply (never sent).
  async function openInbox(r: Recommendation) {
    setState(r.id, { phase: "opening", count: 0, sample: [] });
    try {
      const res = await api.sendRecommendation(r.id);
      if (res.lane !== "inbox") { setState(r.id, null); return; }
      const q = res.message ? encodeURIComponent(res.message) : "";
      if (res.nav === "reviews_feedback") {
        router.push(`/reviews/feedback${q ? `?draft=${q}` : ""}`);
        return;
      }
      let bid = res.bot_id || botId;
      if (!bid) {
        try { const bs = await api.listBots(); bid = primaryBot(bs)?.id ?? ""; } catch { /* ignore */ }
      }
      if (bid && res.nav === "teach_bot") router.push(`/bots/${bid}/teach`);
      else if (bid) router.push(`/bots/${bid}/chats?needs=1${q ? `&reply=${q}` : ""}`);
      else setState(r.id, { phase: "opening", count: 0, sample: [], err: "Connect a WhatsApp number first to reply here." });
    } catch (e) {
      setState(r.id, { phase: "opening", count: 0, sample: [], err: (e as Error).message });
    }
  }

  // Billing lane (S5 cross-sell): the simplest lane — mark executed, then navigate to
  // /billing. It targets the owner, so there's no audience/draft/campaign, and it can't 402.
  async function openBilling(r: Recommendation) {
    try {
      const res = await api.sendRecommendation(r.id);
      if (res.lane === "billing") { router.push(res.url); return; }
    } catch { /* already executed/dismissed (409) or network — still take them to billing */ }
    // Fallback URL from the capability id (crosssell_<sku>) so the CTA never dead-ends.
    router.push(`/billing?product=${r.capability_id.replace(/^crosssell_/, "")}`);
  }

  // None lane (restock_alert): informational — acknowledge (marks executed) + drop it.
  async function acknowledge(r: Recommendation) {
    setBrief((b) => (b ? { ...b, recommendations: (b.recommendations ?? []).filter((x) => x.id !== r.id) } : b));
    try { await api.sendRecommendation(r.id); } catch { /* best-effort */ }
  }

  // Dismiss: optimistic remove + persist the dismissed status.
  async function dismiss(r: Recommendation) {
    setBrief((b) => (b ? { ...b, recommendations: (b.recommendations ?? []).filter((x) => x.id !== r.id) } : b));
    try { await api.updateRecommendation(r.id, "dismissed"); } catch { /* best-effort */ }
  }

  // One approve-first action, hero or row — both share BriefAction (no duplication). The
  // idle CTA + primary handler are resolved by lane here; BriefAction renders off state.phase.
  const renderAction = (r: Recommendation, variant: "hero" | "row"): ReactNode => {
    const lane = recLane(r.capability_id);
    const ctaLabel =
      lane === "inbox"
        ? r.capability_id === "address_complaint" ? "Make it right →"
        : r.capability_id === "teach_bot_answer" ? "Teach your bot →"
        : "Go reply →"
      : lane === "none" ? "Mark done"
      : lane === "billing" ? "See how it helps →"
      : "Draft it for me";
    const onCta =
      lane === "inbox" ? () => openInbox(r)
      : lane === "none" ? () => acknowledge(r)
      : lane === "billing" ? () => openBilling(r)
      : () => draftTemplate(r);
    return (
      <BriefAction
        key={r.id}
        rec={r}
        variant={variant}
        lane={lane}
        state={send[r.id]}
        ctaLabel={ctaLabel}
        onCta={onCta}
        onDismiss={() => dismiss(r)}
        onCollapse={() => setState(r.id, null)}
      />
    );
  };

  // Silent-degrade once we know the engine is off (never flash null before we know).
  if (!loading && (!brief || brief.enabled === false)) return null;

  const recs = (brief?.recommendations ?? []).filter((r) => !(quietHero && r.capability_id === REPLY_WAITING_CAPABILITY));
  const { hero, secondary, more, healthy } = selectBrief(recs);
  const thinking = refreshing || (loading && slowLoad); // >1.5s stale-regen reads "team working"
  const showSkeleton = loading && !slowLoad;
  const proof = brief?.proof;
  const goal = goalSaved ?? brief?.snapshot?.growth_goals?.trim() ?? "";
  const heroVariant = quietHero ? "row" : "hero";

  return (
    <div className="rounded-2xl p-4 space-y-4 sm:p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      {/* (1) Header — keep */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="grid h-6 w-6 place-items-center rounded-lg text-xs" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>✨</span>
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>SmartSeller recommends</h2>
        </div>
        <button onClick={refresh} disabled={refreshing || loading} className="min-h-[44px] px-2 text-xs font-semibold disabled:opacity-50 sm:min-h-0 sm:px-0" style={{ color: "var(--text-muted)" }}>
          {refreshing ? "Analysing…" : "↻ Refresh"}
        </button>
      </div>

      {/* Growth goal — what the recommendations aim at; editable in place. */}
      {!showSkeleton && (
        goalDraft !== null ? (
          <div className="space-y-2">
            <label htmlFor="brief-goal" className="text-xs font-semibold" style={{ color: "var(--text-muted)" }}>Your growth goal</label>
            <input
              id="brief-goal"
              value={goalDraft}
              maxLength={200}
              onChange={(e) => setGoalDraft(e.target.value)}
              placeholder="e.g. Fill more rooms on weekdays"
              className="w-full rounded-lg px-3 py-2 text-sm"
              style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
            />
            {goalErr && <p className="text-xs" style={{ color: "var(--danger)" }}>{goalErr}</p>}
            <div className="flex gap-3 text-xs font-semibold">
              <button onClick={saveGoal} disabled={goalBusy} className="min-h-[44px] sm:min-h-0 disabled:opacity-50" style={{ color: "var(--brand)" }}>
                {goalBusy ? "Saving…" : "Save goal"}
              </button>
              <button onClick={() => { setGoalDraft(null); setGoalErr(null); }} className="min-h-[44px] sm:min-h-0" style={{ color: "var(--text-muted)" }}>Cancel</button>
            </div>
          </div>
        ) : (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            {goal ? <>Goal: <span style={{ color: "var(--text-secondary)" }}>{goal}</span> · </> : "No growth goal set · "}
            <button onClick={() => setGoalDraft(goal)} className="inline-flex min-h-11 items-center font-semibold underline sm:min-h-0" style={{ color: "var(--brand)" }}>
              {goal ? "Edit goal" : "Set a goal"}
            </button>
            {goalSaved !== null && <> · Saved — tap Refresh for new ideas</>}
          </p>
        )
      )}

      {/* (2) Summary line — hidden during load/thinking */}
      {!showSkeleton && !thinking && brief?.summary && (
        <p className="text-sm leading-relaxed sm:text-[15px]" style={{ color: "var(--text-secondary)" }}>{brief.summary}</p>
      )}

      {/* (3) Body — one state */}
      {showSkeleton ? (
        <div className="space-y-3">
          <div className="h-4 w-2/3 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
          <div className="h-28 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
          <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
          <div className="h-12 rounded-xl animate-pulse" style={{ backgroundColor: "var(--bg-hover)" }} />
        </div>
      ) : thinking ? (
        <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-hover)" }}>
          <ThinkingChain steps={chainSteps(agents)} />
        </div>
      ) : recs.length === 0 ? (
        // empty — warm, never a grey box; no reassurance unless the dashboard says nothing waits
        reassure ? (
          <Alert variant="success">You&apos;re on top of things — SmartSeller is watching for new opportunities.</Alert>
        ) : null
      ) : healthy ? (
        // healthy — nothing urgent: calm lead-in + one idea, the rest folded away
        <>
          {reassure && (
            <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
              All caught up — here&apos;s one idea when you have a minute:
            </p>
          )}
          {hero && renderAction(hero, heroVariant)}
          <MoreBlock overflow={[...secondary, ...more]} open={showMore} onToggle={() => setShowMore((v) => !v)} renderAction={renderAction} />
        </>
      ) : (
        // active — hero + two quiet rows + overflow + proof
        <>
          {hero && renderAction(hero, heroVariant)}
          {secondary.length > 0 && <div className="space-y-2">{secondary.map((r) => renderAction(r, "row"))}</div>}
          <MoreBlock overflow={more} open={showMore} onToggle={() => setShowMore((v) => !v)} renderAction={renderAction} />
          {/* (4) Proof strip (S3) — only when real data exists; no zero placeholder */}
          {proof && proof.actions_7d > 0 && (
            <div className="rounded-lg px-3 py-2 text-xs" style={{ backgroundColor: "var(--bg-hover)" }}>
              <span style={{ color: "var(--text-muted)" }}>This week: </span>
              <span className="font-semibold" style={{ color: "var(--emerald)" }}>{proof.actions_7d} {proof.actions_7d === 1 ? "action" : "actions"}</span>
              <span style={{ color: "var(--text-muted)" }}> → </span>
              <span className="font-semibold" style={{ color: "var(--emerald)" }}>{proof.customers_returned} {proof.customers_returned === 1 ? "customer" : "customers"} returned</span>
              <span style={{ color: "var(--text-muted)" }}> · </span>
              <span className="font-semibold" style={{ color: "var(--emerald)" }}>{formatINR(proof.revenue_paise)}</span>
            </div>
          )}
        </>
      )}

      {/* (5) Footer reassurance — keep, verbatim */}
      <p className="text-[10px]" style={{ color: "var(--text-muted)" }}>You&apos;re always in control — nothing sends until you review and approve it.</p>
    </div>
  );
}
