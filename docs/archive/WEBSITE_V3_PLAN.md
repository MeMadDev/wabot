# Website Builder v3 + Marketing Site Overhaul — SmartSeller Plan

**Status**: 🟡 DRAFT — for review (plan-first; nothing built until forks in §0 are confirmed). TEAM.md SOP.
**Author**: Cross-functional team (PM · UX · Frontend · Backend · AI/Token · SEO/Marketing · Security · QA · Senior Reviewer)
**Date**: 2026-06-13
**Prereqs**: [CLAUDE.md](../../CLAUDE.md) · [TEAM.md](../../TEAM.md) · [PRD.md](../../PRD.md) · [BUSINESS_IDEA.md](../../BUSINESS_IDEA.md) · [WEBSITE_V2_PLAN.md](WEBSITE_V2_PLAN.md) · [TOKENS.md](../../TOKENS.md)

> Two initiatives from the owner's brief:
> - **Part A — Website Builder v3:** simpler creation flow, genuinely-distinct templates (+ more), better
>   product pages, a delightful "building your site" transition, and **sample products so a site never
>   looks empty**.
> - **Part B — Marketing site (smartseller.in):** more graphics, trust, interactivity, conversion, and
>   SEO — the page where users land and decide to start free.
>
> Plan-first: confirm §0 forks, then implement in small reviewable slices. Token rule intact
> (content-only generation; 0 tokens/view).

---

## 0. Decisions (owner-confirmed 2026-06-13)

| # | Decision | 🔒 Locked |
|---|---|---|
| **F1** | Marketing-site graphics | **Add framer-motion** for rich scroll/interactive motion (+ build product mockups). |
| **F2** | Sequencing | **Builder v3 first**, then the marketing site. |
| **F3** | Empty catalogue | **Use the owner's real products if any exist; otherwise seed theme-matched sample products (real web images) so the site looks complete.** Samples flagged "Sample — edit/delete". |
| **F4** | New templates | **+4** (fresh-market, studio-folio, care-clinic, boutique-luxe) → 10 total. |

---

# PART A — Website Builder v3 — ✅ BUILT & PUSHED 2026-06-13

> A1+A4 (`b41f999`), A5 (`0a1e1d7`), A2 (`6cee65b`), A3 (`fbd114b`). Frontend + additive Go; no migration.
> Builds green. Remaining: Part B (marketing site).

## A1. Simpler creation flow + editor opens on "Style" (PM · Frontend · UX)

**Today:** wizard = pick template → describe → pick colour → generate → editor. The template/colour steps
are now redundant friction: since W-B1/W-B2, **switching template/colour in the editor is a 0-token
re-skin**. So we cut those steps.

**New flow:**
1. **Wizard = ONE screen:** business name · description (+🎤) · website link · **Generate**. (No template/
   colour picking here.)
2. On Generate: the frontend auto-picks a **recommended template** (`recommendTemplateId` on the
   description) + a sensible default theme → calls generate → saves → opens the **editor**.
3. **Editor opens on "Style & colours"** (reordered ABOVE "Business info", set as the default tab), with
   the **suggested template highlighted first** + swatches — so the owner refines the look immediately,
   then tweaks content.

Files: rewrite `web/app/website/new/page.tsx` (single form + the A4 transition); `web/app/website/editor/
page.tsx` (move the Style nav item up, default `tab="theme"`, suggested-template-first in `ThemeEditor`).

## A2. Templates that actually look different + more of them (Architect · UI/UX)

**Problem:** even after W-B1, templates feel same-y — they share section structure, all-white section
backgrounds, one font, and the same spacing; only hero/card variant differs.

**Make each template a distinct *personality*** by extending `templateStyles.ts` with:
- **Section background rhythm** (all-white editorial vs alternating tint bands vs full-colour blocks),
- **Type scale + font pairing** (heading vs body font per template, not one global font),
- **Button shape** (pill / rounded / sharp), **section dividers**, **spacing rhythm**, **accent usage**,
- **Hero composition** variants (already started: centered/split/editorial/compact/banner — add image/overlay polish).

**Add 4 templates** (F4) with a clear **business-type → template matrix** (drives `recommendTemplateId`):

| Template | Best for | Signature look |
|---|---|---|
| classic-store *(improve)* | general / first store | balanced, friendly |
| modern-grid *(improve)* | retail, boutiques, products | dense product grid, bold |
| elegant *(improve)* | salons, premium services | editorial, airy, serif headings |
| minimal *(improve)* | personal, freelancers | one-pager, lots of whitespace |
| bold-shop *(improve)* | restaurants, cafés, food | full-bleed banner, appetising |
| warm-craft *(improve)* | home chefs, handmade | cosy, soft, warm tones |
| **fresh-market** *(new)* | grocery, organic, produce | fresh greens, category tiles |
| **studio-folio** *(new)* | photographers, artists, makeup | lookbook gallery-first |
| **care-clinic** *(new)* | clinics, dental, wellness | trust-first: services, hours, credentials |
| **boutique-luxe** *(new)* | jewellery, premium fashion | dark editorial, large imagery |

Each new template = a row in `internal/website/templates.go` (best_for + business_type) + a `templateStyles.ts`
entry + a distinct picker thumbnail + recommender keywords. Hand-built once → 0 tokens forever.

## A3. Better product pages (UI/UX · Frontend)

`ProductDetail` + product cards → more premium & trustworthy:
- Larger gallery with thumbnail strip; cleaner type; price prominence.
- Trust row (secure checkout · WhatsApp support · delivery info), sticky **Buy bar** on mobile.
- "You may also like" related products; clean product-vs-service layouts.
- Per-template card polish (cards inherit the template's personality, not one generic card).

## A4. Delightful "building your website" transition (UX · Frontend)

Replace the plain spinner with a **personalised, graphical** build sequence:
- "Designing **{Business Name}**'s website…" with an animated **step checklist** (writing copy · laying out
  your shop · adding your products · applying your colours · polishing) + icons + progress.
- A **wireframe → real site** assembly shimmer (skeleton blocks morph into the rendered preview).
- Then the finished site **scales/fades in full-screen** ("magic reveal") → "Edit my site" bar.
- CSS-driven (no new dep); reuses `SiteRenderer` for the reveal.

## A5. Sample products so a site is never empty (PM · Backend · Frontend) — NEW

If the owner generates before adding products, the site must still look complete.
- A curated set of **theme-matched sample products per template** (food template → dishes; retail →
  products; salon/clinic → services; portfolio → works), each with a **real, theme-matched image from
  the web** — curated **royalty-free image URLs** (e.g. Unsplash CDN `images.unsplash.com/…` direct
  links) chosen per template/category. Stable URLs (no API key, no rate limits), genuinely on-theme so
  the site looks real, not placeholder.
- **Recommended (F3=b):** at generation, if the workspace catalogue is **empty**, **seed these samples as
  real, editable products** in the catalogue (flagged so the owner is nudged to replace them). The site
  looks full immediately; the owner edits/deletes from **Products**. The same samples power the **editor
  preview**. Avoids the "products not picked → empty site" confusion entirely.
- Guardrail: clearly label seeded samples ("Sample — edit or delete") in the Products page so no one
  ships fake items unknowingly; optionally a one-click "clear samples."

---

# PART B — Marketing site overhaul (smartseller.in)

The landing page is clean but **visually thin** (CSS-only, a single phone mockup), light on **trust/proof**,
and **thin on SEO** (no OG image, no FAQ/Product schema, sitemap = homepage only). It's where users land and
decide — it must build trust and convert.

## B1. Graphics & interactivity (UI/UX) — F1
- Add on-brand **product mockups** (same CSS/SVG style as the hero phone): a **storefront/website-builder**
  mockup, a **CRM dashboard** mockup, an **Instagram DM→WhatsApp** mockup — so users *see* the product.
- **Scroll-reveal + hover micro-interactions** (section fade/slide-in, card lifts) — CSS-based or a light lib.
- A **trust band** (stats / "built for 63M MSMEs" / channel logos), section visual variety.

## B2. Trust & conversion (PM · Marketing)
- **Testimonials / success stories** (clearly framed), a **results band** (e.g. "answers in seconds, 24/7").
- An **FAQ section** (also powers FAQ schema): "Is it really free?", "What's the setup fee?", "Do I need
  tech skills?", "Hindi/Hinglish?", "What after 30 days?".
- **Clarify Instagram = "coming soon"** (currently reads as live); **surface the ₹2–5k setup fee**
  transparently; one clear **primary CTA** (Start free) repeated.

## B3. Content/copy (Marketing) — grounded in PRD/BUSINESS_IDEA
- Rewrite for benefit + clarity + **India SMB** framing; emphasise **Hindi/Hinglish bot**, "add once, sell
  everywhere," and the **closed loop** (website → WhatsApp → orders → Instagram). Tighten the hero promise.

## B4. SEO to rank (SEO) — what we control on-page
- **Keyword-targeted** headings/copy: "WhatsApp AI chatbot for Indian small business", "AI website builder
  India", "online store for salon / boutique / clinic", "Instagram automation India", city/vertical long-tails.
- Add an **OG image** (branded), **favicon**; **FAQ + Product/Offer + SoftwareApplication** JSON-LD; richer
  sitemap; image alt text; clean semantic headings; performance (already fast, keep it).
- Honest: real ranking also needs content depth + backlinks over time → a **/blog** is a later lever (defer);
  this pass maximises on-page + technical SEO + keyword-rich, trustworthy copy.

---

## Sequencing, safety & DoD

- **Order (F2):** Part B (marketing) → Part A (builder v3). Each ships in small slices; builds green.
- **Safety:** builder changes are additive + behaviour-preserving (template switch already 0-token);
  the live storefront + WhatsApp bot are never at risk; marketing site is a separate deployable (`site/`).
- **DoD per slice:** `go build/vet/test` + `npm run build` (web) + `npm run build` (site) green; storefront
  smoke test for builder changes; Lighthouse/manual check for the marketing site; docs updated.
- **Token rule:** generation stays one content-only call; render 0 tokens/view; sample products are static.

*Confirm F1–F4 (or adjust), then we implement Part B first, then Part A — TEAM.md way: small slices, reuse,
tokens-not-hex, never break the live site.*

---

## Part C — Storefront commerce depth (market research → proposal, 2026-06-13)

> Owner: "support categories + products under them; 'load more' to show the whole catalogue; offers/
> discounts and the other things people do on real stores; and the Website sidebar (just Overview +
> Design/Editor today) isn't enough. Research other builders, propose, then we implement."
> **Research + a prioritised proposal — nothing built until you pick.**

### C0. Market scan — what leading builders offer
Scanned the storefront/catalogue feature sets of **Shopify, Dukaan, Wix, Square Online, BigCommerce,
Instamojo** (the builders Indian SMBs compare us to):

| Area | What they offer | SmartSeller today |
|---|---|---|
| **Catalogue / merchandising** | categories & collections, product **variants** (size/colour), tags, featured/new badges, manual ordering | flat product grid; `category` exists but storefront shows it **flat**; no variants/badges |
| **Browse UX** | **category nav**, **search**, **filter** (price/category), **sort**, **pagination / "load more"** | none on the storefront |
| **Pricing & offers** | **sale price** (MRP strikethrough + % off), **coupon codes**, deals/combos, free delivery over ₹X, min order | single display price only — **no discounts/offers/coupons** |
| **Product page** | gallery+zoom, variants, **reviews & ratings**, **related products**, delivery/returns, share | gallery ✓, qty ✓, details ✓, trust row ✓; no reviews/related/variants |
| **Stock / ops** | inventory ("only 3 left", hide out-of-stock), shipping zones/charges, **GST/tax**, invoices | none (orders → CRM → WhatsApp ✓) |
| **Trust / conversion** | reviews, **announcement/offer bar**, wishlist, recently-viewed, stock urgency | trust row ✓; rest missing |
| **Builder nav** | Pages, Products, Categories, Orders, Discounts, Domain, SEO, Analytics, Settings, Themes | **only Overview + Design/Editor** |

### C1. Gap → prioritised proposal

**Tier 1 — your explicit asks + quick high-impact wins**
- **C-a Categories on the storefront** — group the products section by `category` (already on Product):
  category sub-headings/chips; **one category → renders exactly as now** (your ask). Frontend (SiteRenderer)
  + a per-section "group by category" toggle.
- **C-b "Load more"** — product grid shows the first N (8/12) + a **Load more** button (client-side, 0
  tokens) so the whole catalogue is reachable.
- **C-c Offers / discounts** — optional **MRP + sale price** → strikethrough + **"X% off" badge** on cards
  & product page; plus a per-store **announcement/offer bar** ("Festive sale — 20% off!"). Migration:
  `products.mrp`; website config: `announcement`.
- **C-d Richer Website sidebar** — expand beyond Overview + Editor to mirror real builders + our WhatsApp
  tabs: **Overview · Design/Editor · Products · Orders · Pages (About/Contact/Policies) · Domain · SEO ·
  Settings**. Mostly pointers to existing pages — low effort, big clarity.

**Tier 2 — real commerce depth**
- Search + filter + sort · **coupon codes** (+ free-delivery-over-₹X, min order) · **stock/inventory** ·
  **reviews & ratings** + **"You may also like"** · delivery charges/zones + **GST** · product **variants**.

**Tier 3 — later / premium**
- Wishlist · recently-viewed · abandoned-cart WhatsApp nudges · storefront analytics · policy pages · blog (SEO).

### C2. Recommendation
Do **Tier 1 first** (C-a…C-d): covers your three asks (categories, load-more, offers) **plus** the sidebar
gap, mostly frontend + one small migration (`products.mrp`), biggest jump toward "a real store builder".
Then Tier 2 as a fast-follow. **Confirm the set (or adjust) and we implement slice by slice.**
