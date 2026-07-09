"use client";

import { useState } from "react";
import {
  type WebsiteConfig,
  type WebsiteLook,
  type WebsiteScheme,
  type WebsiteSection,
  type WebsiteTemplate,
  type WebsiteThemeControls,
  type WebsiteNumberControl,
  type WebsiteSetting,
} from "@/lib/api";
import { contrastRatio, CONTRAST_AA, fontStack } from "@/components/website/scheme";
import { RangeControl, SelectControl, fieldClass, fieldStyle } from "@/components/website/editor/controls";
import { recommendTemplateId, TEMPLATE_VERSION_CURRENT } from "@/components/website/templateStyles";

// ThemePanel is the global "⚙ Theme" gear (WEBSITE_V4 §B3) — Shopify's settings_schema
// vs per-section {% schema %} split. Collapsible groups: Looks (apply a curated look),
// Colours (the 7-role scheme editor with live contrast), Typography, Layout & spacing,
// Shape, Announcement, and Template/Style (now layout-only). All bounds come from the
// registry theme block (single source of truth). Applying a look is opt-in — a legacy
// site that never touches this renders byte-identical.

const SCHEME_KEYS = ["background", "heading", "text", "button", "on_button", "accent", "border"] as const;
type SchemeKey = (typeof SCHEME_KEYS)[number];

// assignSchemesForLook writes color_scheme ids across sections when a look is applied
// (opt-in — a legacy site that never applies one keeps ""): hero/cta → the bold scheme
// (S3), content sections alternate the base (S1) / alternate band (S2). Every section
// gets a real id so the look renders through the CSS-var path exactly.
function assignSchemesForLook(sections: WebsiteSection[], schemes: WebsiteScheme[]): WebsiteSection[] {
  const ids = schemes.map((s) => s.id);
  const base = ids[0] ?? ""; // S1 light base
  const alt = ids[1] ?? base; // S2 alternate band
  const bold = ids[2] ?? ids[1] ?? base; // S3 bold (hero/CTA)
  let band = 0;
  return sections.map((s) => {
    if (s.type === "hero" || s.type === "cta") return { ...s, color_scheme: bold };
    const cs = band % 2 === 0 ? base : alt; // alternate S1 / S2 across content bands
    band++;
    return { ...s, color_scheme: cs };
  });
}

function Group({ id, title, subtitle, open, onToggle, children }: { id: string; title: string; subtitle?: string; open: boolean; onToggle: (id: string) => void; children: React.ReactNode }) {
  return (
    <div className="border-b" style={{ borderColor: "var(--border)" }}>
      <button onClick={() => onToggle(id)} className="flex w-full items-center justify-between gap-2 py-3 text-left">
        <span>
          <span className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>{title}</span>
          {subtitle && <span className="ml-2 text-[11px]" style={{ color: "var(--text-muted)" }}>{subtitle}</span>}
        </span>
        <span className="text-xs transition-transform" style={{ color: "var(--text-muted)", transform: open ? "rotate(180deg)" : "none" }}>▾</span>
      </button>
      {open && <div className="pb-5">{children}</div>}
    </div>
  );
}

// numSetting adapts a registry NumberControl into the shape RangeControl consumes.
function numSetting(nc?: WebsiteNumberControl): WebsiteSetting | null {
  if (!nc) return null;
  return { id: nc.id, label: nc.label, kind: "range", min: nc.min, max: nc.max, step: nc.step, unit: nc.unit };
}

export default function ThemePanel({
  config,
  theme,
  templates,
  onChange,
}: {
  config: WebsiteConfig;
  theme: WebsiteThemeControls;
  templates: WebsiteTemplate[];
  onChange: (c: WebsiteConfig) => void;
}) {
  const [open, setOpen] = useState<Record<string, boolean>>({ looks: true });
  const toggle = (id: string) => setOpen((o) => ({ ...o, [id]: !o[id] }));
  const t = config.theme;
  const schemes = t.schemes ?? [];
  const setTheme = (patch: Partial<WebsiteConfig["theme"]>) => onChange({ ...config, theme: { ...t, ...patch } });
  const tok = (id: string) => theme.tokens.find((x) => x.id === id);

  const applyLook = (look: WebsiteLook) => {
    const nextSchemes = look.schemes.map((s) => ({ ...s }));
    const base = nextSchemes[0];
    onChange({
      ...config,
      theme: {
        ...t,
        look: look.id,
        schemes: nextSchemes,
        heading_font: look.heading_font,
        body_font: look.body_font,
        heading_scale: look.heading_scale,
        body_scale: look.body_scale,
        section_spacing: look.section_spacing,
        content_width: look.content_width,
        corner_radius: look.corner_radius,
        border_width: look.border_width,
        shadow: look.shadow,
        // Keep the header + legacy path cohesive with the look (opt-in; primary/accent
        // are just anchors — a site that never applies a look is untouched).
        primary: base?.button ?? t.primary,
        accent: base?.accent ?? t.accent,
        preset: "",
      },
      sections: assignSchemesForLook(config.sections, nextSchemes),
    });
  };

  return (
    <div>
      <h3 className="mb-1 text-sm font-bold" style={{ color: "var(--text-primary)" }}>Theme</h3>
      <p className="mb-2 text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>The whole store&apos;s look — colours, fonts, and shape. Changes apply everywhere.</p>

      {/* 0 · Refresh my design — the template-refresh opt-in (WEBSITE_TEMPLATE_REFRESH_SPEC
          route B). Shown ONLY while the store is on the OLD design (template_version < 2).
          Refreshing rides the normal edit path (onChange = the editor's history.update): the
          live preview re-renders on the refreshed v2 descriptor as ONE undo step, lands in
          the draft, and only goes live on Publish. It writes template_version and nothing
          else — a store that never clicks stays byte-identical. */}
      <DesignRefresh version={t.template_version ?? 1} onSet={(v) => setTheme({ template_version: v })} />

      {/* 1 · Looks */}
      <Group id="looks" title="Looks" subtitle="one-tap restyle" open={!!open.looks} onToggle={toggle}>
        <p className="mb-3 text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
          Pick a curated look — it sets colours, fonts, and shape at once and keeps all your text &amp; images.
        </p>
        <div className="grid grid-cols-2 gap-2">
          {theme.looks.map((look) => {
            const s1 = look.schemes[0];
            const active = t.look === look.id;
            return (
              <button
                key={look.id}
                onClick={() => applyLook(look)}
                className="overflow-hidden rounded-lg text-left transition-all"
                style={{ border: active ? "2px solid var(--brand)" : "1px solid var(--border)" }}
              >
                <div className="flex h-14 items-center justify-center gap-1" style={{ backgroundColor: s1?.background }}>
                  <span className="text-lg font-bold" style={{ color: s1?.heading, fontFamily: fontStack(look.heading_font) }}>Aa</span>
                  <span className="h-5 w-5 rounded-full" style={{ backgroundColor: s1?.button }} />
                  <span className="h-5 w-5 rounded-full" style={{ backgroundColor: s1?.accent }} />
                </div>
                <div className="flex items-center justify-between px-2 py-1.5">
                  <span className="truncate text-[11px] font-semibold" style={{ color: "var(--text-primary)" }}>{look.name}</span>
                  {active && <span className="text-[9px] font-bold" style={{ color: "var(--brand)" }}>Active</span>}
                </div>
              </button>
            );
          })}
        </div>
      </Group>

      {/* 2 · Colours (scheme editor) */}
      <Group id="colours" title="Colours" subtitle={`${schemes.length} scheme${schemes.length === 1 ? "" : "s"}`} open={!!open.colours} onToggle={toggle}>
        <SchemeEditor config={config} controls={theme} onChange={onChange} />
      </Group>

      {/* 3 · Typography */}
      <Group id="type" title="Typography" open={!!open.type} onToggle={toggle}>
        <div className="space-y-4">
          <FontPicker label="Heading font" fonts={theme.fonts} value={t.heading_font ?? ""} onChange={(v) => setTheme({ heading_font: v })} />
          <FontPicker label="Body font" fonts={theme.fonts} value={t.body_font ?? ""} onChange={(v) => setTheme({ body_font: v })} />
          {numSetting(tok("heading_scale")) && (
            <RangeControl st={numSetting(tok("heading_scale"))!} value={t.heading_scale || tok("heading_scale")!.default} onChange={(v) => setTheme({ heading_scale: v })} />
          )}
          {numSetting(tok("body_scale")) && (
            <RangeControl st={numSetting(tok("body_scale"))!} value={t.body_scale || tok("body_scale")!.default} onChange={(v) => setTheme({ body_scale: v })} />
          )}
          <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>Body text never renders below 16px on phones — that&apos;s enforced for readability.</p>
        </div>
      </Group>

      {/* 4 · Layout & spacing */}
      <Group id="layout" title="Layout &amp; spacing" open={!!open.layout} onToggle={toggle}>
        <div className="space-y-4">
          {numSetting(tok("section_spacing")) && (
            <RangeControl st={numSetting(tok("section_spacing"))!} value={t.section_spacing || tok("section_spacing")!.default} onChange={(v) => setTheme({ section_spacing: v })} />
          )}
          {numSetting(tok("content_width")) && (
            <RangeControl st={numSetting(tok("content_width"))!} value={t.content_width || tok("content_width")!.default} onChange={(v) => setTheme({ content_width: v })} />
          )}
        </div>
      </Group>

      {/* 5 · Shape */}
      <Group id="shape" title="Shape" open={!!open.shape} onToggle={toggle}>
        <div className="space-y-4">
          {numSetting(tok("corner_radius")) && (
            <RangeControl st={numSetting(tok("corner_radius"))!} value={t.corner_radius ?? tok("corner_radius")!.default} onChange={(v) => setTheme({ corner_radius: v })} />
          )}
          {numSetting(tok("border_width")) && (
            <RangeControl st={numSetting(tok("border_width"))!} value={t.border_width ?? tok("border_width")!.default} onChange={(v) => setTheme({ border_width: v })} />
          )}
          <SelectControl
            st={{ id: "shadow", label: "Shadow", kind: "select", options: theme.shadows.map((s) => ({ value: s, label: s[0].toUpperCase() + s.slice(1) })) }}
            value={t.shadow || "soft"}
            onChange={(v) => setTheme({ shadow: v })}
          />
        </div>
      </Group>

      {/* 6 · Announcement bar */}
      <Group id="announce" title="Announcement bar" open={!!open.announce} onToggle={toggle}>
        <p className="mb-2 text-[11px]" style={{ color: "var(--text-muted)" }}>A banner across the top of your store — great for offers. Leave blank to hide it.</p>
        <input className={fieldClass} style={fieldStyle} placeholder="e.g. Festive sale — 20% off everything!" value={config.announcement ?? ""} onChange={(e) => onChange({ ...config, announcement: e.target.value })} />
      </Group>

      {/* 7 · Template / Style (layout only) */}
      <Group id="template" title="Template &amp; style" subtitle="layout" open={!!open.template} onToggle={toggle}>
        <TemplateGallery config={config} templates={templates} onChange={onChange} />
      </Group>
    </div>
  );
}

// DesignRefresh — the "Refresh my design" opt-in card. While the store is on the old design
// (version < 2) it offers the upgrade; once opted in (>= 2) it shows a quiet confirmed state
// with a low-key, reversible "switch back" link. It only ever sets theme.template_version,
// via the parent's onChange (= the editor's history.update) — one undo step, draft-only,
// live on Publish. Voice = SmartSeller-as-doer (MANIFESTO §2.1), reassuring.
function DesignRefresh({ version, onSet }: { version: number; onSet: (v: number) => void }) {
  if (version < TEMPLATE_VERSION_CURRENT) {
    return (
      <div className="mb-4 rounded-xl p-4" style={{ border: "1px solid var(--brand)", background: "var(--brand-soft)" }}>
        <div className="mb-1 flex items-center gap-2">
          <span aria-hidden className="text-base leading-none">✨</span>
          <span className="text-sm font-bold" style={{ color: "var(--text-primary)" }}>A fresher look for your store</span>
        </div>
        <p className="mb-3 text-[12px] leading-relaxed" style={{ color: "var(--text-secondary)" }}>
          SmartSeller has a fresher, more polished look for your template — refined type, spacing, and cards. Preview it here — nothing changes on your live store until you Publish.
        </p>
        <button
          onClick={() => onSet(TEMPLATE_VERSION_CURRENT)}
          className="flex w-full items-center justify-center gap-2 rounded-lg px-4 font-semibold text-white transition-opacity hover:opacity-90"
          style={{ minHeight: 44, fontSize: 16, background: "var(--brand-gradient)" }}
        >
          Refresh my design
        </button>
      </div>
    );
  }
  return (
    <div className="mb-4 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-xl px-3 py-2.5" style={{ border: "1px solid var(--border)" }}>
      <span className="text-xs font-semibold" style={{ color: "var(--text-primary)" }}>You&apos;re on the latest design ✨</span>
      <button
        onClick={() => onSet(1)}
        className="rounded py-1 text-[12px] font-medium underline-offset-2 hover:underline"
        style={{ color: "var(--text-muted)" }}
      >
        Switch back to the classic look
      </button>
    </div>
  );
}

// FontPicker — a native select over the curated font list ("" = default/derive).
function FontPicker({ label, fonts, value, onChange }: { label: string; fonts: string[]; value: string; onChange: (v: string) => void }) {
  return (
    <div>
      <label className="mb-1.5 block text-xs font-semibold uppercase tracking-wider" style={{ color: "var(--text-muted)" }}>{label}</label>
      <select className={fieldClass} style={{ ...fieldStyle, fontFamily: value ? fontStack(value) : undefined }} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">Default</option>
        {fonts.map((f) => <option key={f} value={f}>{f}</option>)}
      </select>
    </div>
  );
}

// SchemeEditor — edit 1–6 schemes; each has 7 role colours + a live contrast read-out.
function SchemeEditor({ config, controls, onChange }: { config: WebsiteConfig; controls: WebsiteThemeControls; onChange: (c: WebsiteConfig) => void }) {
  const t = config.theme;
  const schemes = t.schemes ?? [];
  const setSchemes = (next: WebsiteScheme[]) => onChange({ ...config, theme: { ...t, schemes: next } });

  const setScheme = (i: number, patch: Partial<WebsiteScheme>) =>
    setSchemes(schemes.map((s, idx) => (idx === i ? { ...s, ...patch } : s)));
  const addScheme = () => {
    if (schemes.length >= controls.max_schemes) return;
    const nums = schemes.map((s) => parseInt(s.id.replace("scheme-", ""), 10)).filter((n) => !Number.isNaN(n));
    const id = `scheme-${Math.max(0, ...nums) + 1}`;
    const last = schemes[schemes.length - 1];
    setSchemes([...schemes, { ...last, id, label: `Scheme ${schemes.length + 1}` }]);
  };
  const removeScheme = (i: number) => {
    if (schemes.length <= controls.min_schemes || i === 0) return;
    const removed = schemes[i].id;
    const nextSchemes = schemes.filter((_, idx) => idx !== i);
    // Clear sections that referenced the removed scheme (they fall back to Default).
    const sections = config.sections.map((s) => (s.color_scheme === removed ? { ...s, color_scheme: "" } : s));
    onChange({ ...config, theme: { ...t, schemes: nextSchemes }, sections });
  };

  if (schemes.length === 0) {
    return <p className="text-[11px]" style={{ color: "var(--text-muted)" }}>No schemes yet — apply a Look to get a colour set.</p>;
  }

  return (
    <div className="space-y-3">
      {schemes.map((sc, i) => (
        <div key={sc.id} className="rounded-lg p-3" style={{ border: "1px solid var(--border)" }}>
          <div className="mb-2 flex items-center justify-between gap-2">
            {i === 0 ? (
              <span className="text-xs font-bold" style={{ color: "var(--text-primary)" }}>Default</span>
            ) : (
              <input
                value={sc.label}
                onChange={(e) => setScheme(i, { label: e.target.value })}
                className="rounded px-1.5 py-0.5 text-xs font-semibold"
                style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
              />
            )}
            {i !== 0 && schemes.length > controls.min_schemes && (
              <button onClick={() => removeScheme(i)} className="text-xs text-red-400">Remove</button>
            )}
          </div>
          <div className="grid grid-cols-2 gap-x-3 gap-y-2">
            {controls.scheme_roles.map((role) => {
              const key = role.id as SchemeKey;
              const val = sc[key];
              const ratio = role.contrast ? contrastRatio(val, sc[role.contrast as SchemeKey]) : 0;
              return (
                <div key={role.id}>
                  <div className="flex items-center gap-1.5">
                    <input
                      type="color"
                      value={/^#[0-9a-fA-F]{6}$/.test(val) ? val : "#000000"}
                      onChange={(e) => setScheme(i, { [key]: e.target.value })}
                      className="h-6 w-6 shrink-0 cursor-pointer rounded"
                      style={{ border: "1px solid var(--border)", background: "none" }}
                      aria-label={role.label}
                    />
                    <input
                      value={val}
                      onChange={(e) => setScheme(i, { [key]: e.target.value })}
                      className="w-full rounded px-1.5 py-1 text-[11px] tabular-nums"
                      style={{ backgroundColor: "var(--bg-app)", color: "var(--text-primary)", border: "1px solid var(--border)" }}
                    />
                  </div>
                  <div className="mt-0.5 flex items-center justify-between">
                    <span className="text-[10px]" style={{ color: "var(--text-muted)" }}>{role.label}</span>
                    {role.contrast && ratio > 0 && (
                      <span className="text-[10px] font-bold tabular-nums" style={{ color: ratio >= CONTRAST_AA ? "var(--emerald)" : "#f87171" }} title={`Contrast vs ${role.contrast}`}>
                        {ratio.toFixed(1)}{ratio >= CONTRAST_AA ? " ✓" : " ✕"}
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      ))}
      {schemes.length < controls.max_schemes && (
        <button onClick={addScheme} className="text-xs font-medium" style={{ color: "var(--brand)" }}>+ Add scheme</button>
      )}
      <p className="text-[11px] leading-relaxed" style={{ color: "var(--text-muted)" }}>
        Body-text and button-label contrast are checked against WCAG AA (4.5). Values below 4.5 are auto-corrected on save.
      </p>
    </div>
  );
}

// TemplateGallery — the 10 layout styles (colour is orthogonal now — from the scheme).
function TemplateGallery({ config, templates, onChange }: { config: WebsiteConfig; templates: WebsiteTemplate[]; onChange: (c: WebsiteConfig) => void }) {
  const current = config.template || "classic-store";
  const recommended = recommendTemplateId(`${config.business.name} ${config.business.tagline ?? ""} ${config.business.about ?? ""}`);
  if (templates.length === 0) return null;
  return (
    <div>
      <p className="mb-2 text-[11px]" style={{ color: "var(--text-muted)" }}>Switch the layout instantly — your content &amp; colours stay the same.</p>
      <div className="grid grid-cols-2 gap-2">
        {[...templates].sort((a, b) => (a.id === recommended ? -1 : b.id === recommended ? 1 : 0)).map((tpl) => {
          const active = current === tpl.id;
          const isReco = tpl.id === recommended;
          return (
            <button
              key={tpl.id}
              onClick={() => onChange({ ...config, template: tpl.id })}
              className="relative rounded-lg p-3 text-left transition-all"
              style={{ border: active ? "2px solid var(--brand)" : "1px solid var(--border)", backgroundColor: active ? "var(--brand-soft)" : "transparent" }}
            >
              <div className="text-xs font-semibold" style={{ color: "var(--text-primary)" }}>{tpl.name}</div>
              {tpl.best_for?.[0] && <div className="mt-0.5 text-[10px] leading-tight" style={{ color: "var(--text-muted)" }}>{tpl.best_for[0]}</div>}
              {active ? (
                <span className="absolute right-1.5 top-1.5 text-[9px] font-bold" style={{ color: "var(--brand)" }}>Active</span>
              ) : isReco ? (
                <span className="absolute right-1.5 top-1.5 text-[9px] font-bold" style={{ color: "var(--brand)" }}>✨ Suggested</span>
              ) : null}
            </button>
          );
        })}
      </div>
    </div>
  );
}
