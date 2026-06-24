"use client";

import { useEffect, useRef, useState } from "react";
import { motion, useScroll, useTransform, useReducedMotion, type MotionValue } from "framer-motion";
import Meera from "@/components/Meera";

// FlowScene — the signature scroll-driven beat. As you scroll one pinned screen,
// the website's whole meaning plays out: scattered customer messages from every
// channel get pulled into ONE SmartSeller hub, the AI fires back orders & bookings,
// and the owner ends up free + growing. Built on framer-motion useScroll/useTransform
// (no new dependency), and falls back to a static composed state for reduced motion.

const CHANNELS = [
  { key: "wa", label: "WhatsApp", emoji: "💬", color: "#25D366", sx: -280, sy: -10, msg: "Do you deliver?" },
  { key: "web", label: "Website", emoji: "🌐", color: "#3b82f6", sx: 280, sy: -10, msg: "Added to cart…" },
  { key: "ig", label: "Instagram", emoji: "📸", color: "#E1306C", sx: -190, sy: 170, msg: "Price for this?" },
  { key: "ads", label: "Ads", emoji: "📊", color: "#f59e0b", sx: 190, sy: 170, msg: "Clicked your ad" },
];

function ChannelNode({ ch, p, factor }: { ch: (typeof CHANNELS)[number]; p: MotionValue<number>; factor: number }) {
  // Each channel flies from its scattered spot into the centre as you scroll. The
  // scatter scales down on smaller screens (factor) so nothing flies off a phone.
  const x = useTransform(p, [0.1, 0.44], [ch.sx * factor, 0]);
  const y = useTransform(p, [0.1, 0.44], [ch.sy * factor, 0]);
  // Visible from the very first frame, then fully merge INTO the hub (no leftover
  // overlapping panels at the end).
  const opacity = useTransform(p, [0, 0.38, 0.46], [1, 1, 0]);
  const scale = useTransform(p, [0.1, 0.44], [1, 0.35]);
  return (
    <motion.div style={{ x, y, opacity, scale }} className="absolute">
      <div className="flex items-center gap-2 rounded-2xl border border-white/10 bg-white/[0.06] px-2 py-2 backdrop-blur sm:px-3">
        <span className="grid h-7 w-7 place-items-center rounded-full text-sm" style={{ backgroundColor: `${ch.color}22` }}>{ch.emoji}</span>
        {/* On phones the chips become icon-only so all four fit around the hub. */}
        <div className="hidden text-left sm:block">
          <p className="text-[10px] font-semibold uppercase tracking-wide text-slate-400">{ch.label}</p>
          <p className="text-xs text-slate-200">{ch.msg}</p>
        </div>
      </div>
    </motion.div>
  );
}

export default function FlowScene() {
  const ref = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const reduce = useReducedMotion();
  const { scrollYProgress: p } = useScroll({ target: ref, offset: ["start start", "end end"] });

  // Scale the channel scatter to the screen so chips never fly off a phone.
  const [factor, setFactor] = useState(1);
  useEffect(() => {
    const compute = () => setFactor(window.innerWidth < 640 ? 0.5 : window.innerWidth < 1024 ? 0.78 : 1);
    compute();
    window.addEventListener("resize", compute);
    return () => window.removeEventListener("resize", compute);
  }, []);

  // Hide the site nav while this section is pinned (full-screen immersive), restore
  // it as soon as you scroll out.
  useEffect(() => {
    const el = stageRef.current;
    if (!el) return;
    const io = new IntersectionObserver(
      ([e]) => window.dispatchEvent(new CustomEvent("flowscene-active", { detail: e.intersectionRatio > 0.85 })),
      { threshold: [0, 0.6, 0.85, 1] },
    );
    io.observe(el);
    return () => {
      io.disconnect();
      window.dispatchEvent(new CustomEvent("flowscene-active", { detail: false }));
    };
  }, []);

  // Act captions — crisp crossfade (minimal overlap so two lines never sit on top of
  // each other). cap1 is visible from frame 0 so the section never pins on a blank.
  const cap1 = useTransform(p, [0, 0.18, 0.22], [1, 1, 0]);
  const cap2 = useTransform(p, [0.22, 0.26, 0.42, 0.46], [0, 1, 1, 0]);
  const cap3 = useTransform(p, [0.46, 0.5, 0.62, 0.66], [0, 1, 1, 0]);
  const cap4 = useTransform(p, [0.66, 0.7, 1, 1], [0, 1, 1, 1]);

  // Hub: appears as the channels converge and STAYS as the clean final image.
  const hubScale = useTransform(p, [0.18, 0.46], [0.5, 1]);
  const hubOpacity = useTransform(p, [0.16, 0.32], [0, 1]);
  const hubGlow = useTransform(p, [0.3, 0.55], [0.15, 0.5]);
  const linesOpacity = useTransform(p, [0.2, 0.34, 0.44, 0.5], [0, 0.6, 0.6, 0]);

  // Act 3 — AI fires back results (gone before growth, so nothing overlaps).
  const resultOpacity = useTransform(p, [0.5, 0.57, 0.66, 0.72], [0, 1, 1, 0]);
  const resultScale = useTransform(p, [0.5, 0.57], [0.85, 1]);

  // Act 4 — growth + Meera thriving.
  const growthOpacity = useTransform(p, [0.75, 0.84], [0, 1]);
  const growthY = useTransform(p, [0.75, 0.86], [24, 0]);

  // Reduced motion / no-JS: a clean static composition that still tells the story.
  if (reduce) {
    return (
      <section id="how-it-works" className="grain relative isolate overflow-hidden bg-ink py-24">
        <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
        <div className="container-px relative mx-auto max-w-3xl text-center">
          <p className="eyebrow mb-4 justify-center text-orange-400">How it works</p>
          <h2 className="text-3xl font-bold text-white sm:text-4xl">Every channel, into one platform.</h2>
          <p className="mx-auto mt-4 max-w-xl text-slate-400">
            WhatsApp, Instagram and your website all flow into SmartSeller — the AI answers, takes
            orders and books appointments, so you grow while you focus on your craft.
          </p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-2">
            {CHANNELS.map((c) => (
              <span key={c.key} className="rounded-full border border-white/10 bg-white/5 px-3 py-1.5 text-sm text-slate-300">{c.emoji} {c.label}</span>
            ))}
          </div>
        </div>
      </section>
    );
  }

  return (
    <section ref={ref} id="how-it-works" className="relative" style={{ height: "200vh" }}>
      {/* pinned stage */}
      <div ref={stageRef} className="grain sticky top-0 flex h-screen items-center justify-center overflow-hidden bg-ink">
        <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
        <div className="pointer-events-none absolute -left-40 top-1/4 h-[26rem] w-[26rem] rounded-full bg-orange-500/10 blur-[120px]" />
        <div className="pointer-events-none absolute -right-40 bottom-1/4 h-[26rem] w-[26rem] rounded-full bg-blue-600/10 blur-[120px]" />

        {/* eyebrow */}
        <p className="eyebrow absolute top-[12%] left-1/2 -translate-x-1/2 text-orange-400">How it works</p>

        {/* captions (stacked, crossfaded) */}
        <div className="absolute top-[18%] left-1/2 w-full max-w-xl -translate-x-1/2 px-6 text-center">
          {[
            { mv: cap1, t: "Customers find you everywhere.", s: "Instagram, your website, WhatsApp, your ads — leads scattered across every channel." },
            { mv: cap2, t: "SmartSeller connects every channel into one brain.", s: "One platform sees it all — and never lets a lead slip away." },
            { mv: cap3, t: "It replies, recovers carts, books and sells — for you.", s: "An Instagram comment becomes a WhatsApp order. A forgotten cart gets recovered. Automatically." },
            { mv: cap4, t: "Then it learns from your data and grows you.", s: "Smarter ads, better-timed messages, more orders — you just list your products." },
          ].map((c, i) => (
            <motion.div key={i} style={{ opacity: c.mv }} className="absolute inset-x-0">
              <h2 className="text-2xl font-bold text-white sm:text-3xl">{c.t}</h2>
              <p className="mx-auto mt-3 max-w-md text-sm text-slate-400 sm:text-base">{c.s}</p>
            </motion.div>
          ))}
        </div>

        {/* central stage */}
        <div className="relative grid h-72 w-72 place-items-center">
          {/* connector lines (fade in as channels converge) */}
          <motion.svg style={{ opacity: linesOpacity }} className="pointer-events-none absolute overflow-visible" width="1" height="1">
            {CHANNELS.map((c) => (
              <line key={c.key} x1="0" y1="0" x2={c.sx * factor} y2={c.sy * factor} stroke="url(#g)" strokeWidth="2" strokeDasharray="4 5" />
            ))}
            <defs>
              <linearGradient id="g" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#7b42e5" />
                <stop offset="100%" stopColor="#5448d9" />
              </linearGradient>
            </defs>
          </motion.svg>

          {/* channels flying in */}
          {CHANNELS.map((c) => (
            <ChannelNode key={c.key} ch={c} p={p} factor={factor} />
          ))}

          {/* the hub */}
          <motion.div style={{ scale: hubScale, opacity: hubOpacity }} className="relative">
            <motion.div style={{ opacity: hubGlow }} className="absolute -inset-8 rounded-[2rem] bg-[#6a47e1] blur-2xl" />
            <div className="relative flex flex-col items-center gap-1 rounded-3xl border border-white/15 bg-gradient-to-br from-[#5448d9] to-[#7b42e5] px-7 py-5 shadow-2xl">
              <span className="text-2xl">⚡</span>
              <p className="text-sm font-bold text-white">SmartSeller</p>
              <p className="text-[10px] uppercase tracking-wider text-white/70">One dashboard</p>
            </div>
          </motion.div>

          {/* AI results — the cross-channel funnels firing */}
          <motion.div style={{ opacity: resultOpacity, scale: resultScale }} className="absolute -bottom-28 flex flex-wrap justify-center gap-2 w-80">
            <div className="flex items-center gap-1.5 rounded-xl border border-pink-400/30 bg-pink-500/15 px-3 py-2 text-xs font-semibold text-pink-200">📸→💬 IG comment → WhatsApp</div>
            <div className="flex items-center gap-1.5 rounded-xl border border-amber-400/30 bg-amber-500/15 px-3 py-2 text-xs font-semibold text-amber-200">🛒 Cart recovered · ₹799</div>
            <div className="flex items-center gap-1.5 rounded-xl border border-blue-400/30 bg-blue-500/15 px-3 py-2 text-xs font-semibold text-blue-200">✓ Booking · 3 PM</div>
          </motion.div>

          {/* growth + Meera */}
          <motion.div style={{ opacity: growthOpacity, y: growthY }} className="absolute -bottom-32 flex flex-col items-center gap-3">
            <Meera variant="face" mood="thriving" className="h-14 w-14" />
            <div className="flex gap-4 text-center">
              {[
                { n: "+38%", l: "more orders" },
                { n: "24/7", l: "answered" },
                { n: "0", l: "missed leads" },
              ].map((s) => (
                <div key={s.l}>
                  <p className="text-lg font-bold text-white">{s.n}</p>
                  <p className="text-[10px] uppercase tracking-wide text-slate-400">{s.l}</p>
                </div>
              ))}
            </div>
            <p className="text-sm font-semibold text-white">You list your products. <span className="text-gradient">We do everything else.</span></p>
          </motion.div>
        </div>

        {/* scroll hint */}
        <motion.div style={{ opacity: cap1 }} className="absolute bottom-8 left-1/2 -translate-x-1/2 text-xs text-slate-500">
          ↓ scroll
        </motion.div>
      </div>
    </section>
  );
}
