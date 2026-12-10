# TEST.md — pre-go-live verification (run this BEFORE every push to `main`)

`main` auto-deploys to production (Render + Vercel). Nothing ships until the gates
below pass. Payments + pricing + entitlements are **critical** — a single wrong
route, key, or shape breaks real money. This file is the checklist; keep it current
when routes change.

> Lesson learned: "it compiles + builds" is NOT enough. Two handlers were registered
> on the same path (`GET /api/products`) and the build was green while `/billing`
> silently read the wrong data. **Always boot the server and curl the real endpoint.**

---

## 0. The gate (every push)

**CI runs this automatically** on every push/PR (`.github/workflows/ci.yml`): build, vet, the full
test suite under `-race` against a throwaway Postgres 16 (DB-gated tests run instead of skipping),
the duplicate-route scan, and the `web` + `site` builds. Don't merge to `main` on a red run. To run
the same suite locally (never against Supabase — DB tests write and delete rows):

```bash
docker run -d --name ss-testpg -e POSTGRES_PASSWORD=testpw -e POSTGRES_DB=sstest -p 127.0.0.1:55432:5432 postgres:16-alpine
DATABASE_URL="postgres://postgres:testpw@127.0.0.1:55432/sstest?sslmode=disable" go test -race -count=1 -p 1 ./...
```

The Phase 1 core path (signed webhook → processor → reply on the right number; forged webhooks,
Meta retries, unknown numbers, disabled bots, two tenants, panics, bursts, status callbacks) is
covered offline by `internal/httpapi/webhook_e2e_test.go`. The one thing no test can cover is a real
second number end to end — see `docs/plans/PHASE1_LAUNCH.md` §5.

**DB-gated tests that matter for Phase 1** (skip without `DATABASE_URL`; CI runs them):
- quota / go-live gate — `internal/bot/quota_store_test.go` (grant, all_access, canceled, month
  rollover, pack idempotency, intents), `internal/bot/ai_budget_test.go`
- billing — `internal/httpapi/billing_quota_test.go` (cross-workspace + tampered verify refused,
  pack checkout→verify→webhook credited once, admin top-up), `embedded_signup_entitlement_test.go`
- assistant isolation — `internal/httpapi/assistant_test.go` `TestAssistantReadsOnlyOwnWorkspace`
- one-time data migrations — `internal/bot/phase1_data_migration_test.go`
  (`TestPhase1DataMigrationLive` = 0043, `TestPriceTermsMigrationLive` = 0044)

**Live checks (real Gemini, need a key — not in CI):**
```bash
GEMINI_API_KEY=… go test -run TestLiveGemini -v ./internal/bot/
GEMINI_API_KEY=… go test -run TestLiveMeera  -v ./internal/assistant/   # CRM Meera: language, tools, links
```

**UI audit (site + CRM):** drive the real pages with Playwright at **360 / 390 / 768 / 1440** px —
check first-paint visibility (no JS-dependent fades), no horizontal scroll, ≥44px tap targets, ≥12px
text outside mock-ups, plus canonical / sitemap / JSON-LD against the live domain. Last run
2026-11-21 (findings: PHASE1_LAUNCH §3.5).

Manual equivalent:

```bash
export PATH="/opt/homebrew/bin:$PATH"

# 1. Build + vet + test (backend) and build (both web apps)
go build ./... && go vet ./... && go test ./...
cd web  && npm run build && cd ..
cd site && npm run build && cd ..

# 2. Duplicate-route scan — PER ROUTER FILE (chi silently last-wins, no panic).
#    Scan each router file separately: the same path in DIFFERENT routers
#    (/api/bots vs /public/bots vs /api/admin/bots) is fine; two in the SAME file is the bug.
for f in internal/httpapi/admin.go internal/httpapi/platform_admin.go internal/httpapi/website.go; do
  echo "== $f =="; grep -oE 'r\.(Get|Post|Put|Delete)\("[^"]+"' "$f" | sort | uniq -d
done
#   → each file MUST show nothing. Any output = two handlers on one path = data bug.
#   (The boot+curl in step 3 is the definitive backstop — it tests the actual response.)

# 3. Boot the server and hit the real endpoints (local API is unauthenticated)
set -a; source .env; set +a
go build -o /tmp/ssvr ./cmd/server && (/tmp/ssvr > /tmp/srv.log 2>&1 &) ; sleep 5
curl -s localhost:8080/healthz                       # → ok
curl -s localhost:8080/api/plans | head -c 300       # → price book w/ monthly_paise
curl -s localhost:8080/api/products | head -c 200    # → product CATALOGUE (different!)
grep -iE "razorpay|panic|error|REJECTED" /tmp/srv.log
pkill -f /tmp/ssvr
```

Pass criteria: builds green · dup-route scan empty · `/healthz` ok · `/api/plans`
returns prices · boot log shows `razorpay platform keys validated`.

---

## 1. Environment / config (Render backend)

| Var | Required | Check |
|---|---|---|
| `DATABASE_URL` | yes | boot log `storage backend=postgres` |
| `SUPABASE_URL` | yes | boot log `authenticated via supabase jwks`; without it the server refuses to boot (`AUTH_DISABLED` must be unset) |
| `GEMINI_API_KEY` | yes | bot replies work |
| `ENCRYPTION_KEY` | yes | per-bot WhatsApp token connect works |
| `RAZORPAY_KEY_ID` | for go-live | boot log `razorpay platform keys validated` |
| `RAZORPAY_KEY_SECRET` | for go-live | same; **no quotes/spaces** (trimmed in code, but paste clean) |
| `CUSTOMER_SESSION_SECRET` | storefront accounts | logins survive deploy |

⚠️ **Razorpay keys rotate.** If you regenerate test/live keys in the Razorpay
dashboard, update Render **and** local `.env`, or checkout 401s. The boot log tells
you instantly. Quick external check of any key pair:
```bash
curl -s -u "KEY_ID:KEY_SECRET" -X POST https://api.razorpay.com/v1/orders \
  -H "Content-Type: application/json" -d '{"amount":100,"currency":"INR","receipt":"t"}'
#   → JSON order = valid · {"error":...Authentication failed} = wrong keys
```

Vercel (CRM `web/` + site/): `NEXT_PUBLIC_API_BASE`, `NEXT_PUBLIC_SUPABASE_URL`,
`NEXT_PUBLIC_SUPABASE_ANON_KEY` (bake at build → redeploy after change).

---

## 2. Route inventory (auth + expected). Test the ones a change touches.

### Authed user API (`/api/*`, Supabase JWT, workspace-scoped)
| Method · Path | Expect |
|---|---|
| GET `/api/workspace` | caller's workspace (auto-created) |
| GET `/api/plans` | **price book** (sku, name, monthly_paise, yearly_paise, status) — admin-managed |
| GET `/api/workspace/products` | caller's entitlements (sku, state, period, current_period_end) |
| POST `/api/workspace/products` `{skus}` | seed test entitlements (idempotent; never downgrades active) |
| POST `/api/billing/checkout` `{sku,period}` | `{ref,amount,currency,key_id,razorpay_order_id}` — amount from price book |
| POST `/api/billing/verify` `{sku,period,razorpay_*}` | signature-verified → entitlement `active` + period end + ledger |
| GET `/api/products` | **shared catalogue** items (NOT prices) — do not confuse with `/api/plans` |
| GET/POST/PUT/DELETE `/api/products[/{pid}]` | catalogue CRUD |
| GET `/api/stats` | dashboard totals |
| GET/POST `/api/bots`, GET/PUT/DELETE `/api/bots/{id}` | bot CRUD; **PUT with a real `phone_number_id` requires WhatsApp entitlement (402)** |
| POST `/api/bots/{id}/message` | in-app test chat (free, no entitlement) |
| GET `/api/website` · POST `/api/website/generate` · PUT `/api/website` | build/edit (free) |
| POST `/api/website/publish` | **requires Website entitlement (402)** |
| GET/PUT `/api/reputation/config` | read/save reputation (Reviews pillar); **PUT `enabled:true` requires Reviews entitlement (402)**. `/api/reputation/*` = Google reputation; `/public/site/{slug}/reviews` = storefront product star-ratings (distinct) |
| GET `/api/orders` · PUT `/api/orders/{id}/status` | orders inbox + status → WhatsApp |
| GET/PUT/DELETE `/api/payments` | per-merchant storefront Razorpay (DISTINCT from platform billing) |

### Admin API (`/api/admin/*`, platform admin only)
| Method · Path | Expect |
|---|---|
| GET `/api/admin/pricing` · PUT `/api/admin/pricing/{sku}` | read/edit price book → reflected in `/api/plans` |
| GET `/api/admin/workspaces/{wsID}/products` | a workspace's entitlements |
| PUT `/api/admin/workspaces/{wsID}/products/{sku}` `{state,...}` | grant/revoke (state `""`/`none` = remove) |
| GET `/api/admin/workspaces/{wsID}/billing` | payment ledger |
| POST `/api/admin/workspaces/{wsID}/reset` | wipe workspace CONTENT (bots/products/website/orders/customers/reviews/categories/payment) — KEEPS workspace + entitlements + billing_events; reloads registry; admin-only |
| GET `/api/admin/users` · GET `/api/admin/workspaces` | platform lists |

### Public API (`/public/*`, unauthenticated, rate-limited)
`/public/bots/{id}`, `/public/chat/{id}`, `/public/site/{slug}` (+ quote/order/pay/confirm/reviews),
`/public/review/{id}` (+ suggest/submit), `/public/site/{slug}/account/*`. Webhook `/webhook` (Meta).
- **POST `/public/billing/webhook`** — platform subscription billing (Razorpay `order.paid`).
  Signature-verified vs `RAZORPAY_WEBHOOK_SECRET`; idempotent; maps via order `notes`
  `{workspace_id,sku,period}`. No secret → `{"error":"billing webhook not configured"}`.
  Razorpay Dashboard → Webhooks: URL `<backend>/public/billing/webhook`, event `order.paid`.
- **POST `/public/site/{slug}/razorpay/webhook`** — per-merchant STOREFRONT payments (separate).

---

## 3. Critical flows (manual, end-to-end)

### A. Signup → entitlements
1. `smartseller.in` CTAs (Hero, Nav, **How-it-works**, Pricing, CtaBanner, Footer) → all land on `/signup` or `/login`. None go to a dead `#` or bounce.
2. `/signup?products=whatsapp` → WhatsApp pre-checked; pick products → create account.
3. First CRM load → those products appear as **Testing — free**; others **locked**.

### B. Test free (no payment)
- Sidebar shows ONLY owned pillars unlocked; locked pillars → click → `/billing`.
- WhatsApp Test Chat works; Website editor/preview works; Reviews demo works — **no paywall**.

### C. Paywall on go-live (must block without payment)
- Publish website / connect a real WhatsApp number / enable Reviews → **402 + paywall modal** when the product isn't active.
- After payment (D) the SAME action succeeds.

### D. Payment (the most critical — see §4)
- `/billing` shows **real admin prices** (matches `/admin/pricing`), monthly/yearly toggle changes them.
- "Go live" → branded summary modal → Razorpay → pay (test card `4111 1111 1111 1111`) → product flips **Live**, shows **"Active until <date> · billed monthly/yearly"**.
- Monthly → end = +30d; Yearly → end = +1y (check `current_period_end`).

### E. Admin consistency
- `/admin/pricing`: product names show (not blank), edit a price → Save → `/billing` reflects it.
- `/admin/users/{id}`: product matrix shows state; Grant → workspace gets active; Revoke → removed; **Payments** ledger shows the purchase (amount, period, date).

### F. WhatsApp overview status
- Plan badge: **Free trial** (test) / **Live · paid** (active) / **Renewal due** (past_due) — distinct from the Active/Disabled bot toggle and the "WhatsApp not connected" notice.

---

## 4. PAYMENT — deep checklist (never ship a regression here)

- [ ] `/api/plans` returns prices (NOT the catalogue, NOT `/api/products`).
- [ ] `/billing` prices == `/admin/pricing` == DB `product_pricing` (one source).
- [ ] Amount is computed **server-side** in `billingCheckout` from the price book — never from the client.
- [ ] Razorpay keys valid (boot log) — platform keys, separate from per-merchant storefront keys.
- [ ] `billingVerify` checks the **signature**; only then sets `active` + `current_period_end` + `billing_events`.
- [ ] Period correct: monthly = +30d, quarterly = +3 months, yearly = +1 year.
- [ ] Bot/Meera prices come from `{{price.<sku>.<field>}}` tokens (`internal/bot/price_tokens.go`) — never a hard-coded ₹ in a prompt/template.
- [ ] Idempotent: re-verify doesn't double-charge or corrupt state.
- [ ] A NON-grandfathered (new) workspace is **blocked** from go-live until paid (entitlement gate).
- [ ] Grandfather comp is **explicit** (admin grant), never an auto-backfill on boot.
- [ ] Ledger (`billing_events`) records every purchase; admin can see it.

---

## 5. Data-consistency invariants

- **Prices:** one source = `product_pricing` (admin-edited). `/api/plans`, `/billing`, Settings all read it. No hardcoded ₹ in display that implies a fixed price.
- **Entitlement = live access:** `active` or in-grace `past_due` → entitled; `test`/`canceled`/none → not. All-Access active ⇒ all pillars entitled.
- **JSON shape:** every Go struct sent to the CRM has snake_case `json:"..."` tags (the CRM reads snake_case). New struct → add tags AND curl the endpoint.
- **One handler per path:** dup-route scan (§0.2) empty.
- **Migrations:** the single source is `migrations/0001_init.sql` (embedded, run on boot); every statement is additive + idempotent. Live bot + a published storefront still work after a boot.

---

## 6. When it breaks — fast diagnosis

| Symptom | Likely cause | Check |
|---|---|---|
| `/billing` prices ₹0 / "—" | wrong endpoint / route collision / missing JSON tags | curl `/api/plans`; dup-route scan |
| Razorpay `401 Authentication failed` | wrong/rotated/whitespace platform keys | boot log; curl Razorpay with the keys (§1) |
| Go live without paying | grandfather auto-backfill or entitlement gate missing | check `EntitledTo`; no auto-grant in `migrations/0001_init.sql` |
| All pillars show for a 1-product user | sidebar not entitlement-aware | `GET /api/workspace/products`; Sidebar gating |
| Admin pricing blank name / "unknown product" | missing JSON tags on `products.Product` | curl `/api/admin/pricing` |
| Field shows email/password | browser autofill on a password form | `autoComplete="new-password"` + non-credential `name` |
