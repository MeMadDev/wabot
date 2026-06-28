# Architecture, DB & Routing Audit — SmartSeller

**Status**: 🔴 ANALYSIS (read-only) — for review. **No code/schema changed.** Findings grounded against the
**live Supabase DB** (queried 2026-06-21), the Go router (`internal/httpapi/*`), the migrations + `schemaSQL`,
and the Next.js app (`web/app`, `web/lib`). Correction is phased + live-safe (TEAM.md Principle #1).
**Author**: senior DB + API + frontend review. **Date**: 2026-06-21.
**Prereqs**: [TEAM.md](TEAM.md) · [RESTRUCTURE_PLAN.md](../plans/RESTRUCTURE_PLAN.md) · [TEST.md](TEST.md) · [PRODUCTS_PLAN.md](../plans/PRODUCTS_PLAN.md)

> Method: backend routes, DB schema, and frontend routes were each audited independently, then the DB
> findings were **verified against the live database** (the authoritative source). The live DB is the
> ground truth; where it disagrees with the migrations or `schemaSQL`, that disagreement is itself a bug.

---

## 0. Live database ground truth (queried 2026-06-21)

**20 tables** exist in production. Row counts (context for live-safety):

```
workspaces 12   bots 5   products 109   messages 448   conversation_state 2   events 2
orders 5   website_config 1   reputation_config 4   reputation_responses 9   reviews 0
customers 0   customer_addresses 0   payment_accounts 0   categories 1
workspace_products 14   billing_events 3   product_pricing 6   bot_usage 3   public_usage 1
```

**Two facts that change the risk picture:**

1. **Per-product enforcement is LIVE and selective.** Of 12 workspaces, **4 have zero entitlement rows**;
   active paid entitlements are only `all_access×1, website×1, whatsapp×2`. The blanket "grandfather every
   workspace to active all_access" backfill described in PRODUCTS_PLAN P-D6 was **not** broadly applied —
   grants are explicit. ⇒ Any change to entitlement gating can paywall a real user. Touch with care.
2. **The live DB is STRICTER than both code sources.** Live enforces `bots.workspace_id NOT NULL` and
   `products.workspace_id NOT NULL` (verified; 0 null-workspace products). But **both** `migrations/0006`,
   `migrations/0007` **and** `schemaSQL` leave these **nullable** (the `SET NOT NULL` is commented out).
   ⇒ A rebuild from either code source produces a **weaker** schema than prod (reverse drift).

There is **no `schema_migrations` tracking table** — nothing records which migration files ran. The server
applies `schemaSQL` on every boot; the `migrations/*.sql` files are applied to Supabase by hand. So
**`schemaSQL` is the de-facto authority** and `migrations/` is an unverified parallel history.

---

## 1. The drift verdict (P0 — latent prod hazard)

**`migrations/*.sql` is NOT self-contained.** Six base tables are created **only** by `schemaSQL`
(`internal/bot/postgres.go`), never by any migration file:

| Table | Created by a migration? | Created by `schemaSQL`? | Live? |
|---|---|---|---|
| `messages` | ❌ | ✅ | ✅ |
| `events` | ❌ | ✅ | ✅ |
| `bot_usage` | ❌ | ✅ | ✅ |
| `products` | ❌ | ✅ | ✅ |
| `conversation_state` | ❌ | ✅ | ✅ (missed by every plan doc — it exists, the staff-inbox `needs_attention` table) |
| `public_usage` | ❌ (added in `0005` actually — verify) | ✅ | ✅ |

`0001_init.sql` creates **only** `bots`. Yet `0004`/`0005` do `ALTER TABLE messages …` and
`0007`/`0009`/`0011`/`0014`/`0016`/`0017`/`0020` do `ALTER TABLE products …`. **A from-scratch rebuild from
`migrations/` alone would fail** at `0004` (messages doesn't exist). DR restore, a fresh region, a CI test
DB, or onboarding a second environment all silently depend on `schemaSQL` running first.

`schemaSQL`'s own header comment says *"mirrors migrations 0001–0008"* — it actually carries **all** of
0001–0026 plus the 6 base tables. The comment is wrong and dangerous.

**Fix (additive, zero live risk):** make the schema **one source**. Recommended (RESTRUCTURE D-B2): embed
the `migrations/*.sql` files, add a back-dated `0000_base.sql` that `CREATE TABLE IF NOT EXISTS` the 6 base
tables to match live exactly, run them ordered + idempotent at boot, and delete `schemaSQL`. Test on a
scratch DB, diff against the live introspection above before pointing at Supabase.

---

## 2. Duplication & overlap matrix

### 2.1 Backend routes (`internal/httpapi/`)

| Issue | Detail | Severity |
|---|---|---|
| **`/api/reviews/*` means REPUTATION, not product reviews** | `admin.go:79-84` + `reputation.go` manage the Google-reputation pillar. Product star-ratings live at `/public/site/{slug}/reviews` (`reviews.go`). Same word, two subsystems. The admin sibling is even named differently: `/api/admin/reputation/{wsID}`. | High (cognitive trap) |
| **Three names for the price book** | `/api/plans` (`getProducts`), `/api/admin/pricing` (`adminGetPricing`), and the table `product_pricing` — all the same data. Meanwhile `/api/products` is the *catalogue*. "products" overloaded. | Medium |
| **Dead bot-scoped product aliases** | `/api/bots/{id}/products[...]` (`admin.go:73-76`) call the **same** handlers as `/api/products` and **ignore the `{id}`** in Postgres mode (workspace-scoped). Pure redundant surface. | Medium |
| **Two "orders" worlds** | commerce `/api/orders` (`orders.go`, real `orders` table) vs bot `/api/bots/{id}/events` (`events` table, the AI `notify` flags). Merged into one inbox by the staged `orders.go` work, bridging two tenancy models. | Medium |
| **Stale, misleading comments** | `admin.go:42-43` and `products.go:70` still describe a `GET /api/products`↔`/plans` collision that **no longer exists** (it was fixed to `/plans`). A future dev could "restore" the bug. | Low (but fix now) |
| **No live method+path collision** | Verified across every `r.Get/Post/Put/Delete`. The historical `/api/products` double-registration (TEST.md) is resolved. | ✅ OK |

### 2.2 Database (verified against live)

| Issue | Detail | Severity |
|---|---|---|
| **Two "reviews" tables** | `reviews` (product star ratings, FK→products) vs `reputation_config`+`reputation_responses` (Google reputation). Distinct, but "Reviews pillar" ≠ `reviews` table. | High (naming) |
| **Two "orders" tables** | `orders` (commerce, **workspace**-scoped, paise) vs `events` (bot notify flags, **bot**-scoped, no money). The unified Orders inbox reads both — crossing scoping models. | Medium |
| **`workspaces.plan` is dead** | Legacy single-plan string (`free_trial/starter/growth/pro`), superseded by `workspace_products` entitlements (0026). Two sources of "what can this workspace do." | Medium |
| **`bots.tenant_id` is dead** | Orphan `uuid` from a never-built Phase-2 multi-tenancy; superseded by `workspace_id`. Present in live, referenced by nothing. | Low |
| **`products.bot_id` is dead weight** | Products re-parented bot→workspace (0007); new rows insert `bot_id NULL`. Column + index `products_bot` retained "for transition," dead for live data. | Low |
| **`products.category` is a name-string, not an FK** | Category stored as text on every product **and** as a row in `categories`. Renames must propagate by hand. Classic name-as-FK smell. | Medium |
| **Money modeled two ways** | `orders.*` and `billing_events`/`product_pricing` use **paise (bigint)** ✅. But `products.price/mrp/stock` + variant prices are **free-text** (`"₹1,799"`), parsed to paise at order time. Un-validatable, un-sortable, silent-zero on malformed input. | Medium |
| **`orders.amount` is a stored derived total** | Documented `= subtotal − discount + tax + delivery_fee` but no CHECK/generated column enforces it. | Low |

### 2.3 Frontend (`web/app`, `web/lib`)

| Issue | Detail | Severity |
|---|---|---|
| **Two competing admin navs disagree** | Sidebar admin section (`Sidebar.tsx:495-498`) lists Overview/Users/Bots/Reviews; the admin tab-bar (`admin/layout.tsx`) lists Overview/Users/Workspaces/Bots/Pricing. Each omits items the other has. Neither is complete. | High |
| **"Orders" label collision** | Sidebar top-level "Orders" → `/orders` (commerce) **and** WhatsApp sub-nav "Orders & Enquiries" → `/bots/[id]/orders` (events). Different data, same word. | Medium |
| **Legacy `/bots/[id]/*` still load-bearing** | `/bots/[id]/{chats,settings,test}` are the **sole** home for WhatsApp conversations / bot settings / test chat — still linked from the Sidebar. RESTRUCTURE/PILLARS planned to retire them behind redirects; **not done**. `/bots/[id]/products` is already a dead pointer-stub (delete it). | Medium |
| **No route groups** | All chrome/auth decided at runtime in `Chrome.tsx` via `usePathname()` switches; the website-immersive check uses brittle exact `===` on 3 literals. No `(crm)/(public)/(auth)` groups. | Medium |
| **Public-fetch boilerplate duplicated ~10×** | `api.ts` repeats raw `fetch` + `if(!r.ok)throw` for public calls instead of using the existing `pubJSON()` helper. | Low |
| **`lib/products.ts` is a hand-synced mirror** | of `site/lib/products.ts` (separate Next app). Pillar list + default prices duplicated across two files; can drift from the live `/api/plans` price book too. | Medium |
| **Payments mis-grouped** | `/payments` (workspace-level gateway) is nested under the **Website** sidebar section. | Low |
| **`API_BASE` already single-sourced** | RESTRUCTURE_PLAN's "declared in 3 places" is **resolved** — now only `lib/config.ts:15` (re-exported elsewhere). | ✅ OK |

---

## 3. Inconsistencies (naming & conventions)

- **Table naming:** mostly plural, but `website_config`/`reputation_config` (singular), `payment_accounts`
  (plural for a one-row-per-workspace table), `bot_usage`/`public_usage`/`product_pricing` break convention.
- **PK strategy — three coexist:** `text` slug (`bots.id` ⇒ `bot_id` everywhere), `bigserial` (`messages`,
  `events`, `products`), `uuid` (everything since ~0006). `reviews` mixes a `uuid` PK with a `bigint`
  `product_id` FK.
- **`_enc` suffix inconsistent:** `payment_accounts.key_secret_enc`, `reputation_config.oauth_token_enc`
  carry it; **`bots.access_token` is also encrypted but isn't named `_enc`**.
- **`updated_at` trigger inconsistent:** auto-trigger on bots/workspaces/website_config/orders/customers;
  **absent** on products/categories/reviews/reputation_*/payment_accounts/workspace_products (those rely on
  app code to set it, or have no `updated_at`).
- **Route param names:** `{id}` overloaded (bot id / reputation response id / **workspace id** at
  `/public/review/{id}`); elsewhere `{pid}`, `{eventId}`, `{uid}`, `{wsID}`, `{sku}`, `{slug}`, `{ref}`,
  `{addressID}`. No convention.
- **Verb-in-path** is pervasive (`/billing/checkout`, `/payments/test`, `/categories/reorder`,
  `/website/publish`, `/reviews/fetch-place`, `/events/{eventId}/handle`) — pragmatic but unREST-y.
- **Singular vs plural routes:** `/api/workspace` (mine) vs `/api/workspaces` (admin); `/api/payments`
  (plural) operates on a single account.

---

## 4. FK / index / constraint gaps (verified against live)

- **Missing FKs (orphans on bot delete):** `messages.bot_id`, `events.bot_id`, `bot_usage.bot_id`,
  `public_usage.bot_id`, `conversation_state.bot_id` have **no FK** to `bots` (live-confirmed — only PKs).
  Deleting a bot leaves orphan rows. `products` correctly has the workspace FK + cascade.
- **Missing indexes on hot paths:**
  - `orders` has no `(workspace_id, status)` — the CRM inbox filters by status (live: only
    `orders_workspace_idx`, `orders_customer_idx`, `orders_payment_ref_uniq`).
  - `events` is indexed by `bot_id` but **not** by workspace — the merged Orders view queries across a
    workspace's bots.
  - `workspace_products` has **only** its PK — the lapse/renewal lifecycle (find `past_due` / expiring)
    scans (no index on `state` / `current_period_end`).
- **Tenancy NOT NULL not enforced in code** (live has it; sources don't) — fix the sources to match live.
- **`workspaces.owner_id` unique** ✅ (one workspace per user, live-confirmed).

---

## 5. Security / correctness flags (from the route audit)

- **Unthrottled public routes:** `publicOrderStatus` (`/public/site/{slug}/order/{ref}`),
  `publicStartPayment`, `publicConfirmPayment`, `publicListReviews` call **no** rate limiter (only the write
  paths do). Order-status is an unauthenticated `{ref}` lookup an attacker can poll/enumerate freely.
- **Entitlement gates are sparse + fail-open.** Only `saveBot` (real phone) and `publishWebsite` are gated;
  **reputation go-live (`PUT /api/reviews/config enabled=true`) is NOT gated**, though Reviews is a paid
  pillar (PRODUCTS_PLAN). And `requireEntitlement` **fails open** on DB error / dev mode — a degraded DB is
  a paywall-bypass window. *(Closing the reviews gate must be backfill-aware: 3 workspaces currently have
  `reviews` in `test` state and could be running a live QR — verify before enforcing.)*
- **No IDOR found** — workspace-scoped resources all route through `*InWorkspace` store methods. ✅
- **CORS:** `/api` defaults to `*` when `ALLOW_ORIGIN` unset (bearer-token API, so no cookie leak, but loose).

---

## 6. Correction plan — phased, additive, live-safe

Ordered safest-first. Every slice: `go build/vet/test` + `npm run build` (web+site) green, **live-bot +
storefront + entitlement smoke test**, senior review (TEAM.md §3). Nothing below changes a live URL without
a redirect, or a live schema destructively.

### Phase A — Zero-risk corrections (do first; no behaviour change)
- **A1. Schema single-source (P0).** Embed `migrations/*.sql`; add `0000_base.sql` (`CREATE TABLE IF NOT
  EXISTS` for messages/events/bot_usage/products/conversation_state/public_usage, matching live exactly);
  run ordered+idempotent at boot; delete `schemaSQL`. Adds a `schema_migrations` tracker. **Verified against
  the live introspection in §0** so the embedded schema == prod.
- **A2. Fix stale/wrong comments (P0).** Correct `admin.go:42-43`, `products.go:70`, and `schemaSQL`'s
  "mirrors 0001–0008" header.
- **A3. Add missing indexes (P0, additive).** `orders(workspace_id, status)`,
  `workspace_products(state, current_period_end)`, `events(... workspace path)`. Pure performance, no logic.
- **A4. Throttle the 4 open public routes (P0, security).** Add the existing `publicOrderRL`/`publicReviewRL`
  limiters to `publicOrderStatus`/`publicStartPayment`/`publicConfirmPayment`/`publicListReviews`.

### Phase B — Schema hygiene (additive, backfill-aware)
- **B1. Enforce tenancy NOT NULL in the sources** to match live (`bots.workspace_id`,
  `products.workspace_id`) — sources are weaker than prod today.
- **B2. Add FKs + ON DELETE to bot-scoped tables** (`messages/events/bot_usage/public_usage/
  conversation_state.bot_id → bots.id`). Verify no orphans first.
- **B3. Add `workspace_id` to `events`** so the Orders merge stops crossing scoping models (backfill from
  `bots.workspace_id`).
- **B4. Decommission `workspaces.plan`** (mark display-only or drop after confirming no reader gates on it).
  Decommission `bots.tenant_id` and `products.bot_id` once confirmed unused (one-way door — document first).

### Phase C — Naming & API consistency (URL-preserving via aliases)
- **C1. Rename reputation routes** `/api/reviews/*` → `/api/reputation/*` (+ keep old paths as aliases /
  redirect a release); align the public `/public/review/{id}` and the frontend `api.ts` calls.
- **C2. Retire the dead `/api/bots/{id}/products` aliases** (deprecate, then remove).
- **C3. Reconcile the two admin navs** into one source of truth (Sidebar ↔ `admin/layout.tsx`).
- **C4. Rename the WhatsApp "Orders & Enquiries"** UI label to "Enquiries" (or merge `events` into the
  unified inbox) to kill the "Orders" collision.

### Phase D — Structural refactor (the RESTRUCTURE_PLAN R3 slice)
- **D1. Route groups** `(public)/(auth)/(builder)/(crm)` — collapse `Chrome.tsx`'s pathname switch; URL-
  preserving.
- **D2. Retire `/bots/[id]/*`** behind redirects → canonical `(crm)/whatsapp/*`; delete the
  `/bots/[id]/products` stub.
- **D3. Dedupe** `api.ts` public fetches onto `pubJSON`; single-source `products.ts` (web↔site).
- **D4. Catalogue money as paise** + `products.category` → FK to `categories.id` (data migration; biggest
  change — do last, behind the storefront smoke test).

> **Recommended start: Phase A** (all four items are zero-behaviour-risk and close the two real hazards —
> schema rebuildability and the open public routes). Phases C/D are the RESTRUCTURE_PLAN web slice and want
> their own sign-off.

---

## 7. What is already fine (don't "fix")
- No IDOR; both payment worlds (platform billing vs per-merchant storefront) and both webhooks are cleanly
  separated. No live route collision. `API_BASE` is single-sourced. Workspace scoping via `requireWorkspace`
  is consistent. Paise money in orders/billing is correct. These are working — leave them.
