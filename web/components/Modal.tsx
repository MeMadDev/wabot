"use client";

import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";

// Modal renders a centered dialog via a portal to <body>, so it is ALWAYS
// centered on the viewport — never trapped/offset by an ancestor that creates a
// containing block for position:fixed (a transform/filter/will-change, e.g. the
// page's fade-up animation). Click-outside + Esc close it; body scroll is locked
// while open. `className`/`style` apply to the inner panel.
export default function Modal({
  onClose,
  children,
  className,
  style,
}: {
  onClose?: () => void;
  children: ReactNode;
  className?: string;
  style?: CSSProperties;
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
  return createPortal(
    <div
      className="fixed inset-0 z-[100] flex items-center justify-center p-4"
      style={{ backgroundColor: "rgba(0,0,0,0.7)" }}
      onClick={onClose}
    >
      <div className={className} style={style} onClick={(e) => e.stopPropagation()}>
        {children}
      </div>
    </div>,
    document.body,
  );
}
