import type { CSSProperties } from "react";
import { type Product, type ProductRating, type ReputationResponse, type WebsiteConfig, type WebsiteScheme, type WebsiteSection, type WebsiteTheme } from "@/lib/api";
import { templateStyle, type TemplateStyle } from "@/components/website/templateStyles";
import { colorFns, designSystem, resolveImageValue, resolveSectionScheme, scaleBody, scaleHeading, schemeVars, type ColorFns, type DesignSystem } from "@/components/website/scheme";
import ProductGrid from "@/components/website/ProductGrid";
import Stars from "@/components/website/Stars";
import { FloatingWhatsApp, renderNewSection, NEW_SECTION_TYPES, type SectionRenderProps } from "@/components/website/sections";

// SiteRenderer renders a WebsiteConfig into a themed e-commerce storefront. It is
// PURELY presentational — the SAME code renders the editor's live preview AND the
// public storefront, so the preview is pixel-true. Interactivity (open product,
// cart) is injected via optional handlers: the storefront passes them; the editor
// preview omits them (cards are inert). Nothing is generated at render time
// (0 tokens per view).
//
// Templates LOOK different via a style descriptor (see templateStyles.ts): the
// template id selects hero/card/layout/typography variants. COLOUR comes from the
// design system: a section with `color_scheme` set renders through inline CSS custom
// properties (--bg/--heading/--text/--btn/--on-btn/--accent/--border) resolved from
// its scheme; a section with color_scheme=="" renders through today's EXACT literal
// path (byte-identical — the legacy render is untouched). Shape/type tokens override
// the template defaults only when the owner sets them.

export interface StoreHandlers {
  onProductClick?: (p: Product) => void;
  onCartClick?: () => void;
  cartCount?: number;
  interactive?: boolean; // true on the live storefront; false in the editor preview
  onAccountClick?: () => void; // storefront only (not the editor preview) — opens the account panel
  accountName?: string; // first name when logged in, else empty (shows "Log in")
  ratings?: Record<string, ProductRating>; // product_id → aggregate (stars on cards)
  categoryOrder?: string[]; // owner's preferred category display order
  googleReviews?: ReputationResponse[]; // approved Google reviews → testimonials band (Reviews pillar)
  reviewsSummary?: { avg: number; count: number } | null; // honest avg★+count for the google-reviews section
  razorpaySecure?: boolean; // trust-strip: drops the razorpay_secure badge unless the store is connected
  // editorPreview = true ONLY in the editor's inline side-panel preview: it shows the
  // google-reviews / whatsapp-banner / booking-cta guidance placeholders (instead of
  // hiding empty), and suppresses the fixed floating WhatsApp button (which would
  // escape the small preview box). Live storefront + full-tab preview leave it false.
  editorPreview?: boolean;
}

function waLink(number?: string, text?: string): string | null {
  if (!number) return null;
  const digits = number.replace(/[^\d]/g, "");
  if (digits.length < 8) return null;
  const q = text ? `?text=${encodeURIComponent(text)}` : "";
  return `https://wa.me/${digits}${q}`;
}

function productsFor(section: WebsiteSection, products: Product[]): Product[] {
  if (!section.product_ids || section.product_ids.length === 0) return [];
  const byId = new Map(products.map((p) => [p.id, p]));
  return section.product_ids.map((id) => byId.get(id)).filter(Boolean) as Product[];
}

// sectionAnchor maps a section type to the header-nav anchor id.
function sectionAnchor(type: string): string | undefined {
  if (type === "services") return "shop";
  if (type === "about") return "about";
  if (type === "contact") return "contact";
  if (type === "gallery") return "gallery";
  return undefined;
}

// bandBg gives "banded" sections (gallery, testimonials) a background that matches
// the template's personality. AUTO-TINT APPLIES ONLY ON THE LEGACY PATH — once a
// section has a scheme, its band comes from the scheme's background (§B2).
function bandBg(style: TemplateStyle): string {
  if (style.tint === "warm") return "#fff7ed";
  if (style.tint === "none") return "#ffffff";
  return "#f9fafb";
}

// hexA appends an 8-digit alpha to a 6-digit hex (for the faint hero gradients);
// non-hex (rgba/short) values pass through unchanged so nothing invalid is emitted.
function hexA(color: string, alpha: string): string {
  return /^#[0-9a-fA-F]{6}$/.test(color) ? `${color}${alpha}` : color;
}

// Gallery upgrade (S6 §8) maps — used ONLY when the owner sets aspect/columns/image
// blocks. When all are unset the legacy grid renders (see the gallery case), so these
// never touch a legacy render.
const GALLERY_ASPECT: Record<string, string> = { square: "aspect-square", portrait: "aspect-[3/4]", landscape: "aspect-[4/3]", wide: "aspect-[16/9]" };
const GALLERY_COLS: Record<string, string> = { "2": "grid-cols-2", "3": "grid-cols-2 sm:grid-cols-3", "4": "grid-cols-2 sm:grid-cols-4" };

// wrapStyle builds a section wrapper's inline style: the scheme CSS vars + bg/text
// when a scheme is active (§B2), the legacy band background otherwise, plus the
// section-spacing token when set. Returns undefined when nothing applies (so the
// legacy wrapper stays attribute-clean → byte-identical).
function wrapStyle(sc: WebsiteScheme | null, ds: DesignSystem, legacyBg?: string): CSSProperties | undefined {
  const s: CSSProperties = {};
  if (sc) {
    Object.assign(s, schemeVars(sc));
    s.backgroundColor = "var(--bg)";
    s.color = "var(--text)";
  } else if (legacyBg) {
    s.backgroundColor = legacyBg;
  }
  if (ds.space) {
    s.paddingTop = ds.space;
    s.paddingBottom = ds.space;
  }
  return Object.keys(s).length ? s : undefined;
}

// FontLoader loads the store's curated fonts (only when the owner picked one — a
// legacy site adds NO <link>, so its render is untouched). display=swap + preconnect.
function FontLoader({ theme }: { theme?: WebsiteTheme }) {
  const fams = Array.from(new Set([theme?.heading_font, theme?.body_font].filter(Boolean))) as string[];
  if (fams.length === 0) return null;
  const q = fams.map((f) => `family=${encodeURIComponent(f)}:wght@400;500;600;700;800`).join("&");
  return (
    <>
      <link rel="preconnect" href="https://fonts.googleapis.com" />
      <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="anonymous" />
      <link rel="stylesheet" href={`https://fonts.googleapis.com/css2?${q}&display=swap`} />
    </>
  );
}

export default function SiteRenderer({
  config,
  products,
  onProductClick,
  onCartClick,
  cartCount = 0,
  interactive = false,
  onAccountClick,
  accountName,
  ratings,
  categoryOrder,
  googleReviews,
  reviewsSummary,
  razorpaySecure,
  editorPreview = false,
}: { config: WebsiteConfig; products: Product[] } & StoreHandlers) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#7b42e5";
  const font = config.theme?.font || "Inter";
  const ds = designSystem(config.theme);
  const style = templateStyle(config.template);
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);
  // Pair each rendered section with its index in the FULL config.sections array, so the
  // editor preview can tag it with data-ss-edit-idx — the "Ask SmartSeller" scroll+pulse
  // target (S8). editIdx is emitted ONLY in the editor preview; the published storefront
  // (editorPreview=false) renders each section bare → its DOM stays byte-identical.
  // `visible` keeps its EXACT prior value (same object refs, same order) for the callers
  // below, so nothing else changes.
  const visibleWithIdx: { s: WebsiteSection; idx: number }[] = [];
  (config.sections || []).forEach((s, idx) => { if (s.visible !== false) visibleWithIdx.push({ s, idx }); });
  const visible = visibleWithIdx.map((v) => v.s);
  const hasGoogleReviewsSection = visible.some((s) => s.type === "google-reviews");

  // Which nav links to show (only for sections that exist).
  const navLinks: { label: string; href: string }[] = [];
  if (visible.some((s) => s.type === "services")) navLinks.push({ label: "Shop", href: "#shop" });
  if (visible.some((s) => s.type === "gallery")) navLinks.push({ label: "Gallery", href: "#gallery" });
  if (visible.some((s) => s.type === "about")) navLinks.push({ label: "About", href: "#about" });
  if (visible.some((s) => s.type === "contact")) navLinks.push({ label: "Contact", href: "#contact" });

  // Body font falls back to the legacy Font string byte-for-byte when unset.
  const rootStyle = {
    ["--sp" as string]: primary,
    ["--sa" as string]: accent,
    fontFamily: ds.bodyFont ?? `${font}, ui-sans-serif, system-ui, -apple-system, sans-serif`,
    color: "#1f2937",
    backgroundColor: "#ffffff",
  } as CSSProperties;

  const navClass = style.uppercaseNav
    ? "text-xs font-semibold uppercase tracking-wider"
    : "text-sm font-medium";

  return (
    <div style={rootStyle} className="min-h-full w-full">
      <FontLoader theme={config.theme} />
      {/* Store-wide announcement / offer bar (optional). Header/footer keep the site's
          base chrome (§B1) — the wordmark/cart follow primary, which a Look updates. */}
      {config.announcement && (
        <div className="px-4 py-2 text-center text-xs font-semibold text-white" style={{ backgroundColor: primary }}>
          {config.announcement}
        </div>
      )}
      {/* Header with nav + cart */}
      <header
        className="sticky top-0 z-20 flex items-center justify-between gap-4 px-5 py-3.5 backdrop-blur"
        style={{ backgroundColor: "rgba(255,255,255,0.9)", borderBottom: "1px solid #eee" }}
      >
        <a
          href="#top"
          className={`text-lg font-extrabold tracking-tight ${style.uppercaseNav ? "uppercase tracking-[0.15em]" : ""}`}
          style={{ color: primary, fontFamily: ds.headingFont }}
        >
          {biz.name}
        </a>
        <nav className={`hidden items-center gap-6 sm:flex ${navClass}`} style={{ color: "#374151" }}>
          {navLinks.map((l) => (
            <a key={l.href} href={l.href} className="transition-opacity hover:opacity-60">{l.label}</a>
          ))}
        </nav>
        <div className="flex items-center gap-2">
          {wa && (
            <a href={wa} target="_blank" rel="noreferrer" className="hidden rounded-full px-3.5 py-2 text-sm font-semibold sm:inline-block" style={{ color: primary, border: `1px solid ${primary}` }}>
              WhatsApp
            </a>
          )}
          {onAccountClick && (
            <button
              onClick={onAccountClick}
              className="rounded-full px-3.5 py-2 text-sm font-semibold"
              style={{ color: primary, border: `1px solid ${primary}` }}
            >
              {accountName ? `👤 ${accountName}` : "Log in"}
            </button>
          )}
          {interactive && (
            <button
              onClick={onCartClick}
              className="relative flex items-center gap-1.5 rounded-full px-4 py-2 text-sm font-semibold text-white"
              style={{ backgroundColor: primary }}
            >
              🛒 Cart
              {cartCount > 0 && (
                <span className="ml-0.5 grid h-5 min-w-5 place-items-center rounded-full bg-white px-1 text-xs font-bold" style={{ color: primary }}>
                  {cartCount}
                </span>
              )}
            </button>
          )}
        </div>
      </header>

      <div id="top" />
      {visibleWithIdx.map(({ s, idx }, i) => {
        const view = (
          <SectionView
            key={i}
            section={s}
            sc={resolveSectionScheme(config, s)}
            ds={ds}
            products={productsFor(s, products)}
            biz={biz}
            primary={primary}
            accent={accent}
            wa={wa}
            style={style}
            onProductClick={onProductClick}
            interactive={interactive}
            ratings={ratings}
            categoryOrder={categoryOrder}
            editorPreview={editorPreview}
            googleReviews={googleReviews}
            reviewsSummary={reviewsSummary}
            razorpaySecure={razorpaySecure}
          />
        );
        // Editor preview ONLY: wrap so the assistant can locate + pulse the section it
        // changed. The published storefront (editorPreview=false) returns the section
        // BARE — same element, props and key as before → DOM byte-identical. (Verified:
        // only the editor's inline preview passes editorPreview; StorefrontApp and
        // /website/preview do not.)
        return editorPreview ? (
          <div key={i} data-ss-edit-idx={idx}>{view}</div>
        ) : (
          view
        );
      })}

      {/* Google reviews (Reviews pillar — approved customer reviews). DEDUP: when a
          google-reviews SECTION is present the owner controls this content there, so
          the legacy auto-band is suppressed (else it'd duplicate). Legacy sites have
          no such section → the band renders exactly as before (byte-identical). */}
      {googleReviews && googleReviews.length > 0 && !hasGoogleReviewsSection && (
        <section className="px-6 py-16" style={{ backgroundColor: bandBg(style) }}>
          <div className="mx-auto max-w-5xl">
            <h2 className="text-center text-2xl font-bold" style={{ color: "#1f2937" }}>What our customers say</h2>
            <div className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {googleReviews.slice(0, 6).map((r) => (
                <figure key={r.id} className="rounded-2xl bg-white p-5 shadow-sm" style={{ border: "1px solid #eef2f7" }}>
                  <Stars value={r.rating} size={16} />
                  <blockquote className="mt-3 text-sm leading-relaxed" style={{ color: "#475569" }}>&ldquo;{r.review_text}&rdquo;</blockquote>
                </figure>
              ))}
            </div>
          </div>
        </section>
      )}

      {/* Footer */}
      <footer className="px-5 py-10 text-center text-sm" style={{ backgroundColor: "#0b1020", color: "#94a3b8" }}>
        <div className="font-semibold text-white">{biz.name}</div>
        {biz.address && <div className="mt-1">{biz.address}</div>}
        {biz.phone && <div className="mt-1">{biz.phone}</div>}
        <div className="mt-4 text-xs opacity-70">Powered by SmartSeller</div>
      </footer>

      {/* Floating WhatsApp button — theme-driven, rendered once, storefront-wide.
          Default OFF (freeze-safe); position:fixed, so it's skipped in the editor's
          inline preview box (it would escape to the viewport there). */}
      {!editorPreview && <FloatingWhatsApp theme={config.theme} biz={biz} />}
    </div>
  );
}

// SectionPreview renders exactly ONE section through the SAME SectionView the storefront
// uses — the add-section drawer's live, themed, 0-token mini-render (data→DOM, no LLM).
// It recomputes ds/style/scheme/primary/accent/wa PRECISELY as SiteRenderer's map() call
// site above, but emits NO header/footer/FontLoader/announcement and suppresses the
// section anchor id (so N inert preview cards never collide ids). PURELY ADDITIVE: it
// only adds this export + one optional, default-false `anchorless` prop on SectionView,
// so every published storefront render stays byte-identical.
export function SectionPreview({
  config,
  section,
  products,
}: {
  config: WebsiteConfig;
  section: WebsiteSection;
  products: Product[];
}) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#7b42e5";
  const ds = designSystem(config.theme);
  const style = templateStyle(config.template);
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);
  // Preview-only product resolution: services/gallery presets carry no product_ids, so
  // productsFor() would return [] and the drawer card would render empty. In the preview
  // ONLY, fall back to the products the drawer passes (the real catalogue or SAMPLE_PRODUCTS)
  // so these commerce cards show a real grid. The live storefront still shows nothing for a
  // section with no product_ids (productsFor unchanged) — this branch never runs there.
  const picked = productsFor(section, products);
  const previewProducts =
    picked.length === 0 && (section.type === "services" || section.type === "gallery")
      ? products.slice(0, 6)
      : picked;
  return (
    <SectionView
      section={section}
      sc={resolveSectionScheme(config, section)}
      ds={ds}
      products={previewProducts}
      biz={biz}
      primary={primary}
      accent={accent}
      wa={wa}
      style={style}
      interactive={false}
      editorPreview
      anchorless
    />
  );
}

function SectionView({
  section,
  sc,
  ds,
  products,
  biz,
  primary,
  accent,
  wa,
  style,
  onProductClick,
  interactive,
  ratings,
  categoryOrder,
  editorPreview,
  googleReviews,
  reviewsSummary,
  razorpaySecure,
  anchorless,
}: {
  section: WebsiteSection;
  sc: WebsiteScheme | null;
  ds: DesignSystem;
  products: Product[];
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  wa: string | null;
  style: TemplateStyle;
  onProductClick?: (p: Product) => void;
  interactive: boolean;
  ratings?: Record<string, ProductRating>;
  categoryOrder?: string[];
  editorPreview: boolean;
  googleReviews?: ReputationResponse[];
  reviewsSummary?: { avg: number; count: number } | null;
  razorpaySecure?: boolean;
  // anchorless is set ONLY by the add-drawer preview (SectionPreview): it suppresses the
  // nav-anchor id so N inert preview cards never collide ids with each other or the live
  // preview. Absent/false everywhere else ⇒ today's exact render (byte-identical).
  anchorless?: boolean;
}) {
  const anchor = anchorless ? undefined : sectionAnchor(section.type);
  const C = colorFns(sc, primary, accent);
  const maxW = ds.maxW ? { maxWidth: ds.maxW } : undefined;
  const mediaRadius = ds.radius ? { borderRadius: ds.radius } : undefined;
  const bodyStyle = scaleBody("text-base", ds.bodyScale);

  // New-type section library (S4 India-P0 + S6 personality/proof): dispatched to their
  // own renderers in sections.tsx. A legacy config never carries these types, so this
  // branch never fires for one (byte-identity preserved for the legacy 7).
  if (NEW_SECTION_TYPES.has(section.type)) {
    const np: SectionRenderProps = { section, sc, ds, primary, accent, style, biz, editorPreview, googleReviews, reviewsSummary, razorpaySecure };
    return <>{renderNewSection(section.type, np)}</>;
  }

  switch (section.type) {
    case "hero":
      return <Hero section={section} sc={sc} ds={ds} C={C} biz={biz} primary={primary} accent={accent} style={style} />;

    case "services":
      return (
        <section id={anchor} className="px-6 py-16" style={wrapStyle(sc, ds)}>
          <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
          <ProductGrid products={products} style={style} primary={primary} interactive={interactive} onProductClick={onProductClick} ratings={ratings} categoryOrder={categoryOrder} sc={sc} ds={ds} />
        </section>
      );

    case "gallery": {
      // S6 §8 upgrade (ADDITIVE): aspect/columns overrides + optional own-image blocks.
      // FREEZE-SAFE — when none of these are set the legacy grid below renders (the
      // upgraded path is not entered), so a gallery with no new settings is byte-identical.
      const gset = (section.settings ?? {}) as Record<string, unknown>;
      const aspectSet = typeof gset.aspect === "string" ? gset.aspect : "";
      const columnsSet = typeof gset.columns === "string" ? gset.columns : "";
      const imageBlocks = (section.blocks ?? []).filter((b) => b.type === "image");
      const upgraded = (aspectSet !== "" && aspectSet !== "square") || (columnsSet !== "" && columnsSet !== "auto") || imageBlocks.length > 0;

      if (!upgraded) {
        return (
          <section id={anchor} className="px-6 py-16" style={wrapStyle(sc, ds, bandBg(style))}>
            <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
            <div className="mx-auto mt-10 grid max-w-5xl grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4" style={maxW}>
              {products.filter((p) => p.image_url).map((p) => (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  key={p.id}
                  src={p.image_url}
                  alt={p.name}
                  onClick={() => interactive && onProductClick?.(p)}
                  className={`aspect-square w-full object-cover ${style.radius} ${interactive ? "cursor-pointer transition-transform hover:scale-[1.02]" : ""}`}
                  style={mediaRadius}
                />
              ))}
            </div>
          </section>
        );
      }

      // Upgraded: own-image blocks first (focal), then product images, one grid, lazy.
      const aspectClass = GALLERY_ASPECT[aspectSet] ?? "aspect-square";
      const colsClass = GALLERY_COLS[columnsSet] ?? "grid-cols-2 sm:grid-cols-3 lg:grid-cols-4";
      const ownImages = imageBlocks
        .map((b) => {
          const bs = (b.settings ?? {}) as Record<string, unknown>;
          const im = resolveImageValue(bs.image);
          return { url: im.url, pos: im.pos, caption: typeof bs.caption === "string" ? bs.caption : "" };
        })
        .filter((im) => im.url);
      return (
        <section id={anchor} className="px-6 py-16" style={wrapStyle(sc, ds, bandBg(style))}>
          <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
          <div className={`mx-auto mt-10 grid max-w-5xl gap-3 ${colsClass}`} style={maxW}>
            {ownImages.map((im, i) => (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                key={`b${i}`}
                src={im.url}
                alt={im.caption}
                loading="lazy"
                className={`${aspectClass} w-full object-cover ${style.radius}`}
                style={{ ...mediaRadius, ...(im.pos ? { objectPosition: im.pos } : {}) }}
              />
            ))}
            {products.filter((p) => p.image_url).map((p) => (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                key={p.id}
                src={p.image_url}
                alt={p.name}
                loading="lazy"
                onClick={() => interactive && onProductClick?.(p)}
                className={`${aspectClass} w-full object-cover ${style.radius} ${interactive ? "cursor-pointer transition-transform hover:scale-[1.02]" : ""}`}
                style={mediaRadius}
              />
            ))}
          </div>
        </section>
      );
    }

    case "about":
      if (section.image) {
        return (
          <section id={anchor} className="px-6 py-16" style={wrapStyle(sc, ds)}>
            <div className="mx-auto grid max-w-5xl items-center gap-8 md:grid-cols-2" style={maxW}>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={section.image} alt={section.heading || "About"} className={`aspect-[4/3] w-full object-cover ${style.radius}`} style={mediaRadius} />
              <div>
                <h2 className={style.heading} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(style.heading, ds.headingScale) }}>{section.heading || "About us"}</h2>
                {style.rule && <div className="mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: C.accent(accent) }} />}
                <p className="mt-5 whitespace-pre-line text-base leading-relaxed" style={{ color: C.text("#4b5563"), ...bodyStyle }}>{section.body || biz.about}</p>
              </div>
            </div>
          </section>
        );
      }
      return (
        <section id={anchor} className="px-6 py-16" style={wrapStyle(sc, ds)}>
          <div className="mx-auto max-w-3xl text-center">
            <SectionHeading heading={section.heading || "About us"} C={C} ds={ds} accent={accent} style={style} />
            <p className="mt-6 whitespace-pre-line text-base leading-relaxed" style={{ color: C.text("#4b5563"), ...bodyStyle }}>{section.body || biz.about}</p>
          </div>
        </section>
      );

    case "testimonials":
      return (
        <section className="px-6 py-16" style={wrapStyle(sc, ds, bandBg(style))}>
          <SectionHeading heading={section.heading || "What our customers say"} C={C} ds={ds} accent={accent} style={style} />
          <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-3" style={maxW}>
            {(section.items || []).map((it, i) => (
              <div key={i} className={`bg-white p-6 shadow-sm ${style.radius}`} style={{ backgroundColor: C.bg(), border: `${ds.border ?? "1px"} solid ${C.border("#eee")}`, boxShadow: ds.shadow, ...mediaRadius }}>
                <p className="text-sm italic leading-relaxed" style={{ color: C.text("#374151") }}>“{it.body}”</p>
                {it.author && <p className="mt-3 text-sm font-semibold" style={{ color: C.btn(primary) }}>— {it.author}</p>}
              </div>
            ))}
          </div>
        </section>
      );

    case "contact":
      return (
        <section id={anchor} className="px-6 py-16" style={wrapStyle(sc, ds)}>
          <div className="mx-auto max-w-xl text-center">
            <SectionHeading heading={section.heading || "Get in touch"} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
            <div className="mt-8 space-y-2 text-base" style={{ color: C.text("#4b5563") }}>
              {biz.phone && <div>📞 {biz.phone}</div>}
              {biz.email && <div>✉️ {biz.email}</div>}
              {biz.address && <div>📍 {biz.address}</div>}
              {biz.hours && <div>🕒 {biz.hours}</div>}
            </div>
            {wa && (
              <a href={wa} target="_blank" rel="noreferrer" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white" style={{ backgroundColor: C.btn(primary), color: sc ? "var(--on-btn)" : undefined }}>
                Message us on WhatsApp
              </a>
            )}
          </div>
        </section>
      );

    case "cta": {
      // CTA keeps a full brand gradient (button → accent under a scheme). On-gradient
      // text stays forced-light (guaranteed contrast); the button follows the scheme.
      const g1 = sc ? sc.button : primary;
      const g2 = sc ? sc.accent : accent;
      return (
        <section className="px-6 py-16 text-center text-white" style={{ ...(sc ? schemeVars(sc) : {}), ["--btn" as string]: g1, ["--accent" as string]: g2, background: "linear-gradient(135deg, var(--btn), var(--accent))", ...(ds.space ? { paddingTop: ds.space, paddingBottom: ds.space } : {}) } as CSSProperties}>
          <h2 className="mx-auto max-w-2xl text-3xl font-bold" style={{ fontFamily: ds.headingFont, ...scaleHeading("text-3xl", ds.headingScale) }}>{section.heading}</h2>
          <a href="#shop" className="mt-6 inline-block rounded-full bg-white px-7 py-3.5 text-base font-semibold" style={{ color: C.btn(primary) }}>
            {section.cta || "Shop now"}
          </a>
        </section>
      );
    }

    default:
      return null;
  }
}

// Hero renders one of the template hero variants (centered / split / editorial /
// compact / banner). Colour comes from the section scheme (or the legacy literals);
// image heroes force light text over a dark scrim (guaranteed contrast, both paths).
function Hero({
  section,
  sc,
  ds,
  C,
  biz,
  primary,
  accent,
  style,
}: {
  section: WebsiteSection;
  sc: WebsiteScheme | null;
  ds: DesignSystem;
  C: ColorFns;
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  style: TemplateStyle;
}) {
  const heading = section.heading || biz.name;
  const cta = section.cta || "Shop now";
  const btnHex = sc ? sc.button : primary;
  const accHex = sc ? sc.accent : accent;
  const vars = sc ? schemeVars(sc) : undefined;
  const pad = ds.space ? { paddingTop: ds.space, paddingBottom: ds.space } : undefined;
  const titleFont = ds.headingFont ? { fontFamily: ds.headingFont } : undefined;
  const titleScale = scaleHeading(style.heroTitle, ds.headingScale);
  const subStyle = scaleBody("text-lg", ds.bodyScale);
  const linkBtn = C.btn(primary);
  // Hero CTA links keep the `text-white` class on the legacy path (no added inline
  // colour → byte-identical); a scheme supplies the on-button ink.
  const linkOn = sc ? "var(--on-btn)" : undefined;

  // ── S4 §8 hero extras (all additive; every absent/"auto"/undefined value inherits
  // today's render, so a legacy hero — nil settings — is byte-identical) ──
  const hs = (section.settings ?? {}) as Record<string, unknown>;
  const layoutSetting = typeof hs.layout === "string" ? hs.layout : "";
  // Chosen layout overrides the template's hero variant; "auto"/absent inherits it.
  const effHero = layoutSetting && layoutSetting !== "auto" ? layoutSetting : style.hero;
  // Overlay scrim: driven by the setting when present, else today's fixed literals.
  const overlayRaw = typeof hs.overlay === "number" ? hs.overlay : undefined;
  const scrim = (dflt: number) => `rgba(0,0,0,${overlayRaw != null ? overlayRaw / 100 : dflt})`;
  // Focal point rides the typed image value (settings.image), falling back to the
  // flat section.image string; no focal ⇒ no object-position emitted (byte-identical).
  const heroImg = resolveImageValue(hs.image, section.image);
  const imgPos: CSSProperties | undefined = heroImg.pos ? { objectPosition: heroImg.pos } : undefined;
  const alignSetting = typeof hs.content_align === "string" ? hs.content_align : "";
  const alignStyle: CSSProperties | undefined = alignSetting === "left" ? { textAlign: "left" } : alignSetting === "center" ? { textAlign: "center" } : undefined;

  if (effHero === "split") {
    return (
      <section className="grid items-center gap-8 px-6 py-16 md:grid-cols-2 md:py-24" style={{ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, ["--hg1" as string]: hexA(btnHex, "0a"), ["--hg2" as string]: hexA(accHex, "14"), background: "linear-gradient(135deg, var(--hg1), var(--hg2))", ...pad } as CSSProperties}>
        <div className="text-left" style={alignStyle}>
          <h1 className={style.heroTitle} style={{ color: C.heading("#0b1020"), ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mt-4 max-w-md text-lg" style={{ color: C.text("#4b5563"), ...subStyle }}>{section.subheading}</p>}
          <a href="#shop" className="mt-7 inline-block rounded-lg px-7 py-3.5 text-base font-bold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
        </div>
        <div className="hidden md:block">
          {heroImg.url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={heroImg.url} alt="" className="aspect-[4/3] w-full rounded-2xl object-cover shadow-xl" style={{ ...(ds.radius ? { borderRadius: ds.radius } : {}), ...imgPos }} />
          ) : (
            <div className="aspect-[4/3] w-full rounded-2xl shadow-xl" style={{ background: "linear-gradient(135deg, var(--btn), var(--accent))", ...(ds.radius ? { borderRadius: ds.radius } : {}) }} />
          )}
        </div>
      </section>
    );
  }

  if (effHero === "banner") {
    // Image banner = forced light over a dark scrim (overlay-driven). The no-image
    // banner takes the brand gradient + scheme-aware button colour.
    return (
      <section className="relative px-6 py-28 text-center text-white sm:py-36" style={heroImg.url ? (pad ?? undefined) : ({ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, background: "linear-gradient(135deg, var(--btn), var(--accent))", ...pad } as CSSProperties)}>
        {heroImg.url ? (
          <>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={heroImg.url} alt="" className="absolute inset-0 h-full w-full object-cover" style={imgPos} />
            <div className="absolute inset-0" style={{ backgroundColor: scrim(0.5) }} />
          </>
        ) : (
          <div className="absolute inset-0 opacity-20" style={{ backgroundImage: "radial-gradient(circle at 20% 30%, #fff 0, transparent 35%), radial-gradient(circle at 80% 70%, #fff 0, transparent 30%)" }} />
        )}
        <div className="relative" style={alignStyle}>
          <h1 className={`mx-auto max-w-4xl ${style.heroTitle}`} style={{ ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg text-white/90">{section.subheading}</p>}
          <a href="#shop" className="mt-8 inline-block rounded-xl bg-white px-8 py-3.5 text-base font-bold shadow-lg transition-transform hover:scale-105" style={{ color: heroImg.url ? primary : linkBtn }}>{cta}</a>
        </div>
      </section>
    );
  }

  if (effHero === "editorial") {
    return (
      <section className="px-6 py-28 text-center" style={{ ...(sc ? { ...vars, backgroundColor: "var(--bg)", color: "var(--text)" } : { backgroundColor: "#ffffff" }), ...pad, ...alignStyle }}>
        {biz.tagline && <div className="text-xs uppercase tracking-[0.3em]" style={{ color: C.accent(accent) }}>{biz.tagline}</div>}
        <h1 className={`mx-auto mt-5 max-w-3xl ${style.heroTitle}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
        <div className="mx-auto mt-6 h-px w-20" style={{ backgroundColor: C.accent(accent) }} />
        {section.subheading && <p className="mx-auto mt-6 max-w-xl text-lg" style={{ color: C.text("#6b7280"), ...subStyle }}>{section.subheading}</p>}
        <a href="#shop" className="mt-9 inline-block px-9 py-3.5 text-sm font-medium uppercase tracking-widest text-white transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
      </section>
    );
  }

  if (effHero === "compact") {
    return (
      <section className="px-6 py-16 text-center" style={{ ...wrapStyle(sc, ds), ...alignStyle }}>
        <h1 className={`mx-auto max-w-2xl ${style.heroTitle}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
        {section.subheading && <p className="mx-auto mt-3 max-w-lg text-base" style={{ color: C.text("#6b7280"), ...scaleBody("text-base", ds.bodyScale) }}>{section.subheading}</p>}
        <a href="#shop" className="mt-6 inline-block rounded-full px-6 py-3 text-sm font-semibold text-white transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
      </section>
    );
  }

  // centered (classic default)
  if (heroImg.url) {
    return (
      <section className="relative px-6 py-24 text-center sm:py-28" style={{ overflow: "hidden", ...pad }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={heroImg.url} alt="" className="absolute inset-0 h-full w-full object-cover" style={imgPos} />
        <div className="absolute inset-0" style={{ backgroundColor: scrim(0.45) }} />
        <div className="relative" style={alignStyle}>
          <h1 className={`mx-auto max-w-3xl ${style.heroTitle}`} style={{ color: "#fff", ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: "rgba(255,255,255,0.9)" }}>{section.subheading}</p>}
          <a href="#shop" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
        </div>
      </section>
    );
  }
  return (
    <section className="px-6 py-20 text-center" style={{ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, ["--hg1" as string]: hexA(btnHex, "14"), ["--hg2" as string]: hexA(accHex, "22"), background: "linear-gradient(135deg, var(--hg1), var(--hg2))", ...pad, ...alignStyle } as CSSProperties}>
      <h1 className={`mx-auto max-w-3xl ${style.heroTitle}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
      {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: C.text("#4b5563"), ...subStyle }}>{section.subheading}</p>}
      <a href="#shop" className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
    </section>
  );
}

function SectionHeading({ heading, subheading, C, ds, accent, style }: { heading?: string; subheading?: string; C: ColorFns; ds: DesignSystem; accent: string; style: TemplateStyle }) {
  if (!heading && !subheading) return null;
  return (
    <div className="text-center">
      {heading && <h2 className={style.heading} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(style.heading, ds.headingScale) }}>{heading}</h2>}
      {style.rule && <div className="mx-auto mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: C.accent(accent) }} />}
      {subheading && <p className="mx-auto mt-4 max-w-xl text-base" style={{ color: C.text("#6b7280"), ...scaleBody("text-base", ds.bodyScale) }}>{subheading}</p>}
    </div>
  );
}
