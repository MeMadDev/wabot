# Website Builder + Shared Catalogue — SmartSeller Plan

**Status**: 🟡 DRAFT — core scope LOCKED (D1/D2/D7/D8 decided 2026-06-07); remaining items for review
**Author**: Cross-functional team (PM · UX · Frontend · Backend · DB · AI/Token · Security · QA)
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md) · [DESIGN.md](../../DESIGN.md) · [PRD.md](../../PRD.md) · [TEAM.md](../../TEAM.md) · [TOKENS.md](../../TOKENS.md) · [CRM_PLAN.md](CRM_PLAN.md) · [WORKSPACE_PLAN.md](WORKSPACE_PLAN.md)

> This doc covers **two coupled changes**:
> - **Part 1 (small, ship first): Shared Product Catalogue** — lift Products to a top-level,
>   workspace-owned catalogue used by every channel (WhatsApp, Website, Instagram).
> - **Part 2 (major: the big build): Website Builder** — unlock the Website pillar with an
>   AI-assisted, template-based, Shopify-style no-code builder.
>
> They are coupled because the Website Builder *consumes* the shared catalogue. Products must
> become workspace-owned **before** the website can render them. So Part 1 lands first.
>
> Nothing here is built until this doc is reviewed, adjusted, and signed off (TEAM.md SOP §1).

---

## 0. Decisions to finalise before we build (read this first)

These are the real forks. Each has a **recommended** option (the team's pick) + rationale.
Change any of them in this doc, then we lock and build.

| # | Decision | Choice | Status | Why |
|---|---|---|---|---|
| D1 | Products: re-parent to workspace, or just lift the UI? | **Re-parent to workspace** (migration 0007) | 🔒 LOCKED | The whole premise is "one catalogue, every channel." A bot-owned catalogue can't be shared. Future-proof; aligns with [WORKSPACE_PLAN.md](WORKSPACE_PLAN.md). |
| D2 | Website editor depth in v1 | **Structured section editor** (edit text/images/colours/order per section), NOT free drag-and-drop | 🔒 LOCKED | Drag-and-drop canvas is XL effort + a worse experience for a non-technical salon owner. Sections are easier and still feel like Shopify's theme editor. |
| D3 | How the AI builds the site | **One bounded "content-only" generation call** → fixed template renders it. LLM never emits HTML/CSS. | ✅ Recommended | Token budget. Matches the existing "AI emits reference → server substitutes" pattern. See §7. |
| D4 | Voice ("mic") input | **Browser Web Speech API** (client-side, free) | ✅ Recommended | Zero backend tokens; works in Chrome/Edge/Android. Server STT (Whisper/Gemini audio) only if we later need iOS Safari parity. |
| D5 | Hosting / rendering of the live site | **Dynamic SSR route on a wildcard subdomain** `<slug>.smartseller.in`, reading `website_config` from Postgres — same pattern as the public `/chat/[botId]` page | ✅ Recommended | Zero per-view tokens, SEO-friendly, reuses our stack (Next.js on Vercel + Supabase). No static build step. |
| D6 | One site per workspace in v1? | **Yes** (1 workspace → 1 website, like 1 workspace → 1 bot today) | ✅ Recommended | Keeps routing + data model simple. Multi-site is Phase G+. |
| D7 | Scope of v1 templates | **3–4 polished templates** covering salon/service, boutique/retail, food/home-chef, generic | 🔒 LOCKED | Quality over quantity. Each template is hand-built once (0 tokens forever). |
| D8 | What "Buy / Book" does on the live site | **Full Orders + Payments system** (Part 2B): website checkout → payment screen → order created → owner tracks it in the CRM → status updates pushed to the customer on **WhatsApp**. Payment provider is **pluggable**: a **dummy/sandbox Paytm-style screen now** (so we can test the full flow), real gateways (Paytm/Razorpay/UPI) swapped in later. | 🔒 LOCKED | The user's vision: the website isn't a brochure — it takes real orders + payments and feeds them back to WhatsApp for fulfilment tracking. Pluggable provider = ship/test now, integrate real later with no rework (mirrors the swappable `llm.Provider` decision). |

**Open questions parked for their phase** are listed in §13.

---

# PART 1 — Shared Product Catalogue (small, ship first)

## 1. PM — what & why

Today a business owner adds products **inside the WhatsApp bot**. That made sense when WhatsApp
was the only channel. Now products must power **WhatsApp + Website + Instagram + Marketing**.

New mental model the user experiences:

```
Sign in → Add your Products (once)  ─┬─► WhatsApp AI shows them as catalogue/cards
                                     ├─► Website lists them as a shop
                                     ├─► Instagram (future) links to them
                                     └─► Marketing (future) promotes them
```

**Smallest lovable change:** move **Products** to a **top-level sidebar item** (above the channels),
backed by a **workspace-owned catalogue**. Every channel reads the same list. "Add once, sell everywhere."

## 2. Architect — the data-model change (D1)

Current: `products.bot_id` → products belong to a bot. CRUD at `/api/bots/{id}/products`.
Target: products belong to the **workspace**; channels reference them.

```
workspaces
   └── products   (workspace_id)   ← the shared catalogue (source of truth)
   └── bots       (workspace_id)   ← WhatsApp bot READS the workspace catalogue
   └── website_config              ← Website READS the workspace catalogue (Part 2)
```

This is the same shape [WORKSPACE_PLAN.md](WORKSPACE_PLAN.md) §2 anticipated ("workspace owns the data").

## 3. DB Engineer — migration 0007 (additive, idempotent, live-bot-safe)

Follow the non-negotiables in TEAM.md §"Non-negotiables": additive, backfill, then enforce. Never
break the live `indian-blocks-print` bot.

```sql
-- Migration 0007_products_workspace.sql  (run on Supabase BEFORE deploying code)

-- 1. add workspace_id (nullable first)
ALTER TABLE products ADD COLUMN IF NOT EXISTS workspace_id UUID REFERENCES workspaces(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS products_workspace_idx ON products (workspace_id);

-- 2. backfill: every product inherits its bot's workspace
UPDATE products p
SET    workspace_id = b.workspace_id
FROM   bots b
WHERE  p.bot_id = b.id AND p.workspace_id IS NULL;

-- 3. verify (must return 0 before step 4):
--    SELECT COUNT(*) FROM products WHERE workspace_id IS NULL;

-- 4. after verify: enforce NOT NULL
--    ALTER TABLE products ALTER COLUMN workspace_id SET NOT NULL;

-- 5. keep bot_id for now (nullable) for backward-compat during transition.
--    The WhatsApp processor switches to reading by workspace_id (see §4).
```

Mirror the schema change in `schemaSQL` (`internal/bot/postgres.go`) per TEAM.md.

## 4. Backend — store & processor changes

- **New workspace-scoped product methods** on `Store` / `PostgresStore`:
  `ListProductsByWorkspace`, `SaveProductInWorkspace`, `DeleteProductInWorkspace`,
  `ReplaceProductsInWorkspace` (mirror the existing bot-scoped CRUD).
- **Processor reads the workspace catalogue.** `Processor.Reply` currently loads a bot's products
  via `ProductLister.ListProducts(botID)`. Switch to load by the bot's `workspace_id`. The
  `productInstructions` / `expandProducts` / catalogue-substitution logic is **unchanged** — only
  the source query changes. (This is the live-bot risk surface → regression test it.)
- **New top-level API** (workspace-scoped, behind `requireWorkspace`):
  ```
  GET    /api/products            list the workspace catalogue
  POST   /api/products            add
  PUT    /api/products/{id}       edit
  DELETE /api/products/{id}       delete
  ```
  Keep the old `/api/bots/{id}/products` as a thin alias during transition (or 301 → top-level).
- **Generation auto-fill** (`bot.GenerateBotConfig`) writes products to the **workspace** catalogue.

## 5. Frontend — lift Products to top-level

- **Sidebar (`web/components/Sidebar.tsx`)**: add **Products** as a top-level item directly under
  Dashboard, above Website/WhatsApp. Icon = box/catalogue. It is no longer nested under WhatsApp.
- **New page `web/app/products/page.tsx`**: workspace-scoped catalogue (reuse the existing
  `web/app/bots/[id]/products/page.tsx` UI almost verbatim — same `<Product>` editor, just hits
  `/api/products`). The CRM-quality dropdown/inline-edit standard from `[[feedback_ui_quality]]` applies.
- **WhatsApp → Products sub-tab** becomes a **pointer**: a thin page that says "Products are shared
  across all channels" with a button → top-level Products. (Per CRM_PLAN.md §8 decision: same data,
  shown in both contexts.) Avoid two diverging editors.
- **Website → Products** (Part 2) points to the same top-level page.

## 6. QA / Security (Part 1)

- Regression: live bot still shows its catalogue (load-by-workspace returns the same rows). **Gate:**
  "verify `indian-blocks-print` still answers + lists products."
- Authz: user B's `/api/products` never returns user A's products (workspace scoping, same as bots).
- Build green: `go build/vet/test`, `npm run build`.

**Part 1 ships independently and de-risks Part 2.**

> ✅ **PART 1 BUILT (2026-06-07).** Migration `0007_products_workspace.sql` (add `products.workspace_id`,
> relax `bot_id` to nullable, backfill from each product's bot, index) + mirrored in `schemaSQL`.
> Backend: workspace-scoped product CRUD (`ListProductsByWorkspace`, `SaveProductInWorkspace`,
> `DeleteProductInWorkspace`, `ReplaceProductsInWorkspace`) on `PostgresStore`; `ProductWorkspaceLister`
> interface; `Processor.loadCatalogue` reads by the bot's `workspace_id` (falls back to bot-scoped in
> dev). API: top-level `/api/products` routes (workspace-scoped handlers); bot-scoped routes kept as
> aliases; generation seeding writes the workspace catalogue. Frontend: top-level **Products** sidebar
> item + `/products` page; WhatsApp Products sub-tab → pointer. Go + web builds green; unit tests for
> the catalogue-source selection. **⚠️ Run migration 0007 on Supabase + verify the NOT-NULL backfill
> before deploy; live-bot gate: confirm `indian-blocks-print` still lists its catalogue.**

---

# PART 2 — Website Builder (the major build)

## 7. The token-frugal architecture (AI/Token Engineer — read first) 🪙

> The #1 constraint from the brief: **"I don't want to exhaust tokens building the website."**
> The architecture below is designed so a whole website costs roughly **ONE** bot-generation-sized
> LLM call — and **every page view costs zero tokens**.

### 7.1 The golden rule

**The LLM writes *content* (a small JSON of copy), never *code* (HTML/CSS/layout).**
Templates are pre-built static React components. The server/renderer substitutes the AI's content
into the fixed template. This is exactly the pattern already proven in this codebase:
- Templates → "AI emits `{"type":"template","name":...}`, server substitutes EXACT content."
- Products → "AI emits `{"type":"product"}`, server substitutes exact card."
- Bot gen → "scrape URL → AI drafts a structured config (not free prose)."

We extend the *same* idea to websites.

### 7.2 What the website is — a `WebsiteConfig` JSON (not HTML)

```jsonc
{
  "template": "salon-elegant",            // which static template (0 tokens — it's code)
  "theme":    { "preset": "warm-rose",    // hand-designed colour/font preset (0 tokens)
                "primary": "#b45309", "accent": "#f59e0b", "font": "Poppins" },
  "business": { "name": "Glow Salon", "tagline": "...", "about": "...(2–3 short paras)",
                "phone": "...", "whatsapp": "...", "address": "...", "hours": "..." },
  "sections": [
    { "type": "hero",     "heading": "...", "subheading": "...", "cta": "Book on WhatsApp" },
    { "type": "services", "heading": "Our Services", "productIds": [12, 15, 18] },  // ← refs catalogue
    { "type": "gallery",  "imageIds": [...] },
    { "type": "about",    "heading": "...", "body": "..." },
    { "type": "testimonials", "items": [...] },
    { "type": "contact",  "heading": "Visit us", "mapEmbed": false }
  ],
  "seo": { "title": "...", "description": "...", "keywords": [...] }
}
```

Products are **referenced by id** from the shared catalogue (Part 1) — never duplicated, never
re-emitted by the LLM. Images come from product images / uploads, never AI-generated URLs (we already
learned this lesson — Phase C "no hallucinated image URLs").

### 7.3 Where tokens are spent (and where they are NOT)

| Step | LLM call? | Token cost |
|---|---|---|
| Pick a template | ❌ static gallery | 0 |
| Pick a colour theme | ❌ preset swatches | 0 |
| Voice → text ("mic") | ❌ browser Web Speech API | 0 (client-side) |
| **Generate site content** (the one call) | ✅ **1 bounded call** | ~1 generation (~bot-gen size). Input = description + section schema + product names already in catalogue. Output = small copy JSON. |
| Optional: pull from existing URL | ♻️ reuse `internal/scrape` (already built) | scrape is free; folds into the same one call |
| Editing (text/images/colours/order) | ❌ direct user edits to the JSON | 0 |
| "Rewrite this section" (opt-in) | ✅ tiny per-section call | minimal, user-triggered only |
| **Rendering the live site (every visitor)** | ❌ pure code render | **0 per view** |

Net: **one generation per website**, plus optional tiny user-triggered rewrites. No per-view cost.
This is dramatically cheaper than any "LLM writes the HTML" approach (which would re-emit thousands
of tokens of markup and hallucinate layout).

### 7.4 Generation = the proven Generator → Validator loop

Reuse `internal/bot`'s pattern: meta-prompt encodes the `WebsiteConfig` schema → Gemini JSON mode →
deterministic Go validation (every section known, every `productId` exists in the catalogue, copy
within length caps) → bounded self-correct (≤2). Thinking off, temp ~0.4 (anti-hallucination), longer
client timeout (it's a one-shot, like bot-gen). **No LLM on the render or edit path** (TOKENS.md latency rule).

## 8. PM — the Website pillar, scoped

**User:** Priya, salon owner (CRM_PLAN.md persona). She wants a real website in **minutes**, from her
phone, with zero design skill. She already added her products. The site must feel **hers** and be
**connected to WhatsApp** so visitors become chats/orders.

**v1 delivers:**
1. Pick a template (3–4, by business type).
2. Describe the business (type **or 🎤 speak**) — pre-filled from her bot's info + products if present.
3. Pick a colour theme (swatches).
4. AI generates a complete, populated site → lands in the editor.
5. Edit any section (text, images, which products, order, colours).
6. Preview → **Publish** → live at `<slug>.smartseller.in`.
7. Visitors **place real orders + pay** on the site (Part 2B) → the order lands in the owner's CRM
   **Orders** inbox → owner updates status → the customer gets a **WhatsApp** update. The website,
   the catalogue, the payment, and the fulfilment chat are **one connected loop**.

**Explicitly NOT in v1** (defer): custom domains, multi-page sites, drag-and-drop canvas, blog,
A/B testing, advanced analytics, third-party app store. *(Checkout/payments ARE in scope now — but
behind a dummy/sandbox provider; see Part 2B + D8.)*

**The differentiator** (vs Shopify/Wix/Durable): the site is *natively wired to WhatsApp AI, a
shared catalogue, AND an order+payment pipeline that reports back to WhatsApp*. One product list →
website + chat + (soon) Instagram; one order → paid on the site, fulfilled and tracked over WhatsApp.
That closed loop is the SmartSeller wedge.

### 8.1 Competitive scan (what good builders provide → what we adopt)

| Platform | Their strength | We adopt in v1 | We defer |
|---|---|---|---|
| **Shopify** | themes + section editor, products, SEO, analytics, domain | section editor, products, basic SEO | checkout, apps, custom domain |
| **Wix ADI / Durable / 10Web** | "describe your business → AI builds it" | **exactly our generate flow** | full ADI re-layout |
| **Squarespace** | beautiful templates, polish | hand-crafted templates | template marketplace |
| **Linktree / Beacons** | dead-simple link-in-bio | our simplest template = a 1-pager | — |
| **Framer/Webflow** | pro visual canvas | (intentionally NOT — too complex for Priya) | drag-and-drop |

## 9. UX Designer — the flow must be flawless & fabulous ✨

The brief: **"the website-making flow should be flow-less and fabulous; the user will find it very
easy to build."** This is the make-or-break of the feature.

### 9.1 Creation wizard — 4 steps, ~60 seconds, full-screen, delightful

```
┌──────────────────────────────────────────────────────────────────────┐
│  ●───○───○───○         Build your website            [Save & exit]     │
├──────────────────────────────────────────────────────────────────────┤
│  STEP 1 — Choose a style                                               │
│  Big visual template cards (live thumbnail previews), filtered by      │
│  business type chips: [Salon] [Boutique] [Food] [Clinic] [General]     │
│  Hover/tap = bigger preview. One tap selects. [Continue →]             │
├──────────────────────────────────────────────────────────────────────┤
│  STEP 2 — Tell us about your business                                  │
│  ┌────────────────────────────────────────────────────┐  🎤            │
│  │ "We're a family salon in Jaipur, 12 years..."      │  (tap to speak)│
│  └────────────────────────────────────────────────────┘                │
│  • Pre-filled from your WhatsApp bot's info if it exists.              │
│  • Your products are auto-included — no retyping.                      │
│  • Optional: "Have a site already? Paste the link" → we read it.       │
│  [← Back]  [Continue →]                                                 │
├──────────────────────────────────────────────────────────────────────┤
│  STEP 3 — Pick your colours                                            │
│  6 hand-designed theme swatches (colour + font preview). One tap.      │
│  [← Back]  [✨ Generate my website]                                     │
├──────────────────────────────────────────────────────────────────────┤
│  STEP 4 — Generating… (delightful 10–20s state)                        │
│  Animated checklist: "Writing your headline ✓ · Laying out services ✓  │
│  · Adding your products ✓ · Polishing ✓"  → drops into the EDITOR.     │
└──────────────────────────────────────────────────────────────────────┘
```

UX principles: **never a blank page** (always pre-filled/generated), one decision per step, big
tap targets (mobile-first — she's on a phone), instant visual feedback, the magic moment is Step 4
revealing a finished site. Voice button is prominent and friendly (not hidden).

### 9.2 The editor — Shopify-like, simpler (D2: section-based, not drag canvas)

```
┌───────────────┬──────────────────────────────────────┬───────────────┐
│ SECTIONS      │           LIVE PREVIEW                │  EDIT PANEL    │
│ (reorderable) │     (iframe, true-to-publish)         │ (contextual)   │
│ ▸ Hero      ⠿ │                                      │ Selected: Hero │
│ ▸ Services  ⠿ │   [ renders the chosen template      │ Heading [____] │
│ ▸ Gallery   ⠿ │     with the WebsiteConfig live ]    │ Sub     [____] │
│ ▸ About     ⠿ │                                      │ CTA → WhatsApp │
│ ▸ Contact   ⠿ │                                      │ Image [pick▾]  │
│ + Add section │                                      │ ✨ Rewrite copy │
├───────────────┴──────────────────────────────────────┴───────────────┤
│ Theme: colours · fonts · logo   |   [Preview]  [Publish ▸]            │
└──────────────────────────────────────────────────────────────────────┘
```

- **Section list**: reorder (↑↓ or drag handle ⠿), toggle visibility, add from a library, delete.
- **Click a section → edit its fields** in the right panel (text inputs, image picker from product
  images/uploads, choose which products to feature). All edits are **direct JSON edits — 0 tokens**.
- **✨ Rewrite copy** per section = opt-in tiny LLM call (the only in-editor token spend).
- **Theme bar**: change colours/fonts/logo globally, live.
- **Preview** (new tab, exactly what publishes) · **Publish** (goes live).
- Empty/guidance states everywhere (TEAM.md UI/UX hat): InfoDots, "why this matters" hints.

### 9.3 Website sidebar dropdown — "what should be in there?" (the brief's question)

Mirror the WhatsApp 6-tab pattern so the CRM feels consistent. Proposed **Website** sub-nav:

```
Website ▼
  └─ Overview          status (Draft/Published), live URL + copy + QR, visitors, "Edit site"
  └─ Design / Editor   the visual editor (template, theme, sections)   ← the core
  └─ Pages             Home (v1).  About/Contact/Catalogue/Booking = later
  └─ Products          → points to the shared top-level Catalogue (Part 1)
  └─ Domain            free <slug>.smartseller.in now; custom domain = Phase G
  └─ SEO               title, description, keywords, social preview image, Google verify
  └─ Analytics         visitors / top sections (basic; "coming soon" acceptable for v1)
  └─ Settings          slug, publish/unpublish, connect-WhatsApp CTA, delete site
```

v1 must-haves: **Overview, Design/Editor, Domain (subdomain), SEO, Settings.** Pages/Analytics can
ship as light/"coming soon" and fill in during G2.

## 10. Frontend Engineer — implementation notes

Next.js **16** (read `web/AGENTS.md`: `params` is a Promise, use `useParams()`; `NEXT_PUBLIC_*` bake at build).

### 10.1 New files (admin (CRM) side, in `web/`)

```
web/app/website/page.tsx                 → REPLACE the "coming soon" stub with the Overview
web/app/website/editor/page.tsx          → the section editor (client)
web/app/website/new/page.tsx             → the 4-step creation wizard
web/app/website/domain/page.tsx          → subdomain + (later) custom domain
web/app/website/seo/page.tsx             → SEO fields
web/app/website/settings/page.tsx        → publish/unpublish, slug, delete
web/components/website/TemplateGallery.tsx
web/components/website/ThemePicker.tsx
web/components/website/VoiceInput.tsx     → Web Speech API wrapper (graceful fallback to typing)
web/components/website/SectionList.tsx
web/components/website/SectionEditor.tsx
web/components/website/LivePreview.tsx    → iframe rendering the storefront route w/ draft config
web/components/website/templates/*        → the static template components (shared with the renderer)
```

### 10.2 The public storefront renderer (D5)

```
web/app/storefront/[slug]/page.tsx        → SSR: fetch published WebsiteConfig by slug, render template
                                            (same "no chrome, bypass sidebar" treatment as /chat/* in Chrome.tsx)
```
- Vercel **wildcard subdomain** `*.smartseller.in` → middleware rewrites `<slug>.smartseller.in`
  to `/storefront/<slug>`. (Decision D5: confirm whether this lives in `web/` or a new `storefront/`
  Vercel project — see §13 OQ-1.)
- Server component → SEO-friendly (real `<title>`/meta from `seo`). **0 tokens.**
- "Order/Book" CTA → the **checkout + payment flow** (Part 2B), which creates an order and notifies
  WhatsApp. (A lightweight template can still offer a plain "Chat on WhatsApp" button alongside.)
- Templates render from the **same** component set used by `LivePreview`, so the editor preview is
  pixel-true to the published site.

### 10.3 Reuse, don't rebuild

`Product` editor, stat-card components, the dark theme tokens (`globals.css`), `Chrome.tsx`
bypass mechanism (`/chat/*` → extend to `/storefront/*`), and the scrape→generate API shape (mirror
`generateBot`). Voice input degrades gracefully where Web Speech API is unavailable (show typing only).

## 11. Backend / DB Engineer — Website data & APIs

### 11.1 Migration 0008 — `website_config` (one site per workspace, D6)

```sql
-- Migration 0008_website.sql (additive, idempotent)
CREATE TABLE IF NOT EXISTS website_config (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL UNIQUE REFERENCES workspaces(id) ON DELETE CASCADE,
    slug          TEXT        UNIQUE,          -- <slug>.smartseller.in (null until first publish)
    template      TEXT        NOT NULL DEFAULT '',
    config        JSONB       NOT NULL DEFAULT '{}',   -- the WebsiteConfig
    published     BOOLEAN     NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS website_workspace_idx ON website_config (workspace_id);
CREATE INDEX IF NOT EXISTS website_slug_idx      ON website_config (slug) WHERE slug IS NOT NULL;
```
Mirror in `schemaSQL`. Slug: auto-generated from business name, uniqueness-checked, user-editable later (OQ-2).

### 11.2 New package `internal/website` + APIs

```
internal/website/
  config.go      WebsiteConfig types + Validate() (known sections, productIds exist, length caps)
  generate.go    GenerateWebsite(desc, template, theme, products, scraped) → WebsiteConfig
                 (reuses the bot Generator→Validator→self-correct pattern; thinking off; temp 0.4)
  templates.go   template registry (id, name, business-type, section schema, theme presets)
  store.go       WebsiteStore: Get/Save/Publish/Unpublish (workspace-scoped) + GetBySlug (public)
```

```
# Admin (authed, requireWorkspace):
GET    /api/website                  current workspace's site (or empty)
POST   /api/website/generate         { template, theme, description, url? } → draft WebsiteConfig (NOT saved)
PUT    /api/website                  save the (edited) config
POST   /api/website/section/rewrite  { sectionId, config } → one section's regenerated copy (tiny call)
POST   /api/website/publish          set published=true, ensure slug
POST   /api/website/unpublish
GET    /api/website/templates        static template + theme metadata (no LLM)

# Public (UNAUTHENTICATED, own router/CORS like /public — Phase E precedent):
GET    /public/site/{slug}           published WebsiteConfig for SSR render (read-only, cached)
```

### 11.3 Reuse the scrape pipeline

`internal/scrape` already fetches a URL → text + image URLs (built for bot-gen, currently also used
there). The "paste your existing site" option in wizard Step 2 reuses it — **no new scraping code**.

# PART 2B — Orders & Payments (the order pipeline) 🛒💳

> Decision D8: the website takes **real orders + payments** and reports fulfilment back to WhatsApp.
> Built **pluggable**: a **dummy/sandbox Paytm-style screen now** (test the whole flow end-to-end
> with fake payments), real gateways swapped in later **with no rework**. This mirrors the locked
> swappable-`llm.Provider` decision — provider behind an interface, chosen by config.

## 11A. The order loop (PM + Architect)

```
Visitor on <slug>.smartseller.in
   │ taps "Add to cart" on products (from the shared catalogue)
   ▼
Cart → Checkout (name, phone, address)
   │
   ▼
Payment screen  ──[ DUMMY/SANDBOX now: Paytm-style mock, click "Pay" → success/fail ]
   │            ──[ REAL later: Paytm / Razorpay / UPI via the same PaymentProvider interface ]
   ▼
Order created (status: paid / pending) ──► stored against the workspace
   │
   ├─► appears in the owner's CRM  →  WhatsApp ▸ Orders  (the unified order inbox)
   │        owner updates status: confirmed → packed → shipped → delivered
   │                                   │
   │                                   ▼
   └─────────────────────────► customer gets a WhatsApp status update at each step
                                (uses the bot's WhatsApp number; 24h-window rules apply — see note)
```

**Vendor/owner view:** every web order shows customer + items + amount + payment status; the owner
moves it through fulfilment statuses; each change can notify the customer on WhatsApp. This is the
"orders vendor … track from there … update on WhatsApp" system from the brief.

**Relationship to today's "Orders & Enquiries":** the existing Orders page is driven by the `events`
table (the bot *flags* an order/enquiry from a chat — a lightweight signal). The **new** `orders`
table holds **structured web orders** (line items + amount + payment). v1: show web orders in the
same Orders area, clearly tagged by source (`web` vs `whatsapp`). Long-term they unify into one
order inbox. (See OQ-8.)

## 11B. Pluggable payments (Backend + Security) — dummy now, real later

Mirror `llm.Provider`: a `payment.Provider` interface, selected by env/config. **No gateway code on
the critical path until we choose one** — but the order/checkout flow is built against the interface
now, so swapping the dummy for Paytm/Razorpay later is a config + one adapter, not a refactor.

```go
// internal/payment/provider.go
type Provider interface {
    // CreateIntent starts a payment for an order; returns what the storefront needs to render
    // the pay screen (an order ref, amount, and provider-specific params/redirect/token).
    CreateIntent(ctx context.Context, o Order) (Intent, error)
    // Verify confirms a payment result (callback/redirect/webhook) and returns the outcome.
    Verify(ctx context.Context, ref string, payload map[string]any) (Result, error)
}

// internal/payment/dummy.go  — DummyProvider: renders a mock pay screen; "Pay" → instant success
//                               (and a "Fail" button to test the failure path). Zero real money.
// internal/payment/paytm.go   — (LATER) real Paytm adapter behind the same interface.
// internal/payment/razorpay.go— (LATER) real Razorpay/UPI adapter.
```

- Provider chosen by `PAYMENT_PROVIDER` env (`dummy` default; `paytm`/`razorpay` later) — same
  shape as `LLM_PROVIDER`.
- **Security (non-negotiable):** real gateway keys live in env/secrets, never in the repo or sent to
  the frontend. Verify every gateway callback signature (like we verify the WhatsApp webhook HMAC).
  **Never trust a client-reported "paid"** — the server confirms via `Verify` before marking an order
  paid. The dummy provider simulates this server-confirm step so the real swap changes nothing.
- Amounts are computed **server-side** from the catalogue (never from client-posted prices) — the
  same anti-tamper principle as our server-substituted prices in WhatsApp.
- Idempotency on order creation + payment confirm (dedupe on order ref), like inbound WhatsApp dedup.

## 11C. Data model — migration 0009 (`orders`)

```sql
-- Migration 0009_orders.sql  (additive, idempotent)
CREATE TABLE IF NOT EXISTS orders (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    source          TEXT        NOT NULL DEFAULT 'web',     -- 'web' | 'whatsapp'
    customer_name   TEXT        NOT NULL DEFAULT '',
    customer_phone  TEXT        NOT NULL DEFAULT '',        -- the WhatsApp number to notify
    customer_addr   TEXT        NOT NULL DEFAULT '',
    items           JSONB       NOT NULL DEFAULT '[]',      -- [{product_id, name, price, qty}]
    amount          BIGINT      NOT NULL DEFAULT 0,         -- minor units (paise) — integer money
    currency        TEXT        NOT NULL DEFAULT 'INR',
    status          TEXT        NOT NULL DEFAULT 'pending', -- pending|confirmed|packed|shipped|delivered|cancelled
    payment_status  TEXT        NOT NULL DEFAULT 'unpaid',  -- unpaid|paid|failed|refunded
    payment_provider TEXT       NOT NULL DEFAULT 'dummy',
    payment_ref     TEXT        NOT NULL DEFAULT '',        -- provider order/txn id (unique per provider)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS orders_workspace_idx ON orders (workspace_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS orders_payment_ref_uniq ON orders (payment_provider, payment_ref)
    WHERE payment_ref <> '';
```
Money stored as **integer minor units** (paise), never floats. Mirror in `schemaSQL`.

## 11D. APIs (orders + payments)

```
# Public (UNAUTHENTICATED storefront — own router/CORS + rate-limit, Phase E precedent):
POST /public/site/{slug}/order          create an order (server computes amount from catalogue) → returns order ref
POST /public/site/{slug}/pay/{ref}      start payment (provider.CreateIntent) → pay-screen params
POST /public/site/{slug}/pay/{ref}/confirm   provider callback/confirm → Verify → mark paid → notify WhatsApp
GET  /public/site/{slug}/order/{ref}     order status (for the confirmation page)

# Admin (authed, requireWorkspace):
GET  /api/orders                         list the workspace's orders (web + whatsapp), filterable
GET  /api/orders/{id}                    one order
PUT  /api/orders/{id}/status             update fulfilment status → triggers a WhatsApp update to the customer
```

- **WhatsApp status update** reuses the existing `whatsapp.Client` `SendAs` (per-bot token, global
  fallback) — the same send path staff replies use. **24-hour-window caveat** (DESIGN.md §3): a
  free-form status message only sends inside 24h of the customer's last message; outside that, Meta
  requires an approved **Message Template** (HSM) — flag this as a known limit (OQ-9). For the dummy
  phase and recent orders this is fine; pre-approved templates come with real go-live.
- **Zero LLM tokens** in the entire order/payment/notification path — it's all deterministic code.

## 11E. Frontend (orders + checkout)

```
# Storefront (public):
web/app/storefront/[slug]/cart/page.tsx          cart
web/app/storefront/[slug]/checkout/page.tsx      customer details
web/app/storefront/[slug]/pay/[ref]/page.tsx     payment screen (renders provider Intent; dummy = mock Paytm UI)
web/app/storefront/[slug]/order/[ref]/page.tsx   confirmation + status

# CRM (owner):
web/app/orders/page.tsx                          unified Orders inbox (web + whatsapp), status controls
web/components/orders/OrderRow.tsx, StatusStepper.tsx
```
UX: cart/checkout must be as frictionless as the build flow (UI/UX hat) — minimal fields, mobile-first,
clear "Pay ₹X" button, instant confirmation, "we'll update you on WhatsApp" reassurance.

## 12. Security & QA

**Security (Security/Privacy hat):**
- `/api/website*` authed + workspace-scoped (user B can't read/edit user A's site).
- `/public/site/{slug}` is read-only, returns only published content, **rate-limited + cached**
  (Phase E precedent — public endpoints need guardrails; a viral site mustn't hammer the DB/LLM).
- The render path calls **no LLM** → no token-exhaustion or prompt-injection surface from visitors.
- Generation input (description) is capped in length; output validated (no script injection — we
  render text into fixed components, never `dangerouslySetInnerHTML` of AI output).
- Slugs validated (no path traversal / reserved words: `www`, `app`, `api`, `admin`, `chat`, …).
- **Payments (Part 2B):** order amount computed **server-side** from the catalogue (never trust
  client-posted prices); payment confirmed via `provider.Verify` server-side (never a client "paid"
  flag); gateway callback signatures verified (HMAC, like the WhatsApp webhook); real keys in secrets
  only; order creation + confirm are idempotent (dedupe on payment ref). The dummy provider exercises
  every one of these steps so the real-gateway swap is config + an adapter, not a security redo.

**QA gates (Definition of Done):**
- `go build ./... && go vet ./... && go test ./...` green; `cd web && npm run build` green.
- Migrations additive + idempotent + mirrored in `schemaSQL`; backfill verified = 0 orphans.
- **Live-bot gate**: `indian-blocks-print` still answers AND lists its catalogue after Part 1's
  product re-parent.
- Generate→validate: unknown section / bad productId / over-length copy → caught, self-corrected or
  safe-fallback (never a broken site).
- A site publishes, renders at its slug with correct SEO meta, products show real prices/images.
- **Orders (Part 2B):** add-to-cart → checkout → dummy pay (success AND fail paths) → order created
  with server-computed amount → appears in the owner's Orders inbox → status update sends a WhatsApp
  message to the customer. Tampered client price is rejected; double-confirm is idempotent.
- Authz test: cross-workspace read/edit blocked (sites AND orders).
- Senior review passed; docs updated (CLAUDE.md, HANDOFF.md, GUIDE.md, this file).

## 13. Open questions (park for their phase — not blocking the plan)

- **OQ-1 (D5):** storefront renderer in `web/` (one Vercel project, simpler) vs a separate
  `storefront/` Vercel project (isolation, independent scaling). Lean: start in `web/`, split later.
- **OQ-2:** slug source — auto from business name vs user-chosen at publish. Lean: auto + editable.
- **OQ-3:** custom domain (`shop.priyasalon.com`) — Phase G; needs DNS + Vercel domains API + verification.
- **OQ-4:** image storage — reuse product image URLs + a Supabase Storage bucket for logo/gallery
  uploads? (Decide when we build the image picker.)
- **OQ-5:** analytics depth in v1 — a simple server-side view counter vs deferring entirely.
- **OQ-6:** Web Speech API has no iOS-Safari support — acceptable for v1 (typing fallback), or add
  server STT? Lean: typing fallback now.
- **OQ-7:** multi-page (About/Contact as real routes) vs one long scroll page in v1. Lean: one page, v1.
- **OQ-8:** unify web orders + the existing `events`-flagged "Orders & Enquiries" into one inbox now,
  or keep two views tagged by source in v1? Lean: one Orders page, source-tagged.
- **OQ-9:** WhatsApp status updates outside the 24h window need Meta-approved Message Templates (HSM).
  Acceptable for the dummy/early phase (notify only inside 24h); submit HSM templates with real go-live.
- **OQ-10:** ✅ **DECIDED (2026-06-07): Razorpay** is the first real gateway. Cleaner UPI + docs, and
  it's also the planned Phase G billing gateway — one integration serves both order payments and
  subscription billing. (Dummy provider ships first per D8; Razorpay adapter swaps in at G2 step 19.)

## 14. Build order (phased, each phase ships independently)

```
Phase F.5 — Shared Catalogue (Part 1)   ✅ BUILT 2026-06-07 (deploy pending migration 0007 + live-bot gate)
  1. Migration 0007 (products.workspace_id) + backfill + schemaSQL mirror   ✅
  2. Backend workspace-scoped product CRUD + processor reads by workspace    ✅
  3. Top-level /api/products + /products page; sidebar lift; WhatsApp Products → pointer  ✅
  4. Regression: live bot still lists catalogue. Ship.                        ⏳ verify after migration

Phase G1 — Website MVP (Part 2 core)   ✅ BUILT 2026-06-07 (migration 0008 applied; live gen verified)
  5. Migration 0008 (website_config) + schemaSQL; internal/website + 4 templates + 6 theme presets  ✅
  6. Generation (content-only, Generator→Validator) + /api/website/generate; ~1.9k tokens/site verified  ✅
  7. Creation wizard (template → describe+🎤 → theme → generate)  ✅ /website/new
  8. Section editor + live preview (direct-edit, 0 tokens) + theme bar  ✅ /website/editor
  9. Public storefront SSR route + publish/unpublish  ✅ /storefront/[slug] (wildcard subdomain = DNS, deferred)
  10. Website sidebar dropdown (Overview / Design-Editor)  ✅ (Domain/SEO/Analytics tabs = G2)
  11. Senior review + QA gates + deploy + docs  ⏳ deploying

Phase G1.5 — Orders & Payments (Part 2B)   ✅ BUILT 2026-06-07 (sandbox provider; migrations applied)
  12. internal/payment (Provider iface + DummyProvider sandbox); migrations 0010 (orders) + 0009
      (products.kind product|service) + 0011 (products.images gallery) + schemaSQL mirror  ✅
  13. Storefront e-commerce: header nav (Shop/About/Contact), product quick-view modal (gallery, qty,
      Add to cart / Order now; services → Book now), cart drawer, checkout, sandbox pay screen
      (success + fail), order create (server-computed amount, idempotent, server-confirmed)  ✅
  14. CRM Orders inbox (/orders, web+whatsapp source-tagged) + status stepper + sidebar item  ✅
  15. WhatsApp status-update send on paid + status change (ManualReply; 24h-window note)  ✅
  + Templates reframed as VISUAL STYLES (no business-type lock); VoiceInput continuous (60s cap,
    manual stop); description capped 1000 chars; full-tab Preview (/website/preview).

Phase G2 — Website depth + real payments (fast-follow)
  16. More templates (cover all business types) + more sections
  17. SEO polish + social preview image; basic analytics
  18. Per-section "rewrite copy"; multi-page; (later) custom domain
  19. Swap DummyProvider → real gateway (Razorpay/Paytm) + Meta HSM templates for out-of-window updates
```

## 15. Definition of Done (this initiative)

- [ ] Products are a workspace-owned shared catalogue; one edit reflects in WhatsApp + Website.
- [ ] Sidebar shows top-level **Products**; live bot unaffected (gate passed).
- [ ] A new user can go: add products → Website → pick template → describe (type **or voice**) →
      pick theme → **one** AI generation → edit sections → publish → live at `<slug>.smartseller.in`.
- [ ] Generating a full website costs ≈ one bot-gen call; **page views cost zero tokens** (verified).
- [ ] Editing the site uses **no** LLM tokens (direct JSON edits); rewrite-copy is opt-in only.
- [ ] Storefront is SSR + SEO-correct; products show exact prices/images.
- [ ] **Orders & Payments (dummy):** cart → checkout → mock pay → order in CRM → WhatsApp status
      update works end-to-end; amount is server-computed; payment is server-confirmed; idempotent.
      Payment provider is behind an interface so a real gateway is a config + adapter swap.
- [ ] Cross-workspace isolation enforced on every website **and order** route.
- [ ] Builds green (Go + web); migrations additive/idempotent/mirrored; senior review passed.
- [ ] Docs updated (CLAUDE.md, HANDOFF.md, GUIDE.md, this plan).

---

*Core scope is LOCKED (D1 re-parent products, D2 section editor, D7 3–4 templates, D8 orders+payments
with a dummy provider now / real later). Build order: Phase F.5 (shared catalogue) → G1 (website MVP)
→ G1.5 (orders & payments, dummy) → G2 (depth + real gateway). Remaining items (D3–D6, OQ-1…10) are
sensible defaults, adjustable as we build. Next session: start Phase F.5 (TEAM.md SOP — migration
0007 first, live-bot gate).*
