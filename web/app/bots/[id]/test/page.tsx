"use client";

import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import { api, type TestMessage, type TestTurn } from "@/lib/api";
import WatchHowChip from "@/components/onboarding/WatchHowChip";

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
      const { messages } = await api.testMessage(id, text, history, interactive);
      setTurns((cur) => [...cur, { role: "bot", messages }]);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="text-sm" style={{ color: "var(--text-muted)" }}>
            Try your bot here — it runs the real AI engine. Nothing is sent to WhatsApp and nothing is saved.
          </p>
          <WatchHowChip step="test" className="mt-2" />
        </div>
        {turns.length > 0 && (
          <button
            onClick={() => setTurns([])}
            className="shrink-0 rounded-xl px-3 py-1.5 text-sm font-medium transition-all"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Reset
          </button>
        )}
      </div>

      {error && (
        <div
          className="rounded-xl px-4 py-3 text-sm text-red-300"
          style={{ backgroundColor: "rgba(248,113,113,0.1)", border: "1px solid rgba(248,113,113,0.2)" }}
        >
          {error}
        </div>
      )}

      {/* WhatsApp-style dark chat window */}
      <div
        className="flex flex-col rounded-2xl overflow-hidden"
        style={{ minHeight: "55vh", border: "1px solid var(--border)" }}
      >
        <div
          className="flex-1 overflow-auto p-4 space-y-2"
          style={{ backgroundColor: "#0B141A", minHeight: "50vh" }}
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

        <div
          className="flex items-end gap-2 p-3"
          style={{ backgroundColor: "#0B141A", borderTop: "1px solid #2A2440" }}
        >
          <textarea
            rows={1}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                send();
              }
            }}
            placeholder="Message your bot as a customer…"
            className="max-h-32 flex-1 resize-none rounded-xl px-3 py-2 text-sm focus:outline-none"
            style={{ backgroundColor: "#2A3942", color: "#ffffff", border: "1px solid #2A2440" }}
          />
          <button
            onClick={() => send()}
            disabled={sending || !input.trim()}
            className="min-h-11 shrink-0 rounded-xl px-4 py-2 text-sm font-semibold text-white transition-all disabled:opacity-40 sm:min-h-0"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {sending ? "…" : "Send"}
          </button>
        </div>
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
  return (
    <>
      {messages.map((m, i) => {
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
                    className="rounded-full px-2.5 py-1 text-xs font-semibold transition-all disabled:opacity-50"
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
