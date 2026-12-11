"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { api, type BotConfig, type Template } from "@/lib/api";
import TemplateEditor, { blankTemplate } from "@/components/TemplateEditor";
import MissingTemplateRefsCallout from "@/components/MissingTemplateRefsCallout";
import ImproveWithAI from "@/components/ImproveWithAI";
import { PromptTips, TemplateTips } from "@/components/Guidance";
import { findMissingTemplateRefs } from "@/lib/templateRefs";
import EmbeddedSignup from "@/components/EmbeddedSignup";
import WatchHowChip from "@/components/onboarding/WatchHowChip";
import Modal from "@/components/Modal";
import { useVertical } from "@/components/VerticalProvider";
import { useFloatDock } from "@/lib/floating";
import { useSidebar } from "@/components/SidebarContext";
import AdminPausedNote from "../AdminPaused";

const inputCls = "min-h-11 w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};
const labelCls = "block text-xs font-semibold uppercase tracking-wider mb-1.5";

// Two save models live on this screen, kept apart by verb + zone:
//   • Settings cards (name / WhatsApp / share) — each has its OWN card-scoped Save
//     that hits api.updateBot with the LIVE prompt/templates (never publishes behaviour).
//   • Bot behaviour (prompt + templates) — edits AUTOSAVE to a draft (api.saveBotDraft);
//     the live bot keeps running the published values until the owner hits Publish.

type DraftStatus = "idle" | "saving" | "saved" | "error" | "published";

// canon serialises a value with object keys sorted recursively, so two templates that
// differ only in key order (draft JSON from the server vs. an in-editor object) compare
// equal. Array order is preserved (template + button order is meaningful).
function canon(v: unknown): string {
  return JSON.stringify(v, (_k, val) =>
    val && typeof val === "object" && !Array.isArray(val)
      ? Object.fromEntries(Object.keys(val as object).sort().map((k) => [k, (val as Record<string, unknown>)[k]]))
      : val,
  );
}
function templatesEqual(a: Template[], b: Template[]): boolean {
  return canon(a) === canon(b);
}

type SettingsForm = { name: string; disabled: boolean; whatsapp_number: string; public_enabled: boolean };

export default function EditBot() {
  const { id } = useParams<{ id: string }>();
  const { isPet } = useVertical();
  const router = useRouter();

  // ── live config + the settings-card working copy ────────────────────────────
  const [live, setLive] = useState<BotConfig | null>(null);
  const [form, setForm] = useState<SettingsForm | null>(null);
  const [error, setError] = useState<string | null>(null);

  // ── behaviour draft state ───────────────────────────────────────────────────
  const [draftPrompt, setDraftPrompt] = useState("");
  const [draftTemplates, setDraftTemplates] = useState<Template[]>([]);
  const [draftStatus, setDraftStatus] = useState<DraftStatus>("idle");
  const [draftError, setDraftError] = useState<string | null>(null);
  const [hydrated, setHydrated] = useState(false);

  // ── sticky-bar action state ─────────────────────────────────────────────────
  const [publishing, setPublishing] = useState(false);
  const publishBarRef = useRef<HTMLDivElement>(null);
  const [discarding, setDiscarding] = useState(false);
  const [showDiscard, setShowDiscard] = useState(false);
  const [barError, setBarError] = useState<string | null>(null);
  const [discardError, setDiscardError] = useState<string | null>(null);

  const promptRef = useRef<HTMLTextAreaElement>(null);
  const templatesSectionRef = useRef<HTMLElement>(null);

  // Refs mirror the latest values so the tab-hide / unload / route-change flush
  // handlers (registered once) never read stale state.
  const liveRef = useRef<BotConfig | null>(null);
  const draftPromptRef = useRef("");
  const draftTemplatesRef = useRef<Template[]>([]);
  const hasDraftRef = useRef(false); // a server draft exists
  const lastSavedRef = useRef<string | null>(null); // canon of the last persisted draft
  const inFlightRef = useRef<Promise<void>>(Promise.resolve()); // serialises saves (no overlap / reorder)
  const timerRef = useRef<number | null>(null);
  const firstRun = useRef(true); // skip the debounce fire caused by hydration/programmatic resets

  useEffect(() => { liveRef.current = live; }, [live]);
  useEffect(() => { draftPromptRef.current = draftPrompt; }, [draftPrompt]);
  useEffect(() => { draftTemplatesRef.current = draftTemplates; }, [draftTemplates]);

  useEffect(() => {
    api.getBot(id)
      .then((b) => {
        setLive(b);
        setForm({
          name: b.name,
          disabled: !!b.disabled,
          whatsapp_number: b.whatsapp_number ?? "",
          public_enabled: !!b.public_enabled,
        });
        if (b.has_draft) {
          const dp = b.draft_system_prompt ?? b.system_prompt;
          const dt = b.draft_templates ?? b.templates ?? [];
          setDraftPrompt(dp);
          setDraftTemplates(dt);
          hasDraftRef.current = true;
          lastSavedRef.current = canon([dp, dt]); // the loaded draft is already persisted
        } else {
          setDraftPrompt(b.system_prompt);
          setDraftTemplates(b.templates ?? []);
          hasDraftRef.current = false;
          lastSavedRef.current = null;
        }
        setHydrated(true);
      })
      .catch((e) => setError(e.message));
  }, [id]);

  // Deep links to #connect (Connect WhatsApp buttons elsewhere) land before the bot has
  // loaded, so the browser can't scroll there itself: scroll once the section exists.
  useEffect(() => {
    if (!hydrated || window.location.hash !== "#connect") return;
    document.getElementById("connect")?.scrollIntoView({ block: "start" });
  }, [hydrated]);

  const draftDiffersFromLive = useMemo(() => {
    if (!live) return false;
    return draftPrompt !== live.system_prompt || !templatesEqual(draftTemplates, live.templates ?? []);
  }, [live, draftPrompt, draftTemplates]);

  // Dangling-reference guard: template names the prompt tells the bot to send that no
  // template defines. Advisory only — never blocks Publish.
  const missingTemplateRefs = useMemo(
    () => findMissingTemplateRefs(draftPrompt, draftTemplates),
    [draftPrompt, draftTemplates],
  );

  const focusInstructions = useCallback(() => {
    promptRef.current?.focus();
    promptRef.current?.scrollIntoView({ block: "center", behavior: "smooth" });
  }, []);

  const readdTemplate = useCallback((name: string) => {
    setDraftTemplates((prev) => [...prev, { ...blankTemplate(), name }]);
    // Wait for the new row to paint (double rAF = after the next commit), then
    // bring it into view.
    requestAnimationFrame(() =>
      requestAnimationFrame(() =>
        templatesSectionRef.current?.scrollIntoView({ block: "end", behavior: "smooth" }),
      ),
    );
  }, []);

  // needsPersist reports whether the in-memory draft is out of sync with the server
  // (an unsaved edit, or a live-identical revert that must drop the orphan draft).
  const needsPersist = useCallback(() => {
    const lv = liveRef.current;
    if (!lv) return false;
    const dp = draftPromptRef.current;
    const dt = draftTemplatesRef.current;
    const differs = dp !== lv.system_prompt || !templatesEqual(dt, lv.templates ?? []);
    if (!differs) return hasDraftRef.current; // reverted to live → drop the draft
    return lastSavedRef.current !== canon([dp, dt]); // unsaved edit
  }, []);

  // persist writes the current draft (or removes it on revert-to-identical). Reads refs
  // so the flush handlers can call it with the freshest values. Every call CHAINS onto
  // the previous one (inFlightRef) so two saves can never overlap or land out of order —
  // awaiting inFlightRef therefore guarantees the latest draft is on the server.
  const persist = useCallback((keepalive = false): Promise<void> => {
    const prev = inFlightRef.current;
    const next = (async () => {
      await prev.catch(() => {}); // serialise; a prior failure must not break the chain
      const lv = liveRef.current;
      if (!lv) return;
      const dp = draftPromptRef.current;
      const dt = draftTemplatesRef.current;
      const differs = dp !== lv.system_prompt || !templatesEqual(dt, lv.templates ?? []);
      if (!differs) {
        // Reverted to the exact live values → drop the server draft so none lingers.
        if (hasDraftRef.current) {
          try {
            await api.discardBotDraft(id);
            hasDraftRef.current = false;
            lastSavedRef.current = null;
          } catch { /* keep the draft; a later flush retries */ }
        }
        setDraftStatus("idle");
        return;
      }
      const snap = canon([dp, dt]);
      if (hasDraftRef.current && lastSavedRef.current === snap) {
        setDraftStatus("saved"); // these exact values are already persisted
        return;
      }
      setDraftStatus("saving");
      setDraftError(null);
      try {
        await api.saveBotDraft(id, dp, dt, keepalive);
        hasDraftRef.current = true;
        lastSavedRef.current = snap;
        setDraftStatus("saved");
      } catch (e) {
        setDraftStatus("error");
        setDraftError((e as Error).message);
      }
    })();
    inFlightRef.current = next;
    return next;
  }, [id]);

  // Debounced autosave (~800ms after the last behaviour edit).
  useEffect(() => {
    if (!hydrated) return;
    if (firstRun.current) { firstRun.current = false; return; }
    setBarError(null); // a fresh edit clears a stale publish error
    setDraftStatus("saving");
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = window.setTimeout(() => {
      timerRef.current = null;
      void persist();
    }, 800);
    return () => { if (timerRef.current) clearTimeout(timerRef.current); };
  }, [draftPrompt, draftTemplates, hydrated, persist]);

  // Flush a pending save on tab-hide / page-unload / route-change (unmount). Can't await
  // here (unload), so the save rides `keepalive` so a tab-close write still lands.
  const flushNow = useCallback(() => {
    if (timerRef.current) { clearTimeout(timerRef.current); timerRef.current = null; }
    if (needsPersist()) void persist(true);
  }, [persist, needsPersist]);

  useEffect(() => {
    const onHide = () => { if (document.visibilityState === "hidden") flushNow(); };
    const onUnload = () => flushNow();
    document.addEventListener("visibilitychange", onHide);
    window.addEventListener("pagehide", onUnload);
    window.addEventListener("beforeunload", onUnload);
    return () => {
      document.removeEventListener("visibilitychange", onHide);
      window.removeEventListener("pagehide", onUnload);
      window.removeEventListener("beforeunload", onUnload);
      flushNow();
    };
  }, [flushNow]);

  // Auto-clear the transient draft-status labels.
  useEffect(() => {
    if (draftStatus === "saved" || draftStatus === "published") {
      const t = setTimeout(() => setDraftStatus("idle"), draftStatus === "published" ? 3000 : 2000);
      return () => clearTimeout(t);
    }
  }, [draftStatus]);

  // ── settings-card save (never touches behaviour) ────────────────────────────
  const mergeLive = (fresh: BotConfig) => setLive((prev) => (prev ? { ...prev, ...fresh } : fresh));
  const saveCard = async (patch: Partial<BotConfig>) => {
    if (!live) return;
    // Strip the draft fields + carry the LIVE prompt/templates, so a settings save can
    // never touch behaviour (the second save model is the behaviour zone's autosave).
    // admin_paused is server-owned: never echoed back.
    const { has_draft: _h, draft_system_prompt: _dp, draft_templates: _dt, admin_paused: _ap, ...base } = live;
    void _h; void _dp; void _dt; void _ap;
    const fresh = await api.updateBot(id, { ...base, ...patch });
    mergeLive(fresh);
  };

  // ── behaviour actions (sticky bar) ──────────────────────────────────────────
  // flushBeforeAction guarantees the latest draft is persisted before Publish/Test act:
  // it schedules a save of the newest values, awaits the whole in-flight chain, then
  // reports whether the server is now in sync. A false result means the save didn't land
  // (e.g. Render cold-start / offline) → the caller aborts instead of promoting stale data.
  const flushBeforeAction = async (): Promise<boolean> => {
    if (timerRef.current) { clearTimeout(timerRef.current); timerRef.current = null; }
    if (needsPersist()) persist();
    await inFlightRef.current.catch(() => {});
    return !needsPersist();
  };

  const testDraft = async () => {
    setBarError(null);
    if (!(await flushBeforeAction())) {
      setBarError("Couldn't save your latest changes — check your connection and try again.");
      return;
    }
    router.push(`/bots/${id}/test?draft=1`);
  };

  const publish = async () => {
    setBarError(null);
    setPublishing(true);
    try {
      if (!(await flushBeforeAction())) {
        setBarError("Couldn't save your latest changes — check your connection and try again.");
        return;
      }
      const fresh = await api.publishBotDraft(id);
      firstRun.current = true; // the reset below shouldn't schedule an autosave
      setLive(fresh);
      setDraftPrompt(fresh.system_prompt);
      setDraftTemplates(fresh.templates ?? []);
      hasDraftRef.current = false;
      lastSavedRef.current = null;
      setDraftStatus("published");
    } catch (e) {
      // 400 = malformed draft template; live is untouched, keep the draft to fix it.
      setBarError((e as Error).message);
    } finally {
      setPublishing(false);
    }
  };

  const discard = async () => {
    if (!live) return;
    setDiscardError(null);
    if (timerRef.current) { clearTimeout(timerRef.current); timerRef.current = null; }
    setDiscarding(true);
    try {
      await api.discardBotDraft(id);
      firstRun.current = true;
      setDraftPrompt(live.system_prompt);
      setDraftTemplates(live.templates ?? []);
      hasDraftRef.current = false;
      lastSavedRef.current = null;
      setDraftStatus("idle");
      setShowDiscard(false);
      setBarError(null);
    } catch (e) {
      setDiscardError((e as Error).message);
    } finally {
      setDiscarding(false);
    }
  };

  // The bot settings page is long: the publish bar stays pinned, and the floating buttons
  // sit above it while it shows.
  useFloatDock(publishBarRef, !!live && draftDiffersFromLive);
  const { collapsed } = useSidebar();

  if (error && !live)
    return <p className="text-sm" style={{ color: "var(--danger)" }}>{error}</p>;
  if (!live || !form)
    return <p className="text-sm" style={{ color: "var(--text-muted)" }}>Loading…</p>;

  // An admin-paused bot has no owner toggle, so only the name can make this card dirty.
  const detailsDirty = form.name !== live.name || (!live.admin_paused && form.disabled !== !!live.disabled);
  const whatsappDirty = form.whatsapp_number !== (live.whatsapp_number ?? "");
  const shareDirty = form.public_enabled !== !!live.public_enabled;

  const microcopy: { text: string; color: string } | null = (() => {
    switch (draftStatus) {
      case "saving": return { text: "Saving…", color: "var(--text-muted)" };
      case "saved": return { text: "Draft saved", color: "var(--text-muted)" };
      case "published": return { text: "Changes are now live ✓", color: "var(--success)" };
      case "error": return { text: draftError ?? "Couldn't save draft", color: "var(--danger)" };
      default: return null;
    }
  })();

  // Belt-and-braces with flushBeforeAction: never let an action fire mid-save.
  const actionsBusy = publishing || discarding || draftStatus === "saving";

  return (
    <>
      {/* While the publish bar shows, the page ends clear of it (--float-dock = its height). */}
      <div className={`space-y-6 ${draftDiffersFromLive ? "pb-[calc(var(--float-dock,0px)+1.5rem)]" : "pb-28"}`}>
        {/* Descriptive header — no global save (each zone owns its own verb). */}
        <div>
          <h2 className="text-lg font-bold" style={{ color: "var(--text-primary)" }}>Bot configuration</h2>
          <p className="text-sm mt-1" style={{ color: "var(--text-muted)" }}>
            Set your bot&apos;s details and how it connects below. Its AI behaviour lives in its own zone —
            edits there are saved as a draft and go live only when you Publish.
          </p>
        </div>

        {/* ── Settings cards (card-scoped Save) ── */}

        {/* Bot details */}
        <section
          className="rounded-2xl p-5 space-y-4"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Bot details</h2>
          <div>
            <label className={labelCls} style={{ color: "var(--text-muted)" }}>Bot name</label>
            <input
              className={inputCls}
              style={inputStyle}
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
            />
          </div>
          {live.admin_paused ? (
            <AdminPausedNote />
          ) : (
          <label className="flex min-h-11 items-center gap-2.5 text-sm cursor-pointer">
            <input
              type="checkbox"
              className="h-4 w-4 shrink-0 rounded"
              style={{ accentColor: "var(--brand)" }}
              checked={!form.disabled}
              onChange={(e) => setForm({ ...form, disabled: !e.target.checked })}
            />
            <span style={{ color: form.disabled ? "var(--text-muted)" : "var(--text-primary)" }}>
              {form.disabled
                ? "Disabled — this bot ignores incoming messages"
                : "Active — this bot replies to incoming messages"}
            </span>
          </label>
          )}
          <CardSaveRow
            dirty={detailsDirty}
            onSave={() => saveCard(live.admin_paused ? { name: form.name } : { name: form.name, disabled: form.disabled })}
          />
        </section>

        {/* Connect WhatsApp — #connect is the deep-link target (e.g. the Conversations
            "Connect a WhatsApp number to reply" error). */}
        <section
          id="connect"
          className="scroll-mt-20 rounded-2xl p-5 space-y-4"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Connect WhatsApp</h2>
              <WatchHowChip step="connect" />
            </div>
            <span
              className="rounded-full text-xs font-semibold px-2.5 py-0.5"
              style={{
                backgroundColor: live.whatsapp_connected ? "var(--success-soft)" : "var(--bg-hover)",
                color: live.whatsapp_connected ? "var(--success)" : "var(--text-muted)",
              }}
            >
              {live.whatsapp_connected ? "Connected ✓" : "Not connected"}
            </span>
          </div>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Connect this bot to a WhatsApp number. Try the bot in{" "}
            <strong style={{ color: "var(--text-primary)" }}>Test Chat</strong>{" "}first — you don&apos;t need this to test.
          </p>

          {/* One-click Embedded Signup (renders only when configured). Connecting a token
              never touches your behaviour draft — only the connection badge updates. */}
          <EmbeddedSignup
            botId={id}
            onConnected={() =>
              api.getBot(id)
                .then((b) => mergeLive({ ...b, whatsapp_connected: b.whatsapp_connected, phone_number_id: b.phone_number_id } as BotConfig))
                .catch(() => {})
            }
          />

          <div>
            <label className={labelCls} style={{ color: "var(--text-muted)" }}>{isPet ? "Your WhatsApp number (for your chat link)" : "WhatsApp number (for share links)"}</label>
            <input
              className={inputCls}
              style={inputStyle}
              value={form.whatsapp_number}
              onChange={(e) => setForm({ ...form, whatsapp_number: e.target.value })}
              placeholder="e.g. 919812345678 (country code first, no + or spaces)"
              inputMode="tel"
              name="wa_share_number"
              autoComplete="off"
            />
            <p className="mt-1 text-xs" style={{ color: "var(--text-muted)" }}>
              Your dialable WhatsApp number. Powers the{" "}
              <strong style={{ color: "var(--text-primary)" }}>wa.me</strong>{" "}&ldquo;Chat on WhatsApp&rdquo; link below and on your dashboard.
            </p>
          </div>
          <CardSaveRow dirty={whatsappDirty} onSave={() => saveCard({ whatsapp_number: form.whatsapp_number })} />
        </section>

        {/* Share & embed */}
        <ShareEmbed
          id={id}
          enabled={form.public_enabled}
          onToggle={(v) => setForm({ ...form, public_enabled: v })}
          waNumber={form.whatsapp_number.replace(/\D/g, "")}
          businessName={form.name}
          dirty={shareDirty}
          onSave={() => saveCard({ public_enabled: form.public_enabled })}
        />

        {/* ── Bot behaviour zone (autosaved draft) ── */}
        <div className="space-y-4">
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Bot behaviour</h2>
              <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>
                Edits here save as a draft. Your live bot keeps running the published version until you Publish.
              </p>
            </div>
            <div className="flex items-center gap-2.5">
              {/* aria-live scoped to the status text only, so a save-status change never
                  re-announces the (unchanged) Live/Draft pill beside it. */}
              <span role="status" aria-live="polite" className="text-xs" style={{ color: microcopy?.color }}>
                {microcopy?.text ?? ""}
              </span>
              <span
                className="inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-semibold"
                style={
                  draftDiffersFromLive
                    ? { backgroundColor: "var(--warn-soft)", color: "var(--warn)", border: "1px solid var(--warn-border)" }
                    : live.admin_paused
                    ? { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                    : { backgroundColor: "var(--success-soft)", color: "var(--success)", border: "1px solid var(--success-border)" }
                }
              >
                <span aria-hidden className="text-[8px] leading-none">●</span>
                {draftDiffersFromLive ? "Draft — not live yet" : live.admin_paused ? "Published · replies paused" : "Live"}
              </span>
            </div>
          </div>

          {/* Behaviour prompt + Templates: the standard CRM only. A pet shop teaches its bot
              in plain words on Teach your bot; both stay as they are, just not shown. */}
          {isPet ? (
            <section className="rounded-2xl p-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>What your bot says</h2>
              <p className="mt-1 text-sm" style={{ color: "var(--text-secondary)" }}>
                Tell your bot about your shop in plain words: timings, delivery, brands you keep.{" "}
                <Link href={`/bots/${encodeURIComponent(id)}/teach`} className="font-semibold underline" style={{ color: "var(--brand)" }}>
                  Teach your bot
                </Link>
              </p>
            </section>
          ) : (
          <>
          {/* Behaviour prompt */}
          <section
            className="rounded-2xl p-5 space-y-4"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Behaviour prompt</h2>
            <PromptTips />
            <textarea
              ref={promptRef}
              className={`${inputCls} font-mono`}
              style={inputStyle}
              rows={14}
              value={draftPrompt}
              onChange={(e) => setDraftPrompt(e.target.value)}
            />
            <ImproveWithAI
              mode="config"
              businessName={live.name}
              draftPrompt={draftPrompt}
              onApplyPrompt={(prompt) => setDraftPrompt(prompt)}
              onApplied={focusInstructions}
            />
          </section>

          {/* Templates */}
          <section
            ref={templatesSectionRef}
            className="rounded-2xl p-5 space-y-4"
            style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
          >
            <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Templates</h2>
            <MissingTemplateRefsCallout
              missing={missingTemplateRefs}
              onEditInstructions={focusInstructions}
              onReadd={readdTemplate}
            />
            <TemplateTips />
            <TemplateEditor templates={draftTemplates} onChange={(templates) => setDraftTemplates(templates)} />
          </section>
          </>
          )}
        </div>
      </div>

      {/* Pinned action bar — only while the draft differs from live. Fixed to the viewport
          (the document scrolls, not <main>, so sticky never pinned): above the phone tabs,
          and from lg over the content column (sidebar width + the layout's 2rem padding,
          centred at the layout's max width less that padding: max-w-5xl or PET_PAGE_WIDTH). */}
      {draftDiffersFromLive && (
        <div
          ref={publishBarRef}
          className={`fixed bottom-[calc(var(--tabbar-h,0px)+0.75rem)] left-4 right-4 z-30 rounded-2xl p-3 sm:left-6 sm:right-6 sm:px-4 lg:right-8 lg:mx-auto ${isPet ? "lg:max-w-[71rem]" : "lg:max-w-[60rem]"} ${
            collapsed ? "lg:left-[calc(76px+2rem)]" : "lg:left-[calc(15rem+2rem)]"
          }`}
          style={{
            backgroundColor: "var(--bg-card)",
            border: "1px solid var(--border)",
            boxShadow: "0 -6px 20px rgba(0,0,0,0.16)",
            paddingBottom: "max(0.75rem, calc(env(safe-area-inset-bottom) - var(--tabbar-h, 0px)))",
          }}
        >
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="min-w-0">
              <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>You have unpublished changes.</p>
              {barError ? (
                <p className="text-xs" style={{ color: "var(--danger)" }}>{barError}</p>
              ) : (
                <p className="text-xs" style={{ color: "var(--text-muted)" }}>Publish to make them live for your customers.</p>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <button
                onClick={() => { setDiscardError(null); setShowDiscard(true); }}
                disabled={actionsBusy}
                className="min-h-11 flex-1 rounded-xl px-4 text-sm font-semibold transition-all disabled:opacity-50 sm:flex-none"
                style={{ color: "var(--danger)", border: "1px solid var(--danger-border)", backgroundColor: "transparent" }}
              >
                Discard
              </button>
              <button
                onClick={testDraft}
                disabled={actionsBusy}
                className="min-h-11 flex-1 rounded-xl px-4 text-sm font-semibold transition-all disabled:opacity-50 sm:flex-none"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              >
                Test draft
              </button>
              <button
                onClick={publish}
                disabled={actionsBusy}
                className="min-h-11 flex-1 rounded-xl px-5 text-sm font-semibold text-white transition-all disabled:opacity-50 hover:opacity-90 sm:flex-none"
                style={{ backgroundColor: "var(--brand)" }}
              >
                {publishing ? "Publishing…" : draftStatus === "saving" ? "Saving…" : "Publish"}
              </button>
            </div>
          </div>
        </div>
      )}

      {showDiscard && (
        <ConfirmDiscard
          busy={discarding}
          error={discardError}
          onCancel={() => { setShowDiscard(false); setDiscardError(null); }}
          onConfirm={discard}
        />
      )}
    </>
  );
}

// CardSaveRow — a secondary, card-scoped Save that appears only while its card is dirty,
// with an inline Saved ✓ / error. Distinct from the brand-filled Publish (behaviour zone).
function CardSaveRow({ dirty, onSave }: { dirty: boolean; onSave: () => Promise<void> }) {
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => { if (dirty) { setSaved(false); setErr(null); } }, [dirty]);
  useEffect(() => {
    if (!saved) return;
    const t = setTimeout(() => setSaved(false), 2500);
    return () => clearTimeout(t);
  }, [saved]);

  if (!dirty && !saved && !err) return null;

  const run = async () => {
    setSaving(true);
    setErr(null);
    try {
      await onSave();
      setSaved(true);
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="flex items-center gap-3 pt-1" aria-live="polite">
      {dirty && (
        <button
          onClick={run}
          disabled={saving}
          className="min-h-11 rounded-xl px-4 text-sm font-semibold transition-all disabled:opacity-50"
          style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
        >
          {saving ? "Saving…" : "Save"}
        </button>
      )}
      {!dirty && saved && <span role="status" className="text-sm" style={{ color: "var(--success)" }}>Saved ✓</span>}
      {err && <span role="status" className="text-sm" style={{ color: "var(--danger)" }}>{err}</span>}
    </div>
  );
}

// ConfirmDiscard — themed, focus-trapped confirm (reuses the Modal shell: portal +
// Escape + click-outside + scroll-lock). Traps Tab within its two buttons.
function ConfirmDiscard({
  busy,
  error,
  onCancel,
  onConfirm,
}: {
  busy: boolean;
  error: string | null;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    panelRef.current?.querySelector<HTMLElement>("[data-autofocus]")?.focus();
  }, []);
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const nodes = panelRef.current?.querySelectorAll<HTMLElement>("button:not([disabled])");
    if (!nodes || nodes.length === 0) return;
    const first = nodes[0];
    const last = nodes[nodes.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  };
  return (
    // A small confirm with its own Tab trap, so it keeps the bare Modal frame (as a
    // bottom sheet under 640px) rather than ModalSheet.
    <Modal
      sheet
      onClose={busy ? undefined : onCancel}
      className="w-full rounded-t-[24px] p-6 sm:max-w-md sm:rounded-[24px]"
      style={{ backgroundColor: "var(--bg-card)", paddingBottom: "max(1.5rem, env(safe-area-inset-bottom))" }}
    >
      <div ref={panelRef} onKeyDown={onKeyDown} role="dialog" aria-modal="true" aria-labelledby="discard-title">
        <h2 id="discard-title" className="text-base font-bold" style={{ color: "var(--text-primary)" }}>
          Discard your draft?
        </h2>
        <p className="mt-2 text-sm" style={{ color: "var(--text-muted)" }}>
          This removes your unpublished behaviour changes and keeps your live bot exactly as it is.
          This can&apos;t be undone.
        </p>
        {error && (
          <p role="alert" className="mt-3 text-sm" style={{ color: "var(--danger)" }}>{error}</p>
        )}
        <div className="mt-5 flex flex-col gap-2 sm:flex-row sm:justify-end">
          <button
            data-autofocus
            onClick={onCancel}
            disabled={busy}
            className="min-h-11 rounded-xl px-4 text-sm font-medium transition-all disabled:opacity-50"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Keep editing
          </button>
          <button
            onClick={onConfirm}
            disabled={busy}
            className="min-h-11 rounded-xl px-4 text-sm font-semibold text-white transition-all disabled:opacity-50"
            style={{ backgroundColor: "var(--danger)" }}
          >
            {busy ? "Discarding…" : "Discard draft"}
          </button>
        </div>
      </div>
    </Modal>
  );
}

function ShareEmbed({
  id,
  enabled,
  onToggle,
  waNumber,
  businessName,
  dirty,
  onSave,
}: {
  id: string;
  enabled: boolean;
  onToggle: (v: boolean) => void;
  waNumber: string;
  businessName: string;
  dirty: boolean;
  onSave: () => Promise<void>;
}) {
  const [origin, setOrigin] = useState("");
  const [copied, setCopied] = useState<string | null>(null);
  const [waMessage, setWaMessage] = useState(
    `Hi${businessName ? ` ${businessName}` : ""}! I'd like to know more.`,
  );
  useEffect(() => setOrigin(window.location.origin), []);

  const link = `${origin}/chat/${id}`;
  const snippet = `<iframe src="${link}" style="width:380px;height:560px;border:0;border-radius:12px" title="Chat"></iframe>`;
  const waLink = waNumber
    ? `https://wa.me/${waNumber}${waMessage.trim() ? `?text=${encodeURIComponent(waMessage.trim())}` : ""}`
    : "";
  const copy = (text: string, what: string) => {
    navigator.clipboard?.writeText(text);
    setCopied(what);
    setTimeout(() => setCopied(null), 1500);
  };

  return (
    <section
      className="rounded-2xl p-5 space-y-4"
      style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
    >
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Share &amp; embed</h2>
        <span
          className="rounded-full text-xs font-semibold px-2.5 py-0.5"
          style={{
            backgroundColor: enabled ? "var(--success-soft)" : "var(--bg-hover)",
            color: enabled ? "var(--success)" : "var(--text-muted)",
          }}
        >
          {enabled ? "Public" : "Off"}
        </span>
      </div>
      <label className="flex min-h-11 items-center gap-2.5 text-sm cursor-pointer">
        <input
          type="checkbox"
          className="h-4 w-4 shrink-0"
          style={{ accentColor: "var(--brand)" }}
          checked={enabled}
          onChange={(e) => onToggle(e.target.checked)}
        />
        <span style={{ color: enabled ? "var(--text-primary)" : "var(--text-muted)" }}>
          Allow anyone with the link to chat with this bot (no login required)
        </span>
      </label>
      <p className="text-xs" style={{ color: "var(--text-muted)" }}>
        Off by default. When on, the bot answers a public link and an embeddable widget — rate-limited with a daily cap.
      </p>
      <CardSaveRow dirty={dirty} onSave={onSave} />

      {/* Chat on WhatsApp — wa.me deep link (independent of the public web chat) */}
      <div className="space-y-3 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
        <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>
          <svg className="h-4 w-4" fill="currentColor" viewBox="0 0 24 24" style={{ color: "#25D366" }}>
            <path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884" />
          </svg>
          Chat on WhatsApp
        </div>
        {waNumber ? (
          <>
            <p className="text-xs" style={{ color: "var(--text-muted)" }}>
              Tapping this link opens a WhatsApp chat with your number, pre-filled with the message below — perfect for Instagram bios, ads, and posters.
            </p>
            <div>
              <div className="mb-1.5 text-xs font-medium" style={{ color: "var(--text-secondary)" }}>Pre-filled opening message</div>
              <textarea
                rows={2}
                value={waMessage}
                onChange={(e) => setWaMessage(e.target.value)}
                placeholder="Hi! I'd like to know more."
                className={`${inputCls}`}
                style={inputStyle}
              />
            </div>
            <div>
              <div className="mb-1.5 text-xs font-medium" style={{ color: "var(--text-secondary)" }}>Your WhatsApp link</div>
              <div className="flex flex-wrap gap-2 sm:flex-nowrap">
                <input readOnly value={waLink} className={`${inputCls} min-w-0 basis-full font-mono text-xs sm:flex-1 sm:basis-0`} style={inputStyle} />
                <button
                  type="button"
                  onClick={() => copy(waLink, "wa")}
                  className="min-h-11 flex-1 shrink-0 rounded-xl px-3 text-sm font-medium transition-all sm:flex-none"
                  style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                >
                  {copied === "wa" ? "Copied ✓" : "Copy"}
                </button>
                <a
                  href={waLink}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="grid min-h-11 flex-1 shrink-0 place-items-center rounded-xl px-3 text-sm font-medium transition-all sm:flex-none"
                  style={{ backgroundColor: "rgba(37,211,102,0.12)", color: "#25D366", border: "1px solid rgba(37,211,102,0.3)" }}
                >
                  Test
                </a>
              </div>
            </div>
          </>
        ) : (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Add your <strong style={{ color: "var(--text-primary)" }}>WhatsApp number</strong>{" "}in the Connect WhatsApp section above to generate a &ldquo;Chat on WhatsApp&rdquo; link.
          </p>
        )}
      </div>

      {enabled && (
        <div className="space-y-3 pt-3" style={{ borderTop: "1px solid var(--border-soft)" }}>
          <div>
            <div className="mb-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Shareable link</div>
            <div className="flex gap-2">
              <input readOnly value={link} className={`${inputCls} min-w-0 font-mono text-xs flex-1`} style={inputStyle} />
              <button
                type="button"
                onClick={() => copy(link, "link")}
                className="min-h-11 shrink-0 rounded-xl px-3 text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                {copied === "link" ? "Copied ✓" : "Copy"}
              </button>
            </div>
          </div>
          <div>
            <div className="mb-1.5 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Embed on your website</div>
            <div className="flex gap-2">
              <textarea readOnly rows={2} value={snippet} className={`${inputCls} min-w-0 font-mono text-xs flex-1`} style={inputStyle} />
              <button
                type="button"
                onClick={() => copy(snippet, "snippet")}
                className="min-h-11 shrink-0 rounded-xl px-3 text-sm font-medium transition-all"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                {copied === "snippet" ? "Copied ✓" : "Copy"}
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
