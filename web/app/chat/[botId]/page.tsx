"use client";

import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import { api, type TestMessage } from "@/lib/api";

type Turn = { role: "user"; text: string } | { role: "bot"; messages: TestMessage[] };

export default function PublicChat() {
  const { botId } = useParams<{ botId: string }>();
  const [name, setName] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const sessionRef = useRef<string>("");
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    sessionRef.current = localStorage.getItem(`wabot_session_${botId}`) || "";
    api.publicBotInfo(botId).then((info) => {
      if (info) setName(info.name);
      else setNotFound(true);
    });
  }, [botId]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "end" });
  }, [turns, sending]);

  const send = async (textArg?: string) => {
    const text = (textArg ?? input).trim();
    if (!text || sending) return;
    setSending(true);
    setTurns((c) => [...c, { role: "user", text }]);
    if (textArg === undefined) setInput("");
    try {
      const res = await api.publicChat(botId, text, sessionRef.current);
      if (res.session) {
        sessionRef.current = res.session;
        localStorage.setItem(`wabot_session_${botId}`, res.session);
      }
      setTurns((c) => [...c, { role: "bot", messages: res.messages }]);
    } catch {
      setTurns((c) => [
        ...c,
        { role: "bot", messages: [{ type: "text", text: "Sorry, something went wrong. Please try again." }] },
      ]);
    } finally {
      setSending(false);
    }
  };

  if (notFound) {
    return (
      <div className="flex h-screen items-center justify-center bg-neutral-50 text-sm text-neutral-500">
        This chat isn&apos;t available.
      </div>
    );
  }

  return (
    <div className="flex h-screen flex-col bg-[#efeae2]">
      <div className="flex items-center gap-2 border-b border-black/5 bg-[#25D366] px-4 py-3 text-white">
        <span className="grid h-7 w-7 place-items-center rounded-full bg-white/20">💬</span>
        <span className="font-semibold">{name ?? "Chat"}</span>
      </div>

      <div className="flex-1 space-y-2 overflow-auto p-4">
        {turns.length === 0 && (
          <p className="mt-8 text-center text-sm text-neutral-500">
            👋 Say hi to start chatting.
          </p>
        )}
        {turns.map((t, i) =>
          t.role === "user" ? (
            <Bubble key={i} side="right">{t.text}</Bubble>
          ) : (
            <BotTurn key={i} messages={t.messages} onOption={(o) => send(o)} disabled={sending} />
          ),
        )}
        {sending && <Bubble side="left"><span className="text-neutral-400">typing…</span></Bubble>}
        <div ref={endRef} />
      </div>

      <div className="flex items-end gap-2 border-t border-black/5 bg-white p-3">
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
          placeholder="Type a message…"
          className="max-h-32 flex-1 resize-none rounded-lg border border-neutral-300 px-3 py-2 text-sm focus:border-[#25D366] focus:outline-none"
        />
        <button
          onClick={() => send()}
          disabled={sending || !input.trim()}
          className="shrink-0 rounded-lg bg-[#25D366] px-4 py-2 text-sm font-medium text-white hover:bg-[#1ebe5b] disabled:opacity-50"
        >
          Send
        </button>
      </div>
    </div>
  );
}

function Bubble({ side, children }: { side: "left" | "right"; children: React.ReactNode }) {
  return (
    <div className={`flex ${side === "right" ? "justify-end" : "justify-start"}`}>
      <div
        className={`max-w-[80%] whitespace-pre-wrap rounded-lg px-3 py-2 text-sm shadow-sm ${
          side === "right" ? "bg-[#d9fdd3]" : "bg-white"
        }`}
      >
        {children}
      </div>
    </div>
  );
}

// Linkify plain https URLs in bot text (templates carry links as plain text —
// WhatsApp auto-links them; the web bubble needs this to match).
function Linkified({ text }: { text?: string }) {
  if (!text) return null;
  return (
    <>
      {text.split(/(https?:\/\/[^\s]+)/g).map((part, i) =>
        /^https?:\/\//.test(part) ? (
          <a
            key={i}
            href={part}
            target="_blank"
            rel="noopener noreferrer"
            className="break-all font-medium text-[#1ebe5b] underline"
          >
            {part}
          </a>
        ) : (
          part
        ),
      )}
    </>
  );
}

function BotTurn({
  messages,
  onOption,
  disabled,
}: {
  messages: TestMessage[];
  onOption: (o: string) => void;
  disabled?: boolean;
}) {
  return (
    <>
      {messages.map((m, i) => {
        if (m.type === "notify") return null; // internal — never shown to visitors
        return (
          <Bubble key={i} side="left">
            {m.image && (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={m.image}
                alt=""
                className="mb-1 max-h-48 rounded-lg object-cover"
                onError={(e) => (e.currentTarget.style.display = "none")}
              />
            )}
            <Linkified text={m.text} />
            {m.options && m.options.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {m.options.map((o, j) => (
                  <button
                    key={j}
                    type="button"
                    onClick={() => onOption(o)}
                    disabled={disabled}
                    className="rounded-full border border-[#25D366]/40 bg-[#25D366]/10 px-2.5 py-1 text-xs font-medium text-[#1ebe5b] hover:bg-[#25D366]/20 disabled:opacity-50"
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
