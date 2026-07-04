"use client";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import type { Scenario } from "./scenarios";
import Ticker, { formatTick } from "./Ticker";

// DashboardMock — the owner's side of the demo: a dark CRM card where the outcome
// lands. Driven by the same timeline `step` as the customer panel, so the new
// booking/order/review slides in the moment SmartSeller confirms it in the chat:
// a row slides into the list, the stats tick up, and "needs a reply" clears.
// The stats + activity content is keyed on the timeline's `loop` counter: when
// the demo wraps, the finished state crossfades out and the reset state fades in
// as a fresh mount — no stats easing downward, no rows vanishing mid-air. Under
// reduced motion the timeline never loops, so the crossfade never fires.
// On mobile it renders as a slim strip (tighter padding, one context row —
// extra base rows appear at lg+) so it shares the viewport with the phone.
// At lg+ the card fills the stretched grid column (Showcase pairs it with the
// taller phone panel): a flex-column chain lets the activity list grow to
// absorb the extra height while the closing caption stays pinned at the
// bottom — so both sides of the pair always end on the same edge.

export default function DashboardMock({
  scenario,
  step,
  loop = 0,
}: {
  scenario: Scenario;
  step: number;
  loop?: number;
}) {
  const reduced = useReducedMotion();
  const landed = step >= scenario.outcomeIndex + 1;
  // Optional earlier beat (Marketing): "48 sent" ticks the moment the broadcast
  // goes out, replies + revenue climb later at the outcome.
  const midLanded = scenario.midIndex !== undefined && step >= scenario.midIndex + 1;
  const { dash } = scenario;

  return (
    <div className="grain relative w-full overflow-hidden rounded-2xl border border-white/10 bg-ink p-4 shadow-2xl shadow-[#5448d9]/15 sm:p-5 lg:flex lg:flex-1 lg:flex-col lg:p-6">
      <div className="relative lg:flex lg:flex-1 lg:flex-col">
        {/* Header */}
        <div className="flex items-center justify-between gap-3">
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold text-white">{dash.business}</p>
            <p className="text-[11px] text-slate-500">SmartSeller dashboard</p>
          </div>
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-[#23b486]/10 px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-[#23b486]">
            <motion.span
              className="h-1.5 w-1.5 rounded-full bg-[#23b486]"
              animate={reduced ? undefined : { opacity: [1, 0.35, 1] }}
              transition={{ duration: 1.6, repeat: Infinity }}
            />
            Live
          </span>
        </div>

        {/* Everything below the header remounts per loop for a clean, crossfaded
            reset: old (finished) content fades out, values snap while invisible,
            reset content fades in. */}
        <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={loop}
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={reduced ? undefined : { opacity: 0 }}
          transition={{ duration: 0.35, ease: "easeOut" }}
          className="lg:flex lg:flex-1 lg:flex-col"
        >
        {/* Stats */}
        <div className="mt-3 grid grid-cols-3 gap-2 lg:mt-4">
          {dash.stats.map((s) => {
            const changed = s.after !== s.before;
            return (
              <div key={s.label} className="rounded-xl border border-white/10 bg-white/[0.03] p-2 sm:p-2.5 lg:p-3.5">
                <p className="text-sm font-bold text-white sm:text-[15px] lg:text-base">
                  <Ticker
                    value={landed ? s.after : midLanded && s.mid !== undefined ? s.mid : s.before}
                    money={s.money}
                  />
                </p>
                <p className="mt-0.5 text-[9px] leading-tight text-slate-500 sm:text-[9.5px] lg:text-[10px]">
                  {s.label}
                </p>
                <div className="mt-1 h-[14px]">
                  {changed && landed && (
                    <motion.p
                      initial={reduced ? false : { opacity: 0, y: 4 }}
                      animate={{ opacity: 1, y: 0 }}
                      transition={{ duration: 0.3, delay: 0.35 }}
                      className="text-[10px] font-semibold text-[#bcaef2]"
                    >
                      ▲ {formatTick(s.after - s.before, s.money)}
                    </motion.p>
                  )}
                </div>
              </div>
            );
          })}
        </div>

        {/* Activity list — grows at lg to soak up the stretched-card height;
            the rows area takes the slack so the caption stays pinned bottom. */}
        <div className="mt-3 lg:mt-4 lg:flex lg:flex-1 lg:flex-col">
          <div className="flex items-center justify-between">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-slate-500">
              {dash.listTitle}
            </p>
            {dash.needsReplyBefore !== undefined && (
              <AnimatePresence mode="wait" initial={false}>
                {!landed ? (
                  <motion.span
                    key="needs"
                    exit={reduced ? undefined : { opacity: 0, y: -6 }}
                    className="rounded-full bg-amber-400/10 px-2 py-0.5 text-[10px] font-semibold text-amber-300"
                  >
                    {dash.needsReplyBefore} needs a reply
                  </motion.span>
                ) : (
                  <motion.span
                    key="clear"
                    initial={reduced ? false : { opacity: 0, y: 6 }}
                    animate={{ opacity: 1, y: 0 }}
                    className="rounded-full bg-white/5 px-2 py-0.5 text-[10px] font-semibold text-slate-400"
                  >
                    All caught up ✓
                  </motion.span>
                )}
              </AnimatePresence>
            )}
          </div>

          <div className="mt-2 space-y-2 lg:flex-1">
            {/* The outcome sliding in — display (not unmount) keeps the copy in
                the SSR markup; the loop-keyed crossfade handles the reset. */}
            <motion.div
              key="new-row"
              initial={reduced ? false : { opacity: 0, y: -16, scale: 0.98 }}
              animate={landed ? { opacity: 1, y: 0, scale: 1 } : {}}
              transition={{ duration: 0.45, ease: [0.22, 1, 0.36, 1] }}
              style={landed ? undefined : { display: "none" }}
              className="rounded-xl border border-[#5448d9]/50 bg-[#5448d9]/10 p-2.5 lg:p-3.5"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="truncate text-[12.5px] font-semibold text-white">
                    {dash.newRow.title}
                  </p>
                  <p className="mt-0.5 text-[11px] text-slate-400">{dash.newRow.sub}</p>
                </div>
                <span
                  className="shrink-0 rounded-full px-2 py-0.5 text-[9px] font-bold uppercase tracking-wider text-white"
                  style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
                >
                  {dash.newRow.tag}
                </span>
              </div>
            </motion.div>

            {/* On mobile only the first context row shows (the strip must stay
                slim enough to share the viewport with the phone); the rest of
                the list fills back in at lg+. Hidden rows stay in the markup. */}
            {dash.baseRows.map((r, i) => (
              <motion.div
                key={r.title}
                layout={!reduced}
                transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
                className={`rounded-xl border border-white/10 bg-white/[0.03] p-2.5 lg:p-3.5 ${
                  i > 0 ? "hidden lg:block" : ""
                }`}
              >
                <p className="truncate text-[12.5px] font-medium text-slate-200">{r.title}</p>
                <p className="mt-0.5 text-[11px] text-slate-500">{r.sub}</p>
              </motion.div>
            ))}
          </div>

          <p className="mt-2.5 text-center text-[10px] text-slate-400 lg:mt-3 lg:text-[10.5px]">
            You didn’t touch your phone. SmartSeller handled it.
          </p>
        </div>
        </motion.div>
        </AnimatePresence>
      </div>
    </div>
  );
}
