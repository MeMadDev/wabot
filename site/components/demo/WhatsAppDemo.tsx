"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import type { ChatEvent } from "./scenarios";

// WhatsAppDemo — a phone-framed WhatsApp conversation that plays itself.
// Business point of view (like the real app): the customer on the left (#202C33),
// SmartSeller's replies on the right (#005C4B) with ✓✓ read ticks. WhatsApp's own
// chat colors are used ONLY inside this mockup, per brand rules.
//
// Driven entirely by the parent's timeline `step` (event i visible when step >= i+1),
// so the dashboard panel next to it stays perfectly in sync.

const WA_BG = "#0B141A";
const WA_IN = "#202C33"; // incoming (customer) bubble
const WA_OUT = "#005C4B"; // outgoing (SmartSeller) bubble
const WA_MUTED = "#8696A0";
const WA_TICK_READ = "#53BDEB";

/** WhatsApp delivery ticks (grey sent → blue read). Shared with the DailyBrief
    payoff rows so every chat mockup speaks the same tick language. */
export function WaTicks({ read }: { read: boolean }) {
  return (
    <svg
      viewBox="0 0 16 11"
      className="h-[11px] w-[16px] transition-colors duration-300"
      style={{ color: read ? WA_TICK_READ : WA_MUTED }}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      <path d="M1 5.5 4 8.5 9.5 2" />
      <path d="M6.5 5.5 9.5 8.5 15 2" />
    </svg>
  );
}

function TypingDots() {
  const reduced = useReducedMotion();
  return (
    <span className="inline-flex items-center gap-[3px] px-1 py-1" aria-label="typing">
      {[0, 1, 2].map((i) => (
        <motion.span
          key={i}
          className="h-1.5 w-1.5 rounded-full"
          style={{ backgroundColor: WA_MUTED }}
          animate={reduced ? undefined : { opacity: [0.25, 1, 0.25] }}
          transition={{ duration: 1.1, repeat: Infinity, delay: i * 0.18 }}
        />
      ))}
    </span>
  );
}

export default function WhatsAppDemo({
  contactName,
  chat,
  step,
  loop = 0,
}: {
  contactName: string;
  chat: ChatEvent[];
  step: number;
  /** Timeline loop counter — the message stack is keyed on it so the loop wrap
      crossfades (old chat fades out, fresh run fades in) instead of blinking. */
  loop?: number;
}) {
  const reduced = useReducedMotion();
  // A typing bubble only shows while it's the newest revealed event.
  const isTypingNow = chat.some((e, i) => e.kind === "typing" && step === i + 1);

  return (
    // Phone framed exactly like the hero mockup (same bezel gradient, radius,
    // notch + home indicator, layered drifting glow) so the hero snapshot and the
    // live demo read as the same device family.
    <div className="relative mx-auto w-full max-w-[300px]">
      <div className="pointer-events-none absolute -inset-10 animate-drift rounded-full bg-orange-500/15 blur-3xl" aria-hidden />
      <div className="pointer-events-none absolute -inset-2 animate-drift-slow rounded-full bg-brand-light/10 blur-2xl" aria-hidden />

      <div className="relative rounded-[3rem] bg-gradient-to-b from-slate-700 to-slate-900 p-[3px] shadow-2xl shadow-slate-900/40">
      <div className="overflow-hidden rounded-[2.9rem]" style={{ backgroundColor: WA_BG }}>
        {/* Notch */}
        <div className="flex h-7 items-center justify-center" style={{ backgroundColor: WA_BG }}>
          <div className="h-4 w-20 rounded-full bg-black/70" />
        </div>

        {/* Chat header */}
        <div className="flex items-center gap-3 px-4 py-3" style={{ backgroundColor: WA_IN }}>
          <span
            className="grid h-9 w-9 shrink-0 place-items-center rounded-full text-sm font-bold text-white"
            style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
          >
            {contactName.charAt(0)}
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-semibold text-[#E9EDEF]">{contactName}</p>
            <p className="text-[11px]" style={{ color: WA_MUTED }}>
              online
            </p>
          </div>
          {/* SmartSeller answering on the business's behalf */}
          <span className="inline-flex items-center gap-1.5 rounded-full bg-white/5 px-2 py-1 text-[9px] font-semibold uppercase tracking-wider text-[#E9EDEF]/70">
            <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" />
            SmartSeller replying
          </span>
        </div>

        {/* Messages — bottom-aligned like the real app; on longer scripts the
            oldest bubble scrolls off the top, so a fade mask makes that crop
            read as intentional (older messages dissolving upward). */}
        <div className="relative flex h-[380px] flex-col justify-end overflow-hidden px-3 pb-3 pt-8">
          {/* Top fade mask — background-colored, so cropped bubbles dissolve out */}
          <div
            className="pointer-events-none absolute inset-x-0 top-0 z-10 h-14"
            style={{ backgroundImage: `linear-gradient(to bottom, ${WA_BG}, transparent)` }}
          />
          <div className="pointer-events-none absolute inset-x-0 top-2 z-10 flex justify-center">
            <span
              className="rounded-md px-2 py-0.5 text-[9px]"
              style={{ backgroundColor: "#182229", color: WA_MUTED }}
            >
              🔒 Messages are end-to-end encrypted
            </span>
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
            if (step < i + 1) return null;
            if (e.kind === "typing") {
              if (step !== i + 1) return null; // hide once the reply arrives
              return (
                <motion.div
                  key={`typing-${i}`}
                  initial={reduced ? false : { opacity: 0, y: 8, scale: 0.96 }}
                  animate={{ opacity: 1, y: 0, scale: 1 }}
                  transition={{ duration: 0.25, ease: "easeOut" }}
                  className="flex justify-end"
                >
                  <span className="rounded-lg rounded-tr-none px-2 py-1" style={{ backgroundColor: WA_OUT }}>
                    <TypingDots />
                  </span>
                </motion.div>
              );
            }
            const mine = e.kind === "bot";
            // SmartSeller's ticks turn blue (read) once the customer acts next.
            const read = step >= i + 2;
            return (
              <motion.div
                key={i}
                initial={reduced ? false : { opacity: 0, y: 10, scale: 0.97 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
                className={`flex ${mine ? "justify-end" : "justify-start"}`}
              >
                <div
                  className={`relative max-w-[82%] rounded-lg px-2.5 py-1.5 shadow-sm ${
                    mine ? "rounded-tr-none" : "rounded-tl-none"
                  }`}
                  style={{ backgroundColor: mine ? WA_OUT : WA_IN }}
                >
                  <p className="whitespace-pre-line text-[12.5px] leading-[1.45] text-[#E9EDEF]">
                    {e.text}
                  </p>
                  <span
                    className="mt-0.5 flex items-center justify-end gap-1 text-[9.5px]"
                    style={{ color: WA_MUTED }}
                  >
                    {e.time}
                    {mine && <WaTicks read={read} />}
                  </span>
                </div>
              </motion.div>
            );
          })}
          </motion.div>
          </AnimatePresence>

          {/* Keep the header status honest with the typing bubble */}
          {isTypingNow && <span className="sr-only">SmartSeller is typing</span>}
        </div>

        {/* Input bar (decorative) */}
        <div className="flex items-center gap-2 px-3 pb-3">
          <div
            className="flex-1 rounded-full px-3.5 py-2 text-[11px]"
            style={{ backgroundColor: WA_IN, color: WA_MUTED }}
          >
            Message
          </div>
          <span
            className="grid h-8 w-8 place-items-center rounded-full text-white"
            style={{ backgroundColor: "#25D366" }}
            aria-hidden
          >
            <svg viewBox="0 0 24 24" className="h-4 w-4" fill="currentColor">
              <path d="M3.4 20.4 22 12 3.4 3.6 3.4 10l13 2-13 2z" />
            </svg>
          </span>
        </div>

        {/* Home indicator */}
        <div className="flex h-5 items-center justify-center" style={{ backgroundColor: WA_BG }}>
          <div className="h-1 w-24 rounded-full bg-slate-700" />
        </div>
      </div>
      </div>
    </div>
  );
}
