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

## 🔜 REMAINING (do next, in order)

### Phase 4 — tabbed bot workspace (frontend only)
Goal: fold the separate pages into one tabbed workspace at `/bots/[id]`.
Currently: `/bots/[id]` = editor; plus separate `/bots/[id]/chats`, `/orders`, `/products`;
the dashboard opens `components/BotModal.tsx` (stats + links).
Plan:
1. Add `web/app/bots/[id]/layout.tsx` (client): a header (bot name + back) and a **tab bar**
   — Overview | Conversations | Orders | Products | Settings — linking to `/bots/[id]`,
   `/chats`, `/orders`, `/products`, `/settings`; highlight active via `usePathname()`.
   Get the id via `useParams()`. Renders `{children}`.
2. Move the current editor: `web/app/bots/[id]/page.tsx` → `web/app/bots/[id]/settings/page.tsx`.
3. New `web/app/bots/[id]/page.tsx` = **Overview** tab: the stat cards (reuse logic from
   `BotModal`'s `api.botStats`) + a short summary + Disable/Delete actions.
4. Trim the now-redundant per-page "← Back to dashboard" headers in chats/orders/products
   (the layout tab bar replaces them).
5. Point the dashboard card click → `/bots/[id]` (Overview). Decide: keep `BotModal` as a
   quick peek OR remove it (the workspace supersedes it). Modal "Edit" → `/bots/[id]/settings`.
All data/APIs already exist; this is pure UI restructure. Build with `cd web && npm run build`.

### User guide (requested)
1. `GUIDE.md` (repo) — step-by-step: sign in → create a bot (Generate from a link OR manual)
   → connect WhatsApp number (Meta steps) → manage Products → edit Prompt/Templates →
   Conversations + reply → Orders/Enquiries inbox → Overview stats.
2. In-app `web/app/help/page.tsx` + a "Help" link in `web/app/layout.tsx` nav, rendering the
   same steps.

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
