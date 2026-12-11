"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { api, type AssistantLink } from "@/lib/api";
import { FLOAT_ABOVE_PILL_CLS, FLOAT_BOTTOM_CLS, floatHideCls, FLOATING_PROPS, OPEN_MEERA_EVENT, PET_MEERA_CLS, useHideOnScrollDown } from "@/lib/floating";
import { useVertical } from "@/components/VerticalProvider";
import SimpleMarkdown from "@/components/SimpleMarkdown";

// Meera inside the CRM — a read-only helper that explains what's going on with the
// owner's WhatsApp bot and how to do things, in English, Hindi or Hinglish
// (docs/plans/CRM_ASSISTANT_PLAN.md §4). She never changes anything herself: her
// answers carry deep-link buttons the owner clicks. The chat lives in sessionStorage.

type Msg = { role: "user" | "assistant"; text: string; links?: AssistantLink[] };

const STORE_KEY = "meera-crm-chat";
const MAX_KEEP = 30;

// Pet mode: only things that work today and that Meera's pet knowledge covers
// (internal/assistant/kb_pets.md: counter bill, receipts, reminders consent).
const PET_SUGGESTIONS = ["Bill kaise banaun?", "Receipt WhatsApp pe kaise jaati hai?", "Reminder ke liye haan kaise lein?"];

// Suggested questions change with the page the owner is on.
function suggestions(path: string, isPet: boolean): string[] {
  if (isPet && !path.includes("/chats") && !path.startsWith("/broadcasts")) return PET_SUGGESTIONS;
  if (path.startsWith("/broadcasts")) return ["Broadcast kaise bhejun?", "Why was my template rejected?", "Kitne messages bache hain?"];
  if (path.includes("/chats")) return ["Kaun reply ka wait kar raha hai?", "How do I reply with a photo?", "Bot ne kyun reply nahi kiya?"];
  if (path.startsWith("/billing")) return ["Which plan is best for me?", "Kitne messages bache hain?", "How do I add more messages?"];
  if (path.startsWith("/products")) return ["How do I add products fast?", "Bot price galat bata raha hai?", "Can I upload a price list photo?"];
  if (path.includes("/settings")) return ["How do I connect my WhatsApp number?", "How do I teach the bot an answer?", "Draft aur Publish kya hai?"];
  return ["Mera bot reply kyun nahi kar raha?", "Aaj mujhe kya karna chahiye?", "How do I go live?"];
}

export default function MeeraAssistant() {
  const pathname = usePathname() || "/";
  const scrollHidden = useHideOnScrollDown();
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const { isPet } = useVertical();
  const [msgs, setMsgs] = useState<Msg[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);

  // The pet mobile top bar opens Meera from its own button.
  useEffect(() => {
    const show = () => setOpen(true);
    window.addEventListener(OPEN_MEERA_EVENT, show);
    return () => window.removeEventListener(OPEN_MEERA_EVENT, show);
  }, []);

  useEffect(() => {
    try {
      const saved = sessionStorage.getItem(STORE_KEY);
      if (saved) setMsgs(JSON.parse(saved) as Msg[]);
    } catch {
      /* ignore */
    }
  }, []);
  useEffect(() => {
    try {
      sessionStorage.setItem(STORE_KEY, JSON.stringify(msgs.slice(-MAX_KEEP)));
    } catch {
      /* ignore */
    }
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [msgs, open]);

  const ask = async (text: string) => {
    const q = text.trim();
    if (!q || busy) return;
    const history = msgs.slice(-10).map((m) => ({ role: m.role, text: m.text }));
    setMsgs((m) => [...m, { role: "user", text: q }]);
    setInput("");
    setBusy(true);
    try {
      const r = await api.assistantChat(q, history, pathname);
      setMsgs((m) => [...m, { role: "assistant", text: r.text, links: r.links }]);
    } catch (e) {
      setMsgs((m) => [...m, { role: "assistant", text: (e as Error).message || "Sorry, I couldn't answer just now." }]);
    } finally {
      setBusy(false);
    }
  };

  const go = (href: string) => {
    router.push(href);
    if (typeof window !== "undefined" && window.innerWidth < 640) setOpen(false);
  };

  return (
    <>
      {!open && (
        <button
          {...FLOATING_PROPS}
          onClick={() => setOpen(true)}
          aria-label="Ask Meera for help"
          className={`fixed z-[36] flex h-11 items-center gap-2 rounded-full px-2.5 text-sm font-semibold text-white shadow-lg transition-all duration-200 hover:opacity-90 sm:pl-3 sm:pr-4 ${
            isPet
              ? PET_MEERA_CLS
              : `right-4 ${FLOAT_BOTTOM_CLS} ${FLOAT_ABOVE_PILL_CLS} [body:has(#setup-guide-pill)_&]:right-[6.75rem] sm:[body:has(#setup-guide-pill)_&]:right-4`
          } ${floatHideCls(scrollHidden)}`}
          // Standard CRM: bottom-right on every page, beside the Setup guide pill on phones
          // (one compact row), above it from sm up (#setup-guide-pill = SETUP_PILL_ID).
          // Pet mode: lg+ only, beside the pill (below lg it lives in the mobile top bar).
          style={{ backgroundColor: "var(--brand)" }}
        >
          <span aria-hidden className="grid h-6 w-6 place-items-center rounded-full bg-white/20 text-sm">M</span>
          <span className="hidden sm:inline">Ask Meera</span>
        </button>
      )}

      {open && (
        <div
          role="dialog"
          aria-label="Meera — SmartSeller help"
          className="fixed inset-x-2 bottom-[max(0.5rem,env(safe-area-inset-bottom))] z-[90] flex max-h-[80dvh] flex-col overflow-hidden rounded-2xl shadow-2xl sm:inset-x-auto sm:right-4 sm:bottom-4 sm:w-[380px]"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="flex items-center justify-between py-2 pl-4 pr-2" style={{ borderBottom: "1px solid var(--border)" }}>
            <div>
              <p className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Meera</p>
              <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Your SmartSeller helper · English, हिंदी, Hinglish</p>
            </div>
            <div className="flex items-center gap-1">
              {msgs.length > 0 && (
                <button
                  onClick={() => setMsgs([])}
                  className="btn btn-ghost btn-sm text-xs"
                  style={{ color: "var(--text-muted)" }}
                >
                  Clear
                </button>
              )}
              <button onClick={() => setOpen(false)} aria-label="Close" className="grid h-11 w-11 place-items-center rounded-full text-lg leading-none transition-colors hover:bg-(--bg-hover)" style={{ color: "var(--text-muted)" }}>
                ×
              </button>
            </div>
          </div>

          <div className="flex-1 space-y-3 overflow-y-auto px-4 py-3">
            {msgs.length === 0 && (
              <div className="space-y-3">
                <p className="text-sm" style={{ color: "var(--text-secondary)" }}>
                  Namaste! 👋 I can check what&apos;s happening with your WhatsApp bot and show you how to do anything here. Ask me in English, Hindi or Hinglish.
                </p>
                <div className="flex flex-wrap gap-2">
                  {suggestions(pathname, isPet).map((s) => (
                    <button
                      key={s}
                      onClick={() => ask(s)}
                      className="min-h-11 rounded-full px-3 py-1.5 text-xs font-medium transition-all hover:opacity-80 sm:min-h-0"
                      style={{ backgroundColor: "var(--brand-soft)", color: "var(--text-primary)" }}
                    >
                      {s}
                    </button>
                  ))}
                </div>
              </div>
            )}
            {msgs.map((m, i) => (
              <div key={i} className={m.role === "user" ? "flex justify-end" : "flex justify-start"}>
                <div
                  className={`max-w-[85%] rounded-2xl px-3 py-2 text-sm ${m.role === "user" ? "whitespace-pre-wrap" : ""}`}
                  style={
                    m.role === "user"
                      ? { backgroundColor: "var(--brand)", color: "#fff" }
                      : { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border-soft)" }
                  }
                >
                  {m.role === "assistant" ? <SimpleMarkdown text={m.text} /> : m.text}
                  {m.links && m.links.length > 0 && (
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {m.links.map((l) => (
                        <button
                          key={l.href + l.label}
                          onClick={() => go(l.href)}
                          className="min-h-11 rounded-lg px-2.5 py-1 text-xs font-semibold sm:min-h-0"
                          style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)" }}
                        >
                          {l.label} →
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            ))}
            {busy && (
              <p className="text-xs" style={{ color: "var(--text-muted)" }}>
                Meera is checking…
              </p>
            )}
            <div ref={endRef} />
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              void ask(input);
            }}
            className="flex items-end gap-2 px-3 py-3"
            style={{ borderTop: "1px solid var(--border)" }}
          >
            <textarea
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void ask(input);
                }
              }}
              rows={1}
              maxLength={1000}
              placeholder="Ask anything…"
              aria-label="Ask Meera anything, e.g. bot reply kyun nahi kar raha?"
              className="max-h-28 min-h-11 flex-1 resize-none rounded-xl px-3 py-2.5 text-sm focus:outline-none"
              style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
            />
            <button
              type="submit"
              disabled={busy || !input.trim()}
              className="btn btn-primary px-3"
            >
              Send
            </button>
          </form>
        </div>
      )}
    </>
  );
}
