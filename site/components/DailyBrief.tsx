"use client";

import { useRef } from "react";
import { AnimatePresence, motion, useInView, useReducedMotion } from "framer-motion";
import Reveal from "@/components/Reveal";
import { Container } from "@/components/ui";
import useDemoTimeline from "@/components/demo/useDemoTimeline";
import Ticker from "@/components/demo/Ticker";
import { WaTicks } from "@/components/demo/WhatsAppDemo";

// The Daily Business Brief — the product's soul (MANIFESTO) and the "smarter
// decisions" proof. The brief card visibly assembles itself: stats count up,
// the attention line writes itself word by word, and a concrete recommended
// action arrives with an Approve affordance. Then the PAYOFF: on approve, the
// three WhatsApp cart reminders visibly go out (mini chat bubbles, ✓✓ ticks
// landing) — approve → sent, cause and effect on one card. Copy left, live
// self-playing dark brief-card right. In-view gated + reduced-motion safe
// (final state rendered statically). Loops with a long hold; the whole card
// body is keyed on the timeline's `loop` counter so the reset crossfades
// (same pattern as DashboardMock) instead of visibly unwinding.

const STATS = [
  { v: 12400, money: true, l: "Revenue", up: "+18%" },
  { v: 9, money: false, l: "Orders", up: "+2" },
  { v: 4, money: false, l: "New customers", up: "+4" },
];

const ATTENTION_TEXT =
  "3 customers added products to their cart yesterday but didn’t check out · Hair Spa is nearly fully booked tomorrow.";

const ACTION_TEXT =
  "Those 3 carts are worth ₹2,150. Send each customer a WhatsApp reminder with 10% off to finish checkout?";

// The payoff: the approved reminders actually going out on WhatsApp.
// (WhatsApp green lives ONLY inside these chat-bubble elements, per brand rules.)
const REMINDERS = [
  {
    name: "Priya",
    text: "Hi Priya! Your Rose Face Mist is still in your cart — complete your order with 10% off ✨",
    time: "8:02 AM",
  },
  {
    name: "Aman",
    text: "Hi Aman! Your Argan Hair Serum is waiting in your cart — finish your order with 10% off 🌿",
    time: "8:02 AM",
  },
  {
    name: "Kavita",
    text: "Hi Kavita! Your Vitamin C Glow Kit is still in your cart — it’s 10% off if you order today 💜",
    time: "8:02 AM",
  },
];

// events: 0 header · 1 stats · 2 attention line · 3 recommended action ·
//         4 approved · 5–7 reminder bubbles going out · 8 ✓✓ delivered + counter
// Pacing: ~200ms/word before the next beat (the action line gets a long read
// before the auto-approve), then the sends fire like a quick queue and the
// delivered state holds for a generous finale.
const DELAYS = [500, 700, 1400, 3000, 3800, 900, 700, 700, 1100];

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
  const { step, loop } = useDemoTimeline({ delays: DELAYS, active: inView, loopPauseMs: 6000 });

  const showStats = step >= 2;
  const showAttention = step >= 3;
  const showAction = step >= 4;
  const approved = step >= 5;
  const sentCount = Math.max(0, Math.min(REMINDERS.length, step - 5)); // reminders visible
  const delivered = step >= 9;

  return (
    // Framing distinct from the dashboard demo card further down the page: a thin
    // brand-gradient frame + a lighter banded header, so this reads as "your
    // morning brief document", not another CRM screen.
    <div
      ref={ref}
      className="rounded-3xl bg-gradient-to-br from-brand/60 via-brand-light/25 to-white/10 p-px shadow-2xl shadow-[#5448d9]/20"
    >
      <div className="grain relative overflow-hidden rounded-[calc(1.5rem-1px)] bg-ink">
        {/* Loop-keyed crossfade reset: exiting children are frozen by
            AnimatePresence, so the finished brief fades out whole and a fresh
            run fades in — no stats unwinding, no rows vanishing mid-air. Under
            reduced motion the timeline never loops, so this never fires. */}
        <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={loop}
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={reduced ? undefined : { opacity: 0 }}
          transition={{ duration: 0.35, ease: "easeOut" }}
        >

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
          <p className="mt-1.5 text-sm font-medium leading-relaxed text-white">{ACTION_TEXT}</p>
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

        {/* The payoff — approve → the reminders visibly go out on WhatsApp */}
        <motion.div
          initial={reduced ? false : { opacity: 0, y: 12 }}
          animate={sentCount > 0 ? { opacity: 1, y: 0 } : {}}
          transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
          style={sentCount > 0 ? undefined : { opacity: 0 }}
          className="mt-3 rounded-xl border border-white/10 bg-white/[0.03] p-3"
        >
          <p className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">
            Going out on WhatsApp
          </p>
          <div className="mt-2 space-y-1.5">
            {REMINDERS.map((r, i) => {
              const sent = sentCount >= i + 1;
              return (
                <motion.div
                  key={r.name}
                  initial={reduced ? false : { opacity: 0, y: 8, scale: 0.98 }}
                  animate={sent ? { opacity: 1, y: 0, scale: 1 } : {}}
                  transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
                  // display (not unmount) keeps the copy in the SSR markup while
                  // the queue still visibly grows row by row as each send fires.
                  style={sent ? undefined : { display: "none" }}
                  className="flex items-start gap-2"
                >
                  <span className="mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-full bg-white/10 text-[10px] font-bold text-slate-300">
                    {r.name.charAt(0)}
                  </span>
                  {/* Mini outgoing WhatsApp bubble — WA green only inside chat elements */}
                  <div className="min-w-0 rounded-lg rounded-tl-none bg-[#005C4B] px-2.5 py-1.5">
                    <p className="text-[11px] leading-relaxed text-[#E9EDEF]">{r.text}</p>
                    <span className="mt-0.5 flex items-center justify-end gap-1 text-[9px] text-[#8696A0]">
                      {r.time}
                      <WaTicks read={delivered} />
                    </span>
                  </div>
                </motion.div>
              );
            })}
          </div>
          {/* Counter — fixed-height slot so its arrival doesn't jump the card */}
          <div className="mt-2 h-4 text-center">
            <motion.p
              initial={reduced ? false : { opacity: 0, y: 4 }}
              animate={delivered ? { opacity: 1, y: 0 } : {}}
              transition={{ duration: 0.3 }}
              style={delivered ? undefined : { opacity: 0 }}
              className="inline-flex items-center gap-1.5 text-[10.5px] font-semibold text-slate-300"
            >
              3 reminders sent · <WaTicks read /> delivered
            </motion.p>
          </div>
        </motion.div>
        </div>

        </motion.div>
        </AnimatePresence>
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
                thing to do today — revenue, lost opportunities, and one-tap actions. You approve;
                SmartSeller does the work.
              </p>
              <ul className="mt-6 space-y-3">
                {[
                  "What happened yesterday — revenue, orders, new customers",
                  "What you’re losing — abandoned carts, customers slipping away",
                  "Your next best action — approve it, and SmartSeller sends the messages for you",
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
