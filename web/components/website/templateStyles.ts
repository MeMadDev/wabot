// templateStyles — the SOURCE OF TRUTH for what makes each template LOOK different.
// SiteRenderer reads config.template, looks up a style here, and renders the shared
// section primitives with these variant flags. This is OQ-C option (a): one renderer,
// data-driven variants, primitives reused (R3) — not 5 copied component trees.
//
// IMPORTANT separation of concerns: a style controls LAYOUT / SHAPE / TYPOGRAPHY only.
// COLOUR always comes from the workspace theme (primary/accent) — orthogonal, so any
// template works with any colour swatch. Render stays 0 tokens/view.
//
// Behaviour-preserving: an unknown/empty template id falls back to `defaultStyle`
// (the classic look the live storefront renders today), so legacy published sites and
// the editor preview never break.

export type HeroVariant = "centered" | "split" | "editorial" | "compact" | "banner";
export type CardVariant = "elevated" | "flat" | "overlay";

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
};

const styles: Record<string, TemplateStyle> = {
  "classic-store": defaultStyle,

  // Retail / product-led: bold, image-forward, denser grid, sharper corners.
  "modern-grid": {
    id: "modern-grid",
    hero: "split",
    card: "overlay",
    cols: 4,
    radius: "rounded-lg",
    heading: "text-3xl font-extrabold tracking-tight",
    heroTitle: "text-4xl font-black leading-[1.05] sm:text-6xl",
    rule: false,
    uppercaseNav: true,
  },

  // Premium services / editorial: airy, centred, serif-leaning, fine borders.
  elegant: {
    id: "elegant",
    hero: "editorial",
    card: "flat",
    cols: 3,
    radius: "rounded-none",
    heading: "text-2xl font-semibold uppercase tracking-[0.2em]",
    heroTitle: "text-4xl font-semibold leading-tight sm:text-5xl",
    rule: true,
    uppercaseNav: true,
  },

  // Personal / one-pager: understated, soft, roomy, fewer columns.
  minimal: {
    id: "minimal",
    hero: "compact",
    card: "flat",
    cols: 2,
    radius: "rounded-3xl",
    heading: "text-2xl font-bold",
    heroTitle: "text-3xl font-bold leading-snug sm:text-4xl",
    rule: false,
    uppercaseNav: false,
  },

  // Food / restaurant / bold: full-bleed banner hero, image-led tiles, vibrant.
  "bold-shop": {
    id: "bold-shop",
    hero: "banner",
    card: "overlay",
    cols: 3,
    radius: "rounded-xl",
    heading: "text-3xl font-extrabold tracking-tight",
    heroTitle: "text-5xl font-black leading-[1.05] sm:text-6xl",
    rule: false,
    uppercaseNav: true,
  },

  // Home chef / handmade / craft: warm, cosy, soft corners, roomy 2-col cards.
  "warm-craft": {
    id: "warm-craft",
    hero: "centered",
    card: "elevated",
    cols: 2,
    radius: "rounded-3xl",
    heading: "text-2xl font-bold",
    heroTitle: "text-4xl font-bold leading-tight sm:text-5xl",
    rule: true,
    uppercaseNav: false,
  },
};

export function templateStyle(id?: string): TemplateStyle {
  return (id && styles[id]) || defaultStyle;
}

// recommendTemplateId picks the best-fit template from free text (business name +
// description + product categories) using simple keyword signals — 0 tokens, instant,
// deterministic. Used to badge a "✨ Suggested" template in the wizard/editor; the
// owner always decides. Falls back to classic-store. (A smarter LLM recommendation
// can fold into the generate call later — OQ-D — but this is free and reliable.)
const RECO: { id: string; kw: RegExp }[] = [
  { id: "elegant", kw: /(salon|spa|beauty|makeup|hair|nail|clinic|dental|doctor|wellness|aesthetic|skincare|massage|therapy|premium|luxury)/i },
  { id: "warm-craft", kw: /(home\s*chef|homemade|tiffin|handmade|handcraft|craft|artisan|home\s*baker)/i },
  { id: "bold-shop", kw: /(restaurant|cafe|café|dhaba|bistro|bar|food|kitchen|bakery|bakehouse|sweets|mithai|cloud\s*kitchen|catering|pizza|biryani)/i },
  { id: "modern-grid", kw: /(shop|store|boutique|retail|fashion|clothing|apparel|saree|jewel|electronics|grocery|mart|kirana|product)/i },
  { id: "minimal", kw: /(portfolio|photographer|freelanc|artist|personal|coach|consultant|studio)/i },
];
export function recommendTemplateId(text: string): string {
  const t = (text || "").toLowerCase();
  for (const r of RECO) if (r.kw.test(t)) return r.id;
  return "classic-store";
}
