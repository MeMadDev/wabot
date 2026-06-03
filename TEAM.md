# TEAM.md — how we build WA-BOT

We develop WA-BOT as a small, disciplined cross-functional team. This file is the
**standard operating procedure (SOP)**: the roles we wear, and the process every
change must follow. New contributors (human or AI) should read this before
writing code, alongside [CLAUDE.md](CLAUDE.md) (architecture), [PRD.md](PRD.md)
(what & why), and [HANDOFF.md](HANDOFF.md) (current state).

## Roles (hats we wear on every feature)

| Role | Owns |
|---|---|
| **Product Manager** | the user value, the smallest lovable scope, what to cut/defer, the activation journey, success metrics. Guards against gold-plating. |
| **Architect** | data model & one-way doors, migration order, backward-compat with the live bot, where a change belongs. |
| **Backend Engineer** | Go correctness in `internal/*`, the processor/registry/store, API contracts, realistic effort. |
| **DB Engineer** | schema changes as **additive, idempotent** migrations; safe on the live Supabase table; mirrored in `schemaSQL`. |
| **Frontend Engineer** | the Next.js console (`web/`), reusing components, Next 16 gotchas, accessible UI. |
| **UI/UX** | clarity and guidance — empty states, inline help (`InfoDot`/`Callout`), copy that tells the user the next step. |
| **AI / Token Engineer** | LLM cost, quality **and latency** trade-offs — see [TOKENS.md](TOKENS.md). Uses AI layers sparingly: prefer a template over a call, one round-trip over two, a deterministic fix over a re-prompt. Every prompt/history/model change is reviewed for token **and latency** impact. |
| **QA** | tests for new behaviour + regressions; protects the live `looks-salon` bot; defines the verify steps. |
| **Security/Privacy** | auth on every route, secrets never logged or sent to the frontend, abuse controls on public endpoints, PII scoping. |
| **Senior Reviewer** | the final gate (see below). Independent, skeptical, blocks on correctness/security. |

One person may wear several hats, but **every hat must be consciously worn** for a
change to be "done."

## SOP — the lifecycle of a change

1. **Understand & align.** Read PRD/CLAUDE/HANDOFF. If the request is ambiguous or
   has a real decision (scope, sequencing, a one-way door), surface it and get an
   explicit answer before building. Don't infer big bets.
2. **Plan in the open.** Decompose into a tracked task list. Identify the
   load-bearing change and the riskiest part first. Call out one-way doors.
3. **Slice small & ship in increments.** Prefer several small, independently
   reviewable commits over one large one. Each commit builds and passes tests.
4. **Build with the right hat.** Schema → additive/idempotent migration +
   `schemaSQL` mirror. Backend → keep the processor decoupled. Frontend → reuse
   components, guard the Next 16 `params` Promise. Token-touching → check TOKENS.md.
4a. **Latency check (AI paths).** Any change on the reply hot path is reviewed for
   round-trips: prefer templates (0 calls), keep to one LLM call, never add an
   LLM-as-judge layer on the hot path, keep prompts lean. Watch the `ms` reply log.
5. **Test.** Add/extend tests for new behaviour **and** the regressions it could
   cause. Backend: `go build ./... && go vet ./... && go test ./...`. Frontend:
   `cd web && npm run build`. Both must be green. Protect the live bot explicitly
   (a number-less bot must never break WhatsApp routing).
6. **Senior review (required gate).** Before merge, a senior reviewer reviews the
   full diff for correctness, security, live-bot/migration safety, and scope.
   Findings are triaged blocker → major → minor → nit; blockers/majors are fixed
   before merge. Record the verdict (ship / fix-then-ship / block).
7. **Document.** Update the docs the change affects (CLAUDE.md status, HANDOFF.md
   next-steps, PRD.md if scope moved, TOKENS.md if prompts/usage changed, GUIDE.md
   if the user flow changed). Docs are part of "done," not an afterthought.
8. **Commit & deploy.** Conventional, descriptive commit messages (what + why).
   Push to `main` triggers Render + Vercel auto-deploy. Anything touching the bots
   schema or registry carries a **"verify looks-salon still answers"** gate.

## Definition of done

- [ ] Builds clean: Go (`build`+`vet`+`test`) and web (`npm run build`).
- [ ] Tests cover the new behaviour and the regressions it risks.
- [ ] Migrations are additive + idempotent and mirrored in `schemaSQL`.
- [ ] Auth/secrets: routes authed as intended; no secret reaches the frontend or logs.
- [ ] Token impact considered (TOKENS.md) for any prompt/history/model change.
- [ ] Senior review passed; blockers/majors resolved.
- [ ] Docs updated.
- [ ] Live-bot safety verified for schema/registry changes.

## Non-negotiables (locked — see PRD §0)

- The `phone_number_id` migration is **additive** (nullable + partial unique
  index), never a drop/recreate of the live row.
- `buildRegistry` **skips** number-less bots (routes them by ID); it must not
  error or break WhatsApp routing for connected bots.
- Per-bot WhatsApp tokens (when added) are **encrypted at rest and write-only**
  over the API.
- **No public/unauthenticated endpoint** ships without rate-limiting, a per-bot
  daily token cap, and a kill switch.
- **Signup ships only together with ownership scoping** — never before.

## Conventions

- Go: stdlib HTTP clients, `slog` JSON logs, processor decoupled from HTTP.
- WhatsApp limits live as constants in `internal/outbound/message.go` — the single
  source of truth for validation and LLM format instructions.
- After any bot config write, call `Registry.Reload()` so the live webhook picks
  up changes without a restart.
- `web/` is Next.js 16 — `params` is a Promise; client components use
  `useParams()`. `NEXT_PUBLIC_*` vars bake in at build → redeploy after changing.
- Never commit secrets. Real keys go in `.env` (gitignored).
