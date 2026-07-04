"use client";

import { useEffect, useRef, useState } from "react";
import { useReducedMotion } from "framer-motion";

export function formatTick(v: number, money?: boolean) {
  return money ? `₹${v.toLocaleString("en-IN")}` : String(v);
}

/**
 * Ticker — eases a number from its previously displayed value to the new one
 * (the "stat ticks up" moment in the demos). Text-only change: no layout motion.
 * Under prefers-reduced-motion it snaps straight to the target. Decreases SNAP
 * instantly too — easing a stat downward (e.g. a demo loop resetting) reads as
 * "revenue dropping", which is never the story.
 */
export default function Ticker({ value, money }: { value: number; money?: boolean }) {
  const reduced = useReducedMotion();
  const [display, setDisplay] = useState(value);
  const prevRef = useRef(value);

  useEffect(() => {
    const from = prevRef.current;
    prevRef.current = value;
    if (from === value) return;
    if (reduced || value < from) {
      setDisplay(value);
      return;
    }
    const start = performance.now();
    const dur = 750;
    let raf: number;
    const tick = (now: number) => {
      const p = Math.min(1, (now - start) / dur);
      const e = 1 - Math.pow(1 - p, 3);
      setDisplay(Math.round(from + (value - from) * e));
      if (p < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [value, reduced]);

  return <>{formatTick(display, money)}</>;
}
