"use client";

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { FLOAT_HIDE_PROPS } from "@/lib/floating";

const LG_QUERY = "(min-width: 1024px)";

/** True below the `lg` breakpoint (phones and small tablets). false during SSR and on the
 *  first client render, then follows the viewport. */
export function useBelowLg(): boolean {
  const [below, setBelow] = useState(false);
  useEffect(() => {
    const mq = window.matchMedia(LG_QUERY);
    const set = () => setBelow(!mq.matches);
    set();
    mq.addEventListener("change", set);
    return () => mq.removeEventListener("change", set);
  }, []);
  return below;
}

/** A full-screen chat surface portalled to <body> (escapes the bot layout's transformed
 *  ancestor). It tracks the visual viewport, so a composer pinned to its bottom stays above
 *  the on-screen keyboard, locks the page behind it, and carries FLOAT_HIDE_PROPS so the
 *  shell hides its floating buttons while it is open. */
export default function PhoneOverlay({
  children,
  className = "flex flex-col",
  style,
  label,
}: {
  children: ReactNode;
  className?: string;
  style?: CSSProperties;
  label?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);

  useEffect(() => {
    if (!mounted) return;
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const el = ref.current;
    const vv = window.visualViewport;
    const fit = () => {
      if (!el || !vv) return;
      el.style.height = `${vv.height}px`;
      el.style.top = `${vv.offsetTop}px`;
    };
    fit();
    vv?.addEventListener("resize", fit);
    vv?.addEventListener("scroll", fit);
    return () => {
      document.body.style.overflow = prev;
      vv?.removeEventListener("resize", fit);
      vv?.removeEventListener("scroll", fit);
    };
  }, [mounted]);

  if (!mounted) return null;
  return createPortal(
    <div
      ref={ref}
      {...FLOAT_HIDE_PROPS}
      role={label ? "dialog" : undefined}
      aria-label={label}
      className={`fixed inset-x-0 top-0 z-[100] ${className}`}
      style={{ height: "100dvh", ...style }}
    >
      {children}
    </div>,
    document.body,
  );
}

/** Grow a textarea with its content up to `maxLines`, then scroll inside it. */
export function useAutoGrow(ref: React.RefObject<HTMLTextAreaElement | null>, value: string, maxLines = 5): void {
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    const cs = getComputedStyle(el);
    const line = parseFloat(cs.lineHeight) || 20;
    const pad = parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom);
    el.style.height = `${Math.min(el.scrollHeight, line * maxLines + pad)}px`;
  }, [ref, value, maxLines]);
}
