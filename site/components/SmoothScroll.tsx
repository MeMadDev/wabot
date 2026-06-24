"use client";

import { useEffect } from "react";
import Lenis from "lenis";

// SmoothScroll — site-wide buttery momentum scrolling (Lenis). It makes every scroll
// feel premium and gives the pinned FlowScene a smooth scrub. It does NOT break CSS
// sticky/position, and it dispatches scroll events so framer-motion's useScroll keeps
// working. Disabled for users who prefer reduced motion.
export default function SmoothScroll() {
  useEffect(() => {
    if (typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      return;
    }
    const lenis = new Lenis({ duration: 1.1, smoothWheel: true, touchMultiplier: 1.6 });
    let raf = 0;
    const loop = (time: number) => {
      lenis.raf(time);
      raf = requestAnimationFrame(loop);
    };
    raf = requestAnimationFrame(loop);
    return () => {
      cancelAnimationFrame(raf);
      lenis.destroy();
    };
  }, []);

  return null;
}
