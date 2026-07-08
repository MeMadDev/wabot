# WEBSITE_V4_PLAN.md — the builder that wins switchers

**Status:** 🟢 ACTIVE — scoped 2026-07-04 (pm-tech-lead + research), awaiting founder sign-off on §6.
**Owner:** the agent team via the dev-flow board (development slug: `website-v4`).
**Derives from:** the founder's brief (2026-07-04) + [MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md) (§5 Phase 1
"capture every lead") — subordinate to [MANIFESTO.md](../../MANIFESTO.md).
**Research inputs (read these first):**
[WEBSITE_V4_MARKET_RESEARCH.md](../research/WEBSITE_V4_MARKET_RESEARCH.md) (competitors, Shopify OS 2.0
model, section library, onboarding evidence, mobile bar) ·
[PRODUCT_IMPORT_RESEARCH.md](../research/PRODUCT_IMPORT_RESEARCH.md) (import mechanics — **empirically
verified 2026-07-04**: Shopify `products.json` public + zero-auth; WooCommerce Store API public).

---

## 0. The founder's brief (2026-07-04)

Many target users already run a store on Shopify/Wix/Dukaan. The builder must be good enough that
**switching to SmartSeller never feels like a downgrade** — Shopify users should feel at home in our
editor. Design must compete with Shopify; every site must feel **personalised**, not "same template as
everyone"; flawless on **mobile/tablet/laptop**; **import products from the user's existing store**
(paste a URL) so nobody re-enters a catalogue by hand; make **onboarding** smooth end to end; the
builder is the **acquisition wedge** for WhatsApp AI + the rest of the platform. Code + no-code: most
users can't code, but customization must be deep.

## 1. Program goal (North-Star framing)

**A Shopify/Wix/Dukaan merchant pastes their store URL and, inside 10 minutes, owns a site that looks
better than what they left, sells through WhatsApp, and never feels like a downgrade.** Moves every
North-Star metric: Conversion (mobile-CWV-fast, trust-rich storefronts), Revenue (first order sooner
via import + COD-first launch), Operational Efficiency (zero re-entry), CLV (the builder feeds the
WhatsApp lock-in). The lane is verified open (research Area 3): nobody in India combines instant AI
generation + Shopify-grade design + WhatsApp-native selling + one-paste import.

## 2. Strategy calls (locked at scope time)

1. **Import ships FIRST.** Shopify URL import is verified trivial (public paginated `products.json`,
   zero auth), touches nothing in the renderer (freeze-safe), works with today's builder, and is the
   switcher's first "they get me" moment. Every later slice demos with real merchant catalogues.
2. **Draft/publish safety lands before deep editing.** Today `SaveSite` writes straight to the config
   a published storefront renders (no draft state). A powerful editor without drafts is how owners
   wreck live stores. One migration, one compat story, early.
3. **The design system replaces "more templates."** Keep the 10 style descriptors (one renderer,
   data-driven variants); layer Shopify's actual variety mechanism on top: **global color schemes +
   per-section scheme picker + type/spacing/shape tokens**. Personalization = schemes × section
   variants × the owner's own content (reviews, products, Instagram). Never an 11th template.
4. **Sections/blocks/presets, not freeform canvas.** Shopify's OS 2.0 model is the familiarity layer
   for switchers, the safe target for the Generator→Validator loop, AND the reason every site stays
   fast and unbreakable. Presets (beautiful pre-filled defaults) are the "Add section" contract — an
   added section must never render as an empty grey box.
5. **No raw merchant JavaScript, permanently.** XSS/session risk on shared `*.smartseller.in`. The
   code path is: custom CSS (scoped, sanitized) + curated embeds + (maybe, §6.3) sanitized HTML. The
   real "code editor for non-coders" is the AI assistant (S8).

## 3. Hard constraints (every slice)

- **⛔ Meta-review freeze:** everything lives inside existing `/website` routes + the storefront
  renderer. No nav/route/default-theme changes. The reviewer's CRM walkthrough stays untouched.
- **0-token render rule:** the LLM emits content/config JSON only, never HTML/CSS; render = pure
  substitution. All AI edits pass the same server-side `Validate()`.
- **Published storefronts never change under an owner's feet:** config v2 is upgrade-on-read, proven
  **byte-identical** for all legacy configs via golden render snapshots; new fields default off; all
  migrations additive + idempotent.
- **Live bot untouched:** no slice modifies `internal/whatsapp`, the processor, or `smartseller-assistant`.
- Payments/delivery = a separate program (PAYMENTS_DELIVERY_PLAN); this program renders trust
  *content* only (badges, COD copy) and honours the seams.

## 4. The slices (each independently shippable; stage-gated per TEAM.md)

Pipeline per slice: pm-tech-lead (scope) → **product-designer (spec, on visual slices)** →
db-architect (where schema moves) → backend-engineer → frontend-engineer (parallel once the contract
is fixed) → security-auditor (mandatory gates listed) → qa-blackbox → pm-tech-lead review.

| # | Slice | Size | Ships | Security/QA gate |
|---|---|---|---|---|
| **S1** | **Product import v1 — "bring your store with you"** (Shopify URL + CSV engine) | M | Paste-URL import: detect → fetch `products.json` paginated → normalize (money deterministic; currency detected from a product page's JSON-LD/OG, non-INR **blocks** behind explicit confirm) → re-host images (Shopify `&width=1024`, re-encode ≤1024px → Supabase Storage; never hotlink) → preview/confirm table (deselect, bulk category, variant-squash/currency warnings) → idempotent upsert keyed `(workspace_id, source_platform, source_id)`. Header-map CSV engine (Shopify new+legacy). Async job + progress (mirrors `/api/bots/generate`). UI: "Import products" on `/products` + a step in `/website/new`. Gemini ONLY for linguistic tasks (description cleanup, category normalization, kind) via the existing generate→validate loop. Activation telemetry events start here. | **SSRF is the headline risk** (private-IP/redirect blocks, 10MB/page cap, ≤2 req/s, honest UA, per-workspace job rate limit); QA: golden-file tests vs the 6 captured real-store payloads, WAF→CSV fallback, re-import idempotency |
| **S2** | **Foundation: config v2 + section registry + draft/publish + versions** | L (riskiest) | Go **section registry** = single source of truth (typed settings: text/richtext/image+focal/color-scheme/range/select/checkbox/product-list/url; typed **blocks** with own settings + max counts; **presets**), served via `GET /api/website/registry`; `Validate()` enforces server-side; TS renderers hand-written per type + CI contract test (every type renders, every preset validates). **config_version 1→2 upgrade-on-read** (pure; golden snapshots prove byte-identical legacy rendering). **`draft_config`** column: edit→draft, Publish = atomic snapshot; Live/Draft badge; **`website_versions`** (publishes + rolling autosaves, one-click restore). Minimal schema-driven settings panel in the existing editor shell. | Sanitization paths for new setting types (extends `safeImageURL`); restore authz; **QA compat gate: every existing published store renders identically pre/post deploy — the program's most important test** |
| **S3** | **Design system: color schemes + tokens + curated looks** | M | Global **color schemes** (bg/text/heading/button roles, 4–6/site) + per-section scheme dropdown; type scale (font pickers + scale sliders), 4px spacing rhythm, shape tokens (radius/border/shadow); legacy `primary/accent` synthesizes scheme 1 **pixel-identical**. `ThemePresets` → 8–10 designer-curated full looks (contrast ≥4.5:1 enforced in Validate). Editor: global "Theme settings" panel distinct from section settings (Shopify's split). | QA: legacy-render regression + contrast audit; product-designer flagship spec + design-QA |
| **S4** | **Section library wave 1 — the India P0 spine** | L | 7 new types w/ presets + blocks + scheme support: `price-list` · `google-reviews` (live, from the Reviews pillar) · `hours-location` (hours + Maps embed) · `trust-strip` (UPI/COD/Razorpay badge + delivery/COD terms) · `whatsapp-banner` + **floating WhatsApp button as a theme setting** · `booking-cta` ("Book on WhatsApp") · `offer-festival` (genuine end dates; honest countdown only). Hero gains variants + focal point; `services` re-labelled "Featured products" w/ product-picker (id unchanged). | Maps/embed URL allow-listing; QA mobile matrix per section |
| **S5** | **Editor UX — the Shopify-familiar shell** | L | In `/website/editor`: left **section tree** (drag-reorder, eye-to-hide, click-to-edit, expandable blocks — Shopify's hierarchy + vocabulary), **"Add section" drawer** w/ visual preset previews + search, per-section settings + global theme gear, **undo/redo**, desktop/mobile/fullscreen preview, save-vs-publish w/ Live/Draft badge, copy/duplicate section. Deliberate beat-Shopify: true what-you-click-is-what-you-edit. | QA: drag/undo/mobile-editor scenarios; product-designer full editor spec first + design-QA (UI-quality bar: no chip grids) |
| **S6** | **Section library wave 2 — personality + proof** | M | `before-after` (72% of salon clients want real-work proof; no Indian builder has it) · `instagram-embed` · `video` (YouTube) · `faq` · `image-with-text` · `multicolumn` · about/team upgrade (member blocks) · gallery upgrade (focal points, aspect-ratio lock). | **Security gate on the embed sanitizer** (allow-list: instagram.com, youtube-nocookie.com, google.com/maps only) |
| **S7** | **Onboarding funnel rework + import wave 2** | M | Wizard becomes **import-first**: paste URL → platform detected → products import while AI drafts the site → preview with *their real products* → publish. WooCommerce URL + generic JSON-LD/OG/Gemini cascade + Wix/Dukaan/GMC CSV maps (reuses S1 engine). **Activation ladder** instrumented: signup → draft → publish → first edit → first order; 3-step checklist aimed at **first order** (step 1 auto-completed = endowed progress); celebrations at publish + first order; COD-first copy ("go live today, add online payment later"). (Vernacular generation: founder deferred — not in v1.) | Generic-scraper SSRF re-audit; QA personas: salon/boutique/home-chef/switcher-with-Shopify-URL |
| **S8** | **AI assistant — chat-to-edit** ("the code editor for non-coders") | M/L | Conversational editing in the editor: "make the hero about my Diwali offer" → LLM emits **config-JSON patches only** through registry `Validate()` (0-token render preserved; temp 0.4); per-section rewrite/regenerate; AI suggests sections by business type. Every AI change lands in the **draft** with undo. Copy per MANIFESTO §2.1: "tell SmartSeller what to change" — never "AI editor". | Prompt-injection gate (user text can't smuggle URLs/scripts past Validate); QA adversarial edit prompts |
| **S9** | **Multi-page: product pages + essential pages** | M/L | **Real product detail pages** (`<slug>.smartseller.in/p/<product>` — WhatsApp-shareable, indexable, Product JSON-LD; today products live only in a modal) + About/Contact/Policy pages as section-composed `pages[]` inside config JSONB (size caps validated); header nav auto-links; per-page SEO; page switcher in the editor tree. | QA: SEO/OG regression (share cards keep working); db-architect validates JSONB-vs-table + caps |
| **S10** | **Code escape hatches (bounded)** | S/M | **Custom CSS** (per-site, scoped to the storefront container, size-capped, sanitized — no `@import`/foreign `url()`), formalized embed allow-list; sanitized custom-HTML section ONLY if founder confirms (§6.3). **No raw JS, permanently.** | **security-auditor LEADS the spec** (the gate designs the cage); fuzz-tested server-side sanitizer; XSS corpus |
| **S11** | **QA/perf gate — the mobile bar** | M | Release gate: **p75 mobile green CWV on throttled 4G mid-range Android (LCP ≤2.5s, INP ≤200ms, CLS ≤0.1)**; image pipeline completion (srcset renditions 320/640/1024/1600, aspect-ratio boxes = zero CLS, preload hero, never lazy-load LCP); mobile commerce kit as defaults (sticky buy/book bar, persistent WhatsApp + cart, 48px targets, ≥16px inputs); matrix 360/768/1024/1440, no horizontal scroll at 320px; Lighthouse CI (perf ≥60, a11y ≥90). | qa-blackbox leads → frontend fixes → product-designer visual sign-off → pm final program review |

**Sequencing:** S1 ∥ S2 (disjoint surfaces) → S3 → S4 → S5 → S6 ∥ S7 → S8 → S9 → S10 → S11.
S5's design spec starts during S4's build. If the Meta review clears mid-program nothing changes here
(we never touch nav/routes); un-parking CRM_IA is a separate program.

## 5. The v1 section library (14 new + 7 legacy kept)

- **Legacy, rendering unchanged:** hero · services · gallery · about · testimonials · contact · cta
  (+ announcement bar).
- **Wave 1 (S4):** price-list · google-reviews · hours-location · trust-strip · whatsapp-banner
  (+ floating button as theme setting) · booking-cta · offer-festival.
- **Wave 2 (S6):** before-after · instagram-embed · video · faq · image-with-text · multicolumn
  (+ about/team and gallery upgrades).
- **Cut from the research's 20:** standalone countdown (dark-pattern hazard — countdowns exist only
  inside offer-festival bound to a real end date) · lead-capture/newsletter (Marketing pillar owns
  communications; wrong first ask) · blog (SEO slow-burn, wrong v1 audience) · logo strip (B2B) ·
  slideshow hero (4G perf risk; single-image hero with focal point wins).

## 6. Founder decisions — ✅ LOCKED (founder, 2026-07-04)

1. **Pay-to-go-live stays** (no free-publish badge). The entire trial is editable **with import** so
   the wow lands pre-paywall; free-publish-with-badge may be revisited post-Meta-review as a growth
   experiment.
2. **Multi-page = product pages + About/Contact/Policy pages only** (S9). No arbitrary pages in v1.
3. **Sanitized custom-HTML section: HELD → v2.** S10 ships custom CSS + curated embeds only. Raw JS
   stays out permanently. **RE-CONFIRMED 2026-07-07** by the S10 security spec
   ([WEBSITE_V4_S10_CODE_CAGE_SPEC.md](WEBSITE_V4_S10_CODE_CAGE_SPEC.md) §1.4): CRM auth is a Bearer
   token in `app.smartseller.in` localStorage (**no shared `.smartseller.in` cookie** → a storefront XSS
   can't steal a CRM/Meta-reviewer session), but the storefront CSP still ships `script-src
   'unsafe-inline'`, so custom HTML would make any sanitizer bypass live XSS on a branded subdomain.
   HTML is gated behind a dedicated future **storefront-hardening slice** (entry criteria: nonce-based
   CSP with no `unsafe-inline` + adopted fuzz-tested HTML sanitizer + confirmed origin isolation). Custom
   CSS is Shopify's real non-dev code lever, runs no script, needs no CSP change → ships in S10.
4. **Vernacular generation: NOT for now.** Dropped from S7 (revisit later; the LLM path makes it cheap
   whenever we want it).
5. **Booking = "Book on WhatsApp" CTA** (S4). Slot-picking calendar belongs to the Operations pillar.

## 7. Data-model asks (db-architect owns; all additive + idempotent)

1. `products`: nullable `source_platform`, `source_id`, `source_url`; partial unique index
   `(workspace_id, source_platform, source_id) WHERE source_id IS NOT NULL` (idempotent re-import
   key). Document the paise-internal → display-text `price` write convention (price is TEXT today;
   not redesigned in this program).
2. `import_jobs`: id, workspace_id, source, source_url, status
   (pending|fetching|preview_ready|importing|done|failed), counts, warnings jsonb, page checkpoint
   (resumable), timestamps; index `(workspace_id, created_at)`.
3. `website_config`: add `draft_config jsonb`, `config_version int not null default 1`,
   `published_at`; publish = atomic draft→config copy.
4. `website_versions`: workspace_id, config jsonb, kind (publish|autosave), created_at; retention
   (last ~20 publishes + rolling autosaves); index `(workspace_id, created_at desc)`.
5. Assess an assets/uploads tracking table (re-hosted import images + uploads: quota, orphan cleanup,
   rendition naming) — recommend, don't assume.
6. Pages stay inside config JSONB (S9) unless size analysis says otherwise; total-config size cap
   (~256KB) enforced in `Validate()`.
7. Housekeeping: two migration files share number `0006` — take `0016+` and confirm name-stable ordering.

## 8. Riskiest technical decisions — nailed in writing during S1/S2, before code

1. **Registry shape shared Go↔TS:** Go registry is authority; editor consumes `/api/website/registry`;
   TS renderers hand-written; CI contract test both directions. The settings-type vocabulary is the
   API forever — decide it once.
2. **Config versioning:** v1→v2 upgrade-on-read (pure, not persisted until save), proven byte-identical
   via golden render snapshots of real production configs captured before first deploy.
3. **Image pipeline:** fixed renditions at upload/import time (no on-demand transform service on
   free-tier Render); storage path convention decided once; **focal point stored per image from day
   one** (retrofitting is painful).
4. **Color-scheme compat:** legacy `primary/accent` → synthesized scheme reproducing today's exact
   rendered colors.
5. **Draft/publish/restore atomicity** + publish-time re-validation against the current catalogue
   (no dangling product ids live).
6. **SSRF containment for import** — security-auditor signs the fetcher design before backend builds.
7. **Undo/redo model** (client JSON stack) — decided in S5's spec, but S2's draft-state shape must not
   preclude it.

## 9. Deliberately NOT building (v1)

Raw merchant JS (permanent) · freeform drag-anywhere canvas · more templates / template marketplace ·
ongoing 2-way Shopify sync (one-time import + idempotent re-import only) · full-store migration
(orders/customers need admin credentials — LitExtension territory) · Meta/WhatsApp catalog import
(**engineering is small but `catalog_management` needs App Review — queue the permission only after
the current review clears**; detector seam noted in S1) · blog/CMS/newsletter/lead-capture (Marketing
pillar) · ONDC (research verdict: not an acquisition channel) · custom domains, WAF evasion, A/B
testing, real-time collab (later / on demand / never).

## 10. Team + process notes

- **New agent:** `product-designer` (`.claude/agents/product-designer.md`, added 2026-07-04) — specs
  before frontend work on visual slices, design-QAs after; read-only. **Ticket S0 adds it to the
  dev-flow roster** (`internal/devflow/devflow.go` Agents list) so board tickets can carry it.
- Board: development `website-v4`; tickets created per slice as it becomes active (S1 + S2 + S0 first;
  later slices ticketed as their predecessors near completion). CLI: `go run ./cmd/ticket ...`.
- Every slice ends: `go build/vet/test` + `npm run build` (web) green; live bot + a published
  storefront smoke-verified; migrations applied + verified on Supabase before dependent code deploys.
