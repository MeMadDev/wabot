"use client";

import { useEffect, useRef, useState } from "react";
import type { WebsiteBlockDef, WebsiteRegistry, WebsiteSection, WebsiteSectionDef } from "@/lib/api";

// SectionTree — the editor's left tree (WEBSITE_V4_S5 Part 1). It replaces the old
// chip-grid section list: reorderable section rows (handle-drag + snap-back + drop
// line, eye-hide, inline-confirm delete, disclosure caret for block-bearing types),
// indented block child rows (reorder within a section, click → select + pulse in the
// panel), a "+ Add section" trigger, and a never-blank empty state. Native HTML5 DnD
// (zero-dep) for mouse; Alt+↑/↓ and a `⋮` overflow menu cover touch + keyboard at every
// breakpoint. All colour/spacing come from the CRM tokens.

// ── tiny inline icons (currentColor) ─────────────────────────────────────────────
function GripIcon() {
  return (
    <svg width="10" height="16" viewBox="0 0 10 16" fill="currentColor" aria-hidden>
      <circle cx="2.5" cy="3" r="1.25" /><circle cx="7.5" cy="3" r="1.25" />
      <circle cx="2.5" cy="8" r="1.25" /><circle cx="7.5" cy="8" r="1.25" />
      <circle cx="2.5" cy="13" r="1.25" /><circle cx="7.5" cy="13" r="1.25" />
    </svg>
  );
}
function ChevronIcon({ open }: { open: boolean }) {
  return (
    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2.4} strokeLinecap="round" strokeLinejoin="round" aria-hidden style={{ transform: open ? "rotate(90deg)" : "none", transition: "transform 120ms" }}>
      <path d="M9 6l6 6-6 6" />
    </svg>
  );
}
function EyeIcon({ off }: { off: boolean }) {
  const p = { width: 15, height: 15, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 1.8, strokeLinecap: "round" as const, strokeLinejoin: "round" as const, "aria-hidden": true };
  return off ? (
    <svg {...p}><path d="M3 3l18 18" /><path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" /><path d="M9.4 5.2A9 9 0 0 1 21 12a15 15 0 0 1-2.2 2.9M6.2 6.2A15 15 0 0 0 3 12a9 9 0 0 0 12 5.6" /></svg>
  ) : (
    <svg {...p}><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z" /><circle cx="12" cy="12" r="2.6" /></svg>
  );
}
function TrashIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M4 7h16M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2M6 7l1 13a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-13" />
    </svg>
  );
}
function DotsIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
      <circle cx="12" cy="5" r="1.7" /><circle cx="12" cy="12" r="1.7" /><circle cx="12" cy="19" r="1.7" />
    </svg>
  );
}

// hasBlocks reports whether a section type carries repeatable blocks (drives the
// disclosure caret + the block-child rows). Matches the registry: testimonials,
// price-list, hours-location, trust-strip, booking-cta, offer-festival.
function hasBlocks(def?: WebsiteSectionDef): boolean {
  return (def?.blocks?.length ?? 0) > 0;
}

// blockRowLabel — "{blockLabel} · {first non-empty text}" so a long list stays scannable.
function blockRowLabel(bd: WebsiteBlockDef | undefined, settings: Record<string, unknown>): string {
  if (!bd) return "Block";
  for (const s of bd.settings) {
    const v = settings[s.id];
    if (typeof v === "string" && v.trim()) return `${bd.label} · ${v.trim()}`;
  }
  return bd.label;
}

interface BlockChild { label: string; blockType: string }

// blockChildren reads a section's blocks in stored order using its STORAGE SHAPE: a
// legacy section's rows live in Section.items (single "item" block), an S4 section's in
// Section.blocks ([{type,settings}]).
function blockChildren(section: WebsiteSection, def?: WebsiteSectionDef): BlockChild[] {
  if (!def || !hasBlocks(def)) return [];
  if (def.legacy) {
    const bd = def.blocks![0];
    return (section.items ?? []).map((it) => ({ label: blockRowLabel(bd, it as unknown as Record<string, unknown>), blockType: bd.type }));
  }
  return (section.blocks ?? []).map((b) => {
    const bd = def.blocks!.find((d) => d.type === b.type);
    return { label: blockRowLabel(bd, (b.settings ?? {}) as Record<string, unknown>), blockType: b.type };
  });
}

// addableBlocks lists the block types a section accepts + whether each is at its max.
function addableBlocks(section: WebsiteSection, def?: WebsiteSectionDef): { type: string; label: string; full: boolean }[] {
  if (!def || !hasBlocks(def)) return [];
  if (def.legacy) {
    const bd = def.blocks![0];
    const count = section.items?.length ?? 0;
    return [{ type: bd.type, label: bd.label, full: bd.max > 0 && count >= bd.max }];
  }
  const counts: Record<string, number> = {};
  for (const b of section.blocks ?? []) counts[b.type] = (counts[b.type] ?? 0) + 1;
  return def.blocks!.map((bd) => ({ type: bd.type, label: bd.label, full: bd.max > 0 && (counts[bd.type] ?? 0) >= bd.max }));
}

// index remap helpers keep the (index-keyed) expanded set coherent across reorder/delete.
function shiftIndex(idx: number, from: number, to: number): number {
  if (idx === from) return to;
  if (from < to && idx > from && idx <= to) return idx - 1;
  if (from > to && idx >= to && idx < from) return idx + 1;
  return idx;
}

type Drag =
  | { kind: "section"; from: number }
  | { kind: "block"; section: number; from: number }
  | null;

export interface SectionTreeProps {
  sections: WebsiteSection[];
  registry: WebsiteRegistry | null;
  selected: number | null;
  selectedBlock: number | null;
  onSelectSection: (i: number) => void;
  onSelectBlock: (sectionIdx: number, blockIdx: number) => void;
  onToggleVisible: (i: number) => void;
  onDeleteSection: (i: number) => void;
  onReorderSection: (from: number, to: number) => void;
  onReorderBlock: (sectionIdx: number, from: number, to: number) => void;
  onAddBlock: (sectionIdx: number, blockType: string) => void;
  onAddSection: () => void;
}

export default function SectionTree({
  sections,
  registry,
  selected,
  selectedBlock,
  onSelectSection,
  onSelectBlock,
  onToggleVisible,
  onDeleteSection,
  onReorderSection,
  onReorderBlock,
  onAddBlock,
  onAddSection,
}: SectionTreeProps) {
  const defOf = (s: WebsiteSection) => registry?.sections.find((d) => d.type === s.type);

  const [expanded, setExpanded] = useState<Set<number>>(() => new Set());
  const [drag, setDrag] = useState<Drag>(null);
  const [dropGap, setDropGap] = useState<number | null>(null);
  const [blockDrop, setBlockDrop] = useState<{ section: number; gap: number } | null>(null);
  const [confirmDel, setConfirmDel] = useState<number | null>(null);
  const [menuFor, setMenuFor] = useState<number | null>(null);
  const [addBlockFor, setAddBlockFor] = useState<number | null>(null);
  const [live, setLive] = useState("");
  const [coarse, setCoarse] = useState(false);

  const pointerOnHandle = useRef(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(pointer: coarse)");
    const on = () => setCoarse(mq.matches);
    on();
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);

  // Auto-expand a block-bearing section on selection + scroll its row into view (e.g.
  // right after "Add section" seeds one at the end).
  useEffect(() => {
    if (selected == null) return;
    const sec = sections[selected];
    if (sec && hasBlocks(defOf(sec))) setExpanded((s) => (s.has(selected) ? s : new Set(s).add(selected)));
    rootRef.current?.querySelector<HTMLElement>(`[data-sec="${selected}"]`)?.scrollIntoView({ block: "nearest" });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected, sections.length]);

  const announce = (msg: string) => setLive(msg);

  const toggleExpand = (i: number) =>
    setExpanded((s) => { const n = new Set(s); n.has(i) ? n.delete(i) : n.add(i); return n; });

  const endDrag = () => { setDrag(null); setDropGap(null); setBlockDrop(null); pointerOnHandle.current = false; };

  const defLabel = (s: WebsiteSection) => defOf(s)?.label ?? s.type;

  // All reorders/deletes route through these so the expanded set stays aligned.
  const doReorderSection = (from: number, to: number) => {
    if (from === to || from < 0 || to < 0 || from >= sections.length || to >= sections.length) return;
    setExpanded((s) => { const n = new Set<number>(); for (const idx of s) n.add(shiftIndex(idx, from, to)); return n; });
    onReorderSection(from, to);
    announce(`Moved ${defLabel(sections[from])} to position ${to + 1} of ${sections.length}`);
  };
  const doDeleteSection = (i: number) => {
    setExpanded((s) => { const n = new Set<number>(); for (const idx of s) { if (idx === i) continue; n.add(idx > i ? idx - 1 : idx); } return n; });
    setConfirmDel(null);
    setMenuFor(null);
    onDeleteSection(i);
    announce(`Deleted ${defLabel(sections[i])} section`);
  };

  // ── section drag ────────────────────────────────────────────────────────────
  const startSectionDrag = (e: React.DragEvent, i: number) => {
    if (!pointerOnHandle.current) { e.preventDefault(); return; }
    pointerOnHandle.current = false;
    e.dataTransfer.effectAllowed = "move";
    try { e.dataTransfer.setData("text/plain", `s${i}`); } catch { /* Safari */ }
    setDrag({ kind: "section", from: i });
  };
  const sectionDragOver = (e: React.DragEvent, i: number) => {
    if (drag?.kind !== "section") return;
    e.preventDefault();
    const r = e.currentTarget.getBoundingClientRect();
    setDropGap(e.clientY > r.top + r.height / 2 ? i + 1 : i);
  };
  const sectionDrop = (e: React.DragEvent) => {
    if (drag?.kind !== "section" || dropGap == null) { endDrag(); return; }
    e.preventDefault();
    const from = drag.from;
    const to = dropGap > from ? dropGap - 1 : dropGap;
    endDrag();
    doReorderSection(from, to);
  };

  // ── block drag (WITHIN a section only) ────────────────────────────────────────
  const startBlockDrag = (e: React.DragEvent, si: number, bi: number) => {
    if (!pointerOnHandle.current) { e.preventDefault(); return; }
    pointerOnHandle.current = false;
    e.dataTransfer.effectAllowed = "move";
    try { e.dataTransfer.setData("text/plain", `b${si}:${bi}`); } catch { /* Safari */ }
    setDrag({ kind: "block", section: si, from: bi });
  };
  const blockDragOver = (e: React.DragEvent, si: number, bi: number) => {
    if (drag?.kind !== "block" || drag.section !== si) return; // reject cross-section + section drags → snap-back
    e.preventDefault();
    const r = e.currentTarget.getBoundingClientRect();
    setBlockDrop({ section: si, gap: e.clientY > r.top + r.height / 2 ? bi + 1 : bi });
  };
  const onBlockDrop = (e: React.DragEvent, si: number) => {
    if (drag?.kind !== "block" || drag.section !== si || !blockDrop || blockDrop.section !== si) { endDrag(); return; }
    e.preventDefault();
    const from = drag.from;
    const to = blockDrop.gap > from ? blockDrop.gap - 1 : blockDrop.gap;
    endDrag();
    if (to !== from) { onReorderBlock(si, from, to); announce(`Moved block to position ${to + 1}`); }
  };

  // ── keyboard ──────────────────────────────────────────────────────────────────
  const sectionKey = (e: React.KeyboardEvent, i: number) => {
    if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onSelectSection(i); return; }
    if (e.altKey && e.key === "ArrowUp") { e.preventDefault(); doReorderSection(i, i - 1); return; }
    if (e.altKey && e.key === "ArrowDown") { e.preventDefault(); doReorderSection(i, i + 1); return; }
  };
  const blockKey = (e: React.KeyboardEvent, si: number, bi: number, n: number) => {
    if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onSelectBlock(si, bi); return; }
    if (e.altKey && e.key === "ArrowUp" && bi > 0) { e.preventDefault(); onReorderBlock(si, bi, bi - 1); announce(`Moved block to position ${bi}`); return; }
    if (e.altKey && e.key === "ArrowDown" && bi < n - 1) { e.preventDefault(); onReorderBlock(si, bi, bi + 1); announce(`Moved block to position ${bi + 2}`); return; }
  };

  const tapSize = coarse ? { minWidth: 44, minHeight: 44 } : undefined;

  // ── empty state ─────────────────────────────────────────────────────────────
  if (sections.length === 0) {
    return (
      <div ref={rootRef}>
        <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Sections</p>
        <div className="rounded-xl p-5 text-center" style={{ border: "1px dashed var(--border)", backgroundColor: "var(--bg-card-alt)" }}>
          <p className="text-sm font-semibold" style={{ color: "var(--text-secondary)" }}>No sections yet</p>
          <p className="mt-1 text-xs leading-relaxed" style={{ color: "var(--text-muted)" }}>Add your first section to start building this page.</p>
          <button onClick={onAddSection} className="mt-3 w-full rounded-lg px-3 py-2.5 text-sm font-semibold text-white" style={{ backgroundColor: "var(--brand)" }}>+ Add section</button>
        </div>
        <div aria-live="polite" className="sr-only">{live}</div>
      </div>
    );
  }

  return (
    <div ref={rootRef} onPointerDownCapture={() => { pointerOnHandle.current = false; }} className={drag ? "select-none" : undefined}>
      <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Sections</p>

      <div>
        {sections.map((s, i) => {
          const def = defOf(s);
          const label = def?.label ?? s.type;
          const hidden = s.visible === false;
          const isSel = selected === i;
          const withBlocks = hasBlocks(def);
          const isOpen = expanded.has(i);
          const children = isOpen ? blockChildren(s, def) : [];
          const dragging = drag?.kind === "section" && drag.from === i;

          return (
            <div key={i}>
              {/* drop line above this row */}
              {drag?.kind === "section" && dropGap === i && <div className="mx-1 my-0.5 h-0.5 rounded-full" style={{ backgroundColor: "var(--brand)" }} />}

              <div
                data-sec={i}
                draggable
                onDragStart={(e) => startSectionDrag(e, i)}
                onDragEnd={endDrag}
                onDragOver={(e) => sectionDragOver(e, i)}
                onDrop={sectionDrop}
                tabIndex={0}
                role="button"
                aria-label={`${label} section${hidden ? ", hidden" : ""}`}
                aria-selected={isSel}
                onKeyDown={(e) => sectionKey(e, i)}
                onClick={() => onSelectSection(i)}
                className="group flex items-center gap-1.5 rounded-lg pr-1.5 text-sm transition-colors"
                style={{
                  minHeight: coarse ? 44 : 36,
                  cursor: "pointer",
                  backgroundColor: isSel && selectedBlock == null ? "var(--brand-soft)" : "transparent",
                  boxShadow: isSel ? "inset 2px 0 0 0 var(--brand)" : undefined,
                  opacity: dragging ? 0.4 : 1,
                }}
                onMouseEnter={(e) => { if (!isSel) (e.currentTarget as HTMLElement).style.backgroundColor = "var(--bg-hover)"; }}
                onMouseLeave={(e) => { if (!(isSel && selectedBlock == null)) (e.currentTarget as HTMLElement).style.backgroundColor = "transparent"; }}
              >
                {/* grip (drag starts ONLY here) */}
                <span
                  onPointerDown={() => { pointerOnHandle.current = true; }}
                  onClick={(e) => e.stopPropagation()}
                  className="grid shrink-0 cursor-grab place-items-center rounded"
                  style={{ width: coarse ? 32 : 22, height: coarse ? 44 : 32, color: "var(--text-muted)", touchAction: "none" }}
                  aria-hidden
                  title="Drag to reorder"
                >
                  <GripIcon />
                </span>

                {/* caret (only for block-bearing types) else spacer */}
                {withBlocks ? (
                  <button onClick={(e) => { e.stopPropagation(); toggleExpand(i); }} className="grid h-6 w-4 shrink-0 place-items-center" style={{ color: "var(--text-muted)" }} aria-label={isOpen ? "Collapse" : "Expand"} aria-expanded={isOpen}>
                    <ChevronIcon open={isOpen} />
                  </button>
                ) : (
                  <span className="w-4 shrink-0" />
                )}

                {/* label */}
                <span className="min-w-0 flex-1 truncate" style={{ color: hidden ? "var(--text-muted)" : isSel && selectedBlock == null ? "var(--brand)" : "var(--text-secondary)" }}>
                  {label}
                  {hidden && <span style={{ color: "var(--text-muted)" }}> · hidden</span>}
                </span>

                {/* trailing controls */}
                {confirmDel === i ? (
                  <span className="flex shrink-0 items-center gap-1" onClick={(e) => e.stopPropagation()}>
                    <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>Delete?</span>
                    <button onClick={() => doDeleteSection(i)} className="rounded px-1.5 py-0.5 text-[11px] font-semibold text-red-400" style={tapSize}>Yes</button>
                    <button onClick={() => setConfirmDel(null)} className="rounded px-1.5 py-0.5 text-[11px] font-medium" style={{ color: "var(--text-muted)", ...tapSize }}>No</button>
                  </span>
                ) : coarse ? (
                  <span className="relative shrink-0" onClick={(e) => e.stopPropagation()}>
                    <button onClick={() => setMenuFor(menuFor === i ? null : i)} className="grid place-items-center rounded" style={{ color: "var(--text-muted)", ...tapSize }} aria-label="More actions" aria-haspopup="menu">
                      <DotsIcon />
                    </button>
                    {menuFor === i && (
                      <>
                        <div className="fixed inset-0 z-30" onClick={() => setMenuFor(null)} />
                        <div role="menu" className="absolute right-0 z-40 mt-1 w-40 overflow-hidden rounded-lg py-1 shadow-xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
                          <MenuItem disabled={i === 0} onClick={() => { setMenuFor(null); doReorderSection(i, i - 1); }}>Move up</MenuItem>
                          <MenuItem disabled={i === sections.length - 1} onClick={() => { setMenuFor(null); doReorderSection(i, i + 1); }}>Move down</MenuItem>
                          <MenuItem onClick={() => { setMenuFor(null); onToggleVisible(i); }}>{hidden ? "Show section" : "Hide section"}</MenuItem>
                          <MenuItem danger onClick={() => { setMenuFor(null); doDeleteSection(i); }}>Delete</MenuItem>
                        </div>
                      </>
                    )}
                  </span>
                ) : (
                  <span className="flex shrink-0 items-center gap-0.5" onClick={(e) => e.stopPropagation()}>
                    <button
                      onClick={() => onToggleVisible(i)}
                      className={`grid h-7 w-7 place-items-center rounded transition-opacity ${hidden ? "opacity-100" : "opacity-0 group-hover:opacity-100 focus-visible:opacity-100"}`}
                      style={{ color: "var(--text-muted)" }}
                      aria-label={hidden ? "Show section" : "Hide section"}
                      title={hidden ? "Show" : "Hide"}
                    >
                      <EyeIcon off={hidden} />
                    </button>
                    <button
                      onClick={() => setConfirmDel(i)}
                      className="grid h-7 w-7 place-items-center rounded opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
                      style={{ color: "var(--text-muted)" }}
                      aria-label="Delete section"
                      title="Delete"
                    >
                      <TrashIcon />
                    </button>
                  </span>
                )}
              </div>

              {/* block children */}
              {isOpen && (
                <div>
                  {children.map((c, bi) => {
                    const bSel = isSel && selectedBlock === bi;
                    const bDragging = drag?.kind === "block" && drag.section === i && drag.from === bi;
                    return (
                      <div key={bi}>
                        {drag?.kind === "block" && drag.section === i && blockDrop?.section === i && blockDrop.gap === bi && (
                          <div className="my-0.5 ml-8 mr-1 h-0.5 rounded-full" style={{ backgroundColor: "var(--brand)" }} />
                        )}
                        <div
                          draggable
                          onDragStart={(e) => startBlockDrag(e, i, bi)}
                          onDragEnd={endDrag}
                          onDragOver={(e) => blockDragOver(e, i, bi)}
                          onDrop={(e) => onBlockDrop(e, i)}
                          tabIndex={0}
                          role="button"
                          aria-label={c.label}
                          aria-selected={bSel}
                          onKeyDown={(e) => blockKey(e, i, bi, children.length)}
                          onClick={() => onSelectBlock(i, bi)}
                          className="group/b flex items-center gap-1.5 rounded-lg pr-1.5 text-[13px] transition-colors"
                          style={{
                            minHeight: coarse ? 44 : 32,
                            marginLeft: 20,
                            cursor: "pointer",
                            backgroundColor: bSel ? "var(--brand-soft)" : "transparent",
                            color: bSel ? "var(--brand)" : "var(--text-muted)",
                            opacity: bDragging ? 0.4 : 1,
                          }}
                          onMouseEnter={(e) => { if (!bSel) (e.currentTarget as HTMLElement).style.backgroundColor = "var(--bg-hover)"; }}
                          onMouseLeave={(e) => { if (!bSel) (e.currentTarget as HTMLElement).style.backgroundColor = "transparent"; }}
                        >
                          <span
                            onPointerDown={() => { pointerOnHandle.current = true; }}
                            onClick={(e) => e.stopPropagation()}
                            className="grid shrink-0 cursor-grab place-items-center"
                            style={{ width: coarse ? 30 : 18, height: coarse ? 44 : 28, color: "var(--text-muted)", touchAction: "none" }}
                            aria-hidden
                            title="Drag to reorder"
                          >
                            <GripIcon />
                          </span>
                          <span className="min-w-0 flex-1 truncate">{c.label}</span>
                        </div>
                      </div>
                    );
                  })}
                  {/* trailing block drop line */}
                  {drag?.kind === "block" && drag.section === i && blockDrop?.section === i && blockDrop.gap === children.length && (
                    <div className="my-0.5 ml-8 mr-1 h-0.5 rounded-full" style={{ backgroundColor: "var(--brand)" }} />
                  )}
                  <AddBlockRow
                    section={s}
                    def={def}
                    open={addBlockFor === i}
                    onOpen={(v) => setAddBlockFor(v ? i : null)}
                    onAdd={(t) => { setAddBlockFor(null); onAddBlock(i, t); }}
                    tapSize={tapSize}
                  />
                </div>
              )}
            </div>
          );
        })}
        {/* trailing section drop line */}
        {drag?.kind === "section" && dropGap === sections.length && <div className="mx-1 my-0.5 h-0.5 rounded-full" style={{ backgroundColor: "var(--brand)" }} />}
      </div>

      <button
        onClick={onAddSection}
        className="mt-2 flex w-full items-center justify-center gap-1.5 rounded-lg px-3 text-sm font-semibold transition-colors"
        style={{ minHeight: coarse ? 44 : 38, border: "1px dashed var(--border)", color: "var(--brand)" }}
        onMouseEnter={(e) => (e.currentTarget.style.backgroundColor = "var(--bg-hover)")}
        onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = "transparent")}
      >
        + Add section
      </button>

      <div aria-live="polite" className="sr-only">{live}</div>
    </div>
  );
}

function MenuItem({ children, onClick, disabled, danger }: { children: React.ReactNode; onClick: () => void; disabled?: boolean; danger?: boolean }) {
  return (
    <button
      role="menuitem"
      onClick={onClick}
      disabled={disabled}
      className="block w-full px-3 py-2.5 text-left text-sm transition-colors disabled:opacity-30"
      style={{ color: danger ? "#f87171" : "var(--text-secondary)", minHeight: 44 }}
      onMouseEnter={(e) => { if (!disabled) e.currentTarget.style.backgroundColor = "var(--bg-hover)"; }}
      onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = "transparent")}
    >
      {children}
    </button>
  );
}

// AddBlockRow — a single "+ Add {label}" for one-type sections, or a "+ Add block"
// chooser popover for multi-type sections (only price-list: category | row). Respects
// each block type's max (disabled at the cap).
function AddBlockRow({
  section,
  def,
  open,
  onOpen,
  onAdd,
  tapSize,
}: {
  section: WebsiteSection;
  def?: WebsiteSectionDef;
  open: boolean;
  onOpen: (v: boolean) => void;
  onAdd: (blockType: string) => void;
  tapSize?: { minWidth: number; minHeight: number };
}) {
  const types = addableBlocks(section, def);
  if (types.length === 0) return null;

  if (types.length === 1) {
    const t = types[0];
    return (
      <button
        onClick={() => !t.full && onAdd(t.type)}
        disabled={t.full}
        className="ml-5 mt-0.5 flex items-center gap-1 rounded-lg px-2 text-xs font-medium transition-colors disabled:opacity-40"
        style={{ minHeight: tapSize?.minHeight ?? 30, color: "var(--brand)" }}
      >
        + Add {t.label.toLowerCase()}{t.full ? " (max)" : ""}
      </button>
    );
  }

  return (
    <div className="relative ml-5 mt-0.5">
      <button
        onClick={() => onOpen(!open)}
        className="flex items-center gap-1 rounded-lg px-2 text-xs font-medium transition-colors"
        style={{ minHeight: tapSize?.minHeight ?? 30, color: "var(--brand)" }}
        aria-haspopup="menu"
        aria-expanded={open}
      >
        + Add block
      </button>
      {open && (
        <>
          <div className="fixed inset-0 z-30" onClick={() => onOpen(false)} />
          <div role="menu" className="absolute left-0 z-40 mt-1 w-44 overflow-hidden rounded-lg py-1 shadow-xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
            {types.map((t) => (
              <button
                key={t.type}
                role="menuitem"
                onClick={() => !t.full && onAdd(t.type)}
                disabled={t.full}
                className="flex w-full items-center justify-between px-3 py-2.5 text-left text-sm transition-colors disabled:opacity-30"
                style={{ color: "var(--text-secondary)", minHeight: 44 }}
                onMouseEnter={(e) => { if (!t.full) e.currentTarget.style.backgroundColor = "var(--bg-hover)"; }}
                onMouseLeave={(e) => (e.currentTarget.style.backgroundColor = "transparent")}
              >
                {t.label}
                {t.full && <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>max</span>}
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}
