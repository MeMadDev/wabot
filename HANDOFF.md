# HANDOFF — continue here

Read [CLAUDE.md](CLAUDE.md) first (full architecture). This file is the live "what's
done / what's next" so a new session needs no re-explanation.

## Where everything runs
- Backend → **Render** `https://wabot-2v0w.onrender.com` (auto-deploys on push to `main`,
  GitHub `MeMadDev/wabot`). Webhook = `<url>/webhook`.
- Frontend → **Vercel** `https://wabot-sooty.vercel.app` (auto-deploys on push; root dir `web/`).
- DB → **Supabase** Postgres (session-pooler in `DATABASE_URL`). Auth via Supabase (JWKS/ES256).
- WhatsApp test number `+1 555-168-9777` (phone_number_id `909170012289535`), Meta app in Live mode.
- Local dev: `export PATH="/opt/homebrew/bin:$PATH"`, `set -a; source .env; set +a`, then
  `go run ./cmd/server` (:8080) and `cd web && npm run dev` (:3000). Tests: `go test ./...`.
  Live tests: `DATABASE_URL=… GEMINI_API_KEY=… go test -run 'TestPostgres|TestLiveGemini' ./internal/bot/ -v`.

## ✅ DONE (deployed & verified)
- Webhook (verify + signature + async), WhatsApp text + interactive taps + AI flow.
- Gemini two-layer generate→validate→self-correct (temp 0.4, thinking off).
- AI-judged templates + **products** as catalogue source (server-substituted exact data).
- AI **bot generation from a URL** (scrape → structured prompt + templates + products), any
  business type; always synthesizes a greeting.
- Inbound dedup; delivery/read ✓✓ status.
- **Dashboard Phase 1** — events (orders/enquiries), `/orders` page, stats, staff reply.
- **Dashboard Phase 2** — products table + `/products` CRUD + runtime catalogue/cards + gen auto-fill.
- **Dashboard Phase 3** — token usage: providers return tokens → `bot_usage` → "Tokens" stat.
- **Dashboard Phase 4** — tabbed bot workspace at `/bots/[id]`: `layout.tsx` (client) renders a
  bot-name header + tab bar (Overview | Conversations | Orders | Products | Settings); editor moved
  to `settings/page.tsx`; new Overview `page.tsx` (stat cards + summary + Enable/Delete); per-page
  back-headers trimmed; dashboard cards link to the workspace; `BotModal` removed (superseded).
- **User guide** — `GUIDE.md` (repo) + in-app `/help` page, linked from the console nav.
- **Phase 0** — product **descriptions** now fed to the LLM (`productInstructions`) so it
  recommends the best-fit item, not just name/price.
- **Phase A — decouple WhatsApp + in-app test chat** (done): `phone_number_id` nullable + partial unique index (migration `0002`, mirrored in
  `schemaSQL`); `buildRegistry` skips number-less bots (indexed by ID via `Registry.ByID`), so a
  draft bot can't break the live bot's routing; channel-agnostic `Processor.Reply()` core +
  `TestReply()`; authed `POST /api/bots/{id}/message`; `/bots/[id]/test` chat tab; setup wizard's
  number is optional and create lands in the test chat. Regression-tested.
- **Token optimization + cost** — history window 20→12, catalogue capped at 60 in the prompt;
  per-bot **Tokens + estimated Cost** on Overview (`bot_usage.calls`, `CostPerMillionTokens`,
  `LLM_COST_PER_MTOK`). Test-chat tokens are excluded from a bot's cost. See [TOKENS.md](TOKENS.md).
- **Process docs** — [TEAM.md](TEAM.md) (roles + SOP + definition-of-done) and a senior-engineer
  review gate are now part of the workflow.

- **Phase B — Connect WhatsApp** (done): per-bot **encrypted** `access_token` (AES-256-GCM, key
  from `ENCRYPTION_KEY`) — write-only over the API, never returned (UI shows `whatsapp_connected`);
  per-bot `whatsapp.Client` via `SendAs` with **global-token fallback**; "Connect WhatsApp"
  Settings card (number + token). Migration `0003`. ⚠️ **Set `ENCRYPTION_KEY` (32-byte hex/base64)
  in Render** or connecting a per-bot token errors (global token still works). Passed senior review.
- **Phase C — inbox quality** (done): failure reason on ⚠ (Meta `errors[]` → `messages.error_reason`,
  migration `0004`, hover tooltip + inline note); template **description** field in the editor; staff
  **quick replies** + **product** chips in the chat panel behind an insert-menu button; conversation
  thread fixed height + auto-scroll to latest. Documents media type **deferred**.
- **Product image reliability** (done): the LLM no longer emits raw/hallucinated image URLs
  (`FormatInstructions` offers `product`/`catalogue`, `dropRawImages` guard); the server uploads the
  catalogue image to WhatsApp **by media-id** (`UploadMediaFromURL`, browser UA, `Accept: jpeg/png`
  so content-negotiating CDNs return JPEG), with a text-card fallback. Test chat renders any https
  image. Verified end-to-end in prod.
- **Phase D — dashboard totals** (done): `GET /api/stats` (`AggregateStats`) → bots/active,
  conversations, products, orders/enquiries, needs-reply, tokens + ₹ cost (the endpoint also
  returns recent conversations, currently unused by the UI); dashboard shows a totals row.

- **Phase E — public link + widget** (done, security-reviewed): per-bot `public_enabled` (default
  OFF) → `/public` router (own CORS): `GET /public/bots/{id}` (name only) + `POST /public/chat/{id}`.
  Guardrails: per-IP + per-bot rate limits, atomic reserve-then-act daily cap (`public_usage`,
  `PublicDailyMessageCap=500`), input cap, notify filtered from public replies. Web channel
  (`messages.channel`, `web:<uuid>`); public `/chat/[botId]` page (no chrome); Settings
  "Share & embed". Migration `0005`. ⚠️ Rotate the Gemini key before heavy public traffic.

- **Marketing website** (`site/`) — done & pushed. Full OnlineDukan landing page (Next.js 16,
  Tailwind v4, port 3001). Sections: Nav (scroll-aware, mobile drawer), Hero (dark bg + WhatsApp
  phone mockup), Problem (3 pain cards + advantage callout on "no website"), Features (4 pillars:
  Website Builder with SEO inside, WhatsApp AI, Instagram, Digital Marketing), How It Works
  (3 stages × 3 steps: website → WhatsApp → Instagram), Pricing (₹999/₹2,499/₹4,999),
  CTA Banner ("every channel" messaging), Footer. Deploy: new Vercel project, root dir = `site/`.

## 🔜 REMAINING (do next, in order)

### Phase F — Self-serve signup + full CRM panel (NEXT — highest priority)

This is the unlock that turns the platform into a real SaaS product. Must ship as one atomic
release: signup + per-owner scoping + the CRM panel. Never ship signup without scoping.

**What gets built:**

#### 1. Auth — self-serve signup
- Email + password signup via Supabase Auth (OTP email confirmation)
- On signup: create a `tenant` row + scope all existing and future bot/message/product/event rows
  to that `owner_id` (Supabase user UUID)
- Backend enforces owner scoping on every `/api/*` route (JWT sub = owner_id)
- "Start Free Trial" + "Login" on the marketing site (`site/`) link to this

#### 2. CRM Admin Panel — left sidebar layout (replaces current `web/` dashboard)

New layout: persistent **left sidebar** + content area. The sidebar has these top-level sections:

| Sidebar item | Panel content |
|---|---|
| **Dashboard** | Aggregate stats across all channels (conversations, orders, revenue, tokens/cost) |
| **Website** | Template picker, products CRUD, SEO settings, analytics |
| **WhatsApp** | Sub-tabs: Conversations · AI Prompt · Templates · Active Users · Orders & Enquiries |
| **Instagram** | Sub-tabs: Connect account · DM auto-replies · Comment funnels (greyed until built) |
| **Marketing** | Locked placeholder — premium add-on (shows upgrade CTA) |
| **Settings** | Account info, billing, WhatsApp connection, bot enable/disable |

The **WhatsApp workspace** maps directly to existing pages — rename/reorganise, don't rebuild the
underlying logic. The Conversations, Orders, Products, Settings tabs already exist in `web/app/bots/[id]/`;
lift them into the new sidebar structure.

**Sequencing:**
1. Schema migration: add `owner_id UUID` (nullable) to `bots`, `messages`, `events`, `products`,
   `bot_usage`, `public_usage`. Partial unique index; existing rows get NULL (admin-owned).
2. Signup API + backend scoping middleware.
3. New `web/` layout with sidebar.
4. Wire "Start Free Trial" + "Login" on `site/` to the new signup/login URLs.

### After Phase F
- **Documents media type** + native Shadow-DOM widget — on demand.
- **Billing** (Razorpay) — subscription tiers (₹999/₹2,499/₹4,999).
- **Website builder** — no-code storefront, pre-built templates, subdomain.
- **Instagram automation** — Meta Graph API, DM auto-replies, comment funnels.
- **Rotate the Gemini key** before heavy public traffic.

## 📌 Conventions / gotchas (also in CLAUDE.md)
- Bot config lives in **Postgres**; editing `bots/<id>/` files needs `go run ./cmd/syncbots`
  + a Render redeploy to take effect. Running bot reads config from DB.
- `NEXT_PUBLIC_*` env bake at build → redeploy Vercel after changing.
- One WhatsApp number = one bot. Live bindings: `indian-blocks-print` → test number (ACTIVE);
  `looks-salon`/`barber`/`demo` → placeholder/parked.
- New message types are server-substituted before send: `template`, `catalogue`, `product`;
  `notify` is filtered out (flags an event). Add validation in `outbound.Validate` + parse
  in `outbound/schema.go` for any new type.
- Outbound store is per-message with wamid; status webhook updates it (no downgrade).

## Pending product asks (backlog)
- Custom domain (`api.` → Render, `app.` → Vercel; then set Meta webhook once).
- Rotate the Gemini key (it was committed in `.env.example` history earlier).
- Optional: refresh `looks-salon`'s prompt (generated before the structured-prompt + kind fixes).
- Later: River queue, multi-tenancy (`tenant_id` on `bots`), per-conversation agent-mode (pause bot).
