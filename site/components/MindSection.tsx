"use client";

import { motion, useReducedMotion } from "framer-motion";
import Reveal from "@/components/Reveal";
import { Container, SectionHeading } from "@/components/ui";
import { BrandIcon } from "@/components/BrandIcons";

// The intelligence story (v2.4): the five channels the visitor just saw in
// Deliverables all feed ONE mind — every chat, order and review lands in one
// customer view; a Daily Business Brief every morning; it RECOMMENDS the next
// move and the owner approves (honest scope — no autonomous execution, no
// predictions). Centerpiece: five channel nodes → glowing indigo "mind" core,
// with SMIL pulses flowing inward along SVG connectors and one action flowing
// out to an approve-first pill. Transform/opacity only; fully static under
// prefers-reduced-motion. Dark ink band so the brand-gradient orb pops.

// One shared coordinate space: the SVG viewBox is 500×360 and the HTML overlay
// container is locked to the same aspect ratio, so percentage-positioned HTML
// nodes line up exactly with SVG path coordinates (x% of 500, y% of 360).
const VB_W = 500;
const VB_H = 360;

type Node = { name: string; icon: string; x: number; live: boolean };

// Live channels left + centre, coming-soon on the right (matches site honesty).
const NODES: Node[] = [
  { name: "Website", icon: "website", x: 12, live: true },
  { name: "WhatsApp", icon: "whatsapp", x: 31, live: true },
  { name: "Reviews", icon: "reviews", x: 50, live: true },
  { name: "Instagram", icon: "instagram", x: 69, live: false },
  { name: "Marketing", icon: "marketing", x: 88, live: false },
];

/** Inward connector: from under a node's label down into the core (the end is
 *  covered by the orb, so pulses visually sink INTO the mind). */
const inPath = (xPct: number) => {
  const x = (xPct / 100) * VB_W;
  return `M ${x} 100 C ${x} 152, 250 138, 250 202`;
};

/** Outward flow: from under the core down to the approve-first action pill. */
const OUT_PATH = "M 250 216 L 250 324";

const PROOF_POINTS = [
  "One customer view across every channel",
  "A Daily Business Brief every morning",
  "Recommends the next move — you approve it",
];

export default function MindSection() {
  const reduced = useReducedMotion();

  return (
    <section id="one-mind" className="grain relative isolate overflow-hidden bg-ink py-16 sm:py-20">
      {/* Ambient system shared with the other ink bands: dot grid + drifting glows. */}
      <div className="bg-dotgrid pointer-events-none absolute inset-0 opacity-40" />
      <div className="animate-drift pointer-events-none absolute -top-24 left-1/4 h-80 w-[36rem] rounded-full bg-orange-500/15 blur-[120px]" />
      <div className="animate-drift-slow pointer-events-none absolute -bottom-24 right-1/4 h-72 w-72 rounded-full bg-brand-light/10 blur-3xl" />

      <Container className="relative">
        <Reveal>
          <SectionHeading
            dark
            eyebrow="The mind behind your business"
            title={
              <>
                <span className="text-gradient-shimmer">One mind</span> behind your whole
                business.
              </>
            }
            sub="Every chat, order and review — from every channel — feeds one mind. It connects the dots, spots what needs attention, and recommends your next move. You stay in control: approve with one tap."
            className="mb-10 sm:mb-12"
          />
        </Reveal>

        {/* ── Centerpiece: five channels feeding the mind ─────────────────── */}
        <Reveal delay={0.1}>
          <div
            className="relative mx-auto w-full max-w-xl"
            style={{ aspectRatio: `${VB_W} / ${VB_H}` }}
            aria-label="Every channel — Website, WhatsApp, Reviews, Instagram and Marketing — feeds one SmartSeller mind, which recommends your next move for approval."
          >
            {/* Connectors + pulses (behind the HTML nodes and orb). */}
            <svg
              viewBox={`0 0 ${VB_W} ${VB_H}`}
              className="absolute inset-0 h-full w-full"
              fill="none"
              aria-hidden
            >
              {NODES.map((n) => (
                <path
                  key={n.name}
                  d={inPath(n.x)}
                  stroke="rgba(148,163,184,0.28)"
                  strokeWidth="1"
                />
              ))}
              <path d={OUT_PATH} stroke="rgba(148,163,184,0.28)" strokeWidth="1" />

              {/* Whisper-level pulses: inward (channels → mind), then one outward
                  (mind → recommended action). SMIL motion-path = transform-only;
                  skipped entirely under reduced motion (static diagram remains). */}
              {!reduced &&
                NODES.map((n, i) => (
                  <circle key={n.name} r="2.6" fill="#b9a8ff" opacity="0">
                    <animateMotion
                      dur="3.6s"
                      begin={`${i * 0.7}s`}
                      repeatCount="indefinite"
                      path={inPath(n.x)}
                    />
                    <animate
                      attributeName="opacity"
                      values="0;0.85;0.85;0"
                      keyTimes="0;0.15;0.75;1"
                      dur="3.6s"
                      begin={`${i * 0.7}s`}
                      repeatCount="indefinite"
                    />
                  </circle>
                ))}
              {!reduced && (
                <circle r="2.6" fill="#b9a8ff" opacity="0">
                  <animateMotion dur="3s" begin="1.4s" repeatCount="indefinite" path={OUT_PATH} />
                  <animate
                    attributeName="opacity"
                    values="0;0.85;0.85;0"
                    keyTimes="0;0.2;0.8;1"
                    dur="3s"
                    begin="1.4s"
                    repeatCount="indefinite"
                  />
                </circle>
              )}
            </svg>

            {/* Channel nodes. */}
            {NODES.map((n) => (
              <div
                key={n.name}
                className={`absolute top-[5%] flex -translate-x-1/2 flex-col items-center ${
                  n.live ? "" : "opacity-70"
                }`}
                style={{ left: `${n.x}%` }}
              >
                <span className="grid h-10 w-10 place-items-center rounded-full bg-white shadow-lg shadow-black/30 ring-1 ring-white/10 sm:h-12 sm:w-12">
                  <BrandIcon name={n.icon} className="h-5 w-5 sm:h-6 sm:w-6" />
                </span>
                <span className="mt-1.5 whitespace-nowrap text-[9px] font-medium text-slate-400 sm:text-xs">
                  {n.name}
                </span>
                {!n.live && (
                  <span className="text-[8px] font-semibold uppercase tracking-wide text-orange-300/90">
                    Soon
                  </span>
                )}
              </div>
            ))}

            {/* The mind — brand indigo→violet orb with a soft glow + slow breath. */}
            <div className="absolute left-1/2 top-[58%] -translate-x-1/2 -translate-y-1/2">
              <div className="pointer-events-none absolute -inset-7 rounded-full bg-brand-light/25 blur-2xl sm:-inset-10" />
              <motion.div
                animate={reduced ? undefined : { scale: [1, 1.05, 1] }}
                transition={{ duration: 4.5, repeat: Infinity, ease: "easeInOut" }}
                className="relative grid h-16 w-16 place-items-center rounded-full shadow-[0_0_40px_-6px_rgba(123,66,229,0.7)] ring-1 ring-white/20 sm:h-24 sm:w-24"
                style={{ backgroundImage: "linear-gradient(135deg, #5448d9 0%, #7b42e5 100%)" }}
              >
                {/* Spark mark — the same sparkles motif used elsewhere on the site. */}
                <svg
                  viewBox="0 0 24 24"
                  className="h-7 w-7 text-white sm:h-10 sm:w-10"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth={1.5}
                  aria-hidden
                >
                  <path
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    d="M9.813 15.904L9 18.75l-.813-2.846a4.5 4.5 0 00-3.09-3.09L2.25 12l2.846-.813a4.5 4.5 0 003.09-3.09L9 5.25l.813 2.846a4.5 4.5 0 003.09 3.09L15.75 12l-2.846.813a4.5 4.5 0 00-3.09 3.09zM18.259 8.715L18 9.75l-.259-1.035a3.375 3.375 0 00-2.455-2.456L14.25 6l1.036-.259a3.375 3.375 0 002.455-2.456L18 2.25l.259 1.035a3.375 3.375 0 002.456 2.456L21.75 6l-1.035.259a3.375 3.375 0 00-2.456 2.456z"
                  />
                </svg>
              </motion.div>
            </div>

            {/* What flows OUT: a recommendation the owner approves (approve-first). */}
            <div className="absolute inset-x-0 bottom-0 flex justify-center">
              <span className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-3.5 py-1.5 text-[11px] font-medium text-slate-200 backdrop-blur sm:text-xs">
                <BrandIcon name="whatsapp" className="h-3.5 w-3.5 shrink-0" />
                Recommended: nudge 2 abandoned carts
                <span className="h-3 w-px bg-white/15" />
                <span className="inline-flex items-center gap-1 font-semibold text-[#23b486]">
                  <span className="h-1.5 w-1.5 rounded-full bg-[#23b486]" /> Approve
                </span>
              </span>
            </div>
          </div>
        </Reveal>

        {/* Three proof points — one line each, no cards. */}
        <Reveal delay={0.15} className="mt-10">
          <ul className="mx-auto flex max-w-3xl flex-col items-center justify-center gap-2.5 sm:flex-row sm:flex-wrap sm:gap-x-8">
            {PROOF_POINTS.map((p) => (
              <li key={p} className="inline-flex items-center gap-2 text-sm text-slate-300">
                <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-[#23b486]" />
                {p}
              </li>
            ))}
          </ul>
        </Reveal>
      </Container>
    </section>
  );
}
