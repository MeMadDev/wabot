"use client";

import { useEffect, useRef, useState } from "react";
import { motion, AnimatePresence, useScroll, useTransform, useMotionValueEvent, useReducedMotion, type MotionValue } from "framer-motion";
import { BrandIcon } from "@/components/BrandIcons";

// FlowScene — the signature scroll beat. Three clean acts as you scroll one pinned
// screen: (1) customer messages scattered across every channel, (2) they converge
// into one SmartSeller hub, (3) the FINALE — the hub stays big and the cross-channel
// results cluster around it: "every channel, one platform". Built on framer-motion
// useScroll/useTransform (no new dep); static fallback for reduced motion.

const CHANNELS = [
  { key: "wa", icon: "whatsapp", label: "WhatsApp", color: "#25D366", sx: -280, sy: -10, msg: "Do you deliver?" },
  { key: "web", icon: "website", label: "Website", color: "#3b82f6", sx: 280, sy: -10, msg: "Added to cart…" },
  { key: "ig", icon: "instagram", label: "Instagram", color: "#E1306C", sx: -190, sy: 170, msg: "Price for this?" },
  { key: "ads", icon: "ads", label: "Ads", color: "#f59e0b", sx: 190, sy: 170, msg: "Clicked your ad" },
];

function ChannelNode({ ch, p, factor }: { ch: (typeof CHANNELS)[number]; p: MotionValue<number>; factor: number }) {
  // Visible from frame 0, then fly INTO the hub and vanish (gone by 54%) — nothing
  // is left overlapping. Scatter scales to the screen so chips never fly off a phone.
  const x = useTransform(p, [0.18, 0.5], [ch.sx * factor, 0]);
  const y = useTransform(p, [0.18, 0.5], [ch.sy * factor, 0]);
  const opacity = useTransform(p, [0, 0.42, 0.54], [1, 1, 0]);
  const scale = useTransform(p, [0.18, 0.5], [1, 0.3]);
  return (
    <motion.div style={{ x, y, opacity, scale }} className="absolute">
      <div className="flex items-center gap-1.5 rounded-2xl border border-white/10 bg-white/[0.06] px-2 py-1.5 backdrop-blur sm:gap-2 sm:px-3 sm:py-2">
        <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full bg-white sm:h-8 sm:w-8"><BrandIcon name={ch.icon} className="h-4 w-4 sm:h-5 sm:w-5" /></span>
        <div className="whitespace-nowrap text-left">
          <p className="text-[8px] font-semibold uppercase tracking-wide text-slate-400 sm:text-[10px]">{ch.label}</p>
          <p className="text-[10px] text-slate-200 sm:text-xs">{ch.msg}</p>
        </div>
      </div>
    </motion.div>
  );
}

const RESULTS = [
  { t: "📸→💬 IG comment → WhatsApp", c: "border-pink-400/30 bg-pink-500/15 text-pink-200" },
  { t: "🛒 Abandoned cart caught · ₹799", c: "border-amber-400/30 bg-amber-500/15 text-amber-200" },
  { t: "✓ Booking · 3 PM", c: "border-blue-400/30 bg-blue-500/15 text-blue-200" },
];

const CAPS = [
  { t: "Customers find you everywhere.", s: "WhatsApp, your website, Instagram, your ads — leads scattered across every channel." },
  { t: "SmartSeller pulls them into one brain.", s: "Every channel converges into a single platform — nothing slips away." },
  { t: "One platform does it all — for you.", s: "Replies, abandoned carts caught, orders, bookings. You just list your products." },
];

export default function FlowScene() {
  const ref = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const reduce = useReducedMotion();
  const { scrollYProgress: p } = useScroll({ target: ref, offset: ["start start", "end end"] });

  const [factor, setFactor] = useState(1);
  useEffect(() => {
    const compute = () => setFactor(window.innerWidth < 640 ? 0.5 : window.innerWidth < 1024 ? 0.78 : 1);
    compute();
    window.addEventListener("resize", compute);
    return () => window.removeEventListener("resize", compute);
  }, []);

  // Hide the site nav while this section is pinned (full-screen immersive).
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

  // The active "act" (0,1,2), derived from scroll. Captions render through a single
  // AnimatePresence keyed on act with mode="wait" — so the previous line FULLY exits
  // before the next enters. Only ever ONE caption in the DOM → zero overlap, clean
  // switch (this is the robust fix for the overlapping-text issue).
  const [act, setAct] = useState(0);
  useMotionValueEvent(p, "change", (v) => {
    const a = v < 0.33 ? 0 : v < 0.62 ? 1 : 2;
    setAct((prev) => (prev === a ? prev : a));
  });

  // Hub grows as the channels converge, then STAYS as the centrepiece.
  const hubScale = useTransform(p, [0.25, 0.55], [0.55, 1]);
  const hubOpacity = useTransform(p, [0.22, 0.4], [0, 1]);
  const hubGlow = useTransform(p, [0.35, 0.62], [0.12, 0.5]);
  const linesOpacity = useTransform(p, [0.28, 0.42, 0.52, 0.58], [0, 0.6, 0.6, 0]);

  if (reduce) {
    return (
      <section id="how-it-works" className="grain relative isolate overflow-hidden bg-ink py-24">
        <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
        <div className="container-px relative mx-auto max-w-3xl text-center">
          <p className="eyebrow mb-4 justify-center text-orange-400">How it works</p>
          <h2 className="text-3xl font-bold text-white sm:text-4xl">Every channel, into one platform.</h2>
          <p className="mx-auto mt-4 max-w-xl text-slate-400">
            WhatsApp, Instagram, your website and ads all flow into SmartSeller — the AI replies,
            catches abandoned carts, takes orders and books appointments, so you grow while you focus on your craft.
          </p>
          <div className="mt-8 flex flex-wrap items-center justify-center gap-2">
            {CHANNELS.map((c) => (
              <span key={c.key} className="inline-flex items-center gap-1.5 rounded-full border border-white/10 bg-white/5 px-3 py-1.5 text-sm text-slate-300">
                <span className="grid h-5 w-5 place-items-center rounded-full bg-white"><BrandIcon name={c.icon} className="h-3.5 w-3.5" /></span>
                {c.label}
              </span>
            ))}
          </div>
        </div>
      </section>
    );
  }

  return (
    <section ref={ref} id="how-it-works" className="relative" style={{ height: "240vh" }}>
      <div ref={stageRef} className="grain sticky top-0 flex h-screen items-center justify-center overflow-hidden bg-ink">
        <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
        <div className="pointer-events-none absolute -left-40 top-1/4 h-[26rem] w-[26rem] rounded-full bg-orange-500/10 blur-[120px]" />
        <div className="pointer-events-none absolute -right-40 bottom-1/4 h-[26rem] w-[26rem] rounded-full bg-brand-light/10 blur-[120px]" />

        <p className="eyebrow absolute top-[12%] left-1/2 -translate-x-1/2 text-orange-400">How it works</p>

        {/* caption — exactly ONE on screen at a time (old fully exits, new enters) */}
        <div className="absolute top-[17%] left-1/2 w-full max-w-xl -translate-x-1/2 px-6 text-center">
          <AnimatePresence mode="wait">
            <motion.div
              key={act}
              initial={{ opacity: 0, y: 14 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -14 }}
              transition={{ duration: 0.35, ease: [0.22, 1, 0.36, 1] }}
            >
              <h2 className="text-2xl font-bold text-white sm:text-3xl">{CAPS[act].t}</h2>
              <p className="mx-auto mt-3 max-w-md text-sm text-slate-400 sm:text-base">{CAPS[act].s}</p>
            </motion.div>
          </AnimatePresence>
        </div>

        {/* central stage */}
        <div className="relative mt-10 grid h-72 w-72 place-items-center">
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

          {CHANNELS.map((c) => (
            <ChannelNode key={c.key} ch={c} p={p} factor={factor} />
          ))}

          {/* the hub — the clean centrepiece, stays to the end */}
          <motion.div style={{ scale: hubScale, opacity: hubOpacity }} className="relative">
            <motion.div style={{ opacity: hubGlow }} className="absolute -inset-8 rounded-[2rem] bg-[#6a47e1] blur-2xl" />
            <div className="relative flex flex-col items-center gap-1 rounded-3xl border border-white/15 bg-gradient-to-br from-[#5448d9] to-[#7b42e5] px-8 py-6 shadow-2xl">
              <span className="text-3xl">⚡</span>
              <p className="text-base font-bold text-white">SmartSeller</p>
              <p className="text-[10px] uppercase tracking-wider text-white/70">One platform · every channel</p>
            </div>
          </motion.div>

          {/* finale results cluster below the hub — only in the final act */}
          <motion.div animate={{ opacity: act === 2 ? 1 : 0, y: act === 2 ? 0 : 18 }} transition={{ duration: 0.4 }} className="absolute -bottom-24 flex w-[19rem] flex-wrap justify-center gap-2 sm:w-80">
            {RESULTS.map((r) => (
              <div key={r.t} className={`rounded-xl border px-3 py-2 text-[11px] font-semibold ${r.c}`}>{r.t}</div>
            ))}
          </motion.div>
        </div>

        <motion.div animate={{ opacity: act === 0 ? 1 : 0 }} className="absolute bottom-8 left-1/2 -translate-x-1/2 text-xs text-slate-500">
          ↓ scroll
        </motion.div>
      </div>
    </section>
  );
}
