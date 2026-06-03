"use client";

import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import { api, type TestMessage, type TestTurn } from "@/lib/api";

// A turn shown in the test thread. User turns are plain text; bot turns carry
// the typed messages the engine produced (text/image/buttons/list/notify).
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

  // send a message; `interactive` is true when the user tapped a button/list
  // option (mirrors a real WhatsApp tap so the bot advances the flow).
  const send = async (textArg?: string, interactive = false) => {
    const text = (textArg ?? input).trim();
    if (!text || sending) return;
    setError(null);
    setSending(true);
    // Flatten the thread so far into the history the engine expects.
    const history: TestTurn[] = turns.flatMap((t): TestTurn[] =>
      t.role === "user"
        ? [{ role: "user", text: t.text }]
        : t.messages
            // notify messages are internal staff signals, never shown to the
            // customer — keep them out of the model's view of its own replies.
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
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-lg font-semibold">Test chat</h2>
          <p className="text-sm text-neutral-500">
            Try your bot here — it runs the real engine (templates, AI, product
            recommendations). Nothing is sent to WhatsApp and this isn&apos;t saved.
          </p>
        </div>
        {turns.length > 0 && (
          <button
            onClick={() => setTurns([])}
            className="rounded-lg border border-neutral-300 px-3 py-1.5 text-sm hover:bg-neutral-100"
          >
            Reset
          </button>
        )}
      </div>

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
          {error}
        </div>
      )}

      <div className="flex min-h-[55vh] flex-col rounded-xl border border-neutral-200 bg-[#efeae2]">
        <div className="flex-1 space-y-2 overflow-auto p-4">
          {turns.length === 0 && (
            <p className="mt-8 text-center text-sm text-neutral-500">
              Say hi 👋 or ask about a product to see how your bot responds.
            </p>
          )}
          {turns.map((t, i) =>
            t.role === "user" ? (
              <Bubble key={i} side="right">
                {t.text}
              </Bubble>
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
              <span className="text-neutral-400">typing…</span>
            </Bubble>
          )}
          <div ref={endRef} />
        </div>

        <div className="flex items-end gap-2 border-t border-neutral-200 bg-white p-3">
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
            className="max-h-32 flex-1 resize-none rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none"
          />
          <button
            onClick={() => send()}
            disabled={sending || !input.trim()}
            className="shrink-0 rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
          >
            {sending ? "…" : "Send"}
          </button>
        </div>
      </div>
    </div>
  );
}

function Bubble({
  side,
  children,
}: {
  side: "left" | "right";
  children: React.ReactNode;
}) {
  return (
    <div className={`flex ${side === "right" ? "justify-end" : "justify-start"}`}>
      <div
        className={`max-w-[75%] whitespace-pre-wrap rounded-lg px-3 py-2 text-sm shadow-sm ${
          side === "right" ? "bg-[#d9fdd3]" : "bg-white"
        }`}
      >
        {children}
      </div>
    </div>
  );
}

// BotTurn renders each typed message the engine produced. Buttons/list options
// are tappable — clicking one sends it as the next (interactive) message, just
// like a customer tapping it on WhatsApp.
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
              <div className="rounded-full bg-amber-100 px-3 py-1 text-[11px] text-amber-800">
                🔔 internal: flagged {m.kind || "event"}
                {m.note ? ` — ${m.note}` : ""} (not sent to the customer)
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
                onError={(e) => {
                  // Some shop CDNs block cross-origin/hotlinked loads — hide the
                  // broken image; the caption below still shows the details.
                  e.currentTarget.style.display = "none";
                }}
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
                    className="rounded-full border border-[#25D366]/40 bg-[#25D366]/10 px-2.5 py-1 text-xs font-medium text-[#1ebe5b] transition hover:bg-[#25D366]/20 disabled:opacity-50"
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
