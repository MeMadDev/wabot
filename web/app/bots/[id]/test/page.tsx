"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { api, type TestMessage, type TestTurn } from "@/lib/api";
import WatchHowChip from "@/components/onboarding/WatchHowChip";
import Alert from "@/components/Alert";
import PhoneOverlay, { useAutoGrow, useBelowLg } from "../PhoneOverlay";

type Turn =
  | { role: "user"; text: string }
  | { role: "bot"; messages: TestMessage[] };

export default function TestChat() {
  const { id } = useParams<{ id: string }>();
  const [turns, setTurns] = useState<Turn[]>([]);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  useAutoGrow(inputRef, input);
  // Below lg the test chat is a full-screen view with its own back button.
  const belowLg = useBelowLg();
  const router = useRouter();
  const leave = () => {
    if (window.history.length > 1) router.back();
    else router.push(`/bots/${id}`);
  };

  // Draft testing (#7): `?draft=1` from the behaviour editor's "Test draft" button
  // asks to run the unpublished draft. We only show the banner + toggle when a draft
  // actually exists; otherwise we silently test live.
  const [wantDraft, setWantDraft] = useState(false);
  const [hasDraft, setHasDraft] = useState(false);
  const [segment, setSegment] = useState<"draft" | "live">("draft");

  useEffect(() => {
    let want = false;
    try { want = new URLSearchParams(window.location.search).get("draft") === "1"; } catch { /* ignore */ }
    setWantDraft(want);
    api.getBot(id).then((b) => setHasDraft(!!b.has_draft)).catch(() => {});
  }, [id]);

  const showDraftUI = wantDraft && hasDraft;
  // Omitted from the normal tab? No — the normal Test tab must always test LIVE even
  // when a draft exists (else the backend default would silently run the draft).
  const useDraft = showDraftUI ? segment === "draft" : false;

  const switchSegment = (next: "draft" | "live") => {
    if (next === segment) return;
    setSegment(next);
    setTurns([]);
    setError(null);
  };

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [turns, sending]);

  const send = async (textArg?: string, interactive = false) => {
    const text = (textArg ?? input).trim();
    if (!text || sending) return;
    setError(null);
    setSending(true);
    const history: TestTurn[] = turns.flatMap((t): TestTurn[] =>
      t.role === "user"
        ? [{ role: "user", text: t.text }]
        : t.messages
            .filter((m) => m.type !== "notify")
            .map((m) => m.text || "")
            .filter(Boolean)
            .map((text): TestTurn => ({ role: "assistant", text })),
    );
    setTurns((cur) => [...cur, { role: "user", text }]);
    if (textArg === undefined) setInput("");
    try {
      const { messages } = await api.testMessage(id, text, history, interactive, useDraft);
      setTurns((cur) => [...cur, { role: "bot", messages }]);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSending(false);
    }
  };

  const resetBtn = turns.length > 0 && (
    <button
      onClick={() => setTurns([])}
      className="min-h-11 shrink-0 rounded-xl px-3 py-1.5 text-sm font-medium transition-all sm:min-h-0"
      style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
    >
      Reset
    </button>
  );

  const draftBanner = showDraftUI && (
    <Alert variant="warning" role="status">
      <div className="flex flex-col gap-2.5 sm:flex-row sm:items-center sm:justify-between">
        <span>You&apos;re testing your draft — these changes aren&apos;t live yet.</span>
        <div
          role="group"
          aria-label="Test which version"
          className="inline-flex shrink-0 rounded-lg p-0.5"
          style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
        >
          {(["draft", "live"] as const).map((seg) => {
            const active = segment === seg;
            return (
              <button
                key={seg}
                type="button"
                aria-pressed={active}
                onClick={() => switchSegment(seg)}
                className={`min-h-11 rounded-md px-3 text-xs font-semibold capitalize transition-all ${active ? "text-white" : ""}`}
                style={
                  active
                    ? { backgroundColor: "var(--brand)" }
                    : { backgroundColor: "transparent", color: "var(--text-secondary)" }
                }
              >
                {seg}
              </button>
            );
          })}
        </div>
      </div>
    </Alert>
  );

  const errorBanner = error && <Alert variant="error" role="alert">{error}</Alert>;

  const thread = (
    <div
      className="flex-1 overflow-auto p-4 space-y-2"
      style={{ backgroundColor: "#0B141A", minHeight: belowLg ? 0 : "50vh" }}
    >
      {turns.length === 0 && (
        <p className="mt-12 text-center text-sm" style={{ color: "#8d9fa8" }}>
          Say hi 👋 or ask about a product to see how your bot responds.
        </p>
      )}
      {turns.map((t, i) =>
        t.role === "user" ? (
          <Bubble key={i} side="right">{t.text}</Bubble>
        ) : (
          <BotTurn
            key={i}
            messages={t.messages}
            onOption={(o) => send(o, true)}
            disabled={sending}
          />
        ),
      )}
      {sending && (
        <Bubble side="left">
          <span style={{ color: "#8d9fa8" }}>typing…</span>
        </Bubble>
      )}
      <div ref={endRef} />
    </div>
  );

  const composer = (
    <div
      className="flex items-end gap-2 p-3"
      style={{
        backgroundColor: "#0B141A",
        borderTop: "1px solid #2A2440",
        paddingBottom: belowLg ? "max(0.75rem, env(safe-area-inset-bottom))" : undefined,
      }}
    >
      <textarea
        ref={inputRef}
        maxLength={1000}
        rows={1}
        value={input}
        onChange={(e) => setInput(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.shiftKey) {
            e.preventDefault();
            send();
          }
        }}
        placeholder={belowLg ? "Message as a customer" : "Type as a customer…"}
        aria-label="Message as a customer"
        className="max-h-32 min-h-11 flex-1 resize-none rounded-xl px-3 py-2.5 text-sm focus:outline-none"
        style={{ backgroundColor: "#2A3942", color: "#ffffff", border: "1px solid #2A2440" }}
      />
      <button
        onClick={() => send()}
        disabled={sending || !input.trim()}
        className="min-h-11 shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-40"
        style={{ backgroundColor: "var(--brand)" }}
      >
        {sending ? "…" : "Send"}
      </button>
    </div>
  );

  if (belowLg) {
    return (
      <PhoneOverlay label="Test your bot" style={{ backgroundColor: "var(--bg-app)" }}>
        <div
          className="flex items-center gap-1.5 py-2 pl-1 pr-3"
          style={{
            backgroundColor: "var(--bg-card)",
            borderBottom: "1px solid var(--border)",
            paddingTop: "max(0.5rem, env(safe-area-inset-top))",
          }}
        >
          <button
            type="button"
            onClick={leave}
            aria-label="Back"
            className="grid h-11 w-11 shrink-0 place-items-center rounded-lg transition-colors hover:bg-[var(--bg-hover)]"
            style={{ color: "var(--text-secondary)" }}
          >
            <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2} aria-hidden>
              <path strokeLinecap="round" strokeLinejoin="round" d="M15 19l-7-7 7-7" />
            </svg>
          </button>
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-semibold" style={{ color: "var(--text-primary)" }}>Test your bot</div>
            <div className="truncate text-[11px]" style={{ color: "var(--text-muted)" }}>Nothing is sent to WhatsApp or saved</div>
          </div>
          {resetBtn}
        </div>
        {(draftBanner || errorBanner) && (
          <div className="space-y-2 p-2" style={{ backgroundColor: "var(--bg-app)" }}>
            {draftBanner}
            {errorBanner}
          </div>
        )}
        {thread}
        {composer}
      </PhoneOverlay>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Try your bot here — it runs the real AI engine. Nothing is sent to WhatsApp and nothing is saved.
          </p>
          <WatchHowChip step="test" className="mt-2" />
        </div>
        {resetBtn}
      </div>

      {draftBanner}
      {errorBanner}

      {/* WhatsApp-style dark chat window */}
      <div
        className="flex flex-col rounded-2xl overflow-hidden"
        style={{ minHeight: "55vh", border: "1px solid var(--border)" }}
      >
        {thread}
        {composer}
      </div>
    </div>
  );
}

function Bubble({ side, children }: { side: "left" | "right"; children: React.ReactNode }) {
  return (
    <div className={`flex ${side === "right" ? "justify-end" : "justify-start"}`}>
      <div
        className="max-w-[75%] whitespace-pre-wrap rounded-xl px-3 py-2 text-sm"
        style={{ backgroundColor: side === "right" ? "#005C4B" : "#202C33", color: "#ffffff" }}
      >
        {children}
      </div>
    </div>
  );
}

function BotTurn({
  messages,
  onOption,
  disabled,
}: {
  messages: TestMessage[];
  onOption: (option: string) => void;
  disabled?: boolean;
}) {
  const { id: botId } = useParams<{ id: string }>();
  return (
    <>
      {messages.map((m, i) => {
        if (m.type === "notify" && m.kind === "unanswered") {
          return (
            <div key={i} className="flex justify-center">
              <div className="rounded-full px-3 py-1 text-[11px]" style={{ backgroundColor: "var(--warn-soft)", color: "var(--warn)" }}>
                ❓ The bot didn&apos;t know this{m.note ? `: ${m.note.trim().replace(/[.!?…\s]+$/u, "")}` : ""}.{" "}
                <Link href={`/bots/${botId}/teach`} className="underline">Teach your bot</Link>
              </div>
            </div>
          );
        }
        if (m.type === "notify") {
          return (
            <div key={i} className="flex justify-center">
              <div
                className="rounded-full px-3 py-1 text-[11px]"
                style={{ backgroundColor: "rgba(84, 72, 217,0.12)", color: "#5448d9" }}
              >
                🔔 internal: flagged {m.kind || "event"}{m.note ? ` — ${m.note}` : ""} (not sent to customer)
              </div>
            </div>
          );
        }
        return (
          <Bubble key={i} side="left">
            {m.image && (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={m.image}
                alt=""
                className="mb-1 max-h-48 rounded-lg object-cover"
                onError={(e) => { e.currentTarget.style.display = "none"; }}
              />
            )}
            {m.text}
            {m.options && m.options.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {m.options.map((o, j) => (
                  <button
                    key={j}
                    type="button"
                    onClick={() => onOption(o)}
                    disabled={disabled}
                    className="min-h-11 rounded-full px-3 py-1 text-xs font-semibold transition-all disabled:opacity-50 sm:min-h-0"
                    style={{ backgroundColor: "rgba(37,211,102,0.12)", color: "#25D366", border: "1px solid rgba(37,211,102,0.25)" }}
                  >
                    {o}
                  </button>
                ))}
              </div>
            )}
          </Bubble>
        );
      })}
    </>
  );
}
