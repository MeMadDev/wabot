---
name: retro
description: The 10-minute after-ship routine. Run by the orchestrator when a development is marked done, and immediately after any founder correction. Produces at most three routed lessons.
---

# Retro (10 minutes)

## Inputs
Ticket comments (`go run ./cmd/ticket list --dev <slug>`), review findings, every "Not verified"
item, anything the founder caught, rework loops.

## Steps
1. Write at most THREE lessons. For each: what happened · why the system allowed it · the
   smallest change that prevents it.
2. Route each lesson to exactly one place:

| Kind of lesson | Goes to |
|---|---|
| Can be a test, script, CI check or hook | build that (a dev-flow ticket); no memo |
| A product or code fact was missing or wrong | the KB file that owns it (skill `kb-update`) |
| One role's habit | `.claude/agent-memory/<role>/MEMORY.md`, one line: `date · lesson · evidence · status` |
| Everyone's habit | `.claude/skills/team-protocol/SKILL.md` (rare; needs founder OK; cap 90 lines) |
| A founder decision | `docs/kb/decisions/LOG.md` (append one line, with "supersedes") |

3. Rewrite `docs/kb/STATE.md` (never append): live / in flight / blocked / follow-ups / migration numbers.
4. Update the feature brief in `docs/kb/features/` and its `verified:` date.
5. If the plan in `docs/plans/` is fully shipped, move it to `docs/archive/` and fix links to it.

## Rules
- A lesson seen twice is promoted into the role's checklist or a rule; a lesson that became a
  test or hook is deleted from memory. Memory files cap at 100 lines: one in, one out.
- No blame, no essays. If there are no lessons, write "No lessons" and what was checked.
- Report the retro to the founder in four lines: shipped · lessons · where each went · open follow-ups.
