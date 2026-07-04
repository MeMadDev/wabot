"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import PhoneFrame from "./PhoneFrame";
import type { ChatEvent } from "./scenarios";

// InstagramDemo — the customer side of the Instagram pillar (coming soon): a
// follower enquires from a reel in DMs and SmartSeller captures the lead.
// Styled in Instagram's DM visual language — light/white thread, very round
// bubbles (incoming grey #EFEFEF, sent in the IG purple→magenta gradient), a
// story-ring avatar and a "replied to your reel" context card. The IG gradient
// lives ONLY inside this mockup, and no WhatsApp greens appear here, per brand
// rules. Same engineering as WhatsAppDemo: driven by the parent timeline `step`,
// unrevealed bubbles stay mounted (display:none) so the copy ships in the SSR
// markup.

const IG_RING = "linear-gradient(45deg,#f9ce34,#ee2a7b,#6228d7)";
const IG_SENT = "linear-gradient(135deg,#6228d7,#c13584)";
const IG_IN = "#EFEFEF";

function IgTypingDots() {
  const reduced = useReducedMotion();
  return (
    <span className="inline-flex items-center gap-[3px] px-1 py-1" aria-label="typing">
      {[0, 1, 2].map((i) => (
        <motion.span
          key={i}
          className="h-1.5 w-1.5 rounded-full bg-white/80"
          animate={reduced ? undefined : { opacity: [0.3, 1, 0.3] }}
          transition={{ duration: 1.1, repeat: Infinity, delay: i * 0.18 }}
        />
      ))}
    </span>
  );
}

export default function InstagramDemo({
  contactName,
  chat,
  step,
  loop = 0,
}: {
  contactName: string;
  chat: ChatEvent[];
  step: number;
  /** Timeline loop counter — the message stack is keyed on it so the loop wrap
      crossfades instead of blinking. */
  loop?: number;
}) {
  const reduced = useReducedMotion();
  const isTypingNow = chat.some((e, i) => e.kind === "typing" && step === i + 1);
  // The outcome beat (one past the last chat event) doubles as the "Seen" moment.
  const finished = step >= chat.length + 1;

  return (
    <PhoneFrame fill>
      {/* DM thread header */}
      <div className="flex shrink-0 items-center gap-2.5 border-b border-slate-100 bg-white px-3 py-2.5">
        <svg viewBox="0 0 24 24" className="h-4 w-4 shrink-0 text-slate-500" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
          <path d="M15 18 9 12l6-6" />
        </svg>
        {/* Story-ring avatar */}
        <span className="shrink-0 rounded-full p-[2px]" style={{ backgroundImage: IG_RING }}>
          <span className="grid rounded-full bg-white p-[2px]">
            <span className="grid h-7 w-7 place-items-center rounded-full bg-slate-200 text-[11px] font-bold text-slate-600">
              {contactName.charAt(0).toUpperCase()}
            </span>
          </span>
        </span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-[13px] font-semibold text-slate-900">{contactName}</p>
          <p className="text-[10px] text-slate-400">Active now</p>
        </div>
        {/* SmartSeller answering on the business's behalf */}
        <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-slate-100 px-2 py-1 text-[9px] font-semibold uppercase tracking-wider text-slate-500">
          <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundImage: IG_RING }} />
          SmartSeller replying
        </span>
      </div>

      {/* Messages — bottom-aligned, white thread, top fade like the WA phone.
          flex-1 inside the fixed-height PhoneFrame `fill` screen so every
          Showcase phone lands on the identical total height. */}
      <div className="relative flex min-h-0 flex-1 flex-col justify-end overflow-hidden bg-white px-3 pb-3 pt-8">
        <div className="pointer-events-none absolute inset-x-0 top-0 z-10 h-14 bg-gradient-to-b from-white to-transparent" />
        <div className="pointer-events-none absolute inset-x-0 top-2 z-10 flex justify-center">
          <span className="text-[9px] font-medium text-slate-400">Today 2:14 PM</span>
        </div>

        <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={loop}
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={reduced ? undefined : { opacity: 0 }}
          transition={{ duration: 0.35, ease: "easeOut" }}
          className="flex flex-col gap-1.5"
        >
        {chat.map((e, i) => {
          const visible = step >= i + 1;
          if (e.kind === "typing") {
            if (step !== i + 1) return null;
            return (
              <motion.div
                key={`typing-${i}`}
                initial={reduced ? false : { opacity: 0, y: 8, scale: 0.96 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                transition={{ duration: 0.25, ease: "easeOut" }}
                className="flex justify-end"
              >
                <span className="rounded-2xl rounded-br-md px-2 py-1" style={{ backgroundImage: IG_SENT }}>
                  <IgTypingDots />
                </span>
              </motion.div>
            );
          }
          const mine = e.kind === "bot";
          return (
            <motion.div
              key={i}
              initial={reduced ? false : { opacity: 0, y: 10, scale: 0.97 }}
              animate={visible ? { opacity: 1, y: 0, scale: 1 } : {}}
              transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
              style={visible ? undefined : { display: "none" }}
              className={`flex flex-col ${mine ? "items-end" : "items-start"}`}
            >
              {/* The enquiry came from a reel — IG's reply-context card */}
              {i === 0 && (
                <div className="mb-1 flex items-end gap-2">
                  <span className="grid h-16 w-11 place-items-center rounded-lg text-lg" style={{ backgroundImage: IG_RING }}>
                    👗
                  </span>
                  <span className="pb-1 text-[9.5px] text-slate-400">Replied to your reel</span>
                </div>
              )}
              <div
                className={`max-w-[82%] rounded-2xl px-3 py-2 ${mine ? "rounded-br-md" : "rounded-bl-md"}`}
                style={mine ? { backgroundImage: IG_SENT } : { backgroundColor: IG_IN }}
              >
                <p className={`whitespace-pre-line text-[12.5px] leading-[1.45] ${mine ? "text-white" : "text-slate-900"}`}>
                  {e.text}
                </p>
              </div>
            </motion.div>
          );
        })}

        {/* End hold — the follower has seen the confirmation */}
        <motion.p
          initial={reduced ? false : { opacity: 0 }}
          animate={finished ? { opacity: 1 } : {}}
          transition={{ duration: 0.3, delay: 0.4 }}
          style={finished ? undefined : { display: "none" }}
          className="pr-1 text-right text-[9px] font-medium text-slate-400"
        >
          Seen
        </motion.p>
        </motion.div>
        </AnimatePresence>

        {isTypingNow && <span className="sr-only">SmartSeller is typing</span>}
      </div>

      {/* Input bar (decorative) */}
      <div className="flex shrink-0 items-center gap-2 bg-white px-3 pb-3">
        <div className="flex flex-1 items-center gap-2 rounded-full border border-slate-200 py-1 pl-1 pr-3">
          <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full text-white" style={{ backgroundImage: IG_RING }} aria-hidden>
            <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M4 8a2 2 0 0 1 2-2h1l1.5-2h7L17 6h1a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8z" />
              <circle cx="12" cy="12.5" r="3.2" />
            </svg>
          </span>
          <span className="flex-1 text-[11px] text-slate-400">Message…</span>
          <svg viewBox="0 0 24 24" className="h-4 w-4 text-slate-500" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
            <path d="M12 15a3 3 0 0 0 3-3V7a3 3 0 0 0-6 0v5a3 3 0 0 0 3 3z" />
            <path d="M19 11a7 7 0 0 1-14 0" />
            <path d="M12 18v3" />
          </svg>
        </div>
      </div>
    </PhoneFrame>
  );
}
