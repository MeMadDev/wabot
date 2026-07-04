"use client";

import { useEffect, useState } from "react";
import { useReducedMotion } from "framer-motion";

/**
 * useDemoTimeline — a tiny scripted-timeline engine for the self-playing product
 * demos. Given `delays` (ms before each event), it returns how many events are
 * currently revealed (step ∈ 0..delays.length; event i is visible when step >= i+1)
 * plus `loop`, a counter that increments every time the script wraps — consumers
 * key their card contents on it so the reset remounts cleanly (crossfade) instead
 * of visibly easing values back down.
 *
 * - Plays only while `active` (the caller gates on IntersectionObserver/useInView),
 *   pausing in place when scrolled off-screen and resuming when back.
 * - Loops: after the last event it holds for `loopPauseMs` (a long, readable
 *   finale hold), then restarts.
 * - prefers-reduced-motion: jumps straight to the final state and never loops
 *   (so `loop` never changes → no crossfade flash either).
 * - `resetKey` restarts the script (e.g. when the user switches scenario tabs).
 */
export default function useDemoTimeline({
  delays,
  active,
  loopPauseMs = 4800,
  resetKey,
}: {
  delays: number[];
  active: boolean;
  loopPauseMs?: number;
  resetKey?: string | number;
}): { step: number; loop: number } {
  const total = delays.length;
  const reduced = useReducedMotion();
  const [step, setStep] = useState(0);
  const [loop, setLoop] = useState(0);

  // Restart the script when the scenario changes.
  useEffect(() => {
    setStep(0);
  }, [resetKey]);

  useEffect(() => {
    if (reduced) {
      setStep(total);
      return;
    }
    if (!active) return; // pause off-screen; resume from the same step
    const wait = step >= total ? loopPauseMs : delays[step];
    const t = setTimeout(() => {
      if (step >= total) {
        // Wrap: bump the loop counter so keyed consumers remount/crossfade.
        setLoop((l) => l + 1);
        setStep(0);
      } else {
        setStep(step + 1);
      }
    }, wait);
    return () => clearTimeout(t);
  }, [active, step, reduced, total, loopPauseMs, delays, resetKey]);

  return { step, loop };
}
