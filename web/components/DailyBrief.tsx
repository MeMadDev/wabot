"use client";

import { useEffect, useState } from "react";
import { api, type Brief, type Recommendation } from "@/lib/api";

const CHAIN_STEPS = [
  "Reading your business data",
  "Retention specialist analysing",
  "Sales specialist analysing",
  "Insights analyst analysing",
  "Marketing strategist analysing",
  "Grounding & ranking recommendations",
  "Writing your brief",
];

// ThinkingChain animates the multi-agent analysis flowing step-by-step while the
// engine runs server-side (a single API call, so the steps are paced, not literal).
function ThinkingChain() {
  const [step, setStep] = useState(0);
  useEffect(() => {
    const t = setInterval(() => setStep((s) => Math.min(s + 1, CHAIN_STEPS.length - 1)), 850);
    return () => clearInterval(t);
  }, []);
  return (
    <div className="space-y-2">
      {CHAIN_STEPS.map((label, i) => {
        const done = i < step, active = i === step;
        return (
          <div key={label} className="flex items-center gap-3 transition-opacity duration-300" style={{ opacity: i <= step ? 1 : 0.35 }}>
            <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[10px]"
              style={{ backgroundColor: done ? "var(--brand)" : active ? "var(--brand-soft)" : "var(--bg-hover)", color: done ? "#fff" : "var(--brand)" }}>
              {done ? "✓" : active ? <span className="inline-block h-2 w-2 animate-ping rounded-full" style={{ backgroundColor: "var(--brand)" }} /> : i + 1}
            </span>
            <span className="text-sm" style={{ color: active ? "var(--text-primary)" : "var(--text-muted)", fontWeight: active ? 600 : 400 }}>{label}</span>
            {i < CHAIN_STEPS.length - 1 && <span className="ml-auto" />}
          </div>
        );
      })}
    </div>
  );
}

// DailyBrief renders the Brain's output: a synthesized morning summary + the ranked,
// approve-first recommended actions. It degrades silently when the engine is off.
export default function DailyBrief() {
  const [brief, setBrief] = useState<Brief | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    api.getBrief().then(setBrief).catch(() => setBrief({ enabled: false })).finally(() => setLoading(false));
  }, []);

  async function refresh() {
    setRefreshing(true);
    try {
      setBrief(await api.refreshBrief());
    } catch { /* keep the old brief */ } finally {
      setRefreshing(false);
    }
  }

  async function act(r: Recommendation, status: string) {
    // optimistic: drop it from the list
    setBrief((b) => b ? { ...b, recommendations: (b.recommendations ?? []).filter((x) => x.id !== r.id) } : b);
    try { await api.updateRecommendation(r.id, status); } catch { /* best-effort */ }
  }

  if (loading) {
    return <div className="h-32 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)" }} />;
  }
  if (!brief || brief.enabled === false) return null;

  const recs = brief.recommendations ?? [];
  return (
    <div className="rounded-2xl p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="grid h-6 w-6 place-items-center rounded-lg text-xs" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>✨</span>
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>SmartSeller recommends</h2>
        </div>
        <button onClick={refresh} disabled={refreshing} className="text-xs font-semibold disabled:opacity-50" style={{ color: "var(--text-muted)" }}>
          {refreshing ? "Analysing…" : "↻ Refresh"}
        </button>
      </div>

      {refreshing && (
        <div className="rounded-xl p-4" style={{ backgroundColor: "var(--bg-hover)" }}>
          <ThinkingChain />
        </div>
      )}

      {!refreshing && brief.summary && (
        <p className="text-sm leading-relaxed" style={{ color: "var(--text-secondary)" }}>{brief.summary}</p>
      )}

      {!refreshing && recs.length === 0 ? (
        <p className="text-xs" style={{ color: "var(--text-muted)" }}>Nothing needs action right now — you&apos;re on top of things.</p>
      ) : refreshing ? null : (
        <div className="space-y-2">
          {recs.map((r) => (
            <div key={r.id} className="flex items-start justify-between gap-3 rounded-xl px-3 py-3" style={{ backgroundColor: "var(--bg-hover)" }}>
              <div className="min-w-0">
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{r.title}</p>
                {r.rationale && <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>{r.rationale}</p>}
                {r.target && <p className="mt-1 text-[11px]" style={{ color: "var(--text-muted)" }}>Target: {r.target}</p>}
              </div>
              <div className="flex shrink-0 flex-col gap-1.5">
                <button onClick={() => act(r, "approved")} className="rounded-lg px-3 py-1.5 text-[11px] font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>Approve</button>
                <button onClick={() => act(r, "dismissed")} className="rounded-lg px-3 py-1.5 text-[11px] font-semibold" style={{ color: "var(--text-muted)" }}>Dismiss</button>
              </div>
            </div>
          ))}
        </div>
      )}
      <p className="text-[10px]" style={{ color: "var(--text-muted)" }}>You&apos;re always in control — actions run only when you approve them.</p>
    </div>
  );
}
