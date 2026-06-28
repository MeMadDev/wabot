# Per-Product Packaging — 5 Pillars as 5 Sellable Products (try-free → pay-to-go-live)

> ⚠️ **Packaging being reframed (2026-06-26, founder decision):** per [MANIFESTO.md](../../MANIFESTO.md) we
> sell **one SmartSeller — modular channels + All-Access** (outcome-named), not "5 pillars à la carte"
> as a parts list. **The engine in this doc is
> KEPT** (`workspace_products`, `EntitledTo`, Razorpay checkout + signature-verified idempotent
> webhook, admin grant/revoke) — only the customer-facing **packaging/labels/SKUs** change, migrated
> live-safe (backfill-before-enforce; no workspace loses access). New tier model + migration spec:
> [MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md) §4. Everything below remains the source of truth for
> the billing *mechanics*.

**Status**: 🟢 SIGNED OFF (2026-06-20) — §0 locked. **S0–S4 BUILT & GREEN** (not committed; on `main`):
S0 catalogue single-source; S1 entitlements (migration `0026` **applied to Supabase + backfill verified**)
+ admin pricing editor + grant/revoke matrix; S2 signup multi-select + seed + `/billing` hub; S3 paywall
on the 3 go-live endpoints (publish · whatsapp-connect · reviews-enable); S4 platform Razorpay checkout +
signature-verify (**test keys verified — live order created**). **Remaining:** S5 (auto-renew + lapse
pause), paywall-modal polish, optional Razorpay webhook hardening. Plan-first per [TEAM.md](../reference/TEAM.md) SOP §1.

> **Razorpay note (S4):** the generic "create-order + verify-signature" integration is **already
> implemented** in `internal/payment/razorpay.go` (stdlib: `CreateIntent` → `POST /v1/orders`;
> `Verify` → `HMAC-SHA256(order_id|payment_id, secret)`; `VerifyWebhookSignature`). We do **NOT** add the
> `razorpay-go` SDK or duplicate `/api/create-order`/`/api/verify-payment` — S4 reuses this adapter with
> the **platform** env keys (`RAZORPAY_KEY_ID`/`RAZORPAY_KEY_SECRET`) and adds `POST /api/billing/checkout`
> + a signature-verified, idempotent webhook that flips `workspace_products.state` → active.
**Author**: Cross-functional team (PM · Architect · Backend · DB · Frontend · UI/UX · Payments · Security · QA · Senior Reviewer)
**Date**: 2026-06-20
**Prereqs**: [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [TEAM.md](../reference/TEAM.md) · [PILLARS_PLAN.md](PILLARS_PLAN.md) ·
[PAYMENTS_DELIVERY_PLAN.md](PAYMENTS_DELIVERY_PLAN.md) · [BUSINESS_IDEA.md](../reference/BUSINESS_IDEA.md)

> **The brief (owner, 2026-06-20):** treat the 5 pillars as **5 separate products**. On the marketing
> site, the CTA becomes a "try / live demo" that leads to **product cards** (pick the products you want),
> then **signup**. Inside the CRM each product is a left-nav pillar that **opens only if the user has it**;
> every product has a **test/preview screen**; when the user wants to **go live** they **pay for that
> product** (₹99/mo or ₹1200/yr each). After payment the product is live; the CRM keeps **cross-selling**
> the others ("connect your website", "connect WhatsApp"…). Then wire **Razorpay** for the charge.

---

## 0. Decisions (locked with the owner — 2026-06-20)

| # | Decision | Choice |
|---|---|---|
| **P-D1** | Packaging | **5 products sold à la carte** (Website · WhatsApp AI · Reviews · Instagram · Marketing), **plus an "All-Access" bundle** at a discount. Replaces the old ₹999/₹2,499/₹4,999 Starter/Growth/Pro tiers. |
| **P-D2** | Try-before-buy | **Free test forever; pay only to go live.** Test surfaces (test chat, website preview/editor, review demo) are always free. Payment unlocks the *live* action per product (connect WhatsApp · publish site · activate review QR). |
| **P-D3** | Entry funnel | **Multi-select at signup.** Site CTA → product cards (tick any/all) → one signup → CRM opens with the selected products in **test** mode. |
| **P-D4** | Price | Per product **₹99/mo · ₹1,200/yr**; All-Access **₹299/mo · ₹2,999/yr**. **All prices (per-product AND bundle) are admin-configurable** — they live in the DB (`product_pricing`), editable from the admin panel; the code values in `internal/products` are only **seed defaults / fallback**. Instagram + Marketing are **"coming soon"** (not buyable; waitlist). |
| **P-D5** | Subscription payment | **Our platform Razorpay account** (env keys) charges the *user* for their plan. This is **distinct** from the per-merchant Razorpay in [PAYMENTS_DELIVERY_PLAN](PAYMENTS_DELIVERY_PLAN.md) (which is customer→merchant storefront payments). Same adapter code, different key source. Billing MVP = **one-time period purchase** (pay → live for 30d/365d, manual renew); Razorpay auto-renew Subscriptions are an additive S5 upgrade. |
| **P-D6** | Live-safety | **Backfill before enforce.** Existing workspaces (the live `indian-blocks-print` bot + any published storefront) are granted active entitlements in the *same migration* that adds them, so enforcement never paywalls or breaks what is already live (RESTRUCTURE_PLAN Principle #1). |
| **P-D7** | Admin control | The **admin panel is the entitlement + pricing control center.** Admin can **grant / revoke** any product for any workspace (this is how pilot users are comped — OQ-5), **edit per-product + bundle prices** live, set a product's status (live / coming-soon), and **see each user's products, state, and renewal** at a glance. Manual grant writes the same `workspace_products` rows a purchase would. |
| **P-D8** | Lapse behaviour | A lapsed paid product goes **active → past_due (grace) → paused-with-renew-banner**; the live bot/storefront keeps serving through the grace window, then pauses with a clear "renew to stay live" prompt — **never silently killed** (OQ-3). |

> This work **is** PILLARS_PLAN **P5 (monetize)**, reframed from "one bundle" to "per-product" — and it
> finally gives the locked Instagram/Marketing pillars a commercial home. It reuses the Razorpay adapter
> from PAYMENTS_DELIVERY **A-2**.

---

## 1. The shift, in one picture

```
BEFORE (today)                              AFTER (this plan)
─────────────                               ────────────────
workspaces.plan = Starter|Growth|Pro        workspace owns N product entitlements
one bundled SaaS, admin-set plan            each pillar = its own product:
all pillars visible (IG/Mkt "locked")          state ∈ test (free) | active (paid/live) | coming-soon
no self-serve payment                       go-live action gated server-side by entitlement
                                            self-serve Razorpay charge flips test → active
```

The unit of sale moves from **the account** to **the pillar**. A workspace can be *testing Website*,
*live on WhatsApp*, and *not using Reviews* — all at once.

---

## 2. The end-to-end journey (the funnel we are building)

```
┌─ smartseller.in (marketing) ─────────────────────────────────────────────┐
│  CTA "Try Free" / per-pillar "Try"  ─────────────────────────────┐        │
│  Pricing section: à la carte cards + All-Access  ─────────────────┘        │
└───────────────────────────────┬───────────────────────────────────────────┘
                                 │ deep-link  app.smartseller.in/signup?products=website,whatsapp
                                 ▼
┌─ /signup (web CRM) ────────────────────────────────────────────────────────┐
│  Step 1: product cards — MULTI-SELECT (tick the pillars you want to try)    │
│  Step 2: email + password (Supabase)                                        │
│  → workspace created → selected products inserted as state=test             │
└───────────────────────────────┬───────────────────────────────────────────┘
                                 ▼
┌─ CRM (sidebar = your products) ────────────────────────────────────────────┐
│  Each selected pillar opens in TEST mode (free):                            │
│    WhatsApp  → Test Chat + (cross-preview) Website preview                  │
│    Website   → Editor + full-tab Preview                                    │
│    Reviews   → Demo review screen (stars → AI suggestions, no live QR)      │
│  "Add product" → product catalogue (try more, free)                         │
│                                                                             │
│  GO LIVE (per product) → paywall → Razorpay → state=active → live action:   │
│    WhatsApp  → connect real number / enable on WhatsApp                      │
│    Website   → publish to <slug>.smartseller.in                             │
│    Reviews   → activate Google link + QR (public landing on)                │
│                                                                             │
│  Cross-sell footer: "Grow with more — connect your website / WhatsApp…"     │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 3. What is a "product" — the catalogue (single source of truth, R1)

One definition, imported everywhere (web CRM, marketing site, Go enforcement). Replaces `web/lib/plans.ts`.

| sku | Name | Buyable now? | Test (free) means | Go-live (paid) means |
|---|---|---|---|---|
| `website` | Website Builder | ✅ | create/edit/preview the store | **publish** to `<slug>.smartseller.in` |
| `whatsapp` | WhatsApp AI | ✅ | in-app **Test Chat** (+ web chat link) | **connect a real WhatsApp number** / bot answers live |
| `reviews` | Reviews (Google) | ✅ | **demo** the star→AI-suggestion flow | **activate** the public QR landing + Google link |
| `instagram` | Instagram Automation | ⏳ coming soon | teaser / waitlist | — (pillar not built) |
| `marketing` | Digital Marketing | ⏳ coming soon | teaser / waitlist | — (pillar not built) |
| `all_access` | All-Access bundle | ✅ | (grants every buyable product) | unlocks all go-live actions |

**Where it lives:**
- `web/lib/products.ts` — `PRODUCTS` (sku, name, icon, monthlyPaise, yearlyPaise, status, testBlurb, liveBlurb).
- `site/lib/products.ts` — mirrored with a "canonical copy" comment (separate Next app; RESTRUCTURE D-C1).
- `internal/products/products.go` — Go enum + prices for **server-side** entitlement checks + Razorpay amount.

The old `PLANS` (Starter/Growth/Pro) in `web/lib/plans.ts` + `site/lib/plans.ts` + `web/app/settings`
+ `site/components/Pricing.tsx` + site structured-data is **retired** in S0 (one swap, R1).

---

## 4. Data model — entitlements (migration `0026`, additive + idempotent, mirrored in `schemaSQL`)

Highest applied migration is **`0025_reputation_language.sql`** → this is **`0026_entitlements.sql`**.

```sql
-- What products a workspace has, and in what state. ONE row per (workspace, sku).
-- "test" rows are free and created on signup/add; "active" rows are paid (or backfilled).
CREATE TABLE IF NOT EXISTS workspace_products (
    workspace_id            UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    sku                     TEXT        NOT NULL,   -- website|whatsapp|reviews|instagram|marketing|all_access
    state                   TEXT        NOT NULL DEFAULT 'test',  -- test|active|past_due|canceled
    period                  TEXT        NOT NULL DEFAULT '',      -- ''|monthly|yearly
    current_period_end      TIMESTAMPTZ,                          -- when an active sub lapses (NULL for test)
    razorpay_subscription_id TEXT       NOT NULL DEFAULT '',      -- set when recurring (later)
    razorpay_order_id       TEXT        NOT NULL DEFAULT '',      -- last paid order
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, sku)
);

-- Append-only billing ledger (auditable, dispute-ready) — every charge/renewal/refund.
CREATE TABLE IF NOT EXISTS billing_events (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    sku           TEXT        NOT NULL,
    kind          TEXT        NOT NULL,   -- purchase|renewal|refund|adjustment
    amount_paise  BIGINT      NOT NULL DEFAULT 0,
    period        TEXT        NOT NULL DEFAULT '',
    razorpay_ref  TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS billing_events_ws_idx ON billing_events (workspace_id, created_at DESC);

-- Admin-editable price book (P-D4/P-D7). ONE row per sku; seeded from internal/products
-- defaults on first boot, then editable from the admin panel. CRM + site read it via GET /api/products.
CREATE TABLE IF NOT EXISTS product_pricing (
    sku            TEXT        PRIMARY KEY,  -- website|whatsapp|reviews|instagram|marketing|all_access
    name           TEXT        NOT NULL DEFAULT '',
    monthly_paise  BIGINT      NOT NULL DEFAULT 0,
    yearly_paise   BIGINT      NOT NULL DEFAULT 0,
    status         TEXT        NOT NULL DEFAULT 'live',  -- live|coming_soon|hidden
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

**Entitlement resolution (one helper, server-side):**
```go
// EntitledTo reports whether the workspace may use the LIVE features of product p.
//   active all_access  → entitled to every buyable product
//   active <p>         → entitled to p
// test/past_due/canceled/absent → NOT entitled (test surfaces still work, live actions blocked).
func (s Store) EntitledTo(ctx, workspaceID, p ProductSKU) (bool, error)
```

**P-D6 backfill (same migration / boot seed):** every existing workspace gets
`workspace_products(sku='all_access', state='active', current_period_end=NULL)` so **all current users
are grandfathered** — the live bot keeps answering and published storefronts stay published the instant
enforcement turns on. (We never want a deploy to paywall a paying-today customer. Confirm grandfather
scope in OQ-5.)

---

## 5. Test ↔ Live boundary — the enforcement map (the heart of this plan)

The rule: **test endpoints stay open to everyone; only the "go-live" endpoints check `EntitledTo`.**
These are real routes today (grounded against the code):

| Product | Go-live endpoint(s) — add `EntitledTo` gate | Test path — unchanged, free |
|---|---|---|
| **website** | `POST /api/website/publish` ([website.go:30](internal/httpapi/website.go#L30)) — 402/403 unless `EntitledTo(website)` | `/website/editor`, `POST /api/website/generate`, `/website/preview`, `PUT /api/website` |
| **whatsapp** | the **connect/enable** path on `PUT /api/bots/{id}` (setting a real `phone_number_id` + token / clearing `disabled`) **and** the inbound **webhook runtime** check — a non-entitled workspace's bot does not answer live | `POST /api/bots/{id}/message` (Test Chat), generate, products, prompt edits |
| **reviews** | `PUT /api/reviews/config` when `enabled=true` ([admin.go:67](internal/httpapi/admin.go#L67)) + the **public** `/public/review/{id}` landing (404 unless entitled) | the in-CRM **demo** review screen + `/suggest` preview (capped) |
| instagram / marketing | n/a (coming soon) | teaser pages |

Two layers, like our other security gates:
1. **API gate (authoritative):** the go-live handler calls `EntitledTo`; if false → `402 Payment Required`
   with `{product, upgradeUrl}`. The frontend renders the paywall from that.
2. **Runtime gate (WhatsApp only):** the webhook processor skips/￼safe-replies for a workspace whose
   `whatsapp` entitlement is not active — *but only after backfill* (P-D6), so today's live bot is active.

**UI gate (convenience, not security):** the sidebar + buttons read `GET /api/workspace/products` and show
Test / Go-live / Locked states + paywall modals. Never the sole gate — the API gate is.

---

## 6. Funnel & signup (P-D3 multi-select)

- **Marketing site (`site/`):** rename the primary CTA to **"Try Free"** (per-pillar buttons "Try");
  a secondary **"See live demo"**. Pricing section rebuilt from `site/lib/products.ts` (à la carte cards
  + an All-Access card). Every CTA deep-links to `app.smartseller.in/signup?products=<sku,sku>`
  (preselects cards). No backend on the site — stays static/SEO-fast.
- **`/signup` (web):** becomes 2-step — **(1)** product cards, multi-select, prechecked from `?products=`;
  **(2)** email + password (existing Supabase flow). On first authenticated load, `requireWorkspace`
  creates the workspace and we insert `workspace_products(sku, state='test')` for each picked sku
  (idempotent). Picking nothing is allowed → land on the catalogue.
- Signup still ships **only with workspace scoping** (already true) — no regression to PRD §0.

---

## 7. CRM gating, UX & cross-sell

- **Sidebar (`web/components/Sidebar.tsx`):** each pillar shows a state pill — **Test** (you're trying it),
  **Live** (active), **Coming soon** (IG/Mkt), or **+ Add** (not in your set). Only added products render
  their sub-nav; "Add product" opens the catalogue (free to add → lands in test).
- **Per-product go-live:** a primary CTA in each pillar ("Go live", "Publish", "Connect WhatsApp",
  "Activate reviews"). For a test-state product it opens a **paywall modal** (price toggle mo/yr →
  Razorpay) instead of performing the action; on success the action proceeds.
- **Paywall modal (`components/ui/`):** one reusable component fed by `PRODUCTS[sku]` + the 402 payload —
  production-grade per [feedback_ui_quality] (no chip-grid placeholders).
- **Cross-sell:** a persistent "Grow with more products" surface (dashboard + sidebar footer) listing
  products not yet active with **Try / Go-live**. Folds into the PILLARS_PLAN P1 setup-checklist
  ("connect your website", "connect WhatsApp", "add reviews QR").
- **Settings → Billing:** replaces the hardcoded plan box — lists each owned product, state, renewal date,
  manage/cancel, and the billing ledger (`billing_events`).

### 7a. Intelligent admin panel (P-D7) — the control center

Extends the existing `/admin/*` pages (already workspace-aware) into the entitlement + pricing console:
- **`/admin/pricing`** (new): edit `product_pricing` — per-product + All-Access monthly/yearly prices and
  each product's status (live / coming-soon). Saves via `PUT /api/admin/pricing/{sku}`; CRM + site pick it
  up (site at ISR/revalidate, stays static).
- **`/admin/users/[userId]`** (extend): for the user's workspace, show a **product matrix** — each sku with
  its state (test / active / past_due / canceled), renewal date, and **Grant / Revoke / Set-state** toggles
  → `PUT /api/admin/workspaces/{id}/products/{sku}` (writes the same `workspace_products` row a purchase
  would; logs a `billing_events` `kind=adjustment`). This is how pilot users are comped free (OQ-5) and how
  support fixes a stuck subscription.
- **`/admin/workspaces`** (extend): per-workspace product/state chips + revenue-at-a-glance.
- All admin routes stay on the **unscoped `/api/admin/*`** router (admin sees everything; never the
  workspace-scoped path). Admin identity check is unchanged.

---

## 8. Payment — platform Razorpay subscription (P-D5)

**This is a different money flow** from PAYMENTS_DELIVERY:

| | Per-merchant (already built, A-1..A-4) | **Subscription (this plan)** |
|---|---|---|
| Who pays whom | customer → merchant (storefront) | **user → SmartSeller** (their plan) |
| Razorpay keys | merchant's own, **per workspace**, encrypted | **our platform** keys, **env** (`internal/config`) |
| Code | `internal/payment/razorpay.go` + per-workspace resolver | **reuse the same adapter**, platform key source |

**MVP (S4): one-time period purchase** (reuses the adapter's order-create + signature-verify):
`POST /api/billing/checkout {sku, period}` → server computes amount from `internal/products` (never the
client) → Razorpay **Order** → Checkout.js on the client → success callback **+ webhook**
(`payment.captured`, signature-verified, **idempotent**) → set `workspace_products.state='active'`,
`current_period_end = now + 30d|365d`, write a `billing_events` row. **All-Access** = one `sku='all_access'`
row. Server-authoritative throughout (amount, verify, idempotency) per TEAM §5.

**Next (S5): Razorpay Subscriptions** (auto-renew via e-mandate/UPI AutoPay) — `razorpay_subscription_id`,
`subscription.charged` webhook extends `current_period_end`. One-time MVP de-risks first; recurring is
additive. (OQ-1.)

**Lifecycle:** a daily check (boot goroutine → later River) flips lapsed `active`→`past_due` after
`current_period_end` + grace; `past_due`→`canceled` after the grace window; the WhatsApp runtime gate and
publish stay live during grace, then **pause with a clear "renew to stay live" banner** — never silently
break a customer's live store/bot (OQ-3).

---

## 9. Reuse map (file pointers — build on what exists)

- Razorpay adapter + `payment.Provider`: `internal/payment/` (A-2). Subscription reuses it with env keys.
- Per-workspace scoping: `requireWorkspace` + `workspaceFromCtx` in `internal/httpapi`.
- Encrypted secrets pattern (if we ever store anything secret): `internal/bot/crypto.go` (AES-256-GCM).
- Go-live endpoints to gate: `internal/httpapi/website.go` (publish), `admin.go` (reviews config, bot save).
- WhatsApp runtime: the webhook processor in `internal/bot` + `internal/httpapi/webhook.go`.
- Reserve-then-act / idempotency precedent: `public_usage` daily cap; `MarkOrderPaid` (order payments).
- Sidebar/Chrome/SidebarContext (state pills), `components/ui/` (paywall), `web/lib/api.ts` (new slice).
- Locked-pillar teaser pages already exist: `web/app/instagram`, `web/app/marketing`.

---

## 10. Build phases (small, reviewable, live-safe slices — TEAM.md SOP)

Each slice: `go build/vet/test` + `npm run build` (web + site) green, **live-bot gate + storefront smoke
test**, senior review.

- **S0 — Product catalogue, single source + marketing funnel copy (no behaviour gate).**
  `web/lib/products.ts` + `site/lib/products.ts` + `internal/products`; retire `plans.ts`. Rebuild the
  site Pricing section (à la carte + All-Access) + rename CTAs + deep-link to `/signup?products=`.
  *Gate:* nothing enforced yet; live unaffected.

- **S1 — Entitlements + admin foundation (additive, inert + backfill).**
  Migration `0026` (`workspace_products` + `billing_events` + `product_pricing`) + `schemaSQL` mirror;
  **seed `product_pricing` from `internal/products` defaults**; **backfill existing workspaces to active
  all_access (P-D6)**; Go store + `EntitledTo`; read APIs `GET /api/products` (price book, code fallback)
  + `GET /api/workspace/products` (state). **Admin (P-D7):** `/admin/pricing` editor +
  `PUT /api/admin/pricing/{sku}`; grant/revoke `PUT /api/admin/workspaces/{id}/products/{sku}` + the
  product matrix on `/admin/users/[userId]`. **No customer-facing enforcement yet.** *Gate:* live bot +
  storefront untouched (backfilled active).

- **S2 — Signup multi-select + CRM product surfacing (still no paywall).**
  2-step `/signup`; insert `test` rows; sidebar state pills + "Add product" catalogue; test surfaces
  labelled; cross-sell footer shell. Enforcement runs in **warn-only** (log, don't block) to shake out
  false negatives. *Gate:* anyone can still do everything (warn-only).

- **S3 — Turn on enforcement (paywall).**
  Add the `EntitledTo` **API gate** to publish / whatsapp-connect+webhook / reviews-enable (return 402);
  paywall modals on the matching UI actions. Backfilled workspaces already active → **live bot + live
  storefronts unaffected** (verify in the gate). Test stays free. *Gate:* live-bot answers + a published
  storefront still serves + a brand-new free workspace is correctly blocked from going live.

- **S4 — Razorpay subscription billing (one-time period MVP).**
  Platform Razorpay (env keys) reusing the adapter; `POST /api/billing/checkout` + Checkout.js + webhook
  (signature-verified, idempotent) flips `test→active`, sets `current_period_end`, writes `billing_events`;
  All-Access path; Settings → Billing page + receipts. *Gate:* a test→pay→live round trip in Razorpay
  test mode; double-webhook is idempotent.

- **S5 — Lifecycle + recurring + polish.**
  Renewal/expiry (grace → past_due → pause-with-banner), Razorpay **Subscriptions** auto-renew, dunning,
  cross-sell/analytics polish, admin view of entitlements per workspace.

---

## 11. Live-safety & back-compat (Principle #1 — non-negotiable)

1. **Backfill in the same migration that adds the table** — existing workspaces are `active all_access`
   before any gate exists, so enforcement (S3) cannot paywall or break the live `indian-blocks-print`
   bot or any published storefront.
2. **Enforcement ships in warn-only first (S2)** then blocking (S3) — we read the logs before we block.
3. **Additive/idempotent migration**, mirrored once in `schemaSQL` (fix drift while here per RESTRUCTURE).
4. **No URL changes** — `/signup` stays `/signup`; new routes are additive.
5. **Pause, never silently break** — a lapsed live product shows a renew banner during grace; we never
   yank a customer's live bot/store without warning (OQ-3).

---

## 12. Security (Security/Privacy hat)

- **Entitlement is server-side** (`EntitledTo` in the handler) — the UI gate is convenience only; a forged
  client cannot publish/connect/enable without an active row. IDOR test: workspace B cannot flip workspace
  A's product.
- **Payments:** amount computed server-side from `internal/products`, payment **server-verified**
  (signature), webhook **signature-verified + idempotent**, platform keys in **env/secrets**, never logged
  or sent to the frontend (TEAM §5).
- **Public `/public/review/{id}`** respects entitlement (404 when not active) without leaking which
  workspaces exist; existing rate-limits/CORS unchanged.
- Billing ledger is append-only and auditable; no negative/duplicate charges (idempotent on `razorpay_ref`).

## 13. Single-source-of-truth updates (R1 — fold into RESTRUCTURE E14)

- Delete `web/lib/plans.ts` + `site/lib/plans.ts` (Starter/Growth/Pro) → `products.ts` is the only price
  source; `web/app/settings` + `site/components/Pricing.tsx` + site structured-data import it.
- Go prices/skus in `internal/products` only; Razorpay amount derives from it (never the client).
- Update `workspaces.plan` usage: keep the column but it is superseded by entitlements (document the
  mapping; don't drop — one-way door). Update CLAUDE.md/HANDOFF/GUIDE/DESIGN to the per-product model.

---

## 14. Open decisions for sign-off

| # | Question | Resolution (2026-06-20) |
|---|---|---|
| **OQ-1** | Billing MVP | ✅ **One-time period** (manual renew) first; Razorpay Subscriptions auto-renew in S5. |
| **OQ-2** | All-Access price | ✅ **₹299/mo · ₹2,999/yr** — and **admin-configurable** (P-D4, `product_pricing`). |
| **OQ-3** | Lapse behaviour | ✅ **Grace → pause-with-renew-banner** (P-D8); never silently kill a live bot/store. |
| **OQ-4** | CTA naming | **"Try Free"** primary + "See live demo" secondary (adjust in copy review). |
| **OQ-5** | Grandfather existing users | ✅ Handled via **admin grant/revoke** (P-D7) — comp pilot users free all_access; revoke any time. |
| **OQ-6** | Coming-soon products | **Waitlist** (IG/Marketing not buyable until built). |
| **OQ-7** | Per-merchant Razorpay reuse | ✅ **Separate platform account** for subscriptions (P-D5). |

---

## 15. Definition of done

- [ ] §0 decisions + OQ resolved, recorded as ADRs.
- [ ] `products.ts` (web + site) + `internal/products` are the **only** price/sku source; `plans.ts` retired.
- [ ] Migration `0026` applied to Supabase + verified + mirrored in `schemaSQL`; **existing workspaces
      backfilled to active all_access** (live bot + storefront verified unaffected).
- [ ] Signup multi-select creates `test` rows; CRM sidebar shows per-product state; "Add product" works.
- [ ] Go-live endpoints (publish · whatsapp connect/webhook · reviews enable) enforce `EntitledTo`
      server-side (402); paywall modals on the matching UI; **test surfaces stay free**.
- [ ] Razorpay test→pay→live round trip flips `test→active`; webhook signature-verified + idempotent;
      `billing_events` ledger correct; Settings → Billing shows it.
- [ ] `go build/vet/test` + `npm run build` (web + site) green at every slice; live-bot + storefront
      gates pass each slice; senior review per slice.
- [ ] Docs updated (CLAUDE/HANDOFF/GUIDE/DESIGN → per-product model; this plan archived when shipped).

---

> **Execution status:** PLAN ONLY. On sign-off we start **S0** (catalogue single-source + funnel copy —
> zero behaviour risk), then S1 (entitlements + backfill), and so on. Every slice is additive,
> backfilled-before-enforced, green-building, and gated by the live-bot + storefront smoke tests — the
> live site is never at risk. Owner action in parallel: **open/confirm the platform Razorpay account +
> share test keys** (same account that later powers per-merchant if desired).
