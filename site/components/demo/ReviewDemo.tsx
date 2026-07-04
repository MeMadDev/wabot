"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";

// ReviewDemo — the customer side of the Reviews pillar: the branded landing page a
// customer sees after scanning the QR at the counter. Plays itself off the parent
// timeline `step`:
//   event 0 → page appears (customer scanned)
//   event 1 → stars fill to 5★
//   event 2 → SmartSeller's drafted review appears + "Post to Google"
//   event 3 → posted confirmation
// (event 4 is the dashboard outcome, rendered by DashboardMock.)

export default function ReviewDemo({
  business,
  question,
  draft,
  footnote,
  step,
  loop = 0,
}: {
  business: string;
  question: string;
  draft: string;
  footnote: string;
  step: number;
  /** Timeline loop counter — page content keyed on it so the wrap crossfades. */
  loop?: number;
}) {
  const reduced = useReducedMotion();
  const scanned = step >= 1;
  const starred = step >= 2;
  const drafted = step >= 3;
  const posted = step >= 4;

  return (
    // Same phone family as the hero mockup: dark bezel gradient, big radius,
    // notch + home indicator, layered drifting glow — just with a light screen
    // (it's a web page, not a chat).
    <div className="relative mx-auto w-full max-w-[300px]">
      <div className="pointer-events-none absolute -inset-10 animate-drift rounded-full bg-orange-500/15 blur-3xl" aria-hidden />
      <div className="pointer-events-none absolute -inset-2 animate-drift-slow rounded-full bg-brand-light/10 blur-2xl" aria-hidden />

      <div className="relative rounded-[3rem] bg-gradient-to-b from-slate-700 to-slate-900 p-[3px] shadow-2xl shadow-slate-900/40">
      <div className="overflow-hidden rounded-[2.9rem] bg-white">
        {/* Notch */}
        <div className="flex h-7 items-center justify-center bg-white">
          <div className="h-4 w-20 rounded-full bg-slate-900/90" />
        </div>

        {/* Phone status strip */}
        <div className="flex items-center justify-between bg-slate-50 px-5 py-2 text-[9px] font-medium text-slate-400">
          <span>9:41</span>
          <span>review.smartseller.in</span>
        </div>

        <div className="flex h-[400px] flex-col px-5 pb-5 pt-6 sm:h-[420px]">
          <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={loop}
            initial={reduced ? false : { opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={reduced ? undefined : { opacity: 0 }}
            transition={{ duration: 0.35, ease: "easeOut" }}
            className="flex min-h-0 flex-1 flex-col"
          >
          {!scanned ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-3 text-center">
              {/* QR placeholder while "scanning" */}
              <div className="grid h-20 w-20 grid-cols-4 gap-1 rounded-xl border border-slate-200 p-2">
                {[...Array(16)].map((_, i) => (
                  <span
                    key={i}
                    className={`rounded-[2px] ${[0, 1, 3, 4, 6, 9, 10, 12, 15].includes(i) ? "bg-slate-800" : "bg-slate-100"}`}
                  />
                ))}
              </div>
              <p className="text-xs text-slate-400">Customer scans the QR at the counter…</p>
            </div>
          ) : (
            <motion.div
              initial={reduced ? false : { opacity: 0, y: 14 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
              className="flex flex-1 flex-col"
            >
              {/* Branded header */}
              <div className="text-center">
                <span
                  className="mx-auto grid h-12 w-12 place-items-center rounded-full text-lg font-bold text-white"
                  style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
                >
                  {business.charAt(0)}
                </span>
                <p className="mt-2 text-sm font-bold text-slate-900">{business}</p>
                <p className="mt-1 text-xs text-slate-500">{question}</p>
              </div>

              {/* Stars */}
              <div className="mt-4 flex justify-center gap-1.5" role="img" aria-label="5 star rating">
                {[0, 1, 2, 3, 4].map((i) => (
                  <motion.svg
                    key={i}
                    viewBox="0 0 24 24"
                    className="h-7 w-7"
                    initial={false}
                    animate={
                      starred
                        ? { scale: [1, reduced ? 1 : 1.3, 1], color: "#F59E0B" }
                        : { scale: 1, color: "#E2E8F0" }
                    }
                    transition={{ duration: 0.35, delay: reduced ? 0 : i * 0.12 }}
                    fill="currentColor"
                  >
                    <path d="M12 2l2.9 6.26 6.6.7-4.9 4.5 1.35 6.54L12 16.77 6.05 20l1.35-6.54-4.9-4.5 6.6-.7z" />
                  </motion.svg>
                ))}
              </div>

              {/* Drafted review → posted */}
              <div className="mt-4 flex-1">
                {drafted && !posted && (
                  <motion.div
                    initial={reduced ? false : { opacity: 0, y: 12 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={{ duration: 0.35 }}
                    className="rounded-xl border border-slate-200 bg-slate-50 p-3"
                  >
                    <p className="text-[9px] font-semibold uppercase tracking-wider text-[#5a3fd8]">
                      SmartSeller drafted this for you
                    </p>
                    <p className="mt-1.5 text-[12px] leading-relaxed text-slate-600">{draft}</p>
                    <div className="mt-3 flex items-center gap-2">
                      <motion.span
                        className="inline-flex flex-1 items-center justify-center rounded-lg px-3 py-2 text-[11px] font-bold text-white"
                        style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
                        animate={reduced ? undefined : { scale: [1, 1.03, 1] }}
                        transition={{ duration: 1.4, repeat: Infinity }}
                      >
                        Post to Google
                      </motion.span>
                      <span className="inline-flex items-center justify-center rounded-lg border border-slate-200 px-3 py-2 text-[11px] font-semibold text-slate-500">
                        Edit
                      </span>
                    </div>
                  </motion.div>
                )}

                {posted && (
                  <motion.div
                    initial={reduced ? false : { opacity: 0, scale: 0.95 }}
                    animate={{ opacity: 1, scale: 1 }}
                    transition={{ duration: 0.35, ease: [0.22, 1, 0.36, 1] }}
                    className="rounded-xl border border-[#d8d3f7] bg-[#f3f1fd] p-4 text-center"
                  >
                    <p className="text-lg tracking-wide text-amber-500">★★★★★</p>
                    <p className="mt-1 text-[13px] font-bold text-slate-900">Posted to Google ✓</p>
                    <p className="mt-1 text-[11px] text-slate-500">
                      One more public review, zero chasing.
                    </p>
                  </motion.div>
                )}
              </div>
            </motion.div>
          )}
          </motion.div>
          </AnimatePresence>
        </div>

        {/* Home indicator */}
        <div className="flex h-5 items-center justify-center bg-white">
          <div className="h-1 w-24 rounded-full bg-slate-300" />
        </div>
      </div>
      </div>

      {/* The honest fork — the differentiator */}
      <p className="mx-auto mt-3 max-w-[300px] text-center text-[11px] leading-relaxed text-slate-400">
        {footnote}
      </p>
    </div>
  );
}
