"use client";

import { useState } from "react";
import { formatINR, type ImportPreviewRow, type ImportVariantGroup } from "@/lib/api";
import { warningLabel, isBlockingTone } from "./warnings";

// SECURITY (import audit): every field below (name, description, category,
// variant labels, warning messages) is external / semi-trusted data from the
// merchant's source store. It is rendered with DEFAULT React text interpolation
// ONLY — never dangerouslySetInnerHTML — so no raw HTML from the source can
// execute. Do not "improve" this by injecting HTML.

const cellCls = "px-3 py-2.5 align-top";
const inputCls = "w-full rounded-lg px-2.5 py-1.5 text-xs focus:outline-none transition-all";
const inputStyle = {
  backgroundColor: "var(--input-bg)",
  color: "var(--text-primary)",
  border: "1px solid var(--input-border)",
};

// variantSummary renders a compact one-line variant summary (e.g. "Size: S, M, L +2").
function variantSummary(v?: ImportVariantGroup): string {
  const opts = v?.options ?? [];
  if (opts.length === 0) return "";
  const labels = opts.map((o) => o.label).filter(Boolean);
  const shown = labels.slice(0, 3).join(", ");
  const more = labels.length > 3 ? ` +${labels.length - 3}` : "";
  return `${v?.name ? `${v.name}: ` : ""}${shown}${more}`;
}

// CategoryCell — a compact CRM-style picker (matches the /products pattern):
// choose an existing category or reveal an input to create a new one. Keeps
// imported categories consistent instead of a free-text free-for-all.
function CategoryCell({ value, options, onChange }: { value: string; options: string[]; onChange: (v: string) => void }) {
  const [creating, setCreating] = useState(!!value && !options.includes(value));
  if (creating) {
    return (
      <div className="flex items-center gap-1.5">
        <input
          className={inputCls}
          style={inputStyle}
          placeholder="New category"
          value={value}
          autoFocus
          onChange={(e) => onChange(e.target.value)}
        />
        <button
          type="button"
          onClick={() => { setCreating(false); onChange(""); }}
          className="shrink-0 text-[11px] font-medium"
          style={{ color: "var(--text-muted)" }}
        >
          Pick
        </button>
      </div>
    );
  }
  return (
    <select
      className={inputCls}
      style={inputStyle}
      value={value}
      onChange={(e) => {
        if (e.target.value === "__new__") { setCreating(true); onChange(""); }
        else onChange(e.target.value);
      }}
    >
      <option value="">No category</option>
      {options.map((c) => <option key={c} value={c}>{c}</option>)}
      <option value="__new__">+ New category…</option>
    </select>
  );
}

// WarningChips renders the per-row warnings as compact chips; the full backend
// message shows on hover.
function WarningChips({ warnings }: { warnings?: ImportPreviewRow["warnings"] }) {
  if (!warnings || warnings.length === 0) {
    return <span className="text-xs" style={{ color: "var(--text-muted)" }}>—</span>;
  }
  return (
    <div className="flex flex-wrap gap-1">
      {warnings.map((w, i) => {
        const red = isBlockingTone(w.code);
        return (
          <span
            key={i}
            title={w.message}
            className={`cursor-help rounded-md px-1.5 py-0.5 text-[10px] font-semibold ${
              red
                ? "bg-red-500/10 text-red-300 border border-red-500/25"
                : "bg-amber-400/10 text-amber-300 border border-amber-400/25"
            }`}
          >
            {warningLabel(w.code)}
          </span>
        );
      })}
    </div>
  );
}

export default function ImportPreviewTable({
  rows,
  selected,
  categoryOf,
  categoryOptions,
  onToggle,
  onToggleAll,
  onCategory,
}: {
  rows: ImportPreviewRow[];
  selected: Set<number>;
  categoryOf: (i: number) => string;
  categoryOptions: string[];
  onToggle: (i: number) => void;
  onToggleAll: (checked: boolean) => void;
  onCategory: (i: number, value: string) => void;
}) {
  const allSelected = selected.size === rows.length && rows.length > 0;
  const th = "px-3 py-2 text-left text-[11px] font-semibold uppercase tracking-wider whitespace-nowrap";

  return (
    // The table lives in its own horizontal-scroll wrapper so the PAGE never
    // scrolls sideways on narrow screens — only this pane does.
    <div className="overflow-x-auto">
      <table className="w-full min-w-[860px] border-collapse text-sm">
        <thead>
          <tr style={{ borderBottom: "1px solid var(--border)" }}>
            <th className={`${th} w-10`}>
              <input
                type="checkbox"
                aria-label="Select all"
                className="h-4 w-4 cursor-pointer accent-[var(--brand)]"
                checked={allSelected}
                ref={(el) => { if (el) el.indeterminate = selected.size > 0 && !allSelected; }}
                onChange={(e) => onToggleAll(e.target.checked)}
              />
            </th>
            <th className={th} style={{ color: "var(--text-muted)" }}>Product</th>
            <th className={th} style={{ color: "var(--text-muted)" }}>Price</th>
            <th className={th} style={{ color: "var(--text-muted)" }}>MRP</th>
            <th className={`${th} w-44`} style={{ color: "var(--text-muted)" }}>Category</th>
            <th className={th} style={{ color: "var(--text-muted)" }}>Variants</th>
            <th className={th} style={{ color: "var(--text-muted)" }}>Issues</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((p, i) => {
            const isSel = selected.has(i);
            const img = p.image_urls?.[0];
            const hasMRP = (p.mrp_paise ?? 0) > p.price_paise;
            const vs = variantSummary(p.variants);
            return (
              <tr
                key={p.source_id || i}
                style={{
                  borderBottom: "1px solid var(--border-soft)",
                  opacity: isSel ? 1 : 0.5,
                  backgroundColor: isSel ? "transparent" : "var(--bg-card-alt)",
                }}
              >
                <td className={cellCls}>
                  <input
                    type="checkbox"
                    aria-label={`Select ${p.name}`}
                    className="mt-1 h-4 w-4 cursor-pointer accent-[var(--brand)]"
                    checked={isSel}
                    onChange={() => onToggle(i)}
                  />
                </td>
                <td className={cellCls}>
                  <div className="flex items-start gap-2.5">
                    {img ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={img} alt="" className="h-11 w-11 shrink-0 rounded-lg object-cover" style={{ backgroundColor: "var(--bg-hover)" }} />
                    ) : (
                      <div className="grid h-11 w-11 shrink-0 place-items-center rounded-lg text-[9px]" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                        no img
                      </div>
                    )}
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="font-semibold" style={{ color: "var(--text-primary)" }}>{p.name || "Untitled"}</span>
                        {p.kind === "service" && (
                          <span className="rounded px-1 py-px text-[9px] font-semibold" style={{ backgroundColor: "rgba(139,92,246,0.15)", color: "#a78bfa" }}>Service</span>
                        )}
                      </div>
                      {p.description && (
                        <p className="mt-0.5 line-clamp-2 text-xs" style={{ color: "var(--text-muted)" }}>{p.description}</p>
                      )}
                    </div>
                  </div>
                </td>
                <td className={cellCls}>
                  {p.price_paise > 0 ? (
                    <span className="font-medium tabular-nums whitespace-nowrap" style={{ color: "var(--text-primary)" }}>{formatINR(p.price_paise)}</span>
                  ) : (
                    <span className="text-xs" style={{ color: "var(--text-muted)" }}>—</span>
                  )}
                </td>
                <td className={cellCls}>
                  {hasMRP ? (
                    <span className="text-xs tabular-nums line-through whitespace-nowrap" style={{ color: "var(--text-muted)" }}>{formatINR(p.mrp_paise!)}</span>
                  ) : (
                    <span className="text-xs" style={{ color: "var(--text-muted)" }}>—</span>
                  )}
                </td>
                <td className={cellCls}>
                  <CategoryCell value={categoryOf(i)} options={categoryOptions} onChange={(v) => onCategory(i, v)} />
                </td>
                <td className={cellCls}>
                  {vs ? (
                    <span className="text-xs" style={{ color: "var(--text-secondary)" }}>{vs}</span>
                  ) : (
                    <span className="text-xs" style={{ color: "var(--text-muted)" }}>—</span>
                  )}
                </td>
                <td className={cellCls}>
                  <WarningChips warnings={p.warnings} />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
