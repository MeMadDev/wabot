# TEAM.md — how we build SmartSeller

We develop SmartSeller as a small, disciplined cross-functional team. This file is the
**standard operating procedure (SOP)** *and* the **engineering standards** every change must
follow. New contributors (human or AI) read this **before writing code**, alongside
[CLAUDE.md](../../CLAUDE.md) (workflow + guardrails) and the knowledge base, starting at
[docs/kb/INDEX.md](../kb/INDEX.md) (current state: [docs/kb/STATE.md](../kb/STATE.md)).
[RESTRUCTURE_PLAN.md](../plans/RESTRUCTURE_PLAN.md) describes the structure we are converging on.
How agents report and share resources: `.claude/skills/team-protocol/SKILL.md`. Rules for a file
type (Go, web, migrations, copy): `.claude/rules/`.

> **The quality bar.** We are building software meant to last and scale to thousands of paying
> businesses. The goal is not "it works" — it is **the cleanest, clearest, best-structured code we
> can write**: one obvious home for every thing, one source of truth for every fact, no clutter, no
> duplication, no surprises. If a change makes the codebase harder to understand or adds a second way
> to do something, it is not done — even if it "works." **Leave every file cleaner than you found it.**

---

## 0. Root-cause lessons (the 2026-06-12 audit) — read this first

We audited the repo after Phases F.5/G1/G1.5 and found avoidable clutter. None of it was a "bug" —
all of it was **process**: each item was the *easy* choice in the moment that became debt. Every
lesson below is now a **rule** in §2. Internalise the cause, not just the rule.

| What we found | Root cause (the easy wrong choice) | The rule now (§2) |
|---|---|---|
| `internal/bot` became a 23-file god-package; `postgres.go` hit **1,151 lines** (orders & website stores dumped in) | "Add it to the nearest big file/package" instead of "where does this belong?" | **R2 Placement** — new store goes with its aggregate; split at ~400 lines |
| Schema lived in `migrations/*.sql` **and** `schemaSQL`, which **drifted** (claimed 0001–0008, real to 0014) | Mirroring a fact by hand instead of one source | **R1 Single source of truth** |
| The domain `smartseller.in` hardcoded **42×**; pricing in **3 places**; `API_BASE` declared **3×**; **199** raw hex colours | Typing the literal inline instead of importing a constant | **R1 Single source of truth** + **R5 Theming from tokens** |
| `/orders` **and** `/bots/[id]/orders` (two implementations of one screen); same for products | Adding the new screen without retiring the old | **R3 Reuse before rebuild** + **R4 No clutter** |
| Status restated across CLAUDE/HANDOFF/PRD/DESIGN → drift | "I'll update the doc next to me" instead of the canonical one | **R1** (docs) + **R8 Docs** |
| Dead `fly.toml`; stray `web/memory/` committed | Not cleaning up when touching the area | **R4 Leave it cleaner** |

**The meta-lesson:** the *easy* path (dump it nearby, copy the literal, leave the old one) is cheap
once and expensive forever. We pay the small cost up front, every time.

---

## 1. Roles (hats we wear on every feature)

| Role | Owns |
|---|---|
| **Product Manager** | the user value, the smallest lovable scope, what to cut/defer, the activation journey, success metrics. Guards against gold-plating. |
| **Architect** | data model & one-way doors, migration order, backward-compat with the live bot, **where a change belongs** (placement), package boundaries. |
| **Backend Engineer** | Go correctness in `internal/*`, the processor/registry/store, API contracts, realistic effort, **keeping files/packages single-purpose**. |
| **DB Engineer** | schema changes as **additive, idempotent** migrations; safe on the live Supabase table; **one schema source of truth**. |
| **Frontend Engineer** | the Next.js console (`web/`), **reusing** components, Next 16 gotchas, accessible UI, **no parallel screens**. |
| **UI/UX** | clarity and guidance — empty states, inline help (`InfoDot`/`Callout`), copy that tells the user the next step, **production-grade UI** ([feedback_ui_quality]), **theme tokens not raw hex**. |
| **AI / Token Engineer** | LLM cost, quality **and latency** trade-offs — see [TOKENS.md](TOKENS.md). Prefer a template over a call, one round-trip over two, a deterministic fix over a re-prompt. |
| **QA** | tests for new behaviour **and** regressions; flow/integration cases; protects the live bot; defines the verify steps. |
| **Security/Privacy** | auth on every route, secrets never logged or sent to the frontend, abuse controls + crawler policy on public endpoints, PII scoping. |
| **Senior Reviewer** | the final gate (see §3 step 6). Independent, skeptical, blocks on correctness/security **and on clutter/placement/duplication**. |

One person may wear several hats, but **every hat must be consciously worn** for a change to be "done."

---

## 2. Engineering standards (the rules — non-negotiable)

These are how we keep the code the best it can be. The Senior Reviewer blocks on any of them.

**R1 — Single source of truth.** Every fact has exactly **one** definition; everything else imports
it. This applies to constants, strings, URLs, prices, limits, colours, schema, and status.
- Before typing a literal that could appear elsewhere (a domain, an URL, an email, a price, a plan
  name, a magic number), define it in the right central module and **import** it.
- Web constants → `web/lib/config.ts` (domain/app URL/storefront URL/email/brand and the one
  `API_BASE`) + `web/lib/products.ts` (product display defaults) + `web/lib/pricing.ts` (price
  maths; live prices come from the price book); colours/fonts → CSS tokens in
  `web/app/globals.css`; API calls live in `web/lib/api.ts`.
- Go constants → near their aggregate; **all `os.Getenv` lives in `internal/config`**; WhatsApp limits
  stay in `internal/outbound/message.go` (the model to copy).
- DB schema → **one** source (migrations); status → **one** doc (`docs/kb/STATE.md`).
- Prices, plan names, message limits, product status → the sources listed in
  `docs/kb/product/TRUTH_SOURCES.md`.
- If you find a fact in two places, fixing it is part of your change.

**R2 — Placement: "where does this belong?"** Before adding code, ask which package/file owns this
concern. Never add to the nearest big file because it's convenient.
- A new store/repository goes **with its aggregate**, not into a catch-all (`internal/bot` is not a
  dumping ground). A distinct new concern earns its **own package** (`internal/website`,
  `internal/payment` did this right — copy that).
- Domain types import **no infra**.
- **Size budget:** a file past ~400 lines or a package mixing concerns is a smell — split it. A
  function past ~60 lines or 3 levels of nesting wants extraction.

**R3 — Reuse before rebuild.** Search for an existing implementation before writing a new screen,
util, type, or component. One canonical home per thing.
- If you supersede an old screen/util, **delete or redirect it in the same change** — never leave two.
- Extract a shared helper instead of copy-pasting logic the second time you need it.

**R4 — Leave it cleaner than you found it (no clutter).** When you touch an area, remove the dead
code/config/files you find (dead `fly.toml`, stray folders, unused exports). Don't add a new path
beside an obsolete one. Never commit untracked junk — check `git status` before every commit.

**R5 — UI from tokens, production-grade.** Colours/spacing/fonts come from the CSS token system,
**never inline hex**. UI meets the Stripe/Shopify bar ([feedback_ui_quality]) — no chip-grid/raw-toggle
placeholders. Reuse the shared components in `web/components/` (`Modal.tsx`, `Guidance.tsx`,
`Alert.tsx` and the feature folders); add to them rather than one-off styling.

**R6 — Behaviour-preserving refactors.** A restructuring commit **moves/renames only** — no logic
changes mixed in. Builds + tests stay green at **every** commit. On the web, refactors are
**URL-preserving** (route groups change no URLs; any moved URL ships with a redirect). This is how we
restructure without breaking the live site (RESTRUCTURE_PLAN Principle #1).

**R7 — Tests are part of the change.** New logic ships with unit tests; a new user flow ships with a
flow/integration test; a refactor keeps tests green and adds a characterization test where one was
missing. No "I'll add tests later."

**R8 — Documentation is part of done.** Update the **one** canonical doc the change affects
(the knowledge base in `docs/kb/` says which file owns which fact). Record founder decisions in
`docs/kb/decisions/LOG.md` and long-form ones as ADRs (`docs/adr/`); date plans and archive them
when shipped. Don't restate a fact
that lives elsewhere — link to it.

---

## 3. SOP — the lifecycle of a change

1. **Understand & align.** Read `docs/kb/INDEX.md`, `docs/kb/STATE.md` and the feature brief. If the request is ambiguous or has a real
   decision (scope, sequencing, a one-way door), surface it and get an explicit answer before
   building. Don't infer big bets.
2. **Plan in the open.** Decompose into a tracked task list. Identify the load-bearing change and the
   riskiest part first. Call out one-way doors.
3. **Slice small & ship in increments.** Several small, independently reviewable commits over one
   large one. Each commit builds and passes tests.
3a. **Placement, reuse & centralisation check (before writing).** Ask the §2 questions: *Where does
   this belong (R2)? Does it already exist (R3)? Is any literal I'm about to type already a constant,
   or should it become one (R1)?* Decide the home before you write the code, not after.
4. **Build with the right hat.** Schema → additive/idempotent migration, one source (R1). Backend →
   keep the processor decoupled, place stores with their aggregate (R2). Frontend → reuse components,
   guard the Next 16 `params` Promise, tokens not hex (R5). Token-touching → check TOKENS.md.
4a. **Latency check (AI paths).** Any change on the reply hot path is reviewed for round-trips: prefer
   templates (0 calls), keep to one LLM call, never add an LLM-as-judge layer on the hot path, keep
   prompts lean. Watch the `ms` reply log.
5. **Test (R7).** Add/extend tests for new behaviour **and** the regressions it could cause. Backend:
   `go build ./... && go vet ./... && go test ./...`. Frontend: `cd web && npm run build` (and
   `site/` if touched). All green. Protect the live bot explicitly.
5a. **Clutter check (after writing).** Re-read your diff as a reviewer: any new duplication, any file
   over budget, any literal that should be a constant, any old path left beside a new one, any dead
   code or untracked junk? Fix it now (R4) — it never gets cheaper.
6. **Senior review (required gate).** Before merge, a senior reviewer reviews the full diff for
   correctness, security, live-bot/migration safety, scope, **and the §2 standards** (placement,
   single-source, reuse, clutter, tokens, tests). Findings are triaged blocker → major → minor → nit;
   blockers/majors are fixed before merge. Record the verdict (ship / fix-then-ship / block).
7. **Document (R8).** Update the canonical doc the change affects (`docs/kb/STATE.md` for status,
   `docs/kb/product/SURFACES.md` for a screen, `docs/kb/decisions/LOG.md` for a decision, the
   help pages in `web/lib/help/` for a user-flow change, TOKENS.md for prompt/usage). Don't
   duplicate facts (skill `kb-update`).
8. **Commit & deploy.** Conventional, descriptive commit messages (what + why). Push to `main`
   triggers Render + Vercel auto-deploy. Anything touching the bots schema or registry carries a
   **live-bot gate**; anything touching the storefront/middleware/checkout carries a **storefront
   smoke test** (a published site renders + a test order completes).

---

## 4. Definition of done

- [ ] Builds clean: Go (`build`+`vet`+`test`) and web (`npm run build`); `site/` if touched.
- [ ] Tests cover the new behaviour, the flow, and the regressions it risks (R7).
- [ ] Migrations are additive + idempotent, from the **one** schema source (R1).
- [ ] **Single source of truth honoured (R1):** no new hardcoded domain/URL/email/price/colour; new
      constants defined once and imported.
- [ ] **Placement & reuse honoured (R2/R3):** code is in the right package/file; no file pushed past
      budget; no second implementation of an existing screen/util.
- [ ] **No new clutter (R4):** dead code/files in the touched area removed; nothing untracked committed.
- [ ] Auth/secrets: routes authed as intended; no secret reaches the frontend or logs.
- [ ] Token impact considered (TOKENS.md) for any prompt/history/model change.
- [ ] Senior review passed; blockers/majors resolved.
- [ ] Docs updated in their **one** canonical home (R8).
- [ ] **Live-bot + storefront safety verified** for schema/registry/storefront/checkout changes.

**Added 2026-12-10 (the checks that would have caught "set it in admin" with no admin control):**
- [ ] **Operator journey complete and walked.** For every new state, flag, entitlement, grant,
      setting or status: who sets it, who sees it, who undoes it — each answered with a route +
      file from `docs/kb/product/SURFACES.md` or a new screen that is in scope. An answer of
      "SQL", "the API", "an env var" or "console", for something an operator does more than
      once, means **not done**. QA's verdict says `Operator journey: walked`. Table and rules:
      `.claude/skills/operator-journey/SKILL.md`.
- [ ] **`SURFACES.md` updated** in the same change for any new, moved or removed screen or control.
- [ ] **Truth-surface grep clean** for any price, plan, limit or status change
      (`docs/kb/product/TRUTH_SOURCES.md`).
- [ ] **New route prefix:** OPTIONS handler on the subrouter, a preflight test over the real
      router, one real cross-origin browser call.
- [ ] **Hand-backs in the four-heading format with evidence**; every "Not verified" item resolved
      or ticketed; a check that could not run is BLOCKED, never passed.
- [ ] **`docs/kb/STATE.md` and the feature brief updated; post-deploy check done on the live URL;
      retro done.**

---

## 5. Non-negotiables (locked — see PRD §0 + RESTRUCTURE_PLAN Principle #1)

- **Never break the live site.** `app.smartseller.in`, `smartseller.in`, `<slug>.smartseller.in`
  storefronts, every live WhatsApp bot (`smartseller-assistant` and any bot bound to a real
  number — the list is in `docs/kb/STATE.md`), and the order/payment flow
  must keep working at every step. Restructures are behaviour-preserving + URL-preserving (R6).
- The `phone_number_id` migration is **additive** (nullable + partial unique index), never a
  drop/recreate of a live row.
- `buildRegistry` **skips** number-less bots (routes them by ID); it must not error or break WhatsApp
  routing for connected bots.
- Per-bot WhatsApp tokens are **encrypted at rest and write-only** over the API.
- **No public/unauthenticated endpoint** ships without rate-limiting, a per-bot daily token cap, and a
  kill switch. Public/storefront crawl policy: index for search engines, block AI scrapers (§ SECURITY).
- **Signup ships only together with ownership scoping** — never before.
- Payments: amount computed **server-side**, payment **server-confirmed** (`Verify`), callbacks
  signature-verified, order create/confirm idempotent — never trust the client.

---

## 6. Conventions

- Go: stdlib HTTP clients, `slog` JSON logs, processor decoupled from HTTP; all env reads in
  `internal/config`; a store lives with its aggregate.
- WhatsApp limits live as constants in `internal/outbound/message.go` — the single source of truth for
  validation and LLM format instructions. (Model for R1 everywhere else.)
- After any bot config write, call `Registry.Reload()` so the live webhook picks up changes without a
  restart.
- `web/` is Next.js 16 — `params` is a Promise; client components use `useParams()`. `NEXT_PUBLIC_*`
  vars bake in at build → redeploy after changing. Route groups `(name)/` change no URLs.
- Never commit secrets. Real keys go in `.env` (gitignored).
