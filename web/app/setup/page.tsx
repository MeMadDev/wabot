"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type BotConfig, type FoundProducts, type Template } from "@/lib/api";
import { supabase } from "@/lib/supabase";
import TemplateEditor from "@/components/TemplateEditor";
import ImproveWithAI, { OWNER_CHARS_MAX } from "@/components/ImproveWithAI";
import ImportModal from "@/components/import/ImportModal";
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

  const [showExample, setShowExample] = useState(false);
  const [improveBusy, setImproveBusy] = useState(false);
  const [pendingTemplates, setPendingTemplates] = useState<Template[]>([]);

  // Business-name prefill: the workspace name is authoritative, but it isn't auto-
  // synced from signup, so fall back to the Supabase session's business_name metadata.
  // Only fills an empty name so a generated/edited name is never clobbered.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      let name = "";
      try {
        name = (await api.getWorkspace()).name?.trim() ?? "";
      } catch {
        /* ignore — fall through to metadata */
      }
      if (!name) {
        try {
          const { data } = await supabase.auth.getUser();
          const meta = data.user?.user_metadata as { business_name?: string } | undefined;
          name = meta?.business_name?.trim() ?? "";
        } catch {
          /* ignore */
        }
      }
      if (!cancelled && name) setDraft((d) => (d.name ? d : { ...d, name }));
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const [genUrl, setGenUrl] = useState("");
  const [generating, setGenerating] = useState(false);
  // Catalogue handoff (products-singleton): the generate scrape never seeds the
  // draft with products. Anything it finds is parked server-side as an import
  // job; `found` powers the non-blocking offer card and `reviewJobId` opens the
  // SAME ImportModal review flow the Products page uses.
  const [found, setFound] = useState<FoundProducts | null>(null);
  const [reviewJobId, setReviewJobId] = useState<string | null>(null);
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
      }));
      setFound(cfg.found_products ?? null);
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

  // Advancing from Step 1 merges the CHECKED, non-duplicate suggested templates into
  // the draft (Step 2's TemplateEditor owns editing from there). Dedup by name.
  const goNext = () => {
    if (step === 1 && pendingTemplates.length > 0) {
      setDraft((d) => {
        const have = new Set((d.templates ?? []).map((t) => t.name));
        const merged = [...(d.templates ?? [])];
        for (const t of pendingTemplates) {
          if (!have.has(t.name)) {
            merged.push(t);
            have.add(t.name);
          }
        }
        return { ...d, templates: merged };
      });
      setPendingTemplates([]);
    }
    setStep((s) => s + 1);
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

      {/* Catalogue offer (non-blocking): products the generate scrape found, parked
          as an import job server-side. Review opens the shared ImportModal; skip
          just dismisses the card — the job stays parked, nothing is imported. */}
      {found && step > 0 && (
        <div
          className="rounded-2xl p-4 sm:flex sm:items-center sm:justify-between sm:gap-4"
          style={{ backgroundColor: "var(--brand-soft)", border: "1px solid var(--border)" }}
        >
          <div className="min-w-0">
            <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
              We found {found.count} product{found.count === 1 ? "" : "s"} on your site
              {found.names.length > 0 && (
                <span className="font-normal" style={{ color: "var(--text-secondary)" }}>
                  {" "}({found.names.slice(0, 3).join(", ")}{found.count > 3 ? "…" : ""})
                </span>
              )}
            </p>
            <p className="mt-0.5 text-xs" style={{ color: "var(--text-secondary)" }}>
              Review &amp; add them to your catalogue? We&apos;ll add these once — they power your bot, website and Instagram.
            </p>
          </div>
          <div className="mt-3 flex shrink-0 gap-2 sm:mt-0">
            <button
              type="button"
              onClick={() => setReviewJobId(found.job_id)}
              className="rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all hover:opacity-90"
              style={{ backgroundColor: "var(--brand)" }}
            >
              Review &amp; add
            </button>
            <button
              type="button"
              onClick={() => setFound(null)}
              className="rounded-xl px-4 py-2 text-sm font-medium transition-all"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Skip for now
            </button>
          </div>
        </div>
      )}

      {reviewJobId && (
        <ImportModal
          initialJobId={reviewJobId}
          context="setup"
          onClose={() => setReviewJobId(null)}
          onImported={() => setFound(null)}
        />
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
                the prompt and templates for you to review. If we find products, we&apos;ll
                offer to add them to your catalogue.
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
          </div>
        )}

        {step === 1 && (
          <div className="space-y-4">
            <PromptTips />

            {/* Collapsed "strong example" disclosure — fills the textarea on request. */}
            <div className="rounded-xl" style={{ border: "1px solid var(--border-soft)" }}>
              <button
                type="button"
                onClick={() => setShowExample((v) => !v)}
                aria-expanded={showExample}
                className="flex w-full items-center justify-between px-4 py-3 text-sm font-medium"
                style={{ color: "var(--text-secondary)" }}
              >
                <span>See a strong example</span>
                <span aria-hidden style={{ color: "var(--text-muted)" }}>{showExample ? "▾" : "▸"}</span>
              </button>
              {showExample && (
                <div className="px-4 pb-4 space-y-3">
                  <pre
                    className="whitespace-pre-wrap rounded-lg p-3 text-xs font-mono max-h-64 overflow-auto"
                    style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)", color: "var(--text-secondary)" }}
                  >
                    {SAMPLE_PROMPT}
                  </pre>
                  <button
                    type="button"
                    onClick={() => set({ system_prompt: SAMPLE_PROMPT })}
                    className="min-h-11 rounded-xl px-4 py-2.5 text-sm font-medium transition-all"
                    style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                  >
                    Use this as my starting point
                  </button>
                </div>
              )}
            </div>

            <div>
              <label htmlFor="system_prompt" className={labelCls} style={labelStyle}>In your own words</label>
              <textarea
                id="system_prompt"
                className={`${inputCls} focus-visible:ring-2 focus-visible:ring-[color:var(--brand)]`}
                style={inputStyle}
                rows={10}
                maxLength={OWNER_CHARS_MAX}
                disabled={improveBusy}
                value={draft.system_prompt}
                onChange={(e) => set({ system_prompt: e.target.value })}
                placeholder="e.g. We're a home bakery in Pune making eggless cakes, cupcakes and brownies to order. Customers ask about flavours, prices and delivery. Be warm and friendly, help them pick a cake and collect their name, address and delivery date. Don't promise same-day delivery."
              />
              <p className="mt-1 text-right text-[11px]" style={{ color: "var(--text-muted)" }}>
                {draft.system_prompt.length}/{OWNER_CHARS_MAX}
              </p>
            </div>

            <ImproveWithAI
              mode="setup"
              businessName={draft.name}
              draftPrompt={draft.system_prompt}
              onApplyPrompt={(prompt) => setDraft((d) => ({ ...d, system_prompt: prompt }))}
              existingTemplateNames={(draft.templates ?? []).map((t) => t.name)}
              onTemplatesChange={setPendingTemplates}
              onBusyChange={setImproveBusy}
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
              value="Not connected yet — try it in the test chat first"
            />
            <Row
              label="Prompt"
              value={`${draft.system_prompt.slice(0, 200)}${draft.system_prompt.length > 200 ? "…" : ""}`}
            />
            <Row label="Templates" value={`${draft.templates.length}`} />
            <Row label="Products" value="Managed on the Products page — add yours any time." />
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
            onClick={goNext}
            disabled={!canNext() || improveBusy}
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
}: {
  label: string;
  value: string;
}) {
  return (
    <div
      className="flex gap-3 rounded-xl px-4 py-3"
      style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}
    >
      <span className="w-28 shrink-0 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</span>
      <span
        className="whitespace-pre-wrap text-sm"
        style={{ color: "var(--text-secondary)" }}
      >
        {value || "—"}
      </span>
    </div>
  );
}
