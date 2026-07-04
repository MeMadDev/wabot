"use client";

import { useEffect, useRef, useState } from "react";

// CountUp animates a number from 0 up to `value` (₹, Indian grouping) whenever the
// value changes — used so prices "roll up" on load instead of flashing a static ₹0.
//
// SSR / first paint render the real `value` (no JS = correct price, never a bare 0),
// so initial state seeds from `value` to stay hydration-safe. The mount effect then
// resets to 0 and eases up, giving the increasing-number effect while the live price
// is still being fetched (the parent passes a default first, then the live value).
export default function CountUp({
  value,
  durationMs = 1100,
  className,
}: {
  value: number;
  durationMs?: number;
  className?: string;
}) {
  const [display, setDisplay] = useState(value);
  const rafRef = useRef<number | null>(null);

  useEffect(() => {
    // Reduced motion: no roll-up — snap straight to the real value.
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setDisplay(value);
      return;
    }
    const start = performance.now();
    const easeOutCubic = (x: number) => 1 - Math.pow(1 - x, 3);
    const tick = (now: number) => {
      const p = Math.min(1, (now - start) / durationMs);
      setDisplay(Math.round(value * easeOutCubic(p)));
      if (p < 1) rafRef.current = requestAnimationFrame(tick);
    };
    rafRef.current = requestAnimationFrame(tick);
    return () => {
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
    };
  }, [value, durationMs]);

  return (
    <span className={className} aria-label={`₹${value.toLocaleString("en-IN")}`}>
      ₹{display.toLocaleString("en-IN")}
    </span>
  );
}
