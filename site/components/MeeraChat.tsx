"use client";

import { useEffect, useRef, useState } from "react";
import { API_BASE, ASSISTANT_BOT_ID, SUPPORT_EMAIL } from "@/lib/config";
import Meera from "@/components/Meera";

type Msg = { type: string; text?: string; image?: string; options?: string[] };
type Turn = { role: "user"; text: string } | { role: "bot"; msgs: Msg[] };

const SUGGESTIONS = ["What is SmartSeller?", "How much does it cost?", "How do I get started?"];

// MeeraChat — the on-site assistant panel. Talks to the public chat API of the
// SmartSeller assistant bot (lives in the smartseller.service CRM). On-brand purple,
// suggested questions, and a graceful notice if the bot isn't connected yet.
export default function MeeraChat({ onClose }: { onClose: () => void }) {
  const [turns, setTurns] = useState<Turn[]>([]);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const sessionRef = useRef("");
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    sessionRef.current = localStorage.getItem("ss_assistant_session") || "";
  }, []);
  useEffect(() => {
    endRef.current?.scrollIntoView({ block: "end" });
  }, [turns, sending]);

  const send = async (textArg?: string) => {
    const text = (textArg ?? input).trim();
    if (!text || sending || !ASSISTANT_BOT_ID) return;
    setSending(true);
    setTurns((c) => [...c, { role: "user", text }]);
    if (textArg === undefined) setInput("");
    try {
      const r = await fetch(`${API_BASE}/public/chat/${ASSISTANT_BOT_ID}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text, session: sessionRef.current }),
      });
      if (!r.ok) throw new Error(`HTTP ${r.status}`);
      const data = (await r.json()) as { session?: string; messages?: Msg[] };
      if (data.session) {
        sessionRef.current = data.session;
        localStorage.setItem("ss_assistant_session", data.session);
      }
      setTurns((c) => [...c, { role: "bot", msgs: data.messages ?? [] }]);
    } catch {
      setTurns((c) => [
        ...c,
        { role: "bot", msgs: [{ type: "text", text: `Sorry, I couldn't reach the assistant. Email us at ${SUPPORT_EMAIL} and we'll help right away.` }] },
      ]);
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="pointer-events-auto flex h-[28rem] w-[20rem] max-w-[calc(100vw-1.5rem)] flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl">
      {/* header */}
      <div className="flex items-center gap-2.5 px-4 py-3" style={{ background: "linear-gradient(135deg,#5448d9,#7b42e5)" }}>
        <span className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-white/15">
          <Meera variant="face" mood="thriving" className="h-8 w-8" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-bold text-white">Ask Meera</p>
          <p className="flex items-center gap-1 text-[11px] text-white/80">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-300" /> SmartSeller assistant
          </p>
        </div>
        <button onClick={onClose} aria-label="Close chat" className="grid h-7 w-7 place-items-center rounded-full text-white/80 hover:bg-white/15">✕</button>
      </div>

      {/* messages */}
      <div className="flex-1 space-y-2 overflow-auto bg-slate-50 p-3">
        {turns.length === 0 && (
          <div className="space-y-3 pt-2">
            <Bubble side="left">Hi! 👋 I&apos;m Meera. Ask me anything about SmartSeller.</Bubble>
            <div className="flex flex-wrap gap-1.5">
              {SUGGESTIONS.map((s) => (
                <button key={s} onClick={() => send(s)} className="rounded-full border border-[#5448d9]/30 bg-[#5448d9]/10 px-2.5 py-1 text-xs font-medium text-[#5448d9] hover:bg-[#5448d9]/20">{s}</button>
              ))}
            </div>
          </div>
        )}
        {turns.map((t, i) =>
          t.role === "user" ? (
            <Bubble key={i} side="right">{t.text}</Bubble>
          ) : (
            <BotTurn key={i} msgs={t.msgs} onOption={(o) => send(o)} disabled={sending} />
          ),
        )}
        {sending && <Bubble side="left"><span className="text-slate-400">typing…</span></Bubble>}
        <div ref={endRef} />
      </div>

      {/* input */}
      <div className="flex items-end gap-2 border-t border-slate-200 bg-white p-2.5">
        <textarea
          rows={1}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(); } }}
          placeholder="Type your question…"
          className="max-h-24 flex-1 resize-none rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-[#5448d9]"
        />
        <button onClick={() => send()} disabled={sending || !input.trim()} className="shrink-0 rounded-xl px-3.5 py-2 text-sm font-semibold text-white disabled:opacity-50" style={{ background: "linear-gradient(135deg,#5448d9,#7b42e5)" }}>Send</button>
      </div>
    </div>
  );
}

function Bubble({ side, children }: { side: "left" | "right"; children: React.ReactNode }) {
  return (
    <div className={`flex ${side === "right" ? "justify-end" : "justify-start"}`}>
      <div className={`max-w-[85%] whitespace-pre-wrap rounded-2xl px-3 py-2 text-sm shadow-sm ${side === "right" ? "rounded-br-none bg-[#5448d9] text-white" : "rounded-bl-none bg-white text-slate-700"}`}>{children}</div>
    </div>
  );
}

// Linkify plain https URLs in bot text (templates carry signup/demo links as
// plain text — WhatsApp auto-links them; the web bubble needs this to match).
function Linkified({ text }: { text?: string }) {
  if (!text) return null;
  return (
    <>
      {text.split(/(https?:\/\/[^\s]+)/g).map((part, i) =>
        /^https?:\/\//.test(part) ? (
          <a key={i} href={part} target="_blank" rel="noopener noreferrer" className="break-all font-medium text-[#5448d9] underline">
            {part}
          </a>
        ) : (
          part
        ),
      )}
    </>
  );
}

function BotTurn({ msgs, onOption, disabled }: { msgs: Msg[]; onOption: (o: string) => void; disabled?: boolean }) {
  return (
    <>
      {msgs.map((m, i) => {
        if (m.type === "notify") return null;
        return (
          <Bubble key={i} side="left">
            {m.image && (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={m.image} alt="" className="mb-1 max-h-44 rounded-lg object-cover" onError={(e) => (e.currentTarget.style.display = "none")} />
            )}
            <Linkified text={m.text} />
            {m.options && m.options.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {m.options.map((o, j) => (
                  <button key={j} type="button" onClick={() => onOption(o)} disabled={disabled} className="rounded-full border border-[#5448d9]/30 bg-[#5448d9]/10 px-2.5 py-1 text-xs font-medium text-[#5448d9] hover:bg-[#5448d9]/20 disabled:opacity-50">{o}</button>
                ))}
              </div>
            )}
          </Bubble>
        );
      })}
    </>
  );
}
