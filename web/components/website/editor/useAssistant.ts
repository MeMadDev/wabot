"use client";

import { useCallback, useRef, useState } from "react";
import { api, type AssistResponse, type AssistSuggestion, type WebsiteConfig } from "@/lib/api";
import { BRAND } from "@/lib/config";

// useAssistant — the session state + request loop behind the "Ask SmartSeller" panel
// (WEBSITE_V4 S8). It is called ONCE, in the editor page, so the transcript is a single
// per-session record shared by every layout (desktop right-panel + the mobile "Ask"
// tab may both mount a presentational AssistantPanel; they read this one state). The
// transcript is in-memory only — like the undo stack; the config is the durable record.
//
// THE PRINCIPLE (S8 §0): an AI edit is just `history.update(nextConfig)`. This hook
// never mutates the config itself — on an `applied` response it calls `onApply(config,
// changedIdx)` (the page wires that to update()+select()+highlight), so draft/undo/
// autosave/publish safety is reused for free. clarify / refused / suggest / error /
// cancel NEVER mutate. Only a server-VALIDATED config is ever applied.

const MAX_LEN = 500;
const STILL_WORKING_MS = 8000;

// Copy deck (§7) — SmartSeller-as-doer, first-person "I", never "AI".
export const BOUNDARY_COPY =
  `I can edit your site's words, sections, layout and colours. I can't take payments, ` +
  `add custom code, or publish for you — you're always in control.`;

// ── transcript model ──────────────────────────────────────────────────────────
export interface AssistReqCtx {
  instruction: string;
  scope: number | null;
  prevQuestion: string | null;
}
export type AssistMessage =
  | { id: string; role: "owner"; text: string }
  | { id: string; role: "result"; summary: string[]; changedIdx?: number; scoped: boolean; ctx: AssistReqCtx }
  | { id: string; role: "clarify"; question: string; options: string[] }
  | { id: string; role: "refused"; message: string }
  | { id: string; role: "suggest"; suggestions: AssistSuggestion[]; added: string[] }
  | { id: string; role: "error"; message: string; ctx: AssistReqCtx }
  | { id: string; role: "note"; text: string };

export interface UseAssistant {
  messages: AssistMessage[];
  thinking: boolean;
  stillWorking: boolean;
  liveMessage: string; // drives ONE aria-live region in the page (never duplicated)
  send: (instruction: string) => void;
  cancel: () => void;
  retry: (ctx: AssistReqCtx) => void;
  tryAgain: (ctx: AssistReqCtx) => void;
  addSuggestion: (messageId: string, type: string) => void;
}

export interface AssistantDeps {
  config: WebsiteConfig | null;
  scope: number | null;
  onApply: (next: WebsiteConfig, changedIdx?: number) => void;
  onAdd: (type: string) => void;
  onUndo: () => void;
}

function friendlyError(err: unknown): string {
  const msg = err instanceof Error ? err.message : String(err ?? "");
  if (/429|rate/i.test(msg)) return "I can only make a few changes each minute — give it a moment, then try again.";
  if (/failed to fetch|networkerror|load failed|abort/i.test(msg)) return "I couldn't reach the server just now. Check your connection and try again.";
  return "Something went wrong making that change. Want me to try again?";
}

export function useAssistant({ config, scope, onApply, onAdd, onUndo }: AssistantDeps): UseAssistant {
  const [messages, setMessages] = useState<AssistMessage[]>([]);
  const [thinking, setThinking] = useState(false);
  const [stillWorking, setStillWorking] = useState(false);
  const [liveMessage, setLiveMessage] = useState("");

  // Refs mirror the latest props so the stable callbacks below never read a stale
  // config/scope/handler (the classic closure trap).
  const configRef = useRef(config); configRef.current = config;
  const scopeRef = useRef(scope); scopeRef.current = scope;
  const onApplyRef = useRef(onApply); onApplyRef.current = onApply;
  const onAddRef = useRef(onAdd); onAddRef.current = onAdd;
  const onUndoRef = useRef(onUndo); onUndoRef.current = onUndo;

  const thinkingRef = useRef(false);
  const abortRef = useRef<AbortController | null>(null);
  const pendingClarifyRef = useRef<string | null>(null); // the last clarify question → next prev_question
  const seqRef = useRef(0);
  const uid = () => `m${++seqRef.current}`;
  const push = (m: AssistMessage) => setMessages((prev) => [...prev, m]);

  const handle = useCallback((res: AssistResponse, ctx: AssistReqCtx) => {
    if (res.status === "applied" && res.config) {
      const changedIdx = res.changed?.section_indexes?.[0];
      onApplyRef.current(res.config, changedIdx); // === history.update — ONE undo step
      pendingClarifyRef.current = null;
      push({ id: uid(), role: "result", summary: res.summary ?? [], changedIdx, scoped: ctx.scope != null, ctx });
      const s = (res.summary ?? []).join(". ");
      setLiveMessage(s ? `Done. ${s}` : "Done — your draft is updated.");
      return;
    }
    if (res.status === "clarify") {
      pendingClarifyRef.current = res.question ?? null;
      push({ id: uid(), role: "clarify", question: res.question ?? "", options: res.options ?? [] });
      setLiveMessage(res.question || `${BRAND} needs a bit more detail.`);
      return;
    }
    if (res.status === "refused") {
      pendingClarifyRef.current = null;
      const message = res.message || BOUNDARY_COPY;
      push({ id: uid(), role: "refused", message });
      setLiveMessage(message);
      return;
    }
    if (res.status === "suggest") {
      pendingClarifyRef.current = null;
      push({ id: uid(), role: "suggest", suggestions: res.suggestions ?? [], added: [] });
      setLiveMessage(`${BRAND} suggested some sections you can add.`);
      return;
    }
    // Unknown/empty payload → soft error, NO mutation.
    push({ id: uid(), role: "error", message: friendlyError(null), ctx });
  }, []);

  const run = useCallback((ctx: AssistReqCtx) => {
    const cfg = configRef.current;
    if (!cfg || thinkingRef.current) return;
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setThinking(true); thinkingRef.current = true;
    setStillWorking(false);
    setLiveMessage(`${BRAND} is making that change…`);
    const slow = setTimeout(() => { if (abortRef.current === ctrl) setStillWorking(true); }, STILL_WORKING_MS);
    api
      .assistWebsite(
        {
          instruction: ctx.instruction,
          scope: ctx.scope != null ? { section_index: ctx.scope } : undefined,
          config: cfg,
          prev_question: ctx.prevQuestion || undefined,
        },
        ctrl.signal,
      )
      .then((res) => { if (!ctrl.signal.aborted) handle(res, ctx); })
      .catch((err) => { if (!ctrl.signal.aborted) push({ id: uid(), role: "error", message: friendlyError(err), ctx }); })
      .finally(() => {
        clearTimeout(slow);
        if (abortRef.current === ctrl) {
          abortRef.current = null;
          setThinking(false); thinkingRef.current = false;
          setStillWorking(false);
        }
      });
  }, [handle]);

  const send = useCallback((raw: string) => {
    const instruction = raw.trim().slice(0, MAX_LEN);
    if (!instruction || thinkingRef.current) return;
    const ctx: AssistReqCtx = { instruction, scope: scopeRef.current, prevQuestion: pendingClarifyRef.current };
    pendingClarifyRef.current = null; // consumed by this turn
    push({ id: uid(), role: "owner", text: instruction });
    run(ctx);
  }, [run]);

  const cancel = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    setThinking(false); thinkingRef.current = false;
    setStillWorking(false);
    push({ id: uid(), role: "note", text: "Stopped." });
    setLiveMessage("Stopped.");
  }, []);

  // Retry a failed turn — re-runs the SAME request; the owner bubble is already there.
  const retry = useCallback((ctx: AssistReqCtx) => { run(ctx); }, [run]);

  // Try again — a do-over: undo the applied change, then re-run the same instruction
  // from the reverted draft (the timeout lets the undo commit so run() reads it).
  const tryAgain = useCallback((ctx: AssistReqCtx) => {
    if (thinkingRef.current) return;
    onUndoRef.current();
    push({ id: uid(), role: "owner", text: ctx.instruction });
    setTimeout(() => run({ instruction: ctx.instruction, scope: ctx.scope, prevQuestion: null }), 0);
  }, [run]);

  const addSuggestion = useCallback((messageId: string, type: string) => {
    onAddRef.current(type); // === the editor's existing addSection(type)
    setMessages((prev) =>
      prev.map((m) => (m.id === messageId && m.role === "suggest" && !m.added.includes(type) ? { ...m, added: [...m.added, type] } : m)),
    );
  }, []);

  return { messages, thinking, stillWorking, liveMessage, send, cancel, retry, tryAgain, addSuggestion };
}
