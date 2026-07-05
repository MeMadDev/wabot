"use client";

import { useEffect, useRef, useState } from "react";

// Celebrate — a dependency-free confetti burst (WEBSITE_V4 S7 §2.3). No npm lib:
// particles are plain <i> nodes animated with the Web Animations API, so there is
// ZERO new dependency and nothing to add to globals.css. It renders into a fixed,
// pointer-events-none overlay and cleans itself up.
//
// Reduced-motion: when the OS "reduce motion" flag is set we render NOTHING and run
// no animation — the caller's badge/card carries the moment on its own (spec §2.3).
// Once-only firing is driven by the SERVER activation ladder (api.getActivation /
// ackActivation); shouldCelebrate/markCelebrated below are only the error fallback.

// usePrefersReducedMotion mirrors the sections.tsx pattern (matchMedia, client-only).
export function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    setReduced(mq.matches);
    const on = () => setReduced(mq.matches);
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);
  return reduced;
}

// ── Once-only fallback ─────────────────────────────────────────────────────────
// PRIMARY once-only is the server activation ladder: GET /api/activation returns
// `celebrate[]`, the UI fires confetti, then POST /api/activation/ack clears it (wired
// in the dashboard + editor). These localStorage helpers are a DEGRADED FALLBACK used
// ONLY when GET /api/activation errors, so a network blip doesn't spam the celebration
// (keyed by event, optionally scoped per workspace).
export function celebrateKey(event: string, scope?: string): string {
  return scope ? `ss:celebrated:${event}:${scope}` : `ss:celebrated:${event}`;
}
export function shouldCelebrate(event: string, scope?: string): boolean {
  if (typeof window === "undefined") return false;
  try {
    return window.localStorage.getItem(celebrateKey(event, scope)) !== "1";
  } catch {
    return false;
  }
}
export function markCelebrated(event: string, scope?: string): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(celebrateKey(event, scope), "1");
  } catch {
    /* private mode / quota — the moment simply isn't de-duped */
  }
}

// Brand-forward confetti palette (tokens' literal values — this is a canvas-like
// decorative burst, not themeable chrome).
const COLORS = ["#5448D9", "#7B42E5", "#23B486", "#f59e0b", "#ec4899", "#38bdf8"];

export default function Celebrate({
  fire,
  onDone,
  count = 110,
}: {
  fire: boolean;
  onDone?: () => void;
  count?: number;
}) {
  const reduced = usePrefersReducedMotion();
  const hostRef = useRef<HTMLDivElement>(null);
  const firedRef = useRef(false);

  useEffect(() => {
    // Reset the guard whenever the caller lowers `fire`, so a later re-trigger works.
    if (!fire || reduced) {
      firedRef.current = false;
      return;
    }
    if (firedRef.current) return;
    firedRef.current = true;

    const host = hostRef.current;
    if (!host || typeof document === "undefined") return;

    const W = window.innerWidth;
    const H = window.innerHeight;
    const originX = W / 2;
    const originY = H * 0.32;
    const supportsAnim = typeof (host as unknown as { animate?: unknown }).animate === "function";

    const nodes: HTMLElement[] = [];
    for (let i = 0; i < count; i++) {
      const p = document.createElement("i");
      const color = COLORS[i % COLORS.length];
      const w = 6 + Math.random() * 6;
      const h = 9 + Math.random() * 8;
      p.style.cssText = [
        "position:absolute",
        `left:${originX}px`,
        `top:${originY}px`,
        `width:${w}px`,
        `height:${h}px`,
        `background:${color}`,
        `border-radius:${Math.random() > 0.5 ? "2px" : "50%"}`,
        "will-change:transform,opacity",
        "opacity:0",
      ].join(";");
      host.appendChild(p);
      nodes.push(p);

      if (!supportsAnim || typeof p.animate !== "function") {
        // No WAAPI → skip motion; the caller's card already conveys the moment.
        p.remove();
        continue;
      }

      const angle = Math.random() * Math.PI * 2;
      const dist = 120 + Math.random() * Math.max(W, H) * 0.55;
      const ex = Math.cos(angle) * dist;
      const ey = Math.sin(angle) * dist + H * 0.55; // + gravity pulls everything down
      const rot = Math.random() * 900 - 450;
      const dur = 1300 + Math.random() * 900;
      const delay = Math.random() * 140;
      const anim = p.animate(
        [
          { transform: "translate(0,0) rotate(0deg)", opacity: 1 },
          { transform: `translate(${ex * 0.55}px, ${ey * 0.4}px) rotate(${rot * 0.5}deg)`, opacity: 1, offset: 0.55 },
          { transform: `translate(${ex}px, ${ey}px) rotate(${rot}deg)`, opacity: 0 },
        ],
        { duration: dur, delay, easing: "cubic-bezier(.2,.65,.35,1)", fill: "forwards" },
      );
      anim.onfinish = () => p.remove();
    }

    const timer = window.setTimeout(() => {
      nodes.forEach((n) => n.remove());
      onDone?.();
    }, 2300);
    return () => {
      window.clearTimeout(timer);
      nodes.forEach((n) => n.remove());
    };
  }, [fire, reduced, count, onDone]);

  if (reduced || !fire) return null;
  return <div ref={hostRef} aria-hidden className="pointer-events-none fixed inset-0 z-[200] overflow-hidden" />;
}
