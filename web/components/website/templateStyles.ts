// templateStyles — the SOURCE OF TRUTH for what makes each template LOOK different.
// SiteRenderer reads config.template, looks up a style here, and renders the shared
// section primitives with these variant flags. One renderer, data-driven variants,
// primitives reused (R3) — not 10 copied component trees.
//
// COLOUR always comes from the workspace theme (primary/accent) — orthogonal, so any
// template works with any colour swatch. A style controls LAYOUT / SHAPE / TYPOGRAPHY
// / SECTION RHYTHM only. Render stays 0 tokens/view.
//
// Behaviour-preserving: an unknown/empty template id falls back to `defaultStyle`.

export type HeroVariant = "centered" | "split" | "editorial" | "compact" | "banner";
export type CardVariant = "elevated" | "flat" | "overlay";
// Section-background rhythm: "none" = all white (editorial); "alt" = alternate white
// / light-grey bands; "warm" = alternate white / warm bands (food/handmade).
export type SectionTint = "none" | "alt" | "warm";

export interface TemplateStyle {
  id: string;
  hero: HeroVariant;
  card: CardVariant;
  /** services grid: max columns at the largest breakpoint */
  cols: 2 | 3 | 4;
  /** tailwind radius class applied to cards + media */
  radius: string;
  /** tailwind classes for section <h2> headings */
  heading: string;
  /** tailwind classes for the hero <h1> */
  heroTitle: string;
  /** show the accent rule under section headings */
  rule: boolean;
  /** uppercase + tracked nav/labels (editorial feel) */
  uppercaseNav: boolean;
  /** section background rhythm */
  tint: SectionTint;
}

export const defaultStyle: TemplateStyle = {
  id: "classic-store",
  hero: "centered",
  card: "elevated",
  cols: 3,
  radius: "rounded-2xl",
  heading: "text-3xl font-bold",
  heroTitle: "text-4xl font-extrabold leading-tight sm:text-5xl",
  rule: true,
  uppercaseNav: false,
  tint: "alt",
};

const styles: Record<string, TemplateStyle> = {
  "classic-store": defaultStyle,

  // Retail / product-led: bold, image-forward, denser grid, sharper corners.
  "modern-grid": {
    id: "modern-grid", hero: "split", card: "overlay", cols: 4, radius: "rounded-lg",
    heading: "text-3xl font-extrabold tracking-tight",
    heroTitle: "text-4xl font-black leading-[1.05] sm:text-6xl",
    rule: false, uppercaseNav: true, tint: "none",
  },

  // Premium services / editorial: airy, centred, fine borders, uppercase headings.
  elegant: {
    id: "elegant", hero: "editorial", card: "flat", cols: 3, radius: "rounded-none",
    heading: "text-2xl font-semibold uppercase tracking-[0.2em]",
    heroTitle: "text-4xl font-semibold leading-tight sm:text-5xl",
    rule: true, uppercaseNav: true, tint: "none",
  },

  // Personal / one-pager: understated, soft, roomy, fewer columns.
  minimal: {
    id: "minimal", hero: "compact", card: "flat", cols: 2, radius: "rounded-3xl",
    heading: "text-2xl font-bold",
    heroTitle: "text-3xl font-bold leading-snug sm:text-4xl",
    rule: false, uppercaseNav: false, tint: "none",
  },

  // Food / restaurant / bold: full-bleed banner hero, image-led tiles, warm bands.
  "bold-shop": {
    id: "bold-shop", hero: "banner", card: "overlay", cols: 3, radius: "rounded-xl",
    heading: "text-3xl font-extrabold tracking-tight",
    heroTitle: "text-5xl font-black leading-[1.05] sm:text-6xl",
    rule: false, uppercaseNav: true, tint: "warm",
  },

  // Home chef / handmade / craft: warm, cosy, soft corners, roomy 2-col, warm bands.
  "warm-craft": {
    id: "warm-craft", hero: "centered", card: "elevated", cols: 2, radius: "rounded-3xl",
    heading: "text-2xl font-bold",
    heroTitle: "text-4xl font-bold leading-tight sm:text-5xl",
    rule: true, uppercaseNav: false, tint: "warm",
  },

  // Grocery / organic / produce: fresh, dense category grid, split hero, alt bands.
  "fresh-market": {
    id: "fresh-market", hero: "split", card: "elevated", cols: 4, radius: "rounded-2xl",
    heading: "text-3xl font-bold",
    heroTitle: "text-4xl font-extrabold leading-tight sm:text-5xl",
    rule: true, uppercaseNav: false, tint: "alt",
  },

  // Photographer / artist / portfolio: gallery-first lookbook, editorial, all white.
  "studio-folio": {
    id: "studio-folio", hero: "editorial", card: "overlay", cols: 3, radius: "rounded-none",
    heading: "text-2xl font-semibold uppercase tracking-[0.25em]",
    heroTitle: "text-5xl font-bold leading-[1.05] sm:text-6xl",
    rule: false, uppercaseNav: true, tint: "none",
  },

  // Clinic / dental / wellness: trust-first, calm, clean cards, alt bands.
  "care-clinic": {
    id: "care-clinic", hero: "centered", card: "flat", cols: 3, radius: "rounded-2xl",
    heading: "text-3xl font-bold",
    heroTitle: "text-4xl font-bold leading-tight sm:text-5xl",
    rule: true, uppercaseNav: false, tint: "alt",
  },

  // Jewellery / premium fashion: editorial banner, image-led, sharp, uppercase.
  "boutique-luxe": {
    id: "boutique-luxe", hero: "banner", card: "overlay", cols: 3, radius: "rounded-none",
    heading: "text-2xl font-semibold uppercase tracking-[0.25em]",
    heroTitle: "text-5xl font-semibold leading-[1.05] sm:text-6xl",
    rule: false, uppercaseNav: true, tint: "none",
  },
};

export function templateStyle(id?: string): TemplateStyle {
  return (id && styles[id]) || defaultStyle;
}

// recommendTemplateId picks the best-fit template from free text (business name +
// description) using keyword signals — 0 tokens, instant, deterministic. More
// specific business types are matched first. Falls back to classic-store.
const RECO: { id: string; kw: RegExp }[] = [
  { id: "care-clinic", kw: /(clinic|dental|dentist|doctor|hospital|physio|wellness|ayurved|homeopath|diagnostic|pharmacy|medical)/i },
  { id: "boutique-luxe", kw: /(jewel|jewellery|jewelry|gold|diamond|luxury|premium|designer|couture|boutique\s*luxe)/i },
  { id: "fresh-market", kw: /(grocery|kirana|organic|vegetable|fruit|produce|farm|dairy|supermarket|provision)/i },
  { id: "studio-folio", kw: /(photograph|portfolio|artist|studio|designer\s*portfolio|videograph|painter|creator)/i },
  { id: "elegant", kw: /(salon|spa|beauty|makeup|hair|nail|aesthetic|skincare|massage)/i },
  { id: "warm-craft", kw: /(home\s*chef|homemade|tiffin|handmade|handcraft|craft|artisan|home\s*baker)/i },
  { id: "bold-shop", kw: /(restaurant|cafe|café|dhaba|bistro|bar|food|kitchen|bakery|bakehouse|sweets|mithai|cloud\s*kitchen|catering|pizza|biryani)/i },
  { id: "modern-grid", kw: /(shop|store|boutique|retail|fashion|clothing|apparel|saree|electronics|mart|product)/i },
  { id: "minimal", kw: /(freelanc|coach|consultant|personal|tutor|trainer)/i },
];

export function recommendTemplateId(text: string): string {
  const t = (text || "").toLowerCase();
  for (const r of RECO) if (r.kw.test(t)) return r.id;
  return "classic-store";
}
