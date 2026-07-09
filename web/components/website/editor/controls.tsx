"use client";

import { useMemo, useState } from "react";
import { type Product, type WebsiteRegistry, type WebsiteScheme, type WebsiteSection, type WebsiteSectionDef, type WebsiteSetting, type WebsiteSettingKind } from "@/lib/api";
import ImageUpload from "@/components/website/ImageUpload";

// HANDLED_KINDS is the Go↔TS contract, enforced by the compiler: it is a
// Record over EVERY WebsiteSettingKind, so a kind added to the union (mirroring
// internal/website settingKinds) without a control here fails `npm run build`.
// SettingControl's switch has the matching per-kind cases (+ assertNever).
export const HANDLED_KINDS: Record<WebsiteSettingKind, true> = {
  text: true, textarea: true, richtext: true, image: true, color_scheme: true,
  range: true, select: true, checkbox: true, product_list: true, url: true,
  date: true, embed_url: true,
};

// ── section-data binding (legacy flat fields vs the S4 canonical settings/blocks) ──
// The STORAGE SHAPE differs by section type, matching what the renderers read:
//   • LEGACY sections (def.legacy) keep their core copy in FLAT Section fields
//     (heading/subheading/body/cta/image/product_ids) + repeating rows in Section.items;
//     any EXTRA setting (the hero's layout/overlay/content_align) rides Section.settings.
//   • NEW-TYPE sections (S4) put EVERY setting in Section.settings and every repeating
//     row in Section.blocks ([{type, settings}]).
//   • color_scheme is ALWAYS the flat Section.color_scheme (both shapes).
// This mirrors internal/website normalizeSection (flat trims + normalizeSettingsMap over
// the same registry def), so the editor writes exactly what the renderer + validator read.
export const LEGACY_FLAT_FIELDS = new Set(["heading", "subheading", "body", "cta", "image", "product_ids"]);

// settingBinding returns where a setting's value lives for a given section def.
export function settingBinding(def: WebsiteSectionDef, id: string): "color_scheme" | "flat" | "settings" {
  if (id === "color_scheme") return "color_scheme";
  if (def.legacy && LEGACY_FLAT_FIELDS.has(id)) return "flat";
  return "settings";
}

// readSectionSetting reads a setting's current value from the right place on a section.
export function readSectionSetting(section: WebsiteSection, def: WebsiteSectionDef, id: string): unknown {
  switch (settingBinding(def, id)) {
    case "color_scheme": return section.color_scheme ?? "";
    case "flat": return (section as unknown as Record<string, unknown>)[id];
    case "settings": return (section.settings ?? {})[id];
  }
}

// writeSectionSetting returns the section patch that stores a setting's new value in the
// right place (a flat field, the settings map, or the flat color_scheme).
export function writeSectionSetting(section: WebsiteSection, def: WebsiteSectionDef, id: string, value: unknown): Partial<WebsiteSection> {
  switch (settingBinding(def, id)) {
    case "color_scheme": return { color_scheme: value as string };
    case "flat": return { [id]: value } as Partial<WebsiteSection>;
    case "settings": return { settings: { ...(section.settings ?? {}), [id]: value } };
  }
}

// seedSectionSettings splits a preset's settings map into the flat fields + the
// settings map a section of this def should carry (used by the editor's addSection).
export function seedSectionSettings(def: WebsiteSectionDef, presetSettings: Record<string, unknown> = {}): { flat: Record<string, unknown>; settings: Record<string, unknown>; colorScheme?: string } {
  const flat: Record<string, unknown> = {};
  const settings: Record<string, unknown> = {};
  let colorScheme: string | undefined;
  for (const [k, v] of Object.entries(presetSettings)) {
    const where = settingBinding(def, k);
    if (where === "color_scheme") colorScheme = v as string;
    else if (where === "flat") flat[k] = v;
    else settings[k] = v;
  }
  return { flat, settings, colorScheme };
}

// assertRegistryContract is the runtime half of the Go↔TS contract guard (dev only):
// every setting kind the server serves has a TS control, the theme block carries its
// controls, and every section preset renders something (settings or blocks). Logged,
// never thrown, so a server that adds a kind is loud in dev but never breaks the app.
export function assertRegistryContract(reg: WebsiteRegistry): string[] {
  const problems: string[] = [];
  for (const k of reg.setting_kinds) {
    if (!(k in HANDLED_KINDS)) problems.push(`setting kind "${k}" has no TS control`);
  }
  for (const def of reg.sections) {
    for (const st of def.settings) {
      if (!(st.kind in HANDLED_KINDS)) problems.push(`${def.type}.${st.id}: unknown kind "${st.kind}"`);
    }
    if ((def.presets ?? []).length === 0) problems.push(`section "${def.type}" has no preset`);
    for (const p of def.presets ?? []) {
      const has = (p.settings && Object.keys(p.settings).length > 0) || (p.blocks && p.blocks.length > 0);
      if (!has) problems.push(`preset "${def.type}/${p.id}" seeds nothing (would render empty)`);
    }
  }
  const th = reg.theme;
  if (!th || !th.scheme_roles?.length) problems.push("theme block: missing scheme_roles");
  if (!th || !th.tokens?.length) problems.push("theme block: missing token controls");
  if (process.env.NODE_ENV !== "production" && problems.length) {
    // eslint-disable-next-line no-console
    console.warn("[website registry contract]", problems);
  }
  return problems;
}

// controls.tsx — the per-kind settings controls the editor renders FROM the section
// registry (WEBSITE_V4 §A1). ONE control per SettingKind; SettingControl dispatches
// on setting.kind with an exhaustive switch (assertNever) — the compile-time Go↔TS
// contract guard: add a kind to the union without a control and `npm run build`
// fails. Reuses the CRM tokens + the shared ImageUpload primitive (R3).

export const fieldClass = "w-full rounded-lg px-3 py-2 text-sm focus:outline-none";
export const fieldStyle = { backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" } as const;

// ControlCtx carries the shared data a control may need (the catalogue for
// product_list, the site's schemes for color_scheme) + editor callbacks.
export interface ControlCtx {
  products: Product[];
  schemes: WebsiteScheme[];
  onManageSchemes?: () => void; // jump to Theme ▸ Colours
}

// FieldShell is the control anatomy: label → control → help / error (error replaces help).
export function FieldShell({
  label,
  help,
  error,
  children,
  right,
}: {
  label?: string;
  help?: string;
  error?: string;
  children: React.ReactNode;
  right?: React.ReactNode;
}) {
  return (
    <div>
      {(label || right) && (
        <div className="mb-1.5 flex items-center justify-between gap-2">
          {label && <label className="block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>}
          {right}
        </div>
      )}
      {children}
      {error ? (
        <p className="mt-1 text-[11px]" style={{ color: "#f87171" }}>{error}</p>
      ) : help ? (
        <p className="mt-1 text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>{help}</p>
      ) : null}
    </div>
  );
}

// Switch is a 36×20 toggle pill (reused for checkbox settings + section visibility).
export function Switch({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label?: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors"
      style={{ backgroundColor: checked ? "var(--brand)" : "var(--border)" }}
    >
      <span
        className="inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform"
        style={{ transform: checked ? "translateX(18px)" : "translateX(3px)" }}
      />
    </button>
  );
}

// CharCounter — {n}/{max}, amber ≥90%, red over. Returns null when no cap.
function CharCounter({ value, max }: { value: string; max?: number }) {
  if (!max) return null;
  const n = value.length;
  const color = n > max ? "#f87171" : n >= max * 0.9 ? "#f59e0b" : "var(--text-muted)";
  return <span className="text-[11px] tabular-nums" style={{ color }}>{n}/{max}</span>;
}

function TextControl({ st, value, onChange }: { st: WebsiteSetting; value: string; onChange: (v: string) => void }) {
  return (
    <FieldShell label={st.label} help={st.help} right={<CharCounter value={value} max={st.max_len} />}>
      <input className={fieldClass} style={fieldStyle} value={value} maxLength={st.max_len ? st.max_len + 20 : undefined} onChange={(e) => onChange(e.target.value)} />
    </FieldShell>
  );
}

function TextareaControl({ st, value, onChange, rows = 4, note }: { st: WebsiteSetting; value: string; onChange: (v: string) => void; rows?: number; note?: string }) {
  return (
    <FieldShell label={st.label} help={note ?? st.help} right={<CharCounter value={value} max={st.max_len} />}>
      <textarea rows={rows} className={fieldClass} style={fieldStyle} value={value} onChange={(e) => onChange(e.target.value)} />
    </FieldShell>
  );
}

// imageUrlOf unwraps a KindImage value — a bare URL string OR the typed
// {url, focal_x, focal_y} object (the importer/presets write typed values; renderers
// accept both via resolveImageValue) — to the URL the control displays. Editing writes
// a bare string back (focal-point editing is deferred; the renderer accepts both).
function imageUrlOf(v: unknown): string {
  if (v && typeof v === "object") {
    const u = (v as { url?: unknown }).url;
    return typeof u === "string" ? u : "";
  }
  return typeof v === "string" ? v : "";
}

// ImageControl — ImageUpload for the URL + a 16:10 frame showing the crop. Focal-point
// positioning is deferred to S4 (legacy Section.image is a flat URL string; storing a
// focal object needs the typed-value backend path — see the handback note).
function ImageControl({ st, value, onChange }: { st: WebsiteSetting; value: string; onChange: (v: string) => void }) {
  return (
    <FieldShell label={st.label} help={st.help}>
      {value ? (
        <div className="space-y-2">
          <div className="relative overflow-hidden rounded-lg" style={{ border: "1px solid var(--border)", aspectRatio: "16 / 10" }}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={value} alt="" className="h-full w-full object-cover" />
          </div>
          <ImageUpload value={value} onChange={onChange} />
        </div>
      ) : (
        <ImageUpload value={value} onChange={onChange} />
      )}
    </FieldShell>
  );
}

// SchemeSwatch — the bg/button/accent trio dots that identify a scheme.
function SchemeSwatch({ scheme, size = 14 }: { scheme: WebsiteScheme; size?: number }) {
  const dot = (bg: string) => (
    <span className="inline-block rounded-full" style={{ width: size, height: size, backgroundColor: bg, boxShadow: "inset 0 0 0 1px rgba(0,0,0,0.12)" }} />
  );
  return (
    <span className="inline-flex items-center gap-0.5">
      {dot(scheme.background)}
      {dot(scheme.button)}
      {dot(scheme.accent)}
    </span>
  );
}

// ColorSchemeControl — swatch dropdown over the site's schemes (scheme-1 shown as
// "Default"). An UNTOUCHED section stores "" and renders through the legacy literal
// path (byte-identical); "" displays as Default. Picking a scheme stores its id
// (Default → "scheme-1"), engaging the CSS-var render.
function ColorSchemeControl({ st, value, onChange, ctx }: { st: WebsiteSetting; value: string; onChange: (v: string) => void; ctx: ControlCtx }) {
  const [open, setOpen] = useState(false);
  const schemes = ctx.schemes ?? [];
  const opts = schemes.map((s, i) => ({ value: s.id, label: i === 0 ? "Default" : s.label, scheme: s }));
  const current = opts.find((o) => o.value === value) ?? opts[0]; // "" (legacy) → Default
  if (schemes.length === 0) return null;
  return (
    <FieldShell label={st.label} help={st.help}>
      <div className="relative">
        <button
          type="button"
          onClick={() => setOpen((o) => !o)}
          className="flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-sm"
          style={fieldStyle}
        >
          <span className="flex items-center gap-2">
            {current && <SchemeSwatch scheme={current.scheme} />}
            <span style={{ color: "var(--text-primary)" }}>{current?.label}</span>
          </span>
          <span style={{ color: "var(--text-muted)" }}>▾</span>
        </button>
        {open && (
          <>
            <div className="fixed inset-0 z-30" onClick={() => setOpen(false)} />
            <div className="absolute left-0 right-0 z-40 mt-1 overflow-hidden rounded-lg py-1 shadow-xl" style={{ backgroundColor: "var(--bg-card)", border: "1px solid var(--border)" }}>
              {opts.map((o) => (
                <button
                  key={o.value || "default"}
                  type="button"
                  onClick={() => { onChange(o.value); setOpen(false); }}
                  className="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-sm transition-colors hover:bg-[var(--bg-hover)]"
                  style={{ color: "var(--text-secondary)" }}
                >
                  <span className="flex items-center gap-2">
                    <SchemeSwatch scheme={o.scheme} />
                    {o.label}
                  </span>
                  {o.value === current?.value && <span style={{ color: "var(--brand)" }}>✓</span>}
                </button>
              ))}
              {ctx.onManageSchemes && (
                <button
                  type="button"
                  onClick={() => { setOpen(false); ctx.onManageSchemes?.(); }}
                  className="mt-1 block w-full border-t px-3 py-2 text-left text-xs font-medium"
                  style={{ borderColor: "var(--border)", color: "var(--brand)" }}
                >
                  Manage schemes →
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </FieldShell>
  );
}

// RangeControl — styled slider (accent = --brand) + live value/unit + −/+ steppers.
export function RangeControl({ st, value, onChange }: { st: WebsiteSetting; value: number; onChange: (v: number) => void }) {
  const min = st.min ?? 0;
  const max = st.max ?? 100;
  const step = st.step ?? 1;
  const v = Number.isFinite(value) ? value : min;
  const clamp = (n: number) => Math.min(max, Math.max(min, n));
  return (
    <FieldShell label={st.label} help={st.help} right={<span className="text-[11px] tabular-nums" style={{ color: "var(--text-secondary)" }}>{v}{st.unit}</span>}>
      <div className="flex items-center gap-2">
        <button type="button" onClick={() => onChange(clamp(v - step))} className="hidden h-7 w-7 shrink-0 items-center justify-center rounded-md text-sm sm:flex" style={{ ...fieldStyle }} aria-label="Decrease">−</button>
        <input
          type="range"
          min={min}
          max={max}
          step={step}
          value={v}
          onChange={(e) => onChange(Number(e.target.value))}
          className="h-1.5 w-full cursor-pointer appearance-none rounded-full"
          style={{ accentColor: "var(--brand)", backgroundColor: "var(--border)" }}
        />
        <button type="button" onClick={() => onChange(clamp(v + step))} className="hidden h-7 w-7 shrink-0 items-center justify-center rounded-md text-sm sm:flex" style={{ ...fieldStyle }} aria-label="Increase">+</button>
      </div>
    </FieldShell>
  );
}

// SelectControl — segmented pills for ≤3 short options, else a native select.
export function SelectControl({ st, value, onChange }: { st: WebsiteSetting; value: string; onChange: (v: string) => void }) {
  const opts = st.options ?? [];
  const segmented = opts.length > 0 && opts.length <= 3 && opts.every((o) => o.label.length <= 10);
  return (
    <FieldShell label={st.label} help={st.help}>
      {segmented ? (
        <div className="flex gap-1 rounded-lg p-1" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
          {opts.map((o) => {
            const on = o.value === value;
            return (
              <button
                key={o.value}
                type="button"
                onClick={() => onChange(o.value)}
                className="flex-1 rounded-md px-2 py-1.5 text-xs font-medium transition-colors"
                style={on ? { backgroundColor: "var(--brand)", color: "#fff" } : { color: "var(--text-secondary)" }}
              >
                {o.label}
              </button>
            );
          })}
        </div>
      ) : (
        <select className={fieldClass} style={fieldStyle} value={value} onChange={(e) => onChange(e.target.value)}>
          {opts.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      )}
    </FieldShell>
  );
}

// ProductListControl — searchable + reorderable picker bound to the catalogue.
function ProductListControl({ st, value, onChange, ctx }: { st: WebsiteSetting; value: number[]; onChange: (v: number[]) => void; ctx: ControlCtx }) {
  const [pick, setPick] = useState(false);
  const [q, setQ] = useState("");
  const byId = useMemo(() => new Map(ctx.products.map((p) => [p.id, p])), [ctx.products]);
  const selected = value.map((id) => byId.get(id)).filter(Boolean) as Product[];
  const max = st.max_items ?? 0;
  const full = max > 0 && value.length >= max;

  const move = (i: number, dir: -1 | 1) => {
    const j = i + dir;
    if (j < 0 || j >= value.length) return;
    const next = [...value];
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  };
  const remove = (id?: number) => id != null && onChange(value.filter((x) => x !== id));
  const add = (id?: number) => {
    if (id == null || value.includes(id) || full) return;
    onChange([...value, id]);
  };

  const candidates = ctx.products
    .filter((p) => p.id != null && !value.includes(p.id))
    .filter((p) => !q || `${p.name} ${p.category ?? ""}`.toLowerCase().includes(q.toLowerCase()));

  if (ctx.products.length === 0) {
    return (
      <FieldShell label={st.label} help={st.help}>
        <div className="rounded-lg p-3 text-center text-xs" style={{ border: "1px dashed var(--border)", color: "var(--text-muted)" }}>
          No products yet. <a href="/products" className="font-medium" style={{ color: "var(--brand)" }}>Add products →</a>
        </div>
      </FieldShell>
    );
  }

  return (
    <FieldShell label={st.label} help={st.help} right={max ? <span className="text-[11px]" style={{ color: "var(--text-muted)" }}>{value.length}/{max}</span> : undefined}>
      <div className="space-y-1.5">
        {selected.length === 0 && <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>No products chosen — showing all by default.</p>}
        {selected.map((p, i) => (
          <div key={p.id} className="flex items-center gap-2 rounded-lg px-2 py-1.5" style={{ backgroundColor: "var(--bg-app)", border: "1px solid var(--border)" }}>
            <span className="shrink-0 cursor-default select-none text-xs" style={{ color: "var(--text-muted)" }} title="Reorder with the arrows">⠿</span>
            {p.image_url ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={p.image_url} alt="" className="h-7 w-7 shrink-0 rounded object-cover" />
            ) : (
              <span className="grid h-7 w-7 shrink-0 place-items-center rounded text-[9px]" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>—</span>
            )}
            <span className="flex-1 truncate text-sm" style={{ color: "var(--text-secondary)" }}>{p.name}</span>
            <button type="button" onClick={() => move(i, -1)} disabled={i === 0} className="px-1 text-xs disabled:opacity-30" style={{ color: "var(--text-muted)" }} aria-label="Move up">↑</button>
            <button type="button" onClick={() => move(i, 1)} disabled={i === selected.length - 1} className="px-1 text-xs disabled:opacity-30" style={{ color: "var(--text-muted)" }} aria-label="Move down">↓</button>
            <button type="button" onClick={() => remove(p.id)} className="px-1 text-sm text-red-400" aria-label="Remove">✕</button>
          </div>
        ))}

        {!pick ? (
          <button type="button" onClick={() => setPick(true)} disabled={full} className="mt-1 rounded-lg px-2.5 py-1.5 text-xs font-medium disabled:opacity-40" style={{ border: "1px solid var(--border)", color: "var(--brand)" }}>
            {full ? `Max ${max} reached` : "+ Add products"}
          </button>
        ) : (
          <div className="mt-1 rounded-lg p-2" style={{ border: "1px solid var(--border)", backgroundColor: "var(--bg-card)" }}>
            <div className="flex items-center gap-2">
              <input autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search products…" className={fieldClass} style={fieldStyle} />
              <button type="button" onClick={() => { setPick(false); setQ(""); }} className="text-xs" style={{ color: "var(--text-muted)" }}>Done</button>
            </div>
            <div className="mt-2 max-h-52 space-y-1 overflow-y-auto">
              {candidates.length === 0 && <p className="px-1 py-2 text-xs" style={{ color: "var(--text-muted)" }}>No matches.</p>}
              {candidates.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => add(p.id)}
                  disabled={full}
                  className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left transition-colors hover:bg-[var(--bg-hover)] disabled:opacity-40"
                >
                  {p.image_url ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={p.image_url} alt="" className="h-6 w-6 shrink-0 rounded object-cover" />
                  ) : (
                    <span className="grid h-6 w-6 shrink-0 place-items-center rounded text-[9px]" style={{ backgroundColor: "var(--bg-hover)", color: "var(--text-muted)" }}>—</span>
                  )}
                  <span className="flex-1 truncate text-sm" style={{ color: "var(--text-secondary)" }}>{p.name}</span>
                  <span className="text-xs" style={{ color: "var(--brand)" }}>Add</span>
                </button>
              ))}
            </div>
          </div>
        )}
      </div>
    </FieldShell>
  );
}

// DateControl — a native date picker (KindDate). Stores ISO yyyy-mm-dd; empty clears
// it. Used for an offer's end date: a real date is what makes an honest countdown
// possible (a live countdown renders only for a future date — §7).
function DateControl({ st, value, onChange }: { st: WebsiteSetting; value: string; onChange: (v: string) => void }) {
  return (
    <FieldShell label={st.label} help={st.help}>
      <input type="date" className={fieldClass} style={fieldStyle} value={value} onChange={(e) => onChange(e.target.value)} />
    </FieldShell>
  );
}

// EmbedUrlControl — a URL-style input for a KindEmbedURL setting (the hours-location
// Google-Maps iframe). The server host-allow-lists + sanitises the value (Google Maps
// only) before it ever becomes an <iframe src>; the note sets the owner's expectation.
function EmbedUrlControl({ st, value, onChange }: { st: WebsiteSetting; value: string; onChange: (v: string) => void }) {
  const [err, setErr] = useState<string | null>(null);
  return (
    <FieldShell label={st.label} help={err ? undefined : st.help ?? "Google Maps embed link only."} error={err ?? undefined}>
      <input
        className={fieldClass}
        style={fieldStyle}
        value={value}
        inputMode="url"
        placeholder="https://www.google.com/maps/embed?…"
        onChange={(e) => { onChange(e.target.value); if (err) setErr(null); }}
        onBlur={(e) => {
          const v = e.target.value.trim();
          setErr(v && !/^https:\/\//i.test(v) ? "Paste the Google Maps “Embed a map” link (starts with https://)." : null);
        }}
      />
    </FieldShell>
  );
}

function UrlControl({ st, value, onChange }: { st: WebsiteSetting; value: string; onChange: (v: string) => void }) {
  const [err, setErr] = useState<string | null>(null);
  return (
    <FieldShell label={st.label} help={st.help} error={err ?? undefined}>
      <input
        className={fieldClass}
        style={fieldStyle}
        value={value}
        inputMode="url"
        placeholder="https://…"
        onChange={(e) => { onChange(e.target.value); if (err) setErr(null); }}
        onBlur={(e) => {
          const v = e.target.value.trim();
          setErr(v && !/^https?:\/\//i.test(v) ? "Enter a full link starting with https://" : null);
        }}
      />
    </FieldShell>
  );
}

function assertNever(x: never): never {
  throw new Error(`Unhandled setting kind: ${String(x)}`);
}

// SettingControl dispatches on setting.kind — the exhaustive Go↔TS contract. `value`
// is the section's current value for setting.id; onChange emits the new value.
export function SettingControl({
  setting,
  value,
  onChange,
  ctx,
}: {
  setting: WebsiteSetting;
  value: unknown;
  onChange: (v: unknown) => void;
  ctx: ControlCtx;
}) {
  const kind: WebsiteSettingKind = setting.kind;
  switch (kind) {
    case "text":
      return <TextControl st={setting} value={String(value ?? "")} onChange={onChange} />;
    case "textarea":
      return <TextareaControl st={setting} value={String(value ?? "")} onChange={onChange} />;
    case "richtext":
      return <TextareaControl st={setting} value={String(value ?? "")} onChange={onChange} rows={6} note={setting.help ?? "Line breaks are preserved."} />;
    case "image":
      return <ImageControl st={setting} value={imageUrlOf(value)} onChange={onChange} />;
    case "color_scheme":
      return <ColorSchemeControl st={setting} value={String(value ?? "")} onChange={onChange} ctx={ctx} />;
    case "range":
      return <RangeControl st={setting} value={Number(value ?? setting.default ?? setting.min ?? 0)} onChange={onChange} />;
    case "select":
      return <SelectControl st={setting} value={String(value ?? setting.default ?? "")} onChange={onChange} />;
    case "checkbox":
      return (
        <FieldShell help={setting.help}>
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm" style={{ color: "var(--text-secondary)" }}>{setting.label}</span>
            <Switch checked={Boolean(value ?? setting.default)} onChange={onChange} label={setting.label} />
          </div>
        </FieldShell>
      );
    case "product_list":
      return <ProductListControl st={setting} value={Array.isArray(value) ? (value as number[]) : []} onChange={onChange} ctx={ctx} />;
    case "url":
      return <UrlControl st={setting} value={String(value ?? "")} onChange={onChange} />;
    case "date":
      return <DateControl st={setting} value={String(value ?? "")} onChange={onChange} />;
    case "embed_url":
      return <EmbedUrlControl st={setting} value={String(value ?? "")} onChange={onChange} />;
    default:
      return assertNever(kind);
  }
}
