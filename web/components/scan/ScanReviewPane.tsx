"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Alert from "@/components/Alert";
import { warningLabel } from "@/components/import/warnings";
import { CategoryField } from "@/components/products/CategoryField";
import ScanCandidateCard, { type CandidateDraft } from "./ScanCandidateCard";
import type { ImportWarning, Product, ScanCandidate } from "@/lib/api";

// A local, revocable object-URL for one uploaded file — used by the side-by-side
// "original" panel so the owner can check the card against the source photo/PDF
// with no server round-trip (we already hold the File client-side).
export interface ScanFilePreview {
  id: string;
  url: string;
  name: string;
  isPdf: boolean;
}

const OTHER = "Other items"; // label for candidates the scan couldn't group

// draftFrom seeds an editable draft from an extracted candidate. Category is
// blank (the scan never guesses one); kind is normalized to product|service.
function draftFrom(c: ScanCandidate): CandidateDraft {
  return {
    name: c.name,
    price: c.price,
    description: c.description,
    category: "",
    kind: c.kind === "service" ? "service" : "product",
  };
}

export default function ScanReviewPane({
  candidates,
  previews,
  categories,
  warnings,
  adding,
  error,
  onClearError,
  onCancel,
  onAdd,
}: {
  candidates: ScanCandidate[];
  previews: ScanFilePreview[];
  categories: string[];
  warnings: ImportWarning[];
  adding: boolean;
  error: string | null;
  onClearError: () => void;
  onCancel: () => void;
  onAdd: (products: Product[]) => void;
}) {
  const [drafts, setDrafts] = useState<Record<string, CandidateDraft>>(() => {
    const m: Record<string, CandidateDraft> = {};
    candidates.forEach((c) => { m[c.id] = draftFrom(c); });
    return m;
  });
  // Duplicates default OFF; everything else default ON.
  const [checked, setChecked] = useState<Set<string>>(
    () => new Set(candidates.filter((c) => !c.duplicate).map((c) => c.id)),
  );
  const [onlyIssues, setOnlyIssues] = useState(false);
  const [sectionCat, setSectionCat] = useState<Record<string, string>>({});
  const [lightbox, setLightbox] = useState<string | null>(null);
  const [originalOpen, setOriginalOpen] = useState(false); // mobile collapse
  const [blankCursor, setBlankCursor] = useState(0);

  const nameRefs = useRef<Record<string, HTMLInputElement | null>>({});
  const priceRefs = useRef<Record<string, HTMLInputElement | null>>({});
  const lightboxCloseRef = useRef<HTMLButtonElement | null>(null);
  const lightboxTriggerRef = useRef<HTMLElement | null>(null);
  const [announce, setAnnounce] = useState("");

  // Announce the review once, when the pane mounts (it is keyed per job).
  useEffect(() => {
    setAnnounce(`Found ${candidates.length} item${candidates.length === 1 ? "" : "s"} to review`);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  // Lightbox: trap Escape so it closes only the lightbox (not the whole Modal via
  // its discard-confirm), move focus to the close button on open, and restore it
  // to the triggering thumbnail on close.
  useEffect(() => {
    if (!lightbox) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") { e.stopImmediatePropagation(); e.preventDefault(); setLightbox(null); }
    };
    document.addEventListener("keydown", onKey, true);
    lightboxCloseRef.current?.focus();
    return () => {
      document.removeEventListener("keydown", onKey, true);
      lightboxTriggerRef.current?.focus();
      lightboxTriggerRef.current = null;
    };
  }, [lightbox]);

  // 1-based display position for aria labels.
  const posOf = useMemo(() => {
    const m: Record<string, number> = {};
    candidates.forEach((c, i) => { m[c.id] = i + 1; });
    return m;
  }, [candidates]);

  // Section groups in first-seen order; the ungrouped bucket ("") goes last.
  const sections = useMemo(() => {
    const order: string[] = [];
    const map = new Map<string, ScanCandidate[]>();
    candidates.forEach((c) => {
      const key = (c.section || "").trim();
      if (!map.has(key)) { map.set(key, []); order.push(key); }
      map.get(key)!.push(c);
    });
    const keys = order.filter((k) => k !== "");
    if (map.has("")) keys.push("");
    return keys.map((key) => ({ key, label: key || OTHER, items: map.get(key)! }));
  }, [candidates]);

  // Category options = workspace categories ∪ anything typed into a draft.
  const categoryOptions = useMemo(() => {
    const seen = new Set<string>();
    const out: string[] = [];
    const add = (c?: string) => {
      const t = (c ?? "").trim();
      if (t && !seen.has(t.toLowerCase())) { seen.add(t.toLowerCase()); out.push(t); }
    };
    categories.forEach(add);
    Object.values(drafts).forEach((d) => add(d.category));
    return out;
  }, [categories, drafts]);

  const patch = (id: string, p: Partial<CandidateDraft>) =>
    setDrafts((d) => ({ ...d, [id]: { ...d[id], ...p } }));
  const toggle = (id: string) =>
    setChecked((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const setAll = (on: boolean) =>
    setChecked(on ? new Set(candidates.map((c) => c.id)) : new Set());
  const applySection = (items: ScanCandidate[], value: string) =>
    setDrafts((d) => { const n = { ...d }; items.forEach((c) => { n[c.id] = { ...n[c.id], category: value }; }); return n; });

  // An item needs attention if the scan flagged it (low-confidence / duplicate) OR
  // it's missing a price OR its name got emptied. A blank name MUST count as an
  // issue so the blank-name submit gate can never focus a row that "Only issues"
  // has filtered out. A once-unreadable price stops being an issue once filled
  // (mirrors the card clearing its red state).
  const isIssue = (c: ScanCandidate) =>
    c.low_confidence || c.duplicate ||
    drafts[c.id].price.trim() === "" || drafts[c.id].name.trim() === "";

  const allChecked = checked.size === candidates.length && candidates.length > 0;
  const someChecked = checked.size > 0 && !allChecked;
  const addable = candidates.filter((c) => checked.has(c.id) && drafts[c.id].name.trim() !== "");
  const blankPrice = candidates.filter((c) => checked.has(c.id) && drafts[c.id].price.trim() === "");

  const focusPrice = (id: string) => {
    const el = priceRefs.current[id];
    el?.focus();
    el?.scrollIntoView({ block: "center", behavior: "smooth" });
  };
  const focusBlankAt = (i: number) => {
    const ids = blankPrice.map((c) => c.id);
    if (ids.length === 0) return;
    const clamped = Math.max(0, Math.min(i, ids.length - 1));
    setBlankCursor(clamped);
    focusPrice(ids[clamped]);
  };
  const focusNextBlankAfter = (id: string) => {
    const ids = blankPrice.map((c) => c.id);
    if (ids.length === 0) return;
    const idx = ids.indexOf(id); // -1 when the current one was just filled
    focusPrice(ids[idx + 1] ?? ids[0]);
  };

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (adding) return;
    // Block on any CHECKED row with a blank name — focus the first offender.
    const blankName = candidates.find((c) => checked.has(c.id) && drafts[c.id].name.trim() === "");
    if (blankName) {
      const el = nameRefs.current[blankName.id];
      el?.focus();
      el?.scrollIntoView({ block: "center", behavior: "smooth" });
      return;
    }
    // Soft confirm when checked rows still have no price.
    if (blankPrice.length > 0) {
      const n = blankPrice.length;
      const ok = window.confirm(`${n} item${n === 1 ? "" : "s"} ${n === 1 ? "has" : "have"} no price. Add ${n === 1 ? "it" : "them"} anyway?`);
      if (!ok) return;
    }
    const products: Product[] = addable.map((c) => {
      const d = drafts[c.id];
      return {
        name: d.name.trim(),
        price: d.price.trim(),
        description: d.description.trim(),
        category: d.category.trim(),
        kind: d.kind,
        active: true,
      };
    });
    onAdd(products);
  };

  const banner = (warnings ?? []).filter((w) => w.message);
  // Items still shown under the current filter (so we can offer an "all resolved"
  // state when "Only issues" is on and nothing is left flagged).
  const visibleCount = onlyIssues ? candidates.filter(isIssue).length : candidates.length;

  return (
    <form onSubmit={submit} className="relative flex min-h-0 flex-1 flex-col">
      <p className="sr-only" role="status" aria-live="polite">{announce}</p>

      {/* Toolbar */}
      <div className="flex shrink-0 flex-wrap items-center gap-3 px-5 py-3 sm:px-6" style={{ borderBottom: "1px solid var(--border)" }}>
        <label className="flex items-center gap-2 text-sm font-semibold" style={{ color: "var(--text-primary)" }}>
          <input
            type="checkbox"
            className="h-4 w-4 cursor-pointer accent-[var(--brand)]"
            aria-label="Select all items"
            checked={allChecked}
            ref={(el) => { if (el) el.indeterminate = someChecked; }}
            onChange={(e) => setAll(e.target.checked)}
          />
          <span role="status" aria-live="polite">
            {checked.size} <span style={{ color: "var(--text-muted)" }}>of {candidates.length} selected</span>
          </span>
        </label>
        <div className="ml-auto">
          <button
            type="button"
            onClick={() => setOnlyIssues((v) => !v)}
            aria-pressed={onlyIssues}
            className="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            style={
              onlyIssues
                ? { backgroundColor: "var(--brand)", color: "#fff" }
                : { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }
            }
          >
            Only issues
          </button>
        </div>
      </div>

      {/* Fill-the-blanks strip */}
      {blankPrice.length > 0 && (
        <div
          className="flex shrink-0 flex-wrap items-center gap-2 px-5 py-2.5 sm:px-6"
          style={{ backgroundColor: "var(--warn-soft)", borderBottom: "1px solid var(--warn-border)" }}
          role="region"
          aria-label="Items needing a price"
        >
          <span className="text-xs font-semibold" style={{ color: "var(--warn)" }}>
            {blankPrice.length} item{blankPrice.length === 1 ? "" : "s"} need{blankPrice.length === 1 ? "s" : ""} a price
          </span>
          <div className="ml-auto flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => focusBlankAt(0)}
              className="min-h-11 rounded-lg px-4 text-xs font-semibold text-white"
              style={{ backgroundColor: "var(--brand)" }}
            >
              Fill them
            </button>
            <button
              type="button"
              aria-label="Previous item needing a price"
              onClick={() => focusBlankAt(blankCursor - 1)}
              className="grid h-11 w-11 place-items-center rounded-lg text-sm"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              ◂
            </button>
            <button
              type="button"
              aria-label="Next item needing a price"
              onClick={() => focusBlankAt(blankCursor + 1)}
              className="grid h-11 w-11 place-items-center rounded-lg text-sm"
              style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
            >
              ▸
            </button>
          </div>
        </div>
      )}

      {/* Body: side-by-side original (left, sticky on desktop) + the review list */}
      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4 sm:px-6">
        {banner.length > 0 && (
          <Alert variant="warning" size="sm" className="mb-4" title="Heads up">
            <ul className="space-y-0.5">
              {banner.map((w, i) => (
                <li key={i}><span className="font-medium">{warningLabel(w.code)}:</span> {w.message}</li>
              ))}
            </ul>
          </Alert>
        )}

        <div className="grid grid-cols-1 lg:grid-cols-[300px_minmax(0,1fr)] lg:gap-5">
          {/* Original panel */}
          {previews.length > 0 && (
            <aside className="mb-4 lg:mb-0 lg:sticky lg:top-0 lg:self-start">
              <button
                type="button"
                onClick={() => setOriginalOpen((v) => !v)}
                aria-expanded={originalOpen}
                className="flex w-full items-center justify-between rounded-xl px-3 py-2 text-xs font-semibold lg:hidden"
                style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
              >
                {originalOpen ? "Hide original" : `View original (${previews.length})`}
                <span aria-hidden>{originalOpen ? "▲" : "▼"}</span>
              </button>
              <div className={`${originalOpen ? "mt-2 block" : "hidden"} lg:mt-0 lg:block`}>
                <p className="mb-2 hidden text-[11px] font-semibold uppercase tracking-wider lg:block" style={{ color: "var(--text-muted)" }}>
                  Your price list
                </p>
                <div className="space-y-2 lg:max-h-[calc(90vh-14rem)] lg:overflow-y-auto lg:pr-1">
                  {previews.map((p) =>
                    p.isPdf ? (
                      <div key={p.id} className="overflow-hidden rounded-xl" style={{ border: "1px solid var(--border)" }}>
                        <object data={p.url} type="application/pdf" className="h-64 w-full" aria-label={p.name}>
                          <a
                            href={p.url}
                            target="_blank"
                            rel="noreferrer"
                            className="flex items-center gap-2 px-3 py-4 text-sm font-medium"
                            style={{ color: "var(--brand)" }}
                          >
                            <span aria-hidden>📄</span>
                            <span className="truncate">Open {p.name}</span>
                          </a>
                        </object>
                      </div>
                    ) : (
                      <button
                        key={p.id}
                        type="button"
                        onClick={(e) => { lightboxTriggerRef.current = e.currentTarget; setLightbox(p.url); }}
                        className="block w-full overflow-hidden rounded-xl"
                        style={{ border: "1px solid var(--border)" }}
                        aria-label={`View ${p.name} full size`}
                      >
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img src={p.url} alt={p.name} className="max-h-64 w-full object-contain" style={{ backgroundColor: "var(--bg-hover)" }} />
                      </button>
                    ),
                  )}
                </div>
              </div>
            </aside>
          )}

          {/* Review list, grouped by section */}
          <div className="space-y-6">
            {sections.map((sec) => {
              const visible = onlyIssues ? sec.items.filter(isIssue) : sec.items;
              if (visible.length === 0) return null;
              return (
                <section key={sec.key || "__other__"} aria-label={sec.label}>
                  <div className="mb-2.5 flex flex-wrap items-center gap-2">
                    <h3 className="text-sm font-bold uppercase tracking-wider" style={{ color: "var(--text-primary)" }}>{sec.label}</h3>
                    <span className="rounded-full px-2 py-0.5 text-[11px] font-semibold" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>
                      {sec.items.length}
                    </span>
                    <div className="ml-auto flex items-center gap-1.5">
                      <div className="w-40 sm:w-44">
                        <CategoryField
                          value={sectionCat[sec.key] ?? ""}
                          categories={categoryOptions}
                          onChange={(v) => setSectionCat((s) => ({ ...s, [sec.key]: v }))}
                          ariaLabel={`Category for the ${sec.label} section`}
                        />
                      </div>
                      <button
                        type="button"
                        onClick={() => applySection(sec.items, (sectionCat[sec.key] ?? "").trim())}
                        disabled={!(sectionCat[sec.key] ?? "").trim()}
                        className="min-h-11 shrink-0 rounded-xl px-4 text-xs font-semibold transition-colors disabled:opacity-40"
                        style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
                      >
                        Apply
                      </button>
                    </div>
                  </div>
                  <div className="space-y-3">
                    {visible.map((c) => (
                      <ScanCandidateCard
                        key={c.id}
                        candidate={c}
                        draft={drafts[c.id]}
                        checked={checked.has(c.id)}
                        categories={categoryOptions}
                        index={posOf[c.id]}
                        onToggle={() => toggle(c.id)}
                        onChange={(p) => patch(c.id, p)}
                        nameRef={(el) => { nameRefs.current[c.id] = el; }}
                        priceRef={(el) => { priceRefs.current[c.id] = el; }}
                        onPriceEnter={() => focusNextBlankAfter(c.id)}
                      />
                    ))}
                  </div>
                </section>
              );
            })}
            {onlyIssues && visibleCount === 0 && (
              <div className="py-12 text-center">
                <p className="text-sm font-semibold" style={{ color: "var(--text-primary)" }}>All issues resolved</p>
                <p className="mt-1 text-sm" style={{ color: "var(--text-muted)" }}>Everything looks good. Turn off “Only issues” to see all your items.</p>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Footer */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 px-5 pt-4 sm:px-6" style={{ borderTop: "1px solid var(--border-soft)", paddingBottom: "max(1rem, env(safe-area-inset-bottom))" }}>
        {error ? (
          <span className="min-w-0 flex-1 text-sm" style={{ color: "var(--danger)" }}>{error}</span>
        ) : (
          <span className="text-xs" style={{ color: "var(--text-muted)" }}>Edit anything that looks off. Nothing is saved until you add it.</span>
        )}
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={onCancel}
            className="rounded-xl px-4 py-2.5 text-sm font-medium"
            style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)", border: "1px solid var(--border)" }}
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={adding || addable.length === 0}
            onClick={onClearError}
            className="rounded-xl px-5 py-2.5 text-sm font-semibold text-white transition-all disabled:opacity-40"
            style={{ backgroundColor: "var(--brand)" }}
          >
            {adding ? "Adding…" : `Add ${addable.length} product${addable.length === 1 ? "" : "s"}`}
          </button>
        </div>
      </div>

      {/* Adding overlay — keeps the pane mounted so edits survive an add error */}
      {adding && (
        <div className="absolute inset-0 z-10 grid place-items-center rounded-2xl" style={{ backgroundColor: "rgba(0,0,0,0.35)" }}>
          <div className="flex flex-col items-center gap-3 rounded-2xl px-6 py-5" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            <div className="h-8 w-8 animate-spin rounded-full" style={{ border: "3px solid var(--border)", borderTopColor: "var(--brand)" }} />
            <p className="text-sm font-medium" style={{ color: "var(--text-primary)" }}>Adding your products…</p>
          </div>
        </div>
      )}

      {/* Lightbox — full-size original */}
      {lightbox && (
        <div
          className="absolute inset-0 z-20 grid place-items-center rounded-2xl p-4"
          style={{ backgroundColor: "rgba(0,0,0,0.85)" }}
          onClick={() => setLightbox(null)}
          role="dialog"
          aria-label="Original price list, full size"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={lightbox} alt="Original price list" className="max-h-full max-w-full object-contain" />
          <button
            ref={lightboxCloseRef}
            type="button"
            onClick={() => setLightbox(null)}
            aria-label="Close full-size view"
            className="absolute right-3 top-3 grid h-11 w-11 place-items-center rounded-full text-lg text-white"
            style={{ backgroundColor: "rgba(0,0,0,0.5)" }}
          >
            ✕
          </button>
        </div>
      )}
    </form>
  );
}
