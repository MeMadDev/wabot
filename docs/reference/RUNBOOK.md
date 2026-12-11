# RUNBOOK — setup & migration steps

Operational, copy-pasteable steps. For *what/why* see [DESIGN.md](DESIGN.md); for a fast
orientation see [CLAUDE.md](../../CLAUDE.md).

---

## 1. Local development

### 1.1 Prerequisites
- Go 1.23+ (`brew install go`)
- Node 18+ / npm (`brew install node`) — for the web console
- A free Gemini API key — https://aistudio.google.com/apikey

### 1.2 Configure
```bash
cp .env.example .env
# edit .env: set GEMINI_API_KEY. WHATSAPP_* can stay placeholders until step 3.
# Auth: set SUPABASE_URL, or AUTH_DISABLED=dev to run with the API open (local only).
```
The server **fails closed**: with `SUPABASE_URL` blank it refuses to start (every `/api` and
`/api/admin` route would be unauthenticated) unless `AUTH_DISABLED=dev` is set — the
explicit local-dev opt-in, which logs a loud error at boot and is refused on Render.

### 1.3 Run the backend
```bash
go mod tidy
set -a; source .env; set +a
go run ./cmd/server          # listens on :8080
```
Sanity checks:
```bash
curl localhost:8080/healthz                      # -> ok
curl localhost:8080/api/bots                      # -> JSON array of bots
GEMINI_API_KEY=$GEMINI_API_KEY go test -run TestLiveGemini ./internal/bot/ -v   # live LLM
```

**Storage backend**: by default the server uses file-backed storage (`bots/<id>/`). Set
`DATABASE_URL` in `.env` (Supabase Postgres **session-pooler** URI) to use Postgres
instead — on first start the server applies `migrations/0001_init.sql` and seeds the DB
from the file bots if it's empty. Unset `DATABASE_URL` to fall back to file mode (useful
to keep the bot alive if the DB is unreachable).

### 1.4 Run the web console (CRM admin panel)
```bash
cd web
npm install          # first time
npm run dev          # http://localhost:3000
```
The console reads `NEXT_PUBLIC_API_BASE` (`web/.env.local`, defaults to `:8080`).
Open http://localhost:3000 → **Dashboard**; **+ New bot** runs the setup wizard.

### 1.5 Run the marketing site
```bash
cd site
npm install          # first time
npm run dev          # http://localhost:3001 (no backend needed — static)
npm run build        # typecheck + prod build
```
The marketing site has no backend dependency. All CTA buttons link to the deployed
`web/` app (`https://app.smartseller.in`). To point to local dev instead,
edit `APP_URL` in each component.

---

## 2. Configure a bot (UI or files)

**Generate with AI (fastest):** wizard step 1 → **"✨ Generate with AI from a link"** →
paste the business URL → it scrapes the site and drafts the name, prompt, and templates
(real products/prices/images) for you to review and save. (~15–30s.)

**Via UI manually:** Dashboard → **+ New bot** → wizard: name + phone number ID → prompt →
templates → review → create. Edits hot-reload into the running server.

**Via files:** create `bots/<id>/` with `bot.yaml` (`name`, `phone_number_id`, optional
`model`), `prompt.txt`, `templates.yaml` (see `bots/barber/` or `bots/indianblocksprint/`
for all template types incl. AI-judged `description`s). On Postgres, seed or refresh a TEST
workspace's unbound bot with `DATABASE_URL=… go run ./cmd/syncbots -workspace <uuid> -bots <id>[,<id>] [-vertical pet_shop] [-dry-run]`. It copies only the prompt and templates of an existing bot,
creates a new one in that workspace and mode, never binds a number, and refuses Meera, self-serve
bots and any bot bound to a number.

**Products (catalogue source):** a bot's **Products** page (`/bots/{id}/products`) holds the
catalogue (name, price, image, buy-link, category). The AI sends these as a tappable
catalogue or product cards with EXACT data (never invents prices). AI generation auto-fills
products from the scraped site.

**Inbox & replies:** when the bot flags an order/enquiry (its hidden `notify` with `kind`),
it appears in the bot's **Orders & Enquiries** page (`/bots/{id}/orders`) and as a
**"needs reply"** badge in **Conversations**; staff reply from the panel (WhatsApp, within
the 24h window) which marks it handled. The bot modal shows **Overview stats**
(conversations/orders/enquiries/needs-reply/tokens).

---

## 3. Connect the WhatsApp test number

These steps are manual in the Meta dashboard (need your login).

1. **Meta App** → add the **WhatsApp** product → **API Setup**.
2. Copy the **Phone number ID** → set it on the bot (UI editor or `bot.yaml`).
3. Copy the temporary **access token** → `.env` `WHATSAPP_GRAPH_TOKEN` (restart server).
4. Add your personal number to the **recipient allow-list** (test numbers only message
   ~5 whitelisted recipients).
5. Expose the server publicly:
   ```bash
   ngrok http 8080        # copy the https URL
   ```
6. Meta → WhatsApp → **Configuration** → Edit webhook:
   - Callback URL: `https://<public-host>/webhook`
   - Verify token: value of `WHATSAPP_VERIFY_TOKEN` in `.env`
   - **Verify and Save**, then **Subscribe** to the `messages` field.
7. Set `WHATSAPP_APP_SECRET` (App Settings → Basic) in `.env` before going live so
   webhook signatures are verified.
8. Message the test number → expect a reply.

---

## 4. Deploy (current production setup)

Backend is on **Render**, console on **Vercel**, data in **Supabase**. Both Render and
Vercel auto-deploy on push to `main` (GitHub: `MeMadDev/wabot`).

### 4.1 Backend → Render
- Render → **New → Blueprint** → pick the repo (reads `render.yaml`, Docker web service).
- Set these env vars (Environment tab; the `sync:false` ones):
  `WHATSAPP_VERIFY_TOKEN`, `WHATSAPP_GRAPH_TOKEN`, `WHATSAPP_APP_SECRET`, `GEMINI_API_KEY`,
  `DATABASE_URL` (Supabase session-pooler, **no quotes**, alphanumeric password),
  `SUPABASE_URL` (`https://<ref>.supabase.co` — API auth; **required**, the server won't
  boot without it). Never set `AUTH_DISABLED` on Render (it is refused there anyway).
  Optional: `GOOGLE_PLACES_API_KEY` (Smart Reviews enrichment — see §4.4).
- Push → Render rebuilds and runs the schema migration on start. Current URL:
  `https://wabot-2v0w.onrender.com`. Webhook = `<url>/webhook`.
- **Deploying prompt/template edits:** the running bot reads config from Postgres, so
  editing `bots/<id>/` files changes nothing. Live bots (bound to a number) are edited in the CRM
  or by a targeted DB update; `cmd/syncbots` refuses them. For a test workspace's unbound bot:
  `DATABASE_URL=… go run ./cmd/syncbots -workspace <uuid> -bots <id>[,<id>] [-vertical pet_shop] [-dry-run]`, then reload or redeploy (config loads at startup).
- Note: free tier sleeps after ~15 min idle (first request cold-starts; Meta retries are
  deduped). A keep-alive ping or paid instance removes this.

### 4.4 Smart Reviews — Google Places API key (optional enrichment)
The Reviews pillar works without this (owners type their business name/category). Setting it
auto-fills those from the merchant's Place ID and feeds their real Google reviews as tone hints
to the AI suggestions. It's a no-op when unset.
1. [Google Cloud Console](https://console.cloud.google.com/) → create/pick a project.
2. **Enable billing** (required for Places, even within the free tier): https://console.cloud.google.com/billing
3. **Enable "Places API (New)"**: https://console.cloud.google.com/apis/library/places.googleapis.com
4. **Credentials** → **Create credentials → API key**: https://console.cloud.google.com/apis/credentials
5. Edit the key → **API restrictions → restrict to "Places API (New)"**. Leave Application
   restrictions = **None** (the key is used server-side from Render; referrer/IP limits would block it).
6. Render → service → **Environment** → add `GOOGLE_PLACES_API_KEY=<AIza…>` → Save (auto-redeploys).
   Boot log shows `google places enrichment enabled=true`. Usage is cached per merchant (~1 call/day),
   so it stays well within the free tier.

### 4.5 Ask-AI logs login (`LOGS_DATABASE_URL`, optional)
Admin "Ask AI about logs" runs LLM-written SQL. With `LOGS_DATABASE_URL` set it runs on its own
small pool that logs in as `ask_logs`, a role that can read only the three log tables; nothing in
the query can regain more rights. Unset, Ask-AI answers 503. The old `SET LOCAL ROLE logs_reader`
path, which a query can undo (security finding B-B1), runs only with the local-dev opt-in
`LOGS_ROLE_FALLBACK=dev`; the server refuses to boot with it on Render. Never set it there.
1. Supabase → **SQL Editor**, as the project owner (pick your own strong password):
   ```sql
   create role ask_logs login noinherit nocreatedb nocreaterole password '<STRONG_PASSWORD>';
   grant usage on schema public to ask_logs;
   grant select on public.request_logs, public.outbound_logs, public.ai_call_logs to ask_logs;
   alter role ask_logs set default_transaction_read_only = on;
   alter role ask_logs set statement_timeout = '5s';
   -- must return 0 rows: ask_logs is a member of no other role
   select r.rolname from pg_auth_members m join pg_roles r on r.oid = m.roleid
    where m.member = 'ask_logs'::regrole;
   ```
2. Render → service → **Environment** → add `LOGS_DATABASE_URL` = the same Supabase pooler string
   as `DATABASE_URL` (same host, port and database), with user `ask_logs.<project-ref>` and the
   password from step 1 (percent-encode any `@ : / ? #` in it). Save (auto-redeploys).
3. Boot log shows `ask-ai logs pool dedicated=true`. A connection failure logs an ERROR (never the
   URL) and Ask-AI answers 503 until the URL works.

### 4.6 Push notifications (owner's phone, optional)
Pings the owner when a customer needs them (`docs/plans/MOBILE_APP_PLAN.md` §3). On by default
but **dormant until the three VAPID values are set**: with none set the server boots normally and
logs `owner notifications enabled=false reason="VAPID keys not set"` (INFO). Values that are set
but invalid (or only some set) log one ERROR `owner notifications OFF: …` (never the values).
1. Generate a VAPID key pair once, on your laptop (not in the repo): `npx web-push generate-vapid-keys`.
   Keep the private key secret; never put it in `.env.example`, docs or git.
2. Render → service → **Environment**:
   - `VAPID_PUBLIC_KEY` = `<PUBLIC_KEY>` (base64url, 87 characters)
   - `VAPID_PRIVATE_KEY` = `<PRIVATE_KEY>` (base64url, 43 characters)
   - `VAPID_SUBJECT` = `mailto:<SUPPORT_EMAIL>` (a contact push services can reach)
   - `NOTIFY_ENABLED` = `off` is the **kill switch** (stops every push, no code deploy); leave it
     unset (or `on`) otherwise.
3. Vercel (CRM project) → `NEXT_PUBLIC_VAPID_PUBLIC_KEY` = the same public key, then redeploy
   (bakes in at build). `GET /api/notifications/settings` also returns it as `vapid_public_key`.
4. Boot log shows `owner notifications enabled=true`.
5. "Send a test notification" (`POST /api/notifications/test`, admin:
   `POST /api/admin/workspaces/{wsID}/notifications/test`) answers: `200 {"sent":N}` delivered;
   `422 "no phone is set up for notifications yet"` no live device; `422 "your phone stopped
   receiving notifications — turn them on again"` every device refused it (the owner re-enables
   notifications on the phone); `429` past 3 a minute per workspace; `503` switched off / no
   database. A test that reached no phone writes no bell row. Admin test pings are logged
   (`admin sent test notification`, workspace, admin email).
6. Limits: 10 devices per owner (an 11th evicts disabled devices first, then the oldest);
   5 device registrations a minute per workspace. A device is disabled only for a permanent error
   (founder, 2026-12-11): at once on 404/410 or unusable stored keys; after 3 permanent
   rejections with no success between (push-service 400, 401, 403, 413). Never counted: 5xx,
   429, other or unknown codes, an unreachable host (DNS, connect, TLS), a timeout (including
   devices still queued when the 15 s fan-out deadline ends), a server shutdown, and our own
   payload errors. The log line `notify: push failed` carries `counted` and `disabled`.

### 4.2 Web console (CRM panel) → Vercel
- Vercel → **Add New → Project → Import** the repo. **Root Directory = `web`**.
- Env vars (Production): `NEXT_PUBLIC_API_BASE=https://wabot-2v0w.onrender.com`,
  `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_ANON_KEY`.
- ⚠️ `NEXT_PUBLIC_*` bake in at **build** — after changing one, **redeploy**.
- Create a login user: Supabase → **Authentication → Users → Add user** (Auto Confirm).

### 4.3 Marketing site → Vercel (second project)
- Vercel → **Add New → Project → Import** the same repo (`MeMadDev/wabot`).
- **Root Directory = `site`** (not `web`, not `/`).
- No env vars needed — the site is fully static.
- Framework auto-detects as Next.js.
- Assign the custom domain `smartseller.in` (or `smartseller.co`) in Vercel project settings.
- "Start Free Trial" + "Login" buttons in `site/components/Nav.tsx` and other components
  point to `APP_URL = "https://app.smartseller.in"` — update to the final domain once
  the CRM panel is deployed to its own domain.

### 4.3 Custom domain (next)
`api.<domain>` → Render (custom domain + DNS), `app.<domain>` → Vercel. Then set the Meta
webhook to `https://api.<domain>/webhook` once (stable). Optionally tighten CORS via
`ADMIN_CORS_ORIGIN=https://app.<domain>` on Render. It accepts a comma-separated list
(e.g. `https://app.<domain>,https://pets.<domain>`): the request's Origin is echoed when
listed (with `Vary: Origin`); a single value is sent as-is.

---

## 5. Migration procedures (future)

These are the planned migrations. Each is written so a future agent can execute it.

### 5.0 Website v2 (W-C/W-D/W-E) deploy steps — 2026-06-13

Backend self-migrates on boot (runs the embedded `migrations/0001_init.sql`, the single schema
source). Historical note — these one-time prod steps applied when the changes first shipped:

1. **Migration 0015** (`migrations/0015_customers.sql`) — `customers`, `customer_addresses`,
   `orders.customer_id`. Additive/idempotent; the server also applies it via schemaSQL on start.
2. **Image uploads (W-C)** — in Supabase → Storage, create a **public** bucket named `uploads`
   (or set `SUPABASE_STORAGE_BUCKET`). Uploads use the existing `SUPABASE_SERVICE_ROLE_KEY`. If unset,
   uploads return 501 (graceful) and URL-paste still works.
3. **Builder model (W-D)** — set `WEBSITE_LLM_MODEL=gemini-2.5-pro` (default). The WhatsApp bot stays on
   `GEMINI_MODEL` (flash). One Gemini key powers both.
4. **Customer sessions (W-E)** — set `CUSTOMER_SESSION_SECRET` (`openssl rand -hex 32`) in prod so buyer
   logins survive deploys (empty = random per-process key, dev-only).
5. **Verify**: publish a site, switch templates (0-token re-skin), "✨ Edit with AI" a section, upload a
   product/section image, sign up + log in on the storefront, place an order, confirm it appears under
   the buyer's order history AND that a second store's login can't see it (cross-store isolation).

### 5.1 File-backed storage → Supabase Postgres (Phase 1) — IMPLEMENTED

The store abstraction and Postgres backend are built. To switch a deployment to Postgres:

1. **Create the project**: Supabase → new project. **Connect → Connection string → URI →
   Session pooler** (IPv4, port 5432). Replace `[YOUR-PASSWORD]` with your DB password.
   - ⚠️ Use an **alphanumeric** password, or URL-encode special chars (`@`→`%40`, etc.) —
     a bad/unencoded password gives `SQLSTATE 28P01: password authentication failed`.
2. Put it in `.env` / Fly secrets as `DATABASE_URL=postgresql://postgres.<ref>:<pw>@...:5432/postgres`.
3. Start the server. It automatically:
   - applies the schema (the embedded `migrations/0001_init.sql`, the single source),
   - **seeds** the DB from the file bots if the DB is empty,
   - builds the `Registry` from the store (so the webhook routes from the DB).
4. **Verify**: `curl /api/bots`, create/update/delete via the API, confirm hot-reload, and
   a webhook smoke test (§1.3 checks).

Implementation: `bot.Store` interface (`store.go`); `bot.PostgresStore` (`postgres.go`,
`pgx`/`pgxpool`); `openStore` in `cmd/server/main.go` picks Postgres vs file by
`DATABASE_URL`. Templates are stored as JSONB; `phone_number_id` is `UNIQUE` in the DB.
Future: per-number `access_token`s + `contacts`/`messages` tables (conversation viewer),
encrypted at rest.

### 5.2 Inline processing → River job queue (Phase 1)

1. Add River (`github.com/riverqueue/river`) on the same Postgres.
2. Webhook handler enqueues a job instead of `go processor.Handle(...)`; a worker pool
   runs `processor.Handle`. The processor is already HTTP-decoupled, so this is a thin
   change at the call site in `internal/httpapi/webhook.go`.
3. Verify retries/idempotency: dedupe on the WhatsApp `message id`.

### 5.3 Single test number → verified production number (Phase 3)

1. Meta **Business verification**; add a real phone number to the WABA.
2. Submit **Message Templates** (HSM) for any out-of-24h-window / proactive messaging;
   add opt-in capture.
3. Move per-number `access_token`s into `whatsapp_numbers` (no longer a single env var).

### 5.4 Fly/Supabase → AWS (Phase 4, only if needed)

Containers + Postgres are portable: build the same image to ECR, run on ECS/Fargate,
move the DB to RDS/Aurora, secrets to Secrets Manager. No application rewrite expected.

---

## 5.5 Deploys, shutdown & capacity (Phase 1)

- On SIGTERM (every Render deploy) the server stops accepting requests and drains in-flight
  replies, order updates and broadcasts for up to **25s** (`shutdownGrace` in `cmd/server/main.go`).
  A broadcast still running at the deadline is marked `partial` on the next boot → owner taps Resume.
- Inbound messages are processed **16 at a time** (`INBOUND_CONCURRENCY`); a burst queues.
- DB pool: **10** connections by default; override with `?pool_max_conns=N` on `DATABASE_URL`.
- A panic in background work is logged as `background task panicked` (with stack) instead of
  crashing the process — search the Render logs for it after any incident.
- LLM calls retry transient 429/5xx up to 3 attempts within the 45s reply budget.

## 6. Troubleshooting

- **`401 Malformed access token` on send** → `WHATSAPP_GRAPH_TOKEN` is a placeholder or
  expired. Get a fresh token from Meta API Setup.
- **Webhook verification fails** → `WHATSAPP_VERIFY_TOKEN` in `.env` must match the value
  entered in the Meta dashboard.
- **UI can't reach API** → backend not running on `:8080`, or `ADMIN_CORS_ORIGIN`
  blocks the origin. For local dev leave it unset (`*`).
- **Bot doesn't answer after editing** → check server logs for a reload error
  (`registry reload ... failed`); a malformed template blocks reload.
- **Real WhatsApp messages never arrive (only dashboard "Test" works)** → the Meta app is
  in **Development** mode. Set a Privacy Policy URL (App Settings → Basic) and flip App
  Mode to **Live**. In dev mode Meta shows the payload but does not POST it to you.
- **Bot replied once then went silent** → the **ngrok tunnel died** (free tunnels are
  flaky and the URL changes on restart). Check `pgrep -fl "ngrok http"`; restart it and
  re-paste the new URL in Meta. Real fix: deploy to Fly.io (§4.1) for a stable always-on
  URL — laptop + ngrok is not a 24/7 setup.
- **Postgres `SQLSTATE 28P01 password authentication failed`** → wrong DB password, or
  special chars in `DATABASE_URL` not URL-encoded. Reset to an alphanumeric password
  (Supabase → Settings → Database) and update `.env`. The server stays up in file mode if
  `DATABASE_URL` is unset.
- **Tapping a button does nothing** → handled: interactive `button_reply`/`list_reply` are
  parsed to their title in `whatsapp.ParseInbound`. If a tap loops, a template keyword is
  too broad (e.g. "book" re-matching) — narrow it or route on the button id.
