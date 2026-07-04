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
type Draft = { message: string; count: number; sample: string[]; busy?: boolean };

export default function DailyBrief() {
  const [brief, setBrief] = useState<Brief | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [sent, setSent] = useState<Record<string, boolean>>({});

  // Prepare: approve + draft a message + resolve the audience, ready for review.
  async function prepare(r: Recommendation) {
    setDrafts((d) => ({ ...d, [r.id]: { message: "", count: 0, sample: [], busy: true } }));
    try {
      const res = await api.draftRecommendation(r.id);
      setDrafts((d) => ({ ...d, [r.id]: { message: res.message, count: res.audience_count, sample: res.audience_sample } }));
    } catch {
      setDrafts((d) => { const n = { ...d }; delete n[r.id]; return n; });
    }
  }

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
    <div className="rounded-2xl p-4 sm:p-5 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="grid h-6 w-6 place-items-center rounded-lg text-xs" style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}>✨</span>
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>SmartSeller recommends</h2>
        </div>
        <button onClick={refresh} disabled={refreshing} className="min-h-[44px] px-2 text-xs font-semibold disabled:opacity-50 sm:min-h-0 sm:px-0" style={{ color: "var(--text-muted)" }}>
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
          {recs.map((r) => {
            const d = drafts[r.id];
            return (
              <div key={r.id} className="rounded-xl px-3 py-3" style={{ backgroundColor: "var(--bg-hover)" }}>
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>{r.title}</p>
                    {r.rationale && <p className="mt-0.5 text-xs" style={{ color: "var(--text-muted)" }}>{r.rationale}</p>}
                  </div>
                  {!d && (
                    <div className="flex shrink-0 flex-col gap-1.5">
                      {/* min-h-[44px] at base = comfortable thumb target; sm:min-h-0 keeps desktop compact */}
                      <button onClick={() => prepare(r)} className="min-h-[44px] rounded-lg px-3 py-1.5 text-[11px] font-semibold text-white sm:min-h-0" style={{ backgroundColor: "var(--brand)" }}>Prepare</button>
                      <button onClick={() => act(r, "dismissed")} className="min-h-[44px] rounded-lg px-3 py-1.5 text-[11px] font-semibold sm:min-h-0" style={{ color: "var(--text-muted)" }}>Dismiss</button>
                    </div>
                  )}
                </div>

                {/* Drafted message + audience, ready to review & send */}
                {d?.busy && <p className="mt-2 text-xs" style={{ color: "var(--text-muted)" }}>✍️ Drafting your message…</p>}
                {d && !d.busy && (
                  <div className="mt-3 space-y-2 rounded-lg p-3" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                    <p className="text-[11px] font-semibold uppercase tracking-wide" style={{ color: "var(--text-muted)" }}>Ready to send · {d.count} {d.count === 1 ? "customer" : "customers"}{d.sample.length > 0 ? ` (${d.sample.slice(0, 3).join(", ")}${d.count > 3 ? "…" : ""})` : ""}</p>
                    <textarea value={d.message} onChange={(e) => setDrafts((p) => ({ ...p, [r.id]: { ...d, message: e.target.value } }))} rows={3}
                      className="w-full rounded-lg px-3 py-2 text-sm" style={{ backgroundColor: "var(--bg-hover)", border: "1px solid var(--border)", color: "var(--text-primary)" }} />
                    <p className="text-[10px]" style={{ color: "var(--text-muted)" }}>{"{name}"} is replaced with each customer&apos;s name.</p>
                    {sent[r.id] ? (
                      <p className="text-xs font-semibold" style={{ color: "#10b981" }}>✓ Ready — connect WhatsApp in Marketing to send to {d.count} customers.</p>
                    ) : (
                      <div className="flex flex-wrap items-center gap-2">
                        <button onClick={() => setSent((s) => ({ ...s, [r.id]: true }))} disabled={d.count === 0}
                          className="min-h-[44px] rounded-lg px-3 py-1.5 text-[11px] font-semibold text-white disabled:opacity-50 sm:min-h-0" style={{ backgroundColor: "#25D366" }}>
                          Send to {d.count} {d.count === 1 ? "customer" : "customers"} →
                        </button>
                        <button onClick={() => act(r, "dismissed")} className="min-h-[44px] px-2 text-[11px] font-semibold sm:min-h-0 sm:px-0" style={{ color: "var(--text-muted)" }}>Dismiss</button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
      <p className="text-[10px]" style={{ color: "var(--text-muted)" }}>You&apos;re always in control — nothing sends until you review and approve it.</p>
    </div>
  );
}
