// scheme.ts — the storefront's 0-token design-system engine (WEBSITE_V4 S3).
//
// THE LIVE-SAFETY CONTRACT (byte-identity): a section with color_scheme=="" renders
// through today's EXACT literal path — resolveSectionScheme returns null, and every
// colour helper returns the ORIGINAL literal it was handed. A section that references
// a scheme id resolves to that scheme and every role maps to an inline CSS custom
// property (--bg/--heading/--text/--btn/--on-btn/--accent/--border). Pure data → CSS:
// no <style> injection, identical SSR + editor preview, 0 tokens/view.
//
// This module is pure (no JSX) so the renderer files stay lean and the mapping is
// auditable in one place.

import type { CSSProperties } from "react";
import type { WebsiteScheme, WebsiteSection, WebsiteTheme, WebsiteConfig } from "@/lib/api";

// resolveSectionScheme returns the scheme a section renders with, or null for the
// LEGACY literal path. color_scheme=="" ⇒ null (today's exact render). A set id ⇒
// the matching scheme, falling back to Schemes[0] for an unknown id (mirrors the Go
// ResolveScheme; the backend clears dangling refs, so this is only defensive).
export function resolveSectionScheme(
  config: Pick<WebsiteConfig, "theme">,
  section: Pick<WebsiteSection, "color_scheme">,
): WebsiteScheme | null {
  const id = section.color_scheme;
  if (!id) return null; // legacy literal path — byte-identical
  const schemes = config.theme?.schemes ?? [];
  return schemes.find((s) => s.id === id) ?? schemes[0] ?? null;
}

// schemeVars returns the inline CSS custom properties for a section wrapper. The
// renderer spreads these on the <section> and sets backgroundColor/color from them;
// children read var(--heading) etc. (§B2).
export function schemeVars(sc: WebsiteScheme): CSSProperties {
  return {
    ["--bg" as string]: sc.background,
    ["--heading" as string]: sc.heading,
    ["--text" as string]: sc.text,
    ["--btn" as string]: sc.button,
    ["--on-btn" as string]: sc.on_button,
    ["--accent" as string]: sc.accent,
    ["--border" as string]: sc.border,
  } as CSSProperties;
}

// ColorFns is a per-section colour resolver. Each method takes the element's LEGACY
// literal and returns it verbatim when no scheme is active (byte-identity), or the
// role's CSS var when a scheme is active (§B1 element→role mapping).
export interface ColorFns {
  active: boolean;
  bg: (lit?: string) => string | undefined; // section/card fill
  heading: (lit: string) => string; // h1/h2/h3 + product name
  text: (lit: string) => string; // body / subheading / nav / captions
  btn: (lit?: string) => string; // primary action fill, price, active pill, wordmark
  on: (lit?: string) => string; // label/icon ON a filled button
  accent: (lit?: string) => string; // rules, tagline, gradient partner, Buy→ hint
  border: (lit: string) => string; // hairlines, card/media/input borders
}

export function colorFns(sc: WebsiteScheme | null, primary: string, accent: string): ColorFns {
  const on = sc != null;
  return {
    active: on,
    bg: (lit) => (on ? "var(--bg)" : lit),
    heading: (lit) => (on ? "var(--heading)" : lit),
    text: (lit) => (on ? "var(--text)" : lit),
    btn: (lit) => (on ? "var(--btn)" : lit ?? primary),
    on: (lit) => (on ? "var(--on-btn)" : lit ?? "#ffffff"),
    accent: (lit) => (on ? "var(--accent)" : lit ?? accent),
    border: (lit) => (on ? "var(--border)" : lit),
  };
}

// ── type / shape / spacing tokens (all optional; unset ⇒ undefined ⇒ today's value) ──

// SHADOW_CSS maps the shadow enum to a box-shadow (tailwind shadow-sm / shadow-md).
const SHADOW_CSS: Record<string, string> = {
  none: "none",
  soft: "0 1px 2px 0 rgba(0,0,0,0.05)", // ≈ shadow-sm (today's card shadow)
  medium: "0 4px 6px -1px rgba(0,0,0,0.1), 0 2px 4px -2px rgba(0,0,0,0.1)", // ≈ shadow-md
};

// DesignSystem is the resolved, render-ready token set. Every field is undefined when
// the owner hasn't set that token, so applying it is a no-op on a legacy site.
export interface DesignSystem {
  headingFont?: string; // css font-family stack, when a heading font is chosen
  bodyFont?: string; // css font-family stack (falls back to the legacy Font)
  radius?: string; // e.g. "16px" — overrides the template's radius class
  border?: string; // e.g. "1px" — card/media border width
  shadow?: string; // css box-shadow, when the shadow token is set
  space?: string; // e.g. "64px" — standard section vertical padding
  maxW?: string; // e.g. "1152px" — content band max width
  headingScale?: number; // multiplier (1.1 = +10%) — only when set AND ≠ 100
  bodyScale?: number; // multiplier — only when set AND ≠ 100
}

const SYSTEM_STACK = "ui-sans-serif, system-ui, -apple-system, sans-serif";

// fontStack wraps a curated family name in a safe CSS stack.
export function fontStack(family: string): string {
  return `"${family}", ${SYSTEM_STACK}`;
}

// designSystem resolves a Theme's design-system tokens for the renderer. Unset fields
// stay undefined so the renderer keeps today's tailwind defaults (byte-identity).
export function designSystem(theme?: WebsiteTheme): DesignSystem {
  const t = theme ?? {};
  const ds: DesignSystem = {};
  if (t.heading_font) ds.headingFont = fontStack(t.heading_font);
  if (t.body_font) ds.bodyFont = fontStack(t.body_font);
  if (t.corner_radius != null) ds.radius = `${t.corner_radius}px`; // 0 is valid (sharp)
  if (t.border_width != null) ds.border = `${t.border_width}px`;
  if (t.shadow && SHADOW_CSS[t.shadow]) ds.shadow = SHADOW_CSS[t.shadow];
  if (t.section_spacing) ds.space = `${t.section_spacing}px`;
  if (t.content_width) ds.maxW = `${t.content_width}px`;
  // 100 = "default" (a Look stores it explicitly); only diverge from tailwind when ≠100.
  if (t.heading_scale && t.heading_scale !== 100) ds.headingScale = t.heading_scale / 100;
  if (t.body_scale && t.body_scale !== 100) ds.bodyScale = t.body_scale / 100;
  return ds;
}

// tailwind text-* → rem (the default v4 scale) so type-scale can build on the class.
const TW_REM: Record<string, number> = {
  xs: 0.75, sm: 0.875, base: 1, lg: 1.125, xl: 1.25,
  "2xl": 1.5, "3xl": 1.875, "4xl": 2.25, "5xl": 3, "6xl": 3.75, "7xl": 4.5,
};

function textRems(cls: string): number[] {
  const out: number[] = [];
  for (const m of cls.matchAll(/(?:^|\s)(?:(?:sm|md|lg|xl):)?text-(xs|sm|base|lg|xl|[2-7]xl)(?=\s|$)/g)) {
    const r = TW_REM[m[1]];
    if (r) out.push(r);
  }
  return out;
}

// scaleHeading returns an inline fontSize that scales a heading/hero class by mult,
// staying fluid (mobile floor → desktop max) so it still shrinks on small screens.
// Returns undefined when the scale is unset (byte-identity) or the class has no size.
export function scaleHeading(cls: string, mult?: number): CSSProperties | undefined {
  if (!mult || mult === 1) return undefined;
  const rems = textRems(cls);
  if (rems.length === 0) return undefined;
  const base = +(Math.min(...rems) * mult).toFixed(3);
  const max = +(Math.max(...rems) * mult).toFixed(3);
  if (base === max) return { fontSize: `${base}rem` };
  return { fontSize: `clamp(${base}rem, ${base}rem + 2.5vw, ${max}rem)` };
}

// scaleBody scales a body class by mult, ENFORCING a 16px mobile floor (the backend
// can't — it only knows %). Returns undefined when unset (byte-identity).
export function scaleBody(cls: string, mult?: number): CSSProperties | undefined {
  if (!mult || mult === 1) return undefined;
  const rems = textRems(cls);
  if (rems.length === 0) return undefined;
  const px = Math.round(Math.min(...rems) * 16 * mult);
  return { fontSize: `max(16px, ${px}px)` };
}

// resolveImageValue reads a KindImage value — a bare URL string OR the typed
// {url, focal_x, focal_y} ImageValue (mirrors internal/website ImageValue, §8.3) —
// and returns the URL plus a CSS object-position derived from the focal point. A
// missing/absent value falls back to `fallbackUrl` (the flat Section.image string,
// so a legacy hero stays byte-identical: no focal ⇒ pos undefined ⇒ no object-position
// emitted). Pure (no JSX) so both the renderer and the hero can share it.
export function resolveImageValue(v: unknown, fallbackUrl?: string): { url: string; pos?: string } {
  if (v && typeof v === "object") {
    const o = v as { url?: unknown; focal_x?: unknown; focal_y?: unknown };
    const url = typeof o.url === "string" && o.url ? o.url : fallbackUrl ?? "";
    const fx = typeof o.focal_x === "number" ? o.focal_x : undefined;
    const fy = typeof o.focal_y === "number" ? o.focal_y : undefined;
    const pos = fx != null || fy != null ? `${Math.round((fx ?? 0.5) * 100)}% ${Math.round((fy ?? 0.5) * 100)}%` : undefined;
    return { url, pos };
  }
  if (typeof v === "string" && v) return { url: v };
  return { url: fallbackUrl ?? "" };
}

// ── WCAG contrast (mirrors internal/website scheme.go) — the editor's live read-out ──
export const CONTRAST_AA = 4.5;

function parseHex(s: string): [number, number, number] | null {
  let h = s.trim().replace(/^#/, "");
  if (h.length === 3) h = h.split("").map((c) => c + c).join("");
  if (h.length !== 6 || /[^0-9a-fA-F]/.test(h)) return null; // rgba()/named → not measurable
  const n = parseInt(h, 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function relLuminance(hex: string): number | null {
  const rgb = parseHex(hex);
  if (!rgb) return null;
  const lin = (c: number) => {
    const cs = c / 255;
    return cs <= 0.03928 ? cs / 12.92 : Math.pow((cs + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * lin(rgb[0]) + 0.7152 * lin(rgb[1]) + 0.0722 * lin(rgb[2]);
}

// contrastRatio returns the WCAG ratio (1..21) between two hex colours, or 0 when
// either can't be parsed (callers treat 0 as "not measurable").
export function contrastRatio(fg: string, bg: string): number {
  const lf = relLuminance(fg);
  const lb = relLuminance(bg);
  if (lf == null || lb == null) return 0;
  const hi = Math.max(lf, lb);
  const lo = Math.min(lf, lb);
  return (hi + 0.05) / (lo + 0.05);
}
