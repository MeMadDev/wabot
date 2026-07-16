"use client";

import type { ScanCandidate } from "@/lib/api";
import { CategoryField, inputCls, inputStyle } from "@/components/products/CategoryField";

// One row of the scan review — an editable product card. Every value shown here
// (name / price / description) is OCR output from the owner's photo: it is
// UNTRUSTED text and is rendered with default React interpolation only, never
// dangerouslySetInnerHTML. The owner edits it before anything is saved.

export interface CandidateDraft {
  name: string;
  price: string;
  description: string;
  category: string;
  kind: "product" | "service";
}

// A small confidence chip (token-driven so it reads in both themes).
function Chip({ tone, children }: { tone: "danger" | "warn"; children: React.ReactNode }) {
  const accent = tone === "danger" ? "--danger" : "--warn";
  const soft = tone === "danger" ? "--danger-soft" : "--warn-soft";
  const border = tone === "danger" ? "--danger-border" : "--warn-border";
  return (
    <span
      className="rounded-md px-1.5 py-0.5 text-[10px] font-semibold"
      style={{ color: `var(${accent})`, backgroundColor: `var(${soft})`, border: `1px solid var(${border})` }}
    >
      {children}
    </span>
  );
}

export default function ScanCandidateCard({
  candidate,
  draft,
  checked,
  categories,
  index,
  onToggle,
  onChange,
  nameRef,
  priceRef,
  onPriceEnter,
}: {
  candidate: ScanCandidate;
  draft: CandidateDraft;
  checked: boolean;
  categories: string[];
  index: number; // 1-based, for aria labels
  onToggle: () => void;
  onChange: (patch: Partial<CandidateDraft>) => void;
  nameRef?: (el: HTMLInputElement | null) => void;
  priceRef?: (el: HTMLInputElement | null) => void;
  onPriceEnter?: () => void;
}) {
  const priceBlank = draft.price.trim() === "";
  // The "couldn't read the price" state is the core trust promise — it must CLEAR
  // the instant the owner types a price. Gate the red border / aria-invalid / "No
  // price" chip on the draft still being blank, never on the static extraction
  // flag alone.
  const priceUnreadable = candidate.price_unreadable && priceBlank;

  return (
    <div
      className="rounded-2xl p-3 transition-colors"
      style={{
        backgroundColor: checked ? "var(--bg-card)" : "var(--bg-card-alt)",
        border: "1px solid var(--border)",
      }}
    >
      <div className="flex gap-3">
        {/* Include toggle */}
        <input
          type="checkbox"
          checked={checked}
          onChange={onToggle}
          aria-label={`Include item ${index}${draft.name ? `: ${draft.name}` : ""}`}
          className="mt-2.5 h-4 w-4 shrink-0 cursor-pointer accent-[var(--brand)]"
        />

        <div className="min-w-0 flex-1 space-y-2">
          {/* Row 1: name + type toggle */}
          <div className="flex flex-col gap-2 sm:flex-row">
            <input
              ref={nameRef}
              className={`${inputCls} flex-1`}
              style={inputStyle}
              placeholder="Product name *"
              value={draft.name}
              aria-label={`Name for item ${index}`}
              onChange={(e) => onChange({ name: e.target.value })}
            />
            <div className="flex shrink-0 gap-1.5" role="group" aria-label={`Type for item ${index}`}>
              {(["product", "service"] as const).map((k) => (
                <button
                  key={k}
                  type="button"
                  onClick={() => onChange({ kind: k })}
                  aria-pressed={draft.kind === k}
                  className="min-h-11 rounded-xl px-3 py-2 text-xs font-medium capitalize transition-colors"
                  style={
                    draft.kind === k
                      ? { backgroundColor: "var(--brand)", color: "#fff" }
                      : { backgroundColor: "var(--bg-app)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
                  }
                >
                  {k === "product" ? "Product" : "Service"}
                </button>
              ))}
            </div>
          </div>

          {/* Row 2: price + category */}
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <input
              ref={priceRef}
              className={inputCls}
              style={{
                ...inputStyle,
                border: `1px solid ${priceUnreadable ? "var(--danger)" : "var(--border)"}`,
              }}
              inputMode="text"
              placeholder={priceUnreadable ? "Couldn't read — add price" : "Price (e.g. ₹799)"}
              value={draft.price}
              aria-label={`Price for item ${index}`}
              aria-invalid={priceUnreadable || undefined}
              onChange={(e) => onChange({ price: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === "Enter") { e.preventDefault(); onPriceEnter?.(); }
              }}
            />
            <CategoryField
              value={draft.category}
              categories={categories}
              onChange={(v) => onChange({ category: v })}
              ariaLabel={`Category for item ${index}`}
            />
          </div>

          {/* Optional description */}
          <textarea
            className={inputCls}
            style={inputStyle}
            rows={2}
            placeholder="Description (optional — the AI uses it to recommend the best-fit item)"
            value={draft.description}
            aria-label={`Description for item ${index}`}
            onChange={(e) => onChange({ description: e.target.value })}
          />

          {/* Confidence chips */}
          {(priceUnreadable || priceBlank || candidate.low_confidence || candidate.duplicate) && (
            <div className="flex flex-wrap items-center gap-1.5">
              {priceUnreadable ? (
                <Chip tone="danger">No price</Chip>
              ) : priceBlank ? (
                <Chip tone="warn">Add a price</Chip>
              ) : null}
              {candidate.low_confidence && <Chip tone="warn">Double-check</Chip>}
              {candidate.duplicate && <Chip tone="warn">Already in catalogue</Chip>}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
