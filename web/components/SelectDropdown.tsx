"use client";

// The house CRM dropdown as a form control: a 44 px button + listbox (the pattern of
// Settings → AI takeover pause and the /orders filters). Esc and an outside click close it;
// the chosen option scrolls into view on open.

import { useEffect, useId, useRef, useState } from "react";

export type SelectOption<T extends string | number> = { value: T; label: string; hint?: string };

export default function SelectDropdown<T extends string | number>({
  label,
  value,
  options,
  onChange,
  disabled,
  className = "w-full",
}: {
  /** Visible label above the button (also the listbox's name). */
  label?: string;
  value: T;
  options: SelectOption<T>[];
  onChange: (v: T) => void;
  disabled?: boolean;
  className?: string;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const id = useId();
  useEffect(() => {
    if (!open) return;
    const away = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", away);
    document.addEventListener("keydown", esc);
    listRef.current?.querySelector<HTMLElement>("[aria-selected=true]")?.scrollIntoView({ block: "center" });
    return () => {
      document.removeEventListener("mousedown", away);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);
  const current = options.find((o) => o.value === value);
  return (
    <div ref={ref} className={`relative ${className}`}>
      {label && (
        <span id={id} className="mb-1 block text-xs" style={{ color: "var(--text-muted)" }}>
          {label}
        </span>
      )}
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-labelledby={label ? id : undefined}
        disabled={disabled}
        onClick={() => setOpen((o) => !o)}
        className="flex h-11 w-full items-center justify-between gap-2 rounded-xl px-3 text-sm select-none disabled:opacity-50"
        style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)", color: "var(--text-primary)" }}
      >
        <span className="truncate font-semibold">{current?.label ?? String(value)}</span>
        <svg className="h-3.5 w-3.5 shrink-0 transition-transform" style={{ transform: open ? "rotate(180deg)" : undefined, color: "var(--text-muted)" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5} aria-hidden>
          <path strokeLinecap="round" strokeLinejoin="round" d="M19 9l-7 7-7-7" />
        </svg>
      </button>
      {open && (
        <div
          ref={listRef}
          role="listbox"
          aria-labelledby={label ? id : undefined}
          className="absolute left-0 top-full z-50 mt-2 max-h-64 w-full overflow-y-auto rounded-xl py-1"
          style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)", boxShadow: "0 8px 24px rgba(0,0,0,0.2)" }}
        >
          {options.map((o) => {
            const sel = o.value === value;
            return (
              <button
                key={String(o.value)}
                type="button"
                role="option"
                aria-selected={sel}
                onClick={() => {
                  onChange(o.value);
                  setOpen(false);
                }}
                className="flex min-h-11 w-full items-center justify-between gap-4 px-4 text-left text-sm"
                style={{ backgroundColor: sel ? "var(--brand-soft)" : "transparent", color: sel ? "var(--brand-text)" : "var(--text-secondary)" }}
              >
                <span className="font-medium">{o.label}</span>
                {o.hint && <span className="text-xs" style={{ color: "var(--text-muted)" }}>{o.hint}</span>}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
