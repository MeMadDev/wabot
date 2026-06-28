# ADMIN_FEATURES.md — Admin Panel: Tasks + Logs & Analytics (with Ask-AI)

Reference for the **admin-only** features added in June 2026. For the original design
rationale and decisions see [ADMIN_TASKS_LOGGING_PLAN.md](../plans/ADMIN_TASKS_LOGGING_PLAN.md).

These features are **platform-admin only** and **Postgres-only** (they return a graceful
`503` in file mode). They never affect normal users or the public surface.

---

## 0. Access & the dedicated Admin Panel

- Admin = the Supabase JWT claim `app_metadata.role == "admin"` (no email allowlist). Enforced
  server-side by `requirePlatformAdmin` on every `/api/admin/*` route. UI gating is convenience;
  the API is the real gate.
- The admin area is its **own panel** with a dedicated left sidebar (`AdminShell`) — separate
  from the CRM. In the main CRM sidebar an admin sees a single **“Admin Panel”** button that
  opens the panel **in a new browser tab**.
- Admin sidebar sections: Overview · Users · Workspaces · Bots · **Tasks** · **Logs & Analytics**
  · Pricing · Reviews · Back to CRM.

---

## 1. Tasks — roadmap board

A board to track all upcoming work (development, integration, UI/UX, partnership, marketing,
infra) in one place, so nothing slips.

**What you can do**
- Group work by **theme** (parent) → **sub-tasks** (one level of nesting).
- Per task: title, note/description, **category**, **status** (backlog · to-do · in-progress ·
  blocked · done), **priority** (p0/p1/p2/medium/low), **source doc**, **due date**.
- Inline status change, progress bars per theme, create/edit modal, filter by category/status,
  search.
- **Pre-seeded** on first boot with the roadmap distilled from the plan docs (Meta Tech Provider,
  payments/delivery partnerships, Instagram, marketing, security/restructure, infra). Seeding is
  idempotent — it only runs when the table is empty, so it never clobbers your edits.

**Where**: Admin Panel → **Tasks** (`/admin/tasks`).

---

## 2. Logs & Analytics — observability

Full visibility into everything flowing through the backend, with charts and an AI assistant.

### 2.1 What is captured (four streams)

| Stream | What it records |
|---|---|
| **Inbound API** | every `/api/*` request — method, path, status, latency, bytes, caller email/owner/workspace, IP, user-agent, **request body**, **response body** |
| **Webhooks** | every `/webhook` (Meta) + payment/delivery webhooks — source, status, **the payload they sent us** |
| **Outbound** | every third-party call (WhatsApp, Gemini/OpenAI, Razorpay/Cashfree, Shiprocket/NimbusPost, Google, Supabase) — provider, status, latency, **request + response bodies** |
| **AI calls** | every LLM call — model, purpose, tokens, estimated ₹ cost, latency, success |

### 2.2 The tabs

- **Ask AI** (default) — a chat assistant over your logs (see §3).
- **Overview** — headline cards (requests, error rate, outbound calls, AI calls/tokens/cost),
  hourly charts (requests + errors, AI tokens), and top breakdowns (paths, providers, webhook
  sources, AI models). Time range: 1h / 24h / 7d / 30d.
- **API · Webhooks · Outbound · AI calls** — filterable tables (errors-only toggle, search).
  Click any row to expand a detail drawer showing **Request body / Response body / Error**.

### 2.3 Body capture

- Request **and** response bodies are stored for inbound and outbound calls.
- **Redacted** — values of sensitive JSON keys (token, secret, password, signature, api-key,
  authorization) are masked before storage.
- **Capped at 8 KB** each (the full body is still read/forwarded; only the stored copy is
  truncated). **Binary** content (images, multipart uploads, octet-stream, pdf, zip) is skipped.
- Toggle with env **`LOG_CAPTURE_BODIES`** (default on; set `0` to disable).

### 2.4 Performance — never blocks a request

Logging is fully **async**, so DB writes never affect API response time:

```
request handler ──(non-blocking enqueue)──▶ buffered channel (queue)
                                                  │
                        single background goroutine (consumer)
                                                  │
                            batched INSERTs (every 1s or 200 rows) ──▶ Postgres
```

- The enqueue is a non-blocking channel send; if the buffer is full it **drops** the row (and
  counts it) rather than waiting.
- Redaction + the actual insert run in the **background consumer**, not on the request path. The
  hot path only reads the body, truncates to 8 KB, and enqueues.

### 2.5 Retention

- Raw rows are pruned to **30 days** (prune runs on boot, then daily). Healthz keep-alive pings
  are excluded; 100% of errors are kept.

---

## 3. Ask-AI — ask your logs in plain English

A chat board where the admin asks natural-language questions (text **or 🎤 voice**) and gets a
plain-language answer computed from the logs.

### 3.1 Examples

- “How many users visited the website in the last 24 hours?”
- “How many WhatsApp messages did we send today? How many were template messages?”
- “How many payment API calls today, and how many succeeded?”
- “How many times was the admin panel opened today?”
- “How many AI calls and tokens did we use today, and the cost?”
- “Show the journey of the most active user today.” → narrates the ordered sequence of actions.

### 3.2 How it works (and why it’s safe)

1. The LLM is given a system prompt that teaches it the **product + log schema + how common
   questions map** onto the tables (admin opens, storefront views, payments, WhatsApp sends, AI
   usage, per-user journeys ordered by time).
2. It produces **one PostgreSQL `SELECT`**, which is validated: SELECT-only, **only the three log
   tables**, no DML/DDL, no system/sensitive objects, and a bounded `LIMIT`.
3. The query runs in a **READ ONLY transaction with a 5-second statement timeout**.
4. A second LLM pass **narrates** the result conversationally.

The UI is a centered chat board: user/assistant bubbles, typing indicator, suggestion chips,
auto-scroll, an inline result table, and a collapsible “View SQL”. The mic listens continuously
for ~20 s (click again to stop).

### 3.3 Good to know

- **“Errors”** means HTTP `status >= 400` (and `success = false` for AI calls) — matching the
  Overview’s error-rate card. The `error` text column is only set for a few special cases, so it
  is **not** used for counting failures.
- If you don’t give a timeframe, it defaults to the **last 24 hours** to match the Overview.
- **“Admin panel opened”** is measured via the `/api/admin/me` call each admin page makes —
  CRM/admin page views are served by Vercel and don’t hit the Go backend, so that’s the real
  signal we can see.

---

## 4. Schema (migrations)

| Migration | Adds |
|---|---|
| `0007_admin_tasks.sql` | `admin_tasks` (id, parent_id, title, detail, category, status, priority, source_doc, sort_order, due_date, timestamps) |
| `0008_logs.sql` | `request_logs`, `outbound_logs`, `ai_call_logs` |
| `0009_log_bodies.sql` | `request_logs.response_body`, `outbound_logs.request_body`, `outbound_logs.response_body` |

All migrations are idempotent (`create … if not exists` / `add column if not exists`) and run on
boot via `PostgresStore.Migrate`.

---

## 5. API endpoints (all under `/api/admin`, platform-admin only)

**Tasks**
- `GET    /tasks` · `POST /tasks` · `PUT /tasks/{id}` · `DELETE /tasks/{id}`

**Logs** (tables are paginated — `page` 1-based + `page_size` 1–200, default 25; responses
return `{ rows, total }`)
- `GET  /logs/stats?hours=24` — Overview aggregates (headline counts, hourly series, breakdowns)
- `GET  /logs/requests?kind=api|webhook&status=2xx|3xx|4xx|5xx|error&q=&page=&page_size=`
- `GET  /logs/outbound?provider=&status=&page=&page_size=`
- `GET  /logs/ai?success=ok|fail&page=&page_size=`
- `POST /logs/ask` — `{ "question": "…", "history": [...] }` → `{ answer, sql, result }`

---

## 6. Environment variables

| Var | Default | Purpose |
|---|---|---|
| `LOG_CAPTURE_BODIES` | on (`!= "0"`) | store request/response bodies (redacted, capped) |
| `LLM_COST_PER_MTOK` | 15.0 | ₹ per 1M tokens, used for AI cost estimates |

The Ask-AI feature uses the server’s configured LLM provider (Gemini/OpenAI); no extra config.

---

## 7. Code map

**Backend**
- `internal/obs/` — leaf observability package: log record types, async batching `Writer`,
  outbound `RoundTripper` (installed on `http.DefaultTransport`), body redact/cap helpers,
  context correlation helpers.
- `internal/bot/admin_tasks.go` — task type, CRUD, roadmap seed.
- `internal/bot/logs.go` — batch inserts, queries, `LogStats`, `RunReadOnlyLogQuery`, prune.
- `internal/llm/logging.go` — provider decorator that records token/cost per call.
- `internal/httpapi/requestlog.go` — inbound request/response logging middleware.
- `internal/httpapi/admin_tasks.go`, `admin_logs.go`, `admin_logs_ask.go` — handlers.
- `cmd/server/main.go` — wires the RoundTripper, async writer, provider decorators, daily prune.

**Frontend**
- `web/components/AdminShell.tsx` — the dedicated admin panel sidebar/shell.
- `web/app/admin/tasks/page.tsx` — Tasks board.
- `web/app/admin/logs/page.tsx` — Logs & Analytics + the Ask-AI chat board.
- `web/lib/api.ts` — admin task + log API client methods and types.

---

## 8. Limitations / notes

- Postgres-only (no-op in file mode).
- Template-vs-text WhatsApp sends **are** distinguishable now (we store the outbound request
  body); they were not before body capture.
- Bodies are capped at 8 KB and redacted — large payloads are truncated in storage.
- The Ask-AI assistant can only see what flows through the **backend**; pure client-side/Vercel
  page views aren’t logged.

---

## 9. Verify

```bash
go build ./... && go vet ./... && go test ./...   # backend
cd web && npm run build                            # frontend
```

Then, on a Postgres-backed instance: open **Admin Panel → Logs & Analytics**, click around the
app to generate traffic, refresh, and try an Ask-AI question.
