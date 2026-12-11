"use client";

import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";

// Modal renders a centered dialog via a portal to <body>, so it is ALWAYS
// centered on the viewport — never trapped/offset by an ancestor that creates a
// containing block for position:fixed (a transform/filter/will-change, e.g. the
// page's fade-up animation). Click-outside + Esc close it; body scroll is locked
// while open. `className`/`style` apply to the inner panel. `sheet` docks the panel to
// the bottom edge under 640px (a bottom sheet) and centres it from sm up.
// New dialogs: use ModalSheet (components/ModalSheet.tsx) — header, 44px close, scrolling
// body and a safe-area footer built in. Modal stays the bare frame for old callers and
// for centred media (VideoModal).
export default function Modal({
  onClose,
  children,
  className,
  style,
  sheet = false,
  label,
}: {
  onClose?: () => void;
  children: ReactNode;
  className?: string;
  style?: CSSProperties;
  sheet?: boolean;
  /** Accessible name of the dialog (sets role="dialog" + aria-modal). */
  label?: string;
}) {
  const [mounted, setMounted] = useState(false);
  useEffect(() => {
    setMounted(true);
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose?.(); };
    document.addEventListener("keydown", onKey);
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
    };
  }, [onClose]);

  if (!mounted) return null;

  // Safety net: a modal must never clip off-screen on a short phone. Apply a
  // default max-height + internal scroll ONLY when the caller doesn't manage it
  // themselves (several pass their own max-h-[88vh]/overflow-* classes or a
  // style.maxHeight — adding ours on top would double-scroll or fight theirs).
  const base = className ?? "";
  const callerHandlesHeight =
    /(?:^|\s)max-h-/.test(base) || style?.maxHeight != null || style?.height != null;
  const callerHandlesOverflow = /(?:^|\s)overflow(?:-[xy])?-/.test(base);
  const panelClass = [
    base,
    callerHandlesHeight ? "" : "max-h-[90dvh]",
    callerHandlesOverflow ? "" : "overflow-y-auto",
  ]
    .filter(Boolean)
    .join(" ");

  return createPortal(
    <div
      className={sheet ? "fixed inset-0 z-[100] flex items-end justify-center sm:items-center sm:p-4" : "fixed inset-0 z-[100] flex items-center justify-center p-4"}
      style={{ backgroundColor: "rgba(0,0,0,0.7)" }}
      onClick={onClose}
    >
      <div
        className={panelClass}
        style={style}
        onClick={(e) => e.stopPropagation()}
        {...(label ? { role: "dialog", "aria-modal": true, "aria-label": label } : {})}
      >
        {children}
      </div>
    </div>,
    document.body,
  );
}
