"use client";

import { useEffect, useRef } from "react";
import { type WebsiteBlock, type WebsiteBlockDef, type WebsiteSection, type WebsiteSectionDef, type WebsiteSectionItem } from "@/lib/api";
import { SettingControl, Switch, FieldShell, readSectionSetting, writeSectionSetting, type ControlCtx } from "@/components/website/editor/controls";

// Text-like setting kinds coalesce into ONE undo step per typing burst (WEBSITE_V4_S5
// Part 3): a change to one of these emits update() with a `sec:{i}:{settingId}` key.
const TEXT_LIKE = new Set(["text", "textarea", "richtext"]);

// The one-shot "jump-to" pulse for a block card focused from the section tree. Scoped
// component-injected CSS (the editor never touches globals.css); --brand/--brand-glow
// are the CRM tokens.
const PULSE_CSS =
  "@keyframes ssPulseRing{0%{box-shadow:0 0 0 2px var(--brand),0 0 0 6px var(--brand-glow)}100%{box-shadow:0 0 0 2px transparent,0 0 0 6px transparent}}" +
  ".ss-pulse-ring{animation:ssPulseRing 900ms ease-out;border-radius:8px}";

// SectionPanel renders ONE section's editor entirely FROM the registry definition
// (WEBSITE_V4 §A1): the panel header (registry Label + Visible toggle), a control per
// registry setting, the repeatable blocks, and a ghost-red delete.
//
// STORAGE SHAPE is registry-driven (see controls.tsx settingBinding): a LEGACY section
// binds its core settings to flat Section fields + its rows to Section.items; a NEW-TYPE
// (S4) section binds every setting to Section.settings + its rows to Section.blocks
// ([{type, settings}]). That's exactly what the storefront renderers read, so a
// price-list / hours / offer added in the editor renders its content (never empty).

export default function SectionPanel({
  def,
  section,
  ctx,
  onChange,
  onDelete,
  focusBlock,
  focusNonce,
}: {
  def: WebsiteSectionDef;
  section: WebsiteSection;
  ctx: ControlCtx;
  onChange: (patch: Partial<WebsiteSection>, coalesceKey?: string) => void;
  onDelete: () => void;
  focusBlock?: number; // block index to scroll to + pulse (a tree block-row click)
  focusNonce?: number; // bump to re-trigger the pulse even when focusBlock is unchanged
}) {
  const panelRef = useRef<HTMLDivElement>(null);

  // Jump-to a block card: scroll it into view + play a one-shot pulse ring. The reflow
  // read restarts the animation so repeated clicks on the same block re-pulse.
  useEffect(() => {
    if (focusBlock == null) return;
    const el = panelRef.current?.querySelector<HTMLElement>(`[data-block-index="${focusBlock}"]`);
    if (!el) return;
    el.scrollIntoView({ block: "nearest", behavior: "smooth" });
    el.classList.remove("ss-pulse-ring");
    void el.offsetWidth;
    el.classList.add("ss-pulse-ring");
    const t = setTimeout(() => el.classList.remove("ss-pulse-ring"), 950);
    return () => clearTimeout(t);
  }, [focusBlock, focusNonce]);

  // Appearance grouping (WEBSITE_SECTION_OPTIONS_SPEC §6): pure-visual display options
  // (appearance:true) render LAST under an "Appearance" micro-header so a rich panel
  // (services hits ~8 controls) doesn't read as a flat wall. Grouping keys off the FLAG,
  // not ordering. The color_scheme picker is appearance too — it joins the group only for
  // sections that HAVE appearance options, so every other panel is byte-identical (its
  // settings render in place, no header). No appearance settings ⇒ no grouping at all.
  const hasAppearance = def.settings.some((st) => st.appearance === true);
  const isAppearance = (st: (typeof def.settings)[number]) => st.appearance === true || (hasAppearance && st.id === "color_scheme");
  const contentSettings = def.settings.filter((st) => !isAppearance(st));
  const appearanceSettings = def.settings.filter(isAppearance);

  const control = (st: (typeof def.settings)[number]) => (
    <SettingControl
      key={st.id}
      setting={st}
      value={readSectionSetting(section, def, st.id)}
      onChange={(v) => onChange(writeSectionSetting(section, def, st.id, v), TEXT_LIKE.has(st.kind) ? st.id : undefined)}
      ctx={ctx}
    />
  );

  return (
    <div ref={panelRef} className="space-y-4">
      <style>{PULSE_CSS}</style>
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>{def.label}</h3>
        <label className="flex items-center gap-2 text-xs" style={{ color: "var(--text-muted)" }}>
          Visible
          <Switch checked={section.visible !== false} onChange={(v) => onChange({ visible: v })} label="Section visible" />
        </label>
      </div>

      {contentSettings.map(control)}

      {(def.blocks ?? []).length > 0 && (
        def.legacy ? (
          // Legacy blocks (testimonials `item`) ride the flat SectionItem[].
          (def.blocks ?? []).map((block) => (
            <ItemBlockList key={block.type} block={block} items={section.items ?? []} ctx={ctx} onChange={(items) => onChange({ items })} />
          ))
        ) : (
          // New-type (S4) blocks ride the canonical Section.blocks ([{type, settings}]).
          <CanonicalBlockList defBlocks={def.blocks ?? []} blocks={section.blocks ?? []} ctx={ctx} onChange={(blocks) => onChange({ blocks })} />
        )
      )}

      {appearanceSettings.length > 0 && (
        <div className="space-y-4 border-t pt-4" style={{ borderColor: "var(--border)" }}>
          <span className="block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Appearance</span>
          {appearanceSettings.map(control)}
        </div>
      )}

      <button onClick={onDelete} className="mt-2 text-xs font-medium text-red-400 transition-opacity hover:opacity-80">Delete this section</button>
    </div>
  );
}

// blockHeader — a compact preview of a block's identity (its first non-empty text
// value) so a long list of rows/badges stays scannable.
function blockPreview(bd: WebsiteBlockDef, values: Record<string, unknown>): string {
  for (const s of bd.settings) {
    const v = values[s.id];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return "";
}

// ── legacy testimonials: flat SectionItem[] (title/body/author) ──────────────────
function ItemBlockList({
  block,
  items,
  ctx,
  onChange,
}: {
  block: WebsiteBlockDef;
  items: WebsiteSectionItem[];
  ctx: ControlCtx;
  onChange: (items: WebsiteSectionItem[]) => void;
}) {
  const setItem = (i: number, patch: Partial<WebsiteSectionItem>) =>
    onChange(items.map((it, idx) => (idx === i ? { ...it, ...patch } : it)));
  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= items.length) return;
    const next = [...items];
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  };
  const remove = (i: number) => onChange(items.filter((_, idx) => idx !== i));
  const add = () => { if (block.max <= 0 || items.length < block.max) onChange([...items, {}]); };
  const full = block.max > 0 && items.length >= block.max;

  return (
    <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{block.label}s</span>
        <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>{items.length}{block.max ? `/${block.max}` : ""}</span>
      </div>
      {items.map((it, i) => {
        const values = it as unknown as Record<string, unknown>;
        return (
          <div key={i} data-block-index={i} className="space-y-3 rounded-lg p-3" style={{ border: "1px solid var(--border)" }}>
            <BlockHead label={`${block.label} ${i + 1}`} i={i} n={items.length} onMove={move} onRemove={() => remove(i)} />
            {block.settings.map((st) => (
              <SettingControl key={st.id} setting={st} value={values[st.id]} onChange={(v) => setItem(i, { [st.id]: v } as Partial<WebsiteSectionItem>)} ctx={ctx} />
            ))}
          </div>
        );
      })}
      {items.length === 0 && <FieldShell help={`No ${block.label.toLowerCase()}s yet.`}><span /></FieldShell>}
      <button onClick={add} disabled={full} className="text-xs font-medium disabled:opacity-40" style={{ color: "var(--brand)" }}>+ Add {block.label.toLowerCase()}</button>
    </div>
  );
}

// ── new-type (S4): canonical Section.blocks ([{type, settings}]), multi-type ──────
function CanonicalBlockList({
  defBlocks,
  blocks,
  ctx,
  onChange,
}: {
  defBlocks: WebsiteBlockDef[];
  blocks: WebsiteBlock[];
  ctx: ControlCtx;
  onChange: (blocks: WebsiteBlock[]) => void;
}) {
  const defByType = (t: string) => defBlocks.find((d) => d.type === t);
  const counts = blocks.reduce<Record<string, number>>((m, b) => { m[b.type] = (m[b.type] ?? 0) + 1; return m; }, {});

  const setBlock = (i: number, id: string, value: unknown) =>
    onChange(blocks.map((b, idx) => (idx === i ? { ...b, settings: { ...(b.settings ?? {}), [id]: value } } : b)));
  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= blocks.length) return;
    const next = [...blocks];
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  };
  const remove = (i: number) => onChange(blocks.filter((_, idx) => idx !== i));
  const add = (bd: WebsiteBlockDef) => {
    if (bd.max > 0 && (counts[bd.type] ?? 0) >= bd.max) return;
    // Seed defaults so a new block isn't dropped by the validator (e.g. a price row
    // still needs a name, but a checkbox/select gets its registry default).
    const seed: Record<string, unknown> = {};
    for (const s of bd.settings) if (s.default !== undefined) seed[s.id] = s.default;
    onChange([...blocks, { type: bd.type, settings: seed }]);
  };

  return (
    <div className="space-y-3 border-t pt-4" style={{ borderColor: "var(--border)" }}>
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>Content</span>
        <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>{blocks.length} block{blocks.length === 1 ? "" : "s"}</span>
      </div>

      {blocks.length === 0 && <FieldShell help="No content yet — add a block below."><span /></FieldShell>}

      {blocks.map((b, i) => {
        const bd = defByType(b.type);
        const values = (b.settings ?? {}) as Record<string, unknown>;
        if (!bd) return null; // unknown block type (backend would drop it) — hide
        const preview = blockPreview(bd, values);
        return (
          <div key={i} data-block-index={i} className="space-y-3 rounded-lg p-3" style={{ border: "1px solid var(--border)" }}>
            <BlockHead label={preview ? `${bd.label} · ${preview}` : bd.label} i={i} n={blocks.length} onMove={move} onRemove={() => remove(i)} />
            {bd.settings.map((st) => (
              <SettingControl key={st.id} setting={st} value={values[st.id]} onChange={(v) => setBlock(i, st.id, v)} ctx={ctx} />
            ))}
          </div>
        );
      })}

      <div className="flex flex-wrap gap-1.5 pt-1">
        {defBlocks.map((bd) => {
          const full = bd.max > 0 && (counts[bd.type] ?? 0) >= bd.max;
          return (
            <button key={bd.type} onClick={() => add(bd)} disabled={full} className="rounded-md px-2 py-1 text-xs font-medium disabled:opacity-40" style={{ border: "1px solid var(--border)", color: "var(--brand)" }}>
              + {bd.label}{bd.max ? ` (${counts[bd.type] ?? 0}/${bd.max})` : ""}
            </button>
          );
        })}
      </div>
    </div>
  );
}

// BlockHead — the shared block row header (title + reorder/remove controls).
function BlockHead({ label, i, n, onMove, onRemove }: { label: string; i: number; n: number; onMove: (i: number, dir: -1 | 1) => void; onRemove: () => void }) {
  return (
    <div className="flex items-center justify-between gap-2">
      <span className="min-w-0 truncate text-[11px] font-semibold" style={{ color: "var(--text-muted)" }}>{label}</span>
      <div className="flex shrink-0 items-center gap-1">
        <button onClick={() => onMove(i, -1)} disabled={i === 0} className="px-1 text-xs disabled:opacity-30" style={{ color: "var(--text-muted)" }} aria-label="Move up">↑</button>
        <button onClick={() => onMove(i, 1)} disabled={i === n - 1} className="px-1 text-xs disabled:opacity-30" style={{ color: "var(--text-muted)" }} aria-label="Move down">↓</button>
        <button onClick={onRemove} className="px-1 text-sm text-red-400" aria-label="Remove">✕</button>
      </div>
    </div>
  );
}
