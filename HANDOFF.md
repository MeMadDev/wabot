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

- **CRM dark sidebar shell** (done, 2026-06-06, commit `ef0038f`) — full visual overhaul of `web/`:
  - **Color palette**: `#080E1C` sidebar + `#0D1526` content + `#f97316` orange accent — matches
    the marketing site hero exactly so the CRM feels like the same product.
  - **`web/components/Sidebar.tsx`** (new): left sidebar with logo, collapsible WhatsApp sub-nav
    (6 items), locked Instagram/Marketing with lock icons, user avatar + email + sign-out.
    Active nav item highlights in orange (`var(--brand-soft)` bg).
  - **`web/components/Chrome.tsx`** rewritten: sidebar layout for authenticated routes; `/chat/*`
    and `/login` bypass the sidebar.
  - **`web/app/globals.css`**: CSS custom properties (`--bg-sidebar`, `--bg-card`, `--brand`,
    `--border`, `--text-muted`, etc.) matching the site palette. Dark scrollbar. Fade-up animation.
  - **Dashboard** (`web/app/page.tsx`): 3 stat cards (Conversations · Orders & Enquiries · Needs
    Reply — cost card removed); bot chat link + copy button; 4 quick-action buttons; 4-pillar
    channel status cards (WhatsApp active/disabled/not set, Website coming soon, Instagram locked,
    Marketing premium); orange "WhatsApp not connected" callout.
  - **Bot workspace** (`web/app/bots/[id]/layout.tsx`): simplified — tab bar removed, sidebar
    handles navigation.
  - **All sub-pages dark-themed**: chats and test-chat use WhatsApp dark colors (`#0B141A` chat bg,
    `#005C4B` outbound, `#202C33` inbound — matching the site phone mockup). Orders, Products,
    Settings, Overview all use dark cards with orange/emerald accents.
  - **New pages**: `/website` (store URL + products tile + coming-soon tiles), `/instagram`
    (locked teaser with feature list), `/marketing` (premium add-on CTA, mailto link).
  - **Login page**: branded dark screen (navy bg, logo, orange button, gradient blobs).
  - **`CRM_PLAN.md`**: full cross-functional team planning document (sidebar map, dashboard layout,
    onboarding tour 5-step spec, build order, definition of done).
  - Build: `npm run build` — zero errors, all 15 routes generated. Deployed Vercel auto-deploy.

## ✅ Phase F — DONE (deployed 2026-06-07, commit `c916353` + follow-up)

Phase F is fully shipped. All items below are complete:

### Workspace isolation (migration 0006, in production)
- `workspaces` table (id, owner_id, name, plan, timestamps) — live in Supabase
- `workspace_id` FK on `bots` — NOT NULL, backfilled for all 5 existing bots
- `requireWorkspace` middleware auto-creates workspace on first JWT request
- All user-facing routes (`/api/bots`, `/api/stats`, etc.) are workspace-scoped
- `/admin/*` routes bypass workspace filter (admin sees everything)
- `GET/PUT /api/workspace` — user can read/rename their workspace
- `GET /api/admin/workspaces` — admin sees all workspaces with channel status + bots

### Self-serve signup
- `/signup` page — email + password via Supabase, email confirmation flow
- Site CTAs wired: "Start Free Trial" → `/signup`, "Login" → `/login`

### Settings
- Settings page shows plan from `workspaces.plan` (not hardcoded)

### Admin panel — workspace visibility (latest addition)
- **`/admin`** overview: Workspaces + WA-Active stat cards, Workspaces quick link
- **`/admin/workspaces`** — new page: all workspaces with owner, plan, channel status
  grid (WhatsApp active/inactive/not_connected, Website/Instagram/Marketing), bots chips
- **`/admin/users`** — WhatsApp channel status column + bot count, "Workspace view →" button
- **`/admin/users/[userId]`** — workspace card with 4-channel status grid, bots filtered
  to that workspace (possible because `BotConfig` now carries `workspace_id`)

## 🔜 REMAINING (do next, in order)

### Phase F — Still outstanding

#### 1. Onboarding tour (5 steps, `react-joyride`)
- Fires on first login (`localStorage` flag `onboarding_complete`)
- Steps: Dashboard → WhatsApp sidebar → Conversations tab → Test Chat tab → Celebration card
- Re-launchable from Help page ("Take the tour again")
- See [CRM_PLAN.md](CRM_PLAN.md) §3 for full step content

#### 2. Settings page — account name field
- Allow users to set their workspace name (already backed by `PUT /api/workspace`)
- Currently only shows email + password change + plan

### After Phase F
- **Billing** (Razorpay) — subscription tiers (₹999/₹2,499/₹4,999) — Phase G.
- **Website builder** — no-code storefront, pre-built templates, subdomain — Phase G.
- **Instagram automation** — Meta Graph API, DM auto-replies, comment funnels — Phase H.
- **Documents media type** + native Shadow-DOM widget — on demand.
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
