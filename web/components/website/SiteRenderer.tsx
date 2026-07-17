import type { CSSProperties, ReactNode } from "react";
import Link from "next/link";
import { type Product, type ProductRating, type ReputationResponse, type WebsiteConfig, type WebsitePage, type WebsiteScheme, type WebsiteSection, type WebsiteTheme } from "@/lib/api";
import { templateStyle, heroTitleClass, headingClass, sectionRhythmClass, type TemplateStyle, type CardVariant } from "@/components/website/templateStyles";
import { colorFns, designSystem, resolveImageValue, resolveSectionScheme, scaleBody, scaleHeading, schemeVars, type ColorFns, type DesignSystem } from "@/components/website/scheme";
import ProductGrid from "@/components/website/ProductGrid";
import ProductCard from "@/components/website/ProductCard";
import Stars from "@/components/website/Stars";
import StoreMobileNav from "@/components/website/StoreMobileNav";
import { FloatingWhatsApp, renderNewSection, NEW_SECTION_TYPES, SnapCarousel, type SectionRenderProps } from "@/components/website/sections";

// IMAGE_ASPECT_CLASS maps the services `image_aspect` enum (WEBSITE_SECTION_OPTIONS_SPEC
// §4.1) to a tailwind aspect class fed to ProductCard. "auto"/"" → undefined (each card
// variant keeps its baked aspect = byte-identical). `wide` is deliberately excluded (a
// 16:9 card reads as a banner). `portrait` = 3:4, `landscape` = 4:3.
const IMAGE_ASPECT_CLASS: Record<string, string> = {
  square: "aspect-square",
  portrait: "aspect-[3/4]",
  landscape: "aspect-[4/3]",
};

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
  // productHref: LIVE store only — a product's /p/<handle> path. When set, product cards
  // and gallery images become real <Link>s (crawlable, middle-clickable) INSTEAD of the
  // modal; absent = the editor/preview modal path (byte-identical to today).
  productHref?: (p: Product) => string | undefined;
  onCartClick?: () => void;
  cartCount?: number;
  interactive?: boolean; // true on the live storefront; false in the editor preview
  onAccountClick?: () => void; // storefront only (not the editor preview) — opens the account panel
  accountName?: string; // first name when logged in, else empty (shows "Log in")
  // onHome (default true): false on product/extra pages → the logo links home, section
  // anchors become absolute, page links show. basePath = "" on the store subdomain,
  // "/storefront/<slug>" in path-based dev. With no pages + onHome the header/footer are
  // byte-identical to the legacy render.
  onHome?: boolean;
  basePath?: string;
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

// ABOUT_RATIO maps the about `ratio` enum (WEBSITE_SECTION_OPTIONS_SPEC §4.5) to a
// tailwind aspect class. "4-3"/"" → aspect-[4/3] (today = byte-identical); the rest are
// the shared ratioOptions vocabulary (1-1 · 16-9 · 3-4).
const ABOUT_RATIO: Record<string, string> = { "4-3": "aspect-[4/3]", "1-1": "aspect-square", "16-9": "aspect-[16/9]", "3-4": "aspect-[3/4]" };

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

// HAIRLINE — the faint neutral 1px chrome border the v2 refresh uses (section dividers +
// the hero panel edge). Colour-neutral ink (not a scheme/raw brand colour), matching the
// file's existing literal-neutral chrome (e.g. the #eee header border).
const HAIRLINE = "1px solid rgba(17,24,39,0.08)";

// withDivider adds a hairline top border to a content-section wrapper style when the v2
// descriptor sets `divider` (editorial polish between sections). When unset it returns
// the base style UNCHANGED (same reference / undefined), so a legacy render is byte-
// identical.
function withDivider(base: CSSProperties | undefined, style: TemplateStyle): CSSProperties | undefined {
  if (!style.divider) return base;
  return { ...(base ?? {}), borderTop: HAIRLINE };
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

// pageUrl → the storefront path for a standalone page. Policy pages live under
// /policies/<handle> (Shopify convention); other pages at /<handle>. basePath is "" on
// the store subdomain, "/storefront/<slug>" in path-based dev.
function pageUrl(p: WebsitePage, basePath = ""): string {
  return `${basePath}${p.kind === "policy" ? `/policies/${p.handle}` : `/${p.handle}`}`;
}

// buildNavLinks computes the header/mobile nav: home section anchors (absolute off-home)
// + in-header page links (a page WINS over a same-named home section for About/Contact).
// With NO pages + onHome this is byte-identical to the legacy nav
// (#shop/#gallery/#about/#contact, same order).
function buildNavLinks(config: WebsiteConfig, onHome: boolean, basePath = ""): { label: string; href: string }[] {
  const visible = (config.sections || []).filter((s) => s.visible !== false);
  const pages = config.pages || [];
  const headerHandles = new Set(pages.filter((p) => p.nav?.in_header).map((p) => p.handle));
  const anchorPrefix = onHome ? "" : `${basePath}/`;
  const links: { label: string; href: string }[] = [];
  const anchor = (present: boolean, id: string, label: string) => {
    if (present && !headerHandles.has(id)) links.push({ label, href: `${anchorPrefix}#${id}` });
  };
  anchor(visible.some((s) => s.type === "services"), "shop", "Shop");
  anchor(visible.some((s) => s.type === "gallery"), "gallery", "Gallery");
  anchor(visible.some((s) => s.type === "about"), "about", "About");
  anchor(visible.some((s) => s.type === "contact"), "contact", "Contact");
  const pageLinks = pages
    .filter((p) => p.nav?.in_header)
    .sort((a, b) => (a.nav?.order ?? 0) - (b.nav?.order ?? 0))
    .map((p) => ({ label: p.title || p.handle, href: pageUrl(p, basePath) }));
  return [...links, ...pageLinks];
}

// StoreHeader — the shared, sticky store chrome header. EXTRACTED verbatim from the
// legacy SiteRenderer render: with onHome + no pages its DOM is byte-identical (logo →
// #top, the same nav anchors, no hamburger). Off-home the logo links home; a mobile
// hamburger appears ONLY when the site has standalone pages (legacy mobile untouched).
function StoreHeader({
  biz, primary, style, ds, wa, navLinks, onHome, basePath = "", interactive, onCartClick, cartCount = 0, onAccountClick, accountName, hasPages,
}: {
  biz: WebsiteConfig["business"]; primary: string; style: TemplateStyle; ds: DesignSystem; wa: string | null;
  navLinks: { label: string; href: string }[]; onHome: boolean; basePath?: string; interactive?: boolean;
  onCartClick?: () => void; cartCount?: number; onAccountClick?: () => void; accountName?: string; hasPages: boolean;
}) {
  const navClass = style.uppercaseNav ? "text-xs font-semibold uppercase tracking-wider" : "text-sm font-medium";
  const homeHref = onHome ? "#top" : basePath || "/";
  // The EXACT legacy wordmark class string (byte-identical on a no-pages site).
  const logoCls = `text-lg font-extrabold tracking-tight ${style.uppercaseNav ? "uppercase tracking-[0.15em]" : ""}`;
  return (
    <header
      className="sticky top-0 z-20 flex items-center justify-between gap-4 px-5 py-3.5 backdrop-blur"
      style={{ backgroundColor: "rgba(255,255,255,0.9)", borderBottom: "1px solid #eee" }}
    >
      <a
        href={homeHref}
        // min-w-0 truncate is applied ALWAYS: a long business name (with the cart button)
        // could overflow a 320px header even on a no-pages store. For a short name that
        // fits, truncate is a no-op (no ellipsis/wrap) → visually unchanged; for a long
        // one it shrinks instead of forcing an h-scroll at 320px.
        className={`${logoCls} min-w-0 truncate`}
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
          <a href={wa} target="_blank" rel="noreferrer" className="hidden items-center rounded-full px-3.5 py-2 text-sm font-semibold sm:inline-flex" style={{ color: primary, border: `1px solid ${primary}`, minHeight: 44 }}>
            WhatsApp
          </a>
        )}
        {onAccountClick && (
          <button
            onClick={onAccountClick}
            className="inline-flex items-center justify-center rounded-full px-3.5 py-2 text-sm font-semibold"
            style={{ color: primary, border: `1px solid ${primary}`, minHeight: 44 }}
          >
            {accountName ? `👤 ${accountName}` : "Log in"}
          </button>
        )}
        {interactive && (
          <button
            onClick={onCartClick}
            className="relative flex items-center gap-1.5 rounded-full px-4 py-2 text-sm font-semibold text-white"
            style={{ backgroundColor: primary, minHeight: 44 }}
          >
            🛒 Cart
            {cartCount > 0 && (
              <span className="ml-0.5 grid h-5 min-w-5 place-items-center rounded-full bg-white px-1 text-xs font-bold" style={{ color: primary }}>
                {cartCount}
              </span>
            )}
          </button>
        )}
        {/* Mobile nav sheet — ONLY when the site has standalone pages, so a legacy site's
            mobile header stays byte-identical (the "no mobile nav" gap is a separate follow-up). */}
        {hasPages && <StoreMobileNav links={navLinks} primary={primary} storeName={biz.name} />}
      </div>
    </header>
  );
}

// footerLink — one footer column link (Next <Link> so in-store nav is instant).
function FooterLink({ href, children }: { href: string; children: ReactNode }) {
  return <Link href={href} className="block py-1 transition-opacity hover:opacity-100" style={{ opacity: 0.8 }}>{children}</Link>;
}

// StoreFooter — the shared footer. With NO pages it is byte-identical to the legacy
// centred footer (name/address/phone + "Powered by SmartSeller", the operator-identity
// line). When the site has standalone pages it expands to Shopify-style columns (Shop /
// Pages / Policies / Contact) and keeps the "Powered by SmartSeller" line.
function StoreFooter({ config, biz, basePath = "", onHome }: { config: WebsiteConfig; biz: WebsiteConfig["business"]; basePath?: string; onHome: boolean }) {
  const pages = config.pages || [];
  if (pages.length === 0) {
    // Legacy footer — preserved EXACTLY (byte-identical when pages==0).
    return (
      <footer className="px-5 py-10 text-center text-sm" style={{ backgroundColor: "#0b1020", color: "#94a3b8" }}>
        <div className="font-semibold text-white">{biz.name}</div>
        {biz.address && <div className="mt-1">{biz.address}</div>}
        {biz.phone && <div className="mt-1">{biz.phone}</div>}
        <div className="mt-4 text-xs opacity-70">Powered by SmartSeller</div>
      </footer>
    );
  }
  const anchorPrefix = onHome ? "" : `${basePath}/`;
  const contentPages = pages.filter((p) => p.kind !== "policy");
  const policyPages = pages.filter((p) => p.kind === "policy");
  const hasServices = (config.sections || []).some((s) => s.visible !== false && s.type === "services");
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}!`);
  const Col = ({ title, children }: { title: string; children: ReactNode }) => (
    <div>
      <div className="text-xs font-bold uppercase tracking-wider text-white/90">{title}</div>
      <div className="mt-3 space-y-0.5 text-sm">{children}</div>
    </div>
  );
  return (
    <footer className="px-6 py-12 text-sm" style={{ backgroundColor: "#0b1020", color: "#94a3b8" }}>
      <div className="mx-auto max-w-5xl">
        <div className="grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
          <Col title="Shop">
            <FooterLink href={basePath || "/"}>Home</FooterLink>
            {hasServices && <FooterLink href={`${anchorPrefix}#shop`}>All products</FooterLink>}
          </Col>
          {contentPages.length > 0 && (
            <Col title="Pages">
              {contentPages.map((p) => <FooterLink key={p.handle} href={pageUrl(p, basePath)}>{p.title || p.handle}</FooterLink>)}
            </Col>
          )}
          {policyPages.length > 0 && (
            <Col title="Policies">
              {policyPages.map((p) => <FooterLink key={p.handle} href={pageUrl(p, basePath)}>{p.title || p.handle}</FooterLink>)}
            </Col>
          )}
          <Col title="Contact">
            {biz.phone && <div className="py-1" style={{ opacity: 0.8 }}>{biz.phone}</div>}
            {biz.email && <div className="py-1" style={{ opacity: 0.8 }}>{biz.email}</div>}
            {biz.address && <div className="py-1" style={{ opacity: 0.8 }}>{biz.address}</div>}
            {wa && <a href={wa} target="_blank" rel="noreferrer" className="block py-1 font-semibold text-white/90">Chat on WhatsApp</a>}
          </Col>
        </div>
        <div className="mt-10 border-t border-white/10 pt-6 text-center">
          <div className="font-semibold text-white">{biz.name}</div>
          <div className="mt-3 text-xs opacity-70">Powered by SmartSeller</div>
        </div>
      </div>
    </footer>
  );
}

// SharedSectionProps are the values every SectionView needs, computed ONCE per render.
interface SharedSectionProps {
  config: WebsiteConfig; ds: DesignSystem; style: TemplateStyle; biz: WebsiteConfig["business"];
  primary: string; accent: string; wa: string | null; products: Product[];
  onProductClick?: (p: Product) => void; productHref?: (p: Product) => string | undefined;
  interactive: boolean; ratings?: Record<string, ProductRating>; categoryOrder?: string[];
  editorPreview: boolean; googleReviews?: ReputationResponse[]; reviewsSummary?: { avg: number; count: number } | null; razorpaySecure?: boolean;
  // anchorPrefix prefixes in-section nav anchors (#shop on hero/cta). "" on Home (→ "#shop",
  // byte-identical); "<basePath>/" off-home so a page's CTA scrolls to the HOME shop section
  // (/#shop) instead of a dead in-page anchor. Mirrors buildNavLinks' anchorPrefix.
  anchorPrefix: string;
}

// renderSections maps a section array → SectionView nodes, reproducing the legacy Home
// render EXACTLY (same key = filtered index, same data-ss-edit-idx = original index only
// in the editor preview). Shared by Home AND every S9 standalone page, so all pages draw
// through one code path. Exported so StorefrontApp renders extra pages with it.
export function renderSections(sections: WebsiteSection[], shared: SharedSectionProps): ReactNode[] {
  const visibleWithIdx: { s: WebsiteSection; idx: number }[] = [];
  (sections || []).forEach((s, idx) => { if (s.visible !== false) visibleWithIdx.push({ s, idx }); });
  return visibleWithIdx.map(({ s, idx }, i) => {
    const view = (
      <SectionView
        key={i}
        section={s}
        sc={resolveSectionScheme(shared.config, s)}
        ds={shared.ds}
        products={productsFor(s, shared.products)}
        biz={shared.biz}
        primary={shared.primary}
        accent={shared.accent}
        wa={shared.wa}
        style={shared.style}
        onProductClick={shared.onProductClick}
        productHref={shared.productHref}
        interactive={shared.interactive}
        ratings={shared.ratings}
        categoryOrder={shared.categoryOrder}
        editorPreview={shared.editorPreview}
        googleReviews={shared.googleReviews}
        reviewsSummary={shared.reviewsSummary}
        razorpaySecure={shared.razorpaySecure}
        anchorPrefix={shared.anchorPrefix}
      />
    );
    return shared.editorPreview ? <div key={i} data-ss-edit-idx={idx}>{view}</div> : view;
  });
}

// StoreChrome is the shared store shell: root + fonts + announcement + StoreHeader +
// children (the page body) + StoreFooter + floating WhatsApp. Home renders its sections
// as children; product + extra pages render their own body. Computing primary/accent/
// nav/root style here (once) means every page shares identical chrome. Exported so
// StorefrontApp can wrap product/extra pages in the SAME chrome.
export function StoreChrome({
  config, onHome = true, basePath, editorPreview = false, children,
  onCartClick, cartCount = 0, interactive = false, onAccountClick, accountName,
}: { config: WebsiteConfig; onHome?: boolean; basePath?: string; editorPreview?: boolean; children: ReactNode } & Pick<StoreHandlers, "onCartClick" | "cartCount" | "interactive" | "onAccountClick" | "accountName">) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#7b42e5";
  const font = config.theme?.font || "Inter";
  const ds = designSystem(config.theme);
  const style = templateStyle(config.template, config.theme?.template_version);
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);
  const navLinks = buildNavLinks(config, onHome, basePath ?? "");
  const hasPages = (config.pages?.length ?? 0) > 0;

  const rootStyle = {
    ["--sp" as string]: primary,
    ["--sa" as string]: accent,
    fontFamily: ds.bodyFont ?? `${font}, ui-sans-serif, system-ui, -apple-system, sans-serif`,
    color: "#1f2937",
    backgroundColor: "#ffffff",
  } as CSSProperties;

  return (
    <div style={rootStyle} className="min-h-full w-full">
      <FontLoader theme={config.theme} />
      {/* Store-wide announcement / offer bar (optional). */}
      {config.announcement && (
        <div className="px-4 py-2 text-center text-xs font-semibold text-white" style={{ backgroundColor: primary }}>
          {config.announcement}
        </div>
      )}
      <StoreHeader
        biz={biz} primary={primary} style={style} ds={ds} wa={wa} navLinks={navLinks}
        onHome={onHome} basePath={basePath} interactive={interactive} onCartClick={onCartClick}
        cartCount={cartCount} onAccountClick={onAccountClick} accountName={accountName} hasPages={hasPages}
      />
      {children}
      <StoreFooter config={config} biz={biz} basePath={basePath ?? ""} onHome={onHome} />
      {/* Floating WhatsApp button — theme-driven, rendered once, storefront-wide.
          Default OFF (freeze-safe); position:fixed, so it's skipped in the editor's
          inline preview box (it would escape to the viewport there). */}
      {!editorPreview && <FloatingWhatsApp theme={config.theme} biz={biz} />}
    </div>
  );
}

export default function SiteRenderer({
  config,
  products,
  onProductClick,
  productHref,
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
  onHome = true,
  basePath,
}: { config: WebsiteConfig; products: Product[] } & StoreHandlers) {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#7b42e5";
  const ds = designSystem(config.theme);
  const style = templateStyle(config.template, config.theme?.template_version);
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);
  const visible = (config.sections || []).filter((s) => s.visible !== false);
  const hasGoogleReviewsSection = visible.some((s) => s.type === "google-reviews");

  const shared: SharedSectionProps = {
    config, ds, style, biz, primary, accent, wa, products,
    onProductClick, productHref, interactive, ratings, categoryOrder,
    editorPreview, googleReviews, reviewsSummary, razorpaySecure,
    // Home → "" (byte-identical "#shop"); an off-home SiteRenderer (unused today, but
    // correct if reused) points section anchors at the home page.
    anchorPrefix: onHome ? "" : `${basePath ?? ""}/`,
  };

  return (
    <StoreChrome
      config={config} onHome={onHome} basePath={basePath} editorPreview={editorPreview}
      onCartClick={onCartClick} cartCount={cartCount} interactive={interactive}
      onAccountClick={onAccountClick} accountName={accountName}
    >
      <div id="top" />
      {renderSections(config.sections || [], shared)}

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
    </StoreChrome>
  );
}

// StorePageContent wraps an arbitrary page body (a standalone page's sections, or a
// product detail) in the shared store chrome (onHome=false). Exported for StorefrontApp
// (product + extra pages). The chrome is byte-compatible with Home; only onHome flips.
export function StorePageContent({
  config, basePath, children, onCartClick, cartCount, interactive = true, onAccountClick, accountName, editorPreview = false,
}: { config: WebsiteConfig; basePath?: string; children: ReactNode; editorPreview?: boolean } & Pick<StoreHandlers, "onCartClick" | "cartCount" | "interactive" | "onAccountClick" | "accountName">) {
  return (
    <StoreChrome
      config={config} onHome={false} basePath={basePath} editorPreview={editorPreview}
      onCartClick={onCartClick} cartCount={cartCount} interactive={interactive}
      onAccountClick={onAccountClick} accountName={accountName}
    >
      {children}
    </StoreChrome>
  );
}

// renderPageSections renders a standalone page's section array through the SAME
// SectionView pipeline as Home (shared renderSections) — used by StorefrontApp for
// About/Contact/Policy pages. `shared` supplies the resolved theme/products/handlers.
export function renderPageSections(sections: WebsiteSection[], shared: SharedSectionProps): ReactNode[] {
  return renderSections(sections, shared);
}

// buildSharedSectionProps assembles the SharedSectionProps for a page body render from a
// config + products + live handlers — so StorefrontApp doesn't re-derive theme tokens.
export function buildSharedSectionProps(
  config: WebsiteConfig,
  products: Product[],
  opts: Pick<StoreHandlers, "onProductClick" | "productHref" | "interactive" | "ratings" | "categoryOrder" | "editorPreview" | "googleReviews" | "reviewsSummary" | "razorpaySecure"> & { basePath?: string },
): SharedSectionProps {
  const primary = config.theme?.primary || "#b45309";
  const accent = config.theme?.accent || "#7b42e5";
  const ds = designSystem(config.theme);
  const style = templateStyle(config.template, config.theme?.template_version);
  const biz = config.business;
  const wa = waLink(biz.whatsapp || biz.phone, `Hi ${biz.name}, I found you on your website!`);
  return {
    config, ds, style, biz, primary, accent, wa, products,
    onProductClick: opts.onProductClick, productHref: opts.productHref, interactive: opts.interactive ?? true,
    ratings: opts.ratings, categoryOrder: opts.categoryOrder, editorPreview: opts.editorPreview ?? false,
    googleReviews: opts.googleReviews, reviewsSummary: opts.reviewsSummary, razorpaySecure: opts.razorpaySecure,
    // These sections always render off-home (product-template appends + About/Contact/Policy
    // bodies), so section anchors point back at the home shop section (/#shop).
    anchorPrefix: `${opts.basePath ?? ""}/`,
  };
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
  const style = templateStyle(config.template, config.theme?.template_version);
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
  productHref,
  interactive,
  ratings,
  categoryOrder,
  editorPreview,
  googleReviews,
  reviewsSummary,
  razorpaySecure,
  anchorless,
  anchorPrefix = "",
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
  productHref?: (p: Product) => string | undefined;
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
  // anchorPrefix ("" on Home = byte-identical) prefixes in-section #shop anchors so a
  // page's hero/cta scrolls to the home shop section off-home (see SharedSectionProps).
  anchorPrefix?: string;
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
    // anchorPrefix rides along for the flex section's shop/contact buttons (the S9
    // hero/cta pattern); every other new-type renderer ignores it.
    const np: SectionRenderProps = { section, sc, ds, primary, accent, style, biz, editorPreview, googleReviews, reviewsSummary, razorpaySecure, anchorPrefix };
    return <>{renderNewSection(section.type, np)}</>;
  }

  switch (section.type) {
    case "hero":
      return <Hero section={section} sc={sc} ds={ds} C={C} biz={biz} primary={primary} accent={accent} style={style} anchorPrefix={anchorPrefix} />;

    case "services": {
      // Catalogue-driven: when its product_ids resolve to ZERO products the whole
      // section is skipped — no empty husk with just a heading (products-singleton;
      // seeded samples no longer exist). A services section resolving ≥1 product
      // renders exactly as before; the add-drawer preview passes its own fallback so
      // it never hits this.
      if (products.length === 0) return null;
      // Slice-A display options (WEBSITE_SECTION_OPTIONS_SPEC §4.1). FREEZE-SAFE: the
      // section enters the upgraded branch ONLY when one of the four options is set to a
      // non-default value (the S6 gallery `upgraded` guard); otherwise the EXACT legacy
      // ProductGrid call below renders — a services section with no new settings is
      // byte-identical (published stores + the Meta-reviewer DOM unchanged).
      const svc = (section.settings ?? {}) as Record<string, unknown>;
      const layoutV = typeof svc.layout === "string" ? svc.layout : "";
      const columnsV = typeof svc.columns === "string" ? svc.columns : "";
      const cardStyleV = typeof svc.card_style === "string" ? svc.card_style : "";
      const imageAspectV = typeof svc.image_aspect === "string" ? svc.image_aspect : "";
      const upgraded =
        (layoutV !== "" && layoutV !== "grid") ||
        (columnsV !== "" && columnsV !== "auto") ||
        (cardStyleV !== "" && cardStyleV !== "auto") ||
        (imageAspectV !== "" && imageAspectV !== "auto");

      const heading = <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />;
      const wrap = withDivider(wrapStyle(sc, ds), style);
      const cls = `px-6 ${sectionRhythmClass(style)}`;

      if (!upgraded) {
        return (
          <section id={anchor} className={cls} style={wrap}>
            {heading}
            <ProductGrid products={products} style={style} primary={primary} interactive={interactive} onProductClick={onProductClick} productHref={productHref} ratings={ratings} categoryOrder={categoryOrder} sc={sc} ds={ds} />
          </section>
        );
      }

      // effStyle: the card_style override. The hover backfill exists ONLY inside this
      // override branch, so a v1 template that never sets card_style keeps cardHover
      // undefined (the v2Card freeze signal stays honest). auto/"" ⇒ the template's card.
      const effStyle: TemplateStyle =
        cardStyleV === "" || cardStyleV === "auto"
          ? style
          : { ...style, card: cardStyleV as CardVariant, cardHover: style.cardHover ?? (cardStyleV === "editorial" ? "zoom" : cardStyleV === "bordered" ? "lift" : style.cardHover) };
      const colsOverride = columnsV === "2" ? 2 : columnsV === "3" ? 3 : columnsV === "4" ? 4 : undefined;
      const imageAspectCls = IMAGE_ASPECT_CLASS[imageAspectV]; // "" / "auto" → undefined

      // Carousel: every selected product becomes a slide (same ProductCard = identical
      // click/quick-view/href/ratings). <2 products ⇒ the grid path (a one-item carousel
      // is dishonest UI — §2b). Empty ⇒ ProductGrid's existing empty handling (grid path).
      if (layoutV === "carousel" && products.length >= 2) {
        return (
          <section id={anchor} className={cls} style={wrap}>
            {heading}
            <div className="mx-auto max-w-6xl" style={maxW}>
              <SnapCarousel
                C={C}
                ariaLabel={section.heading || "Products"}
                slides={products.map((p) => (
                  <ProductCard key={p.id} p={p} primary={primary} style={effStyle} onClick={() => onProductClick?.(p)} href={productHref?.(p)} interactive={interactive} rating={ratings?.[String(p.id)]} sc={sc} ds={ds} imageAspect={imageAspectCls} />
                ))}
              />
            </div>
          </section>
        );
      }

      return (
        <section id={anchor} className={cls} style={wrap}>
          {heading}
          <ProductGrid products={products} style={effStyle} primary={primary} interactive={interactive} onProductClick={onProductClick} productHref={productHref} ratings={ratings} categoryOrder={categoryOrder} sc={sc} ds={ds} colsOverride={colsOverride} imageAspect={imageAspectCls} />
        </section>
      );
    }

    case "gallery": {
      // S6 §8 upgrade (ADDITIVE): aspect/columns overrides + optional own-image blocks.
      // FREEZE-SAFE — when none of these are set the legacy grid below renders (the
      // upgraded path is not entered), so a gallery with no new settings is byte-identical.
      const gset = (section.settings ?? {}) as Record<string, unknown>;
      const aspectSet = typeof gset.aspect === "string" ? gset.aspect : "";
      const columnsSet = typeof gset.columns === "string" ? gset.columns : "";
      // Slice-B/C additions (WEBSITE_SECTION_OPTIONS_SPEC §4.4 + §3 row 8): `layout` slides
      // the gallery; `show_captions` overlays block captions. Both default off ⇒ the guard
      // and render below stay byte-identical (show_captions only affects own-image blocks,
      // which already force the upgraded path, so it's not part of the guard).
      const layoutV = typeof gset.layout === "string" ? gset.layout : "";
      const showCaptions = gset.show_captions === true;
      const imageBlocks = (section.blocks ?? []).filter((b) => b.type === "image");
      const upgraded = (aspectSet !== "" && aspectSet !== "square") || (columnsSet !== "" && columnsSet !== "auto") || (layoutV !== "" && layoutV !== "grid") || imageBlocks.length > 0;

      if (!upgraded) {
        return (
          <section id={anchor} className={`px-6 ${sectionRhythmClass(style)}`} style={withDivider(wrapStyle(sc, ds, bandBg(style)), style)}>
            <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
            <div className="mx-auto mt-10 grid max-w-5xl grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4" style={maxW}>
              {products.filter((p) => p.image_url).map((p) => (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  key={p.id}
                  src={p.image_url}
                  alt={p.name}
                  loading="lazy"
                  onClick={() => interactive && onProductClick?.(p)}
                  className={`aspect-square w-full object-cover ${style.radius} ${interactive ? "cursor-pointer transition-transform hover:scale-[1.02]" : ""}`}
                  style={mediaRadius}
                />
              ))}
            </div>
          </section>
        );
      }

      // Upgraded: own-image blocks first (focal), then product images. Slice-B adds a
      // `layout: carousel` (§4.4) that slides those same tiles; Slice-C adds `show_captions`
      // (§3 row 8) overlaying block captions. Defaults (grid, captions off) = the exact S6
      // markup below (byte-identical).
      const aspectClass = GALLERY_ASPECT[aspectSet] ?? "aspect-square";
      const colsClass = GALLERY_COLS[columnsSet] ?? "grid-cols-2 sm:grid-cols-3 lg:grid-cols-4";
      const ownImages = imageBlocks
        .map((b) => {
          const bs = (b.settings ?? {}) as Record<string, unknown>;
          const im = resolveImageValue(bs.image);
          return { url: im.url, pos: im.pos, caption: typeof bs.caption === "string" ? bs.caption : "" };
        })
        .filter((im) => im.url);
      const prodImages = products.filter((p) => p.image_url);

      // ownTile — one own-image block. show_captions (default off) overlays the caption as a
      // forced-light scrim pill (the before-after LabeledPane idiom); off = the exact S6 bare
      // <img> (byte-identical). prodTile — the exact S6 product image (click → quick-view).
      const ownTile = (im: { url: string; pos?: string; caption: string }, key: string): ReactNode =>
        showCaptions && im.caption ? (
          <figure key={key} className={`relative ${aspectClass} w-full overflow-hidden ${style.radius}`} style={mediaRadius}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={im.url} alt={im.caption} loading="lazy" className="absolute inset-0 h-full w-full object-cover" style={im.pos ? { objectPosition: im.pos } : undefined} />
            <figcaption className="pointer-events-none absolute inset-x-2 bottom-2">
              <span className="inline-block max-w-full truncate rounded-full px-2.5 py-1 text-[11px] font-semibold" style={{ backgroundColor: "rgba(0,0,0,0.45)", color: "#ffffff" }}>{im.caption}</span>
            </figcaption>
          </figure>
        ) : (
          // eslint-disable-next-line @next/next/no-img-element
          <img key={key} src={im.url} alt={im.caption} loading="lazy" className={`${aspectClass} w-full object-cover ${style.radius}`} style={{ ...mediaRadius, ...(im.pos ? { objectPosition: im.pos } : {}) }} />
        );
      const prodTile = (p: Product): ReactNode => (
        // eslint-disable-next-line @next/next/no-img-element
        <img key={p.id} src={p.image_url} alt={p.name} loading="lazy" onClick={() => interactive && onProductClick?.(p)} className={`${aspectClass} w-full object-cover ${style.radius} ${interactive ? "cursor-pointer transition-transform hover:scale-[1.02]" : ""}`} style={mediaRadius} />
      );

      // Carousel (§4.4): own images then product images become slides, section aspect kept,
      // reviews slide geometry. <2 tiles ⇒ the grid path (a one-item carousel is dishonest).
      if (layoutV === "carousel" && ownImages.length + prodImages.length >= 2) {
        return (
          <section id={anchor} className={`px-6 ${sectionRhythmClass(style)}`} style={withDivider(wrapStyle(sc, ds, bandBg(style)), style)}>
            <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
            <div className="mx-auto max-w-5xl" style={maxW}>
              <SnapCarousel C={C} ariaLabel={section.heading || "Gallery"} slides={[...ownImages.map((im, i) => ownTile(im, `b${i}`)), ...prodImages.map((p) => prodTile(p))]} />
            </div>
          </section>
        );
      }

      return (
        <section id={anchor} className={`px-6 ${sectionRhythmClass(style)}`} style={withDivider(wrapStyle(sc, ds, bandBg(style)), style)}>
          <SectionHeading heading={section.heading} subheading={section.subheading} C={C} ds={ds} accent={accent} style={style} />
          <div className={`mx-auto mt-10 grid max-w-5xl gap-3 ${colsClass}`} style={maxW}>
            {ownImages.map((im, i) => ownTile(im, `b${i}`))}
            {prodImages.map((p) => prodTile(p))}
          </div>
        </section>
      );
    }

    case "about":
      if (section.image) {
        // Slice-B display options (WEBSITE_SECTION_OPTIONS_SPEC §4.5): image_side (left|right)
        // mirrors image-with-text; ratio picks the media aspect. Default (left, 4-3) → no
        // order classes + aspect-[4/3] = the EXACT legacy markup (byte-identical). 360/768
        // stacks image-first in DOM both ways (order applies at md+ only).
        const aset = (section.settings ?? {}) as Record<string, unknown>;
        const imageRight = (typeof aset.image_side === "string" ? aset.image_side : "") === "right";
        const aspectCls = ABOUT_RATIO[typeof aset.ratio === "string" ? aset.ratio : ""] ?? "aspect-[4/3]";
        return (
          <section id={anchor} className={`px-6 ${sectionRhythmClass(style)}`} style={withDivider(wrapStyle(sc, ds), style)}>
            <div className="mx-auto grid max-w-5xl items-center gap-8 md:grid-cols-2" style={maxW}>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={section.image} alt={section.heading || "About"} className={`${aspectCls} w-full object-cover ${style.radius}${imageRight ? " md:order-2" : ""}`} style={mediaRadius} />
              <div className={imageRight ? "md:order-1" : undefined}>
                <h2 className={headingClass(style)} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(headingClass(style), ds.headingScale) }}>{section.heading || "About us"}</h2>
                {style.rule && <div className="mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: C.accent(accent) }} />}
                <p className="mt-5 whitespace-pre-line text-base leading-relaxed" style={{ color: C.text("#4b5563"), ...bodyStyle }}>{section.body || biz.about}</p>
              </div>
            </div>
          </section>
        );
      }
      return (
        <section id={anchor} className={`px-6 ${sectionRhythmClass(style)}`} style={withDivider(wrapStyle(sc, ds), style)}>
          <div className="mx-auto max-w-3xl text-center">
            <SectionHeading heading={section.heading || "About us"} C={C} ds={ds} accent={accent} style={style} />
            <p className="mt-6 whitespace-pre-line text-base leading-relaxed" style={{ color: C.text("#4b5563"), ...bodyStyle }}>{section.body || biz.about}</p>
          </div>
        </section>
      );

    case "testimonials": {
      // Slice-B display options (WEBSITE_SECTION_OPTIONS_SPEC §4.3). FREEZE-SAFE: the upgraded
      // branch is entered ONLY when layout/columns is set to a non-default value (the S6
      // gallery `upgraded` guard); otherwise the EXACT legacy grid renders below.
      const tset = (section.settings ?? {}) as Record<string, unknown>;
      const layoutV = typeof tset.layout === "string" ? tset.layout : "";
      const columnsV = typeof tset.columns === "string" ? tset.columns : "";
      const upgraded = (layoutV !== "" && layoutV !== "grid") || (columnsV !== "" && columnsV !== "auto");
      const items = section.items || [];
      const heading = <SectionHeading heading={section.heading || "What our customers say"} C={C} ds={ds} accent={accent} style={style} />;
      const wrap = withDivider(wrapStyle(sc, ds, bandBg(style)), style);
      const cls = `px-6 ${sectionRhythmClass(style)}`;

      // One quote card. `clamp` bounds long quotes to 6 lines — applied ONLY in the carousel
      // branch (equal slide heights); the grid path stays unclamped = byte-identical.
      const card = (it: { body?: string; author?: string }, i: number, clamp: boolean) => (
        <div key={i} className={`bg-white p-6 shadow-sm ${style.radius}`} style={{ backgroundColor: C.bg(), border: `${ds.border ?? "1px"} solid ${C.border("#eee")}`, boxShadow: ds.shadow, ...mediaRadius }}>
          <p className="text-sm italic leading-relaxed" style={clamp ? { color: C.text("#374151"), display: "-webkit-box", WebkitLineClamp: 6, WebkitBoxOrient: "vertical", overflow: "hidden" } : { color: C.text("#374151") }}>“{it.body}”</p>
          {it.author && <p className="mt-3 text-sm font-semibold" style={{ color: C.btn(primary) }}>— {it.author}</p>}
        </div>
      );

      if (!upgraded) {
        return (
          <section className={cls} style={wrap}>
            {heading}
            <div className="mx-auto mt-10 grid max-w-5xl gap-5 sm:grid-cols-2 lg:grid-cols-3" style={maxW}>
              {items.map((it, i) => card(it, i, false))}
            </div>
          </section>
        );
      }

      // Carousel: the exact quote cards (clamped) become slides. <2 ⇒ the grid path.
      if (layoutV === "carousel" && items.length >= 2) {
        return (
          <section className={cls} style={wrap}>
            {heading}
            <div className="mx-auto max-w-5xl" style={maxW}>
              <SnapCarousel C={C} ariaLabel={section.heading || "Testimonials"} slides={items.map((it, i) => card(it, i, true))} />
            </div>
          </section>
        );
      }

      // Grid with a columns override (auto = sm:2 lg:3 today; 2 = calmer 2-up at 1280).
      const colsClass = columnsV === "2" ? "sm:grid-cols-2" : "sm:grid-cols-2 lg:grid-cols-3";
      return (
        <section className={cls} style={wrap}>
          {heading}
          <div className={`mx-auto mt-10 grid max-w-5xl gap-5 ${colsClass}`} style={maxW}>
            {items.map((it, i) => card(it, i, false))}
          </div>
        </section>
      );
    }

    case "contact":
      return (
        <section id={anchor} className={`px-6 ${sectionRhythmClass(style)}`} style={withDivider(wrapStyle(sc, ds), style)}>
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
      // CTA keeps a full brand gradient by default (button → accent under a scheme).
      // Slice-B `style` option (WEBSITE_SECTION_OPTIONS_SPEC §4.6): "solid" swaps the band for
      // a flat scheme-button fill with on-button ink. Default gradient = byte-identical; the
      // white pill button is unchanged either way (its text already rides C.btn).
      const cset = (section.settings ?? {}) as Record<string, unknown>;
      const solid = (typeof cset.style === "string" ? cset.style : "") === "solid";
      const g1 = sc ? sc.button : primary;
      const g2 = sc ? sc.accent : accent;
      const bandStyle = (solid
        ? { ...(sc ? schemeVars(sc) : {}), ["--btn" as string]: g1, ["--accent" as string]: g2, backgroundColor: sc ? "var(--btn)" : primary, ...(ds.space ? { paddingTop: ds.space, paddingBottom: ds.space } : {}) }
        : { ...(sc ? schemeVars(sc) : {}), ["--btn" as string]: g1, ["--accent" as string]: g2, background: "linear-gradient(135deg, var(--btn), var(--accent))", ...(ds.space ? { paddingTop: ds.space, paddingBottom: ds.space } : {}) }) as CSSProperties;
      return (
        <section className="px-6 py-16 text-center text-white" style={bandStyle}>
          <h2 className="mx-auto max-w-2xl text-3xl font-bold" style={{ ...(solid ? { color: sc ? "var(--on-btn)" : "#ffffff" } : {}), fontFamily: ds.headingFont, ...scaleHeading("text-3xl", ds.headingScale) }}>{section.heading}</h2>
          <a href={`${anchorPrefix}#shop`} className="mt-6 inline-block rounded-full bg-white px-7 py-3.5 text-base font-semibold" style={{ color: C.btn(primary) }}>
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
  anchorPrefix = "",
}: {
  section: WebsiteSection;
  sc: WebsiteScheme | null;
  ds: DesignSystem;
  C: ColorFns;
  biz: WebsiteConfig["business"];
  primary: string;
  accent: string;
  style: TemplateStyle;
  // "" on Home → "#shop" (byte-identical); "<basePath>/" off-home → the hero CTA scrolls
  // to the HOME shop section instead of a dead in-page anchor.
  anchorPrefix?: string;
}) {
  const heading = section.heading || biz.name;
  const cta = section.cta || "Shop now";
  const shopHref = `${anchorPrefix}#shop`;
  const btnHex = sc ? sc.button : primary;
  const accHex = sc ? sc.accent : accent;
  const vars = sc ? schemeVars(sc) : undefined;
  const pad = ds.space ? { paddingTop: ds.space, paddingBottom: ds.space } : undefined;
  const titleFont = ds.headingFont ? { fontFamily: ds.headingFont } : undefined;
  // heroTitleCls = the effective hero <h1> class: the v2 typeScale ramp when set, else
  // style.heroTitle (unset ⇒ today's EXACT string, so titleScale + the class are identical).
  const heroTitleCls = heroTitleClass(style);
  const titleScale = scaleHeading(heroTitleCls, ds.headingScale);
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
  // noLayoutOverride: the owner hasn't hand-picked a hero layout, so the template's own v2
  // heroTreatment governs the structure. When they HAVE picked one, effHero wins (the
  // treatments below yield to it, mirroring how the panel branch yields to an explicit pick).
  const noLayoutOverride = !layoutSetting || layoutSetting === "auto";

  // ── v2 structured hero treatments (WEBSITE_TEMPLATE_REFRESH_SPEC §3/§4). Only a v2
  // descriptor sets heroTreatment, so a legacy hero never enters these branches → the
  // existing variants below stay byte-identical. Colour comes only from the scheme
  // (btnHex/accHex via CSS vars) — no raw brand colour introduced. ──

  // editorial-split (bold-modern): an asymmetric DTC hero — a big left-aligned lede + kicker
  // + accent rule + CTA, with the media (or a bold scheme block) on the right. Image is
  // desktop-only (hidden md:block, like `split`) so the mobile LCP stays text-first.
  if (style.heroTreatment === "editorial-split" && noLayoutOverride) {
    return (
      <section className="grid items-center gap-8 px-6 py-20 md:grid-cols-[1.1fr_0.9fr] md:py-28" style={{ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, ["--hg1" as string]: hexA(btnHex, "0a"), ["--hg2" as string]: hexA(accHex, "12"), background: "linear-gradient(150deg, var(--hg1), var(--hg2))", ...pad } as CSSProperties}>
        <div className="text-left" style={alignStyle}>
          {style.heroKicker && (biz.tagline || heading) && (
            <div className="text-xs font-semibold uppercase tracking-[0.24em]" style={{ color: C.accent(accent) }}>{biz.tagline || "New in"}</div>
          )}
          <h1 className={`${style.heroKicker ? "mt-4" : ""} ${heroTitleCls}`} style={{ color: C.heading("#0b1020"), ...titleFont, ...titleScale }}>{heading}</h1>
          <div className="mt-5 h-1 w-16 rounded-full" style={{ backgroundColor: C.accent(accent) }} />
          {section.subheading && <p className="mt-6 max-w-md text-lg" style={{ color: C.text("#4b5563"), ...subStyle }}>{section.subheading}</p>}
          <a href={shopHref} className="mt-8 inline-block rounded-lg px-8 py-4 text-base font-bold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
        </div>
        <div className="hidden md:block">
          {heroImg.url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={heroImg.url} alt="" loading="eager" fetchPriority="high" className="aspect-[4/5] w-full rounded-lg object-cover shadow-xl" style={{ ...(ds.radius ? { borderRadius: ds.radius } : {}), ...imgPos }} />
          ) : (
            <div className="aspect-[4/5] w-full rounded-lg shadow-xl" style={{ background: "linear-gradient(140deg, var(--btn), var(--accent))", ...(ds.radius ? { borderRadius: ds.radius } : {}) }} />
          )}
        </div>
      </section>
    );
  }

  // framed (care-clinic / editorial-lux): a centred content block inside a hairline FRAME
  // (a ruled outline over a plain field, not a filled panel) — calm, precise, magazine. No-
  // image only; when a hero image is present it falls through to the variant's image render.
  if (style.heroTreatment === "framed" && !heroImg.url && noLayoutOverride) {
    return (
      <section className="px-6 py-20 sm:py-28" style={{ ...(sc ? { ...vars, backgroundColor: "var(--bg)", color: "var(--text)" } : { backgroundColor: "#ffffff" }), ...pad } as CSSProperties}>
        <div className="mx-auto max-w-2xl px-6 py-14 text-center sm:px-12" style={{ border: HAIRLINE, ...alignStyle }}>
          {style.heroKicker && (biz.tagline || heading) && (
            <div className="text-xs font-semibold uppercase tracking-[0.26em]" style={{ color: C.accent(accent) }}>{biz.tagline || "Welcome"}</div>
          )}
          <h1 className={`mx-auto ${style.heroKicker ? "mt-5" : ""} max-w-xl ${heroTitleCls}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
          <div className="mx-auto mt-6 h-px w-16" style={{ backgroundColor: C.accent(accent) }} />
          {section.subheading && <p className="mx-auto mt-6 max-w-lg text-lg" style={{ color: C.text("#6b7280"), ...subStyle }}>{section.subheading}</p>}
          <a href={shopHref} className="mt-8 inline-block rounded-full px-8 py-3.5 text-base font-semibold text-white shadow-sm transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
        </div>
      </section>
    );
  }

  if (effHero === "split") {
    return (
      <section className="grid items-center gap-8 px-6 py-16 md:grid-cols-2 md:py-24" style={{ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, ["--hg1" as string]: hexA(btnHex, "0a"), ["--hg2" as string]: hexA(accHex, "14"), background: "linear-gradient(135deg, var(--hg1), var(--hg2))", ...pad } as CSSProperties}>
        <div className="text-left" style={alignStyle}>
          <h1 className={heroTitleCls} style={{ color: C.heading("#0b1020"), ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mt-4 max-w-md text-lg" style={{ color: C.text("#4b5563"), ...subStyle }}>{section.subheading}</p>}
          <a href={shopHref} className="mt-7 inline-block rounded-lg px-7 py-3.5 text-base font-bold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
        </div>
        <div className="hidden md:block">
          {heroImg.url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={heroImg.url} alt="" loading="eager" fetchPriority="high" className="aspect-[4/3] w-full rounded-2xl object-cover shadow-xl" style={{ ...(ds.radius ? { borderRadius: ds.radius } : {}), ...imgPos }} />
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
            <img src={heroImg.url} alt="" loading="eager" fetchPriority="high" className="absolute inset-0 h-full w-full object-cover" style={imgPos} />
            <div className="absolute inset-0" style={{ backgroundColor: scrim(0.5) }} />
          </>
        ) : style.heroTreatment === "gradient" ? (
          // v2 banner refresh: a modern scheme-inked DUOTONE MESH over the base gradient
          // (soft-light-blended scheme roles + a white highlight) — replaces the dated
          // radial-dots. Colour rides --btn/--accent (set on this section), so it's still
          // 0-token + scheme-only. Only a v2 descriptor sets heroTreatment=gradient.
          <div className="absolute inset-0" style={{ backgroundImage: "radial-gradient(60% 60% at 18% 22%, var(--accent), transparent 60%), radial-gradient(55% 55% at 82% 28%, var(--btn), transparent 58%), radial-gradient(70% 65% at 60% 108%, rgba(255,255,255,0.16), transparent 55%)", mixBlendMode: "soft-light" }} />
        ) : (
          <div className="absolute inset-0 opacity-20" style={{ backgroundImage: "radial-gradient(circle at 20% 30%, #fff 0, transparent 35%), radial-gradient(circle at 80% 70%, #fff 0, transparent 30%)" }} />
        )}
        <div className="relative" style={alignStyle}>
          <h1 className={`mx-auto max-w-4xl ${heroTitleCls}`} style={{ ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg text-white/90">{section.subheading}</p>}
          <a href={shopHref} className="mt-8 inline-block rounded-xl bg-white px-8 py-3.5 text-base font-bold shadow-lg transition-transform hover:scale-105" style={{ color: heroImg.url ? primary : linkBtn }}>{cta}</a>
        </div>
      </section>
    );
  }

  if (effHero === "editorial") {
    return (
      <section className="px-6 py-28 text-center" style={{ ...(sc ? { ...vars, backgroundColor: "var(--bg)", color: "var(--text)" } : { backgroundColor: "#ffffff" }), ...pad, ...alignStyle }}>
        {biz.tagline && <div className="text-xs uppercase tracking-[0.3em]" style={{ color: C.accent(accent) }}>{biz.tagline}</div>}
        <h1 className={`mx-auto mt-5 max-w-3xl ${heroTitleCls}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
        <div className="mx-auto mt-6 h-px w-20" style={{ backgroundColor: C.accent(accent) }} />
        {section.subheading && <p className="mx-auto mt-6 max-w-xl text-lg" style={{ color: C.text("#6b7280"), ...subStyle }}>{section.subheading}</p>}
        <a href={shopHref} className="mt-9 inline-block px-9 py-3.5 text-sm font-medium uppercase tracking-widest text-white transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
      </section>
    );
  }

  if (effHero === "compact") {
    return (
      <section className="px-6 py-16 text-center" style={{ ...wrapStyle(sc, ds), ...alignStyle }}>
        <h1 className={`mx-auto max-w-2xl ${heroTitleCls}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
        {section.subheading && <p className="mx-auto mt-3 max-w-lg text-base" style={{ color: C.text("#6b7280"), ...scaleBody("text-base", ds.bodyScale) }}>{section.subheading}</p>}
        <a href={shopHref} className="mt-6 inline-block rounded-full px-6 py-3 text-sm font-semibold text-white transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
      </section>
    );
  }

  // centered (classic default)
  if (heroImg.url) {
    return (
      <section className="relative px-6 py-24 text-center sm:py-28" style={{ overflow: "hidden", ...pad }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={heroImg.url} alt="" loading="eager" fetchPriority="high" className="absolute inset-0 h-full w-full object-cover" style={imgPos} />
        <div className="absolute inset-0" style={{ backgroundColor: scrim(0.45) }} />
        <div className="relative" style={alignStyle}>
          <h1 className={`mx-auto max-w-3xl ${heroTitleCls}`} style={{ color: "#fff", ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: "rgba(255,255,255,0.9)" }}>{section.subheading}</p>}
          <a href={shopHref} className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: primary }}>{cta}</a>
        </div>
      </section>
    );
  }

  // v2 heroTreatment="panel" (no-image, centered): a structured, bordered CONTENT PANEL
  // with an optional kicker over a soft tinted field — the Dawn-class opener that replaces
  // the flat two-tone wash. Only a v2 descriptor sets heroTreatment, so a legacy hero
  // never enters here (the gradient wash below stays byte-identical). Colour still comes
  // only from the scheme (btnHex/accHex) — no raw colour introduced.
  if (style.heroTreatment === "panel") {
    return (
      <section className="px-6 py-20 sm:py-24" style={{ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, ["--hg1" as string]: hexA(btnHex, "0d"), ["--hg2" as string]: hexA(accHex, "14"), background: "linear-gradient(160deg, var(--hg1), var(--hg2))", ...pad } as CSSProperties}>
        <div className="mx-auto max-w-2xl rounded-3xl bg-white/70 px-6 py-12 text-center shadow-sm backdrop-blur sm:px-12 sm:py-14" style={{ border: HAIRLINE, ...alignStyle }}>
          {style.heroKicker && (biz.tagline || heading) && (
            <div className="text-xs font-semibold uppercase tracking-[0.22em]" style={{ color: C.accent(accent) }}>{biz.tagline || "Welcome"}</div>
          )}
          <h1 className={`mx-auto ${style.heroKicker ? "mt-4" : ""} max-w-2xl ${heroTitleCls}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
          {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: C.text("#4b5563"), ...subStyle }}>{section.subheading}</p>}
          <a href={shopHref} className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
        </div>
      </section>
    );
  }

  return (
    <section className="px-6 py-20 text-center" style={{ ...vars, ["--btn" as string]: btnHex, ["--accent" as string]: accHex, ["--hg1" as string]: hexA(btnHex, "14"), ["--hg2" as string]: hexA(accHex, "22"), background: "linear-gradient(135deg, var(--hg1), var(--hg2))", ...pad, ...alignStyle } as CSSProperties}>
      {/* Optional kicker over the wash (v2 warm-craft leans cosy: kicker + display type).
          Unset on every legacy descriptor ⇒ no kicker ⇒ byte-identical. */}
      {style.heroKicker && (biz.tagline || heading) && (
        <div className="mb-4 text-xs font-semibold uppercase tracking-[0.22em]" style={{ color: C.accent(accent) }}>{biz.tagline || "Welcome"}</div>
      )}
      <h1 className={`mx-auto max-w-3xl ${heroTitleCls}`} style={{ color: C.heading("#111827"), ...titleFont, ...titleScale }}>{heading}</h1>
      {section.subheading && <p className="mx-auto mt-4 max-w-xl text-lg" style={{ color: C.text("#4b5563"), ...subStyle }}>{section.subheading}</p>}
      <a href={shopHref} className="mt-8 inline-block rounded-full px-7 py-3.5 text-base font-semibold text-white shadow-lg transition-transform hover:scale-105" style={{ backgroundColor: linkBtn, color: linkOn }}>{cta}</a>
    </section>
  );
}

function SectionHeading({ heading, subheading, C, ds, accent, style }: { heading?: string; subheading?: string; C: ColorFns; ds: DesignSystem; accent: string; style: TemplateStyle }) {
  if (!heading && !subheading) return null;
  const hCls = headingClass(style);
  return (
    <div className="text-center">
      {heading && <h2 className={hCls} style={{ color: C.heading("#111827"), fontFamily: ds.headingFont, ...scaleHeading(hCls, ds.headingScale) }}>{heading}</h2>}
      {style.rule && <div className="mx-auto mt-3 h-1 w-16 rounded-full" style={{ backgroundColor: C.accent(accent) }} />}
      {subheading && <p className="mx-auto mt-4 max-w-xl text-base" style={{ color: C.text("#6b7280"), ...scaleBody("text-base", ds.bodyScale) }}>{subheading}</p>}
    </div>
  );
}
