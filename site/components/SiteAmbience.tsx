"use client";

import { motion, useScroll, useTransform, useReducedMotion } from "framer-motion";

// SiteAmbience — a whisper-subtle, scroll-reactive ambient wash over the whole site.
// As you scroll it shifts warm (the struggle, top) → brand indigo (the platform) →
// emerald (growth, bottom), giving every section a single, cohesive atmosphere.
// Fixed + pointer-events-none + soft-light blend at low opacity, so text stays crisp.
// Scroll-linked opacity only (composited; no scroll listeners of our own). Under
// prefers-reduced-motion it degrades to one static brand wash.
export default function SiteAmbience() {
  const { scrollYProgress } = useScroll();
  const warm = useTransform(scrollYProgress, [0, 0.3], [1, 0]);
  const brand = useTransform(scrollYProgress, [0.18, 0.5, 0.82], [0, 1, 0]);
  const grow = useTransform(scrollYProgress, [0.7, 1], [0, 1]);
  const reduced = useReducedMotion();

  if (reduced) {
    return (
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 z-[1] mix-blend-soft-light"
        style={{
          background:
            "radial-gradient(75% 65% at 25% 45%, rgba(123,66,229,0.4), transparent 62%)",
        }}
      />
    );
  }

  return (
    <div aria-hidden className="pointer-events-none fixed inset-0 z-[1] mix-blend-soft-light">
      <motion.div style={{ opacity: warm, background: "radial-gradient(70% 60% at 75% 8%, rgba(245,158,11,0.55), transparent 60%)" }} className="absolute inset-0" />
      <motion.div style={{ opacity: brand, background: "radial-gradient(75% 65% at 25% 45%, rgba(123,66,229,0.55), transparent 62%)" }} className="absolute inset-0" />
      <motion.div style={{ opacity: grow, background: "radial-gradient(70% 60% at 65% 95%, rgba(16,185,129,0.5), transparent 60%)" }} className="absolute inset-0" />
    </div>
  );
}
