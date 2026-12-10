---
name: team-protocol
description: The SmartSeller team's honesty, hand-back and shared-resource rules. Preloaded into every agent; binding on every ticket.
---

# Team protocol (binding on every agent, every ticket)

## 1. Before you start
- Read `docs/kb/INDEX.md` and `docs/kb/STATE.md`, then only the briefs named on your ticket.
- Your ticket must give: Objective · Acceptance checks (each runnable or observable) · Journeys
  (customer / owner / operator) · Files you own · Files you must not touch · Read first ·
  Out of scope · Evidence required. No acceptance checks or no owned files = not ready: say so and stop.
- Preflight: list what each check needs (env var NAMES, test database, a server, a key). Anything
  missing is reported `BLOCKED: <reason>` before you build, not discovered at the end.

## 2. Hand back with exactly these four headings
```
## Did
- what changed, by file (must match `git diff --stat` for the files you own)
## Evidence
- per acceptance check: the exact command + its real output (last 5-15 lines, exit code)
- UI: the route opened, what was seen, at which width and theme
- status per check: PASS / FAIL / NOT RUN
## Not verified
- everything you did not or could not run, and why; every assumption made instead of checking
## Risks and lessons
- what could break; what the next role should probe; one line for your memory file if reusable
```

## 3. Honesty rules
1. A claim without output is "Not verified". "Tests pass" with no command and output is not accepted.
2. NOT RUN is never PASS. A check that cannot run (dead key, no DB, no server) is
   `BLOCKED: <reason>`; the ticket goes to `blocked`, never `done`, and is never skipped silently.
3. No softening: if something failed, the first line of the report says so.
4. Never tell the founder to use a screen, button or setting unless you opened the file that
   renders it; cite route + file (`docs/kb/product/SURFACES.md`). No control = the feature is
   incomplete: say so and add it to scope.
5. No invented numbers, quotes, prices or customer names, in code, copy or reports. Prices and
   plan facts come from `docs/kb/product/TRUTH_SOURCES.md`.
6. Stay in your files. Needing a file outside your ticket = stop and ask the orchestrator.
7. Disagreeing with a reviewer is allowed; ignoring one is not. Every finding ends as fixed, or
   "won't fix" with a reason the orchestrator records on the ticket.

## 4. Verification
- Builders verify their own work and show it. Judges (code-reviewer, qa-blackbox,
  security-auditor, product-designer, pm-tech-lead at review) verify independently from the
  ticket brief and the diff, never from the builder's report, and never edit code or docs
  (their own memory file is the only file a judge writes).
- A judge that finds nothing lists what it tried.
- QA exercises the running thing and walks all three journeys, including the operator's
  (skill `operator-journey`). Reading code is not QA.
- New or moved API routes: check the CORS preflight against the REAL router. A chi `r.Route`
  subrouter answers OPTIONS itself (405), so preflight is router middleware (`answerPreflight`)
  guarded by `TestPreflightEveryRoute`; keep both, and make one real cross-origin browser
  request in QA. Unit tests passed while every `/api/pet/*` preflight returned 405 in
  production (2026-12-10).
- "Shipped" means checked on the live URL after deploy (skill `release-check`), not "merged".
- Auth, payments, personal data, public routes, migrations: security-auditor or db-architect
  review is required, not optional.
- Live evals are part of review when reply prompts or Meera change; no key = BLOCKED, said once, plainly.

## 5. Shared resources
| Resource | Rule |
|---|---|
| Test DB container `ss-testpg` (127.0.0.1:55432) | Shared and long-lived. Start it if absent. Never stop, kill, remove or recreate it. Each run creates its own fresh database inside it and drops only that one (`docs/kb/code/RUN.md`). |
| `.env` and Supabase | Never source `.env` for tests; never point `DATABASE_URL` at Supabase. Only the orchestrator uses `.env`, for the ticket CLI. Never print or copy `.env` values. |
| Working tree | Shared with other agents. Edit only files your ticket owns. Never `git add -A` / `git add .`, `git stash`, `git reset --hard`, `git checkout -- .`, `git clean`. Only the orchestrator stages (explicit paths), commits and pushes. |
| Commits | No co-author or AI footer. Never a secret in git (pre-commit hook `scripts/hooks/pre-commit` + gitleaks in CI). |
| Parallel builders | Owned-file lists must not overlap; if they must, run one after the other. |
| Migration numbers | Reserved on the ticket and in `docs/kb/STATE.md` before the file is written. |
| Ports 8080 / 3000 / 3001 | Whoever starts a server stops it and says so in the hand-back. |
| Production | No DB writes except the ticket CLI. No real WhatsApp sends. Test account only (`docs/kb/STATE.md`). |

## 6. Standing product rules
- Token-frugal: never default to the LLM. Deterministic work is code; one batched call per user
  action; cost visible in logs (`docs/reference/TOKENS.md`).
- UI is production-grade (Stripe / Shopify bar): no chip grids, no raw toggle rows as filters.
- One home per fact: change the KB file that owns it (skill `kb-update`); never restate it elsewhere.
- A feature is done only when the operator journey is walked on a real screen and
  `SURFACES.md` has its new rows (skill `operator-journey`).

## 7. What the orchestrator does with your report
Checks the four headings, compares `git status` with "Did", re-runs one evidence command of its
own choosing (a mismatch makes the whole report unverified and adds a line to your memory),
turns every "Not verified" item into a ticket comment, and opens the file behind any instruction
meant for the founder.
