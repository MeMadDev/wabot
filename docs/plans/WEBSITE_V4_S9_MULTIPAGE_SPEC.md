# WEBSITE_V4_S9_MULTIPAGE_SPEC.md — product pages + About/Contact/Policy + page switcher

**Status:** ✅ APPROVED (2026-07-05). **Authors:** db-architect (data model) + product-designer (UX).
**For:** backend-engineer (routing/SSR/SEO/validator) + frontend-engineer (product page + pages + switcher).
**Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) S9. **0-token** (pages = data→DOM section substitution +
JSON-LD data). **Freeze-safe:** Home render byte-identical for every legacy config; default generation stays
single-page; new renderer paths gated on `pages.length>0` / `variant` / `route`. No migration (JSONB).

## 0. Data model (Config additions — reuse Section + SEO; empty = today, byte-identical)
Keep Home as `Config.Sections` (do NOT move into Pages[0] — the freeze anchor). Add as the LAST Config
fields:
```go
Pages           []Page          `json:"pages,omitempty"`
ProductTemplate ProductTemplate `json:"product_template,omitempty"`

type Page struct {
    Handle   string    `json:"handle"`            // url-safe, unique per site
    Title    string    `json:"title"`
    Kind     string    `json:"kind,omitempty"`    // "page" | "policy"; default "page"
    Nav      PageNav   `json:"nav,omitempty"`
    SEO      SEO       `json:"seo,omitempty"`
    Sections []Section `json:"sections,omitempty"` // reuses the exact Section shape + renderers
}
type PageNav struct { InHeader bool; InFooter bool; Order int }  // json in_header/in_footer/order, omitempty
type ProductTemplate struct {  // the ONE shared template for every /p/<handle>
    ShowRelated     bool     // default true
    RelatedHeading  string   // default "You may also like"
    ShowReviews     bool     // default true
    Trust           []string // trust-row badge ids; default secure/whatsapp/delivery
    Sections        []Section // shared sections appended BELOW the product core
    SEOTitlePattern string    // e.g. "{product} — {store}" (only {product}/{store} substituted)
}
```
config_version stays ConfigV2, UpgradeConfig identity for pages (additive omitempty like Announcement/
Commerce). Existing goldens UNCHANGED; add a test that a config WITH pages round-trips + a legacy config
(no pages) is byte-identical. db-architect verified: 7-page site ≈ 25KB ≪ 256KB cap; no table, no migration.

## 0.1 ONE new section type — `rich-text` (for policy/about prose)
Settings: `heading` text(80) · `body` richtext (flat string, whitespace-pre-line, cap `maxRichBody=5000`) ·
`width` select(narrow|wide, narrow) · `align` select(left|center, left). Renders max-w-3xl(narrow)/max-w-5xl
(wide), ~68ch measure, scheme-role inked. Body sanitized as flat TEXT (no HTML sink — rendered as text).
S9's only registry addition.

## 1. Routing / SSR / SEO (backend)
- **Middleware path-preserve** (web/middleware.ts): today rewrites ANY path on `<slug>.smartseller.in` →
  `/storefront/<slug>` (drops path). Change to carry the path: `/`→home, `/p/<handle>`, `/about`,
  `/contact`, `/policies/<handle>` → `/storefront/<slug>/…`. Keep the `/storefront/*` passthrough.
- **4 SSR routes** (crawlable HTML + share cards): `web/app/storefront/[slug]/{p/[handle],about,contact,
  policies/[handle]}/page.tsx`. Each mounts `StorefrontApp` with a new `route` prop
  (`{kind:"home"}` default = today | `{kind:"product",handle}` | `{kind:"page",handle}`). One client
  component keeps cart/checkout/account state; cart persists across routes (existing per-slug localStorage);
  in-store nav via Next `<Link>` (fast + real href).
- **Product handle (derive, rename-safe):** `handle = Slugify(name)+"-"+id`. Resolve by the TRAILING id; if
  the slug segment no longer matches the current name, **301** to canonical. Inactive → 404 (noindex).
- **Product data endpoint:** `GET /public/site/<slug>/product/<handle>` (public, rate-limited) →
  `{product, related[] (same-category-first, active, cap 8), rating, reviews}`. Business/theme/pages from the
  same published config.
- **Per-page SEO + JSON-LD** (backend gives data; SSR serializes via existing safeJsonLd): Product page →
  title (product SEO or SEOTitlePattern), canonical `/p/<handle>`, OG product image, JSON-LD Product
  (offers price/INR/availability, aggregateRating when count>0) + BreadcrumbList. About → Organization+
  AboutPage. Contact → ContactPage + LocalBusiness (hours from hours-location). Policy → WebPage. **Extend
  web/app/sitemap.ts** (today home-only) to enumerate product handles + page handles.

## 2. Product detail PAGE (frontend — the headline; reuse ProductDetail.tsx pieces as a real page)
Add `variant="page"|"modal"` to ProductDetail (modal = today's overlay, kept ONLY for editor quick-view
preview → byte-identical there). Store header/footer wrap the page; breadcrumb row (Home/Shop/{Category}/
{Product}).
- **1280:** 2-col — left ~55% sticky gallery (large focal image, **first image eager + fetchpriority=high =
  LCP, never lazy; rest lazy**, thumbnail rail, aspect-boxed zero-CLS); right ~45% sticky buy box (eyebrow →
  H1 → rating→#reviews → **price row baseline-aligned** [sale ink, MRP strike, %off emerald pill] → stock →
  desc → variant chips ≥44px → qty stepper → Add to cart + Order now [+ Book now for services] + **Order on
  WhatsApp** → trust/delivery row → share). Below: details prose → reviews → appended ProductTemplate.Sections
  → Related 4-up.
- **768:** gallery full-width top + buy box stacked; Related 3-up; sticky bottom buy bar when inline CTA off.
- **360 (mobile-first, THE shared page):** full-bleed swipe carousel (scroll-snap + dots + "2/5", aspect-
  boxed, first eager) → buy box stacked → details/reviews/appended/related (2-up). **STICKY BOTTOM BUY BAR**
  (thumb+name+price + Add/Order/Book ≥48px, safe-area-inset). **Variant guard:** tapping the bar on a
  variant product with nothing selected scrolls to + pulses the selector (never silently adds).
- **z-scale (hand to frontend — coexist FAB + bar + cart):** header 20 · floating WhatsApp FAB 30 (bottom
  = max(16px,safe-area)+var(--ss-bottombar-h,0)) · sticky buy bar 30 (sets --ss-bottombar-h to its height,
  0 when hidden → FAB lifts above it) · cart/checkout/account/lightbox 50 · editor quick-view modal 40.
- **Product cards → real `<Link href="/p/<handle>">` on the LIVE store** (same classes → pixel-identical;
  replaces the modal publicly; modal kept for editor preview). Wire live `onProductClick` to navigate.
- **States:** no image → scheme-tint placeholder w/ name; long name wraps (bar truncates, price stays);
  0 related → hide; no price → Book/Enquire CTA; sold out → disabled + Notify-on-WhatsApp + JSON-LD
  OutOfStock; no reviews → hide buy-box rating; lazy blocks skeleton (no CLS).

## 3. Extra pages (frontend + presets; all section-composed, honest India-SMB defaults)
- **About** (/about, kind page): hero(compact) → image-with-text(story) → team(S6) → gallery → cta.
- **Contact** (/contact, kind page): hours-location(S4) → contact(legacy) → whatsapp-banner. **v1 "form" =
  click-to-contact (WhatsApp/call/email links)** — a real submitting form is Marketing-pillar (flag). No dead form.
- **Policies** (/policies/<handle>, kind policy): a 4-page starter set (refund-policy "Returns & Refunds",
  shipping-policy "Shipping & Delivery", privacy-policy "Privacy Policy", terms-of-service "Terms of
  Service"), each one `rich-text` section pre-filled with an EDITABLE honest default (return window/condition/
  who-pays/timeline; dispatch time/couriers/COD/estimate/tracking-on-WhatsApp). Grouped under a footer
  "Policies" column. "Add policy pages" seeds all four.
Per-page SEO on every extra page. **Page presets:** backend provides the starter section arrays (incl. the
policy prose) as page presets (one source, like section presets); the editor's "Add page" seeds them.

## 4. Header/footer across pages (SiteRenderer — additive, byte-identical when pages==0 && onHome)
PURE REFACTOR (byte-identical): extract `StoreHeader`/`StoreFooter`/`renderSections(sections)` so Home +
product + extra pages share chrome. SiteRenderer gains `onHome:boolean` + `config.pages`. Header: logo → `/`
when !onHome (keep `#top` on home); nav = home anchors + page links (page wins over a home about-section for
About/Contact); section-anchor hrefs become absolute (`/#shop`) off-home; **mobile hamburger sheet (gated on
pages>0** to keep legacy mobile byte-identical — the legacy "mobile nav hidden" gap is a separate follow-up).
Footer: preserve EXACTLY when pages==0 (incl. operator-identity line); when pages exist add columns Shop /
Pages / Policies / Contact (+ keep "Powered by SmartSeller"). Policies in the footer (Shopify convention).

## 5. Editor page switcher (S5 tree extension — frontend)
Page selector at the TOP of SectionTree: Home · Product template · About · Contact · Policies(group). The
tree + preview + SEO panel follow the selected page (Home→Config.Sections; page→Pages[i].Sections; Product
template→Config.ProductTemplate). "+ Add page" → chooser (About/Contact/Policies/Blank) → seeds the preset,
respects maxPages. Rename (validate handle, warn "changing the address breaks links"; v1 warn-only for
pages). Delete (inline confirm; Home + Product template NOT deletable). Per-page SEO (SeoEditor page-aware).
Preview renders the selected page — Product template → a real product-detail preview using the first
catalogue product (or SAMPLE_PRODUCTS[0]). Product-template tree: a fixed "Product details (core)" node
(ShowRelated/RelatedHeading/ShowReviews/Trust[]/SEOTitlePattern) + an appended-sections list. Nav
in_header/in_footer toggles per page row. Reuse all S5 machinery (drag/eye/add-drawer/blocks/undo) on the
current page's array.
**S8 assistant seam (NOTE ONLY, don't build):** assist scope gains optional page_handle (default = selected
page); ops apply within that page then the same Validate; SectionTree is index-based so it "just works". No
new op types/validator surface.

## 6. Validator limits (Go — clamp/trim/drop, never reject whole config)
maxPages=12; sections/page ≤ maxSections(12); under 256KB. Page.Handle `^[a-z0-9-]{1,40}$` unique + reserved
{p,cart,account,checkout,storefront,api,_next,policies,""} (policy pages live UNDER /policies/) → invalid/dup
drop the page. Page.Title ≤80; per-page SEO reuses the SEO caps. Kind ∈{page,policy} else page. rich-text
body ≤5000 flat text; width∈{narrow,wide}; align∈{left,center}. ProductTemplate: RelatedHeading ≤80;
SEOTitlePattern ≤70 (only {product}/{store}); Trust[] filtered to known badge ids; appended Sections
validated like any list. Product-page price/availability from the LIVE catalogue at request time (never
config) → no stale data.

## 7. Kept out: real submitting contact form (Marketing pillar); arbitrary custom pages (founder locked to
product+About/Contact/Policy); per-product bespoke layouts (one ProductTemplate); blog/CMS; gallery
lightbox/pinch-zoom (flag); recently-viewed/algo cross-sell (reuse relatedTo same-category); page-rename
redirect table (product id-handle gives free 301; page renames warn-only); mega-menu/nested nav/cart page;
multi-currency/size-guides/review-photos.
