# CLAUDE.md — project reference for AI agents

Read this first. It orients you fast so you don't re-derive the project from scratch.
**Positioning/vision is owned by [MANIFESTO.md](MANIFESTO.md); the reframe gap map + sequencing by
[MANIFESTO_ALIGNMENT.md](MANIFESTO_ALIGNMENT.md) — read those for *what we're becoming*.**
**If you're a new session continuing the work, read [HANDOFF.md](HANDOFF.md)** for exactly
what's done and what's next. For design rationale see [DESIGN.md](docs/reference/DESIGN.md); for setup &
deploy procedures see [RUNBOOK.md](docs/reference/RUNBOOK.md); the end-user guide is the in-app Documentation Center at **app.smartseller.in/help** (source: `web/lib/help/`; [GUIDE.md](docs/reference/GUIDE.md) is now a pointer).
For the product spec & phased plan see [PRD.md](docs/reference/PRD.md); for how we build (roles + SOP) see
[TEAM.md](docs/reference/TEAM.md); for LLM token/cost strategy see [TOKENS.md](docs/reference/TOKENS.md).
**Dev is now run by a sub-agent team (`.claude/agents/`) via the admin `/admin/dev-flow` ticket board +
`cmd/ticket` CLI — see HANDOFF "Session status — 2026-07-01".**

> ## ⭐ Current state — 2026-11-21 (read this first)
> **Phase 1 = launch the WhatsApp bot ONLY, to the first 100 businesses, on Render + Supabase**
> (AWS + RDS afterwards). Every other pillar is built but delivered later. Plan + checklist:
> **[docs/plans/PHASE1_LAUNCH.md](docs/plans/PHASE1_LAUNCH.md)**. Facts that changed since the
> sections below were written:
> - **Meta App Review APPROVED (2026-07-15) as a WhatsApp Tech Provider.** The nav/route "Meta-review
>   freeze" mentioned throughout older docs is **over**. Sends use one permanent admin System-User
>   token (`WHATSAPP_GRAPH_TOKEN`); Embedded Signup tokens are only used for the onboarding handshake.
> - **Go-live rule:** Test chat is free; **real WhatsApp messages flow only for a live workspace** — paid
>   on `/billing` (platform Razorpay; keys set on Render + tested live 2026-12-06) or admin-granted free
>   (`/admin/users/<id>` → Grant, no end date). Enforced on every real send (`Processor.CheckWhatsAppSend`,
>   `internal/bot/quota.go`); kill switch `WHATSAPP_ENFORCE_PLAN=off`. **10,000 messages/month included;
>   packs of 1,000 = ₹100** (CRM popup / admin top-up); at the limit the bot stops replying. Each
>   business pays Meta directly for conversations. Details: PHASE1_LAUNCH §4.2.
> - **Instagram App Review not submitted.** Rank on Google, Website, Connector, Brain: not in Phase 1.
> - **Phase 1 pricing:** WhatsApp AI **₹999/month** (autopay) · **₹2,499 / 3 months** · **₹8,999 / year**
>   (one-time). The price book stores each plan's TOTAL (`monthly_paise`, `quarterly_paise`,
>   `annual_paise`; `yearly_paise` is legacy/unused); per-month + savings are derived (`products.Product`,
>   `web/lib/pricing.ts`, `site/lib/products.ts`). Bots quote prices via `{{price.<sku>.<field>}}` tokens
>   filled from the price book on every reply (`internal/bot/price_tokens.go`) — so an `/admin/pricing`
>   edit reaches the CRM, website and Meera within a minute. Other products **Coming soon** (never hidden).
> - **Meera in the CRM** (`internal/assistant`, `POST /api/assistant/chat`, `MeeraAssistant.tsx`): read-only
>   helper, replies in the user's language, 6 workspace-bound lookup tools, CRM knowledge in
>   `internal/assistant/kb.md` (keep it in sync with the product), links limited to CRM pages.
>   Meta bills template fees to the business's own WhatsApp account (`MetaBillingNote`). The Brain /
>   Daily Brief advises on WhatsApp only (`intel.LaunchedPillars`). AI calls have a daily per-workspace
>   budget (`ai_usage`, `bot.AIDailyLimit`).
> - Latest migration **0059** (`0045_teach_your_bot.sql` … `0049_review_degating.sql`; pet-shop vertical Slice 1: `0050_workspace_vertical`, `0051_subjects`, `0053_scheduled_messages`, `0054_contact_consents`, `0056_workspace_send_windows`; Slice 2: `0057_order_idempotency_key`, `0058_template_meta_facts`, `0059_order_receipt_skip` — **0052 (product_reorder) and 0055 (care_items) are reserved** for later pet slices). 0043/0044 are one-time data migrations
>   (grandfathered live bots, price book, Meera's copy) — **never edit them**. `rank-on-google` (unmerged,
>   not Phase 1) owns 0040/0041 — next free number is **0060** (rank-on-google's 0041 rating check duplicates 0049 — drop it when merging).
> - **Teach your bot** (`internal/knowledge`, `/bots/{id}/teach`, `/api/bots/{id}/knowledge*`): the bot never
>   guesses a business detail — it emits notify kind `unanswered`, says it'll check with the team, and the
>   question is captured (deduped per bot) + the chat flagged. Owner facts (`bot_knowledge`) are injected
>   into every reply prompt as BUSINESS FACTS (applied live, no draft step). Industry checklists are data
>   in `internal/knowledge/checklist.go`. Products have an optional `unit` ("per night").
>   Render + Supabase stay on **free plans** for now. Last push to `main`: 2026-12-06.
> - **Reply quality (2026-12-06):** WhatsApp limits count characters (Hindi works) + `outbound.Repair`/`Clip`
>   (unique, grapheme-safe titles); `internal/bot/reply_rules.go` on every reply (no refund/confirmation
>   promises unless the bot's instructions allow; exact policies; prices first; relative dates; language
>   mirroring) — skipped for `bots.self_serve` (Meera). Notify kind **complaint** (red badge on Leads, never
>   a hot lead, Meera `complaints` tool). Unified inbox metrics (`internal/bot/metrics.go`). Meera uses the
>   fast model (~2.5 s), mirrors the question's language, renders markdown. Live hotel eval:
>   `GEMINI_API_KEY=… go test -run TestLiveHotelEval ./internal/bot/ -v`. Marketing pricing = WhatsApp AI
>   only, three term cards (`site/components/Pricing.tsx`). CRM **Subscriptions** (`/billing`) leads with
>   "My subscription" (`GET /api/billing/overview`: plan, dates, usage + daily bars, packs, payments).
>   **Connections is locked** for Phase 1 (`web/app/connector/layout.tsx` coming-soon; Sidebar `locked`).
>   Bot Overview has no Disable/Delete (Enable shows only for an already-disabled bot).
> - **AI reliability (2026-11-22):** provider errors are typed (`llm.ErrProviderUnavailable`; billing = only
>   "prepayment/credits depleted"/`insufficient_quota`, normal 429s still retry); a per-provider circuit
>   breaker fails fast for 30 s on hard errors; fallback replies flag the chat for staff; Test chat returns
>   503 `ai_unavailable`; admin `GET /api/admin/ai-health` + red banner (customer-reply model only).
> - Background work is panic-safe + drained on shutdown (`internal/safego`); CI in `.github/workflows/ci.yml`.
> - **UI/SEO audit 2026-11-21** (mobile fixes shipped; open: Vercel apex-primary domain, stale JSON-LD
>   price, `#` footer links, 4-URL sitemap, 6–12 s API latency) → PHASE1_LAUNCH §3.5/§7. Proposed
>   titles/descriptions await the founder: [COPY_RECOMMENDATIONS.md](docs/plans/COPY_RECOMMENDATIONS.md).

## Development workflow — MANDATORY

**Every change goes through the dev-flow ticket board and the sub-agent team. The main session
ORCHESTRATES — it does not code features inline.** When any development lands (a feature, fix, or
customer-visible change), run it through this flow:

1. **Open a development + tickets** (write path = `cmd/ticket` CLI; the HTTP board is read-only):
   ```bash
   set -a; source .env; set +a                                   # DATABASE_URL → PROD board
   go run ./cmd/ticket dev new --slug <slug> --title <title>     # prints dev id + /admin/dev-flow URL
   go run ./cmd/ticket new --dev <slug> --from <agent> --to <agent> \
     --stage scope|build|review --title <title> --detail <text>  # prints ticket id
   ```
2. **Run the agents in the flow** (spawn via the Agent tool): **scope** (`pm-tech-lead` +
   `product-designer`, parallel, read-only) → **build** (`frontend-engineer` / `backend-engineer` /
   `db-architect`) → **review** (`code-reviewer` + `qa-blackbox`, parallel; add `security-auditor`
   when auth/secrets/payments/PII/new public routes are touched). Skip agents with no surface
   (e.g. backend/db/security for a frontend-only change) — orchestrator's call; say who you skipped and why.
3. **Record + move:** capture each agent's outcome as a ticket `comment --from <agent>`; advance status
   with `move --id <t> --status open|in_progress|in_review|done|blocked`.
4. **The main session does the final commit + push** itself — stage explicit paths (shared-tree
   discipline), never a co-author footer.

Valid **ticket** agents (`internal/devflow` roster): `pm-tech-lead`, `product-designer`, `db-architect`,
`backend-engineer`, `frontend-engineer`, `security-auditor`, `qa-blackbox`. `code-reviewer` runs as a
review **agent** (Agent tool) but is **not** a ticket `--from/--to`. Stages: scope | build | review.
Statuses: open | in_progress | in_review | done | blocked. `ticket list --dev <slug>` to inspect;
`comment` / `move` / `reassign` to update. (Trivial one-line doc/config edits the user asks for directly
don't need a ticket — this flow is for actual development.)

## What this is

**SmartSeller — the Business Growth OS** (positioning per [MANIFESTO.md](MANIFESTO.md), 2026-06-26).
Tagline: *Grow your business. We'll handle the rest.* One platform that runs a business's growth end to
end for Indian SMBs (salons, boutiques, clinics, home chefs) — **SmartSeller handles the work; the
owner stays in control** (AI is the quiet engine, never the pitch). Promise: *More customers. Less
work. Smarter decisions.* Customer-facing, the old "5 pillars" are reframed as **what SmartSeller does
for you** (Sales · Customer care · Marketing · Operations · Insights) across the **Growth Lifecycle**
(Discover → Engage → Convert → Deliver → Grow). **The engine below is unchanged — only the framing.**

The **pillars** (the engineering surface behind what SmartSeller does):
1. **Website Builder** — ✅ **BUILT & LIVE**: AI-generated no-code storefront, e-commerce (cart →
   checkout → sandbox payments → orders), per-store subdomain, SEO + branded share cards
2. **WhatsApp AI** — ✅ **BUILT & LIVE — the Phase 1 launch product**: AI bot (catalogue, leads,
   orders, bookings, price lists, 24/7), inbox with human take-over, broadcasts, order-update
   messages. **One-click Embedded Signup** (`internal/whatsapp/onboarding.go` + `EmbeddedSignup.tsx`);
   **Meta App Review APPROVED 2026-07-15 (Tech Provider)**.
3. **Reviews** — ✅ **BUILT** (5th pillar, 2026-06-18): Google reputation collection via QR. Customer
   scans → branded landing page → taps stars → 4–5★ routed to Google (AI-drafted text) · 1–3★ to
   private CRM feedback. Pluggable `reputation.Connector` (manual Place-ID/link now, OAuth later);
   admin can customise per client; approved reviews optionally shown on the storefront.
4. **Instagram Automation** — ✅ **BUILT** (v1; gated on Instagram App Review + Render env): Connect
   Instagram + AI DM auto-reply + comment-to-DM funnels, plugged into the unified customer spine as a
   new channel (`internal/instagram`, migration 0015). See HANDOFF "Session status — 2026-07-01".
5. **Digital Marketing** — 🔒 upcoming / premium (Google/Meta Ads, WhatsApp broadcasts)

**Live on `smartseller.in`** (rebranded from "OnlineDukan", migrated 2026-06-12). Built & deployed:
the WhatsApp AI engine, the CRM, **self-serve signup + workspace isolation**, the **shared product
catalogue**, the **AI Website Builder with a full e-commerce storefront** (cart, checkout, sandbox
payments behind a pluggable `payment.Provider`, orders → CRM → WhatsApp status updates), **SEO**
(metadata, JSON-LD, robots/sitemap, an SEO editor) and **per-store OG share cards**, the **Reviews
pillar** (Google reputation collection via QR — `internal/reputation`, migration 0023). Since then (Jul–Aug 2026): Brain v2, Website v4 + AI v2,
landing mode, the WhatsApp go-live batch, broadcasts/Smart Send, order lifecycle messages, Connector
(WooCommerce + Shiprocket) and Rank on Google (unmerged branch). **Now: Phase 1 — WhatsApp-only launch.**

## Stack & decisions (locked)

| Area | Choice | Notes |
|---|---|---|
| Backend | Go (`chi`) | webhook receiver + processor + management API |
| LLM | **Gemini** (`gemini-2.5-flash`, free tier) default; OpenAI swappable | behind `llm.Provider`; `LLM_PROVIDER` env; temperature 0.4 (anti-hallucination) |
| Outbound | strict typed messages: text/image/buttons/list + `template` indirection | validated vs WhatsApp limits before send |
| Generation | **Generator → Validator → self-correct** loop | LLM returns JSON; code validates; retries on failure |
| Template selection | **AI-judged**: templates have a `description`, AI emits `{"type":"template","name":...}`, server substitutes EXACT content | no regex/priority needed; prices never hallucinated |
| Bot generation | **scrape a URL → AI drafts a full BotConfig + products** (`internal/scrape` + `bot.GenerateBotConfig` meta-prompt, structured "IBP" prompt skeleton, business-type playbook) | `POST /api/bots/generate`; wizard "Generate with AI from a link" |
| Products | **workspace-owned shared catalogue** (Phase F.5) — one product list powers WhatsApp + Website + Instagram; AI emits `{"type":"catalogue"}` / `{"type":"product","name":...}` → server substitutes exact list/cards (no hallucinated prices) | top-level CRUD `/api/products` (workspace-scoped) is the SINGLE write path (products-singleton); the old `/api/bots/{id}/products` aliases were retired and generation no longer writes the catalogue — found products are offered via an import-preview job; processor reads via `Processor.loadCatalogue` by `workspace_id` |
| Staff inbox | AI emits `{"type":"notify","kind":"order"|"enquiry"}` (hidden) → `events` table; conversation flagged + Orders/Enquiries list; staff reply from panel | delivery/read ✓✓ status per outbound message |
| Analytics | per-bot stats: conversations, orders, enquiries, needs-reply, tokens(0 till Phase 3) | `GET /api/bots/{id}/stats` |
| Frontend | Next.js 16 (App Router, Tailwind v4) in `web/` | **dark CRM sidebar shell** (orange + `#080E1C` palette); responsive sidebar/mobile drawer; left-nav: Dashboard · **Products** · **Orders** · **Reviews** (Overview/Feedback/Connect Google) · **Website** (Overview/Editor, live) · WhatsApp · Instagram (locked) · Marketing (locked) · Settings · Help; Supabase-Auth. Storefronts served from `<slug>.smartseller.in` via `web/middleware.ts` |
| Storage | pluggable `bot.Store`: **Postgres** (Supabase) when `DATABASE_URL` set, else **file** | `Registry` built from the store; `messages` table persists chat + dedup + delivery status |
| Auth | **Supabase Auth**; backend verifies the JWT via JWKS (ES256) on `/api/*` when `SUPABASE_URL` is set | frontend logs in, sends `Authorization: Bearer` |
| Hosting | **Backend → Render** (`https://wabot-2v0w.onrender.com`, no custom domain — internal only; free plan for Phase 1, AWS after), **CRM → Vercel** (`app.smartseller.in`), **marketing → Vercel** (`smartseller.in`/`www`), **storefronts → `*.smartseller.in`** (Vercel wildcard via `web/middleware.ts`), DB → Supabase. Domain on **GoDaddy → Vercel nameservers**. | DEPLOYED on **smartseller.in** (migrated 2026-06-12). `render.yaml` + `Dockerfile`; `fly.toml` unused |
| WhatsApp | official Meta Cloud API, test number (`+1 555-168-9777`, id `909170012289535`) | end-to-end live: text, interactive taps, AI flow, delivery/read status |

## Repo map

```
cmd/server/main.go      entrypoint: config, registry, provider, HTTP server
internal/config/        env loading + provider selection
internal/whatsapp/      Cloud API typed Send, webhook parse, signature verify
internal/instagram/     Instagram pillar (v1) transport: webhook parse, HMAC verify, Send client, OAuth
                        helpers. Mirrors internal/whatsapp, no coupling. (Channel-generic inbound core
                        lives in internal/bot HandleInbound; bot/instagram_store.go = connection +
                        funnel stores + ResolveProfileByIGSID.) Gated on Render IG env + entitlement.
internal/llm/           Provider interface + Gemini + OpenAI (JSON mode; temp 0.4; Gemini thinking off for flash, ON/dynamic for pro — pro rejects budget 0)
internal/scrape/        fetch a site (+ a few internal pages) → text + image URLs (for AI generation)
internal/reputation/    Reviews pillar (5th): Config/Response/Aggregate types, pluggable Connector
                        (manual Place-ID/link → Google write-review deep link; OAuth later),
                        Suggest() (Gemini AI review drafts). Leaf pkg (imports llm, never bot);
                        bot.PostgresStore implements reputation.Store (internal/bot/reputation_store.go)
internal/outbound/      typed messages (text/image/buttons/list/template/notify/catalogue/product), payloads, Validate(), JSON schema/parse
internal/bot/           config load, template match, processor (products+templates→expand,
                        notify→event, manual reply, GenerateConfig), generate-validate loop,
                        generate_config.go (URL→BotConfig+products), products.go (catalogue/card
                        builders), Registry (hot-reload), Store/FileStore/PostgresStore
                        (bots, messages, events, products, bot_usage)
web pages:              app/page.tsx (dashboard), app/bots/[id]/{chats,orders,products,settings,test}/page.tsx,
                        app/website, app/instagram, app/marketing — all dark-themed; Sidebar.tsx new
internal/httpapi/       webhook (msgs + statuses) + /api routes (admin.go) + CORS + auth.go (JWKS)
internal/store/         in-memory ConvoLog (file mode); Postgres ConvoLog persists messages
migrations/             THE single schema source: numbered, additive, idempotent *.sql files
                        (0001–0039, 0042–0051, 0053, 0054, 0056–0059; rank-on-google owns 0040/0041; 0052/0055 reserved; next free 0060), embedded via embed.go and ALL applied in
                        order on boot by PostgresStore.Migrate (schema_migrations records name+hash;
                        an EDITED file re-runs next boot — add a new file instead). Two files share 0006 (both apply; don't
                        renumber); 0021 is unused. Verified 2026-11-21 to migrate cleanly from an
                        empty Postgres 16 (RDS-ready). 0015 = Instagram (phone-nullable spine — ADR 0001).
internal/safego/        panic-safe detached tasks (Recover, Group with concurrency cap + Wait, Every)
cmd/syncbots/           push file bot configs → Postgres (deploy prompt/template edits)
bots/<id>/              a bot = bot.yaml + prompt.txt + templates.yaml (seed/source for the DB)
web/                    Next.js 16 CRM: dark sidebar shell (Sidebar.tsx, Chrome.tsx), dashboard,
                        /bots/[id]/{chats,orders,products,settings,test}, /website, /instagram,
                        /marketing, /login, /setup, /help — deployed on Vercel
site/                   Next.js 16 marketing website (SmartSeller.in): Nav, Hero, Problem,
                        Features (4 pillars), How It Works (3 stages), Pricing, CTA, Footer.
                        Runs on :3001 locally. Deploy as a separate Vercel project (root=site/).
```

## How to run / verify

Go (toolchain installed via Homebrew; prefix `export PATH="/opt/homebrew/bin:$PATH"`):
```bash
go build ./... && go vet ./... && go test ./...      # all pass, offline (DB tests skip)
# full suite incl. DB-gated tests — what CI runs; NEVER point DATABASE_URL at Supabase here:
docker run -d --name ss-testpg -e POSTGRES_PASSWORD=testpw -e POSTGRES_DB=sstest -p 127.0.0.1:55432:5432 postgres:16-alpine
DATABASE_URL="postgres://postgres:testpw@127.0.0.1:55432/sstest?sslmode=disable" go test -race -count=1 -p 1 ./...
set -a; source .env; set +a && go run ./cmd/server   # serves :8080
# live LLM test (hits the real API, needs key):
GEMINI_API_KEY=... go test -run TestLiveGemini ./internal/bot/ -v
GEMINI_API_KEY=... go test -run TestLiveMeera -v ./internal/assistant/   # CRM Meera
```
Web (CRM admin panel):
```bash
cd web && npm run dev        # :3000, talks to API at NEXT_PUBLIC_API_BASE (:8080)
npm run build                # typecheck + prod build
```
Marketing site:
```bash
cd site && npm run dev       # :3001, static — no backend needed
npm run build                # typecheck + prod build
```
Storage: set `DATABASE_URL` (Supabase Postgres session-pooler URI) in `.env` to use
Postgres; unset it for file mode. On Postgres start the server migrates + seeds from the
file bots if the DB is empty. WhatsApp dev: `ngrok http 8080` (URL changes each restart —
re-paste in Meta). App must be in **Live** mode in Meta or real messages aren't delivered.

## Conventions

- Go: stdlib HTTP clients (no vendor SDKs) to keep deps minimal; `slog` JSON logging.
- The **processor is decoupled from HTTP** so it can move behind a queue (River) in
  Phase 1 without changes.
- WhatsApp limits live as constants in `internal/outbound/message.go` — the single
  source of truth for `Validate()` and the LLM `FormatInstructions()`.
- After any bot config write, the management API calls `Registry.Reload()` so the live
  webhook picks up changes without a restart (verified).
- Templates with non-text types are validated at boot AND on save.

## Status — DEPLOYED & live

Working end-to-end in production (Render + Vercel + Supabase):
- webhook (verify + signature + async); WhatsApp text, interactive taps, AI booking flow
- Gemini two-layer generate→validate→self-correct loop (temp 0.4)
- AI-judged template selection with server-side substitution (exact prices)
- typed outbound + validation; per-bot enable/disable
- Postgres store: bot config + `messages` (chat history, inbound **dedup**, delivery/read **status**)
- inbound dedup fixes Meta-retry duplicate replies; status webhook → ✓/✓✓/read ticks
- management API CRUD + live `Registry.Reload`
- **Supabase Auth**: login on the console, JWKS-verified on the API
- **AI bot generation**: paste URL → scrape → AI drafts name+structured prompt+templates+products
  (verified live for shop AND salon/service businesses; always synthesizes a greeting)
- **Staff inbox** (Phase 1): `events` table (orders/enquiries), `/orders` page, needs-reply count,
  staff reply from `/chats` (WhatsApp send, marks handled)
- **Products** (Phase 2): products table is the catalogue source; AI sends catalogue/product cards
  with exact data; `/products` CRUD page; generation auto-fills products
- Next.js CRM console: **dark sidebar shell** — Dashboard (3 stat cards: conversations, orders,
  needs-reply; bot link + copy; quick actions; 4-pillar channel status cards), WhatsApp workspace
  (6 sub-tabs all dark-themed with WhatsApp chat colors #0B141A/#005C4B/#202C33), Website workspace
  (store URL + products), Instagram workspace (locked teaser), Marketing workspace (premium CTA),
  branded dark login page. Sidebar active-state in orange. `Sidebar.tsx` + `Chrome.tsx` rewritten.
  Build: zero errors. Deployed to Vercel (commit `ef0038f`, 2026-06-06).
- **CRM planning doc** (`CRM_PLAN.md`): full cross-functional team design agreement — sidebar map,
  dashboard layout, onboarding tour spec, build order, definition of done.
- **Marketing website** (`site/`): full SmartSeller landing page — Hero, Problem, 4 pillars,
  3-stage How It Works, Pricing (per-product plans + All-Access; **live prices come from the
  admin price book `product_pricing`, never code fallbacks** — see
  [PRODUCTS_PLAN.md](docs/plans/PRODUCTS_PLAN.md)), CTA. Pushed to GitHub; deploy as a
  second Vercel project with root dir `site/`.

## Roadmap (remaining) — details in [HANDOFF.md](HANDOFF.md)

- ✅ **Phase G1.5 — Orders & Payments + e-commerce storefront** (built 2026-06-07, migrations
  `0009`/`0010`/`0011` applied): the storefront takes real orders/bookings, not just WhatsApp clicks.
  Pluggable `payment.Provider` + sandbox `DummyProvider` (`PAYMENT_PROVIDER` env; Razorpay later).
  `orders` table (paise, server-computed amount, server-confirmed, idempotent); `products.kind`
  (product|service) + `products.images` (gallery). Public commerce APIs (`/public/site/{slug}/order|
  pay|confirm`) + admin `/api/orders` + status→WhatsApp (`ManualReply`). Storefront: header nav,
  product quick-view modal (gallery, qty, Add to cart/Order now, services→Book now), cart, checkout,
  sandbox pay, confirmation; `SiteRenderer` e-commerce layout shared with the editor preview;
  `StorefrontApp` owns cart state. CRM `/orders` inbox + status stepper. Templates reframed as visual
  styles. VoiceInput continuous (60s, manual stop); description capped 1000; full-tab `/website/preview`.
  Next: G2 (real Razorpay + HSM, photo upload, rewrite-copy, subdomain).
- ✅ **Phase G1 — Website Builder MVP** (built 2026-06-07, migration `0008` applied, deploying):
  AI-assisted, template-based, Shopify-style. `internal/website` (config+Validate, 4 templates, 6
  theme presets, content-only Generator→Validator, `website.Store`). **Token rule honoured — the LLM
  emits content JSON only, never HTML/CSS; render = pure substitution = 0 tokens/view; one site ≈
  1.9k tokens (live-verified).** APIs `/api/website*` (authed) + public `/public/site/{slug}` (SSR,
  rate-limited, 0 LLM). Frontend: `/website` overview, `/website/new` 4-step wizard (🎤 voice),
  `/website/editor` (section editor + live preview + theme + publish), public `/storefront/[slug]`
  (SSR + SEO), shared `SiteRenderer`. Wildcard subdomain + Domain/SEO/Analytics tabs = G2. Next:
  Phase G1.5 (Orders & Payments, dummy provider) — see [WEBSITE_PLAN.md](docs/archive/WEBSITE_PLAN.md).
- ✅ **Phase F.5 — shared product catalogue** (deployed 2026-06-07, commit `b85922a`; migration
  `0007` applied, live bot verified): products re-parented from bot to **workspace** (`schemaSQL` mirrored).
  Workspace-scoped product CRUD + `ProductWorkspaceLister`; `Processor.loadCatalogue` reads by
  `workspace_id` (bot-scoped fallback in dev). Top-level `/api/products` + `/products` page +
  sidebar **Products** item; WhatsApp Products tab → pointer. Go + web builds green. **Before deploy:
  run 0007 on Supabase, backfill, verify 0 orphans, SET NOT NULL; live-bot gate on
  `indian-blocks-print`.** Next: Phase G1 (Website Builder MVP) — see [WEBSITE_PLAN.md](docs/archive/WEBSITE_PLAN.md).
- ✅ **Phase 3 — token usage** (done): providers return tokens → `bot_usage` → Tokens stat.
- ✅ **Phase 4 — tabbed workspace** (done): `web/app/bots/[id]/layout.tsx` renders a bot-name
  header + tab bar (Overview | Conversations | Orders | Products | Settings); editor moved to
  `settings/page.tsx`; new Overview `page.tsx` (stats + summary + Enable/Delete); dashboard cards
  link to the workspace; `BotModal` removed.
- ✅ **User guide** (done): the in-app **Documentation Center** at `/help` (app.smartseller.in/help) is the single end-user docs source — content in `web/lib/help/`; [GUIDE.md](docs/reference/GUIDE.md) folds into a pointer.
- ✅ **Phase 0** (done): product descriptions fed to the LLM for better recommendations.
- ✅ **Phase A — decouple WhatsApp + in-app test chat** (done): `phone_number_id` optional
  (nullable + partial unique index, migration `0002`); `buildRegistry` skips number-less bots +
  `Registry.ByID` (live bot protected); `Processor.Reply()` core + `TestReply()` + authed
  `POST /api/bots/{id}/message`; `/bots/[id]/test` tab; setup number optional → lands in test chat.
- ✅ **Token optimization + per-bot cost** (done): history 20→12, catalogue cap; Tokens + estimated
  Cost in the dashboard (`LLM_COST_PER_MTOK`). See [TOKENS.md](docs/reference/TOKENS.md).
- ✅ **Phase B — connect WhatsApp** (done): per-bot **encrypted** `access_token` (AES-256-GCM,
  `ENCRYPTION_KEY`), write-only over the API; per-bot `whatsapp.Client` via `SendAs` with global
  fallback; "Connect WhatsApp" Settings card. Migration `0003`. **Set `ENCRYPTION_KEY` in Render.**
- ✅ **Phase C — inbox quality** (done): failure reason on ⚠ (Meta `errors[]` → `error_reason`,
  migration `0004`, hover tooltip); robust product images (LLM no longer emits raw/hallucinated
  image URLs; server uploads catalogue images to WhatsApp by media-id with `Accept: jpeg/png` +
  text fallback); template **description** field; staff **quick replies** + **product** chips in
  the chat panel; conversation thread scrolls + auto-scrolls to latest. (Documents media deferred.)
- ✅ **Phase D — dashboard totals** (done): `GET /api/stats` (`AggregateStats`) → bots/active,
  conversations, products, orders/enquiries, needs-reply, tokens + ₹ cost; dashboard shows a
  totals row above the bot list.
- ✅ **Phase E — public link + widget** (done, security-reviewed): per-bot `public_enabled`
  (default OFF) exposes a bot over an unauthenticated `/public` router (own CORS) — `GET
  /public/bots/{id}` (name only) + `POST /public/chat/{id}`. Guardrails: per-IP + per-bot rate
  limits, atomic reserve-then-act daily cap (`public_usage`), input cap, notify filtered out.
  Web channel (`messages.channel`, `web:<uuid>`); public `/chat/[botId]` page (no chrome) +
  Settings "Share & embed" (link + iframe). Migration `0005`.
- ✅ **Marketing site** (done): `site/` — full SmartSeller landing page, pushed to GitHub.
- ✅ **CRM sidebar shell** (done, 2026-06-06): dark left-sidebar CRM (orange/#080E1C palette matching
  `site/`). `Sidebar.tsx` + `Chrome.tsx` rewritten. All pages dark-themed. Dashboard redesigned
  (3 stat cards — no cost card; bot link + copy; quick actions; 4 channel status cards). WhatsApp
  chat in WhatsApp dark colors. New pages: /website, /instagram (locked), /marketing (locked).
  Branded dark login. Build clean. Deployed Vercel commit `ef0038f`. See [CRM_PLAN.md](docs/archive/CRM_PLAN.md).
- ✅ **Phase F — workspace isolation + signup** (done, 2026-06-07, commits `c916353` + follow-up):
  - `workspaces` table (migration 0006, applied to Supabase); `workspace_id NOT NULL` on `bots`
  - All 5 existing bots backfilled to admin workspace; `requireWorkspace` middleware
  - All user `/api/*` routes workspace-scoped; `/admin/*` routes unscoped
  - `/signup` page (Supabase email+password); site CTAs wired to `/signup` + `/login`
  - Settings shows plan from `workspaces.plan`; `GET/PUT /api/workspace` endpoints
  - `BotConfig` now carries `workspace_id` on reads (enables per-user filtering in admin)
  - **Admin panel fully updated**: `/admin/workspaces` (new page — channel status per workspace),
    `/admin/users` (WhatsApp column + bot count), `/admin/users/[userId]` (4-channel card + bots)
  - `GET /api/admin/workspaces` returns `AdminWorkspaceDetail` (owner email, bots, WA/Web/IG/Mkt status)
- **Phase F — still remaining**: 5-step onboarding tour (`react-joyride`); workspace name in Settings
- Documents media type + native Shadow-DOM widget — on demand.
- **Rotate the Gemini key — it is exposed in public git history (see Gotchas).**
- Later: billing (Razorpay), custom domain (`api.`/`app.`), River queue, per-conversation agent-mode.

## Current live bindings (Supabase `bots` table)

- `smartseller-assistant` (**Meera**, SmartSeller's own sales bot; also powers the site widget) lives
  in the reviewer account `smartseller.service@gmail.com`. **Its `phone_number_id` rotates** (test
  number) — read it from the DB, don't hardcode it. **Never `cmd/syncbots` it**; use the targeted
  update procedure in the repo memory (`project_meera_assistant`).
- `sahil-garments` was bound to a real number (Jul 2026) — treat any bound bot as live: no
  unsolicited sends without founder go-ahead.
- One WhatsApp number = one bot (`phone_number_id` unique). Real-account rule: only the admin account
  is real; test with `memadmax0309@gmail.com` ("Noida Selon"), never seed the reviewer account.

## Gotchas

- `web/` is Next.js **16** — `params` is a Promise; client components use `useParams()`.
  See `web/AGENTS.md`. `NEXT_PUBLIC_*` vars bake in at **build** → must redeploy after changing.
- Don't commit secrets. Real keys go in `.env` (gitignored), never `.env.example`. **A Gemini key leaked via `.env.example` history (commit 47e0ac5, flagged by GitGuardian 2026-12-07) — it must be rotated.** Guards: `git config core.hooksPath scripts/hooks` (pre-commit secret block, run once per clone) + the `secrets` gitleaks job in CI.
- **Bot config lives in Postgres now** (deployed). Editing `bots/<id>/` files does NOT update
  the running bot — run `DATABASE_URL=… go run ./cmd/syncbots` to push file edits to the DB,
  then redeploy Render (it reloads config from the DB at startup).
- DB password must be **alphanumeric** or URL-encoded in `DATABASE_URL` (a raw `&` breaks both
  the shell and the URI → `28P01`).
- Meta app must be in **Live** mode or real inbound messages aren't delivered (only the
  dashboard "Test" button).
- Supabase uses **asymmetric (ES256) JWTs** — backend verifies via JWKS (`SUPABASE_URL`), not
  the legacy HS256 shared secret.
- Render free tier (kept for Phase 1) **sleeps after ~15 min idle** → first request cold-starts (~30-60s); Meta
  retries (now deduped), so no duplicate replies. **Mitigated (2026-06-20):** an external
  **cron-job.org** monitor pings `https://wabot-2v0w.onrender.com/healthz` **every 10 min** to keep the
  instance warm (also emails on failure = free uptime alerting). `/healthz` is auth/DB/LLM-free
  (`internal/httpapi/webhook.go`). Always-on ≈ 730 of the free tier's 750 monthly instance-hours, so
  no headroom for a *second* always-on free service. Redeploys still cause a brief cold window.
