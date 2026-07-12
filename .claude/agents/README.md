# SmartSeller agent team — how the "employees" work together

This folder defines a cross-functional team of specialist sub-agents. Each one is an "employee" with
its **own context window**, its **own role + rules**, and a **restricted tool set**. The main session
(the orchestrator) hires them per task and routes work between them. Because each agent reads heavily
in its *own* throwaway context and hands back only a tight summary, the orchestrator's context stays
clean — which is exactly how we avoid one overloaded agent dropping details and causing a blunder
before production.

> These agents are **role lenses over the same SOP**. The single source of truth for the rules,
> standards, and definition of done is **[`docs/reference/TEAM.md`](../../docs/reference/TEAM.md)** —
> agents reference it, they do not duplicate it. If the rules change, change them in TEAM.md.

## The roster

| Agent | Hat | Tools | Writes code? |
|---|---|---|---|
| **pm-tech-lead** | Product Manager + Tech Lead — scopes first, reviews last | read-only + web | no (directs) |
| **product-designer** | Visual-quality bar — design specs before frontend work, design QA after | read + bash + web (no edit) | no (specs) |
| **db-architect** | Schema, migrations, indexes, the customer spine, data-model health | read + write migrations | schema only |
| **backend-engineer** | Go `internal/*` / `cmd/*` — APIs, processor, stores, integrations | read + edit + bash | yes |
| **frontend-engineer** | Next.js `web/` + `site/` + storefront | read + edit + bash | yes |
| **code-reviewer** | Senior Reviewer (TEAM §6) — structure, placement, no AI slop, library discipline on every diff | read + bash (no edit) | no (reports) |
| **qa-blackbox** | Black-box behaviour testing from the outside, against the spec | read + bash (no edit) | no |
| **security-auditor** | Adversarial "how would I break this" on every new surface | read + bash (no edit) | no (reports) |

**Separation of duties is intentional:** the agents that *judge* the work (PM, designer, reviewer,
QA, security) cannot *edit* it. An independent reviewer is the whole point.

## The pipeline (the flow you described)

For a feature like **"build the Instagram pillar"**:

```
1. pm-tech-lead          scope → smallest lovable slice, sequenced, per-slice owner, hand-off order
        ↓
2. db-architect          if data is needed: design feasible tables/indexes + additive migration
        ↓
3. backend-engineer  ┐   build the Go side + the API contract   (db + backend often run first;
   frontend-engineer ┘   build the CRM screens against that contract   frontend can start once the contract is agreed)
        ↓
4. code-reviewer         structure & cleanliness gate on the full diff (TEAM §6): placement,
                         duplication, dead code, AI slop, library discipline — findings go back to
                         the owning engineer and are fixed BEFORE anything downstream runs
        ↓
5. security-auditor      adversarial pass on every new route/endpoint/secret/PII/payment surface
        ↓
6. qa-blackbox           black-box scenarios (real personas + traps), regressions, isolation
        ↓
7. pm-tech-lead          final review across ALL of the above → ship / fix-then-ship / block,
                         with named refinements back to each agent ("frontend improve X", "db add index Y")
        ↓
   orchestrator → report to you → you approve → commit
```

Steps can loop: if security or QA finds a blocker, it goes back to the owning engineer, then re-reviewed.
Independent steps run in **parallel** (e.g. backend + frontend once the contract is fixed) to save wall-clock.

## How to drive it

- **Easiest:** just tell the orchestrator the goal ("scope and build the Instagram DM auto-reply") and
  it will route through the pipeline, spawning agents and relaying each hand-off.
- **Direct:** ask for a specific hat — "have the security-auditor review the new `/public` routes", or
  "ask db-architect whether we can store Instagram threads on the spine."
- **Inspect/edit the team:** the `/agents` command lists and edits these definitions.

## Handoff contract

Every agent ends its turn with a structured hand-back (Done / what it needs from other agents / risks /
verdict). That block is what lets the orchestrator route the next step without re-deriving context.

## Complements the built-in skills (reuse before rebuild — R3)

- **`/code-review`** — diff-level BUG hunting; the **code-reviewer agent** owns structure/cleanliness.
  Run both on risky diffs — they catch different things.
- **`/security-review`** — pairs with the security-auditor on the pending diff.
- **`/verify`** and **`/run`** — drive the real app to confirm a change works.

## Standing production guardrails (every agent carries these)

- **⛔ Meta App Review is in flight** — no nav/route changes until it clears (`docs/plans/CRM_IA.md`
  stays parked). The reviewer's recorded walkthrough must keep matching the live app. (The
  light-theme default already shipped with founder approval, 2026-07-05 — that exception does not
  extend to nav/routes.)
- **The working tree is often shared with a parallel session** — engineers stage/commit **explicit
  file paths only**, never `git add -A`; agents reviewing diffs scope to the files named for their
  feature.
- **Never break the live bot** (`smartseller-assistant`), the storefronts, or the order/payment flow.
- **Never seed test data** into the live `smartseller.service@gmail.com` account — use the test account.
- Public endpoints need rate-limit + cap + kill switch; payments are server-authoritative; tenants are isolated.
