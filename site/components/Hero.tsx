"use client";

import { useEffect, useState } from "react";
import { motion, useReducedMotion } from "framer-motion";
import { SIGNUP_URL } from "@/lib/config";
import { Container } from "@/components/ui";
import Reveal, { EASE } from "@/components/Reveal";

// --- Entrance choreography (eyebrow → headline words → subhead → CTAs → proof) ---
const stagger = {
  hidden: {},
  show: { transition: { staggerChildren: 0.11, delayChildren: 0.1 } },
};
const rise = {
  hidden: { opacity: 0, y: 26, filter: "blur(10px)" },
  show: {
    opacity: 1,
    y: 0,
    filter: "blur(0px)",
    transition: { duration: 0.75, ease: EASE },
  },
};
const word = {
  hidden: { opacity: 0, y: "0.5em", filter: "blur(8px)" },
  show: {
    opacity: 1,
    y: 0,
    filter: "blur(0px)",
    transition: { duration: 0.6, ease: EASE },
  },
};

// A small, readable story: customer asks → bot sends a catalogue card (with a
// product photo) → customer shares address → bot confirms the order. Kept short so
// every bubble stays fully visible (the proof cards float OFF the chat, see below).
type ChatItem =
  | { type: "in"; text: string }
  | { type: "out"; text: string }
  | {
      type: "card";
      image: string;
      title: string;
      price: string;
      meta: string;
      cta: string;
    };

const chatMessages: ChatItem[] = [
  { type: "in", text: "Hi! 👋 Do you do a hair spa at home?" },
  {
    type: "card",
    image:
      "https://images.unsplash.com/photo-1560066984-138dadb4c035?auto=format&fit=crop&w=240&q=70",
    title: "Hair Spa · At Home",
    price: "₹799",
    meta: "60 min · with Seema",
    cta: "Book now",
  },
  { type: "in", text: "Perfect! Tomorrow 3 PM 🙏\n12 Green Park, New Delhi" },
  { type: "out", text: "✅ Booked! Tomorrow, 3 PM at 12 Green Park. See you then 🎉" },
];

function CheckIcon() {
  return (
    <svg className="h-4 w-4 shrink-0 text-orange-400" fill="currentColor" viewBox="0 0 20 20">
      <path
        fillRule="evenodd"
        d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
        clipRule="evenodd"
      />
    </svg>
  );
}

function PhoneMockup() {
  const reduced = useReducedMotion();
  // Reveal messages one by one (typing → bubble), then loop — the bot feels live.
  const [shown, setShown] = useState(0);
  const [typing, setTyping] = useState(false);
  useEffect(() => {
    // Reduced motion: show the full conversation statically, no loop.
    if (reduced) {
      setShown(chatMessages.length);
      setTyping(false);
      return;
    }
    let cancelled = false;
    const timers: ReturnType<typeof setTimeout>[] = [];
    const at = (ms: number, fn: () => void) => timers.push(setTimeout(() => !cancelled && fn(), ms));
    const run = () => {
      setShown(0);
      setTyping(false);
      let t = 600;
      chatMessages.forEach((_, i) => {
        at(t, () => setTyping(true));
        t += 850;
        at(t, () => { setTyping(false); setShown(i + 1); });
        t += 650;
      });
      at(t + 2800, run);
    };
    run();
    return () => { cancelled = true; timers.forEach(clearTimeout); };
  }, [reduced]);

  return (
    <div className="relative flex animate-float justify-center">
      {/* Layered glow behind the phone */}
      <div className="pointer-events-none absolute -inset-10 animate-drift rounded-full bg-orange-500/25 blur-3xl" />
      <div className="pointer-events-none absolute -inset-2 animate-drift-slow rounded-full bg-brand-light/10 blur-2xl" />

      {/* Phone frame */}
      <div className="relative w-72 rounded-[3rem] bg-gradient-to-b from-slate-700 to-slate-900 p-[3px] shadow-2xl shadow-black/60">
        <div className="overflow-hidden rounded-[2.9rem] bg-[#0B141A]">
          {/* Notch */}
          <div className="flex h-7 items-center justify-center bg-[#0B141A]">
            <div className="h-4 w-20 rounded-full bg-black/70" />
          </div>

          {/* WhatsApp header */}
          <div className="flex items-center gap-3 bg-[#202C33] px-4 py-3">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-emerald-700 text-sm font-bold text-white">
              S
            </div>
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-semibold text-white">Seema&#39;s Salon</p>
              <p className="flex items-center gap-1 text-xs text-emerald-400">
                <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-400" />
                online · AI bot
              </p>
            </div>
          </div>

          {/* Chat — messages stream in live (typing → bubble), then loop. Fixed height
              + bottom-aligned so the phone never resizes as bubbles appear. */}
          <div className="flex h-[268px] flex-col justify-end gap-2 overflow-hidden bg-[#0B141A] p-3">
            {chatMessages.slice(0, shown).map((m, i) =>
              m.type === "card" ? (
                <motion.div
                  key={i}
                  initial={{ opacity: 0, y: 10, scale: 0.96 }}
                  animate={{ opacity: 1, y: 0, scale: 1 }}
                  transition={{ duration: 0.3 }}
                  className="ml-auto w-[78%] overflow-hidden rounded-xl rounded-tr-none bg-[#005C4B] p-1.5"
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={m.image}
                    alt={m.title}
                    className="h-24 w-full rounded-lg object-cover"
                  />
                  <div className="px-1.5 pb-1 pt-2 text-white">
                    <div className="flex items-baseline justify-between gap-2">
                      <p className="text-xs font-semibold">{m.title}</p>
                      <p className="text-xs font-bold text-emerald-200">{m.price}</p>
                    </div>
                    <p className="mt-0.5 text-[10px] text-emerald-100/70">{m.meta}</p>
                    <div className="mt-2 rounded-md bg-white/15 py-1 text-center text-[11px] font-semibold text-white">
                      {m.cta}
                    </div>
                  </div>
                </motion.div>
              ) : (
                <motion.div
                  key={i}
                  initial={{ opacity: 0, y: 10, scale: 0.96 }}
                  animate={{ opacity: 1, y: 0, scale: 1 }}
                  transition={{ duration: 0.3 }}
                  className={`max-w-[82%] whitespace-pre-line rounded-xl px-3 py-2 text-xs leading-relaxed text-white ${
                    m.type === "in"
                      ? "rounded-tl-none bg-[#202C33]"
                      : "ml-auto rounded-tr-none bg-[#005C4B]"
                  }`}
                >
                  {m.text}
                </motion.div>
              ),
            )}
            {typing && (
              <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="flex w-12 items-center gap-1 rounded-xl rounded-tl-none bg-[#202C33] px-3 py-3">
                {[0, 0.15, 0.3].map((d) => (
                  <span key={d} className="h-1.5 w-1.5 animate-bounce rounded-full bg-slate-400" style={{ animationDelay: `${d}s` }} />
                ))}
              </motion.div>
            )}
          </div>

          {/* Input bar */}
          <div className="flex items-center gap-2 bg-[#0B141A] px-3 py-3">
            <div className="flex-1 rounded-full bg-[#2A3942] px-3 py-2 text-xs text-slate-500">
              Message…
            </div>
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-emerald-600">
              <svg className="h-4 w-4 text-white" fill="currentColor" viewBox="0 0 24 24">
                <path d="M2.01 21L23 12 2.01 3 2 10l15 2-15 2z" />
              </svg>
            </div>
          </div>
          <div className="flex h-5 items-center justify-center bg-[#0B141A]">
            <div className="h-1 w-24 rounded-full bg-slate-700" />
          </div>
        </div>
      </div>

      {/* Floating proof badges — hover at the phone's corners, clear of the chat
          so the conversation stays fully readable. They pop in after the phone. */}
      <motion.div
        initial={reduced ? false : { opacity: 0, y: 12, scale: 0.85 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ delay: 1.15, duration: 0.55, ease: EASE }}
        className="absolute -right-4 -top-4 z-10 flex items-center gap-2 rounded-2xl border border-slate-100 bg-white px-4 py-2.5 shadow-xl sm:-right-8"
      >
        <span className="flex h-6 w-6 items-center justify-center rounded-full bg-orange-100 text-xs text-orange-600">
          ✓
        </span>
        <div className="text-xs">
          <p className="font-semibold text-slate-900">Booking confirmed</p>
          <p className="text-slate-400">Tomorrow, 3PM · Seema&#39;s</p>
        </div>
      </motion.div>

      <motion.div
        initial={reduced ? false : { opacity: 0, y: -12, scale: 0.85 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ delay: 1.35, duration: 0.55, ease: EASE }}
        className="absolute -bottom-4 -left-4 z-10 flex items-center gap-2 rounded-2xl border border-slate-100 bg-white px-4 py-2.5 shadow-xl sm:-left-8"
      >
        <span className="text-lg">🛍️</span>
        <div className="text-xs">
          <p className="font-semibold text-slate-900">New order · ₹799</p>
          <p className="text-slate-400">Paid online · Hair Spa</p>
        </div>
      </motion.div>
    </div>
  );
}

export default function Hero() {
  const reduced = useReducedMotion();
  return (
    <section className="grain relative isolate overflow-hidden bg-ink">
      {/* Background system: dot grid + slowly drifting glows + bottom fade into the page */}
      <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-60" />
      <div className="animate-drift pointer-events-none absolute -left-40 top-24 h-[28rem] w-[28rem] rounded-full bg-orange-500/15 blur-[120px]" />
      <div className="animate-drift-slow pointer-events-none absolute -right-40 top-1/3 h-[28rem] w-[28rem] rounded-full bg-brand-light/15 blur-[120px]" />
      <div className="pointer-events-none absolute inset-x-0 bottom-0 h-32 bg-gradient-to-b from-transparent to-ink" />

      <Container className="relative w-full pb-20 pt-32 lg:pb-28 lg:pt-36">
        <div className="flex flex-col items-center gap-14 lg:flex-row lg:gap-20">
          {/* Copy — staggered entrance: kicker → headline words → subhead → CTAs → checks */}
          <motion.div
            variants={stagger}
            initial={reduced ? false : "hidden"}
            animate="show"
            className="flex-1 text-center lg:text-left"
          >
            {/* Category + product kicker. The live-green dot is the brand "always-on" signal. */}
            <motion.div
              variants={rise}
              className="mb-6 inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-3.5 py-1.5 text-xs font-semibold uppercase tracking-[0.16em] text-slate-300 backdrop-blur"
            >
              <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-[#23b486]" />
              The Business Growth OS
            </motion.div>

            <motion.h1
              variants={{ hidden: {}, show: { transition: { staggerChildren: 0.09 } } }}
              className="text-5xl font-bold leading-[1.05] tracking-tight text-white sm:text-6xl xl:text-7xl"
            >
              {"Grow your business.".split(" ").map((w) => (
                <motion.span key={w} variants={word} className="inline-block will-change-transform">
                  {w}&nbsp;
                </motion.span>
              ))}
              <br />
              <motion.span variants={rise} className="text-gradient-shimmer inline-block pb-1">
                We&apos;ll handle the rest.
              </motion.span>
            </motion.h1>

            <motion.p
              variants={rise}
              className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-slate-400 lg:mx-0"
            >
              <span className="font-semibold text-white">SmartSeller runs it for you</span> — answering
              every customer, taking every order and booking every appointment on WhatsApp and your
              website, 24/7 in Hindi, Hinglish or English.
            </motion.p>

            <motion.p
              variants={rise}
              className="mx-auto mt-4 max-w-xl text-base font-semibold text-slate-200 lg:mx-0"
            >
              More customers. Less work. Smarter decisions.
            </motion.p>

            <motion.div
              variants={rise}
              className="mt-9 flex flex-col justify-center gap-3 sm:flex-row lg:justify-start"
            >
              <a href={SIGNUP_URL} className="btn-primary">
                Try Free →
              </a>
              <a href="/#demo" className="btn-ghost-dark">
                See it work
              </a>
            </motion.div>

            <motion.div
              variants={rise}
              className="mt-9 flex flex-wrap items-center justify-center gap-x-6 gap-y-3 lg:justify-start"
            >
              {["Free to build & test", "No card needed", "Pay only to go live"].map((t) => (
                <div key={t} className="flex items-center gap-2 text-sm text-slate-400">
                  <CheckIcon />
                  {t}
                </div>
              ))}
            </motion.div>
          </motion.div>

          {/* Mockup — settles in after the copy leads */}
          <motion.div
            initial={reduced ? false : { opacity: 0, y: 36, scale: 0.95 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            transition={{ duration: 0.9, delay: 0.45, ease: EASE }}
            className="w-full max-w-xs flex-shrink-0 lg:w-auto lg:max-w-none"
          >
            <PhoneMockup />
          </motion.div>
        </div>

        {/* Stats bar — cells cascade in on scroll */}
        <div className="mt-20 grid grid-cols-2 gap-px overflow-hidden rounded-2xl border border-white/10 bg-white/5 md:grid-cols-4">
          {[
            { value: "24/7", label: "Always answered — never miss a sale" },
            { value: "5 min", label: "To go live — no code" },
            { value: "3", label: "Languages: Hindi · Hinglish · English" },
            { value: "₹0", label: "To start — pay only to go live" },
          ].map((s, i) => (
            <Reveal key={s.label} delay={i * 0.07} y={16} className="bg-ink-2 px-6 py-6 text-center">
              <p className="text-2xl font-bold text-orange-400 sm:text-3xl">{s.value}</p>
              <p className="mt-1 text-xs text-slate-500">{s.label}</p>
            </Reveal>
          ))}
        </div>

        {/* Scroll cue — invites exploration */}
        <motion.div
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ delay: 1.4 }}
          className="mt-10 flex justify-center"
        >
          <motion.div
            animate={reduced ? undefined : { y: [0, 7, 0] }}
            transition={{ repeat: Infinity, duration: 1.6, ease: "easeInOut" }}
            className="flex flex-col items-center gap-1 text-slate-500"
          >
            <span className="text-[10px] font-medium uppercase tracking-[0.2em]">Scroll</span>
            <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M19 14l-7 7-7-7" /></svg>
          </motion.div>
        </motion.div>
      </Container>
    </section>
  );
}
