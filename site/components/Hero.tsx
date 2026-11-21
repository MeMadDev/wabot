"use client";

import { useEffect, useState } from "react";
import { motion, useReducedMotion } from "framer-motion";
import { SIGNUP_URL } from "@/lib/config";
import { Container } from "@/components/ui";
import { EASE } from "@/components/Reveal";
import PhoneFrame from "@/components/demo/PhoneFrame";
import {
  WA_BG,
  WA_IN,
  WA_OUT,
  WA_MUTED,
  WA_TICK_READ,
  WaTicks,
  WaTypingDots,
  WaInputBar,
} from "@/components/demo/WhatsAppDemo";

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
// product photo) → customer shares address → bot confirms the order. Styled in
// the same WhatsApp visual language as the live-demo phone (WaTicks / typing
// dots / encrypted chip reused). Once the booking confirms, the visual
// crossfades to the owner's side — a mini dashboard snap where THAT booking
// lands — then back, so the hero shows cause → effect on loop.
type ChatItem =
  | { type: "in"; text: string; time: string }
  | { type: "out"; text: string; time: string }
  | {
      type: "card";
      image: string;
      title: string;
      price: string;
      meta: string;
      cta: string;
      time: string;
    };

const chatMessages: ChatItem[] = [
  { type: "in", text: "Hi! 👋 Do you do a hair spa at home?", time: "11:02" },
  {
    type: "card",
    image:
      "https://images.unsplash.com/photo-1560066984-138dadb4c035?auto=format&fit=crop&w=240&q=70",
    title: "Hair Spa · At Home",
    price: "₹799",
    meta: "60 min · with Seema",
    cta: "Book now",
    time: "11:02",
  },
  { type: "in", text: "Perfect! Tomorrow 3 PM 🙏\n12 Green Park, New Delhi", time: "11:03" },
  { type: "out", text: "✅ Booked! Tomorrow, 3 PM at 12 Green Park. See you then 🎉", time: "11:03" },
];

function CheckIcon() {
  return (
    <svg className="h-3.5 w-3.5 shrink-0 text-orange-400 sm:h-4 sm:w-4" fill="currentColor" viewBox="0 0 20 20">
      <path
        fillRule="evenodd"
        d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z"
        clipRule="evenodd"
      />
    </svg>
  );
}

// HeroDashSnap — the owner's side of the hero story: a compact, static-ish
// dashboard snapshot in the SAME visual language as the demo section's
// DashboardMock (ink card, Live pill, stat tiles, purple-tag landing row), so
// it reads as the same product. Its content mirrors the hero chat exactly —
// the ₹799 Hair Spa booking at 12 Green Park is the highlighted new row.
function HeroDashSnap() {
  return (
    <div className="grain relative w-full overflow-hidden rounded-[2rem] border border-white/10 bg-ink p-4 shadow-2xl shadow-[#5448d9]/15">
      {/* Header — mirrors DashboardMock's header treatment */}
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-white">Seema&#39;s Salon</p>
          <p className="text-[11px] text-slate-500">Your SmartSeller dashboard</p>
        </div>
        <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-[#23b486]/10 px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-[#23b486]">
          <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" />
          Live
        </span>
      </div>

      {/* Stats — the booking just ticked them up */}
      <div className="mt-3 grid grid-cols-3 gap-2">
        {[
          { value: "7", label: "Bookings today", tick: "▲ 1" },
          { value: "₹6,240", label: "Revenue today", tick: "▲ ₹799" },
          { value: "0", label: "Needs a reply", tick: null },
        ].map((s) => (
          <div key={s.label} className="rounded-xl border border-white/10 bg-white/[0.03] p-2.5">
            <p className="text-[15px] font-bold text-white">{s.value}</p>
            <p className="mt-0.5 text-[9.5px] leading-tight text-slate-500">{s.label}</p>
            <div className="mt-1 h-[14px]">
              {s.tick && (
                <p className="text-[10px] font-semibold text-[#bcaef2]">{s.tick}</p>
              )}
            </div>
          </div>
        ))}
      </div>

      {/* Activity — the chat's booking lands as the highlighted new row */}
      <div className="mt-3">
        <div className="flex items-center justify-between">
          <p className="text-[11px] font-semibold uppercase tracking-wider text-slate-500">
            Latest bookings
          </p>
          <span className="rounded-full bg-white/5 px-2 py-0.5 text-[10px] font-semibold text-slate-400">
            All caught up ✓
          </span>
        </div>

        <div className="mt-2 space-y-2">
          <div className="rounded-xl border border-[#5448d9]/50 bg-[#5448d9]/10 p-2.5">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <p className="truncate text-[12.5px] font-semibold text-white">
                  Hair Spa · At Home — ₹799
                </p>
                <p className="mt-0.5 text-[11px] text-slate-400">Tomorrow, 3 PM · 12 Green Park</p>
              </div>
              <span
                className="shrink-0 rounded-full px-2 py-0.5 text-[9px] font-bold uppercase tracking-wider text-white"
                style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
              >
                Booked by SmartSeller
              </span>
            </div>
          </div>

          {[
            { title: "Party makeup · Anjali", sub: "Today, 6 PM · Paid ₹2,400" },
            { title: "Bridal trial · Kavya", sub: "Sat, 11 AM · Advance paid" },
          ].map((r) => (
            <div key={r.title} className="rounded-xl border border-white/10 bg-white/[0.03] p-2.5">
              <p className="truncate text-[12.5px] font-medium text-slate-200">{r.title}</p>
              <p className="mt-0.5 text-[11px] text-slate-500">{r.sub}</p>
            </div>
          ))}
        </div>

        <p className="mt-3 text-center text-[10px] text-slate-400">
          You didn&#39;t touch your phone. SmartSeller handled it.
        </p>
      </div>
    </div>
  );
}

function PhoneMockup() {
  const reduced = useReducedMotion();
  // Reveal messages one by one (typing → bubble). After the booking confirms,
  // hold ~2s, crossfade to the owner's dashboard snap (~5.5s) showing that
  // booking landed, crossfade back, and the chat loop restarts.
  const [shown, setShown] = useState(0);
  const [typing, setTyping] = useState(false);
  const [view, setView] = useState<"chat" | "dash">("chat");
  useEffect(() => {
    // Reduced motion: show the full conversation statically — no loop, no
    // alternation, no timers.
    if (reduced) {
      setShown(chatMessages.length);
      setTyping(false);
      setView("chat");
      return;
    }
    let cancelled = false;
    const timers: ReturnType<typeof setTimeout>[] = [];
    const at = (ms: number, fn: () => void) => timers.push(setTimeout(() => !cancelled && fn(), ms));
    const run = () => {
      setView("chat");
      setShown(0);
      setTyping(false);
      let t = 600;
      chatMessages.forEach((_, i) => {
        at(t, () => setTyping(true));
        t += 850;
        at(t, () => { setTyping(false); setShown(i + 1); });
        t += 650;
      });
      // Booking confirmed → hold 2s → owner's dashboard for 5.5s → loop.
      at(t + 2000, () => setView("dash"));
      at(t + 7500, run);
    };
    run();
    return () => { cancelled = true; timers.forEach(clearTimeout); };
  }, [reduced]);

  // The typing bubble sits on the side of whoever sends the NEXT message,
  // exactly like the live-demo WhatsApp phone.
  const nextIsCustomer = chatMessages[shown]?.type === "in";

  return (
    <div className="relative flex animate-float justify-center">
      {/* Extra hero-strength glow (PhoneFrame carries the base glow) */}
      <div className="pointer-events-none absolute -inset-10 animate-drift rounded-full bg-orange-500/25 blur-3xl" />
      <div className="pointer-events-none absolute -inset-2 animate-drift-slow rounded-full bg-brand-light/10 blur-2xl" />

      {/* Alternating visual: the customer's chat (phone) ⇄ the owner's
          dashboard snap. Both share the phone's footprint — the dash layer is
          absolutely positioned over it — so the crossfade never shifts layout. */}
      <div className="relative w-full max-w-[300px]">
        <motion.div
          initial={false}
          animate={{ opacity: view === "chat" ? 1 : 0, scale: view === "chat" ? 1 : 0.985 }}
          transition={{ duration: 0.6, ease: EASE }}
          className="will-change-transform"
        >
      {/* Shared demo-phone shell — same device family + WhatsApp treatment as
          the live-demo section (WaTicks / WaTypingDots / WaInputBar reused). */}
      <PhoneFrame screen={WA_BG} dark>
        {/* WhatsApp header */}
        <div className="flex items-center gap-3 px-4 py-3" style={{ backgroundColor: WA_IN }}>
          <span
            className="grid h-9 w-9 shrink-0 place-items-center rounded-full text-sm font-bold text-white"
            style={{ backgroundImage: "linear-gradient(135deg,#5448d9,#7b42e5)" }}
          >
            S
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-semibold text-[#E9EDEF]">Seema&#39;s Salon</p>
            <p className="text-[11px]" style={{ color: WA_MUTED }}>
              online
            </p>
          </div>
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-white/5 px-2 py-1 text-[9px] font-semibold uppercase tracking-wider text-[#E9EDEF]/70">
            <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" />
            SmartSeller replying
          </span>
        </div>

        {/* Chat — messages stream in live (typing → bubble), then loop. Fixed
            height + bottom-aligned so the phone never resizes; the top fade
            mask dissolves older bubbles like the live demo. */}
        <div
          className="relative flex h-[300px] flex-col justify-end gap-1.5 overflow-hidden p-3 pt-8"
          style={{ backgroundColor: WA_BG }}
        >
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

          {chatMessages.slice(0, shown).map((m, i) => {
            // SmartSeller's ticks turn blue (read) once the customer acts next.
            const read = shown >= i + 2;
            if (m.type === "card") {
              return (
                <motion.div
                  key={i}
                  initial={reduced ? false : { opacity: 0, y: 10, scale: 0.96 }}
                  animate={{ opacity: 1, y: 0, scale: 1 }}
                  transition={{ duration: 0.3 }}
                  className="flex justify-end"
                >
                  <div
                    className="w-[80%] overflow-hidden rounded-lg rounded-tr-none p-1.5 shadow-sm"
                    style={{ backgroundColor: WA_OUT }}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src={m.image} alt={m.title} className="h-20 w-full rounded-md object-cover" />
                    <div className="px-1 pb-0.5 pt-1.5">
                      <div className="flex items-baseline justify-between gap-2">
                        <p className="text-xs font-semibold text-[#E9EDEF]">{m.title}</p>
                        <p className="text-xs font-bold text-[#E9EDEF]">{m.price}</p>
                      </div>
                      <p className="mt-0.5 text-[10px] text-[#E9EDEF]/70">{m.meta}</p>
                      <span
                        className="mt-0.5 flex items-center justify-end gap-1 text-[9.5px]"
                        style={{ color: WA_MUTED }}
                      >
                        {m.time}
                        <WaTicks read={read} />
                      </span>
                      {/* Template CTA row — same treatment as approved WA templates */}
                      <div
                        className="mt-1 flex items-center justify-center border-t pt-1.5 text-[12px] font-medium"
                        style={{ borderColor: "rgba(134,150,160,0.25)", color: WA_TICK_READ }}
                      >
                        {m.cta}
                      </div>
                    </div>
                  </div>
                </motion.div>
              );
            }
            const mine = m.type === "out";
            return (
              <motion.div
                key={i}
                initial={reduced ? false : { opacity: 0, y: 10, scale: 0.96 }}
                animate={{ opacity: 1, y: 0, scale: 1 }}
                transition={{ duration: 0.3 }}
                className={`flex ${mine ? "justify-end" : "justify-start"}`}
              >
                <div
                  className={`max-w-[82%] rounded-lg px-2.5 py-1.5 shadow-sm ${
                    mine ? "rounded-tr-none" : "rounded-tl-none"
                  }`}
                  style={{ backgroundColor: mine ? WA_OUT : WA_IN }}
                >
                  <p className="whitespace-pre-line text-[12.5px] leading-[1.45] text-[#E9EDEF]">
                    {m.text}
                  </p>
                  <span
                    className="mt-0.5 flex items-center justify-end gap-1 text-[9.5px]"
                    style={{ color: WA_MUTED }}
                  >
                    {m.time}
                    {mine && <WaTicks read={read} />}
                  </span>
                </div>
              </motion.div>
            );
          })}
          {typing && (
            <motion.div
              initial={{ opacity: 0, y: 8, scale: 0.96 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              transition={{ duration: 0.25 }}
              className={`flex ${nextIsCustomer ? "justify-start" : "justify-end"}`}
            >
              <span
                className={`rounded-lg px-2 py-1 ${nextIsCustomer ? "rounded-tl-none" : "rounded-tr-none"}`}
                style={{ backgroundColor: nextIsCustomer ? WA_IN : WA_OUT }}
              >
                <WaTypingDots />
              </span>
            </motion.div>
          )}
        </div>

        <WaInputBar />
      </PhoneFrame>
        </motion.div>

        {/* The owner's view — crossfades in over the phone's exact footprint
            (vertically centered; decorative twin of the chat, so aria-hidden).
            Under reduced motion it never renders: no timers, no alternation. */}
        {!reduced && (
          <motion.div
            initial={false}
            animate={{ opacity: view === "dash" ? 1 : 0, scale: view === "dash" ? 1 : 0.985 }}
            transition={{ duration: 0.6, ease: EASE }}
            className="pointer-events-none absolute inset-0 flex items-center will-change-transform"
            aria-hidden
          >
            <HeroDashSnap />
          </motion.div>
        )}
      </div>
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
          {/* Copy — rendered in its final state on the server (initial={false}): the
              headline is the page's main content, so it must be visible at first paint,
              not after the JS bundle hydrates (slow phones saw a blank hero for ~13s). */}
          <motion.div
            variants={stagger}
            initial={false}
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

            {/* Proof checks — one thin inline strip on mobile, roomier on sm+ */}
            <motion.div
              variants={rise}
              className="mt-7 flex flex-wrap items-center justify-center gap-x-3.5 gap-y-1.5 sm:mt-9 sm:gap-x-6 sm:gap-y-3 lg:justify-start"
            >
              {["Free to build & test", "No card needed", "Pay only to go live"].map((t) => (
                <div
                  key={t}
                  className="flex items-center gap-1.5 text-xs text-slate-400 sm:gap-2 sm:text-sm"
                >
                  <CheckIcon />
                  {t}
                </div>
              ))}
            </motion.div>
          </motion.div>

          {/* Mockup — settles in after the copy leads */}
          <motion.div
            initial={reduced ? false : { y: 36, scale: 0.95 }}
            animate={{ y: 0, scale: 1 }}
            transition={{ duration: 0.9, delay: 0.45, ease: EASE }}
            className="w-full max-w-xs flex-shrink-0 lg:w-auto lg:max-w-none"
          >
            <PhoneMockup />
          </motion.div>
        </div>

        {/* Stats bar — a 4-in-a-row micro strip on mobile (one thin band),
            the roomy 4-cell bar on desktop. Cells cascade in on scroll. */}
        <div className="mt-12 grid grid-cols-4 gap-px overflow-hidden rounded-xl border border-white/10 bg-white/5 sm:mt-20 sm:grid-cols-2 sm:rounded-2xl md:grid-cols-4">
          {[
            { value: "24/7", short: "Always answered", label: "Always answered — never miss a sale" },
            { value: "5 min", short: "To go live", label: "To go live — no code" },
            { value: "3", short: "Languages", label: "Languages: Hindi · Hinglish · English" },
            { value: "₹0", short: "To start", label: "To start — pay only to go live" },
          ].map((s) => (
            <div
              key={s.label}
                            className="bg-ink-2 px-1.5 py-3 text-center sm:px-6 sm:py-6"
            >
              <p className="text-sm font-bold text-orange-400 sm:text-2xl md:text-3xl">{s.value}</p>
              <p className="mt-0.5 text-xs leading-tight text-slate-500 sm:mt-1">
                <span className="sm:hidden">{s.short}</span>
                <span className="hidden sm:inline">{s.label}</span>
              </p>
            </div>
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
            <span className="text-xs font-medium uppercase tracking-[0.2em]">Scroll</span>
            <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}><path strokeLinecap="round" strokeLinejoin="round" d="M19 14l-7 7-7-7" /></svg>
          </motion.div>
        </motion.div>
      </Container>
    </section>
  );
}
