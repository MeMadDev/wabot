# Billing, the go-live gate and the message quota

verified: 2026-12-10 (routes, files and constants checked; no payment was run)

## What it does, for whom
Decides whether a workspace is **live** (may send real WhatsApp messages), takes payment for
plans and message packs, and counts messages against a monthly allowance. Status: **live.**

## Journeys
**Customer** (the business's customer): sees nothing; if the business is not live or is out of
messages, the bot does not reply.

**Owner**
1. See plan, dates, usage and payments: `/billing` (`web/app/billing/page.tsx`,
   `web/components/billing/MySubscription.tsx`) ← `GET /api/billing/overview`.
2. Buy or renew: pick a term → `web/components/CheckoutModal.tsx` → Razorpay →
   `POST /api/billing/checkout` then `POST /api/billing/verify`.
3. Cancel autopay (ends at cycle end): `/billing` → `POST /api/billing/cancel`.
4. Out of messages: popup `web/components/MessageLimitModal.tsx` or `/billing` →
   `POST /api/billing/messages/checkout` + `/verify` (`web/lib/messagePacks.ts`).
5. Reminded to renew: `web/components/RenewBanner.tsx`. Blocked action → `web/components/PaywallModal.tsx`.
6. Told that Meta bills separately: `web/components/MetaBillingNote.tsx`.

**Operator**
1. Set prices and which products are sellable: `/admin/pricing` (`PUT /api/admin/pricing/{sku}`).
2. Grant a product free, or revoke it: `/admin/users/[userId]` → **Grant / Revoke**
   (`PUT /api/admin/workspaces/{wsID}/products/{sku}`).
3. See what a customer paid: payments ledger on the same page (`GET …/billing`).
4. Add messages for a customer: WhatsApp usage card (`POST …/message-packs`).
5. NO SCREEN: refund, changing a term mid-cycle, the `WHATSAPP_ENFORCE_PLAN` kill switch (Render env).

## Data and endpoints
- Tables: `product_pricing` (price book), `workspace_products` (entitlements), `billing_events`
  (ledger) in `migrations/0001_init.sql`; `whatsapp_usage`, `ai_usage`
  (`migrations/0042_whatsapp_usage_billing.sql`); `whatsapp_usage_daily` (`0048`).
- Handlers: `internal/httpapi/billing.go` (checkout, verify, cancel, `billingWebhook` at
  `POST /public/billing/webhook`), `internal/httpapi/quota.go` (overview, packs, the 402 mapping).
- Rules: `internal/products/products.go` (`Satisfies`, `Live`, states), `internal/bot/quota.go`
  (constants), `internal/bot/quota_store.go`, `internal/bot/entitlements_store.go`
  (`ProcessLapses`: the hourly lapse sweep), `internal/bot/ai_budget.go` (`AIDailyLimit`).

## Truth sources
Plan prices (§1), allowance and pack price (§2), product status (§4) in
`docs/kb/product/TRUTH_SOURCES.md`. No ₹ amount is typed in a screen or a prompt.

## Invariants
- The amount is computed on the server from the price book, never taken from the client.
- An entitlement becomes `active` only after the signature is verified (verify or webhook).
- Verify and webhook are idempotent: no double credit.
- Live = `active`, or `past_due` inside the grace window. `test`, `canceled` or no row = not live.
- "Is WhatsApp live?" is asked only through `products.Satisfies(whatsapp)`
  (WhatsApp, All-Access or SmartSeller Pets). All-Access does not grant Pets.
- A timed trial ends straight in `canceled` (never `past_due`) — in flight.
- Platform billing and a store's own Razorpay keys (`/payments`) are separate systems.
- Each business pays Meta directly; our price never includes Meta's fees.
- `pet_shop` cannot be bought yet: checkout refuses non-live SKUs.

## Tests and evals
- `internal/httpapi/billing_quota_test.go`, `billing_overview_test.go`, `billing_webhook_test.go`
  (new, in flight), `embedded_signup_entitlement_test.go`; `internal/bot/quota_store_test.go`,
  `quota_test.go`, `ai_budget_test.go`; `internal/products/satisfies_test.go` (in flight).
- Most are DB-gated: run with your own test database (`docs/kb/code/RUN.md`).
- Manual payment checklist: `docs/reference/TEST.md` §4.

## Known gaps
- Message-limit numbers are typed in five copy files (`TRUTH_SOURCES.md` §2).
- Razorpay webhook matches by workspace + SKU, not subscription id (`docs/plans/PET_TRIAL_PLAN.md` §7).
- The placeholder `pet_shop` price is readable at `GET /public/plans`.
