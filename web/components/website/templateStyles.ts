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
// Card variants. `elevated｜flat｜overlay` are the frozen v1 set; `bordered` (hairline
// card, no shadow) + `editorial` (no card chrome, caption-under image) are the v2
// additions — only a v2 descriptor selects them, so legacy cards render unchanged.
export type CardVariant = "elevated" | "flat" | "overlay" | "bordered" | "editorial";
// Section-background rhythm: "none" = all white (editorial); "alt" = alternate white
// / light-grey bands; "warm" = alternate white / warm bands (food/handmade).
export type SectionTint = "none" | "alt" | "warm";
// ── v2 (template-refresh) OPTIONAL flag vocabulary (WEBSITE_TEMPLATE_REFRESH_SPEC §2) ──
// A richer no-image hero structure. Unset ⇒ today's flat two-tone gradient wash.
export type HeroTreatment = "gradient" | "panel" | "framed" | "editorial-split";
// A coordinated h1/h2 ramp. Unset ⇒ the template's own heroTitle/heading strings (today).
export type TypeScale = "compact" | "standard" | "expressive";
// Vertical spacing rhythm (py). Unset OR "standard" ⇒ today's `py-16`.
export type SectionRhythm = "tight" | "standard" | "roomy";
// One consistent card hover language (used by the v2 card variants). Unset ⇒ today.
export type CardHover = "lift" | "zoom" | "none";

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

  // ── v2 template-refresh flags — ALL OPTIONAL. Every one is unset on the 10 frozen
  // descriptors, and the renderer falls through to today's EXACT output when a flag is
  // unset (the freeze guarantee). Only a v2-stamped store (Theme.template_version >= 2)
  // selects a refreshed descriptor that sets these. ──
  /** eyebrow/kicker above the hero h1 (tagline or a lead word). Unset ⇒ no kicker. */
  heroKicker?: boolean;
  /** richer no-image hero structure. Unset ⇒ today's flat gradient wash. */
  heroTreatment?: HeroTreatment;
  /** coordinated h1/h2 ramp (overrides heading/heroTitle). Unset ⇒ today's strings. */
  typeScale?: TypeScale;
  /** vertical spacing rhythm. Unset/"standard" ⇒ today's py-16. */
  sectionRhythm?: SectionRhythm;
  /** hairline dividers between content sections. Unset ⇒ no dividers (today). */
  divider?: boolean;
  /** consistent hover language for the v2 card variants. Unset ⇒ today's per-variant hover. */
  cardHover?: CardHover;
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

  // ── NEW templates (WEBSITE_TEMPLATE_REFRESH_SPEC §4). These have NO existing published
  // stores, so their v1 base descriptor may already carry the v2 route-A flags (bold from
  // birth) — no freeze concern. stylesV2 mirrors them below (v1 == v2). COLOUR still comes
  // only from the scheme/look system; a descriptor carries layout/type/shape tokens only. ──

  // bold-modern — the DTC / brand template the set lacked: high-contrast, big EXPRESSIVE
  // type, an asymmetric EDITORIAL-SPLIT hero (lede left, media right), hairline BORDERED
  // cards, sharp corners, uppercase nav, section dividers. Framer / boAt / Gymshark-class.
  "bold-modern": {
    id: "bold-modern", hero: "split", card: "bordered", cols: 3, radius: "rounded-lg",
    heading: "text-3xl font-extrabold tracking-tight",
    heroTitle: "text-5xl font-black leading-[1.03] sm:text-6xl",
    rule: false, uppercaseNav: true, tint: "none",
    heroTreatment: "editorial-split", heroKicker: true, typeScale: "expressive",
    divider: true, cardHover: "lift",
  },

  // editorial-lux — lifestyle / wellness editorial beyond salon "elegant": big serif-ready
  // display, a FRAMED hero (hairline rule), caption-under EDITORIAL cards, wide margins
  // (roomy), sharp corners, magazine rhythm. Skincare / wellness / premium décor / ateliers.
  "editorial-lux": {
    id: "editorial-lux", hero: "editorial", card: "editorial", cols: 2, radius: "rounded-none",
    heading: "text-2xl font-semibold uppercase tracking-[0.2em]",
    heroTitle: "text-5xl font-semibold leading-[1.05] sm:text-6xl",
    rule: true, uppercaseNav: true, tint: "none",
    heroTreatment: "framed", heroKicker: true, typeScale: "expressive",
    sectionRhythm: "roomy", divider: true, cardHover: "zoom",
  },

  // playful-pop — fun, rounded, colourful (the set had no joyful vibe): a rounded PANEL hero
  // with a kicker, chunky display type, big rounded-3xl ELEVATED cards, warm bands, a soft
  // zoom. Bakeries / dessert / kids & toys / party / gifting / cafés.
  "playful-pop": {
    id: "playful-pop", hero: "centered", card: "elevated", cols: 3, radius: "rounded-3xl",
    heading: "text-2xl font-bold",
    heroTitle: "text-4xl font-bold leading-tight sm:text-5xl",
    rule: true, uppercaseNav: false, tint: "warm",
    heroTreatment: "panel", heroKicker: true, typeScale: "expressive",
    cardHover: "zoom",
  },
};

// ── v2 (template-refresh) descriptor overrides (WEBSITE_TEMPLATE_REFRESH_SPEC §3-§4) ──
// stylesV2 holds the REFRESHED descriptor variant for a template id — a NEW object built by
// spreading the frozen v1 descriptor and adding the route-A flags. The v1 objects in
// `styles` are NEVER mutated, so a v1/absent store keeps its exact render (the freeze).
// Slice 2 refreshes all 10 existing templates (de-twinning the Centered / Split / Editorial
// / Banner look-alikes) and mirrors the 3 NEW templates' rich descriptors (v1 == v2, since
// they have no legacy stores). COLOUR still comes only from the scheme/look system.
const stylesV2: Record<string, TemplateStyle> = {
  // classic-store v2 — the default everyone lands on, brought to a Dawn-class bar:
  // a structured hero PANEL with a kicker (not a flat wash), a tighter coordinated
  // type scale, a hairline BORDERED card with a lift hover, and section dividers.
  "classic-store": {
    ...defaultStyle,
    heroTreatment: "panel",
    heroKicker: true,
    typeScale: "standard",
    card: "bordered",
    divider: true,
    cardHover: "lift",
  },

  // ── Break the CENTERED cluster (classic / warm-craft / care-clinic) ──

  // warm-craft v2 — cosy & generous: a DISPLAY (expressive) heading with a kicker over the
  // warm wash, ROOMY rhythm, elevated cards with a soft zoom. Leans all the way into
  // homemade warmth through STRUCTURE (type + rhythm), not just a warm band.
  "warm-craft": {
    ...styles["warm-craft"],
    heroKicker: true,
    typeScale: "expressive",
    sectionRhythm: "roomy",
    cardHover: "zoom",
  },

  // care-clinic v2 — calm & precise, trust-first: a FRAMED hero (a hairline rule, not a
  // wash) with a kicker naming the assurance, hairline BORDERED cards, a standard scale,
  // section dividers, a gentle lift. Distinct from classic (panel) + warm-craft (wash).
  "care-clinic": {
    ...styles["care-clinic"],
    heroTreatment: "framed",
    heroKicker: true,
    card: "bordered",
    typeScale: "standard",
    divider: true,
    cardHover: "lift",
  },

  // ── Break the EDITORIAL cluster (elegant / studio-folio) ──

  // elegant v2 — salon-premium editorial: more air (ROOMY rhythm), a caption-under EDITORIAL
  // card (no chrome, portrait image), an expressive refined-serif scale, hairline dividers.
  elegant: {
    ...styles.elegant,
    typeScale: "expressive",
    sectionRhythm: "roomy",
    card: "editorial",
    divider: true,
    cardHover: "zoom",
  },

  // studio-folio v2 — gallery-stark lookbook: near-zero chrome kept, big EXPRESSIVE type,
  // TIGHT rhythm, edge-to-edge overlay imagery with a soft zoom. Diverges from elegant
  // (which goes airy + caption-under).
  "studio-folio": {
    ...styles["studio-folio"],
    typeScale: "expressive",
    sectionRhythm: "tight",
    cardHover: "zoom",
  },

  // ── Break the SPLIT cluster (modern-grid / fresh-market) ──

  // modern-grid v2 — bold retail grid, kept dense (cols 4) but de-cramped: an EXPRESSIVE
  // display scale, a 2-line name clamp + aligned price on the overlay card (via cardHover),
  // section dividers, a lift hover. Split hero + uppercase nav stay (its frozen identity).
  "modern-grid": {
    ...styles["modern-grid"],
    typeScale: "expressive",
    divider: true,
    cardHover: "lift",
  },

  // fresh-market v2 — genuinely DENSE grocery scan: a compact BORDERED card + TIGHT rhythm
  // so "see lots fast" is real, a standard scale, a lift hover. Split hero + alt bands stay.
  "fresh-market": {
    ...styles["fresh-market"],
    card: "bordered",
    typeScale: "standard",
    sectionRhythm: "tight",
    cardHover: "lift",
  },

  // ── Break the BANNER cluster (bold-shop / boutique-luxe) ──

  // bold-shop v2 — punchy food/bold: the no-image banner swaps the dated radial-dots for a
  // modern scheme-inked MESH (heroTreatment=gradient), an EXPRESSIVE scale, zoom cards.
  // Warm bands + uppercase stay.
  "bold-shop": {
    ...styles["bold-shop"],
    heroTreatment: "gradient",
    typeScale: "expressive",
    cardHover: "zoom",
  },

  // boutique-luxe v2 — premium jewellery editorial: the no-image banner becomes a duotone
  // scheme MESH, caption-under EDITORIAL cards, an expressive scale, ROOMY rhythm, hairline
  // dividers. Airy luxury vs bold-shop's punch (both banner, now clearly distinct).
  "boutique-luxe": {
    ...styles["boutique-luxe"],
    heroTreatment: "gradient",
    card: "editorial",
    typeScale: "expressive",
    sectionRhythm: "roomy",
    divider: true,
    cardHover: "zoom",
  },

  // minimal v2 — restraint by RHYTHM, not emptiness: bump the tiny heading to a standard
  // scale, open the spacing (ROOMY), add hairline dividers, keep hover off. Flat card +
  // compact hero stay (its calm identity).
  minimal: {
    ...styles.minimal,
    typeScale: "standard",
    sectionRhythm: "roomy",
    divider: true,
    cardHover: "none",
  },

  // ── NEW templates (§4) — v1 == v2 (their rich descriptor already lives in `styles`);
  // mirrored here so an explicit v2 stamp resolves identically. ──
  "bold-modern": { ...styles["bold-modern"] },
  "editorial-lux": { ...styles["editorial-lux"] },
  "playful-pop": { ...styles["playful-pop"] },
};

// TEMPLATE_VERSION_CURRENT mirrors the Go const website.TemplateVersionCurrent (= 2): the
// latest refreshed-descriptor generation. A store whose theme.template_version is >= this is
// on the refreshed design; absent / < 2 stays on today's EXACT v1 render (the freeze). The
// editor's "Refresh my design" opt-in stamps this value on the draft.
export const TEMPLATE_VERSION_CURRENT = 2;

// templateStyle looks up a template's style descriptor. `version` opts into the refreshed
// (v2) descriptor: for version >= 2 the refreshed variant is returned when one exists,
// else the frozen v1 descriptor. For undefined / < 2 (every existing published store) the
// EXACT current descriptor object is returned unchanged — the freeze guarantee.
export function templateStyle(id?: string, version?: number): TemplateStyle {
  const base = (id && styles[id]) || defaultStyle;
  if ((version ?? 0) >= 2) return (id && stylesV2[id]) || base;
  return base;
}

// ── v2 render helpers — resolve the EFFECTIVE class for a descriptor. When the relevant
// flag is unset they return today's EXACT value, so every legacy descriptor is byte-
// identical; a v2 descriptor gets the refreshed value. Shared by SiteRenderer + sections. ──

// TYPE_SCALES: coordinated h1/h2 ramps a v2 descriptor opts into via `typeScale`.
const TYPE_SCALES: Record<TypeScale, { heroTitle: string; heading: string }> = {
  compact: { heroTitle: "text-3xl font-bold leading-tight sm:text-4xl", heading: "text-xl font-bold sm:text-2xl" },
  standard: { heroTitle: "text-4xl font-bold tracking-tight leading-[1.1] sm:text-5xl", heading: "text-2xl font-bold tracking-tight sm:text-3xl" },
  expressive: { heroTitle: "text-5xl font-extrabold tracking-tight leading-[1.03] sm:text-6xl", heading: "text-3xl font-extrabold tracking-tight sm:text-4xl" },
};

/** Effective hero <h1> class: the coordinated scale when `typeScale` is set, else the
 *  template's own heroTitle (unset ⇒ today's EXACT string → byte-identical). */
export function heroTitleClass(style: TemplateStyle): string {
  return style.typeScale ? TYPE_SCALES[style.typeScale].heroTitle : style.heroTitle;
}

/** Effective section <h2> class: the coordinated scale when `typeScale` is set, else the
 *  template's own heading (unset ⇒ today's EXACT string → byte-identical). */
export function headingClass(style: TemplateStyle): string {
  return style.typeScale ? TYPE_SCALES[style.typeScale].heading : style.heading;
}

/** Effective section vertical-padding class. Unset OR "standard" ⇒ today's `py-16`. */
export function sectionRhythmClass(style: TemplateStyle): string {
  switch (style.sectionRhythm) {
    case "tight":
      return "py-12";
    case "roomy":
      return "py-24";
    default:
      return "py-16"; // unset or "standard" → today's value (byte-identical)
  }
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
  // NEW templates (§4/§5) — appended with strictly non-overlapping keywords so no existing
  // mapping above changes; they only catch genuinely new vibes the set couldn't serve.
  { id: "bold-modern", kw: /(d2c|dtc|streetwear|sneaker|athleisure|gadget|smartwatch|earbuds)/i },
  { id: "editorial-lux", kw: /(atelier|slow\s*fashion|scented|candle|home\s*d[eé]cor|artisanal)/i },
  { id: "playful-pop", kw: /(cupcake|dessert|toys|kids|party|gifting|birthday|confection)/i },
];

export function recommendTemplateId(text: string): string {
  const t = (text || "").toLowerCase();
  for (const r of RECO) if (r.kw.test(t)) return r.id;
  return "classic-store";
}
