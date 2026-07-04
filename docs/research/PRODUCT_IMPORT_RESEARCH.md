# One-Click Product Import ("Bring Your Store With You") — Research Report

**Date:** 2026-07-04. **All endpoint claims verified empirically on 2026-07-04 by live fetches**, not
from blog posts; where not verified live, confidence is marked. **Feeds:**
[WEBSITE_V4_PLAN.md](../plans/WEBSITE_V4_PLAN.md). **Companion:**
[WEBSITE_V4_MARKET_RESEARCH.md](WEBSITE_V4_MARKET_RESEARCH.md).

Target: user pastes their existing store URL (Shopify first; also WooCommerce, Wix, Dukaan,
Instagram) → products auto-import into the workspace catalogue (`products`: name, price paise,
description, category, images[], mrp, stock, variants single-option-group, kind).

---

## 1. Executive summary

- **Shopify is a solved problem with zero auth.** The public `https://<store>/products.json` endpoint
  works today on every Shopify store tested — allbirds.com plus four Indian stores
  (boat-lifestyle.com, sugarcosmetics.com, mcaffeine.com, bluetokaicoffee.com). It returns essentially
  everything our `products` table needs. The much-publicized 2025 "products API deprecation" applies
  **only to the authenticated Admin REST API** — the public storefront JSON is a different surface and
  is alive (response data carried today's `updated_at` timestamps).
- **WooCommerce is nearly as easy.** The Store API (`/wp-json/wc/store/v1/products`) is
  public-by-default, unauthenticated, and returns prices **already in minor units with an explicit
  currency code** — verified live on two stores. One tested store was walled by Azure WAF, which
  previews the main risk class.
- **Wix, Dukaan, Instagram have no public product API** → their paths are merchant CSV export upload
  (Wix, Dukaan), the Meta catalog Graph API behind `catalog_management` app review
  (Instagram/WhatsApp catalogs), and the generic AI scraper.
- **The generic fallback is viable but inconsistent**: of 6 live product pages tested, 3 had full
  Product JSON-LD, 2 had only OpenGraph `product:price:*` meta tags, 1 had neither. So: deterministic
  extractors first (JSON-LD → OG), Gemini extraction last — never for prices when structured data
  exists (aligns with the project's "prices never hallucinated" rule).
- **Two universal gotchas found empirically**: (a) `products.json` has **no currency field** and
  prices come as strings, sometimes comma-formatted (`"5,499.00"` on boat's OG tags); (b) source
  images are huge — one Shopify CDN original was **6.28 MB**, but appending `&width=800` shrank it to
  **292 KB**. Re-hosting to Supabase Storage with a resize param is mandatory, not optional.

---

## 2. Empirical verification — Shopify `products.json`

Fetched live from `https://www.allbirds.com/products.json?limit=1` (2026-07-04). Actual response snippet:

```json
{"products":[{"id":7205181653072,"title":"Men's Cruiser Terralux - Anthracite (Dark Gum Sole)",
"handle":"mens-cruiser-terralux-anthracite",
"body_html":"<p>Crafted using bio-fabrication, designed for movement…</p>",
"published_at":"2026-06-30T18:04:23-07:00","updated_at":"2026-07-04T07:58:41-07:00",
"vendor":"Allbirds","product_type":"Shoes","tags":["…"],
"variants":[{"id":41271112466512,"title":"8","option1":"8","option2":null,"option3":null,
  "sku":"A12400M080","available":false,"price":"135.00","grams":877,
  "compare_at_price":null,"position":1}]}]}
```

Field inventory (verified by parsing the live response):

- **product**: `id, title, handle, body_html, vendor, product_type, tags[], published_at, created_at,
  updated_at, variants[], images[], options[]`
- **variant**: `id, title, option1, option2, option3, sku, price` (string, e.g. `"135.00"`),
  `compare_at_price, available` (bool), `grams, position, featured_image, requires_shipping, taxable`
- **image**: `id, src, width, height, position, variant_ids[]`
- **options**: `[{name: "Size", position: 1, values: ["8","8.5",…]}]`

Verified behaviors:

| Check | Result (live, 2026-07-04) |
|---|---|
| Works on Indian stores | ✅ boat-lifestyle.com, sugarcosmetics.com, mcaffeine.com, bluetokaicoffee.com all returned product JSON |
| Pagination | ✅ `?limit=250&page=1` → 250 products; `&page=2` → 40 (last page short; empty array = done). Max `limit`=250; practical cap ~25,000 items ([Shopify community](https://community.shopify.com/t/how-to-paginate-or-get-a-list-of-all-products-using-domain-com-products-json/99991), [limits doc](https://shopify.dev/docs/api/usage/limits)) — irrelevant for SMBs |
| `/collections/<handle>/products.json` | ✅ works — useful for category mapping |
| `/products/<handle>.js` | ✅ works — **different shape**: price as integer cents (`"price":13500`), `description` not `body_html`, `type` not `product_type`. Prefer `products.json`; `.js` for single-product re-sync |
| robots.txt | ✅ allbirds robots.txt does **not** disallow `/products.json` (disallows /admin, /cart, /checkout, /search) |
| Currency field | ❌ **absent** — `"price":"135.00"` with no currency anywhere. Must detect separately (see risks) |
| Inventory quantity | ❌ absent — only boolean `available` per variant (quantity is Admin-API-only) |
| Blocked when | Password-protected (dev/paused) stores return the password page ([chatrank guide](https://chatrank.ai/guides/how-to-allow-a-bot-to-scrape-your-shopify-store)); stores can add WAF/Cloudflare challenges, but **merchants cannot disable the endpoint itself** ([community thread](https://community.shopify.com/t/how-can-i-prevent-scraping-of-products-json-on-my-shopify-store/369383)) |
| "Deprecation" | The Feb/Apr 2025 sunset was the **authenticated Admin REST** `/admin/api/*/products.json` → GraphQL ([release notes](https://shopify.dev/docs/api/release-notes/2025-01), [migration guide](https://www.lazertechnologies.com/insights/shopifys-rest-api-deprecation-and-graphql-migration-guide)). The public storefront `products.json` is unaffected — empirically alive today |

**ToS/ethics note:** we fetch a user's **own** store data at their explicit request (they paste their
URL and import into their own workspace). Same data any browser/Googlebot sees; robots.txt doesn't
disallow it; volume is one catalogue read, not continuous scraping. Low risk. Add a "This is my store"
checkbox to the import UI for the record, keep request rate polite (≤2 req/s), set an honest
User-Agent (`SmartSellerImporter/1.0 (+https://smartseller.in)`) with a browser-UA retry fallback.

---

## 3. Feasibility matrix

| Platform | Method | Auth needed | Data quality | Effort | Confidence |
|---|---|---|---|---|---|
| **Shopify (URL)** | `GET /products.json?limit=250&page=N` | **None** | **Excellent** — title, HTML desc, images (w/ dims), variants incl. option groups, price + compare_at, availability, type, tags. Missing: currency, stock counts | ~1–2 days | **Verified live** on 5 stores |
| **Shopify (CSV)** | User uploads dashboard export CSV | None (self-serve) | Excellent — includes inventory qty (which JSON lacks) | ~1 day | High — [official docs](https://help.shopify.com/en/manual/products/import-export/using-csv) |
| **WooCommerce** | `GET /wp-json/wc/store/v1/products?per_page=100&page=N` | **None** (public by design) | **Very good** — prices in minor units + `currency_code`, images, categories, `is_in_stock`; variation prices need per-variation follow-ups | ~1–2 days | **Verified live** on 2 stores; ["unauthenticated" per official docs](https://developer.woocommerce.com/docs/apis/store-api/) |
| **Wix (CSV)** | User exports CSV (≤5,000 rows) | None (self-serve) | Good (no digital products) | ~0.5 day (reuse CSV core) | High — [Wix help](https://support.wix.com/en/article/wix-stores-exporting-your-product-list) |
| **Wix (URL)** | Generic scraper: Product JSON-LD **auto-generated** on Wix product pages + OG price tags | None | Medium — per-page crawl; JSON-LD quirks (capitalized `Offers`, null offers seen) | Covered by generic path | **Verified live** + [Wix preset-markup docs](https://support.wix.com/en/article/understanding-preset-markups-for-your-sites-pages) |
| **Dukaan (URL)** | Generic scraper: **no** Product JSON-LD, but clean OG tags (`product:price:amount: 249`, `product:price:currency: INR`); server-rendered HTML; no public JSON API (probes 404'd) | None | Medium | Covered by generic path | **Verified live** on mydukaan.io/kpstore |
| **Dukaan (CSV)** | "Download CSV" from seller dashboard | None (self-serve) | Good | ~0.5 day | Medium-high — [Dukaan help](https://help.mydukaan.io/article/1038-how-to-update-products-on-dukaan) (columns unverified) |
| **Instagram / WhatsApp catalog** | Graph API `GET /{catalog-id}/products?fields=name,description,price,image_url,additional_image_urls,availability,retailer_id,brand,url` | **`catalog_management` via Meta App Review** + business asset token | Very good | Small code; **weeks of review gate** | High — [Meta docs](https://developers.facebook.com/docs/marketing-api/reference/product-catalog/products/), [permission](https://developers.facebook.com/docs/permissions/reference/catalog_management/) |
| **Google Merchant feed** | User pastes feed URL (XML/TSV) or uploads | None (user provides) | Very good — `g:price` includes currency ("499.00 INR"), `item_group_id` groups variants | ~1 day | High — [GMC spec](https://support.google.com/merchants/answer/7052112) |
| **Any other site** | `internal/scrape` crawl → JSON-LD → OG → Gemini extraction | None | Variable (3/6 test pages had Product JSON-LD; 5/6 had at least OG price) | ~2–3 days | Verified sampling + [Web Data Commons](https://webdatacommons.org/structureddata/schemaorg/): Product markup 594K → 2.6M sites |

---

## 4. Per-platform detail

### 4.1 Shopify URL import (build first)
- **Platform detection**: `GET <origin>/products.json?limit=1` returning JSON with a `products` array
  is itself the detector; corroborate with `cdn.shopify.com` in the homepage HTML.
- **Category**: use `product_type` (present on all tested stores), fall back to collection membership
  via `/collections.json` + per-collection products, or tags.
- **Images**: `images[].src` is `cdn.shopify.com/...` and accepts `&width=N` — **verified**: original
  6,284,483 bytes → 292,474 bytes at `width=800`. Fetch at `width=1024` for re-hosting.
- **Stock mapping**: all variants `available:false` → our `stock='0'`; otherwise `''` (untracked —
  quantities aren't public).

### 4.2 Shopify CSV fallback ("upload your export")
Current official column set (Shopify rolled out a renamed CSV format; from the
[official help page](https://help.shopify.com/en/manual/products/import-export/using-csv)):
`Title, URL handle, Description, Vendor, Product category, Type, Tags, Published on online store,
Status, SKU, Barcode, Option1 name, Option1 value, Option1 LinkedTo, Option2 name/value, Option3
name/value, Price, Price / International, Compare-at price, Compare-at price / International, Cost per
item, Charge tax, Inventory tracker, Inventory quantity, Continue selling when out of stock, Weight
value (grams), Weight unit for display, Requires shipping, Fulfillment service, Included / [markets],
Product image URL, Image position, Image alt text, Variant image URL, Gift card, SEO title, SEO
description, Google Shopping fields, Metafields, Collection`.

**Critical parser requirement:** many merchants hold older exports with **legacy headers** (`Handle,
Title, Body (HTML), Vendor, Type, Tags, Option1 Name, Option1 Value, Variant SKU, Variant Inventory
Qty, Variant Price, Variant Compare At Price, Image Src, Image Position…`). Build a
**header-map-driven parser** with synonyms for both generations. Structure: first row per handle =
product fields + first image; subsequent rows with same handle = additional variants and/or images.
CSV gives the one thing the JSON endpoint doesn't: **inventory quantity**.

### 4.3 WooCommerce
- **Store API** `GET /wp-json/wc/store/v1/products` is intentionally public: *"the Store API is
  unauthenticated and does not provide access to sensitive store data"*
  ([official docs](https://developer.woocommerce.com/docs/apis/store-api/)). Ships with Woo core
  (stable since 2022).
- **Verified live** (barefootbuttons.com, porterandyork.com). Key fields: `name, slug, description`
  (HTML), `short_description, sku, type` (simple/variable), `images[{src, thumbnail}], categories
  [{name}], tags, is_in_stock, stock_quantity` (often null), `attributes, variations[{id, attributes}]`,
  and the gem:
  ```json
  "prices": {"price":"195","regular_price":"195","sale_price":"195",
             "currency_code":"USD","currency_minor_unit":2}
  ```
  Prices **already in minor units** (for INR with `currency_minor_unit:2` these are paise directly)
  and **currency is explicit**. Best-quality price data of any source.
- **Pagination**: `x-wp-total` / `x-wp-totalpages` headers + `Link: rel="next"` (verified). `per_page` max 100.
- **Variable products**: list response gives variation ids + attribute names only; per-variation prices
  need follow-up `GET /wp-json/wc/store/v1/products/{variation_id}` (or accept the parent's
  `price_range`). Budget one extra request per variant.
- **Fallbacks**: `/wp-json/wp/v2/product` exists (verified) but has no prices — detection only. The
  `wc/v3` REST API needs consumer key/secret — skip for v1 (too much friction).
- **Live failure mode observed**: bluestarcoffee.eu answered with an **Azure WAF JS Challenge** page
  instead of JSON. Detect non-JSON → route the user to the CSV path (Woo dashboard has a built-in
  product CSV exporter) or generic scraper.

### 4.4 Wix
- **No public unauthenticated product API.** REST Catalog APIs (V1 query-products;
  [Catalog V3 rolling out Q4 2025](https://dev.wix.com/docs/api-reference/business-solutions/stores/catalog-v3/introduction))
  require an API key/OAuth from the site owner — keep as a later "connect Wix" option.
- **CSV export**: dashboard → Products → Export; ≤5,000 rows; digital products excluded
  ([Wix help](https://support.wix.com/en/article/wix-stores-exporting-your-product-list)).
- **Generic scrape works**: Wix **auto-creates Product JSON-LD preset markup** on every Wix Stores
  product page ([docs](https://support.wix.com/en/article/understanding-preset-markups-for-your-sites-pages)).
  **Verified live**: 1 JSON-LD block, `@type: Product` with `name, description, image, sku` — but
  quirks: offers key appeared capitalized (`"Offers"`) and null, while **OG meta tags carried the
  price** (`product:price:amount: 39.99`, `product:price:currency: USD`). Parser must be case-tolerant
  and merge JSON-LD + OG. Wix pages are heavy (1.68 MB HTML observed) — set fetch size caps.

### 4.5 Dukaan (mydukaan.io)
- **No public product JSON API found**: probed `api.mydukaan.io/api/{,v2/}store/<slug>/products/` →
  404s. Storefront HTML is server-rendered (products inline), assets on `dukaan.b-cdn.net` (a good
  platform-detection fingerprint).
- **Product pages have no JSON-LD Product** (only FAQPage/LocalBusiness) **but clean OG product tags**
  — verified live: `product:price:amount: 249`, `product:price:currency: INR`. The generic OG-based
  extractor handles Dukaan well.
- **Merchant CSV export exists**: "Download CSV" in the seller dashboard
  ([Dukaan help](https://help.mydukaan.io/article/1038-how-to-update-products-on-dukaan)).
- Validating: Dukaan itself ships a ["Shopify Importer" plugin](https://mydukaan.io/plugins/627ccee39602da0675bd29f0)
  — the exact feature we're building, in reverse.

### 4.6 Instagram / Meta Commerce catalog (incl. WhatsApp catalogs)
- **State 2025-26**: native in-app checkout deprecated (US transition June–Aug 2025), Shop tab gone;
  product tags route to the merchant's site
  ([GoDataFeed](https://www.godatafeed.com/blog/meta-is-dropping-native-checkout-on-facebook-and-instagram),
  [Feedonomics](https://feedonomics.com/blog/meta-removing-native-checkout/)). The **catalog**
  infrastructure remains (ads, tagging, and — key for India — **WhatsApp Business catalogs are the
  same Meta catalog objects**).
- **API path**: `GET /{catalog-id}/products` returns paged items with `name, description, price,
  sale_price, currency, image_url, additional_image_urls, availability, retailer_id, brand, condition,
  url, category` ([Meta reference](https://developers.facebook.com/docs/marketing-api/reference/product-catalog/products/)).
  Requires `catalog_management` permission
  ([permission ref](https://developers.facebook.com/docs/permissions/reference/catalog_management/))
  granted through **App Review** + the user granting our app access to their Business portfolio/catalog.
- **SmartSeller leverage**: we already have a Meta app with WhatsApp Embedded Signup submitted for
  review (2026-06-28) and the Instagram pillar built. Adding `catalog_management` to the same app's
  review scope makes "import your Instagram/WhatsApp catalog" a natural follow-on — many Indian SMBs'
  only digital catalogue *is* their WhatsApp Business catalog. **Gate: Meta review timeline, not
  engineering.** Verify the exact numeric format of `price` during the build spike.
- No first-class user-facing "export catalog" button in Commerce Manager → API is the real route.

### 4.7 Google Merchant Center feeds
Many Indian SMBs already generate a GMC feed via plugins. If the user pastes a feed URL or uploads the
file: `.xml` (RSS w/ `g:` namespace) or `.tsv`, attributes `id, title, description, link, image_link,
additional_image_link, price` ("499.00 INR" — **currency included**), `sale_price, availability,
condition, brand, gtin, product_type, item_group_id` (variant grouping)
([product data spec](https://support.google.com/merchants/answer/7052112),
[file guide](https://support.google.com/merchants/answer/12631822)). Cheap deterministic win; the
Content API (OAuth) is not worth it for v1.

### 4.8 Generic AI fallback (any URL)
Empirical reliability sample (6 product pages, 2026-07-04):

| Store (platform) | Product JSON-LD | OG product price meta |
|---|---|---|
| mcaffeine.com (Shopify, IN) | ✅ full, `price: 149.0, INR` | ✅ |
| bluetokaicoffee.com (Shopify, IN) | ✅ full, `price: 1000.0, INR` | ✅ |
| boat-lifestyle.com (Shopify, IN) | ❌ (no Product block) | ✅ `'5,499.00', INR` (note the comma) |
| porterandyork.com (WooCommerce) | ❌ (LocalBusiness only) | ❌ |
| mydukaan.io/kpstore (Dukaan) | ❌ | ✅ `249, INR` |
| wixsite.com store (Wix) | ⚠️ partial (quirky keys, offers null) | ✅ `39.99, USD` |

Industry-wide, Product markup adoption is large and growing — 594K → 2.6M sites
([Web Data Commons](https://webdatacommons.org/structureddata/schemaorg/)) because Google's merchant
listings require it ([Google ecommerce structured data](https://developers.google.com/search/docs/specialty/ecommerce/include-structured-data-relevant-to-ecommerce)).
Conclusion: the generic path is a **cascade** — (1) discover product URLs via `sitemap.xml`
(Shopify/Woo/Wix all emit product sitemaps) or internal-link crawl reusing `internal/scrape`; (2) per
page, parse JSON-LD Product (case/shape-tolerant, handle `@graph`); (3) fall back to OG/`product:`
meta; (4) only if both fail, hand page text to **Gemini with a strict JSON schema** (same
Generator→Validator loop as bot generation). AI is also right — even when structured data exists —
for: HTML→clean plain-text description (≤1000 chars), category normalization, and `kind`
classification (product vs service).

### 4.9 How the pros do it (validates the design)
- **LitExtension / Cart2Cart** (full-store migration): source store URL + **Admin API keys** (or a
  "bridge" PHP file); migrate products/customers/orders; entity-count pricing from ~$59
  ([LitExtension](https://litextension.com/), [Cart2Cart](https://cart2cart.net/)). Migrations 2–6 hours.
- **Matrixify** (Shopify app): installed in-store, Admin APIs internally, Excel/CSV; Basic 5,000
  products/job ([matrixify.app](https://matrixify.app/pricing/)).
- **Takeaway**: pro tools need admin credentials because they migrate *orders and customers*. For
  **catalogue-only** import — our case — public endpoints + CSV cover it with **zero credential
  friction**. Nobody serves "paste a URL, done" at ₹0 — a genuinely differentiating onboarding feature.

---

## 5. Recommended import pipeline design

```
URL pasted (or file uploaded)
   │
   ├─ 1. DETECT (deterministic, ~3 cheap probes)
   │    • GET <origin>/products.json?limit=1  → JSON w/ products[] ⇒ SHOPIFY
   │    • GET <origin>/wp-json/wc/store/v1/products?per_page=1 → JSON array ⇒ WOOCOMMERCE
   │    • homepage HTML sniff: wixstatic.com ⇒ WIX · dukaan.b-cdn.net|mydukaan.io ⇒ DUKAAN
   │    • *.myshopify.com / cdn.shopify.com in HTML ⇒ SHOPIFY (corroboration)
   │    • else ⇒ GENERIC
   │    • file upload: header-sniff ⇒ Shopify CSV (old/new) | Wix CSV | Dukaan CSV | GMC XML/TSV
   │
   ├─ 2. FETCH (deterministic Go, no LLM; polite: ≤2 req/s, honest UA + browser-UA retry,
   │    hard caps: 25 pages / 2,000 products / 10 MB per page)
   │    • Shopify: paginate limit=250&page=N until empty
   │    • Woo: per_page=100 until x-wp-totalpages; follow-up fetch per variation id
   │    • Generic: sitemap.xml → product-URL patterns → per-page JSON-LD → OG → Gemini
   │
   ├─ 3. NORMALIZE → []ImportedProduct (one intermediate struct all sources map into:
   │    name, pricePaise, mrpPaise, descriptionHTML, category, imageURLs, stock,
   │    variantGroup, kind, currency, sourceID, sourceURL)
   │    • money: strip commas/symbols → decimal → paise (deterministic, never AI)
   │    • currency: Woo/GMC/JSON-LD/OG give it; Shopify JSON does NOT →
   │      fetch ONE product page and read JSON-LD/OG priceCurrency (verified reliable)
   │    • AI (Gemini, JSON-mode, existing generate→validate loop) ONLY for:
   │      html→plain description (≤1000 chars), category normalization,
   │      kind (product|service), variant-axis choice when ambiguous
   │
   ├─ 4. IMAGES (async, concurrency-limited)
   │    • request resized source (Shopify: &width=1024; Wix: /v1/fit/w_1024; else cap 5 MB)
   │    • re-encode JPEG/WebP ≤1024px → upload Supabase Storage → replace URLs
   │    • never hotlink: sources rot, and Shopify CDN originals run to many MB (6.28 MB observed)
   │
   ├─ 5. PREVIEW (the trust step — mirrors the website-builder wizard)
   │    • table: image · name · ₹price · ₹MRP · category · variants summary · warnings
   │    • warnings: currency ≠ INR (block until user confirms), multi-option variants
   │      collapsed, images failed, description truncated
   │    • user can deselect rows / bulk-set category / edit inline → Confirm
   │
   └─ 6. IMPORT (idempotent)
        • upsert into products keyed by (workspace_id, source_platform, source_id)
        • re-import = update matched, add new, never silently delete
        • async job w/ progress endpoint (goroutine + status polling, like /api/bots/generate)
```

**Where AI is needed vs deterministic code** — the dividing line: *anything numeric or enumerable is
code; anything linguistic is Gemini.* Prices, stock, images, pagination, variant structure = code.
Description cleanup, category mapping, product-vs-service, and full-page extraction when a site has no
structured data = Gemini (with `Validate()`-style schema enforcement + temp 0.4).

**Build order (leverage → effort):** ① Shopify URL import (biggest target, verified easiest) → ② CSV
uploader with Shopify-old/new + Wix + Dukaan + GMC header maps (one parser core) → ③ WooCommerce URL →
④ generic JSON-LD/OG/Gemini importer → ⑤ Meta catalog import (queue the `catalog_management` review
scope now, ship when approved).

---

## 6. Shopify JSON → SmartSeller `products` field mapping

| Our column | Shopify `products.json` source | Transform |
|---|---|---|
| `name` | `title` | trim; respect WhatsApp/product limits |
| `price` (int paise) | `min(variants[].price)` | string → decimal → ×100; strip commas. Min variant price as base |
| `mrp` | `variants[i].compare_at_price` (of base-price variant) | same money transform; null → empty |
| `description` | `body_html` | strip HTML → plain text, keep bullets/line breaks, cap 1000 chars (optional Gemini cleanup) |
| `category` | `product_type`; fallback: first meaningful tag or collection handle | Gemini normalization to workspace categories on preview |
| `images` (URL array) | `images[].src` ordered by `position` | append `&width=1024` → download → re-host in Supabase Storage → our URLs |
| `stock` | `variants[].available` | all false → `'0'`; else `''` (untracked; CSV path can fill real counts from `Inventory quantity`) |
| `variants` (ONE group) | `options[0]` + `variants[]` | squash rules below |
| `kind` | — (not in Shopify) | default `product`; Gemini flags services on preview |
| *(new)* `source_platform`, `source_id`, `source_url` | `"shopify"`, `id`/`handle`, product URL | **needs 3 nullable columns via db-architect** — the clean dedup/re-import key |
| dropped | `vendor`, `sku`, `grams`, `tags` (beyond category hint), SEO fields | out of schema; don't force them in |

**Variant squash (3 option axes → our single `{name, options[]}` group):**
- 1 option (the common SMB case) → map directly: group name = `options[0].name`; each variant →
  `{label: option1, price: variantPaise if ≠ base, stock: '0' if !available else omit}`.
- 2–3 options → pick the **dominant axis**: the option whose values best explain price variance (else
  the one with most values); collapse duplicates keeping min price. If variant count ≤ ~12,
  alternatively concatenate labels ("Red / L") into one group. Always surface a preview warning
  ("Shopify had 2 options — we kept Size") so the owner can fix.
- > ~30 resulting options → truncate with warning (WhatsApp list limits apply downstream anyway).
- Same squash logic reused for Woo attributes and CSV Option1/2/3 columns.

---

## 7. Top 5 risks & mitigations

| # | Risk | Evidence | Mitigation |
|---|---|---|---|
| 1 | **Bot protection / WAF blocks the fetch** (Cloudflare default-blocks AI crawlers on new domains since 2025) | Hit live: bluestarcoffee.eu returned an Azure WAF JS-challenge page | Detect non-JSON/challenge responses; retry once with browser UA; low request rate; then degrade gracefully → "we couldn't reach your store — upload your export CSV instead" (CSV always exists). Never build headless-browser evasion |
| 2 | **Currency & money parsing** — Shopify JSON has *no* currency field; prices are strings, OG amounts can be comma-formatted; silently treating USD as INR corrupts a whole catalogue | Empirical: allbirds `"135.00"` (USD) indistinguishable in-payload from an INR store; boat OG `'5,499.00'` | Deterministic money parser (strip `₹,$`, commas → paise); detect currency from one product page's JSON-LD/OG `priceCurrency` (present on all 4 IN stores tested); if ≠ INR, **block import behind an explicit user decision**. Never auto-convert FX |
| 3 | **Image weight & hotlink rot** | Empirical: 6.28 MB PNG original; `&width=800` → 292 KB. Hotlinks break when the old store closes (the point of migrating) | Always re-host to Supabase Storage; request platform-resized variants (Shopify `width=`, Wix `w_`); re-encode ≤1024px JPEG/WebP; per-image 5 MB cap + total job cap; keep source URL for retry |
| 4 | **Variant model mismatch** (Shopify: ≤3 options × 100 variants; us: one option group) → silent data loss or absurd option lists | Live stores show multi-option products routinely | Dominant-axis squash (§6) + **visible preview warnings** + easy post-import edit in `/products`. Don't expand our schema for v1 — one group covers the Indian SMB 90% case |
| 5 | **Duplicate rows on re-import / partial-failure re-runs** | Name-matching alone duplicates on any rename | Add `source_platform + source_id + source_url` (nullable) to `products` (db-architect); upsert keyed on `(workspace_id, source_platform, source_id)`; fuzzy name-match only for CSV without stable ids; import job resumable (page checkpoint), never deletes |

Bubbling under: Shopify 25k-item pagination cap — log & cap at 2,000 for SMB sanity; JSON-LD shape
chaos (`@graph` wrappers, arrays, capitalized keys as seen on Wix) — tolerant extractor + golden-file
tests against the six real-store payloads captured in this session.

---

## 8. Key sources

- Empirical fetches (2026-07-04): allbirds.com, boat-lifestyle.com, sugarcosmetics.com, mcaffeine.com,
  bluetokaicoffee.com (Shopify); barefootbuttons.com, porterandyork.com (WooCommerce Store API);
  mydukaan.io/kpstore (Dukaan); rodeocreative.wixsite.com (Wix); bluestarcoffee.eu (WAF block)
- Shopify: [product CSV docs](https://help.shopify.com/en/manual/products/import-export/using-csv) ·
  [Admin REST deprecation notes](https://shopify.dev/docs/api/release-notes/2025-01) ·
  [pagination/25k limits](https://community.shopify.com/t/how-to-paginate-or-get-a-list-of-all-products-using-domain-com-products-json/99991) ·
  [can't-disable products.json thread](https://community.shopify.com/t/how-can-i-prevent-scraping-of-products-json-on-my-shopify-store/369383)
- WooCommerce: [Store API docs ("unauthenticated")](https://developer.woocommerce.com/docs/apis/store-api/) ·
  [products endpoint](https://developer.woocommerce.com/docs/apis/store-api/resources-endpoints/products/)
- Wix: [export product list](https://support.wix.com/en/article/wix-stores-exporting-your-product-list) ·
  [preset Product markup](https://support.wix.com/en/article/understanding-preset-markups-for-your-sites-pages) ·
  [Catalog V3](https://dev.wix.com/docs/api-reference/business-solutions/stores/catalog-v3/introduction)
- Dukaan: [CSV update/download](https://help.mydukaan.io/article/1038-how-to-update-products-on-dukaan) ·
  [their own Shopify Importer](https://mydukaan.io/plugins/627ccee39602da0675bd29f0)
- Meta: [Product Catalog products edge](https://developers.facebook.com/docs/marketing-api/reference/product-catalog/products/) ·
  [catalog_management permission](https://developers.facebook.com/docs/permissions/reference/catalog_management/) ·
  [native checkout deprecation](https://www.godatafeed.com/blog/meta-is-dropping-native-checkout-on-facebook-and-instagram)
- Google: [Merchant product data spec](https://support.google.com/merchants/answer/7052112) ·
  [ecommerce structured data](https://developers.google.com/search/docs/specialty/ecommerce/include-structured-data-relevant-to-ecommerce)
- Migration market: [LitExtension](https://litextension.com/) · [Cart2Cart](https://cart2cart.net/) ·
  [Matrixify pricing](https://matrixify.app/pricing/)
- Structured-data adoption: [Web Data Commons](https://webdatacommons.org/structureddata/schemaorg/)

**Bottom line:** ship Shopify-URL import first (verified trivial: paginated public JSON, ~1–2 days
incl. image re-hosting), back it with a universal CSV uploader (Shopify old+new, Wix, Dukaan, GMC),
add WooCommerce URL next, let the JSON-LD/OG/Gemini cascade catch everything else, and queue
`catalog_management` into the existing Meta app review so "import your WhatsApp/Instagram catalog"
lands when Meta approves.
