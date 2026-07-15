"use client";

import { useEffect, useId, useRef, useState } from "react";
import { api, type Template } from "@/lib/api";
import Alert from "@/components/Alert";

// Client-side caps mirroring the backend guardrails (POST /api/bots/improve-prompt).
export const OWNER_CHARS_MAX = 2000; // setup: the owner's "in your own words" draft
const CHANGE_REQ_MAX = 500; // config: "what should change?"
const SETUP_MIN = 15; // chars before "Improve" enables (setup draft)
const CONFIG_MIN = 5; // chars before "Improve" enables (config change request)

// One friendly line for every failure — the raw error goes to the console, never the UI.
const ERR_MSG = "Couldn't improve that just now — your text is safe below. Please try again.";

type Mode = "setup" | "config";

// One improvement result. `templates` is populated only in setup mode (config is
// prompt-only per the frozen contract). `prev` is the prompt captured before apply,
// backing setup's Undo.
type Result = {
  improved: string;
  summary: string[];
  templates: Template[];
  prev: string;
};

// The shared "✨ Improve with AI" panel used by BOTH the setup wizard (mode="setup")
// and the bot configuration screen (mode="config"). One component, one API call.
//
//  • setup  — no change request; the improved prompt is applied to the owner's
//             textarea immediately (Undo restores it), and suggested quick-reply
//             templates are offered as default-checked checkboxes.
//  • config — a "what should change?" box; the rewrite is shown as a read-only
//             preview (+ opt-in diff) with Apply / Discard — nothing auto-saves.
export default function ImproveWithAI({
  mode,
  businessName,
  draftPrompt,
  onApplyPrompt,
  existingTemplateNames = [],
  onTemplatesChange,
  onBusyChange,
  onApplied,
}: {
  mode: Mode;
  businessName?: string;
  draftPrompt: string;
  onApplyPrompt: (prompt: string) => void;
  existingTemplateNames?: string[];
  onTemplatesChange?: (selected: Template[]) => void;
  onBusyChange?: (busy: boolean) => void;
  onApplied?: () => void; // config only: fired after Apply, so the parent can focus the textarea
}) {
  const [changeReq, setChangeReq] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [showDiff, setShowDiff] = useState(false);
  const statusRef = useRef<HTMLDivElement>(null); // focus target on success (single SR announcement)
  const triggerRef = useRef<HTMLButtonElement>(null); // focus target on Undo/Discard
  const crId = useId();

  // Config: if the owner edits the raw prompt while a preview is open, the preview
  // (and its Apply) would overwrite those edits with a stale rewrite — so clear it
  // whenever the incoming prompt changes underneath us. Setup auto-applies its own
  // result, so this guard is config-only.
  useEffect(() => {
    if (mode === "config") setResult(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftPrompt]);

  const canRun =
    mode === "setup"
      ? draftPrompt.trim().length >= SETUP_MIN
      : changeReq.trim().length >= CONFIG_MIN;

  const setBusyBoth = (v: boolean) => {
    setBusy(v);
    onBusyChange?.(v);
  };

  const run = async () => {
    if (!canRun || busy) return;
    setBusyBoth(true);
    setErr(null);
    try {
      const res = await api.improvePrompt(
        mode === "setup"
          ? { business_name: businessName, draft_prompt: draftPrompt }
          : { business_name: businessName, draft_prompt: draftPrompt, change_request: changeReq.trim() },
      );
      if (mode === "setup") {
        const prev = draftPrompt;
        // Drop any suggestion whose name already exists so we never add a duplicate.
        const fresh = (res.suggested_templates ?? []).filter((t) => !existingTemplateNames.includes(t.name));
        onApplyPrompt(res.improved_prompt); // auto-apply into the owner's textarea
        setSelected(new Set(fresh.map((_, i) => i)));
        onTemplatesChange?.(fresh); // all fresh suggestions start checked
        setResult({ improved: res.improved_prompt, summary: res.summary ?? [], templates: fresh, prev });
      } else {
        setResult({ improved: res.improved_prompt, summary: res.summary ?? [], templates: [], prev: draftPrompt });
      }
      requestAnimationFrame(() => statusRef.current?.focus());
    } catch (e) {
      console.error("improvePrompt failed:", e);
      setErr(ERR_MSG);
    } finally {
      setBusyBoth(false);
    }
  };

  const toggle = (i: number) => {
    if (!result) return;
    const next = new Set(selected);
    if (next.has(i)) next.delete(i);
    else next.add(i);
    setSelected(next);
    onTemplatesChange?.(result.templates.filter((_, idx) => next.has(idx)));
  };

  const undo = () => {
    if (!result) return;
    onApplyPrompt(result.prev);
    onTemplatesChange?.([]);
    setResult(null);
    setSelected(new Set());
    triggerRef.current?.focus();
  };

  const applyConfig = () => {
    if (!result) return;
    onApplyPrompt(result.improved);
    setResult(null);
    setShowDiff(false);
    onApplied?.(); // parent focuses + scrolls the raw prompt textarea it just changed
  };

  const discard = () => {
    setResult(null);
    setShowDiff(false);
    triggerRef.current?.focus();
  };

  const brandBtn =
    "min-h-11 rounded-xl px-4 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90";
  const ghostBtn =
    "min-h-11 rounded-xl px-4 py-2.5 text-sm font-medium transition-all disabled:opacity-50";
  const ghostStyle = {
    backgroundColor: "var(--bg-hover)",
    color: "var(--text-secondary)",
    border: "1px solid var(--border)",
  };

  const summaryList = (items: string[]) => (
    <ul className="space-y-1 text-sm" style={{ color: "var(--text-secondary)" }}>
      {items.map((s, i) => (
        <li key={i} className="flex gap-2">
          <span aria-hidden style={{ color: "var(--success)" }}>
            ✓
          </span>
          <span>{s}</span>
        </li>
      ))}
    </ul>
  );

  return (
    <div
      className="rounded-xl p-4 space-y-3"
      style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}
    >
      <div>
        <p className="text-sm font-semibold" style={{ color: "var(--brand)" }}>
          <span aria-hidden>✨ </span>Improve with AI
        </p>
        <p className="mt-1 text-xs" style={{ color: "var(--text-secondary)" }}>
          {mode === "setup"
            ? "Turn your notes into a clear, structured prompt — plus a few ready-made replies you can keep."
            : "Describe what to change. We'll rewrite the prompt for you to review before you save."}
        </p>
      </div>

      {mode === "config" && (
        <div>
          <label
            htmlFor={crId}
            className="block text-xs font-semibold uppercase tracking-wider mb-1.5"
            style={{ color: "var(--text-muted)" }}
          >
            What should change?
          </label>
          <textarea
            id={crId}
            rows={2}
            maxLength={CHANGE_REQ_MAX}
            value={changeReq}
            disabled={busy}
            onChange={(e) => setChangeReq(e.target.value)}
            placeholder="e.g. Be more formal, and always ask for the delivery pincode before confirming."
            className="w-full rounded-xl px-3 py-2.5 text-sm transition-all disabled:opacity-60 focus:outline-none focus-visible:ring-2 focus-visible:ring-[color:var(--brand)]"
            style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
          />
          <p className="mt-1 text-right text-[11px]" style={{ color: "var(--text-muted)" }}>
            {changeReq.length}/{CHANGE_REQ_MAX}
          </p>
        </div>
      )}

      <button
        ref={triggerRef}
        type="button"
        onClick={run}
        disabled={busy || !canRun}
        aria-busy={busy}
        className={brandBtn}
        style={{ backgroundColor: "var(--brand)" }}
      >
        {busy ? "✨ Improving…" : "✨ Improve with AI"}
      </button>

      {/* Loading — 3-line shimmer skeleton (decorative; the button carries aria-busy). */}
      {busy && (
        <div className="space-y-2 pt-1" aria-hidden>
          <div className="skeleton-line h-3 w-full" />
          <div className="skeleton-line h-3 w-11/12" />
          <div className="skeleton-line h-3 w-3/4" />
        </div>
      )}

      {/* Error — the owner's typed text is never discarded. */}
      {err && !busy && (
        <Alert variant="error" size="sm">
          {err}
        </Alert>
      )}

      {/* Result / preview. */}
      {result && !busy && (
        <div
          className="space-y-3 rounded-lg p-3"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border-soft)" }}
        >
          {mode === "setup" ? (
            <>
              <div className="flex items-start justify-between gap-3">
                {/* Focus lands here on success → one clean screen-reader announcement. */}
                <div ref={statusRef} tabIndex={-1} className="flex-1 space-y-1.5 focus:outline-none">
                  <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                    Prompt updated — what we improved
                  </p>
                  {result.summary.length > 0 && summaryList(result.summary)}
                </div>
                <button type="button" onClick={undo} className={`${ghostBtn} shrink-0`} style={ghostStyle}>
                  Undo (restores your original)
                </button>
              </div>

              {result.templates.length > 0 && (
                <fieldset className="space-y-1 rounded-lg p-3" style={{ border: "1px solid var(--border-soft)" }}>
                  <legend className="px-1 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                    Suggested quick replies
                  </legend>
                  <p className="pb-1 text-xs" style={{ color: "var(--text-muted)" }}>
                    Checked replies are added when you continue — you can edit them in the next step.
                  </p>
                  {result.templates.map((t, i) => (
                    <label key={i} className="flex cursor-pointer items-start gap-2.5 py-1.5 text-sm">
                      <input
                        type="checkbox"
                        className="mt-0.5 h-4 w-4 rounded"
                        style={{ accentColor: "var(--brand)" }}
                        checked={selected.has(i)}
                        onChange={() => toggle(i)}
                      />
                      <span>
                        <span className="font-medium" style={{ color: "var(--text-primary)" }}>
                          {t.name}
                        </span>
                        {t.description && (
                          <span className="block text-xs" style={{ color: "var(--text-muted)" }}>
                            {t.description}
                          </span>
                        )}
                      </span>
                    </label>
                  ))}
                </fieldset>
              )}
            </>
          ) : (
            <>
              <div ref={statusRef} tabIndex={-1} className="space-y-2 focus:outline-none">
                <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                  Preview
                </p>
                <pre
                  className="whitespace-pre-wrap rounded-lg p-3 text-sm font-mono max-h-64 overflow-auto"
                  style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)", color: "var(--text-secondary)" }}
                >
                  {result.improved}
                </pre>
                {result.summary.length > 0 && (
                  <div className="space-y-1.5">
                    <p className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
                      What changed
                    </p>
                    {summaryList(result.summary)}
                  </div>
                )}
              </div>

              <div>
                <button
                  type="button"
                  onClick={() => setShowDiff((v) => !v)}
                  aria-expanded={showDiff}
                  className="min-h-11 inline-flex items-center text-xs font-medium"
                  style={{ color: "var(--brand)" }}
                >
                  {showDiff ? "Hide changes ▾" : "Show changes ▸"}
                </button>
                {showDiff && <DiffBlock oldText={result.prev} newText={result.improved} />}
              </div>

              <div className="flex flex-wrap gap-2">
                <button type="button" onClick={applyConfig} className={brandBtn} style={{ backgroundColor: "var(--brand)" }}>
                  Apply this version
                </button>
                <button type="button" onClick={discard} className={ghostBtn} style={ghostStyle}>
                  Discard
                </button>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}

type DiffLine = { type: "same" | "add" | "del"; text: string };

// A small dependency-free line-level diff (LCS). Prompts are short, so O(n·m) is fine.
function lineDiff(a: string, b: string): DiffLine[] {
  const oldL = a.split("\n");
  const newL = b.split("\n");
  const n = oldL.length;
  const m = newL.length;
  const dp: number[][] = Array.from({ length: n + 1 }, () => new Array<number>(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] = oldL[i] === newL[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }
  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (oldL[i] === newL[j]) {
      out.push({ type: "same", text: oldL[i] });
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      out.push({ type: "del", text: oldL[i] });
      i++;
    } else {
      out.push({ type: "add", text: newL[j] });
      j++;
    }
  }
  while (i < n) out.push({ type: "del", text: oldL[i++] });
  while (j < m) out.push({ type: "add", text: newL[j++] });
  return out;
}

// Inline diff — +/− prefixes AND strikethrough (never colour-only), so it reads
// without relying on hue and works on a narrow phone.
function DiffBlock({ oldText, newText }: { oldText: string; newText: string }) {
  const lines = lineDiff(oldText, newText);
  return (
    <pre
      className="mt-2 whitespace-pre-wrap rounded-lg p-3 text-xs font-mono max-h-64 overflow-auto"
      style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
    >
      {lines.map((l, i) => {
        if (l.type === "add")
          return (
            <div key={i} style={{ color: "var(--success)" }}>
              {"+ " + l.text}
            </div>
          );
        if (l.type === "del")
          return (
            <div key={i} style={{ color: "var(--danger)", textDecoration: "line-through" }}>
              {"− " + l.text}
            </div>
          );
        return (
          <div key={i} style={{ color: "var(--text-muted)" }}>
            {"  " + l.text}
          </div>
        );
      })}
    </pre>
  );
}
