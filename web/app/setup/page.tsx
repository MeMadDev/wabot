"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { api, apiErrorText, isWhatsAppConnected, primaryBot, type ApiError, type BotConfig, type FoundProducts, type Template } from "@/lib/api";
import { botHref, connectHref, invalidateConnectWhatsApp } from "@/lib/connectWhatsApp";
import { supabase } from "@/lib/supabase";
import TemplateEditor from "@/components/TemplateEditor";
import ImproveWithAI, { OWNER_CHARS_MAX } from "@/components/ImproveWithAI";
import ImportModal from "@/components/import/ImportModal";
import { PromptTips, TemplateTips } from "@/components/Guidance";
import WatchHowChip from "@/components/onboarding/WatchHowChip";
import PageHeader from "@/components/PageHeader";
import { useVertical } from "@/components/VerticalProvider";
import { PET_PAGE_WIDTH, PET_SETUP_DONE_TITLE, PET_SETUP_TITLE } from "@/lib/pets";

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

const STEPS = ["Your business", "Behaviour prompt", "Templates", "Review"];

type StartMode = "link" | "describe";

export default function SetupWizard() {
  const { isPet, vertical } = useVertical();
  // Pet mode: the pet page width and left edge; the wizard keeps a readable column.
  const width = isPet ? `${PET_PAGE_WIDTH} *:max-w-3xl` : "max-w-3xl";
  const eyebrow = isPet ? "WhatsApp" : "WhatsApp AI";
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

  // Phase 1 = one WhatsApp bot per mode (Products and Pets each keep their own; the
  // server lists only the active mode's bots, and the sidebar, dashboard and WhatsApp
  // connect all use that mode's first bot). If one exists, /setup points to it; creating
  // another is an explicit secondary action. undefined = still loading. Re-checked when
  // the mode changes, so a switch never shows the other mode's bot.
  const [existingBot, setExistingBot] = useState<BotConfig | null | undefined>(undefined);
  const [forceNew, setForceNew] = useState(false);
  useEffect(() => {
    let live = true;
    api.listBots()
      .then((bots) => { if (live) setExistingBot(primaryBot(bots)); })
      .catch(() => { if (live) setExistingBot(null); });
    return () => { live = false; };
  }, [vertical]);

  const [mode, setMode] = useState<StartMode>("link");
  const [notice, setNotice] = useState<string | null>(null);
  const [genUrl, setGenUrl] = useState("");
  const [generating, setGenerating] = useState(false);
  const [drafting, setDrafting] = useState(false);
  // "Describe my business": the description IS the behaviour prompt, so a plain
  // description is enough on its own; AI drafting only polishes it.
  const draftFromDescription = async () => {
    const desc = draft.system_prompt.trim();
    if (!desc) return;
    setDrafting(true);
    setError(null);
    setNotice(null);
    try {
      const res = await api.improvePrompt({ business_name: draft.name.trim(), draft_prompt: desc });
      setDraft((d) => ({
        ...d,
        system_prompt: res.improved_prompt?.trim() || d.system_prompt,
        templates: res.suggested_templates?.length ? res.suggested_templates : d.templates,
      }));
      setNotice("Drafted from your description — review it below and change anything you like.");
    } catch {
      setNotice("AI drafting isn't available right now, so we kept your description as your bot's instructions. That's enough to start — you can improve it later.");
    } finally {
      setDrafting(false);
      setStep(1);
    }
  };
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
    setNotice(null);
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
        `Couldn't read that link (${(e as Error).message}). No problem — describe your business in a few lines instead; that's enough to set up your bot.`,
      );
      setMode("describe");
    } finally {
      setGenerating(false);
    }
  };

  const canNext = () => {
    if (step === 0) return draft.name.trim().length > 0 && !generating && !drafting;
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

  const createInFlight = useRef(false);
  const create = async () => {
    if (createInFlight.current) return;
    createInFlight.current = true;
    setCreating(true);
    setError(null);
    try {
      const saved = await api.createBot(draft);
      invalidateConnectWhatsApp();
      // Tell the sidebar a bot now exists so the WhatsApp sub-nav fills in immediately
      // (no manual page refresh needed).
      try { window.dispatchEvent(new Event("bots:updated")); } catch {}
      router.push(`/bots/${saved.id}/test`);
    } catch (e) {
      setError(apiErrorText(e));
      setCreating(false);
      createInFlight.current = false;
      // A double tap already created the bot: refresh the list so /setup points to it.
      if ((e as ApiError).code === "bot_exists") {
        invalidateConnectWhatsApp();
        try { window.dispatchEvent(new Event("bots:updated")); } catch {}
        api.listBots().then((bots) => setExistingBot(primaryBot(bots))).catch(() => {});
      }
    }
  };

  if (existingBot === undefined) {
    return (
      <div className={`p-4 sm:p-6 lg:p-8 mx-auto ${width}`}>
        <div className="h-40 rounded-2xl animate-pulse" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }} />
      </div>
    );
  }

  if (existingBot && !forceNew) {
    return (
      <div className={`p-4 sm:p-6 lg:p-8 mx-auto space-y-6 animate-fade-up ${width}`}>
        <PageHeader eyebrow={eyebrow} title={isPet ? PET_SETUP_DONE_TITLE : "Your bot is already set up"} />
        <div className="rounded-2xl p-5 sm:p-6 space-y-4" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
          <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
            <strong style={{ color: "var(--text-primary)" }}>{existingBot.name || "Your WhatsApp bot"}</strong> is ready.{" "}
            {isWhatsAppConnected(existingBot)
              ? "Teach it more about your business in Configuration, or try it as a customer in Test chat."
              : "Connect your WhatsApp number so it can reply to customers, or try it as a customer in Test chat first."}
          </p>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Link
              href={isWhatsAppConnected(existingBot) ? `${botHref(existingBot.id ?? "")}/settings` : connectHref(existingBot.id ?? "")}
              className="min-h-11 rounded-xl px-5 py-2.5 text-center text-sm font-semibold text-white transition-all hover:opacity-90"
              style={{ backgroundColor: "var(--brand)" }}
            >
              {isWhatsAppConnected(existingBot) ? "Open Configuration" : "Connect WhatsApp"}
            </Link>
            <Link
              href={`${botHref(existingBot.id ?? "")}/test`}
              className="min-h-11 rounded-xl px-5 py-2.5 text-center text-sm font-medium transition-all"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              Try it in Test chat
            </Link>
          </div>
        </div>
        {/* Pets mode runs one number, one bot: no second-bot path. */}
        {!isPet && (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            One WhatsApp number runs one bot, so most businesses need only this one.{" "}
            <button type="button" onClick={() => setForceNew(true)} className="inline-flex min-h-11 items-center underline sm:min-h-0" style={{ color: "var(--text-secondary)" }}>
              Set up another bot anyway
            </button>
          </p>
        )}
      </div>
    );
  }

  const tabCls = "flex-1 min-h-11 rounded-xl px-3 py-2.5 text-left text-sm transition-all";
  const tabStyle = (on: boolean) => ({
    backgroundColor: on ? "var(--brand-soft)" : "var(--bg-app)",
    border: `1px solid ${on ? "var(--brand)" : "var(--border)"}`,
    color: on ? "var(--brand)" : "var(--text-secondary)",
  });

  return (
    <div className={`p-4 sm:p-6 lg:p-8 mx-auto space-y-6 animate-fade-up ${width}`}>
      {/* Header */}
      <PageHeader eyebrow={eyebrow} title={isPet ? PET_SETUP_TITLE : "Set up your bot"} actions={<WatchHowChip step="assistant" />} />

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
            <div>
              <label htmlFor="bot_name" className={labelCls} style={labelStyle}>Business / bot name</label>
              <input
                id="bot_name"
                className={inputCls}
                style={inputStyle}
                value={draft.name}
                onChange={(e) => set({ name: e.target.value })}
                placeholder="My Coffee Shop"
              />
            </div>

            <div>
              <p className={labelCls} style={labelStyle}>How should we set up your bot?</p>
              <div className="flex flex-col gap-2 sm:flex-row" role="tablist">
                <button type="button" role="tab" aria-selected={mode === "link"} onClick={() => setMode("link")} className={tabCls} style={tabStyle(mode === "link")}>
                  <span className="block font-semibold">🔗 I have a website or Instagram link</span>
                  <span className="block text-xs" style={{ color: "var(--text-muted)" }}>We read it and draft everything</span>
                </button>
                <button type="button" role="tab" aria-selected={mode === "describe"} onClick={() => setMode("describe")} className={tabCls} style={tabStyle(mode === "describe")}>
                  <span className="block font-semibold">✍️ Describe my business</span>
                  <span className="block text-xs" style={{ color: "var(--text-muted)" }}>No website needed</span>
                </button>
              </div>
            </div>

            {mode === "link" ? (
              <div className="rounded-xl p-4 space-y-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
                <p className="text-xs" style={{ color: "var(--text-secondary)" }}>
                  Paste your website, shop or Instagram link — we&apos;ll read it and draft
                  the instructions and templates for you to review. If we find products, we&apos;ll
                  offer to add them to your catalogue.
                </p>
                <div className="flex flex-col gap-2 sm:flex-row">
                  <input
                    className={inputCls}
                    style={inputStyle}
                    value={genUrl}
                    onChange={(e) => setGenUrl(e.target.value)}
                    placeholder="https://yourbusiness.com"
                    inputMode="url"
                  />
                  <button
                    type="button"
                    onClick={generate}
                    disabled={generating || !genUrl.trim()}
                    className="min-h-11 shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                    style={{ backgroundColor: "var(--brand)" }}
                  >
                    {generating ? "Reading…" : "✨ Generate"}
                  </button>
                </div>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>Takes ~15–30s.</p>
              </div>
            ) : (
              <div className="rounded-xl p-4 space-y-3" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border-soft)" }}>
                <label htmlFor="describe" className="block text-xs" style={{ color: "var(--text-secondary)" }}>
                  In a few lines: what you sell, prices, timings, where you deliver or serve, and how
                  your bot should talk. A plain description is enough — AI drafting is optional.
                </label>
                <textarea
                  id="describe"
                  className={inputCls}
                  style={inputStyle}
                  rows={6}
                  maxLength={OWNER_CHARS_MAX}
                  disabled={drafting}
                  value={draft.system_prompt}
                  onChange={(e) => set({ system_prompt: e.target.value })}
                  placeholder="e.g. We're a 20-room hotel near Jaipur railway station. Rooms from ₹2,500 a night, check-in 12 pm. Guests ask about rooms, prices, parking and airport pickup. Be polite, help them book and collect their name, dates and number of guests."
                />
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                  <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>
                    {draft.system_prompt.length}/{OWNER_CHARS_MAX}
                  </p>
                  <button
                    type="button"
                    onClick={draftFromDescription}
                    disabled={drafting || !draft.system_prompt.trim() || !draft.name.trim()}
                    className="min-h-11 shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90"
                    style={{ backgroundColor: "var(--brand)" }}
                  >
                    {drafting ? "Drafting…" : "✨ Draft my bot with AI"}
                  </button>
                </div>
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                  Or press <strong>Next</strong> to use your description exactly as written.
                </p>
              </div>
            )}
          </div>
        )}

        {step === 1 && (
          <div className="space-y-4">
            {notice && (
              <p className="rounded-xl px-4 py-3 text-sm" style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}>
                {notice}
              </p>
            )}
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
