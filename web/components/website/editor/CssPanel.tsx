"use client";

import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import type { CssNote } from "@/lib/api";
import { BRAND } from "@/lib/config";
import { byteLen, type CssPreviewState } from "@/components/website/editor/useCssPreview";

// CssPanel — the Custom CSS surface (WEBSITE_V4 S10). It rides the editor's existing edit
// system: typing writes config.custom_css through the SAME history.update as every other
// edit (one undo step per burst, lands in the draft, autosaves, publishes only on Publish)
// — no second save path. The box holds the owner's RAW input; the centre preview + the
// honesty surface below come from ONE server sanitizer (via useCssPreview) — so what the
// owner is told is, by construction, what publishes. This is a TOOL, not AI: warm, plain,
// owner-in-control, honest — the doer of every safety adjustment is SmartSeller (surfaced,
// never silent). Every colour/space is a CRM token; zero new npm deps (plain <textarea>).

const EDITOR_FONT = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
const PLACEHOLDER = "/* Example: tighten your headings */\nh1 { letter-spacing: -.02em; }";

// Per-severity treatment for the adjustments rows. NEVER colour-only — the note's own
// message names what happened; the glyph (aria-hidden) + ink are reinforcement.
const SEV: Record<CssNote["severity"], { glyph: string; color: string }> = {
  removed: { glyph: "✕", color: "#f59e0b" },
  rescoped: { glyph: "⧉", color: "var(--text-muted)" },
  info: { glyph: "ℹ", color: "var(--text-muted)" },
  skipped: { glyph: "?", color: "var(--text-muted)" },
};

const kb = (n: number) => (n / 1024).toFixed(n >= 10 * 1024 ? 0 : 1);
const truncate = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);

export interface CssPanelProps {
  value: string; // config.custom_css (RAW — what the box shows, round-trips losslessly)
  onChange: (css: string, discrete?: boolean) => void; // → history.update (coalesced; Clear = discrete)
  onUndo: () => void; // the editor's global undo — the "Undo" affordance after Clear
  preview: CssPreviewState; // sanitized / notes / limit / status / retry
  previewSlot?: ReactNode; // the live centre preview, reused as the Expand overlay's right pane
  onGoToTheme?: () => void; // jump to Theme → Fonts when a @import/@font-face note fires
}

export default function CssPanel({ value, onChange, onUndo, preview, previewSlot, onGoToTheme }: CssPanelProps) {
  const [expanded, setExpanded] = useState(false);
  const [justCleared, setJustCleared] = useState(false);
  const [coarse, setCoarse] = useState(false);

  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(pointer: coarse)");
    const on = () => setCoarse(mq.matches);
    on();
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);

  const isEmpty = value.trim() === "";
  const bytes = byteLen(value);
  const over = bytes > preview.limit;

  const clear = () => {
    onChange("", true); // discrete undo step (its own, not coalesced)
    setJustCleared(true);
  };
  const handleChange = (css: string) => {
    if (justCleared) setJustCleared(false);
    onChange(css);
  };

  const hint = `Tab indents · Esc leaves the box${coarse ? " · easiest on a computer" : ""}`;

  return (
    <div className="space-y-4">
      {/* Header: title + Expand */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span aria-hidden className="text-sm font-bold" style={{ fontFamily: EDITOR_FONT, color: "var(--brand)" }}>&lt;/&gt;</span>
          <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Custom CSS</h3>
        </div>
        <button
          onClick={() => setExpanded(true)}
          aria-label="Expand the editor to full screen"
          className="flex shrink-0 items-center gap-1.5 rounded-lg px-3 text-xs font-medium"
          style={{ minHeight: 44, backgroundColor: "var(--bg-card)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
        >
          <span aria-hidden>⤢</span><span className="hidden sm:inline">Expand</span>
        </button>
      </div>

      {/* Scope line (always) */}
      <p className="text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>
        Applies across your whole store, on every page.
      </p>

      {/* Empty state + cross-pointers (the "go deeper" story) */}
      {isEmpty && (
        <div className="rounded-xl p-3.5 text-xs leading-relaxed" style={{ backgroundColor: "var(--bg-card-alt)", border: "1px dashed var(--border)", color: "var(--text-secondary)" }}>
          <p>Add custom CSS to fine-tune fonts, spacing and colours beyond the theme controls. Most stores never need it — the Theme panel and section settings already cover almost everything.</p>
          <p className="mt-2" style={{ color: "var(--text-muted)" }}>
            Prefer to just describe a change? Use <span style={{ color: "var(--brand)" }}>Ask {BRAND}</span>. Want to drop in a video or Instagram post? Add a Video or Instagram section.
          </p>
        </div>
      )}

      {/* The box */}
      <CssTextarea value={value} onChange={handleChange} minHeight={220} hint={hint} />

      {/* Size meter */}
      <SizeMeter bytes={bytes} limit={preview.limit} />

      {/* Over-cap error (blocks nothing here — save re-checks server-side; this warns early) */}
      {over && (
        <div className="rounded-lg px-3 py-2 text-xs leading-relaxed" style={{ backgroundColor: "rgba(248,113,113,0.10)", border: "1px solid rgba(248,113,113,0.35)", color: "#f87171" }}>
          Your CSS is over the {Math.round(preview.limit / 1024)} KB limit. The part past the limit isn&apos;t applied — trim it to fit.
        </div>
      )}

      {/* Status line (checking / applied / offline-retry) */}
      <StatusLine status={preview.status} clean={preview.notes.length === 0 && !over} onRetry={preview.retry} />

      {/* The honesty surface — every adjustment the cage made (what + why + where) */}
      <AdjustmentsCard notes={preview.notes} onGoToTheme={onGoToTheme} />

      {/* Persistent safety + reversibility notes */}
      <div className="space-y-1.5 border-t pt-3 text-[11px] leading-relaxed" style={{ borderColor: "var(--border)", color: "var(--text-muted)" }}>
        <p>Your CSS only styles your storefront — it can&apos;t run code or affect anything else.</p>
        <p>Every change stays in your draft until you Publish. Clear the box anytime to remove it.</p>
      </div>

      {/* Clear + cleared/Undo affordance (no scary confirm) */}
      <div className="flex min-h-[20px] items-center gap-3">
        {!isEmpty && (
          <button onClick={clear} className="inline-flex items-center text-xs font-semibold text-red-400 transition-opacity hover:opacity-80" style={{ minHeight: 44 }}>
            Clear custom CSS
          </button>
        )}
        {justCleared && isEmpty && (
          <p className="text-xs" style={{ color: "var(--text-muted)" }}>
            Custom CSS cleared.{" "}
            <button onClick={onUndo} className="font-semibold" style={{ color: "var(--brand)" }}>Undo</button>
          </p>
        )}
      </div>

      {expanded && (
        <ExpandOverlay
          value={value}
          onChange={handleChange}
          hint={hint}
          bytes={bytes}
          preview={preview}
          previewSlot={previewSlot}
          onClose={() => setExpanded(false)}
        />
      )}
    </div>
  );
}

// ── the monospace box (shared by the inline panel + the Expand overlay) ──────────
function CssTextarea({
  value,
  onChange,
  minHeight,
  hint,
  autoFocus,
  grow,
}: {
  value: string;
  onChange: (css: string) => void;
  minHeight: number;
  hint: string;
  autoFocus?: boolean;
  grow?: boolean; // overlay: fill the pane height instead of a fixed min-height box
}) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const [focused, setFocused] = useState(false);
  const hintId = useId(); // unique per instance (inline box + Expand overlay both mount one)

  useEffect(() => {
    if (autoFocus) ref.current?.focus();
  }, [autoFocus]);

  // Tab inserts two spaces (Shift+Tab outdents); Esc blurs so keyboard/AT users are never
  // trapped. Edits flow through onChange (→ history.update), so the box round-trips + undoes.
  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Escape") { e.preventDefault(); ref.current?.blur(); return; }
    if (e.key !== "Tab") return;
    e.preventDefault();
    const ta = e.currentTarget;
    const s = ta.selectionStart;
    const en = ta.selectionEnd;
    const v = ta.value;
    if (e.shiftKey) {
      const lineStart = v.lastIndexOf("\n", s - 1) + 1;
      const lead = v.slice(lineStart, lineStart + 2);
      const remove = lead === "  " ? 2 : lead.startsWith(" ") ? 1 : 0;
      if (!remove) return;
      onChange(v.slice(0, lineStart) + v.slice(lineStart + remove));
      const a = Math.max(lineStart, s - remove);
      const b = Math.max(lineStart, en - remove);
      requestAnimationFrame(() => ref.current?.setSelectionRange(a, b));
    } else {
      onChange(v.slice(0, s) + "  " + v.slice(en));
      requestAnimationFrame(() => ref.current?.setSelectionRange(s + 2, s + 2));
    }
  };

  return (
    <div className={grow ? "flex min-h-0 flex-1 flex-col" : undefined}>
      <textarea
        ref={ref}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={onKeyDown}
        onFocus={() => setFocused(true)}
        onBlur={() => setFocused(false)}
        spellCheck={false}
        autoCapitalize="off"
        autoCorrect="off"
        autoComplete="off"
        placeholder={PLACEHOLDER}
        aria-label="Custom CSS"
        aria-keyshortcuts="Tab Escape"
        aria-describedby={hintId}
        wrap="soft"
        className={`w-full resize-none rounded-xl px-3 py-2.5 outline-none ${grow ? "min-h-0 flex-1" : ""}`}
        style={{
          fontFamily: EDITOR_FONT,
          fontSize: 16,
          lineHeight: 1.6,
          whiteSpace: "pre-wrap",
          wordBreak: "break-word",
          minHeight,
          maxHeight: grow ? undefined : "50vh",
          backgroundColor: "var(--bg-app)",
          color: "var(--text-primary)",
          border: `1px solid ${focused ? "var(--brand)" : "var(--border)"}`,
          boxShadow: focused ? "0 0 0 3px var(--brand-soft)" : undefined,
        }}
      />
      <p id={hintId} className="mt-1.5 text-[11px]" style={{ color: "var(--text-muted)" }}>{hint}</p>
    </div>
  );
}

// ── the size meter (bytes vs the endpoint's limit; text equivalent, never colour-only) ──
function SizeMeter({ bytes, limit }: { bytes: number; limit: number }) {
  const over = bytes > limit;
  const pct = Math.min(100, limit > 0 ? (bytes / limit) * 100 : 0);
  const near = !over && pct >= 90;
  const fill = over ? "#f87171" : near ? "#f59e0b" : "var(--brand)";
  const ink = over ? "#f87171" : near ? "#f59e0b" : "var(--text-muted)";
  return (
    <div>
      <div className="h-1.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--bg-hover)" }}>
        <div className="h-full rounded-full transition-all" style={{ width: `${bytes > 0 ? Math.max(pct, 3) : 0}%`, backgroundColor: fill }} />
      </div>
      <div className="mt-1 flex items-center justify-between text-[11px]" style={{ color: ink }}>
        <span>{kb(bytes)} KB of {Math.round(limit / 1024)} KB</span>
        {over && <span className="font-semibold">Over the limit</span>}
      </div>
    </div>
  );
}

// ── the checking / applied / offline status line ─────────────────────────────────
function StatusLine({ status, clean, onRetry }: { status: CssPreviewState["status"]; clean: boolean; onRetry: () => void }) {
  if (status === "checking") {
    return <p className="text-xs" style={{ color: "var(--text-muted)" }}>Checking…</p>;
  }
  if (status === "error") {
    return (
      <p className="text-xs leading-relaxed" style={{ color: "var(--text-secondary)" }}>
        Couldn&apos;t check your CSS just now — showing your last saved version.{" "}
        <button onClick={onRetry} className="inline-flex items-center font-semibold" style={{ color: "var(--brand)", minHeight: 44 }}>Retry</button>
      </p>
    );
  }
  if (status === "ok" && clean) {
    return <p className="text-xs font-medium" style={{ color: "var(--emerald)" }}>Applied to your store ✓</p>;
  }
  return null;
}

// ── the honesty surface: one row per adjustment (what + why + where) ─────────────
function AdjustmentsCard({ notes, onGoToTheme }: { notes: CssNote[]; onGoToTheme?: () => void }) {
  if (notes.length === 0) return null;
  const n = notes.length;
  const hasFontImport = notes.some((note) => note.code === "font_import");
  return (
    <div
      role="status"
      aria-live="polite"
      className="rounded-xl p-3"
      style={{ backgroundColor: "var(--bg-card-alt)", border: "1px solid var(--border)" }}
    >
      <p className="text-xs font-semibold" style={{ color: "var(--text-primary)" }}>
        {BRAND} adjusted {n} {n === 1 ? "thing" : "things"} to keep your store safe and fast.
      </p>
      <ul className="mt-2 space-y-2">
        {notes.map((note, i) => {
          const sev = SEV[note.severity] ?? SEV.info;
          return (
            <li key={`${note.code}-${i}`} className="flex gap-2 text-xs leading-relaxed" style={{ color: "var(--text-secondary)" }}>
              <span aria-hidden className="shrink-0 font-bold" style={{ color: sev.color }}>{sev.glyph}</span>
              <span className="min-w-0">
                {note.message}
                {note.count && note.count > 1 ? <span style={{ color: "var(--text-muted)" }}> (×{note.count})</span> : null}
                {note.snippet && (
                  <code className="mt-1 block truncate rounded px-1.5 py-0.5 text-[11px]" style={{ fontFamily: EDITOR_FONT, backgroundColor: "var(--bg-app)", color: "var(--text-muted)", border: "1px solid var(--border)" }}>
                    {truncate(note.snippet, 64)}
                  </code>
                )}
              </span>
            </li>
          );
        })}
      </ul>
      {/* @import/@font-face fonts are removed by the cage — offer the curated Theme font list. */}
      {hasFontImport && onGoToTheme && (
        <button onClick={onGoToTheme} className="mt-2.5 inline-flex items-center gap-1 text-xs font-semibold" style={{ color: "var(--brand)", minHeight: 44 }}>
          Choose a font in Theme →
        </button>
      )}
    </div>
  );
}

// ── the Expand overlay: full-height, two panes (code + live preview) ─────────────
// Reuses AddSectionDrawer's overlay mechanics: dark scrim, Esc-close, focus-trap,
// return-focus. The right pane is the SAME live preview the centre shows (sanitized),
// so it stays WYSIWYG. On <1024 it stacks (code on top, preview below).
function ExpandOverlay({
  value,
  onChange,
  hint,
  bytes,
  preview,
  previewSlot,
  onClose,
}: {
  value: string;
  onChange: (css: string) => void;
  hint: string;
  bytes: number;
  preview: CssPreviewState;
  previewSlot?: ReactNode;
  onClose: () => void;
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  const returnFocus = useRef<Element | null>(null);
  const over = bytes > preview.limit;

  useEffect(() => {
    returnFocus.current = document.activeElement;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") { e.preventDefault(); onClose(); } };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      (returnFocus.current as HTMLElement | null)?.focus?.();
    };
  }, [onClose]);

  // Keep Tab inside the dialog (the textarea handles its own Tab-to-indent + Esc, so it
  // never reaches this trap while the box is focused).
  const onPanelKey = (e: React.KeyboardEvent) => {
    if (e.key !== "Tab") return;
    const nodes = panelRef.current?.querySelectorAll<HTMLElement>('a[href],button:not([disabled]),textarea,input,[tabindex]:not([tabindex="-1"])');
    if (!nodes || nodes.length === 0) return;
    const first = nodes[0];
    const last = nodes[nodes.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  };

  return (
    <div className="fixed inset-0 z-50" style={{ backgroundColor: "rgba(0,0,0,0.5)" }} onClick={onClose}>
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-label="Custom CSS — full-screen editor"
        onKeyDown={onPanelKey}
        onClick={(e) => e.stopPropagation()}
        className="absolute inset-2 flex flex-col overflow-hidden rounded-2xl shadow-2xl sm:inset-4 lg:inset-6"
        style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}
      >
        {/* Header */}
        <div className="flex shrink-0 items-center justify-between gap-2 px-4 py-3" style={{ borderBottom: "1px solid var(--border)" }}>
          <div className="flex items-center gap-2">
            <span aria-hidden className="text-sm font-bold" style={{ fontFamily: EDITOR_FONT, color: "var(--brand)" }}>&lt;/&gt;</span>
            <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>Custom CSS</h3>
          </div>
          <button onClick={onClose} aria-label="Close full-screen editor" className="grid place-items-center rounded-lg" style={{ minWidth: 44, minHeight: 44, color: "var(--text-muted)", border: "1px solid var(--border)" }}>✕</button>
        </div>

        {/* Two panes */}
        <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
          {/* Code pane (~46% on desktop) */}
          <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4 lg:max-w-[46%]">
            <p className="text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>Applies across your whole store, on every page.</p>
            <CssTextarea value={value} onChange={onChange} minHeight={200} hint={hint} autoFocus grow />
            <SizeMeter bytes={bytes} limit={preview.limit} />
            {over && (
              <div className="rounded-lg px-3 py-2 text-xs leading-relaxed" style={{ backgroundColor: "rgba(248,113,113,0.10)", border: "1px solid rgba(248,113,113,0.35)", color: "#f87171" }}>
                Your CSS is over the {Math.round(preview.limit / 1024)} KB limit. The part past the limit isn&apos;t applied — trim it to fit.
              </div>
            )}
            <StatusLine status={preview.status} clean={preview.notes.length === 0 && !over} onRetry={preview.retry} />
            <AdjustmentsCard notes={preview.notes} />
            <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
              Your CSS only styles your storefront — it can&apos;t run code or affect anything else. Every change stays in your draft until you Publish.
            </p>
          </div>

          {/* Live preview pane */}
          <div className="min-h-0 flex-1 border-t lg:border-l lg:border-t-0" style={{ borderColor: "var(--border)" }}>
            {previewSlot ?? (
              <div className="grid h-full place-items-center p-6 text-center text-xs" style={{ color: "var(--text-muted)" }}>
                Live preview appears here.
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
