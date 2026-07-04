"use client";

import { motion, useReducedMotion, type Variants } from "framer-motion";
import type { ReactNode } from "react";

/** THE site easing — mirrors --ease-brand in globals.css. */
export const EASE = [0.22, 1, 0.36, 1] as const;

/**
 * Reveal — the site's one scroll-reveal primitive: fade + lift + blur-in as an
 * element enters the viewport (once). Uses framer-motion `whileInView`
 * (IntersectionObserver under the hood — no scroll listeners) and animates only
 * transform/opacity/filter. Renders a plain <div> under prefers-reduced-motion.
 */
export default function Reveal({
  children,
  delay = 0,
  y = 24,
  blur = true,
  duration = 0.6,
  once = true,
  className,
}: {
  children: ReactNode;
  delay?: number;
  y?: number;
  /** Blur-in alongside the lift (the signature look). Disable for text-heavy blocks if it ever feels soft. */
  blur?: boolean;
  duration?: number;
  once?: boolean;
  className?: string;
}) {
  const reduced = useReducedMotion();
  if (reduced) return <div className={className}>{children}</div>;
  return (
    <motion.div
      className={className}
      initial={{ opacity: 0, y, ...(blur ? { filter: "blur(6px)" } : {}) }}
      whileInView={{ opacity: 1, y: 0, ...(blur ? { filter: "blur(0px)" } : {}) }}
      viewport={{ once, margin: "-80px" }}
      transition={{ duration, delay, ease: EASE }}
    >
      {children}
    </motion.div>
  );
}

/**
 * RevealGroup + RevealItem — choreographed stagger for lists/grids: wrap the
 * container in RevealGroup and each child in RevealItem; children cascade in
 * automatically (no hand-tuned per-item delays). No-ops under reduced motion.
 */
export function RevealGroup({
  children,
  className,
  stagger = 0.09,
  delay = 0,
  once = true,
}: {
  children: ReactNode;
  className?: string;
  /** Seconds between each child's entrance. */
  stagger?: number;
  delay?: number;
  once?: boolean;
}) {
  const reduced = useReducedMotion();
  if (reduced) return <div className={className}>{children}</div>;
  return (
    <motion.div
      className={className}
      initial="hidden"
      whileInView="show"
      viewport={{ once, margin: "-80px" }}
      variants={{
        hidden: {},
        show: { transition: { staggerChildren: stagger, delayChildren: delay } },
      }}
    >
      {children}
    </motion.div>
  );
}

export function RevealItem({
  children,
  className,
  y = 20,
  blur = true,
  duration = 0.6,
}: {
  children: ReactNode;
  className?: string;
  y?: number;
  blur?: boolean;
  duration?: number;
}) {
  const reduced = useReducedMotion();
  if (reduced) return <div className={className}>{children}</div>;
  const variants: Variants = {
    hidden: { opacity: 0, y, ...(blur ? { filter: "blur(6px)" } : {}) },
    show: {
      opacity: 1,
      y: 0,
      ...(blur ? { filter: "blur(0px)" } : {}),
      transition: { duration, ease: EASE },
    },
  };
  return (
    <motion.div className={className} variants={variants}>
      {children}
    </motion.div>
  );
}
