"use client";

import { useRef, useState } from "react";
import { BODY_MAX, type TokenOption } from "./orderTokens";

// Shared message editor: a textarea with a closed "+ Insert" token menu (inserts at the
// cursor) and a live X/max counter. The `tokens` prop is the ONLY thing that differs
// between the free-form editor (6 tokens incl. {review_link}) and the out-of-window
// template editor (the closed order tokens) — so the two can't drift.
export default function TokenTextarea({
  id,
  value,
  onChange,
  tokens,
  max = BODY_MAX,
  rows = 6,
  placeholder,
  label = "Message",
}: {
  id?: string;
  value: string;
  onChange: (v: string) => void;
  tokens: TokenOption[];
  max?: number;
  rows?: number;
  placeholder?: string;
  label?: string;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const taRef = useRef<HTMLTextAreaElement>(null);
  const over = value.length > max;

  const insert = (token: string) => {
    setMenuOpen(false);
    const ta = taRef.current;
    if (!ta) {
      onChange(value + token);
      return;
    }
    const start = ta.selectionStart ?? value.length;
    const end = ta.selectionEnd ?? value.length;
    onChange(value.slice(0, start) + token + value.slice(end));
    requestAnimationFrame(() => {
      ta.focus();
      const pos = start + token.length;
      ta.setSelectionRange(pos, pos);
    });
  };

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <label htmlFor={id} className="text-xs font-medium" style={{ color: "var(--text-muted)" }}>
          {label}
        </label>
        <div className="flex items-center gap-2">
          <div className="relative">
            <button
              type="button"
              onClick={() => setMenuOpen((o) => !o)}
              aria-haspopup="menu"
              aria-expanded={menuOpen}
              className="rounded-md px-2 py-1 text-xs font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1"
              style={{ backgroundColor: "var(--brand-soft)", color: "var(--brand)", outlineColor: "var(--brand)" }}
            >
              + Insert
            </button>
            {menuOpen && (
              <>
                <div className="fixed inset-0 z-20" onClick={() => setMenuOpen(false)} aria-hidden />
                <div
                  role="menu"
                  className="absolute right-0 z-30 mt-1 w-52 overflow-hidden rounded-xl py-1 shadow-lg"
                  style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}
                >
                  {tokens.map((t) => (
                    <button
                      key={t.token}
                      type="button"
                      role="menuitem"
                      onClick={() => insert(t.token)}
                      className="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-xs hover:opacity-80 focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2"
                      style={{ color: "var(--text-secondary)", outlineColor: "var(--brand)" }}
                    >
                      <span>{t.label}</span>
                      <span className="font-mono text-[10px]" style={{ color: "var(--text-muted)" }}>{t.token}</span>
                    </button>
                  ))}
                </div>
              </>
            )}
          </div>
          <span className="text-[11px] tabular-nums" style={{ color: over ? "var(--danger)" : "var(--text-muted)" }}>
            {value.length}/{max}
          </span>
        </div>
      </div>
      <textarea
        id={id}
        ref={taRef}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        rows={rows}
        maxLength={max + 100}
        placeholder={placeholder}
        className="w-full rounded-xl px-3 py-2 text-sm outline-none"
        style={{
          backgroundColor: "var(--bg-hover)",
          border: `1px solid ${over ? "var(--danger)" : "var(--border)"}`,
          color: "var(--text-primary)",
          resize: "vertical",
        }}
      />
    </div>
  );
}
