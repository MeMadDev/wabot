---
paths:
  - "internal/**"
  - "cmd/**"
---

# Go rules (`internal/**`, `cmd/**`)

- **Placement (R2):** a store lives with its aggregate; `internal/bot` is not a dumping ground. A
  new concern gets its own package (see `docs/kb/code/MAP.md`). Split a file past ~400 lines, a
  function past ~60 lines.
- **Single source (R1):** every `os.Getenv` goes through `internal/config`. WhatsApp limits stay
  in `internal/outbound/message.go`. "Is this product live?" is answered only by
  `products.Satisfies` (`internal/products/products.go`).
- **Routes:** workspace routes inside the `requireWorkspace` group (`internal/httpapi/admin.go`),
  admin under `platformAdminRoutes` (`internal/httpapi/platform_admin.go`), unauthenticated under
  `publicRoutes` (`internal/httpapi/public.go`) with rate limit + daily cap + kill switch.
  One handler per path (chi silently keeps the last).
- **CORS preflight:** a `r.Route("/x", …)` subrouter answers OPTIONS itself (405), so preflight is
  router middleware (`answerPreflight` in `cors.go`). Never replace it with `r.Options("/*")`;
  keep `TestPreflightEveryRoute` green. (Production bug 2026-12-10: all `/api/pet/*` preflights were 405.)
- **Detached work** goes through `internal/safego` (`s.goInbound` / `s.goBackground` in
  `internal/httpapi/background.go`); never a bare `go` statement.
- **Money** is integer paise in code and DB. Never raw paise in an LLM prompt: format to a rupee
  string in code first.
- **Platform prices** in bot or Meera copy come from `{{price.<sku>.<field>}}` tokens
  (`internal/bot/price_tokens.go`), never typed.
- **LLM:** everything through `llm.Provider`. Prefer a template (0 calls); at most one call on
  the reply path; never an LLM judge on the hot path; deterministic work is code
  (`docs/reference/TOKENS.md`).
- **After a bot-config write** call `Registry.Reload()`.
- **JSON:** every struct sent to the CRM has snake_case `json:"…"` tags.
- **Logs:** `slog` JSON; never a token, key or `DATABASE_URL`.
- **Dependencies:** stdlib HTTP clients, no vendor SDKs; a new `go.mod` dependency is a flagged decision.
- **Webhook → processor → send** is the product: changes there keep
  `internal/httpapi/webhook_e2e_test.go` green.
- **Tests (R7):** new logic ships with a unit test; DB-gated tests run against your own database
  in `ss-testpg` (`docs/kb/code/RUN.md`), never Supabase, never with `.env` sourced.
- **Schema** changes are db-architect's (rule `migrations.md`), not improvised in a handler change.
