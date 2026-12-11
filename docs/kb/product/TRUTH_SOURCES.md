# TRUTH_SOURCES — facts that drift, their one source, and every place that shows them

verified: 2026-12-10 (greps run on that date; results in each section).

Why this exists: the pet pricing story changed three times in four days (`docs/kb/decisions/LOG.md`)
and the copy drifted across billing, help, the landing page and Meera. **Rule: one source per
fact, one constant per app, and a grep that proves it.** If you change one of these facts, run
its grep, fix every extra hit or open a ticket for it, and update the allow-list here.

## 1. SmartSeller plan prices and plan names
- **Source:** the price book, table `product_pricing`, edited on `/admin/pricing`
  (`PUT /api/admin/pricing/{sku}`). Each row stores the TOTAL for its term (`monthly_paise`,
  `quarterly_paise`, `annual_paise`; `yearly_paise` is legacy, unused). Go defaults and maths:
  `internal/products/products.go` (`Defaults`, `Satisfies`). Seed data: migrations 0043 / 0044 (never edit).
- **How surfaces must read it:** CRM → `GET /api/plans` (`api.listProductPrices` in
  `web/lib/api.ts`), maths in `web/lib/pricing.ts`. Site → `GET /public/plans` via
  `site/lib/products.ts`. Bots and Meera → `{{price.<sku>.<field>}}` tokens
  (`internal/bot/price_tokens.go`). `/api/products` is the catalogue, not the price book.
- **Surfaces that show it:** `/billing` (`web/app/billing/page.tsx`,
  `web/components/billing/MySubscription.tsx`), `/settings` ("Your products"), `/admin/pricing`,
  site pricing (`site/components/Pricing.tsx`), pets landing pricing
  (`site/components/pets/PetsPricing.tsx`), Meera's knowledge (`internal/assistant/kb.md`),
  the sales bot `smartseller-assistant` (DB config), help (`web/lib/help/billing.tsx`), the site's JSON-LD.
- **Last known values (2026-12-06; the DB is the truth):** WhatsApp AI ₹999 a month (autopay) ·
  ₹2,499 for 3 months · ₹8,999 for a year (one-time).
- **Grep** (a typed plan price outside the allow-list is drift):
  ```bash
  grep -rnE '₹ ?(999|2,?499|8,?999|1,?999|19,?999)([^0-9]|$)' web/app web/components web/lib \
    site/app site/components site/lib internal/assistant internal/knowledge
  ```
- **Allow-list (2026-12-10: the grep returned only these):** comments in `web/lib/pricing.ts`,
  `site/lib/products.ts`, `web/app/billing/page.tsx`; All-Access display fallbacks in
  `web/lib/products.ts` (`ALL_ACCESS.monthly` / `.yearly`; All-Access is "Coming soon"); and
  example prices of a *merchant's* goods, which are not our prices:
  `site/components/demo/scenarios.ts`, `web/components/website/editor/sectionMeta.ts`,
  `web/app/website/discounts/page.tsx`, `internal/knowledge/checklist.go`.

- **Paid-ahead cap:** a one-time term may extend at most 24 months beyond today; checkout refuses
  past it (409) and a payment that lands past it is recorded refund_owed. Source:
  `products.PaidAheadMonths` (`internal/products/paid_term.go`). No copy states it yet.

## 2. Message allowance and pack price
- **Source:** constants in `internal/bot/quota.go` (`IncludedMonthlyMessages`, `MessagePackSize`,
  `MessagePackPricePaise`, `MaxPacksPerPurchase`). The CRM reads live usage from
  `GET /api/usage/whatsapp` and `GET /api/billing/overview`.
- **Last known values:** 10,000 messages a month included; packs of 1,000 for ₹100.
- **Grep:**
  ```bash
  grep -rnE '10,?000 (WhatsApp )?messages|₹ ?100 per 1,?000' web/app web/components web/lib \
    site/app site/components site/lib internal/assistant internal/knowledge
  ```
- **Known typed copies (2026-12-10) — NOT single-sourced; changing the constant means editing all
  of them; needs a ticket:** `web/lib/products.ts`, `site/lib/products.ts`, `site/lib/pets.ts`
  (two lines), `web/lib/help/billing.tsx`, `internal/assistant/kb.md`. Test fixtures in
  `internal/assistant/assistant_test.go` and `internal/assistant/live_test.go` are fine.

## 3. SmartSeller Pets pricing story
- **Source:** founder ruling 2026-12-10 (`docs/kb/decisions/LOG.md`); wording in
  `docs/plans/PET_TRIAL_PLAN.md` §8. Separate product, one price that includes WhatsApp replies,
  price not published, free trial on request, never "₹0", never an amount.
- **One constant per app:** CRM `PET_PRICING_NOTE` in `web/lib/pets.ts` (used by
  `web/components/pets/PetToolsPlanRow.tsx` and `web/lib/help/pet-shop.tsx`); site `PETS_PRICING`
  in `site/lib/pets.ts`; Meera `internal/assistant/kb_pets.md`. Help and Billing copy were still
  being edited on 2026-12-10 (in flight): re-run the grep before trusting them.
- **Other places the story is told in sentences (must agree):** `web/lib/help/pet-shop.tsx`,
  `web/components/pets/PetToolsPlanRow.tsx`, `web/lib/entitlements.ts`, `web/app/bots/[id]/page.tsx`,
  the admin card helper text (`web/components/admin/PetShopAdminCard.tsx`).
- **Grep** (must print nothing but money-formatting comments):
  ```bash
  grep -rnE '₹ ?0([^-9,.]|$)|free forever' web/app/pet web/components/pets web/lib/pets.ts \
    web/lib/pets web/lib/help/pet-shop.tsx site/components/pets site/lib/pets.ts internal/assistant/kb_pets.md
  ```
  2026-12-10: three hits, all about ₹0 *bills* (a free item), none a Pets price:
  `web/lib/pets/receipt.ts`, `web/lib/pets/format.ts`, `internal/assistant/kb_pets.md`.
- **Known leak:** the placeholder `pet_shop` row in the price book is readable at
  `GET /public/plans` (not rendered anywhere; PET_TRIAL_PLAN §7).

## 4. Product status (live / coming soon)
- **Source:** `status` in the price book (`products.Defaults` for a fresh DB). Display mirrors:
  `web/lib/products.ts`, `site/lib/products.ts` (two apps, kept in sync by hand). The Brain's
  allowed products: `LaunchedPillars` in `internal/intel/launched.go`.
- **Check:** only `whatsapp` is `live`; every other SKU says "Coming soon" on `/billing`, the
  site and in Meera's knowledge.

## 5. Brand strings, domains, emails
- **Source:** `web/lib/config.ts` (CRM) and `site/lib/config.ts` (site): `ROOT_DOMAIN`, `BRAND`,
  `SUPPORT_EMAIL`, `API_BASE`, `BACKEND_URL`, `APP_URL`, `PETS_URL`. Go side: `internal/config`.
- **Grep:** `grep -rn "smartseller\.in" web/app web/components site/app site/components` should
  show imports of the constants, not new literals.

## 6. WhatsApp message limits
- **Source:** constants in `internal/outbound/message.go`; used by `outbound.Validate` and the
  LLM format instructions. Never restated in a prompt or a component.

## 7. Migration numbers, live bots, test account
- **Source:** `docs/kb/STATE.md`. `CLAUDE.md` repeats only the next free migration number.
