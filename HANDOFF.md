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

## 🔜 REMAINING (do next, in order)

_(Phase 4 and the user guide are done — see below. Next up is the backlog.)_

## 📌 Conventions / gotchas (also in CLAUDE.md)
- Bot config lives in **Postgres**; editing `bots/<id>/` files needs `go run ./cmd/syncbots`
  + a Render redeploy to take effect. Running bot reads config from DB.
- `NEXT_PUBLIC_*` env bake at build → redeploy Vercel after changing.
- One WhatsApp number = one bot. Live bindings: `looks-salon` → test number (ACTIVE);
  `barber`/`demo`/`indianblocksprint` → placeholders (parked).
- New message types are server-substituted before send: `template`, `catalogue`, `product`;
  `notify` is filtered out (flags an event). Add validation in `outbound.Validate` + parse
  in `outbound/schema.go` for any new type.
- Outbound store is per-message with wamid; status webhook updates it (no downgrade).

## Pending product asks (backlog)
- Custom domain (`api.` → Render, `app.` → Vercel; then set Meta webhook once).
- Rotate the Gemini key (it was committed in `.env.example` history earlier).
- Optional: refresh `looks-salon`'s prompt (generated before the structured-prompt + kind fixes).
- Later: River queue, multi-tenancy (`tenant_id` on `bots`), per-conversation agent-mode (pause bot).
