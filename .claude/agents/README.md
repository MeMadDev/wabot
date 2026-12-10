# SmartSeller agent team — how the "employees" work together

This folder defines the team of specialist sub-agents. Each has its own context window, its own
role and checklist, and a restricted tool set. The main session (the orchestrator) hires them per
ticket and routes work between them; it does not code features inline (`CLAUDE.md`, "Development
workflow").

## Where things live (one home per fact)

| What | Where |
|---|---|
| Role + checklist (stable) | `.claude/agents/<role>.md` (this folder) |
| Honesty, hand-back and shared-resource rules | `.claude/skills/team-protocol/SKILL.md` — preloaded into every agent (`skills:`) |
| A role's lessons (changing) | `.claude/agent-memory/<role>/MEMORY.md` — loaded by `memory: project` |
| Rules for a file type | `.claude/rules/{go,web,migrations,site-copy}.md` — load only when matching files are touched |
| Product and code facts | `docs/kb/` — start at `docs/kb/INDEX.md` |
| Engineering standards R1–R8 | `docs/reference/TEAM.md` |
| Routines | skills `operator-journey`, `retro`, `release-check`, `kb-update` in `.claude/skills/` |

## The roster

| Agent | Hat | Tools | Writes code? |
|---|---|---|---|
| **pm-tech-lead** | Product Manager + Tech Lead — scopes first, reviews last | read-only + web | no (directs) |
| **product-designer** | Visual-quality bar — specs before frontend work (owner AND operator screens), design review after | read + bash + web | no (specs) |
| **db-architect** | Schema, migrations, indexes, the customer spine | read + write migrations | schema only |
| **backend-engineer** | Go `internal/*` / `cmd/*` — APIs, processor, stores, integrations | read + edit + bash | yes |
| **frontend-engineer** | Next.js `web/` + `site/` + storefront | read + edit + bash | yes |
| **code-reviewer** | Senior Reviewer — structure, placement, no AI slop, library discipline on every diff | read + bash | no (reports) |
| **qa-blackbox** | Black-box testing of the running app: customer, owner and operator journeys | read + bash | no |
| **security-auditor** | Adversarial "how would I break this" on every new surface | read + bash | no (reports) |

**Separation of duties is intentional:** the agents that judge the work (PM, designer, reviewer,
QA, security) do not edit it. `memory: project` gives every agent write access so it can keep its
memory file; a judge writes nothing else.

**Ticket board:** `code-reviewer` runs as a review agent but is not yet in the ticket roster
(`internal/devflow/devflow.go` lists seven agents), so it cannot be a ticket `--from/--to`. Adding
it, and a `team-steward` agent, is Phase 2 of `docs/plans/TEAM_SYSTEM_PLAN.md`.

## The pipeline

```
1. pm-tech-lead          scope: smallest lovable slice, journey table (customer / owner / operator),
        ↓                owned files + acceptance checks per slice, hand-off order
2. product-designer      spec for every screen in the journeys, operator screens included
        ↓
3. db-architect          if data is needed: tables, indexes, an additive migration
        ↓
4. backend-engineer  ┐   Go side + the API contract          (parallel only when their owned-file
   frontend-engineer ┘   screens against that contract         lists do not overlap)
        ↓
5. code-reviewer         structure gate on the diff; findings go back to the owning engineer
        ↓
6. security-auditor      required when auth, payments, personal data or public routes are touched
        ↓
7. qa-blackbox           runs the app, walks all three journeys, one real cross-origin browser call
        ↓
8. pm-tech-lead          final review → ship / fix-then-ship / block
        ↓
   orchestrator          checks each report (team-protocol §7), commits explicit paths, pushes,
                         runs `release-check` after deploy, then `retro`
```

Steps loop: a blocker goes back to the owning engineer, then is re-reviewed.

## Hand-back contract

Every agent ends with the same four headings: **Did · Evidence · Not verified · Risks and
lessons** (`team-protocol` §2). A claim without output is "Not verified"; a check that could not
run is `BLOCKED`, never passed.

## How to drive it

- Tell the orchestrator the goal; it opens the development and tickets (`go run ./cmd/ticket …`)
  and routes the pipeline.
- Or ask for one hat: "have security-auditor review the new `/public` routes".
- `/agents` lists and edits these definitions.

## Built-in skills that complement the team

- `/code-review` hunts bugs in a diff; the **code-reviewer** agent owns structure. Run both on risky diffs.
- `/security-review` pairs with security-auditor on the pending diff.
- `/run` drives the real app to confirm a change works.
