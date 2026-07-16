"use client";

import { useState } from "react";

// Shared product-form primitives. Extracted from app/products/page.tsx so the
// Products editor AND the catalogue-scan review render categories identically
// (single source — R3/R4). Tokens only, so both themes read correctly.
// focus:outline-none removes the browser default; the focus-visible ring restores
// a keyboard-only focus indicator (the bare outline-none otherwise beats the global
// *:focus-visible rule and left inputs with no visible focus).
export const inputCls = "w-full rounded-xl px-3 py-2.5 text-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--brand)] transition-all";
export const inputStyle = {
  backgroundColor: "var(--bg-app)",
  color: "var(--text-primary)",
  border: "1px solid var(--border)",
};

// CategoryField picks a category from the existing ones (the organizing layer) or
// creates a new one — a CRM-style dropdown so categories stay consistent (no
// free-text typos). "+ New category…" reveals an input.
export function CategoryField({
  value,
  categories,
  onChange,
  ariaLabel,
}: {
  value: string;
  categories: string[];
  onChange: (v: string) => void;
  ariaLabel?: string;
}) {
  // Start in "create" mode if the current value is a brand-new category.
  const [creating, setCreating] = useState(!!value && !categories.includes(value));
  if (creating) {
    return (
      <div className="flex gap-2">
        <input
          className={inputCls}
          style={inputStyle}
          placeholder="New category (e.g. Men's)"
          value={value}
          autoFocus
          aria-label={ariaLabel}
          onChange={(e) => onChange(e.target.value)}
        />
        {categories.length > 0 && (
          <button
            type="button"
            onClick={() => { setCreating(false); onChange(""); }}
            className="shrink-0 text-xs font-medium"
            style={{ color: "var(--text-muted)" }}
          >
            Pick existing
          </button>
        )}
      </div>
    );
  }
  return (
    <select
      className={inputCls}
      style={inputStyle}
      value={value}
      aria-label={ariaLabel}
      onChange={(e) => { if (e.target.value === "__new__") { setCreating(true); onChange(""); } else onChange(e.target.value); }}
    >
      <option value="">No category</option>
      {categories.map((c) => <option key={c} value={c}>{c}</option>)}
      <option value="__new__">+ New category…</option>
    </select>
  );
}
