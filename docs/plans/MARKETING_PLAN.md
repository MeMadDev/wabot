# WhatsApp Marketing Messages + Wallet Billing — SmartSeller

**Status**: 🟡 DRAFT v1 — for review. **No code written yet.** Plan only; we execute after sign-off
(TEAM.md SOP §1, RESTRUCTURE_PLAN review-first).
**Author**: Cross-functional team (PM · Architect · Backend · DB · Frontend · Payments · Security · Compliance · Docs)
**Date**: 2026-06-16
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [DESIGN.md](../reference/DESIGN.md) ·
[INTEGRATIONS_PLAN.md](INTEGRATIONS_PLAN.md) · [TOKENS.md](../reference/TOKENS.md) · [TEAM.md](../reference/TEAM.md)

---

## 0. The goal (one line)

Turn the **locked Marketing pillar** into a working product: a seller can send WhatsApp
**transactional nudges** (cart waiting, order confirmed, out for delivery) and **promotional
broadcasts** (offers, new collection), with **products embedded** in the message — and we make
margin by selling **prepaid message credits** (Meta costs us ~₹0.9, we charge ~₹1.2).

## 0.1 Decisions locked by the founder (2026-06-16)

| # | Decision | Choice |
|---|---|---|
| **M-D1** | Billing model | **Tech Provider FIRST, BSP/markup LATER.** In Tech Provider the **seller pays Meta directly** for messages (postpaid card in Meta Business Manager) — **no per-message markup, no message-credit wallet in our CRM**. We monetize marketing by **gating it behind a plan tier**. The reseller wallet (₹0.9→₹1.2) is a **later BSP-phase upgrade** (M5). |
| **M-D2** | v1 scope | **Both, foundation-first.** Build contacts + opt-in + template engine first, then ship transactional automations AND promotional broadcasts together. |
| **M-D3** | Payments now | **Dummy now, Razorpay by config-swap later.** *Our subscription/plan* billing rides the existing `payment.Provider` interface; going live = drop in the Razorpay API key (same account as subscription billing), **no further dev**. (Message costs are Meta↔seller, not ours, in Tech Provider.) |

> **Resolved tension:** Tech Provider-first **agrees** with INTEGRATIONS_PLAN's locked D-I1
> ("customer pays Meta directly"). The §2 conflict is gone — markup is explicitly deferred to a future
> BSP phase, so nothing here contradicts the Integrations plan.

---

## 1. The two message classes (and why Meta cares)

The founder described two things; Meta treats them as different products with different rules and prices.

| What the seller calls it | Meta category | When it can be sent | Relative cost |
|---|---|---|---|
| "Cart is waiting", "order confirmed", "out for delivery" | **UTILITY template** | Anytime (even outside 24h window), tied to a transaction | cheap |
| "20% off this weekend", "new collection drop" | **MARKETING template** | Anytime to **opted-in** contacts (outside the window) | most expensive |
| (Free-form bot replies we already do) | **Service** (session message) | Only inside the **24-hour** window after the customer messages us | free |

**Critical rule:** to message someone who has **not** messaged you in the last 24h — which is the
whole point of marketing — you **must** use a **Meta-approved template (HSM)**. You cannot send
free-form text. This is the single biggest piece of new engineering.

> ⚠️ **Approvals are the timeline, not the code** (same lesson as INTEGRATIONS_PLAN §0.1). Every
> template must be submitted to Meta and approved (minutes-to-hours typically, but rejections happen).
> The number also carries a **quality rating** that throttles/bans sending if recipients block/report —
> so **opt-in is mandatory**, not optional.

## 2. Who pays for messages? (Tech Provider model — phase 1)

In Tech Provider mode, **the seller pays Meta directly** for WhatsApp messages:
- The seller adds **their own card** to their WhatsApp account in **Meta Business Manager → WhatsApp
  Manager → Billing & payments** (or during Embedded Signup). It is **postpaid/threshold-billed** —
  Meta auto-charges as they send. It is **not** a prepaid balance loaded in our CRM.
- **No money for messages flows through SmartSeller**, so **no per-message markup** and **no
  message-credit wallet** in the CRM this phase.
- What the CRM **does** do: **deep-link** the seller to their Meta billing page ("Manage WhatsApp
  billing →"); **show usage/spend** from Meta's API where available; **warn** if no card is set up so
  campaigns don't silently fail; and **collect our own subscription** (the plan that unlocks marketing)
  via Razorpay.

**Future BSP phase (M5, deferred):** to take a per-message markup (₹0.9→₹1.2 prepaid packs), SmartSeller
must become the billing party — become a **BSP** or sit on a **partner BSP/aggregator**. Only then do we
build the prepaid **wallet / ledger / rate card**. The marketing code we ship now is unchanged by that
switch; the wallet is an additive layer. **Not in scope until founder revisits (M-OQ1).**

## 3. What we reuse vs. what we build

**Reuse (already live):**
- Send-to-any-number engine — [internal/whatsapp/client.go:140](internal/whatsapp/client.go#L140) `SendAs`, `UploadMediaFromURL`.
- Shared **product catalogue** + card builders ([internal/bot/products.go]) → "add products to a message" is wiring, not new infra.
- **`payment.Provider`** interface + `DummyProvider` ([internal/payment/]) — wallet top-ups ride this; Razorpay swaps in by env.
- **Atomic reserve-then-act** pattern already proven in `public_usage` (daily cap) → reuse for wallet debits.
- `workspaces.plan` field (gating).

**Build (new):**
1. **Meta HSM template support** in `internal/whatsapp` — create/sync/submit/send approved templates (the big one).
2. **Contacts + opt-in** — `contacts` table (phone, opt-in status, source, tags); consent capture.
3. **Wallet + ledger + rate card** — prepaid credits in paise, every debit/credit logged, per-category sell price.
4. **Campaigns + sends** — campaign object, audience selection, cost preview, scheduling, per-recipient delivery log.
5. **Razorpay adapter** (config-swap; same account as subscription billing).
6. **Marketing CRM UI** — unlock the `/marketing` page: wallet/top-up, template library, campaign builder, automations, results.

## 4. The wallet / markup model — DEFERRED to the BSP phase (M5)

> **Not built in the Tech Provider phase.** Documented here so the later BSP upgrade is a clean,
> additive layer (the marketing code in M0–M3 does not depend on it). Build only after the founder
> moves to a BSP/partner-BSP (M-OQ1).

When we become a BSP and money flows through us:
- Each **workspace** has a **credit balance in paise** (`wallet.balance_paise`).
- A **rate card** (config-driven, per template category) holds the **sell price**: e.g. Marketing ₹1.20,
  Utility ₹0.70, Authentication ₹0.40. Meta's wholesale cost is tracked internally for margin reporting.
- **Top-up packs** via Razorpay: e.g. *₹1,200 → 1,000 marketing credits*, *₹4,800 → 4,000*
  (bigger packs = cheaper per unit, all margin-positive). Packs are config, not hard-coded.
- **Send = atomic reserve-then-debit.** On campaign send we reserve `recipients × rate`, then debit
  per accepted message. **Balance can't go negative**; insufficient balance blocks the campaign with a
  "top up" prompt.
- **Failed/undelivered messages are auto-refunded** to the wallet (Meta doesn't charge for failures, nor do we).
- **`wallet_ledger`** records every movement (top-up, campaign debit, refund, manual adjustment) with
  running balance → auditable, dispute-ready.

## 5. Schema (new migrations, additive + idempotent, mirrored in `schemaSQL`)

Next free migration is **0022** (current highest is `0021_categories.sql`).

**Tech Provider phase (build now):**
```
0022_contacts.sql
  contacts(id uuid, workspace_id fk, phone, name, opt_in_status,           -- opted_in|opted_out|unknown
           opt_in_source, tags[], last_contacted_at, created_at, updated_at)
  unique(workspace_id, phone)

0023_marketing_templates.sql
  marketing_templates(id uuid, workspace_id fk, name, category,           -- utility|marketing|authentication
                      language, body, header, buttons jsonb, product_ids[],
                      meta_template_name, meta_status,                     -- draft|pending|approved|rejected
                      meta_reject_reason, created_at, updated_at)

0024_campaigns.sql
  campaigns(id uuid, workspace_id fk, template_id fk, name, status,        -- draft|scheduled|sending|done|failed
            audience_filter jsonb, scheduled_at,
            sent_count, delivered_count, failed_count, created_at)
  campaign_sends(id uuid, campaign_id fk, contact_id fk, wa_message_id,
                 status, error_reason, created_at)                        -- mirrors messages.status lifecycle
```

**BSP phase (deferred, M5):** `wallet(workspace_id PK, balance_paise, currency, updated_at)` +
`wallet_ledger(... delta_paise, balance_after, reason, ref ...)`, plus `est_cost_paise` on campaigns and
`cost_paise` on `campaign_sends`. Rate card + top-up packs in **config** / a small `marketing_rate_card`
table. Not built until the founder moves to a BSP (M-OQ1).

## 6. Build phases

- **M0 — Foundation (no Meta approval needed; safe to start after sign-off).**
  `contacts` + opt-in, `marketing_templates`/`campaigns`/`campaign_sends` schema (0022–0024).
  `/marketing` CRM shell (unlock the locked page): contacts list + opt-in, plan-tier gate, and a
  **"Manage WhatsApp billing →" deep-link to Meta** (+ usage display where the API allows). Subscription
  billing already rides `payment.Provider` (dummy now, Razorpay by env later, M-D3). **Gate:** builds
  green, live bot + storefront untouched.
- **M1 — Templates.** Meta HSM create/sync/submit/send in `internal/whatsapp`; template library UI with
  **product cards embedded**; submit-for-approval + status tracking (pending/approved/rejected + reason).
- **M2 — Campaigns (promotional).** Pick template → pick audience (contacts + past customers, **opt-in
  filtered**) → send/schedule → per-recipient delivery tracking → results dashboard.
- **M3 — Automations (transactional triggers).** Event-driven UTILITY templates fired from the orders
  system: **abandoned cart** ("cart waiting"), **order confirmed**, **out for delivery / status change**.
  These reuse the orders/events tables — the founder's "order in cart for checkout" nudge.
- **M5 — Wallet / markup (DEFERRED, BSP phase).** Only after the founder moves to a BSP/partner-BSP:
  add `wallet` + `wallet_ledger` + rate card + top-up packs + per-message cost preview/debit. Purely
  additive on top of M0–M3.

## 7. Go-live = config swap (M-D3, no rework)

Going live is **just dropping in the Razorpay key** — by design:
- **Our subscription/plan** billing goes through the **`payment.Provider`** interface; today it's
  `DummyProvider` (`PAYMENT_PROVIDER=dummy`). Set `PAYMENT_PROVIDER=razorpay` + the Razorpay key/secret
  (same merchant account as the subscription plan) and **real money flows with zero code change**.
- The Razorpay adapter (G2 roadmap item) is built once and serves order payments, subscriptions, and
  (later, in the BSP phase) wallet top-ups.
- **Message costs are Meta↔seller in Tech Provider** — they're not in our `payment.Provider` path at all.
  When we move to BSP (M5), wallet top-ups slot onto the same provider with no rework.

## 8. Compliance & safety (non-negotiable for WhatsApp)

- **Opt-in is mandatory** for marketing. Capture consent (storefront checkbox, WhatsApp keyword,
  import-with-proof) → `contacts.opt_in_status`. Campaigns send **only** to `opted_in`.
- Every marketing message must offer an easy **opt-out** ("reply STOP"); STOP flips status to `opted_out`.
- Respect the **24h window** rule (templates outside it, free-form inside).
- **Quality rating guardrails:** rate-limit sends, surface Meta's per-number quality rating, pause
  campaigns if rating drops — protects the seller's number from being banned.
- Wallet debits/refunds are atomic and logged (no double-charge, no negative balance).

## 9. Open questions for sign-off

| # | Question | Resolution (2026-06-16) |
|---|---|---|
| **M-OQ1** | Billing party / markup. | ✅ **Tech Provider first** (no markup), **BSP deferred to M5**. Revisit become-a-BSP vs partner-BSP then. |
| **M-OQ2** | Which plan tier unlocks marketing? | ✅ **Growth tier** (₹2,499). Marketing features gated behind Growth+. |
| **M-OQ3** | Audience sources for v1. | ✅ **All three** — manual import, past customers, past WhatsApp contacts — **opt-in filtered**. |
| **M-OQ4** | Wait for Embedded Signup before templates? | ✅ **No** — **test templates on the `indian-blocks-print` test number** meanwhile; production self-serve connect comes via INTEGRATIONS_PLAN P2. |
| **M-OQ5** | (BSP phase) Rate card + packs. | Deferred to M5. Lean: Marketing ₹1.20 / Utility ₹0.70; packs 1k/4k/10k. |

**Connection flow note:** Connecting a seller's WhatsApp is **owned by INTEGRATIONS_PLAN** (P2 Embedded
Signup — a Meta-hosted popup launched from our CRM; the seller logs in, picks/creates their WABA, OTP-
verifies, sets a PIN, and **adds their own card so Meta bills them directly**). That popup requires Meta
approvals (Tech Provider + Business Verification + App Review + `config_id`) — until they land, use the
**concierge/manual connect** (paste token, works today). **Marketing reuses whatever connection exists**
and does not block on P2; M0–M3 develop against the `indian-blocks-print` test number.

## 10. Reuse map (file pointers)

- Send: [internal/whatsapp/client.go:140](internal/whatsapp/client.go#L140) (`SendAs`), media upload above it.
- Outbound types/limits: [internal/outbound/message.go:14](internal/outbound/message.go#L14).
- Products + cards: [internal/bot/products.go].
- Payment provider + dummy: [internal/payment/provider.go:42](internal/payment/provider.go#L42), [internal/payment/dummy.go:15](internal/payment/dummy.go#L15).
- Reserve-then-act precedent: `public_usage` (daily cap) in the Postgres store.
- Orders/events (for M3 triggers): `orders`, `events` tables.
- CRM page to unlock: `web/app/marketing`.

---

> **Execution status:** PLAN ONLY. Proceed to **M0** after sign-off of §9 (especially **M-OQ1**, the
> credit-line decision — it's the only thing that blocks charging real money). Every phase is additive,
> config-gated, green-building, and gated by the live-bot + storefront smoke tests — the live site is
> never at risk.
