# PHASE1_LAUNCH.md — launch the WhatsApp bot to the first 100 businesses

**Status:** 🟢 ACTIVE — the current priority (founder, 2026-11-21). Supersedes the sequencing in
EXECUTION_PLAN.md for now. Written from the code as of branch `phase1-launch`.

## 1. Scope (founder-locked 2026-11-21)

**In Phase 1 — the WhatsApp bot only:**
- Signup → workspace → set up the bot (generate from a URL / "Improve with AI" / manual prompt +
  templates, draft → publish) → **one-click Connect WhatsApp (Embedded Signup)**.
- The bot answering customers 24/7: catalogue + product cards with exact prices, enquiry/lead capture
  with buying-intent, STOP → opt-out, media acks, per-conversation human take-over (pause).
- CRM: Conversations inbox (two-pane, staff reply incl. photos/PDFs), Leads, Orders created from
  leads, Products page (manual / CSV / scan a price list), Customers, Broadcasts (templates +
  campaigns, Smart Send, resume), order-update messages.
- Admin panel: users/workspaces, **grant go-live entitlements**, logs, dev-flow board.

**Not in Phase 1 (built, but delivered later once there are clients):** Website builder/storefront,
Rank on Google / Reviews, Instagram (App Review not submitted), Connector (WooCommerce/Shiprocket),
the Brain / Daily Brief, Ads. Keep them out of the customer path (§4.3).

**Target:** 100 businesses. **Infra:** Render (backend) + Vercel (CRM) + Supabase (Postgres/Auth),
**staying on the free plans for now** (founder 2026-11-21). After Phase 1 → AWS (compute) + RDS (Postgres).

**Go-live rule (founder 2026-11-21):** testing (Test chat) is free for everyone. **Real WhatsApp
messages flow only for a live workspace** — one that paid for the `whatsapp` plan through `/billing`
(Razorpay; code is ready, keys not yet set on Render) **or** was switched on free by an admin
(`/admin/users/<id>` → Grant, for friends & family / pilots). Each business pays **Meta directly** for
WhatsApp conversations (Tech Provider model).

**Price (founder 2026-11-21):** WhatsApp AI **₹999/month** (autopay) · **₹2,499 for 3 months** ·
**₹8,999 for a year** (3-month and yearly = one payment, no auto-renew). The price book stores each
plan's **total** (`monthly_paise`, `quarterly_paise`, `annual_paise`; `yearly_paise` is legacy/unused);
per-month price + savings are derived (`internal/products`, `web/lib/pricing.ts`, `site/lib/products.ts`).
Edit all three in `/admin/pricing` (validated). Bots never hard-code prices — they quote
`{{price.<sku>.<field>}}` tokens filled from the price book on every reply
(`internal/bot/price_tokens.go`, migration 0044).

**Meta fees:** Meta bills template messages (broadcasts, out-of-window order updates) to the
business's own WhatsApp account — the CRM shows an "Add payment in Meta →" note on the connect card
and the Broadcasts area. SmartSeller never holds that money (Tech Provider model; a points wallet only
makes sense if we become a Solution Partner with a credit line).

**AI cost guard:** every AI feature has a daily per-workspace budget (`ai_usage`; limits in
`internal/bot/ai_budget.go`), Test chat also has per-minute limits and input caps. The Brain / Daily
Brief only suggests WhatsApp actions (`internal/intel/launched.go`).

**Message allowance:** a live workspace includes **10,000 real WhatsApp messages per calendar month
(IST)**. Extra messages come in **packs of 1,000 for ₹100**, bought from the CRM popup or comped by an
admin; packs are valid for the month they're added. At the limit the bot **stops replying** until a
pack is added (details §4.2).

## 2. What was done on `phase1-launch` (2026-11-21) — all merged to `main` and live

Commits: `f613164` (launch gate, packs, AI cost guards, migrations 0042/0043) · `710da14` (3-plan
pricing + price tokens, 0044) · `00881d7` (Meera in the CRM v1) · `f055a96` (mobile UI fixes).

All verified: `go build` + `go vet` + full test suite under `-race` against a throwaway Postgres 16
(every DB-gated test runs, 0 skipped except live-Gemini), `web` production build, headers checked on
a running `next start`.

| # | Change | Why it blocked launch | Where |
|---|---|---|---|
| 1 | **Panic-safe background work** — every detached goroutine (inbound WhatsApp/IG messages, order notifications, broadcasts, courier updates, imports, activation, log writer) recovers + logs a panic | One bad message crashed the **whole process** (all tenants' bots down until Render restarted). Mutation-tested: without the fix the test process dies | `internal/safego`, `internal/httpapi/background.go` |
| 2 | **Bounded inbound concurrency** (`INBOUND_CONCURRENCY`, default 16) | A burst (e.g. replies after a broadcast) spawned unbounded LLM+DB work → pool exhaustion / LLM 429s | `background.go`, `internal/config` |
| 3 | **Graceful shutdown** — SIGTERM stops new requests, drains in-flight replies/notifications up to 25s | Every deploy killed replies and order updates mid-send | `cmd/server/main.go` |
| 4 | **LLM retry** — 3 attempts, jittered backoff, honours `Retry-After`, never outlives the 45s reply budget; 4xx not retried | A single transient Gemini 429/5xx gave the customer the fallback "sorry" reply | `internal/llm/retry.go` |
| 5 | **Periodic jobs survive panics** (log pruning, entitlement lapses run per-tick recovered, stop on shutdown) | One panic silently stopped lapse processing forever | `safego.Every` |
| 6 | **DB pool sized explicitly** (10 conns, 5-min idle release; override `?pool_max_conns=N`) | pgx default = max(4, NumCPU) → 4 on a small instance | `internal/bot/pool.go` |
| 7 | **Live messages linked to the customer profile** (G6) | Only the one-time backfill ever set `messages.customer_profile_id` → Customers view + counts silently decayed | `processor.go`, `postgres.go` |
| 8 | **Bot generation rate-limited** (8/hour/workspace) | Open signup + scrape + big LLM call = free cost amplification | `internal/httpapi/admin.go` |
| 9 | **CRM security headers** (frame lock, nosniff, referrer, HSTS, permissions); chat widget stays embeddable | CRM could be clickjacked; only storefronts had a CSP | `web/next.config.ts` |
| 10 | **CI** — build, vet, race tests against Postgres, dup-route scan, web + site builds on every push | `main` auto-deploys to production with no gate | `.github/workflows/ci.yml` |
| 11 | `render.yaml` lists every env var the code reads | Blueprint couldn't rebuild the environment (needed for AWS later too) | `render.yaml`, `.env.example` |
| 13 | **Runtime go-live gate** — every real WhatsApp send (bot replies, staff replies text/media, broadcasts, order updates) checks the plan + monthly allowance; a blocked inbound is still recorded and flagged "needs reply" with the reason; STOP opt-out still honoured; lookup errors fail open; kill switch `WHATSAPP_ENFORCE_PLAN=off` | Revoking or never paying didn't stop an already-connected bot; nothing metered messages | `internal/bot/quota*.go`, `processor.go`, `httpapi/quota.go`, `marketing.go`, `order_lifecycle.go` |
| 14 | **Message packs** — 10k/month included, ₹100 per 1,000 (Razorpay order → verify + `order.paid` webhook, credited once per order id); admin free top-up; CRM popup at the limit; admin usage card. Migration **0042** (`whatsapp_usage`, `message_packs`, `billing_intents`) | Founder pricing; the sales bot already quoted it | `quota.go`, `MessageLimitModal.tsx`, `admin/WhatsAppUsageCard.tsx` |
| 15 | **Payment verification uses the server's checkout record** (`billing_intents`), not the browser body | **Payment bypass:** verify trusted the posted `sku`/`period` — pay for the cheapest plan and claim All-Access, or redeem another workspace's payment. Mutation-tested | `billing.go` |
| 12 | **Embedded Signup requires the `whatsapp` entitlement** (checked before any Meta call); the connect card says "not active yet — email us" instead of launching the popup | **Paywall bypass:** the one-click connect saved the number directly (skipping saveBot's gate) → any new signup could go live free on the platform System-User token. Mutation-tested | `embedded_signup.go`, `EmbeddedSignup.tsx` |
| 16 | **AI cost guards** — daily per-workspace AI budget on every AI feature (`ai_usage`), Test chat per-minute + input caps; Brain advises WhatsApp only; Meta "add payment" note | Open signup = unbounded LLM spend; Brain suggested unlaunched pillars | `internal/bot/ai_budget.go`, `internal/intel/launched.go`, `MetaBillingNote.tsx` |
| 17 | **3-plan pricing** (₹999/mo · ₹2,499/3 mo · ₹8,999/yr, stored as totals) + **price tokens** in bot replies; admin edits all three with validation. Migration **0044** | Hard-coded prices in Meera's copy drifted from the price book | `internal/products`, `web/lib/pricing.ts`, `site/lib/products.ts`, `internal/bot/price_tokens.go` |
| 18 | **Meera in the CRM v1** — read-only assistant, replies in the user's language, 6 workspace-bound lookup tools, phone masking, rate/size limits, CRM knowledge in `kb.md` | 100 businesses × setup questions = support load | `internal/assistant`, `internal/httpapi/assistant.go` (`POST /api/assistant/chat`), `MeeraAssistant.tsx` |
| 19 | **Mobile UI fixes** — hero visible at first paint (no JS-dependent fade), login has no sideways scroll + "Create a free account" link, 44px tap targets, ≥12px text outside mock-ups, plan toggle, smaller auto-tucking site Meera bubble, signup defaults to coming-soon cards | First impression on phones (most Indian SMB owners) | `site/`, `web/app/login`, `web/app/signup` |

**New tests (Phase 1 path):** end-to-end webhook suite `internal/httpapi/webhook_e2e_test.go`
(handshake; signed inbound → real processor → reply to the right number; forged/unsigned rejected
before any LLM call; Meta-retry dedup = one reply + one LLM call; unknown number ignored; disabled bot
silent; two-tenant routing; survives a panic and answers the next message; 40-message burst under a
cap of 4 all answered; status callbacks never reply), `internal/safego` (recovery, cap, slot release
on panic, drain deadline, periodic loop), `internal/llm/retry_test.go` (retry/no-retry matrix,
Retry-After, deadline), `internal/bot/message_profile_link_test.go` (real Postgres, mutation-tested),
pool defaults, config, bot-generation rate limit; go-live gate + allowance (`internal/bot/quota_test.go`
— not live / limit / mid-turn stop / STOP / fail-open / web untouched / staff replies),
`quota_store_test.go` (real Postgres: grant, all_access, canceled, month rollover, pack idempotency,
intents), `httpapi/billing_quota_test.go` (cross-workspace + body-tampered verify refused, pack
checkout→verify→webhook credited once, admin top-up, broadcast pre-check), `broadcast_meter_test.go`
(stops mid-run, resume reaches the rest).

**How to run the full suite locally (exactly what CI does):**
```bash
docker run -d --name ss-testpg -e POSTGRES_PASSWORD=testpw -e POSTGRES_DB=sstest -p 127.0.0.1:55432:5432 postgres:16-alpine
DATABASE_URL="postgres://postgres:testpw@127.0.0.1:55432/sstest?sslmode=disable" go test -race -count=1 -p 1 ./...
```
Never point tests at Supabase — several DB tests create and delete rows.

## 3. Launch checklist (in order)

### 3.1 Code → production
- [x] Merged to `main` and live (2026-11-21). The Rank on Google work stays on its own unmerged
      `rank-on-google` branch, which owns 0040/0041. Migrations **0042–0044** applied on boot.
- [x] Already-connected bots are **grandfathered** by migration 0043 (free WhatsApp grant, no end
      date, logged as `phase1-grandfather` in billing events) so nothing goes silent on deploy —
      review them in `/admin` and revoke any that shouldn't be free. Canceled plans are left alone.
      The boot log line `CONNECTED BOTS WITHOUT A LIVE WHATSAPP PLAN WILL NOT REPLY` lists any bot
      still silent. Emergency escape: `WHATSAPP_ENFORCE_PLAN=off` on Render + restart.
- [x] 0043 also sets the Phase 1 price book and Meera's WhatsApp-only copy.
- [ ] Push → confirm the GitHub Actions `ci` workflow is green before Render/Vercel deploy.
- [ ] Watch the Render boot log: `inbound message concurrency limit=16`, `storage backend=postgres`,
      `management API authenticated via supabase jwks`, `whatsapp embedded signup enabled=true`,
      `whatsapp plan gate enforced=true`.

### 3.2 Infrastructure (Render + Supabase for Phase 1)
- [x] **Render + Supabase stay on the free plans for now** (founder 2026-11-21). Known trade-offs to
      revisit as businesses join: Render free sleeps after 15 min (the cron-job.org `/healthz` ping
      every 10 min keeps it warm; a deploy still causes a short cold window — Meta retries are deduped),
      and Supabase free has no point-in-time recovery — take a manual `pg_dump` before risky changes.
- [ ] `DATABASE_URL` uses the **session pooler** (IPv4, port 5432); optionally append `?pool_max_conns=10`.
- [ ] **Gemini: billing-enabled (paid tier) key.** The free tier's per-minute/per-day caps are far below
      100 businesses' traffic; on a 429 the bot now retries, but sustained limits still produce
      fallback replies. Rotate the key (CLAUDE.md long-standing TODO).
- [ ] Env on Render (see `render.yaml`): `WHATSAPP_VERIFY_TOKEN`, `WHATSAPP_APP_SECRET`,
      `WHATSAPP_GRAPH_TOKEN` (the permanent System-User token), `META_APP_ID`, `META_CONFIG_ID`,
      `ENCRYPTION_KEY`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `GEMINI_API_KEY`,
      `CUSTOMER_SESSION_SECRET`, `GOOGLE_PLACES_API_KEY` (have it).
- [ ] **Razorpay (to take payments):** `RAZORPAY_KEY_ID`, `RAZORPAY_KEY_SECRET`, `RAZORPAY_WEBHOOK_SECRET`,
      and in the Razorpay dashboard a webhook to `https://wabot-2v0w.onrender.com/public/billing/webhook`
      with `order.paid` + `subscription.*` events. Until set, `/billing` and the message-pack popup show
      "contact us" and you activate / top up from `/admin`.
- [ ] Vercel `web/`: `NEXT_PUBLIC_API_BASE`, `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_ANON_KEY`
      (bake at build → redeploy after any change).

### 3.3 Meta / WhatsApp
- [x] Tech Provider approved (2026-07-15); Embedded Signup live; permanent System-User token adopted.
- [ ] Confirm the Tech Provider **Access Verification** shows complete in the Meta dashboard (it had a
      2026-08-30 deadline; founder reports Tech Provider is ready — just confirm no restriction banner).
- [ ] **⭐ The one gate code can't test — onboard a real second number end to end (§5).** This proves
      the global System-User token can send for a *shared* WABA. Until it passes, do not onboard customers.
- [ ] New business numbers start at Meta's lowest messaging limit (business-initiated conversations
      per 24h) — set expectations for broadcasts in the first weeks; quality rating matters.

### 3.4 Product surface for Phase 1
- [ ] In `/admin/pricing` set every non-Phase-1 product (Website, Reviews/Rank on Google, Instagram,
      Marketing, All-Access) to **Coming soon** — founder: show them, don't hide them. Keep
      `whatsapp` Live. No code change: the price-book status already drives the marketing site
      pricing ("Coming soon" section), the signup cards (greyed, not selectable, labelled "Coming
      soon") and `/billing` (listed under Coming soon, not buyable). In the CRM sidebar they appear
      locked (🔒 → Subscriptions page) for workspaces that don't own them.
- [ ] Update Meera's prompt/templates (targeted DB update, never syncbots) so she presents those
      products as coming soon too.
- [x] Admin pricing hides nothing (founder): non-Phase-1 products are listed as Coming soon.
- [ ] Message pricing is now real (10k/month + ₹100 per 1,000, metered + enforced). Check Meera's and
      the marketing site's wording matches; the "₹1/template" line Meera quotes is **not** charged by
      us (Meta bills template conversations to the business directly) — reword or drop it.
- [ ] Titles/descriptions: founder to pick from [COPY_RECOMMENDATIONS.md](COPY_RECOMMENDATIONS.md)
      (PROPOSED — "AI sales assistant that increases sales", no WhatsApp wording), then apply.

### 3.5 SEO / UI audit (2026-11-21, Playwright at 360/390/768/1440)
- [ ] **Founder — Vercel:** set the apex `smartseller.in` as the **primary** domain. Today
      `smartseller.in` 308-redirects to `www`, while canonical + sitemap say `smartseller.in`.
- [ ] JSON-LD price is stale (₹399–₹1,999) — derive it from the price book (₹999 / ₹2,499 / ₹8,999).
- [ ] Footer About / Blog / Careers link to `#` — build the pages or remove the links.
- [ ] Sitemap lists only 4 URLs — add every public page.
- [ ] Help center lives on the app subdomain (robots disallow + login) — not indexable; decide
      whether a public copy belongs on `smartseller.in`.
- [x] Mobile fixes shipped (§2 #19).

## 4. Operating Phase 1

### 4.1 Onboarding a business (concierge, ~15 min)
1. Business signs up at `app.smartseller.in/signup` (pick WhatsApp).
2. They set up the bot (generate from their website/Instagram link or describe the business → review
   → Publish) and add products (Products page: manual, CSV, or scan a price list photo/PDF).
3. They test in **Test chat** (free, no entitlement).
4. **Go live:** the business pays for WhatsApp on `/billing` (once Razorpay keys are set), **or** an
   admin grants it free: `/admin/users/<user>` → Products & access → WhatsApp → Grant (writes
   `workspace_products` with no end date; logged as an adjustment).
5. They click **Connect WhatsApp** (Embedded Signup popup: business → number → OTP → PIN).
6. Send a test message from a different phone; confirm the reply and that it shows in Conversations.

### 4.2 How go-live and the message allowance work
**Live** = an `active` or in-grace `past_due` row for `whatsapp` (or `all_access`) in
`workspace_products`. Paid plans get a period end and lapse to past_due → canceled through
`ProcessLapses`; an **admin grant has no end date, so it never lapses** — revoke it to switch off.

**Two layers of enforcement:**
1. *Setup actions* return 402 (→ paywall popup → `/billing`) when not live: connecting a number
   (Embedded Signup or manual), sending/resuming broadcasts.
2. *Every real send* checks live + allowance (`Processor.CheckWhatsAppSend`): bot auto-replies, staff
   replies (text/photo/PDF), broadcasts (pre-checked for the whole audience, then per message; a run
   that runs out stops as **partial** so Resume reaches only the rest), order-update messages.
   Not live or out of messages → no real message, no AI cost; the customer's message still lands in
   Conversations flagged **needs reply** with the reason ("Not answered — WhatsApp isn't live…" /
   "…messages are used up…"). STOP opt-out is always recorded. Test chat is never gated.

**Counting:** each successful real send adds 1 to `whatsapp_usage` (workspace × IST month). Limit =
10,000 + packs added this month. Staff replies hitting the limit get a 402 `message_limit`, which opens
the **message-pack popup** in the CRM; the popup also opens by itself (on load / focus / every 5 min)
once the limit is reached, until dismissed for that session.

**Packs:** popup → choose 1/5/10 packs → Razorpay order (amount set by the server) → verify (signature +
the server's checkout record in `billing_intents`) → credited; the `order.paid` webhook credits too if
the tab closed — the Razorpay order id is the idempotency key, so it's never double-credited.
**Admin top-up (free):** `/admin/users/<user>` → WhatsApp messages → +1,000 / +5,000 / custom.

**Safety valves:** a usage lookup error fails **open** (a DB blip never silences a paying bot);
`WHATSAPP_ENFORCE_PLAN=off` disables enforcement entirely (usage still counted); the boot log lists
connected bots that will stay silent.

### 4.3 Keep later pillars out of the way
The Coming-soon price-book status (3.4) shows them everywhere but makes them unselectable at signup and unbuyable. The CRM nav is entitlement-aware:
a workspace that only owns `whatsapp` sees the WhatsApp surfaces; other pillars show as locked.

### 4.4 Capacity notes (100 businesses)
- Inbound is processed 16 at a time (tunable); each reply ≈ one flash LLM call (+ at most one
  recovery call), and the template fast-path costs 0 tokens.
- DB: 10 pooled connections serve inbound + CRM; Supabase session pooler default allows ~15 per user.
- Rate limits are **in-process** — correct on one instance. Before running >1 backend instance (AWS),
  move limits + campaign leases to the DB/Redis (see §6).

### 4.5 Monitoring
- cron-job.org `/healthz` every 10 min (emails on failure).
- Admin → Logs (requests, outbound calls, AI calls with tokens/cost; 30-day retention).
- Search Render logs for `background task panicked` (now logged with a stack instead of crashing),
  `send failed`, `gemini error`, `no bot for phone_number_id`.

## 5. Live gate runbook — second real number (do once before onboarding customers)
1. Use a test account (never `smartseller.service@gmail.com`, the reviewer/Meera account). Create a
   workspace, set up a bot, admin-grant `whatsapp`.
2. Connect a **real number not on the consumer WhatsApp app** via Connect WhatsApp.
3. Confirm in the DB/admin: the bot row has `phone_number_id` + `waba_id`; no per-bot token is stored
   (sends use the global System-User token).
4. From a different phone, message the number: expect a reply within seconds; the thread appears in
   Conversations with the customer's name; `messages.customer_profile_id` is set.
5. Staff reply from the panel (text + a photo): delivered, ✓✓ ticks update, bot auto-pauses the thread.
6. Text `STOP`: opt-out confirmation once; contact shows opted-out.
7. Create + submit a utility template, wait for approval, send a 2-recipient broadcast; check counts.
8. Redeploy the backend while a conversation is active: no lost reply (graceful drain).
Record the result on the dev-flow board (`wa-permanent-token` qa ticket `b290ac76`).

## 6. Before moving to AWS + RDS (Phase 2 infra)
- The schema migrates cleanly from empty on stock Postgres 16 (verified) — RDS-ready.
- Supabase-specific dependencies to replace or keep: **Auth** (JWT via JWKS — keep Supabase Auth or
  migrate users), **Storage** (`SUPABASE_STORAGE_BUCKET` uploads → S3).
- Multi-instance readiness: in-process rate limiters, the boot-time `ReconcileStuckCampaigns`
  (assumes one instance), and the in-memory activation cache must become DB/Redis-backed with leases.
- Durable inbound queue (River on Postgres or SQS) so a crash mid-reply retries instead of dropping —
  graceful shutdown covers deploys, not crashes/OOM.

## 7. Known open items (not Phase 1 blockers unless noted)
- **Live API latency:** CRM API responses take **6–12 s per request** (Render free + Supabase free,
  measured 2026-11-21). Performance follow-up — profile query count/round-trips per page before
  deciding on a paid plan.
- Message metering (C1) — ✅ done on this branch (§4.2). Not built yet: usage alerts before the limit
  (e.g. an 80% banner/email), and rolling unused packs into next month (packs expire at month end).
- The usage counter is checked then incremented (not reserved), so concurrent replies can overshoot
  the limit by a few messages — acceptable; a broadcast is checked per message.
- Staff-sent media is stored at permanent public URLs (E6 fast-follow: signed URLs).
- Inbound voice/photo understanding (D1) — today they get an ack + "needs reply".
- `generateBot` errors return upstream error text (H1 friendly errors).
- 28 pre-existing Go files are not `gofmt`-clean (CI doesn't enforce formatting yet).
- Duplicate migration number `0006` (two files, both applied by name; harmless, don't renumber live).
