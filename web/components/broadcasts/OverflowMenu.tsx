"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import Link from "next/link";

export type OverflowItem = {
  label: string;
  onClick?: () => void;
  href?: string;
  danger?: boolean;
  disabled?: boolean;
};

/** A 44 px "⋮" (or custom) trigger that opens a small action menu. Closes on outside
 *  click, Escape, or picking an item. */
export default function OverflowMenu({
  label,
  items,
  trigger,
  triggerClassName = "grid h-11 w-11 place-items-center rounded-lg transition-colors hover:bg-[var(--bg-hover)]",
  triggerStyle = { color: "var(--text-secondary)" },
  className = "",
  align = "right",
}: {
  label: string;
  items: OverflowItem[];
  trigger?: ReactNode;
  triggerClassName?: string;
  triggerStyle?: React.CSSProperties;
  className?: string;
  align?: "left" | "right";
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const itemCls =
    "flex min-h-11 w-full items-center px-4 text-left text-sm transition-colors hover:bg-[var(--bg-hover)] disabled:opacity-50";

  return (
    <div ref={ref} className={`relative shrink-0 ${className}`}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        className={triggerClassName}
        style={triggerStyle}
      >
        {trigger ?? (
          <svg className="h-5 w-5" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
            <circle cx="12" cy="5" r="1.8" />
            <circle cx="12" cy="12" r="1.8" />
            <circle cx="12" cy="19" r="1.8" />
          </svg>
        )}
      </button>
      {open && (
        <div
          role="menu"
          className={`absolute top-full z-20 mt-1 w-56 ${align === "left" ? "left-0" : "right-0"} overflow-hidden rounded-xl py-1 shadow-xl`}
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          {items.map((it) =>
            it.href ? (
              <Link
                key={it.label}
                role="menuitem"
                href={it.href}
                onClick={() => setOpen(false)}
                className={itemCls}
                style={{ color: it.danger ? "var(--danger)" : "var(--text-primary)" }}
              >
                {it.label}
              </Link>
            ) : (
              <button
                key={it.label}
                type="button"
                role="menuitem"
                disabled={it.disabled}
                onClick={() => {
                  setOpen(false);
                  it.onClick?.();
                }}
                className={itemCls}
                style={{ color: it.danger ? "var(--danger)" : "var(--text-primary)" }}
              >
                {it.label}
              </button>
            ),
          )}
        </div>
      )}
    </div>
  );
}
