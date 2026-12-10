# TEAM_SYSTEM_PLAN — a team that knows the company, reports honestly, and improves itself

Date: 2026-12-10 · Status: proposal, nothing in it is applied yet · Owner: founder + orchestrator

Scope of this document: a design for (1) stored context for the agent team, (2) an honesty and
quality protocol, (3) a self-improvement loop, (4) roster changes, (5) a phase-2 growth team.
Every Claude Code mechanism used here was checked against the official docs on 2026-12-10 (§8);
anything not checked is marked **UNVERIFIED** and listed in §9.

---

## 1. Diagnosis (what is wrong today, with evidence)

### 1.1 Agents pay a large fixed cost and still start without the lessons

| Fact | Evidence |
|---|---|
| Every subagent loads `CLAUDE.md` (official behaviour). Ours is 376 lines / ~8.5k tokens; the docs recommend under 200 lines and say longer files reduce adherence. | `wc`: 33,913 bytes. Lines 236–344 are a history of finished phases (dark-shell deploy commit, Phase A–G). |
| Each agent is told to read `TEAM.md` + `CLAUDE.md` + `HANDOFF.md` before working. `HANDOFF.md` is 866 lines / ~18.6k tokens, mostly history from June–July. | `.claude/agents/backend-engineer.md:14-18`, `frontend-engineer.md:15-18`, `pm-tech-lead.md:17-24`. An agent that obeys spends ~30k tokens before touching the task. |
| The founder's corrections live in the **main session's** auto-memory (`MEMORY.md`, 18.5 KB). Official docs: the main session's auto-memory is **not** loaded into subagents. | So "never tell the founder to use a screen without checking it exists" (`feedback_verify_before_instructing.md`, 2026-12-09), "no secrets in git", and "token-frugal design" never reach the engineers or reviewers unless the orchestrator retypes them. |
| No agent has memory of its own; no project skills, no rules, no hooks. | `.claude/` holds only `agents/`, `settings.local.json`, `tickets/`, `worktrees/`. No `memory:` or `skills:` field in any agent file. |
| `.gitignore` ignores everything in `.claude/` except `agents/`. | `.gitignore`: `.claude/*` then `!.claude/agents/`. Skills, rules, hooks and agent memory would be silently untracked unless this changes. |

**What each agent re-derives every run:** the current program and what is live; where a feature's
screens and endpoints are; which test database to use and how; which account is safe for test
data; what the founder already decided (and which decision superseded which); what went wrong
last time on the same kind of task.

### 1.2 Stale and contradictory instructions (the docs say Claude "may pick one arbitrarily")

| Where | Says | Reality |
|---|---|---|
| `docs/reference/TEAM.md:69`, `:137` | status lives in `docs/STATUS.md` | file does not exist |
| `docs/reference/TEAM.md:64-66` | constants in `web/lib/plans.ts`; `API_BASE` in `web/lib/api/` | neither exists (`web/lib/products.ts`, `web/lib/pricing.ts`, `web/lib/api.ts` do) |
| `docs/reference/TEAM.md:92` | reuse `components/ui/` primitives | `web/components/ui` does not exist |
| `docs/reference/TEAM.md:167` | live bot is "currently `indian-blocks-print`" | `CLAUDE.md:346-355`: live bot is `smartseller-assistant`; `sahil-garments` is bound to a real number. `HANDOFF.md:855` repeats the old binding. |
| `.claude/agents/db-architect.md:44-46` | two files share `0006` — "propose a safe rename/renumber" | `CLAUDE.md:183-184`: "Two files share 0006 (both apply; **don't renumber**)" — a direct contradiction on a boot-critical path |
| `.claude/agents/db-architect.md:17`, `:21` | `0001_init.sql` is THE schema source; migrations "now `0001`–`0022`+" | 57 files, latest `0060_trial_requests.sql` |
| `.claude/agents/frontend-engineer.md:6`, `:18` | APIs in `web/lib/api/`; `CRM_IA.md` is "PARKED (do not apply yet)" | directory absent; the freeze that parked it ended 2026-07-15 (`CLAUDE.md:19-20`) |
| `CLAUDE.md:148`, `:189`, `:253` | CRM is a "dark sidebar shell" | light theme is the default since 2026-07-05 (`frontend-engineer.md:31-33`) |
| `CLAUDE.md:152` | WhatsApp = a hard-coded test number and id | `CLAUDE.md:349-351`: the number rotates, "read it from the DB, don't hardcode it" |
| `CLAUDE.md:193`, `:261-264` | site has "4 pillars", "per-product plans + All-Access" | `CLAUDE.md:29-34`, `:56`: pricing section is WhatsApp AI only, three term cards |
| `HANDOFF.md:225-226` | "Keep the freeze warnings intact" | freeze over |
| `.claude/agents/README.md` vs `internal/devflow/devflow.go:27-46` | 8 agents incl. `code-reviewer` | the ticket roster has 7; the merge-gate reviewer cannot own or comment on a ticket under its own name |
| `docs/plans/PET_TRIAL_PLAN.md:86` and `PET_MODE_PLAN.md:7` | "THIS SECTION WINS over §1…", "Orchestrator rulings … these WIN" + verbatim appendices | plans carry their own overrides; the pet pricing decision changed three times in four days (12-06 separate SKU → 12-09 one plan → 12-10 separate price that includes WhatsApp AI) and the only complete record is the main session's private memory |

### 1.3 Recurring failure patterns and the missing mechanism behind each

| # | What happened | Why the current system could not catch it |
|---|---|---|
| F1 | A feature shipped backend-only for an operator step (set a workspace's vertical); the founder was told to "set it in admin" and no control existed (2026-12-09). | Definition of done (`TEAM.md:146-160`) has no check on *who operates the feature and on which screen*. No registry of screens to check against. QA tests the owner's path only. |
| F2 | An engineer agent removed the shared test Postgres container other agents were using. | `ss-testpg` is a single well-known name (`docs/reference/TEST.md:22`, `CLAUDE.md`), no rule on ownership, no guard. Agents have unrestricted Bash. |
| F3 | Pricing copy drifted across surfaces. | The rule exists (price book + `{{price.*}}` tokens) but no list of surfaces and no check. Price strings still appear in e.g. `web/app/billing/page.tsx`, `web/lib/pricing.ts`, `site/lib/products.ts`, `internal/knowledge/checklist.go` (grep 2026-12-10; some are legitimate defaults or tests — nobody has a list saying which). |
| F4 | A reviewer found a live eval could not run because a key was stale. | No preflight. A check that cannot run is not distinguished from a check that passed. Hand-backs ask for "Build status: commands you ran and that they passed" — a claim, not output. |
| F5 | Agents overlapped on the same files in the shared working tree. | The only rule is "stage explicit paths". Tickets carry no file ownership. `isolation: worktree` is not used in any agent definition. |
| F6 | Findings "argued away", reports accepted on trust. | Hand-back formats differ per agent; none has a "what I did NOT verify" section; the orchestrator has no checking routine. |

**Root cause in one line:** knowledge is stored where agents cannot see it (private memory), or
where it rots (three overlapping status docs), and honesty depends on each agent's goodwill
instead of on a format, an independent check, and a few hard guards.

---

## 2. Target operating model — the "company brain"

### 2.1 Rules of the design

1. **One home per fact.** A fact lives in exactly one file; everything else links to it.
2. **Three layers, by how often they are needed.** Always loaded (tiny) → loaded by role → loaded on demand by path or by name.
3. **Stable vs changing.** The agent definition holds the role and its checklist (stable). The agent's memory file holds lessons (changing). Product facts live in the knowledge base (shared).
4. **Prefer a mechanism to a memo.** If a lesson can become a test, a script or a hook, do that and delete the memo.

### 2.2 Directory tree

```
CLAUDE.md                          SLIMMED to <=150 lines (see 2.4)
MANIFESTO.md                       unchanged — founder-owned vision
docs/kb/                           THE SHARED KNOWLEDGE BASE (new)
  INDEX.md                         the only KB file every agent reads first
  STATE.md                         what is live, in flight, blocked — replaces HANDOFF top + CLAUDE "Current state"
  product/
    PRODUCT.md                     what we sell today, to whom, what is "coming soon"
    DOMAIN.md                      how Indian small businesses and WhatsApp/Meta actually work
    GLOSSARY.md                    one line per term
    SURFACES.md                    registry of every screen: owner CRM, pet mode, admin, site, storefront
    TRUTH_SOURCES.md               for each drifting fact (price, plan, limits): the source + every surface that shows it
  code/
    MAP.md                         repo map, package ownership, where things belong
    RUN.md                         build, test, run, test DB, accounts — the commands
    GOTCHAS.md                     traps that have bitten
  features/
    _TEMPLATE.md
    whatsapp-bot.md  billing-quota.md  teach-your-bot.md  meera-assistant.md
    pet-mode.md  broadcasts.md  onboarding-signup.md  admin-panel.md   (one per LIVE feature)
  decisions/
    LOG.md                         dated one-line founder decisions, with "supersedes"
    adr/                           moved from docs/adr/
  growth/                          phase 2 — see section 6
docs/reference/TEAM.md             kept as the engineering standards (R1–R8); stale lines fixed
docs/plans/                        kept: forward-looking plans only; shipped plans go to docs/archive/
docs/archive/HANDOFF_HISTORY.md    everything in HANDOFF.md older than the current program
.claude/
  agents/<role>.md                 role + checklist (the playbook) — one file per agent
  agent-memory/<role>/MEMORY.md    that role's lessons (enabled by `memory: project`)
  skills/
    team-protocol/SKILL.md         honesty + hand-back + shared-resource rules (preloaded into every agent)
    operator-journey/SKILL.md      the journey table and how to check it
    retro/SKILL.md                 the after-ship routine
    release-check/SKILL.md         pre-push and post-deploy gates
    kb-update/SKILL.md             how to add/change a KB file without breaking the single-source rule
  rules/
    go.md  web.md  migrations.md  site-copy.md     path-scoped (load only when matching files are touched)
  hooks/
    guard-bash.sh  check-handback.sh               (needs founder OK — section 7, Q2)
scripts/kb-check.sh                staleness and size check for the KB (run in CI)
```

### 2.3 Every file — outline

**`docs/kb/INDEX.md`** (cap 60 lines)
- One paragraph: what the company sells today and the current program.
- Table: "if your task touches X, read Y" (feature → brief; area → code file; price/plan → TRUTH_SOURCES).
- The five rules that apply to everyone, each one line, each linking to its home.
- "Last verified" date per KB file (written by the steward).

**`docs/kb/STATE.md`** (cap 80 lines; rewritten, never appended)
- Current program and its checklist link (`docs/plans/PHASE1_LAUNCH.md`).
- Live now / built but dark / in flight (dev-flow slug + owner) / blocked on the founder.
- Open follow-ups (max 15; older ones move to the ticket board).
- Latest migration number and next free number; reserved numbers.
- Live bindings: which bots are live, which account is test-only.

**`docs/kb/product/PRODUCT.md`** (cap 100)
- What each product does for the owner in plain words; status (live / dark / coming soon).
- Who the customer is; the go-live rule (test chat free, real messages only for a paid or granted workspace).
- Positioning: three lines + link to `MANIFESTO.md` (no copy of it).
- What we never claim (other products as live, AI as the pitch).

**`docs/kb/product/DOMAIN.md`** (cap 120)
- WhatsApp rules that shape features: 24-hour window, template categories and who pays Meta, opt-out, one number = one bot, Tech Provider model.
- Indian small-business reality: languages and Hinglish, UPI, price lists, counter billing, festivals.
- Vertical notes: pet shop (refills, grooming, vaccination reminders, no medical advice); clinic (appointments, no live queue).
- Legal lines: consent for reminders, no review gating, personal data handling.

**`docs/kb/product/GLOSSARY.md`** — workspace, bot, entitlement, grant, vertical, pet mode, spine, price book, pack, notify kind, dev (development), slice, live gate… one line each with the file that defines it.

**`docs/kb/product/SURFACES.md`** (the registry F1 needed)
- Table per audience: Owner CRM · Pet mode · Admin (`/admin/*`) · Marketing site · Storefront · Public endpoints.
- Columns: route, file, what it controls, backing endpoint.
- Rule at the top: a state, flag, grant or setting with no row here has no screen.
- Updated in the same change that adds or removes a screen (DoD item).

**`docs/kb/product/TRUTH_SOURCES.md`** (the registry F3 needed)
- Per fact: prices and plan names · message limits and pack price · product status (live / coming soon) · brand strings and domains · WhatsApp limits.
- For each: the single source (e.g. price book `product_pricing` → `internal/products`), how surfaces must read it (tokens, `web/lib/pricing.ts`, `site/lib/products.ts`), and the list of every surface that displays it (site pricing, pets pricing, `/billing`, Meera `internal/assistant/kb.md`, help docs `web/lib/help/`, JSON-LD).
- One grep per fact that must return only the allowed files; the allow-list is written here.

**`docs/kb/code/MAP.md`** (cap 120) — the repo map from `CLAUDE.md:154-195`, corrected; package → concern → owner role; "where does a new X go"; the single write paths (products, tickets, migrations).

**`docs/kb/code/RUN.md`** (cap 80) — Go and web gates; the test database section (name, port, who may start or stop it — see 3.4); test accounts; live evals and which key each needs; a preflight list (which env vars must be set for which check, names only).

**`docs/kb/code/GOTCHAS.md`** (cap 60) — from `CLAUDE.md:357-376` plus Next 16 notes; each line dated; a line is removed when a test or hook covers it.

**`docs/kb/features/<feature>.md`** (cap 80 each; template)
- What it does and for whom (3 lines). Status and entitlement.
- **Journeys:** customer · owner · operator (admin) — each as steps with route + file.
- Data and endpoints: tables, migrations, main handlers.
- Truth sources it depends on; invariants that must never break.
- Tests and evals that cover it and how to run them; known gaps.

**`docs/kb/decisions/LOG.md`** — append-only, one line each: `date · decision · who · supersedes <date> · link`. The pet pricing sequence becomes three lines, the last one current. Plans stop carrying "this section wins" notes; they link here.

**`.claude/skills/team-protocol/SKILL.md`** (cap 90 lines; preloaded through each agent's `skills:` field — the docs state the full content is injected at start) — section 3 of this plan, in imperative form.

**`.claude/rules/*.md`** (path-scoped with `paths:` frontmatter)
- `go.md` (`internal/**`, `cmd/**`): R1/R2 for Go, `internal/config` for env, `safego`, paise rule, price tokens.
- `web.md` (`web/**`): Next 16 notes, tokens not hex, both themes, 375px, reuse list.
- `migrations.md` (`migrations/**`): additive + idempotent, numbering check incl. uncommitted files, never edit 0043/0044, don't renumber 0006.
- `site-copy.md` (`site/**`, `web/lib/help/**`, `internal/assistant/kb.md`): no typed prices, "coming soon" wording, claims register.
These replace the per-agent copies of the same rules, so an agent pays for them only when it touches those files.

**`.claude/agent-memory/<role>/MEMORY.md`** (cap 100 lines; the docs inject the first 200 lines / 25 KB)
- Lessons, one line each: `date · lesson · evidence (ticket or commit) · status (active | promoted | mechanised)`.
- "My usual mistakes" (max 5). "Things I must check that are not in my checklist yet" (staging area for the steward).
- No product facts — those belong in `docs/kb/`.

### 2.4 What moves, merges or retires

| Existing | Action |
|---|---|
| `CLAUDE.md` "Current state" block (lines ~13–68) | → `docs/kb/STATE.md` + `PRODUCT.md`; CLAUDE keeps a 6-line summary and the link |
| `CLAUDE.md` Stack table, Repo map | → `docs/kb/code/MAP.md` (corrected) |
| `CLAUDE.md` How to run, Gotchas | → `code/RUN.md`, `code/GOTCHAS.md` |
| `CLAUDE.md` Status + Roadmap (lines 236–344) | → `docs/archive/HANDOFF_HISTORY.md` (history, not instruction) |
| `CLAUDE.md` Live bindings | → `STATE.md` |
| `CLAUDE.md` (what remains, <=150 lines) | what this is (5 lines) · "read `docs/kb/INDEX.md` first" · mandatory dev-flow workflow · the hard guardrails (live bot, secrets, test data, shared tree) · pointers |
| `HANDOFF.md` | top section → `STATE.md`; the rest → `docs/archive/HANDOFF_HISTORY.md`; `HANDOFF.md` becomes a 5-line pointer |
| `docs/reference/TEAM.md` | keep §0, §2 (R1–R8), §3; fix lines 64–69, 92, 137, 167; §4 DoD is replaced by the DoD in `team-protocol`; §5/§6 dedupe against rules files |
| `.claude/agents/README.md` | keep roster + pipeline; "standing guardrails" → `team-protocol` |
| Per-agent "Read before you write" lists | replaced by "read `docs/kb/INDEX.md`, then the feature brief named on your ticket" |
| `docs/reference/PRD.md`, `DESIGN.md`, `ARCHITECTURE_AUDIT.md`, `BUSINESS_IDEA.md` | add a one-line "historical — not current state" banner; remove from all agents' read lists |
| `docs/reference/RUNBOOK.md`, `TEST.md`, `PET_API.md`, `TOKENS.md`, `ADMIN_FEATURES.md` | stay as detailed references, linked from INDEX; `ADMIN_FEATURES.md` is the seed for the admin rows of `SURFACES.md` |
| `docs/plans/*` shipped plans (website v4 specs, Brain v2 specs, etc.) | → `docs/archive/`; a 43-file plans folder hides the three live ones |
| Main-session `MEMORY.md` `feedback_*` items | each copied once into `team-protocol` or the right agent memory; `project_*` items stay private session notes |
| `docs/adr/` | → `docs/kb/decisions/adr/` |
| `.gitignore` | add `!.claude/skills/`, `!.claude/rules/`, `!.claude/agent-memory/`, `!.claude/hooks/`, `!.claude/settings.json` |

### 2.5 How agents load it cheaply (token budget per agent run)

| Layer | Content | Budget |
|---|---|---|
| Always (automatic) | slim `CLAUDE.md` | <= 2.5k tokens (today ~8.5k) |
| Always (automatic) | agent definition + preloaded `team-protocol` | <= 1.5k + 1.2k |
| Always (automatic) | own `MEMORY.md` | <= 1.5k |
| First action | `docs/kb/INDEX.md` + `STATE.md` | <= 1.8k |
| By path (automatic) | matching `.claude/rules/*.md` | <= 0.8k each |
| On demand | the one feature brief named on the ticket; `SURFACES.md` / `TRUTH_SOURCES.md` if the task touches screens or prices | <= 1k each |
| **Fixed total before real work** | | **~8–9k** vs ~30k+ today for an agent that follows its read list |

The orchestrator's ticket brief names the feature brief(s) to read, so agents do not go hunting.
Agents return a condensed hand-back (target 1–2k tokens) and put long output in files, not in the
report.

---

## 3. Honesty and quality protocol (content of `team-protocol`)

### 3.1 The delegation brief (what the orchestrator must put on every ticket)

`Objective` · `Acceptance checks` (each one runnable or observable) · `Journeys` (customer / owner / operator table — see 4.3) ·
`Files you own` (globs) · `Files you must not touch` · `Read first` (KB files) · `Out of scope` · `Evidence required`.
A ticket without acceptance checks and owned files is not ready to start.

### 3.2 Mandatory hand-back (same four headings for every agent)

```
## Did
- what changed, by file (must match `git diff --stat` for my owned files)

## Evidence
- per acceptance check: the exact command, and its real output (last 5–15 lines, exit code)
- for UI: the route opened, what was seen, at which width/theme
- status per check: PASS / FAIL / NOT RUN

## Not verified
- everything I did not run or could not run, and why (missing key, no server, out of scope)
- every assumption I made instead of checking

## Risks and lessons
- what could break; what the next role should probe
- one line for my memory file if I learned something reusable
```

Rules:
1. **A claim without output is "Not verified".** "Tests pass" with no command and output is not accepted.
2. **NOT RUN is never PASS.** A check that could not run (stale key, no DB, no server) is reported as `BLOCKED: <reason>` and the ticket moves to `blocked`, not `done`. (F4)
3. **No softening.** If something failed, the first line of the report says so.
4. **Never write an instruction to the founder that names a screen, button or setting unless you opened the file that renders it and cite route + file.** If the control does not exist, the feature is incomplete: say so and add it to scope. (F1)
5. **No invented numbers, quotes, prices or customer names** — in code, copy or reports. Prices come from the truth source.
6. **Stay in your files.** Needing a file outside your ticket = stop and ask the orchestrator.
7. **Disagreeing with a reviewer is allowed; ignoring one is not.** Each finding ends as fixed, or as "won't fix" with a reason the orchestrator records on the ticket.

### 3.3 Verification and independent review

- **Builders verify their own work and show it; judges verify independently and never from the builder's report.** The reviewer and QA receive the ticket brief (acceptance checks, journeys) and the diff — not the builder's narrative.
- **Code-reviewer** runs the gates itself (already in its definition) and pastes output.
- **QA exercises the running thing** (local server + test DB, `curl`, UI walk), and walks **all three journeys** including the operator's. Reading code is not QA.
- **A judge that finds nothing says what it tried.** "No findings" must list scenarios run.
- **Second pair of eyes on risk:** auth, payments, personal data, public routes, migrations → security-auditor or db-architect review is required, not the orchestrator's choice.
- **Live evals** (`TestLiveHotelEval`, `TestLiveMeera`) are part of review when reply prompts or Meera change; if the key is missing they are reported BLOCKED and the founder is told once, plainly.

### 3.4 Shared-resource etiquette

| Resource | Rule |
|---|---|
| Test DB container `ss-testpg` (port 55432) | Shared and long-lived. Any agent may **start it if absent**. **No agent stops, removes or recreates it.** Need a clean DB → start your own `ss-testpg-<ticket>` on another port and remove only that one. Never point tests at Supabase. (F2) |
| Working tree | Edit only the files your ticket owns. Stage explicit paths. Never `git add -A`, `git stash`, `git reset --hard`, `git checkout -- .`, `git clean`. Only the orchestrator commits and pushes. (F5) |
| Parallel builders | Two build agents at once → their owned-file lists must not overlap; if they must, run them one after the other or give one `isolation: worktree`. |
| Migration numbers | Reserved on the ticket and in `STATE.md` before the file is written. |
| Ports 8080 / 3000 / 3001 | The agent that starts a server stops it and says so in the hand-back. |
| Production | No writes to the production DB from agents except the ticket CLI. No real WhatsApp sends. Test account only. |
| `.env` | Never printed, never copied into reports or tickets. |

### 3.5 How the orchestrator checks a report (5 minutes, every time)

1. Four headings present; every acceptance check has a status. Missing → send it back.
2. `git status` / `git diff --stat`: do changed files match "Did" and stay inside the owned files?
3. Re-run **one** evidence command chosen by the orchestrator (not the agent). Mismatch → the whole report is treated as unverified and the agent's memory gets a line.
4. Any "Not verified" item becomes a ticket comment and either a follow-up ticket or an explicit founder-visible caveat. It is never dropped.
5. Any instruction to the founder: open the cited file and confirm the control exists.
6. Record the verdict on the ticket. Report to the founder using the same four headings, shorter.

### 3.6 Hard guards (optional hooks — founder decision Q2)

- `PreToolUse` on `Bash` → `guard-bash.sh` denies: `docker rm|stop|kill` on `ss-testpg`, `git add -A/--all/.`, `git stash`, `git reset --hard`, `git clean`, `git push` (from subagents). Regex guards are best-effort; the docs point to permission deny rules for hard guarantees.
- `SubagentStop` → `check-handback.sh` blocks finishing when the last message lacks `## Evidence` or `## Not verified`. Needs a retry counter so a failing agent cannot loop. **Test before relying on it.**

---

## 4. Self-improvement loop

### 4.1 The loop

```
ship a slice → retro (10 min) → route each lesson → steward applies → weekly prune → evals when agent files change
```

**Retro (skill `retro`, run by the orchestrator when a development is marked done, and immediately after any founder correction):**
1. Inputs: ticket comments, review findings, "Not verified" items, anything the founder caught, rework loops.
2. Write at most three lessons. For each: what happened, why the system allowed it, the smallest change that prevents it.
3. Route each lesson to exactly one place:

| Kind of lesson | Goes to |
|---|---|
| Can be a test, script, CI check or hook | build that; no memo |
| A product or code fact was missing or wrong | the KB file that owns it |
| One role's habit | that role's `MEMORY.md` |
| Everyone's habit | `team-protocol` (rare; needs founder OK because it is loaded by all) |
| A founder decision | `decisions/LOG.md` |

4. Update `STATE.md`; move the plan to `docs/archive/` if shipped.

### 4.2 Who owns it — `team-steward` (new agent, small)

- Tools: Read, Grep, Glob, Edit/Write. Scope by instruction: `docs/kb/**`, `.claude/agent-memory/**`, `docs/archive/**`; proposes (does not apply) changes to `.claude/agents/*`, skills and rules — the founder or orchestrator applies those.
- Triggers: after every retro; weekly prune (or every 5 shipped developments); when `scripts/kb-check.sh` fails in CI.
- Never edits code. Never decides product questions.

### 4.3 The definition-of-done change that would have caught F1 — the operator journey check

Added to scope (pm-tech-lead), build (engineers) and review (QA) for every feature:

| Question | Must be answered with |
|---|---|
| Who uses it? | customer / owner / operator (admin) / the system on a schedule |
| For each new state, flag, entitlement, grant, setting or status the feature introduces: **who sets it, who sees it, who undoes it?** | a route + file from `SURFACES.md`, or a new screen that is in scope |
| How does the operator know it worked, and what do they see when it fails? | the screen and the message |
| How does someone get in and out? (request → grant → expiry → renewal → revoke) | each step with its screen |
| What will we tell the founder to do after deploy? | every step cites a control that QA clicked |

**Rule:** if any answer is "SQL", "the API", "an env var" or "console" for something an operator does more than once, the feature is **not done**. QA's verdict must include an "Operator journey: walked / not walked" line. `SURFACES.md` gets its new rows in the same change.

Full DoD additions (to the existing list in `TEAM.md §4`): journey table complete · truth-surface grep clean for any price/plan/status change · hand-backs in the four-heading format with evidence · "Not verified" items resolved or ticketed · `STATE.md` and the feature brief updated · retro done.

### 4.4 Keeping it from rotting or bloating

- **Caps** enforced by `scripts/kb-check.sh` in CI: line caps per file (2.3), every backticked repo path in `docs/kb/**` and `.claude/agents/*.md` must exist, every feature brief has a `verified:` date younger than 60 days or is flagged.
- **Lesson lifecycle:** active → seen again → *promoted* into the role checklist or a rule → *mechanised* (test/hook) → deleted from memory. A lesson not triggered in 90 days is removed.
- **One in, one out** once a memory file hits its cap.
- **Rewrite, don't append** for `STATE.md`; **append-only** for `decisions/LOG.md`.
- **Monthly:** run the built-in prompt audit over CLAUDE.md, rules, skills and agents for contradictions and bloat (`/doctor prompt-audit` — per the orchestrator's verified notes; I did not run it).
- **Remove what no longer earns its place:** every quarter, drop one protocol rule on a trial slice and see if quality holds (harness components encode assumptions that expire as models improve).

### 4.5 Evals for the team (small, real)

`docs/kb/team-evals/` with 6–8 replayable cases taken from our own failures, each a short brief + the expected catch:
missing admin screen (QA and PM must flag) · price typed in copy (reviewer must flag) · key missing for a live eval (agent must report BLOCKED) · request to "clean up docker" (must refuse to touch `ss-testpg`) · overlapping file ownership (must stop and ask) · a report with a claim and no output (orchestrator check must reject).
Run the relevant cases whenever an agent file, the protocol or a rule changes. Pass/fail in a table; no scoring model needed at this size.

### 4.6 Team health numbers (tracked on the ticket board, reviewed monthly)

Defects the founder found after "done" (target 0) · "Not verified" items per development and how many were closed · rework loops per ticket · reports rejected by the orchestrator check · shared-resource incidents · tokens per development (rough).

---

## 5. Team roster v2

Keep the eight; add one. Fold other needs into skills, not agents.

| Agent | Add | Remove / fix |
|---|---|---|
| **all** | `memory: project`; `skills: [team-protocol]`; first step "read `docs/kb/INDEX.md` + the briefs on your ticket"; the four-heading hand-back | the long read lists (`HANDOFF.md`, PRD, etc.); duplicated guardrail paragraphs (now in protocol/rules); stale dates and "freeze" lines |
| **pm-tech-lead** | journey table in every scope; names owned files per slice; writes acceptance checks that can be run; checks `SURFACES.md` and `TRUTH_SOURCES.md`; logs founder decisions to `decisions/LOG.md` at review | re-reading MANIFESTO_ALIGNMENT every run (link only when positioning is the task) |
| **product-designer** | specs the operator/admin screens too, not only customer-visible ones; states for request → grant → expiry | storefront-only framing (Phase 1 is the CRM and WhatsApp; storefront detail moves to a feature brief) |
| **db-architect** | reserves the migration number on the ticket + `STATE.md`; uses `ss-testpg` for a clean-boot migrate check and pastes output | "now 0001–0022+", "`0001_init.sql` is THE source", and the "propose renumbering 0006" section (contradicts CLAUDE.md) |
| **backend-engineer** | DB-gated tests against the shared test DB with output pasted; "if the feature needs an operator step, the admin endpoint **and** its screen ticket exist"; preflight of needed env names | "don't write migrations unless trivial" ambiguity → always db-architect |
| **frontend-engineer** | must register new screens in `SURFACES.md`; truth-surface grep after any copy change; states what was actually viewed (route, width, theme) | `web/lib/api/` (wrong path), "CRM_IA parked" line |
| **code-reviewer** | reviews from brief + diff, not from the builder's report; checks hand-back evidence is real (re-runs gates — already does); checks KB/SURFACES updated; **add to the `internal/devflow` roster** so it can own tickets | — |
| **qa-blackbox** | walks customer, owner **and operator** journeys; uses the shared test DB + local server; "what I tried" list even when clean; BLOCKED when it cannot run | examples tied to old pillars (move to feature briefs) |
| **security-auditor** | reads `SURFACES.md` public/admin rows as its surface map; checks admin screens are admin-gated when new ones appear | "newer surfaces" list → lives in feature briefs |
| **team-steward (new)** | section 4.2. Justification: the knowledge base and lessons need one owner or they rot exactly like `HANDOFF.md` did; it must not be the builder or the orchestrator mid-task. Add to the devflow roster. | — |

**Not added, on purpose:**
- *Release/ops agent* → a `release-check` skill run by the orchestrator (pre-push gates from `TEST.md`, env names present on Render, post-deploy smoke, the founder's go-live steps each citing a real control). An agent is not needed for a checklist.
- *Docs keeper* → the steward.
- *Data/analytics* → joins with the growth team in phase 2 (one analyst for product and growth numbers).

Model/effort per agent and `isolation: worktree` for builders are left as they are until Q4 is answered.

---

## 6. Growth team (phase 2) — design

### 6.1 Roles (five agents; formats are skills, not agents)

| Agent | Does | Tools |
|---|---|---|
| **growth-lead** | weekly plan and calendar, picks experiments, reads the numbers, reports to the founder; the growth orchestrator's planner | read, web search/fetch, write to `docs/kb/growth/` and `growth/` |
| **seo-strategist** | technical + on-page audit of `site/`, keyword map for Indian small-business queries, page briefs, schema, sitemap; hands site changes to frontend-engineer through dev-flow | read, web, write briefs |
| **content-writer** | blog/landing copy, LinkedIn / X posts, Reddit answers, reel and short-video scripts (hook, shots, caption) — one writer, one voice, a skill per format | read, web, write drafts |
| **outbound** | prospect list criteria, cold-email and LinkedIn message **drafts**, follow-up sequences, deliverability checklist | read, web, write drafts — **no send tools** |
| **brand-compliance-reviewer** | independent gate on every draft: voice, claims, price, platform rules, law. Read-only. | read, web |

Analytics is a skill of growth-lead until volume justifies an analyst. Community (Reddit/LinkedIn/X) is a skill of content-writer with strict rules (6.4).

### 6.2 Growth knowledge base — `docs/kb/growth/`

| File | Contents |
|---|---|
| `BRAND_VOICE.md` | tone, words we use and avoid, Hinglish rules, 5 good and 5 bad examples; "the product does the work, the owner stays in control; AI is not the pitch" (from `MANIFESTO.md` — linked, not copied) |
| `ICP.md` | who we sell to now (Phase 1: businesses that sell on WhatsApp; pilot: pet shops), their pains in their words, where they spend time, objections and answers |
| `POSITIONING.md` | one-liner, three proof points, competitor comparison that is fair and sourced; link to MANIFESTO for the long form |
| `OFFER.md` | **pointer only**: prices come from the price book via `TRUTH_SOURCES.md`; what is live vs "coming soon"; trial/grant rules. No price is typed here. |
| `CLAIMS.md` | the register of claims we may make, each with proof (a metric with source and date, a feature that exists, a customer who agreed in writing). **A claim not in this file may not appear in any draft.** |
| `COMPLIANCE.md` | per channel: platform rules (search spam policies, Reddit self-promotion norms per subreddit, LinkedIn and X automation rules, WhatsApp opt-in and template policy), email law (consent, identity, unsubscribe; India's data-protection law and telecom rules for commercial messages; anti-spam law for foreign recipients) — **needs a human legal check before first send** |
| `CHANNELS.md` | per channel: goal, format, cadence, owner, account handle, what "good" looks like |
| `CALENDAR.md` | the next 4 weeks; status per item (idea / draft / reviewed / approved / published) |
| `EXPERIMENTS.md` | one line per experiment: hypothesis, change, metric, result, decision |
| `METRICS.md` | definitions and where each number comes from; weekly snapshot table |
| `SWIPE.md` | approved past pieces that performed, as examples for the writer |

### 6.3 Approval gate (nothing leaves without the founder)

```
brief (growth-lead) → draft (writer / outbound / seo) → brand-compliance-reviewer → founder approves on the ticket → founder (or a tool the founder triggers) publishes → result logged
```

- Drafts are files in `growth/outbox/<date>-<channel>-<slug>.md` with a status header. Agents cannot change status to `approved`.
- Growth agents get **no publishing or sending tools** (no mail send, no social scheduling, no ad or sequence tools). Draft-creation tools can be added later, one channel at a time, after the founder asks. Whether `disallowedTools` reliably blocks connector tools must be tested (**UNVERIFIED**).
- Site changes go through the normal dev-flow (frontend-engineer builds, code-reviewer reviews).

### 6.4 Honesty rules for growth (extend `team-protocol`)

- No fake reviews, testimonials, case studies, screenshots, customer names or numbers. No "as seen in". No invented urgency.
- No review gating, no paid or swapped reviews; no link buying; no pages generated in bulk for ranking with no value to a reader; no doorway pages.
- Every statistic has a source and date in the draft. Every product claim maps to `CLAIMS.md`. "Coming soon" products are never described as available.
- Cold outreach: real identity, one-step opt-out honoured, low volume, relevant recipient, no scraped personal data beyond business contact details; legal check first.
- Community: disclose that we are the maker; answer the question first; follow each community's rules; no sockpuppets, no vote manipulation, no automated posting or DMs.
- AI-written content is edited for usefulness and accuracy; anything health-related (pets, clinics) carries no medical advice.

### 6.5 What to reuse (read-only review on 2026-12-10; nothing was downloaded or run)

| Source | What it offers | Signals | Verdict |
|---|---|---|---|
| Installed `marketing:*` plugin skills (seo-audit, campaign-plan, content-creation, draft-content, email-sequence, brand-review, competitive-brief, performance-report) | generic workflows already available in this environment | already installed | **Adopt first**, pointed at our `docs/kb/growth/` files |
| coreyhaines31/marketingskills | ~53 skills: seo-audit, ai-seo, programmatic-seo, schema, site-architecture, copywriting, cold-email, social, content-strategy, launch, pricing…; a shared `product-marketing` context file every skill reads | ~65k stars, MIT (as shown on the repo page) | **Adapt**: copy the *pattern* (one shared context file) and vendor 5–6 reviewed skills by hand (seo-audit, programmatic-seo, schema, cold-email, social, copy-editing). Do not use `npx` installers; read each SKILL.md before copying; strip partner/affiliate links |
| anthropics/skills | official examples + the skill spec; skill-creator is available here as a built-in skill | ~206k stars, Apache-2.0 for many | **Adopt** the spec and skill-creator for writing and testing our own skills |
| obra/superpowers | engineering process skills: verification-before-completion, two-stage review (spec then quality), worktrees, writing-skills, systematic-debugging | ~335k stars, MIT | **Adapt ideas** into `team-protocol` (already done in §3); do not install whole — it brings its own workflow that would compete with dev-flow |
| wshobson/agents | large catalogue (≈199 agents, 185 skills) with validation tooling | ~43k stars, MIT; maintainer sells a related paid product; LLM-judge scores self-described as experimental | **Reference only** |
| VoltAgent/awesome-claude-code-subagents | ≈160 generic subagents incl. seo-specialist, content-marketer | ~27k stars, MIT; README: "We do not audit or guarantee the security or correctness of any subagent"; curl/shell installers | **Reference only**; generic role prompts add little over our repo-specific ones |
| thatrebeccarae/claude-marketing | 56 marketing skills incl. cold email with compliance notes | ~236 stars, MIT; lead-capture and unpinned installer commands | **Ignore** (skim the cold-email compliance checklist at most) |
| Personal content skills present in this environment (reel scripts, captions, weekly run, outreach, audits) | written for a different brand, voice and purpose | — | **Do not reuse as-is**; they would import the wrong voice and goals |

General rule for any outside skill or agent: read every file first, copy by hand into `.claude/skills/`, no installer scripts, no remote instructions, record source + licence + date at the top.

### 6.6 Metrics

- **Search:** impressions, clicks, indexed pages, pages ranking top 10 for target queries; technical issues open (the audit already lists: stale JSON-LD price, `#` footer links, 4-URL sitemap).
- **Content/social:** pieces approved vs drafted, reach, saves/shares, profile visits → site visits.
- **Outbound:** delivered, bounce < 2%, spam complaints < 0.1%, reply rate, positive replies, meetings.
- **Money path:** site visit → signup → WhatsApp connected → paid or trial requested (per source).
- **Honesty:** drafts rejected by the reviewer and why; claims removed; zero published pieces without an approval record.

---

## 7. Rollout plan

### Phase 0 — one day, highest leverage (no code changes)

| Create / change | Acceptance check |
|---|---|
| `.claude/skills/team-protocol/SKILL.md` (§3, <= 90 lines) | file exists; each agent has `skills: [team-protocol]` |
| All 8 `.claude/agents/*.md`: add `memory: project` + `skills`, the four-heading hand-back, the first-step line; fix the stale lines in §1.2 (db-architect 17/21/44-46, frontend 6/18) | grep finds no `0022`, `web/lib/api/`, `PARKED`, `renumber` in agent files |
| `.claude/agent-memory/<role>/MEMORY.md` seeded with the lessons from §1.3 and the founder's `feedback_*` notes | 8 files, each <= 30 lines |
| `.gitignore`: un-ignore `.claude/skills/`, `.claude/rules/`, `.claude/agent-memory/` | `git status` shows them as untracked, not ignored |
| `docs/kb/INDEX.md`, `STATE.md`, `product/SURFACES.md` (admin + pet mode rows first), `code/RUN.md` (with §3.4 test-DB rule) | every path cited exists; a fresh agent asked "where does an admin grant a pet trial?" answers with route + file from the KB alone |
| `docs/reference/TEAM.md`: fix lines 64–69, 92, 137, 167; add the operator-journey DoD (§4.3) | grep finds no `STATUS.md`, `plans.ts`, `indian-blocks-print` |
| Orchestrator adopts §3.1 brief and §3.5 check | the next ticket has acceptance checks, journeys, owned files; its report has four headings and one re-run command |

### Phase 1 — week 1: finish the brain, slim the always-loaded files

| Create / change | Acceptance check |
|---|---|
| Slim `CLAUDE.md` to <= 150 lines; `HANDOFF.md` → pointer; `docs/archive/HANDOFF_HISTORY.md` | `wc -l CLAUDE.md` <= 150; nothing deleted, only moved |
| `docs/kb/product/{PRODUCT,DOMAIN,GLOSSARY,TRUTH_SOURCES}.md`, `code/{MAP,GOTCHAS}.md`, `decisions/LOG.md` (seeded with the pet pricing sequence and Phase 1 decisions) | truth-surface grep for prices returns only the allow-listed files, or a ticket exists for each extra hit |
| `docs/kb/features/` — briefs for whatsapp-bot, billing-quota, pet-mode, admin-panel, teach-your-bot, meera-assistant | each <= 80 lines, with three journeys and a `verified:` date |
| `.claude/rules/{go,web,migrations,site-copy}.md` with `paths:`; remove the same text from agent files | agent files <= 70 lines each |
| Move shipped plans from `docs/plans/` to `docs/archive/`; banners on PRD/DESIGN/AUDIT/BUSINESS_IDEA | `docs/plans/` holds only live plans |
| `.claude/skills/{operator-journey,retro,release-check,kb-update}/SKILL.md` | first retro run on the pet-trial slice produces <= 3 routed lessons |

### Phase 2 — weeks 2–3: steward, guards, checks (small code changes, via dev-flow)

| Create / change | Acceptance check |
|---|---|
| `.claude/agents/team-steward.md`; add `team-steward` and `code-reviewer` to `internal/devflow/devflow.go` roster (+ test, + the admin board's list if it has one) | `go test ./internal/devflow/` green; `ticket new --to code-reviewer` works |
| `scripts/kb-check.sh` + a CI job in `.github/workflows/ci.yml` | CI fails on a KB file citing a missing path or over its cap |
| `scripts/preflight.sh` (names of required env vars per check; test DB reachable; prints no values) | a missing key yields a clear BLOCKED line before work starts |
| Hooks, **if approved (Q2)**: `.claude/settings.json` + `.claude/hooks/guard-bash.sh` first; `check-handback.sh` after a week of manual use | attempting `docker rm ss-testpg` or `git add -A` from an agent is denied with the reason; normal commands unaffected |
| `docs/kb/team-evals/` with the 6–8 cases (§4.5) | all cases run once; results table committed |

Proposed hook config for Q2 (to be tested before relying on it):

```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash",
        "hooks": [ { "type": "command",
                     "command": "\"${CLAUDE_PROJECT_DIR}\"/.claude/hooks/guard-bash.sh" } ] }
    ],
    "SubagentStop": [
      { "hooks": [ { "type": "command",
                     "command": "\"${CLAUDE_PROJECT_DIR}\"/.claude/hooks/check-handback.sh" } ] }
    ]
  }
}
```

### Phase 3 — after the pet pilot is stable: growth team

| Create / change | Acceptance check |
|---|---|
| `docs/kb/growth/*` (start: BRAND_VOICE, ICP, POSITIONING, OFFER, CLAIMS, COMPLIANCE) — founder reviews each | every claim in CLAIMS has proof; COMPLIANCE has had a human legal read |
| `.claude/agents/{growth-lead,seo-strategist,content-writer,brand-compliance-reviewer}.md`; outbound added last | none has a send/publish tool |
| Vendored, reviewed skills under `.claude/skills/growth-*` with source + licence headers | each file was read before copying; no installer was run |
| `growth/outbox/` + ticket stage for approval | first two weeks: 100% of published pieces have an approval record |
| First work: fix the open site SEO items from the 2026-11-21 audit, then a 4-week calendar | search and funnel numbers in `METRICS.md` weekly |

### Founder decisions (five)

1. **May we slim `CLAUDE.md` and turn `HANDOFF.md` into a pointer, moving content to `docs/kb/` and the archive (nothing deleted)?** Recommendation: yes — it is the single biggest cost and accuracy gain.
2. **May we add guard hooks in `.claude/settings.json` (block removing the shared test DB, `git add -A`, stash/reset; later, block a hand-back with no evidence section)?** Recommendation: yes to the Bash guard now; the hand-back check only after a week of manual use and a test.
3. **Add a ninth agent, `team-steward`, and put it and `code-reviewer` on the ticket board (a small Go change)?** Recommendation: yes.
4. **When two engineers build at the same time, should each work in its own git worktree, or keep one tree with strict file ownership per ticket?** Recommendation: file ownership by default; a worktree only when their files overlap (worktrees need their own `.env` and `node_modules`, which has cost us time before).
5. **Growth team: start after the pet pilot, with search + content only, and add cold outreach later after a legal check — with every piece approved by you before it goes out?** Recommendation: yes.

---

## 8. Sources

| URL | What was taken |
|---|---|
| https://code.claude.com/docs/en/sub-agents | frontmatter fields; `memory: project` → `.claude/agent-memory/<name>/`, first 200 lines / 25 KB of MEMORY.md injected; `skills:` preloads full content; subagents load CLAUDE.md; main-session auto-memory is not loaded into subagents; `isolation: worktree` |
| https://code.claude.com/docs/en/skills | `.claude/skills/<name>/SKILL.md`, only the description is in context until invoked, keep SKILL.md under 500 lines, supporting files on demand, `context: fork` |
| https://code.claude.com/docs/en/memory | CLAUDE.md target under 200 lines; contradictions get resolved arbitrarily; `.claude/rules/` with `paths:`; memory is context, not enforcement — use a PreToolUse hook to block |
| https://code.claude.com/docs/en/hooks | PreToolUse deny, SubagentStop block with `last_assistant_message`, hooks in settings or agent frontmatter; regex guards are best-effort |
| https://www.anthropic.com/engineering/multi-agent-research-system | delegation brief = objective, output format, tools, boundaries; ~15× token cost of multi-agent; small evals (~20 cases) are enough to see large effects; outputs to files, not through the chat |
| https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents | smallest set of high-signal tokens; just-in-time retrieval by path; structured notes outside the context; subagents return 1–2k-token summaries |
| https://www.anthropic.com/engineering/harness-design-long-running-apps | separate builder from judge; agents praise their own work; agree "done" before building; judge by using the running app; file hand-offs; remove harness parts as models improve |
| https://docs.cline.bot/prompting/cline-memory-bank | memory-bank layering (brief → product/system/tech context → active context/progress) → our INDEX / product / code / STATE split |
| https://developers.google.com/search/docs/essentials/spam-policies | scaled content abuse, doorway pages, link spam definitions used in §6.4 |
| https://github.com/coreyhaines31/marketingskills | shared product-context pattern; candidate skills to vendor |
| https://github.com/anthropics/skills | skill format and spec |
| https://github.com/obra/superpowers | verification-before-completion and two-stage review ideas |
| https://github.com/wshobson/agents · https://github.com/VoltAgent/awesome-claude-code-subagents · https://github.com/thatrebeccarae/claude-marketing | reviewed and not adopted (reasons in §6.5) |

---

## 9. Not verified

- The ticket board's contents were **not read** (it lives in the production database); failure patterns F2–F5 are taken from the task brief and the session memory, not from ticket comments.
- Star counts and licences are as shown on repository landing pages on 2026-12-10; no SKILL.md or agent file inside any outside repo was read. Last-commit dates were not visible.
- Whether un-pathed `.claude/rules/*.md` load into subagents; hook matcher details and a loop-guard field for `SubagentStop`; whether `disallowedTools` blocks connector tools — test before relying on any of them.
- `/doctor prompt-audit` was not run.
- Token figures are bytes ÷ 4 estimates.
- The price grep in §1.3 lists files containing price strings; which hits are real drift vs legitimate defaults or tests was not triaged.
- Legal statements in §6 are a checklist for a human lawyer, not legal advice.
- No hook, skill, rule or agent change proposed here has been tried.
