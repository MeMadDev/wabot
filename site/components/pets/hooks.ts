"use client";

import { useEffect, useState, useSyncExternalStore } from "react";

/** SSR-safe media query: false on the server and on the first client render. */
export function useMediaQuery(query: string): boolean {
  return useSyncExternalStore(
    (onChange) => {
      const mql = window.matchMedia(query);
      mql.addEventListener("change", onChange);
      return () => mql.removeEventListener("change", onChange);
    },
    () => window.matchMedia(query).matches,
    () => false,
  );
}

export function usePrefersReducedMotion(): boolean {
  return useMediaQuery("(prefers-reduced-motion: reduce)");
}

/** True once the browser is idle after load, so heavy extras never compete with first paint. */
export function useIdle(timeoutMs = 2500): boolean {
  const [idle, setIdle] = useState(false);
  useEffect(() => {
    let cancelled = false;
    const done = () => {
      if (!cancelled) setIdle(true);
    };
    const schedule = () => {
      if (typeof window.requestIdleCallback === "function") {
        const id = window.requestIdleCallback(done, { timeout: timeoutMs });
        return () => window.cancelIdleCallback(id);
      }
      const t = setTimeout(done, 1200);
      return () => clearTimeout(t);
    };
    let cancelIdle: (() => void) | undefined;
    if (document.readyState === "complete") {
      cancelIdle = schedule();
    } else {
      const onLoad = () => {
        cancelIdle = schedule();
      };
      window.addEventListener("load", onLoad, { once: true });
      return () => {
        cancelled = true;
        window.removeEventListener("load", onLoad);
        cancelIdle?.();
      };
    }
    return () => {
      cancelled = true;
      cancelIdle?.();
    };
  }, [timeoutMs]);
  return idle;
}
