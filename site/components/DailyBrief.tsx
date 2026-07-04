"use client";

import { useRef } from "react";
import { AnimatePresence, motion, useInView, useReducedMotion } from "framer-motion";
import Reveal from "@/components/Reveal";
import { Container } from "@/components/ui";
import useDemoTimeline from "@/components/demo/useDemoTimeline";
import Ticker from "@/components/demo/Ticker";

// The Daily Business Brief — the product's soul (MANIFESTO) and the "smarter
// decisions" proof. The brief card visibly assembles itself: stats count up,
// the attention line writes itself word by word, and the recommended action
// arrives with an Approve affordance that gets approved. Copy left, live
// self-playing dark brief-card right. In-view gated + reduced-motion safe
// (final state rendered statically). Loops with a long hold.

const STATS = [
  { v: 12400, money: true, l: "Revenue", up: "+18%" },
  { v: 9, money: false, l: "Orders", up: "+2" },
  { v: 4, money: false, l: "New customers", up: "+4" },
];

const ATTENTION_TEXT =
  "3 customers haven’t ordered in 30 days · Hair Spa is nearly fully booked tomorrow.";

// events: 0 header · 1 stats · 2 attention line · 3 recommended action · 4 approved
const DELAYS = [500, 700, 1300, 2100, 2000];

/** Words fading in one after another — the brief "being written". */
function WrittenLine({ text, on }: { text: string; on: boolean }) {
  const reduced = useReducedMotion();
  if (!on) return <span className="opacity-0">{text}</span>; // reserve height, no jump
  return (
    <>
      {text.split(" ").map((w, i) => (
        <motion.span
          key={i}
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ duration: 0.25, delay: reduced ? 0 : i * 0.05 }}
        >
          {w}{" "}
        </motion.span>
      ))}
    </>
  );
}

function BriefCard() {
  const reduced = useReducedMotion();
  const ref = useRef<HTMLDivElement>(null);
  const inView = useInView(ref, { amount: 0.35 });
  const { step } = useDemoTimeline({ delays: DELAYS, active: inView, loopPauseMs: 4600 });

  const showStats = step >= 2;
  const showAttention = step >= 3;
  const showAction = step >= 4;
  const approved = step >= 5;

  return (
    // Framing distinct from the dashboard demo card further down the page: a thin
    // brand-gradient frame + a lighter banded header, so this reads as "your
    // morning brief document", not another CRM screen.
    <div
      ref={ref}
      className="rounded-3xl bg-gradient-to-br from-brand/60 via-brand-light/25 to-white/10 p-px shadow-2xl shadow-[#5448d9]/20"
    >
      <div className="grain relative overflow-hidden rounded-[calc(1.5rem-1px)] bg-ink">
        <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-30" />

        {/* Header band — lighter treatment, separated from the body */}
        <motion.div
          initial={reduced ? false : { opacity: 0, y: 8 }}
          animate={step >= 1 ? { opacity: 1, y: 0 } : {}}
          transition={{ duration: 0.4 }}
          className="relative flex items-center justify-between border-b border-white/10 bg-white/[0.05] px-6 py-4 sm:px-7"
          style={step >= 1 ? undefined : { opacity: 0 }}
        >
          <div>
            <p className="text-sm font-semibold text-white">Good morning, Seema 👋</p>
            <p className="text-xs text-slate-500">Tuesday, 8:00 AM · your daily brief</p>
          </div>
          <span className="inline-flex items-center gap-1.5 rounded-full bg-[#23b486]/10 px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-[#23b486]">
            <motion.span
              className="h-1.5 w-1.5 rounded-full bg-[#23b486]"
              animate={reduced ? undefined : { opacity: [1, 0.35, 1] }}
              transition={{ duration: 1.6, repeat: Infinity }}
            />
            Live
          </span>
        </motion.div>

        <div className="relative p-6 pt-5 sm:p-7 sm:pt-5">
        {/* Yesterday stats — numbers count up as the brief assembles */}
        <div className="grid grid-cols-3 gap-2">
          {STATS.map((s, i) => (
            <motion.div
              key={s.l}
              initial={reduced ? false : { opacity: 0, y: 10 }}
              animate={showStats ? { opacity: 1, y: 0 } : {}}
              transition={{ duration: 0.35, delay: reduced ? 0 : i * 0.12 }}
              style={showStats ? undefined : { opacity: 0 }}
              className="rounded-xl border border-white/10 bg-white/[0.03] p-3"
            >
              <p className="text-lg font-bold text-white">
                <Ticker value={showStats ? s.v : 0} money={s.money} />
              </p>
              <p className="mt-0.5 text-[10px] text-slate-500">{s.l}</p>
              <p className="mt-1 text-[10px] font-semibold text-[#bcaef2]">▲ {s.up}</p>
            </motion.div>
          ))}
        </div>

        {/* Needs attention — writes itself */}
        <div className="mt-4 rounded-xl border border-amber-400/20 bg-amber-400/[0.06] p-3.5">
          <p className="text-[11px] font-semibold uppercase tracking-wider text-amber-300/90">
            Needs your attention
          </p>
          <p className="mt-1.5 text-[13px] leading-relaxed text-slate-300">
            <WrittenLine text={ATTENTION_TEXT} on={showAttention} />
          </p>
        </div>

        {/* Recommended action — arrives, then gets approved */}
        <motion.div
          initial={reduced ? false : { opacity: 0, y: 14 }}
          animate={showAction ? { opacity: 1, y: 0 } : {}}
          transition={{ duration: 0.45, ease: [0.22, 1, 0.36, 1] }}
          style={{
            backgroundImage: "linear-gradient(135deg, #4f43d6 0%, #7b42e5 100%)",
            ...(showAction ? {} : { opacity: 0 }),
          }}
          className="mt-3 rounded-xl p-4"
        >
          <p className="text-[11px] font-semibold uppercase tracking-wider text-white/80">
            Recommended action
          </p>
          <p className="mt-1.5 text-sm font-medium leading-relaxed text-white">
            Send a 10% win-back offer to those 3 customers — likely <b>+₹2,100</b> this week.
          </p>
          <div className="mt-3 h-8">
            <AnimatePresence mode="wait" initial={false}>
              {!approved ? (
                <motion.span
                  key="approve"
                  exit={reduced ? undefined : { opacity: 0, scale: 0.92 }}
                  transition={{ duration: 0.18 }}
                  className="inline-flex items-center gap-2 rounded-lg bg-white px-3.5 py-1.5 text-xs font-bold text-[#5448d9]"
                >
                  Approve
                  <svg className="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
                    <path strokeLinecap="round" strokeLinejoin="round" d="M5 12h14m-6-6l6 6-6 6" />
                  </svg>
                </motion.span>
              ) : (
                <motion.span
                  key="approved"
                  initial={reduced ? false : { opacity: 0, scale: 0.9 }}
                  animate={{ opacity: 1, scale: 1 }}
                  transition={{ type: "spring", stiffness: 420, damping: 24 }}
                  className="inline-flex items-center gap-2 rounded-lg bg-white/15 px-3.5 py-1.5 text-xs font-bold text-white"
                >
                  <svg className="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={3} strokeLinecap="round" strokeLinejoin="round">
                    <path d="M20 6 9 17l-5-5" />
                  </svg>
                  Approved
                </motion.span>
              )}
            </AnimatePresence>
          </div>
        </motion.div>
        </div>
      </div>
    </div>
  );
}

export default function DailyBrief() {
  return (
    <section className="bg-white py-24">
      <Container>
        <div className="grid grid-cols-1 items-center gap-12 lg:grid-cols-2 lg:gap-16">
          {/* Copy */}
          <Reveal>
            <div>
              <p className="eyebrow mb-4 text-orange-600">Smarter decisions</p>
              <h2 className="text-3xl font-bold leading-[1.12] text-slate-900 sm:text-4xl">
                Open SmartSeller. <br />
                <span className="text-gradient">Know exactly what to do.</span>
              </h2>
              <p className="mt-5 text-lg leading-relaxed text-slate-500">
                Every morning, SmartSeller briefs you on what happened yesterday and the single best
                thing to do today — revenue, lost opportunities, and one-tap actions. No dashboards to
                dig through. The answers come to you.
              </p>
              <ul className="mt-6 space-y-3">
                {[
                  "What happened yesterday — revenue, orders, new customers",
                  "What you’re losing — abandoned carts, customers slipping away",
                  "Your next best action — recommended, ready to approve in one tap",
                ].map((t) => (
                  <li key={t} className="flex items-start gap-3 text-slate-600">
                    <svg className="mt-0.5 h-5 w-5 shrink-0 text-orange-500" fill="currentColor" viewBox="0 0 20 20">
                      <path fillRule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clipRule="evenodd" />
                    </svg>
                    <span className="text-[15px]">{t}</span>
                  </li>
                ))}
              </ul>
              <p className="mt-7 inline-flex items-center gap-2 rounded-full bg-orange-50 px-3.5 py-1.5 text-xs font-semibold uppercase tracking-wider text-orange-700">
                Included with SmartSeller — in your dashboard every morning
              </p>
            </div>
          </Reveal>

          {/* Self-assembling brief card */}
          <Reveal delay={0.1}>
            <BriefCard />
          </Reveal>
        </div>
      </Container>
    </section>
  );
}
