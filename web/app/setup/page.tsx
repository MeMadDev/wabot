"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, type BotConfig } from "@/lib/api";
import TemplateEditor from "@/components/TemplateEditor";
import { PromptTips, TemplateTips } from "@/components/Guidance";

const inputCls =
  "w-full rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none";
const labelCls = "block text-sm font-medium text-neutral-700 mb-1";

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

  // AI generation from a URL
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
      setStep(1); // jump to review the generated prompt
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
      // Land in the test chat — try the bot first, connect WhatsApp later.
      router.push(`/bots/${saved.id}/test`);
    } catch (e) {
      setError((e as Error).message);
      setCreating(false);
    }
  };

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-semibold">Set up a new bot</h1>

      <ol className="flex flex-wrap gap-2 text-sm">
        {STEPS.map((s, i) => (
          <li
            key={s}
            className={`rounded-full px-3 py-1 ${
              i === step
                ? "bg-[#25D366] text-white"
                : i < step
                  ? "bg-[#25D366]/15 text-[#1ebe5b]"
                  : "bg-neutral-200 text-neutral-500"
            }`}
          >
            {i + 1}. {s}
          </li>
        ))}
      </ol>

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      <div className="rounded-xl border border-neutral-200 bg-white p-6">
        {step === 0 && (
          <div className="space-y-4">
            <div className="rounded-xl border border-[#25D366]/40 bg-[#25D366]/5 p-4">
              <p className="mb-1 text-sm font-semibold text-[#1ebe5b]">
                ✨ Generate with AI from a link
              </p>
              <p className="mb-3 text-xs text-neutral-600">
                Paste your website / shop / portfolio URL — we&apos;ll read it and draft
                the prompt and templates (with real products &amp; prices) for you to review.
              </p>
              <div className="flex gap-2">
                <input
                  className={inputCls}
                  value={genUrl}
                  onChange={(e) => setGenUrl(e.target.value)}
                  placeholder="https://yourbusiness.com"
                />
                <button
                  type="button"
                  onClick={generate}
                  disabled={generating || !genUrl.trim()}
                  className="shrink-0 rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
                >
                  {generating ? "Reading…" : "Generate"}
                </button>
              </div>
              <p className="mt-2 text-xs text-neutral-400">
                Takes ~15–30s. Or fill it in manually below.
              </p>
            </div>

            <div className="relative text-center text-xs text-neutral-400">
              <span className="bg-white px-2">or set up manually</span>
              <div className="absolute inset-x-0 top-1/2 -z-10 border-t border-neutral-200" />
            </div>

            <div>
              <label className={labelCls}>Bot name</label>
              <input
                className={inputCls}
                value={draft.name}
                onChange={(e) => set({ name: e.target.value })}
                placeholder="My Coffee Shop Bot"
              />
            </div>
            <div>
              <label className={labelCls}>
                WhatsApp phone number ID{" "}
                <span className="font-normal text-neutral-400">(optional)</span>
              </label>
              <input
                className={inputCls}
                value={draft.phone_number_id}
                onChange={(e) => set({ phone_number_id: e.target.value })}
                placeholder="Leave blank — connect WhatsApp later"
              />
              <p className="mt-2 text-xs text-neutral-500">
                You don&apos;t need this yet. Create the bot, <b>try it in the test
                chat</b>, then connect WhatsApp from <b>Settings</b> when you&apos;re
                happy (you&apos;ll paste the <b>Phone number ID</b> from Meta →
                WhatsApp → API Setup).
              </p>
            </div>
          </div>
        )}

        {step === 1 && (
          <div className="space-y-3">
            <PromptTips />
            <div className="flex items-center justify-between">
              <label className={labelCls}>Behaviour prompt</label>
              <button
                type="button"
                className="text-xs text-[#25D366] hover:underline"
                onClick={() => set({ system_prompt: SAMPLE_PROMPT })}
              >
                Use a starter example
              </button>
            </div>
            <textarea
              className={`${inputCls} font-mono`}
              rows={16}
              value={draft.system_prompt}
              onChange={(e) => set({ system_prompt: e.target.value })}
              placeholder="Describe how your bot should behave…"
            />
          </div>
        )}

        {step === 2 && (
          <div className="space-y-3">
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
              value={
                draft.phone_number_id || "Not connected yet — try it in the test chat first"
              }
              mono={!!draft.phone_number_id}
            />
            <Row
              label="Prompt"
              value={`${draft.system_prompt.slice(0, 200)}${
                draft.system_prompt.length > 200 ? "…" : ""
              }`}
            />
            <Row label="Templates" value={`${draft.templates.length}`} />
          </div>
        )}
      </div>

      <div className="flex items-center justify-between">
        <button
          onClick={() => setStep((s) => Math.max(0, s - 1))}
          disabled={step === 0}
          className="rounded-lg border border-neutral-300 px-4 py-2 text-sm disabled:opacity-40"
        >
          Back
        </button>

        {step < STEPS.length - 1 ? (
          <button
            onClick={() => setStep((s) => s + 1)}
            disabled={!canNext()}
            className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
          >
            Next
          </button>
        ) : (
          <button
            onClick={create}
            disabled={creating}
            className="rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
          >
            {creating ? "Creating…" : "Create bot"}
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
    <div className="flex gap-3">
      <span className="w-36 shrink-0 text-neutral-500">{label}</span>
      <span className={mono ? "font-mono" : "whitespace-pre-wrap"}>
        {value || "—"}
      </span>
    </div>
  );
}
