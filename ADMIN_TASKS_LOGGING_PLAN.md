# ADMIN_TASKS_LOGGING_PLAN.md — Admin-only Tasks + Observability (Logs/Analytics)

**Status:** DRAFT — awaiting sign-off. Two new **admin-only** sections in the CRM:
1. **Tasks** — a task/sub-task manager so the admin (founder) can track all upcoming
   development, integration, UI/UX, partnership, marketing & infra work in one place.
2. **Logs & Analytics** — a full observability layer: every inbound API request, every
   **inbound webhook** (what Meta / payment / delivery portals send us), every outbound
   third-party call, and every AI/LLM call (tokens + cost), with charts and failure analysis.

Audience: platform admin only (`requirePlatformAdmin`, JWT `app_metadata.role=="admin"`).
Both sections are **Postgres-only** (graceful 503 in file mode), consistent with existing
admin features. UI gating is convenience; real enforcement is server-side.

---

## Part A — Tasks (admin task manager)

### A.1 Why
The roadmap is spread across ~15 plan docs (INTEGRATIONS, MARKETING, PAYMENTS_DELIVERY,
RESTRUCTURE, ARCHITECTURE_AUDIT, PILLARS, PRODUCTS, archived WEBSITE/REVIEWS). The product
is large; work must be **accountable** so nothing is dropped. This gives one live board.

### A.2 Data model — migration `0007_admin_tasks.sql`
```sql
create table if not exists admin_tasks (
    id          uuid primary key default gen_random_uuid(),
    parent_id   uuid references admin_tasks(id) on delete cascade,  -- sub-tasks
    title       text not null,
    detail      text not null default '',
    category    text not null default 'development',  -- development|integration|uiux|partnership|marketing|infra
    status      text not null default 'backlog',      -- backlog|todo|in_progress|blocked|done
    priority    text not null default 'medium',       -- p0|p1|p2|medium|low (free-ish, validated in Go)
    source_doc  text not null default '',              -- e.g. "INTEGRATIONS_PLAN — P2"
    sort_order  int  not null default 0,
    due_date    date,
    created_at  timestamptz not null default now(),
    updated_at  timestamptz not null default now()
);
create index if not exists idx_admin_tasks_parent  on admin_tasks(parent_id);
create index if not exists idx_admin_tasks_status   on admin_tasks(status);
create index if not exists idx_admin_tasks_category on admin_tasks(category);
```
Platform-wide (NOT workspace-scoped). One level of nesting (parent → sub-tasks) is enough;
deeper nesting adds UI complexity for no real gain.

### A.3 Backend
- `internal/bot/admin_tasks.go` — `AdminTask` type (json-tagged) + narrow `taskStore` interface.
- `internal/bot/postgres.go` — `ListTasks`, `CreateTask`, `UpdateTask`, `DeleteTask`,
  `ReorderTasks` on `*PostgresStore` (clone the `ListAuthUsers` query pattern).
- `internal/httpapi/platform_admin.go` — handlers inside the existing `requirePlatformAdmin`
  group:
  - `GET    /api/admin/tasks`            → list (with sub-tasks nested or flat + parent_id)
  - `POST   /api/admin/tasks`            → create
  - `PUT    /api/admin/tasks/{id}`       → update (title/detail/status/category/priority/due)
  - `DELETE /api/admin/tasks/{id}`       → delete (cascades sub-tasks)
  - `POST   /api/admin/tasks/reorder`    → bulk sort_order update (drag-drop)
- Validate `category`/`status`/`priority` against allowed sets in Go (return 400 otherwise).

### A.4 Seeding
A one-time idempotent seed (in the migration or a small `cmd/seedtasks`) pre-loads the
inventory already extracted from the plan docs, grouped by theme:
- **Meta Tech Provider / WhatsApp Embedded Signup** (approvals, `connections` infra P1,
  embedded signup P2, concierge onboarding)
- **Partnerships** (Cashfree adapter A-6, Delivery B-1/B-2/B-3 — Shiprocket + NimbusPost,
  Model B embedded onboarding, partner-program applications)
- **Instagram pillar** (Meta IG Advanced Access, connect + DM auto-reply + comment-to-DM)
- **Marketing** (STOP opt-out handler, durable queue/resume, M5 wallet — deferred)
- **Other dev/UIUX/infra** (schema single-source A1/R2 P0, security S1–S10, restructure
  R0/R1/R3, pillars activation P1/P3/P4, products S5, custom domains, River queue)

Seed runs only if `admin_tasks` is empty (so it never clobbers edited tasks).

### A.5 Frontend — `web/app/admin/tasks/page.tsx`
- Clone `web/app/admin/workspaces/page.tsx` structure (client component, `api` client, CSS `var(--*)` theme).
- **List/board view** grouped by `status` columns (Backlog · To-do · In progress · Blocked · Done),
  filterable by `category`. Each card: title, category chip, priority badge, source-doc tag,
  due date; expand to show sub-tasks + detail.
- Create / inline-edit / status-change / delete. Drag-to-reorder optional (phase 2).
- `web/lib/api.ts` — `adminListTasks`, `adminCreateTask`, `adminUpdateTask`,
  `adminDeleteTask` + a `Task` TS interface (mirror `AdminWorkspaceDetail`).
- `web/app/admin/layout.tsx` — add `{ href: "/admin/tasks", label: "Tasks" }` to `TABS`.
- `web/components/Sidebar.tsx` — add `<SubNavItem href="/admin/tasks" label="Tasks" />`
  inside the `{isAdmin && (...)}` Platform Admin section.

---

## Part B — Logs & Analytics (observability)

### B.1 Goals (from the brief)
> "Proper logging system… every API call, what user requested, what we send, which APIs
> are called, how many APIs failed, how many AI calls, how many tokens used… and all the
> webhooks — what outside portals send us — so I can do admin analysis with charts."

So we capture **four streams**, each queryable + chartable, all admin-only:

| Stream | What it records | Source |
|---|---|---|
| **1. Inbound API** | every `/api/*`, `/public/*` request: method, path, status, latency, bytes, caller email/owner/workspace, IP, user-agent, request_id | new request-log middleware |
| **2. Inbound webhooks** | every `/webhook` (Meta WhatsApp) + payment/delivery webhooks: source, path, status, **raw body received** (size-capped, secrets redacted), verified-signature flag | same middleware, flagged `kind=webhook` + body capture on webhook paths |
| **3. Outbound calls** | every third-party HTTP call: provider, host, method, path, status, latency, error | shared `loggingRoundTripper` in `main.go` |
| **4. AI/LLM calls** | every Gemini/OpenAI call: model, purpose, total tokens (+ prompt/output split — new), est. cost, latency, success | `llm.Provider` logging decorator |

### B.2 Architecture decisions
- **Async, non-blocking writes.** Logging must never slow a request or a send. A single
  buffered channel + background writer batch-inserts rows (e.g. flush every 1s or 200 rows).
  If the buffer is full, drop + increment a dropped counter (never block the hot path).
- **Redaction.** Strip `Authorization`, `Cookie`, `x-hub-signature`, API keys, tokens, and
  any `access_token`/secret fields before persisting. Webhook bodies are capped (e.g. 8 KB)
  and PII-aware.
- **Sampling / noise control.** `/healthz` keep-alive pings (every 10 min from cron-job.org)
  are excluded or flagged so they don't drown the data. Optional sampling for high-volume
  success rows; **always** keep 100% of errors (status ≥ 400 / failed outbound / failed AI).
- **Retention + rollups.** Raw rows pruned on a schedule (default keep 30 days). A daily
  rollup table powers charts cheaply over long windows without scanning raw logs.
- **Postgres-only**, async; file mode = no-op. No new external dependency.

### B.3 Data model — migration `0008_logs.sql`
```sql
-- Stream 1+2: inbound HTTP (api + webhooks)
create table if not exists request_logs (
    id           bigserial primary key,
    ts           timestamptz not null default now(),
    request_id   text not null default '',
    kind         text not null default 'api',   -- api | webhook | public
    method       text not null,
    path         text not null,
    status       int  not null,
    latency_ms   int  not null,
    bytes_out    int  not null default 0,
    ip           text not null default '',
    user_agent   text not null default '',
    email        text not null default '',       -- caller (when authed)
    owner_id     text not null default '',
    workspace_id text not null default '',
    source       text not null default '',        -- webhook source: meta|razorpay|shiprocket|...
    error        text not null default '',
    body         text                              -- webhook payload (capped, redacted); null for normal api
);
create index if not exists idx_request_logs_ts     on request_logs(ts desc);
create index if not exists idx_request_logs_status on request_logs(status);
create index if not exists idx_request_logs_kind   on request_logs(kind);

-- Stream 3: outbound third-party calls
create table if not exists outbound_logs (
    id          bigserial primary key,
    ts          timestamptz not null default now(),
    request_id  text not null default '',          -- correlates to the inbound request that triggered it
    provider    text not null,                     -- whatsapp|gemini|openai|razorpay|google_places|scrape|supabase
    host        text not null,
    method      text not null,
    path        text not null,
    status      int  not null default 0,
    latency_ms  int  not null,
    error       text not null default ''
);
create index if not exists idx_outbound_logs_ts       on outbound_logs(ts desc);
create index if not exists idx_outbound_logs_provider on outbound_logs(provider);

-- Stream 4: AI/LLM calls (per-call; complements aggregate bot_usage)
create table if not exists ai_call_logs (
    id            bigserial primary key,
    ts            timestamptz not null default now(),
    request_id    text not null default '',
    provider      text not null,                   -- gemini|openai
    model         text not null,
    purpose       text not null default '',         -- reply|generate_bot|generate_website|review_suggest|...
    bot_id        text not null default '',
    workspace_id  text not null default '',
    prompt_tokens int  not null default 0,          -- requires capturing the split (see B.6)
    output_tokens int  not null default 0,
    total_tokens  int  not null default 0,
    cost_micros   bigint not null default 0,        -- est. cost in micro-rupees (avoids float)
    latency_ms    int  not null,
    success       bool not null default true,
    error         text not null default ''
);
create index if not exists idx_ai_call_logs_ts    on ai_call_logs(ts desc);
create index if not exists idx_ai_call_logs_model on ai_call_logs(model);
```
(Optional `log_rollup_daily(day, kind, count, errors, tokens, cost_micros, ...)` for charts —
populated by a daily job; can be added in phase 2 if raw queries are fast enough at first.)

### B.4 Inbound capture (streams 1 & 2)
- New `internal/httpapi/requestlog.go` — `func (s *Server) requestLog(next http.Handler) http.Handler`.
  Wraps the `ResponseWriter` with `middleware.NewWrapResponseWriter` to capture status + bytes;
  times the call; reads `RequestID`, and (post-auth) `emailFromCtx`/`ownerFromCtx`/`workspaceFromCtx`.
- **Registration (two spots):**
  - Globally after `middleware.RequestID` (`webhook.go:85`) → covers `/webhook`, `/public`,
    `/healthz` (healthz excluded/flagged).
  - Inside `adminRoutes` after `requireAuth` (`admin.go:27`) → enriches `/api/*` rows with caller identity.
  - To avoid double-logging, the global middleware tags identity-less rows and the `/api`
    path is logged once at the authed layer (guard via a context flag).
- **Webhook bodies:** for `/webhook` and `/public/*/webhook` paths, tee the request body
  (read → cap 8 KB → redact → restore via `io.NopCloser`) so the handler still sees it.
  `source` derived from path (`meta`, `razorpay`, `shiprocket`, `nimbuspost`, `cashfree`).
- Push each row onto the async log channel; never block.

### B.5 Outbound capture (stream 3)
- New `internal/httplog/roundtripper.go` — a `http.RoundTripper` that wraps `http.DefaultTransport`,
  times `RoundTrip`, derives `provider` from host, and emits an `outbound_logs` row. Propagates
  `request_id` from context when present (so outbound correlates to the inbound request).
- Inject a shared client built in `cmd/server/main.go` into the constructors that currently
  build their own client: `whatsapp.NewClient`, `llm.NewGemini`×2, `llm.NewOpenAI`,
  `scrape`, `payment.NewRazorpay`, `reputation.NewPlaces`, `storage.NewSupabase`. Each already
  uses `http.NewRequestWithContext` + `client.Do`, so this is a mechanical constructor-arg add.
  (Per-package timeouts preserved by giving each its own `*http.Client{Timeout, Transport: shared}`.)

### B.6 AI/LLM capture (stream 4)
- Wrap `llm.Provider` in a logging decorator (`internal/llm/logging.go`) created in `main.go`,
  or record at each call site. The decorator records model, latency, success, tokens, cost,
  and `purpose`/`bot_id`/`workspace_id` passed via context.
- **Fix the token gaps found in research:**
  - Parse the prompt/output **split** (Gemini `usageMetadata.promptTokenCount` +
    `candidatesTokenCount`; OpenAI `usage.prompt_tokens` + `completion_tokens`) — today only
    the total is read.
  - Record AI calls that currently **discard** tokens (`generate_config.go:150`, website
    generation, public chat) so AI analytics are complete, not just chat replies.
- Cost via existing `CostPerMillionTokens` (`LLM_COST_PER_MTOK`), stored as `cost_micros`.
  Keeps existing `bot_usage` aggregate untouched (per-bot lifetime counter still works);
  `ai_call_logs` is the new per-call detail.

### B.7 Backend API + store
- `internal/bot/logs.go` — types + narrow `logStore` interface; `internal/bot/postgres.go` —
  `InsertRequestLogs([]RequestLog)`, `InsertOutboundLogs(...)`, `InsertAICallLogs(...)` (batch),
  plus query methods: `QueryRequestLogs(filter)`, `QueryOutboundLogs`, `QueryAICalls`, and
  aggregate `LogStats(window)` for charts (counts, error rate, failed count, tokens, cost,
  top endpoints, by-source). Filters: time range, status class, kind, provider, search.
- `internal/httpapi/platform_admin.go` — admin-gated routes:
  - `GET /api/admin/logs/requests`  (filter+paginate)
  - `GET /api/admin/logs/outbound`
  - `GET /api/admin/logs/ai`
  - `GET /api/admin/logs/stats`     (aggregates for the charts)

### B.8 Frontend — `web/app/admin/logs/page.tsx`
- Tabs: **Overview** (charts) · **API requests** · **Webhooks** · **Outbound** · **AI calls**.
- **Overview charts:** requests over time, error-rate %, failed-API count, AI calls + tokens
  + ₹ cost over time, top endpoints, requests by webhook source, outbound calls by provider.
  Lightweight charting (e.g. a small SVG/`recharts`-style component — pick one consistent with
  existing UI quality standard; no placeholder chip grids).
- **Tables:** filterable, paginated, with a detail drawer (full row incl. redacted webhook body).
- Time-range picker (1h / 24h / 7d / 30d); status filter; provider/source filter; search.
- `web/lib/api.ts` — `adminLogRequests`, `adminLogOutbound`, `adminLogAI`, `adminLogStats` + types.
- Add to `web/app/admin/layout.tsx` `TABS` and `Sidebar.tsx` Platform Admin section
  (`<SubNavItem href="/admin/logs" label="Logs & Analytics" />`).

---

## Files to touch (summary)
**Backend:** `migrations/0007_admin_tasks.sql`, `migrations/0008_logs.sql`;
`internal/bot/{admin_tasks.go, logs.go}`; `internal/bot/postgres.go` (+methods);
`internal/httpapi/{platform_admin.go, requestlog.go}`; `internal/httplog/roundtripper.go`;
`internal/llm/logging.go`; `cmd/server/main.go` (shared client + log writer wiring);
constructor signatures in `whatsapp`, `llm`, `scrape`, `payment`, `reputation`, `storage`.
**Frontend:** `web/lib/api.ts`; `web/app/admin/tasks/page.tsx`; `web/app/admin/logs/page.tsx`;
`web/app/admin/layout.tsx`; `web/components/Sidebar.tsx`.

## Verify
`go build ./... && go vet ./... && go test ./...`; `cd web && npm run build`. Manual: hit
endpoints + a test webhook, confirm rows appear, charts render, secrets are redacted, healthz
excluded, and request latency is unaffected (async writer).

## Build order (proposed)
1. **B.3 + B.4** — schema + inbound request/webhook logging (the core ask) + admin Logs page (tables).
2. **B.5** — shared RoundTripper + outbound logging.
3. **B.6** — AI/LLM per-call logging + token split fix.
4. **B.8 charts** — Overview analytics.
5. **Part A — Tasks** — table, seed, page (independent; can slot first if preferred).

## Decisions (signed off 2026-06-24)
- **D1 — Scope/order:** Tasks first, then Logs.
- **D2 — Retention:** 30-day raw prune + daily rollups for longer-window charts.
- **D3 — Webhook body:** store redacted raw payload, 8 KB cap, 30-day prune.
- **D4 — Tasks seed:** pre-seed the full extracted roadmap (idempotent, only when empty).

## Progress
- ✅ **Part A — Tasks: BUILT** (2026-06-24). `migrations/0007_admin_tasks.sql`;
  `internal/bot/admin_tasks.go` (type + CRUD + `SeedTasksIfEmpty` with the roadmap);
  `internal/httpapi/admin_tasks.go` (handlers) wired into `platformAdminRoutes`;
  seed call in `cmd/server/main.go`; `web/lib/api.ts` (methods + types);
  `web/app/admin/tasks/page.tsx` (theme-grouped board, status dropdowns, create/edit modal,
  filters, progress bars); nav added to admin `layout.tsx` TABS + `Sidebar.tsx`.
  `go build/vet/test` + `npm run build` all green.
- ✅ **Tasks UI redesigned** → interactive **React Flow** mind-map (theme nodes →
  sub-task nodes, status-coloured, notes on nodes, zoom/pan/minimap, on-canvas
  filters + legend, click-to-edit). `@xyflow/react`. Pushed `17c3c5e`.
- ✅ **Part B — Logs & Analytics: BUILT** (2026-06-24). Leaf `internal/obs`
  (RequestLog/OutboundLog/AICallLog, async batching `Writer`, outbound
  `RoundTripper`, ctx correlation + AI-meta helpers); `migrations/0008_logs.sql`
  (request_logs/outbound_logs/ai_call_logs); `internal/bot/logs.go` (batch insert
  + query + `LogStats` time-series/breakdowns + `PruneLogs`); `internal/llm/logging.go`
  (provider decorator → tokens+cost per call); `internal/httpapi/requestlog.go`
  (obsBase global + obsAPI identity-aware middleware, webhook body capture +
  secret redaction, 8 KB cap); `internal/httpapi/admin_logs.go` (+routes);
  `cmd/server/main.go` wires the RoundTripper onto http.DefaultTransport, builds
  the Writer (Postgres-only), wraps both LLM providers, runs the daily 30-day
  prune, and `srv.SetObsLog`. Frontend `/admin/logs` (Overview charts + API /
  Webhooks / Outbound / AI tables) + api client.
- ✅ **Admin restructure**: dedicated `AdminShell` (own left sidebar with a per-
  section icon + back-to-CRM), rendered via `Chrome` for `/admin*`; admin
  `layout.tsx` reduced to the is_admin gate; CRM `Sidebar` admin sub-section
  replaced by a single **Admin Panel** button that opens the panel in its own tab.
