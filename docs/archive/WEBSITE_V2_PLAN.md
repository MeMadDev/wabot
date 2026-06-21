# Website Builder v2 — Experience, Customization & Customer Accounts — SmartSeller Plan

**Status**: 🟡 DRAFT — for review (4 owner decisions already taken, see §0). **No code yet** (TEAM.md SOP §1).
**Author**: Cross-functional team (PM · UX · Frontend · Backend · DB · AI/Token · Security · QA · Senior Reviewer)
**Date**: 2026-06-13
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md) · [TEAM.md](../../TEAM.md) · [WEBSITE_PLAN.md](WEBSITE_PLAN.md) (v1, shipped) · [TOKENS.md](../../TOKENS.md) · [RESTRUCTURE_PLAN.md](../../RESTRUCTURE_PLAN.md)

> **What this is.** v1 of the Website Builder shipped (G1/G1.5): pick template → describe → theme →
> one AI generation → section editor → publish to `<slug>.smartseller.in` with cart/checkout/sandbox
> pay. This plan is **v2: make it feel like Shopify** — clearer templates that actually look different,
> real photo uploads, conversational AI editing, a visible cart, and **per-store customer accounts**
> so returning buyers don't re-type everything (and store A's customers never leak into store B).
>
> Nothing is built until this is reviewed, adjusted, and signed off. Each workstream ships independently.

---

## 0. Decisions (owner-confirmed 2026-06-13) + forks still open

The owner answered the four load-bearing forks. These are **locked**:

| # | Decision | Choice | Why it matters |
|---|---|---|---|
| **V-1** | Storefront customer login method | 🔒 **Email + password** (own buyer auth, per store) | Familiar; no SMS/OTP cost. Separate from the CRM owner's Supabase Auth. |
| **V-2** | Is login required to order? | 🔒 **Optional** — guest checkout stays; login just auto-fills + saves history | Lowest friction = best conversion; still lets returning buyers skip re-typing. |
| **V-3** | AI model for build + chat-to-edit | 🔒 **Gemini 2.5 Pro** for the website path (WhatsApp bot stays on `gemini-2.5-flash`) | Better copy/design judgment; website calls are rare + **0 tokens/view**, so Pro is affordable. |
| **V-4** | How to proceed | 🔒 **Plan-first** (this doc → sign-off → phased build) | Matches the TEAM.md SOP; v2 roughly doubles the website surface. |

**Forks still open (recommendation given; adjust in review):**

| # | Decision | Options | Team lean |
|---|---|---|---|
| OQ-A | Buyer session mechanism | (a) our own signed cookie scoped to `{workspace_id, customer_id}`; (b) a 2nd Supabase Auth pool | **(a)** — naturally per-store-scoped, storefront is our SSR, no Supabase user↔store mapping hack |
| OQ-B | Email verification in v1 | (a) defer (trust email at signup); (b) verification link now | **(a) defer** — optional login; add verification when we add account emails/receipts |
| OQ-C | How templates become visually distinct | (a) one parametric `SiteRenderer` switching layout variants by `template` + shared section primitives; (b) fully separate template component trees | **(a)** — distinct looks, but reuse the primitives (R3); avoids 5× duplicated section code |
| OQ-D | Template recommendation cost | (a) fold a `recommended_template` field into the existing single generation call (0 extra calls); (b) a tiny separate classify call | **(a)** — no new round-trip (TOKENS.md latency rule) |
| OQ-E | Image storage backend | (a) Supabase Storage bucket, workspace-scoped paths; (b) S3/Cloudflare R2 | **(a)** — we already run Supabase; one bucket, isolated per workspace |
| OQ-F | Chat-to-edit scope in v1 | (a) per-section instruction edit; (b) also whole-site chat | **(a) per-section first** — bounded, safe, validateable; whole-site chat in a fast-follow |

---

## 1. PM — the five workstreams (smallest lovable scope)

The owner's brain-dump maps to five workstreams. Each is independently shippable; W2 + part of W1 are
quick wins we can ship first for immediate payoff.

| # | Workstream | The user pain | Type / size |
|---|---|---|---|
| **W1** | **Template clarity + distinct designs + AI recommendation** | "I can't see what each template is or what it's for; they don't look different; recommend the best one for my business" | Feature — **L** |
| **W2** | **Visible cart quantity stepper** | "the +/- to change quantity isn't visible" | Polish — **S** |
| **W3** | **Per-store customer accounts** (email+pw, optional) | "buyers re-type details every time; auto-login; and store A's data must never show on store B" | Subsystem — **XL** |
| **W4** | **Photo upload + Shopify-style customization** | "let me add my own photos to templates/sections; more customization" | Feature — **M** |
| **W5** | **AI chat-to-edit per section** (voice/text) + better model | "chat with my website — 'make the hero smaller' — and AI rebuilds that section; use a stronger model" | Feature — **L** |

**The north star:** the owner customizes everything *by voice, description, or click* — no design skill,
on a phone — and the live store behaves like a real shop (visible cart, saved customers, isolated data).

---

## 2. Grounded reality — what the code does today (so we fix the right thing)

Audited via two code surveys (backend `internal/website` + `internal/httpapi`; frontend `web/app/website`,
`SiteRenderer`, `StorefrontApp`). Key truths that shape this plan:

1. **Templates render identically.** [`SiteRenderer.tsx`](web/components/website/SiteRenderer.tsx) never
   receives the `template` id. Picking "Classic Store" vs "Modern Grid" only changes the **default
   section order** and the **AI's starter copy** — not the layout. The [`Template`](internal/website/templates.go)
   struct even has an **unused `business_type`** field. → *Root cause of "no clarity": there is nothing
   visually distinct to be clear about yet.* (W1 must make them actually different.)
2. **The cart quantity stepper already exists** — `−  qty  +` in both the cart drawer
   ([`StorefrontApp.tsx:181`](web/components/website/StorefrontApp.tsx#L181)) and the product modal
   ([`ProductDetail.tsx:146`](web/components/website/ProductDetail.tsx#L146)). They're `h-6 w-6`,
   light-gray on white → a **visibility/contrast bug, not a missing feature.** (W2 = polish, not build.)
3. **No customer accounts exist.** Checkout is **guest-only**, capturing name/phone/address per order,
   persisting no buyer. (W3 is genuinely new.) **Good news:** every table + API is already strictly
   `workspace_id`-scoped, so the data-isolation the owner worries about is the platform's existing
   pattern — customers slot straight into it.
4. **Images are URL-only.** No upload/storage anywhere; products + sections reference HTTPS URLs.
   (W4 needs real storage.)
5. **One model, everywhere.** Website generation uses the injected provider = `gemini-2.5-flash`. There
   is no separate builder model. (W5/V-3 decouples it.)
6. **The token rule holds and must keep holding:** the LLM emits **content JSON only, never HTML/CSS**;
   render = pure substitution = **0 tokens/view**. Every v2 feature respects this.

---

## W1 — Template clarity, distinct designs & AI recommendation

### 3. UI/UX — make choosing a template obvious

**Problem:** the picker shows a generic gradient mini-mockup + a name + a one-line description, and the
templates look the same once chosen. **Fix the whole loop:**

- **Real previews, not abstract mockups.** Each template card renders a true-to-publish **thumbnail**
  (a scaled `SiteRenderer` with neutral sample content, or a captured screenshot) so the owner *sees*
  the difference. Hover/tap → a larger preview (or a "Preview in new tab" with sample data).
- **"Best for" clarity.** Every template carries a business-type label + a short bullet list:
  - *Retail / Products* — "Sell products with a photo grid, cart & checkout."
  - *Restaurant / Café / Home chef* — "Menu-first with appetising photos & a 'Order on WhatsApp' CTA."
  - *Salon / Services* — "Booking-first; services with prices & a 'Book now' flow."
  - *Clinic / Professional* — "Trust-first: services, credentials, hours, contact."
  - *Portfolio / Personal* — "Gallery-first for creators, makeup artists, photographers."
- **Business-type filter chips** at the top of Step 1: tap *Salon* → the grid filters + the best-fit
  template is highlighted "✨ Recommended for salons".
- **"Not sure? Let AI pick"** → uses the description from Step 2 (see §5) to highlight a recommendation.

This is the [production-grade UI bar](feedback_ui_quality.md) (UI/UX hat) — real previews + helpful
copy, never a chip grid of unlabelled options.

### 4. Architect / Frontend — make templates actually distinct (OQ-C = parametric)

Refactor so the `template` id reaches the renderer and changes the **layout**, not just the copy:

- `SiteRenderer` gains a `template` prop. Internally it selects a **layout variant** per section from a
  small registry — hero style (full-bleed photo vs split vs minimal), card style (grid vs list vs
  masonry), type scale, spacing, section order defaults. Shared **section primitives**
  (`Hero`, `ProductGrid`, `Gallery`, `About`, `Contact`, `CTA`) are reused across templates (R3) — only
  the variant props differ. This keeps render at **0 tokens/view** and avoids 5× duplicated JSX.
- **More templates (D7 follow-on):** add Restaurant/Food, Retail/Products, Salon/Services,
  Clinic/Professional, Portfolio — covering the business types above. Each is hand-built **once**
  (0 tokens forever). The existing 4 visual styles map onto these or are reframed.
- Backend `templates.go`: populate the **existing `business_type`** field + add `best_for []string`;
  surface both on `GET /api/website/templates`. No migration (template metadata is static code).

### 5. AI/Token — recommend the best template (OQ-D = fold into the one call)

- The website generation call already receives the business description. The meta-prompt gains one
  output field: `"recommended_template": "<id>"` chosen from the static template list (with `best_for`
  passed in as context). **Zero extra round-trips** — it rides the single generation call (TOKENS.md
  latency rule).
- Wizard flow nicety: if the owner taps "Let AI pick", we do a **bounded, description-only**
  classification (cheap) to pre-select the template *before* the full generation; otherwise the
  recommendation is surfaced post-generate as "We picked **Salon-Elegant** for you — change it?".
- Validation: if the model returns an unknown id, fall back to the user's chosen/default template
  (deterministic guard, like the existing `Validate()`).

---

## W2 — Visible cart quantity (quick polish)

**Frontend + UI/UX.** The steppers exist but are too subtle. Production-grade fix:

- Bigger tap targets (`h-9`/`h-10`, mobile-friendly), clear bordered/round buttons, **theme-accent**
  styling so they're visible on any template; `qty` shown bold/`tabular-nums` between them.
- After "Add to cart", show an **in-cart qty badge** on the product card and a sticky **cart summary
  bar** on mobile (item count + total + "View cart"), so quantity is always visible, not buried in the
  drawer.
- Confirm the quick-view modal qty control is prominent before "Add to cart".
- **No data/schema change** — pure UI. **Ships first** with W1's metadata as the "quick wins" slice.

---

## W3 — Per-store customer accounts (the big one)

> V-1 **email + password**, V-2 **optional login**. The hard requirement (owner, verbatim): *"it should
> not happen that if you login on my first client website, the data shows on my second client website."*
> This is **per-store tenant isolation of buyers**, and it's a first-class security requirement.

### 6. Architect / DB — data model (additive migrations, isolation by construction)

A buyer belongs to **one store (workspace)**. The same email on two different stores = two independent
accounts. Isolation is enforced by the schema, not just the app.

```sql
-- Migration 00NN_customers.sql  (additive, idempotent)
CREATE TABLE IF NOT EXISTS customers (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,  -- the store
    email         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,                 -- bcrypt; never returned over the API
    name          TEXT        NOT NULL DEFAULT '',
    phone         TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- same email can exist on different stores; unique only WITHIN a store:
CREATE UNIQUE INDEX IF NOT EXISTS customers_workspace_email_uniq
    ON customers (workspace_id, lower(email));

CREATE TABLE IF NOT EXISTS customer_addresses (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id   UUID        NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    workspace_id  UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,  -- denormalised for scoping
    label         TEXT        NOT NULL DEFAULT '',      -- Home / Work
    address       TEXT        NOT NULL DEFAULT '',
    is_default    BOOLEAN     NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- link orders to a customer (nullable — guest orders have none)
ALTER TABLE orders ADD COLUMN IF NOT EXISTS customer_id UUID REFERENCES customers(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS orders_customer_idx ON orders (workspace_id, customer_id);
```

Mirror in `schemaSQL` (until E1/D-B2 kills the duplication — RESTRUCTURE_PLAN). **Placement (R2):** new
package `internal/customer` (domain + store), not dumped into `internal/bot` — the same instinct that
gave us clean `internal/website` and `internal/payment`.

### 7. Backend / Security — buyer auth, scoped to the store (OQ-A = own cookie)

- New `internal/customer` package: `Customer` domain type, bcrypt hash/verify, `customer.Store`
  (Postgres) with **workspace-scoped** methods (`Create`, `ByEmail(workspaceID,email)`, `Get`,
  addresses CRUD, `OrdersForCustomer`).
- **Session:** a signed token (HS256, server secret in `internal/config`) carrying `{workspace_id,
  customer_id, exp}`, set as an **httpOnly, Secure, SameSite** cookie on the storefront. Every
  account/order request **re-derives the workspace from the `{slug}`** and asserts it equals the
  token's `workspace_id` → a store-A cookie is structurally unable to read store-B data. This is the
  isolation guarantee, enforced server-side on every call.
- **Public endpoints** (own router + rate-limited, mirroring the Phase E precedent):
  ```
  POST /public/site/{slug}/account/signup     {email,password,name,phone} → create (scoped to slug's workspace) + session
  POST /public/site/{slug}/account/login      {email,password} → verify → session
  POST /public/site/{slug}/account/logout
  GET  /public/site/{slug}/account            → profile + saved addresses (from cookie)
  PUT  /public/site/{slug}/account/profile    → update name/phone
  GET  /public/site/{slug}/account/addresses  + PUT/DELETE → manage saved addresses
  GET  /public/site/{slug}/account/orders     → THIS customer's order history (workspace+customer scoped)
  ```
- **Security hat (non-negotiables for a new auth surface):**
  - bcrypt password hashing; **never** return `password_hash`; secrets in `internal/config`/env only.
  - Rate-limit signup + login per IP + per slug (brute-force); generic errors (no user-enumeration).
  - Cookie httpOnly + Secure + SameSite=Lax; short-lived token + refresh-on-use.
  - Input caps (email/password/name length); password min-length policy.
  - **IDOR is the headline test:** customer of store A → `404` on store B's account/orders/addresses.
  - PII (emails, addresses, order history) returned **only** on the authed, workspace-matched route;
    never on the public site read; never logged.
  - Owner-facing: the CRM **Orders** inbox can show "registered vs guest" + link an order to its
    customer, all within the owner's workspace (no cross-store leakage).

### 8. Frontend — buyer experience (optional, frictionless)

- Storefront (chrome-less, like `/storefront/*` today): `account` modal/pages — **Login / Sign up**,
  **My account** (profile + saved addresses + order history), logout.
- Checkout: a "**Log in for faster checkout**" CTA *above* a guest form (V-2 optional). Logged-in →
  name/phone auto-filled + **pick a saved address**. Guests → a "**Save my details for next time**"
  checkbox that creates an account post-order. Order links to `customer_id`.
- Reuse the storefront theme tokens so account screens match each store's branding.

---

## W4 — Photo upload + Shopify-style customization

### 9. Backend / Security — real image storage (OQ-E = Supabase Storage)

- A Supabase Storage bucket with **workspace-scoped paths** (`{workspace_id}/...`); authed upload
  endpoint `POST /api/uploads` (multipart) → validates content-type (jpeg/png/webp) + size cap →
  stores → returns a public URL. Workspace-scoped so store A can't write/read store B's media.
- Replaces URL-only everywhere: product images **and** section images. Keep "paste a URL" as a
  fallback. This finally enables the disabled **Upload** button noted in G1.5.

### 10. Frontend / Architect — section images + customization knobs (0 tokens, data-driven)

- Extend `website.Section` with image fields (e.g. `image_url` for hero/about backgrounds,
  `images []string` for a gallery section) — additive to the JSON config, no migration (config is
  JSONB). Section editor gets an **image picker** (upload or choose from product images).
- More **Shopify-like customization**, all stored in `WebsiteConfig` + rendered by `SiteRenderer`
  (still 0 tokens/view): per-section background style, button shape/radius, font pairing, section
  spacing, **logo upload**. UI/UX hat: real controls (color pickers, dropdowns from `components/ui/`),
  not one-off toggles.

---

## W5 — AI chat-to-edit + Gemini 2.5 Pro

### 11. AI/Token — decouple the builder model (V-3)

- Today `website.Generate` uses the global provider (flash). Add a **website-path model override**:
  `WEBSITE_LLM_MODEL=gemini-2.5-pro` (read in `internal/config`), used by website generate + edit. The
  WhatsApp bot stays on `gemini-2.5-flash` (high-volume, cost). The Gemini provider already supports a
  model param — this is a small, clean config seam, not a new provider.
- Cost/latency (AI/Token hat): Pro is pricier + slower, but website calls are **rare + user-triggered**
  and **0 tokens/view**, so the trade is right. Keep generation a one-shot; edits are opt-in.

### 12. Backend / UX — "chat with your website" (OQ-F = per-section first)

- Generalize the planned "rewrite copy" into **instruction-driven section editing**:
  ```
  POST /api/website/section/edit   { sectionIndex, instruction, config } → revised section JSON (validated)
  ```
  Flow: select a section → type **or 🎤 speak** an instruction ("make the hero headline shorter and
  punchier", "this feels too big, trim it") → Gemini 2.5 Pro returns the section's **content JSON only**
  → `Validate()` (known type, productIds exist, length caps) → **preview with Accept / Discard**.
- **Voice everywhere:** reuse the existing continuous `VoiceInput` in the chat-to-edit panel — the
  owner *talks* to their website.
- **Undo/redo:** keep client-side config snapshots so any AI edit is reversible (the owner stays in
  control — "I didn't like that, undo").
- **Token rule preserved:** content JSON only, never HTML/CSS; render stays pure substitution. Edits
  are user-triggered → controlled spend (TOKENS.md). Rate-limited; instruction length capped.
- Whole-site chat ("redesign the homepage") is a **fast-follow** (OQ-F (b)) once per-section is proven.

---

## 13. Build order (phased, each ships independently, live-site-safe)

```
Phase W-A — Quick wins (no migration, low risk) — ✅ BUILT 2026-06-13 (Go + web builds green)
  • W2: reusable QtyStepper (premium Shopify-style pill, theme-aware, a11y) used in the cart drawer
    + product page; per-line totals in the cart; cart count stays visible via the sticky header badge.
  • W1a: template `best_for` guidance tags (Go registry → /api/website/templates → picker chips) +
    populated business_type; distinct per-template thumbnail sketches; clearer picker copy.
  • Intentionally deferred to W-B: business-type FILTER chips, AI recommendation, and the truly
    distinct template LAYOUTS (today templates still render via one SiteRenderer — W-B fixes that).
  → Web build green; storefront smoke test pending deploy. Immediate clarity + polish.

Phase W-B — Templates v2
  • W-B1 ✅ BUILT 2026-06-13: template-aware SiteRenderer — `templateStyles.ts` registry (hero/card/
    layout/typography variants) + SiteRenderer reads `config.template` and renders shared primitives
    with variant flags. 4 distinct looks (classic=centered+elevated, modern-grid=split+overlay,
    elegant=editorial+flat, minimal=compact+flat). Colour stays from the theme; 0 tokens/view;
    unknown/empty template → classic fallback (behaviour-preserving). Web build green.
  • W-B2 ✅ BUILT 2026-06-13: in-editor **template switcher** under Style & colours — since W-B1 made
    the template purely presentational, switching is an **instant 0-token re-skin** (try each look on
    your own content, copy preserved) + a **deterministic "✨ Suggested" recommendation**
    (`recommendTemplateId` keyword classifier over name/tagline/about — 0 tokens, instant, reliable;
    "Use the suggested style" one-tap). LLM `recommended_template` fold-in (OQ-D) parked as optional.
  • W-B3 (pending): 2–3 new business-type templates (restaurant/food etc.) + real preview thumbnails.

Phase W-C — Uploads + Shopify-style customization — ✅ BUILT 2026-06-13
  • internal/storage (Supabase Storage Uploader, Disabled fallback) + authed POST /api/uploads
    (5MB, type-sniffed, workspace-scoped path). Section.Image (sanitised http(s)) rendered as hero
    background / split-hero panel / About photo. ImageUpload (editor) + product-photo upload enabled.
    Env: SUPABASE_SERVICE_ROLE_KEY + SUPABASE_STORAGE_BUCKET. (Defer: logo, more knobs.)

Phase W-D — AI chat-to-edit + Gemini 2.5 Pro — ⚠️ REVERTED 2026-06-13 (owner request)
  • The chat-to-edit was removed (it failed only due to the gemini-2.5-pro "thinking mode" bug, since
    fixed) — edit.go, the /section/edit route+handler, api fn, and editor panel are gone.
  • The WEBSITE_LLM_MODEL seam stays but now DEFAULTS to gemini-2.5-flash (fast, verified, picks
    products well); set WEBSITE_LLM_MODEL=gemini-2.5-pro to opt into Pro. WhatsApp stays on flash.

Phase W-E — Customer accounts — ✅ BUILT 2026-06-13 (backend f35dcc3 + frontend)
  • Migration 0015 (customers, customer_addresses, orders.customer_id) + schemaSQL mirror.
  • internal/customer (domain + PBKDF2-HMAC-SHA256 hashing [stdlib, no dep] + HMAC bearer sessions +
    Store iface + unit tests). bot.PostgresStore implements it (workspace-scoped) + ListOrdersByCustomer.
  • Public endpoints (own CORS + X-Customer-Token, rate-limited, generic auth errors): signup / login /
    account(me) / profile / addresses. CUSTOMER_SESSION_SECRET config.
  • Storefront: account modal (login/signup), profile, saved addresses, order history; checkout
    auto-fill + saved-address select; orders link to the buyer. Optional login (guests still check out).
  • V-1 email+password, V-2 optional. OQ-A: sessions are a signed BEARER token (not a cookie) — the
    storefront + API are on different origins, so a workspace-bound bearer token avoids cross-site
    cookie pain and gives the same isolation. OQ-B: email verification deferred.
  → Cross-store isolation: enforced by schema (unique per workspace) + every store call workspace-scoped
    + token bound to a workspace (store-A token fails store-B's check). ⚠️ run migration 0015 on Supabase;
    create the Storage bucket; set CUSTOMER_SESSION_SECRET in prod.
```

Sequencing rationale (PM): W-A/W-B deliver visible value fast and are low-risk; W-E is the heaviest and
is decoupled, so it can run in parallel or last. Reorder freely in review — they're independent.

## 14. Security & QA gates (Definition of Done per phase)

- `go build ./... && go vet ./... && go test ./...` green; `cd web && npm run build` green.
- Migrations **additive + idempotent + mirrored in `schemaSQL`**; new tables workspace-scoped.
- **Live-site/storefront smoke test** every phase: a published site renders + a test order completes
  (TEAM.md §3 step 8); the live WhatsApp bot is untouched.
- **0 tokens/view preserved** (W1/W4 render path); chat-to-edit emits **content JSON only**, validated,
  rendered as text into fixed components (no `dangerouslySetInnerHTML`).
- **W3 authz is the headline gate:** cross-store IDOR blocked (store A buyer → 404 on store B
  account/orders); bcrypt hashing; no `password_hash`/PII over public reads or logs; login/signup
  rate-limited; cookie httpOnly+Secure+SameSite.
- **W4:** upload validates type/size; paths workspace-scoped; no public write.
- Tests (R7): unit tests for customer auth + isolation, template recommendation validation, section-edit
  validation, upload guards; a flow test for guest→account→reorder.
- Senior review passed; docs updated in their **one** canonical home (HANDOFF/STATUS + GUIDE + this plan).

## 15. Definition of Done (this initiative)

- [ ] Template picker shows real previews + "best for" + business-type filter; **templates actually
      look different**; AI recommends the best-fit (0 extra calls).
- [ ] Cart quantity stepper is prominent on every template; qty visible without opening the drawer.
- [ ] Buyers can **optionally** sign up / log in **per store** (email+pw); details auto-fill at
      checkout; order history works; **store A's customers never appear on store B** (isolation tested).
- [ ] Owners upload their **own photos** to products + sections (Supabase Storage, isolated); more
      Shopify-style customization knobs — all **0 tokens/view**.
- [ ] Owners **chat (voice or text) with their website** to edit any section; **Gemini 2.5 Pro** powers
      build + edit; edits are validated, previewed, and undoable; content-only token rule intact.
- [ ] Builds green; migrations additive/idempotent/mirrored; live-site + storefront safe; senior review
      passed; docs updated.

---

*Owner decisions locked: V-1 email+password, V-2 optional login, V-3 Gemini 2.5 Pro for the builder,
V-4 plan-first. Open forks OQ-A…F have recommendations — confirm or adjust, then we lock and open
Phase W-A (quick wins, zero migration). Built the TEAM.md way: small reviewable slices, single source
of truth, never break the live site, every hat worn.*
