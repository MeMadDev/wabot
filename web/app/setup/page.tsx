"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, type BotConfig } from "@/lib/api";
import TemplateEditor from "@/components/TemplateEditor";
import { PromptTips, TemplateTips } from "@/components/Guidance";
import WatchHowChip from "@/components/onboarding/WatchHowChip";

const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};
const labelCls = "block text-xs font-semibold uppercase tracking-wider mb-1.5";
const labelStyle = { color: "var(--text-muted)" };

const SAMPLE_PROMPT = `You are a friendly WhatsApp assistant for my business.

Your job is to:
- Greet customers warmly
- Answer questions about products, pricing, and hours
- Help customers place or track orders

Rules:
- Keep replies short and WhatsApp-friendly (2-4 sentences)
- Use emojis naturally but not excessively
- Ask one thing at a time and guide the user step by step
- If you don't know something, say so and offer to connect a human
- Never invent prices or policies you weren't told about`;

const STEPS = ["Name & AI", "Behaviour prompt", "Templates", "Review"];

export default function SetupWizard() {
  const router = useRouter();
  const [step, setStep] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const [draft, setDraft] = useState<BotConfig>({
    name: "",
    phone_number_id: "",
    model: "",
    system_prompt: "",
    templates: [],
  });

  const set = (patch: Partial<BotConfig>) => setDraft({ ...draft, ...patch });

  const [genUrl, setGenUrl] = useState("");
  const [generating, setGenerating] = useState(false);
  const generate = async () => {
    if (!genUrl.trim()) return;
    setGenerating(true);
    setError(null);
    try {
      const cfg = await api.generateBot(genUrl.trim());
      setDraft((d) => ({
        ...d,
        name: cfg.name || d.name,
        system_prompt: cfg.system_prompt || d.system_prompt,
        templates: cfg.templates ?? [],
        products: cfg.products ?? [],
      }));
      setStep(1);
    } catch (e) {
      setError(
        `Couldn't generate from that link: ${(e as Error).message}. You can still set it up manually below.`,
      );
    } finally {
      setGenerating(false);
    }
  };

  const canNext = () => {
    if (step === 0) return draft.name.trim().length > 0;
    if (step === 1) return draft.system_prompt.trim().length > 0;
    return true;
  };

  const create = async () => {
    setCreating(true);
    setError(null);
    try {
      const saved = await api.createBot(draft);
      // Tell the sidebar a bot now exists so the WhatsApp sub-nav fills in immediately
      // (no manual page refresh needed).
      try { window.dispatchEvent(new Event("bots:updated")); } catch {}
      router.push(`/bots/${saved.id}/test`);
    } catch (e) {
      setError((e as Error).message);
      setCreating(false);
    }
  };

  return (
    <div className="p-4 sm:p-6 lg:p-8 max-w-3xl mx-auto space-y-6 animate-fade-up">
      {/* Header */}
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider mb-1" style={{ color: "var(--text-muted)" }}>WhatsApp AI</p>
          <h1 className="text-2xl font-bold" style={{ color: "var(--text-primary)" }}>Set up a new bot</h1>
        </div>
        <WatchHowChip step="assistant" className="mt-1" />
      </div>

      {/* Step pills */}
      <ol className="flex flex-wrap gap-2 text-sm">
        {STEPS.map((s, i) => (
          <li
            key={s}
            className="rounded-full px-3 py-1 text-xs font-semibold"
            style={{
              backgroundColor:
                i === step
                  ? "var(--brand)"
                  : i < step
                  ? "rgba(84, 72, 217,0.12)"
                  : "var(--bg-hover)",
              color:
                i === step
                  ? "#ffffff"
                  : i < step
                  ? "var(--brand)"
                  : "var(--text-muted)",
            }}
          >
            {i + 1}. {s}
          </li>
        ))}
      </ol>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm"
          style={{ backgroundColor: "rgba(248,113,113,0.08)", border: "1px solid rgba(248,113,113,0.2)", color: "#f87171" }}
        >
          {error}
        </div>
      )}

      {/* Step content card */}
      <div
        className="rounded-2xl p-6"
        style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
      >
        {step === 0 && (
          <div className="space-y-5">
            {/* AI generate box */}
            <div
              className="rounded-xl p-4 space-y-3"
              style={{ backgroundColor: "rgba(84, 72, 217,0.06)", border: "1px solid rgba(84, 72, 217,0.18)" }}
            >
              <p className="text-sm font-semibold" style={{ color: "var(--brand)" }}>
                ✨ Generate with AI from a link
              </p>
              <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
                Paste your website / shop / portfolio URL — we&apos;ll read it and draft
                the prompt and templates (with real products &amp; prices) for you to review.
              </p>
              <div className="flex gap-2">
                <input
                  className={inputCls}
                  style={inputStyle}
                  value={genUrl}
                  onChange={(e) => setGenUrl(e.target.value)}
                  placeholder="https://yourbusiness.com"
                />
                <button
                  type="button"
                  onClick={generate}
                  disabled={generating || !genUrl.trim()}
                  className="shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                  style={{ backgroundColor: "var(--brand)" }}
                >
                  {generating ? "Reading…" : "Generate"}
                </button>
              </div>
              <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                Takes ~15–30s. Or fill it in manually below.
              </p>
            </div>

            {/* Divider */}
            <div className="relative flex items-center">
              <div className="flex-1" style={{ borderTop: "1px solid var(--border-soft)" }} />
              <span className="px-3 text-xs" style={{ color: "var(--text-muted)", backgroundColor: "var(--bg-card)" }}>
                or set up manually
              </span>
              <div className="flex-1" style={{ borderTop: "1px solid var(--border-soft)" }} />
            </div>

            <div>
              <label className={labelCls} style={labelStyle}>Bot name</label>
              <input
                className={inputCls}
                style={inputStyle}
                value={draft.name}
                onChange={(e) => set({ name: e.target.value })}
                placeholder="My Coffee Shop Bot"
              />
            </div>
            <div>
              <label className={labelCls} style={labelStyle}>
                WhatsApp phone number ID{" "}
                <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>(optional)</span>
              </label>
              <input
                className={inputCls}
                style={inputStyle}
                value={draft.phone_number_id}
                onChange={(e) => set({ phone_number_id: e.target.value })}
                placeholder="Leave blank — connect WhatsApp later"
              />
              <p className="mt-1.5 text-xs" style={{ color: "var(--text-muted)" }}>
                You don&apos;t need this yet. Create the bot, <strong style={{ color: "var(--text-secondary)" }}>try it in the test
                chat</strong>, then connect WhatsApp from <strong style={{ color: "var(--text-secondary)" }}>Settings</strong> when you&apos;re
                happy.
              </p>
            </div>
          </div>
        )}

        {step === 1 && (
          <div className="space-y-4">
            <PromptTips />
            <div className="flex items-center justify-between">
              <label className={labelCls} style={labelStyle}>Behaviour prompt</label>
              <button
                type="button"
                className="text-xs font-medium transition-colors"
                style={{ color: "var(--brand)" }}
                onClick={() => set({ system_prompt: SAMPLE_PROMPT })}
              >
                Use a starter example
              </button>
            </div>
            <textarea
              className={`${inputCls} font-mono`}
              style={inputStyle}
              rows={16}
              value={draft.system_prompt}
              onChange={(e) => set({ system_prompt: e.target.value })}
              placeholder="Describe how your bot should behave…"
            />
          </div>
        )}

        {step === 2 && (
          <div className="space-y-4">
            <WatchHowChip step="templates" />
            <TemplateTips />
            <TemplateEditor
              templates={draft.templates}
              onChange={(templates) => set({ templates })}
            />
          </div>
        )}

        {step === 3 && (
          <div className="space-y-3 text-sm">
            <Row label="Name" value={draft.name} />
            <Row
              label="WhatsApp"
              value={draft.phone_number_id || "Not connected yet — try it in the test chat first"}
              mono={!!draft.phone_number_id}
            />
            <Row
              label="Prompt"
              value={`${draft.system_prompt.slice(0, 200)}${draft.system_prompt.length > 200 ? "…" : ""}`}
            />
            <Row label="Templates" value={`${draft.templates.length}`} />
          </div>
        )}
      </div>

      {/* Navigation */}
      <div className="flex items-center justify-between">
        <button
          onClick={() => setStep((s) => Math.max(0, s - 1))}
          disabled={step === 0}
          className="min-h-11 rounded-xl px-4 py-2.5 text-sm font-medium transition-all disabled:opacity-40 sm:min-h-0"
          style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          Back
        </button>

        {step < STEPS.length - 1 ? (
          <button
            onClick={() => setStep((s) => s + 1)}
            disabled={!canNext()}
            className="min-h-11 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90 sm:min-h-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            Next →
          </button>
        ) : (
          <button
            onClick={create}
            disabled={creating}
            className="min-h-11 rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90 sm:min-h-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {creating ? "Creating…" : "Create bot →"}
          </button>
        )}
      </div>
    </div>
  );
}

function Row({
  label,
  value,
  mono,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div
      className="flex gap-3 rounded-xl px-4 py-3"
      style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
    >
      <span className="w-28 shrink-0 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</span>
      <span
        className={mono ? "font-mono text-xs" : "whitespace-pre-wrap text-sm"}
        style={{ color: "var(--text-secondary)" }}
      >
        {value || "—"}
      </span>
    </div>
  );
}
