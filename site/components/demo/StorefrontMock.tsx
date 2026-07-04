"use client";

import { useRef } from "react";
import { AnimatePresence, motion, useInView, useReducedMotion } from "framer-motion";
import useDemoTimeline from "./useDemoTimeline";

// StorefrontMock — a browser-framed mock of a SmartSeller storefront that quietly
// takes an order while you watch: a product gets picked, the cart badge ticks up,
// and a checkout confirmation toast slides in. Pure CSS/SVG, self-playing,
// in-view gated, reduced-motion safe (renders the final state statically).

const items = [
  { emoji: "💄", name: "Bridal Makeup", price: "₹6,999", tint: "from-rose-100 to-orange-100" },
  { emoji: "💇", name: "Haircut & Style", price: "₹499", tint: "from-violet-100 to-indigo-100" },
  { emoji: "✨", name: "Facial & Glow", price: "₹899", tint: "from-orange-100 to-pink-100" },
];

// event 0: item added → cart badge ticks; event 1: checkout toast lands
const DELAYS = [1600, 1700];

export default function StorefrontMock() {
  const reduced = useReducedMotion();
  const ref = useRef<HTMLDivElement>(null);
  const inView = useInView(ref, { amount: 0.35 });
  // Same long finale hold as the main showcase demos, so the confirmation toast is readable.
  const { step } = useDemoTimeline({ delays: DELAYS, active: inView, loopPauseMs: 4800 });
  const added = step >= 1;
  const ordered = step >= 2;

  return (
    <div ref={ref} className="relative mx-auto w-full max-w-xl">
      {/* Glow under the browser frame */}
      <div className="pointer-events-none absolute -inset-x-8 -bottom-6 top-8 rounded-[2rem] bg-gradient-to-tr from-[#e9e5fc]/70 to-[#d8d3f7]/40 blur-2xl" />

      <div className="relative overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl shadow-slate-900/10">
        {/* Browser chrome */}
        <div className="flex items-center gap-2 border-b border-slate-200 bg-slate-100 px-4 py-2.5">
          <span className="h-2.5 w-2.5 rounded-full bg-red-400" />
          <span className="h-2.5 w-2.5 rounded-full bg-amber-400" />
          <span className="h-2.5 w-2.5 rounded-full bg-emerald-400" />
          <div className="ml-3 min-w-0 flex-1 truncate rounded-md border border-slate-200 bg-white px-3 py-1 text-[11px] text-slate-400">
            🔒 glowsalon.smartseller.in
          </div>
          {/* Cart */}
          <span className="relative ml-1 grid h-7 w-7 place-items-center rounded-lg border border-slate-200 bg-white text-slate-500">
            <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
              <path d="M6 7h12l-1.5 12h-9L6 7z" />
              <path d="M9 7a3 3 0 0 1 6 0" />
            </svg>
            <AnimatePresence>
              {added && (
                <motion.span
                  key="badge"
                  initial={reduced ? false : { scale: 0, opacity: 0 }}
                  animate={{ scale: 1, opacity: 1 }}
                  exit={{ opacity: 0 }}
                  transition={{ type: "spring", stiffness: 500, damping: 22 }}
                  className="absolute -right-1.5 -top-1.5 grid h-4 w-4 place-items-center rounded-full text-[9px] font-bold text-white"
                  style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
                >
                  1
                </motion.span>
              )}
            </AnimatePresence>
          </span>
        </div>

        {/* Mini storefront */}
        <div className="bg-gradient-to-br from-indigo-50 to-violet-50 px-6 py-8 text-center">
          <div className="text-xl font-extrabold text-slate-900">Glow Family Salon</div>
          <div className="mt-1 text-xs text-slate-500">Bridal makeup & hair styling in Jaipur</div>
          <div
            className="mt-4 inline-flex items-center rounded-full px-4 py-1.5 text-[11px] font-semibold text-white shadow-lg shadow-[#5448d9]/30"
            style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
          >
            Book a service
          </div>
        </div>
        <div className="grid grid-cols-3 gap-2.5 p-5 sm:gap-3 sm:p-6">
          {items.map((it, i) => (
            <motion.div
              key={it.name}
              animate={
                i === 0 && added && !reduced
                  ? { scale: [1, 1.04, 1] }
                  : { scale: 1 }
              }
              transition={{ duration: 0.45 }}
              className={`overflow-hidden rounded-xl border shadow-sm ${
                i === 0 && added ? "border-[#bcaef2]" : "border-slate-100"
              }`}
            >
              <div className={`flex aspect-[4/3] items-center justify-center bg-gradient-to-br text-3xl ${it.tint}`}>
                {it.emoji}
              </div>
              <div className="p-2.5">
                <div className="truncate text-[11px] font-semibold text-slate-800">{it.name}</div>
                <div className="mt-0.5 flex items-center justify-between gap-1">
                  <span className="text-[11px] font-bold text-[#5a3fd8]">{it.price}</span>
                  {i === 0 && added && (
                    <span className="text-[9px] font-semibold text-slate-400">In cart ✓</span>
                  )}
                </div>
              </div>
            </motion.div>
          ))}
        </div>

        {/* Checkout confirmation toast */}
        <AnimatePresence>
          {ordered && (
            <motion.div
              key="toast"
              initial={reduced ? false : { opacity: 0, y: 24 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: 10 }}
              transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
              className="absolute bottom-3 left-3 right-3 flex items-center gap-2.5 rounded-xl border border-slate-200 bg-white/95 p-3 shadow-xl backdrop-blur sm:left-auto sm:w-72"
            >
              <span
                className="grid h-8 w-8 shrink-0 place-items-center rounded-full text-white"
                style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
              >
                <svg viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                  <path d="M20 6 9 17l-5-5" />
                </svg>
              </span>
              <div className="min-w-0">
                <p className="truncate text-xs font-bold text-slate-900">
                  Order confirmed — Bridal Makeup
                </p>
                <p className="text-[11px] text-slate-500">₹6,999 paid · straight into your dashboard</p>
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </div>
  );
}
