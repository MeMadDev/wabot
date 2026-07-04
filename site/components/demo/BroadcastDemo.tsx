"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import PhoneFrame from "./PhoneFrame";
import { WA_BG, WA_IN, WA_OUT, WA_MUTED, WA_TICK_READ, WaTicks, WaTypingDots, WaInputBar } from "./WhatsAppDemo";
import type { ChatEvent } from "./scenarios";

// BroadcastDemo — the customer side of the Marketing pillar (coming soon), with
// the direction flipped: the OWNER initiates. This is the CUSTOMER's phone, so
// the business's broadcast arrives on the LEFT as a WhatsApp template message
// (a REAL saree photo header + body + CTA row, like real approved templates —
// the campaign is Indian Block Print, the founder's actual shop) and the
// customer's replies sit on the RIGHT. WhatsApp's chat palette is reused from
// WhatsAppDemo — WA greens live only inside WhatsApp mockups, per brand rules.
// Same engineering: parent timeline `step`, display:none for unrevealed copy.
// The honesty footnote lives in Showcase's shared fixed-height slot (equal
// column heights across all five tabs); PhoneFrame runs in `fill` mode.

export default function BroadcastDemo({
  businessName,
  chat,
  step,
  loop = 0,
}: {
  businessName: string;
  chat: ChatEvent[];
  step: number;
  /** Timeline loop counter — the message stack is keyed on it so the loop wrap
      crossfades instead of blinking. */
  loop?: number;
}) {
  const reduced = useReducedMotion();
  const isTypingNow = chat.some((e, i) => e.kind === "typing" && step === i + 1);

  return (
    <PhoneFrame screen={WA_BG} dark fill>
        {/* Chat header — the business, on the customer's phone */}
        <div className="flex shrink-0 items-center gap-3 px-4 py-3" style={{ backgroundColor: WA_IN }}>
          <span
            className="grid h-9 w-9 shrink-0 place-items-center rounded-full text-sm font-bold text-white"
            style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
          >
            {businessName.charAt(0)}
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-semibold text-[#E9EDEF]">{businessName}</p>
            <p className="text-[11px]" style={{ color: WA_MUTED }}>
              Business account
            </p>
          </div>
        </div>

        {/* Messages — flex-1 inside the fixed-height PhoneFrame `fill` screen */}
        <div className="relative flex min-h-0 flex-1 flex-col justify-end overflow-hidden px-3 pb-3 pt-8">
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
            const visible = step >= i + 1;
            if (e.kind === "typing") {
              if (step !== i + 1) return null;
              // The business is composing → left side on the customer's phone.
              return (
                <motion.div
                  key={`typing-${i}`}
                  initial={reduced ? false : { opacity: 0, y: 8, scale: 0.96 }}
                  animate={{ opacity: 1, y: 0, scale: 1 }}
                  transition={{ duration: 0.25, ease: "easeOut" }}
                  className="flex justify-start"
                >
                  <span className="rounded-lg rounded-tl-none px-2 py-1" style={{ backgroundColor: WA_IN }}>
                    <WaTypingDots />
                  </span>
                </motion.div>
              );
            }
            // Flipped POV: business ("bot") on the LEFT, the customer on the RIGHT.
            const fromBusiness = e.kind === "bot";
            const read = step >= i + 2; // customer's own messages get read ticks
            return (
              <motion.div
                key={i}
                initial={reduced ? false : { opacity: 0, y: 10, scale: 0.97 }}
                animate={visible ? { opacity: 1, y: 0, scale: 1 } : {}}
                transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
                style={visible ? undefined : { display: "none" }}
                className={`flex ${fromBusiness ? "justify-start" : "justify-end"}`}
              >
                <div
                  className={`relative max-w-[86%] rounded-lg px-2.5 py-1.5 shadow-sm ${
                    fromBusiness ? "rounded-tl-none" : "rounded-tr-none"
                  }`}
                  style={{ backgroundColor: fromBusiness ? WA_IN : WA_OUT }}
                >
                  {/* Template image header (approved broadcast template) — a
                      real Indian Block Print saree photo, self-hosted */}
                  {"template" in e && e.template && (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={e.template.image}
                      alt={e.template.alt}
                      width={360}
                      height={540}
                      loading="lazy"
                      className="mb-1.5 h-24 w-full rounded-md bg-black/20 object-cover object-[center_25%]"
                    />
                  )}
                  <p className="whitespace-pre-line text-[12.5px] leading-[1.45] text-[#E9EDEF]">
                    {e.text}
                  </p>
                  <span
                    className="mt-0.5 flex items-center justify-end gap-1 text-[9.5px]"
                    style={{ color: WA_MUTED }}
                  >
                    {e.time}
                    {!fromBusiness && <WaTicks read={read} />}
                  </span>
                  {/* Template CTA row */}
                  {"template" in e && e.template && (
                    <div
                      className="mt-1.5 flex items-center justify-center gap-1.5 border-t pt-1.5 text-[12px] font-medium"
                      style={{ borderColor: "rgba(134,150,160,0.25)", color: WA_TICK_READ }}
                    >
                      <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                        <path d="M9 17H7a5 5 0 0 1 0-10h2" />
                        <path d="M15 7h2a5 5 0 0 1 0 10h-2" />
                        <path d="M8 12h8" />
                      </svg>
                      {e.template.cta}
                    </div>
                  )}
                </div>
              </motion.div>
            );
          })}
          </motion.div>
          </AnimatePresence>

          {isTypingNow && <span className="sr-only">SmartSeller is typing</span>}
        </div>

        <WaInputBar />
    </PhoneFrame>
  );
}
