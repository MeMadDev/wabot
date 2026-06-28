# Repository Restructure, Webapp Cleanup & Documentation Architecture — SmartSeller

**Status**: 🟡 DRAFT v2 — for review. **No code changes yet.** This document only describes what we
should do and why. We move to execution *after* this is reviewed and signed off (TEAM.md SOP §1).
**Author**: Cross-functional team (PM · Architect · Backend · DB · Frontend · UI/UX · AI/Token · Security · QA · Docs)
**Revised**: 2026-06-12 (v1 was 2026-06-07, before Phases F.5/G1/G1.5 + the SmartSeller rebrand shipped)
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [DESIGN.md](../reference/DESIGN.md) · [TEAM.md](../reference/TEAM.md) · [WEBSITE_PLAN.md](../archive/WEBSITE_PLAN.md)

---

## 0. Why this revision

Since v1 a lot shipped: **Phase F.5** (shared workspace catalogue), **G1** (Website Builder),
**G1.5** (storefront + orders & payments), the **OnlineDukan → SmartSeller rebrand + smartseller.in
domain**, and **SEO** (robots/sitemap/structured data/OG cards). The codebase nearly doubled — Go
~6.7k → **~9.0k LOC**, web ~6.4k → **~10.2k LOC**.

**The v1 thesis is now proven by evidence, not prediction.** When the new features landed, they piled
onto exactly the strained seams v1 warned about:

| v1 prediction | What actually happened |
|---|---|
| The god-package will absorb new persistence | `internal/bot` grew to **23 files**; `postgres.go` **1,063 → 1,151 lines**; new stores `orders.go` (218) + `website_store.go` (121) were dropped **into** `internal/bot` |
| The API client will balloon | `web/lib/api.ts` **309 → 521 lines** |
| Half-migrated web routes will get worse | Real duplication now exists: `/orders` **and** `/bots/[id]/orders`; `/products` **and** `/bots/[id]/products` |
| Schema duplication will drift | `schemaSQL` comment still says "mirrors 0001–0008" but migrations now run to **0014** — actively drifting |

The good news: the team also did some things **right** that v1 asked for — Website and Payment landed
as **their own packages** (`internal/website`, `internal/payment`), Products/Orders were lifted to
**top-level** web routes, and basic **robots/sitemap** SEO exists. So this revision is smaller than v1:
finish the job, fix what drifted, and **clean up the webapp** (the user's explicit ask), all without
ever breaking the live site.

> **This is still a planning doc.** Review → sign off §9 decisions → then we execute, phase by phase.

### 0.1 PRINCIPLE #1 — nothing may break the live website (the user's hard constraint)

Everything that follows is subordinate to this. The live surfaces — **`app.smartseller.in` (CRM)**,
**`smartseller.in` (marketing)**, **`<slug>.smartseller.in` (storefronts)**, the **live WhatsApp bot**
(`indian-blocks-print`), and the **payment/order flow** — must keep working at every step. Concretely:

1. **Behaviour-preserving moves only.** A restructuring commit moves/renames code; it never changes
   logic. Logic changes are separate, later commits.
2. **URL-preserving on the web.** Next.js **route groups `(name)/` do NOT change the URL** — we use
   them to organise the tree with zero routing risk. Any move that *would* change a URL ships with a
   **redirect** from the old path (no dead links, no broken bookmarks, no broken storefront links).
3. **The live storefront path is sacred.** `web/middleware.ts` (wildcard subdomain → `/storefront/`)
   and the `Chrome.tsx` bypass for `/storefront/*` and `/chat/*` are load-bearing for live customer
   sites — they are touched last, carefully, behind a verify gate.
4. **Green at every boundary.** `go build/vet/test` + `cd web && npm run build` pass after each phase;
   **live-bot gate** (`indian-blocks-print` answers + lists catalogue) and a **storefront smoke test**
   (a published site still renders + a test order still completes) run after each phase.
5. **Additive DB only.** Migrations stay additive/idempotent; the `schemaSQL` drift is fixed *toward*
   one source, never by a destructive reset.

---

## 1. Method

Per [TEAM.md](../reference/TEAM.md), every hat re-reviewed the *current* repo (line counts, package boundaries,
the full web route map, doc inventory — all re-audited 2026-06-12) against: *"the codebase doubled
once already; the next doubling (real Razorpay, photo storage, Instagram, billing) must not be
painful."* We optimise for discoverability, change-locality, testability, and — above all — **not
breaking what's live**.

---

## 2. Current-state audit (re-audited 2026-06-12)

### 2.1 Scorecard

| Area | State | Grade | Headline |
|---|---|---|---|
| Go domain modelling | mixed into one package | 🔴 | `internal/bot` is a 23-file god-package (domain + infra + AI + orchestration) |
| Go persistence | one 1,151-line file + scattered stores | 🔴 | `postgres.go` 1,151 LOC; new `orders.go`/`website_store.go` dumped in `internal/bot` |
| Schema management | duplicated **and now drifting** | 🔴 | `schemaSQL` claims 0001–0008; migrations run to 0014 |
| **Web routing** | **duplicated + inconsistent** | 🔴 | `/orders` vs `/bots/[id]/orders`; `/products` vs `/bots/[id]/products`; no route groups |
| Web data layer | monolithic, growing | 🟠 | `lib/api.ts` 521 LOC; fat pages (editor 577, dashboard 560, bot-orders 537) |
| Web feature code | partly grouped | 🟡 | `components/website/*` exists ✅ but no `orders/`, no `features/`, flat shell mix |
| Documentation | sprawl + overlap + rebrand residue | 🟠 | 14 root MDs; status restated in 4; verify lingering `OnlineDukan` strings |
| Security / crawler | basics shipped, gaps remain | 🟠 | robots/sitemap ✅ but storefront allows **all** bots; no AI-scraper block, no edge enforcement |
| Config/infra hygiene | minor cruft | 🟡 | dead `fly.toml`; stray `web/memory/`; module name `wabot` ≠ SmartSeller |
| Test coverage | core good, API/web thin | 🟡 | strong `internal/bot`/`outbound`/`website`/`payment` tests; `httpapi` + web sparse |

### 2.2 Backend (Go) — Architect + Backend

**The god-package got bigger.** `internal/bot/` (23 files) still mixes every concern, and the new
features made it worse by adding their *stores* here while their logic lives elsewhere:

| Concern | Where it is today | Problem |
|---|---|---|
| Domain types | `bot.go`, `store.go`, `products.go`, `workspace.go`, `orders.go`, `website_store.go` | mixed with infra |
| Persistence | `postgres.go` (1,151), `store.go` (FileStore), `orders.go`, `website_store.go` | one type does **every** table |
| Orchestration | `processor.go` (331) | fine logic, wrong package |
| AI generation | `generate.go`, `generate_config.go` | mixed in |
| Crypto | `crypto.go` | generic util trapped here |

Meanwhile `internal/website` (config/generate/templates/store) and `internal/payment`
(provider/dummy) **were** created as clean separate packages — proof the team knows the right shape;
the store-placement just defaulted to the path of least resistance (`internal/bot`).

**`internal/httpapi` is also growing** — `admin.go` 604, `orders.go` 479, `website.go` 382. Still
manageable, but the same "everything in a few big files" pattern.

**Schema drift is now real.** DDL lives in `migrations/0001…0014` *and* the `schemaSQL` constant
(`postgres.go`), whose own comment says it mirrors only 0001–0008. The boot path runs `schemaSQL`;
Supabase runs the migration files. They are no longer guaranteed identical. **This is a latent prod
bug** and must be fixed before more migrations.

**Keep (it's good):** processor decoupled from HTTP; `outbound` typed messages; `llm.Provider` +
`payment.Provider` interface pattern; `internal/{website,whatsapp,scrape,config}` scoping.

### 2.3 Frontend (web) — Frontend + UI/UX  ← the user's explicit focus

Full current route map (`web/app/`):

```
page.tsx (dashboard)                      login/  signup/  setup/        help/
products/        ← top-level (Phase F.5)  orders/        ← top-level (G1.5)
settings/  instagram/  marketing/
website/  website/new/  website/editor/  website/preview/    ← builder (full-screen)
storefront/[slug]/ (+ opengraph-image, twitter-image)        ← PUBLIC live storefront
chat/[botId]/                                                 ← PUBLIC web chat widget
bots/[id]/ page.tsx + chats/ orders/ products/ settings/ test/   ← LEGACY per-bot tabs
admin/ page.tsx + bots/ users/ users/[userId]/ workspaces/ layout.tsx
robots.ts  sitemap.ts  layout.tsx        middleware.ts (wildcard subdomain)
```

**Four concrete problems** (this is what "correct the structure of our webapp" means):

1. **Route duplication.** `/orders` (283 LOC) **and** `/bots/[id]/orders` (537); `/products` (298)
   **and** `/bots/[id]/products` (189). Two implementations of the same screen → divergence + double
   maintenance. We must pick one canonical home and retire the other (with a redirect).
2. **No route grouping → tangled chrome logic.** `Chrome.tsx` manually pattern-matches pathnames
   (`/chat/`, `/storefront/`, `/login`, `/website/new|editor|preview`) to decide chrome vs no-chrome
   vs auth. (It misses `/signup`, a small symptom.) **Route groups `(crm)/(public)/(auth)` express
   this in the file tree, URL-unchanged, and shrink `Chrome.tsx` to almost nothing.**
3. **Monolithic API client + fat pages.** `lib/api.ts` (521) is one file for every endpoint/type;
   pages embed fetching + state + render (editor 577, dashboard 560, bot-orders 537). No `features/`
   layer, no data hooks → hard to test, easy to break on edit.
4. **Inconsistent feature grouping.** `components/website/*` exists (good), but Orders has no
   `components/orders/*`; the shell, widgets, and auth components sit flat in `components/`.

**Keep (it's good):** the responsive shell (`SidebarContext` + `Chrome` + `Sidebar`), the dark-theme
tokens, `components/website/*` (SiteRenderer/StorefrontApp/ProductDetail/VoiceInput), `lib/host.ts`,
the storefront SSR + OG-image setup.

### 2.4 Marketing site (`site/`) — fine; just confirm rebrand is complete

Self-contained. Action: a grep sweep for any lingering `OnlineDukan`/`onlinedukan.in` strings (the
rebrand commits covered code + docs, but `site/components/Features.tsx` shows as locally modified —
confirm it's clean).

### 2.5 Documentation — Docs/PM

14 root MD files; status + roadmap still restated across **CLAUDE.md, HANDOFF.md, PRD.md, DESIGN.md**
(four places, guaranteed to drift — and they now also carry rebrand residue risk). No `/docs`, no
ADRs. The three point-in-time plans (WORKSPACE/CRM/WEBSITE) + this one live at root permanently.

### 2.6 Config / infra hygiene

- `fly.toml` still dead (we're on Render).
- **`web/memory/` is committed-by-accident cruft** — a stray copy of memory files
  (`project_workspace_plan.md`, `user_profile.md`) inside the web app. Not part of the build; remove
  it (and gitignore the path).
- Migration numbering skips 0013 (0012 → 0014) — cosmetic, but note it so no one assumes a lost file.
- Module `github.com/memaddev/wabot` vs product **SmartSeller** — cosmetic; rename is invasive
  (leave + document, D-N1).

---

## 3. Target architecture

### 3.0 Guiding principles (Architect)

1. **Layered, one-way deps:** `domain` ← `service` ← `transport`; `domain` ← `store`. Domain imports
   no infra.
2. **One aggregate, one store file.** A table family gets its own repository file.
3. **Feature-first frontend.** A feature's pages, hooks, api-slice, and components live together.
4. **Single source of truth** for status, schema, and decisions.
5. **URL-preserving, additive, reversible** — never at the cost of Principle #1.

### 3.1 Go backend — target (degree = D-A1; recommended *pragmatic* marked ✅)

```
internal/
  domain/            ✅ pure types, no infra imports
    bot.go product.go workspace.go order.go website.go message.go
  store/postgres/    ✅ one file per aggregate (split the 1,151-line monolith)
    postgres.go(pool+Migrate) bots.go messages.go products.go events.go
    workspaces.go usage.go orders.go website.go
  store/file/        FileStore (dev)
  store/memory/      in-memory ConvoLog (move from internal/store)
  service/           ✅ orchestration (processor, bot-gen, website-gen, payment-orchestration)
  transport/http/    ➕ (rename of httpapi — optional, D-A1 phase b) router/webhook/admin/public/auth
  crypto/            ✅ moved out of internal/bot
  llm/ whatsapp/ outbound/ scrape/ website/ payment/ config/   (unchanged — already well-scoped)
```

**Recommended pragmatic v1 (do now):** (a) split `postgres.go` into per-aggregate files **in the
same package** + relocate `orders.go`/`website_store.go`'s SQL there; (b) extract `crypto`; (c)
introduce `internal/domain` for pure types. Defer the `service`/`transport` renames (D-A1 phase b)
until they don't collide with feature work. ~80% of the benefit, ~20% of the risk.

### 3.2 Schema — one source of truth (DB) — D-B2

Fix the drift. **Recommended: embed the `migrations/*.sql` files** (Go `embed`), run them ordered at
boot (already `IF NOT EXISTS`), and **delete `schemaSQL`**. One place to edit, reviewable, testable,
and impossible to drift. Test against a scratch DB before pointing at Supabase.

### 3.3 Frontend (web) — target (adopt route groups = D-F1)

```
web/
  app/
    (public)/        ← no chrome, no auth (Chrome bypass becomes the group, not a pathname list)
      chat/[botId]/   storefront/[slug]/ (+ og/twitter images)
    (auth)/          ← full-screen, no sidebar:  login/ signup/
    (builder)/       ← full-screen immersive, auth-guarded:  website/new|editor|preview
    (crm)/           ← sidebar shell + auth:
      page.tsx(dashboard) products/ orders/ settings/ website/ instagram/ marketing/ help/ setup/
      whatsapp/        ← canonical home for the per-bot screens (see D-F2)
    admin/           ← platform admin (unchanged)
    robots.ts sitemap.ts layout.tsx middleware.ts   (unchanged — live-critical)
  features/          ✅ per-feature { api.ts, hooks.ts, components/ }
    whatsapp/ products/ orders/ website/
  lib/api/           ✅ split: client.ts (auth+fetch+errors) + per-domain slices
  lib/{host,supabase}.ts
  components/ui/      ✅ shared primitives (StatCard, Dropdown, DateRange, Callout, InfoDot, ChatThread)
```

> **Route groups change NO URLs** — `(crm)/products/page.tsx` still serves `/products`. So adopting
> groups is a pure, safe reorganisation. `Chrome.tsx` collapses to "render the group's layout."

**Resolve the duplication (D-F2):** the per-bot screens (`bots/[id]/*`) predate the one-bot-per-account
model. Pick **one** canonical home — recommended: fold WhatsApp screens under `(crm)/whatsapp/*`
(overview/conversations/orders/prompt/test) and make the top-level `/orders` + `/products` the single
shared inboxes. **Retire the duplicates behind redirects** (`/bots/[id]/orders` → `/orders`, etc.) so
no existing link breaks. This is the heart of the "fix the webapp structure" ask.

**UI/UX:** extracted shared primitives live in `components/ui/` and must meet the production-grade bar
([feedback_ui_quality]) — the canonical Stripe/Shopify-style dropdown, date-range picker, etc.

### 3.4 Documentation — target

```
README.md   CLAUDE.md   (stay at root; harness/tooling expect them — slim to pointers)
docs/
  ARCHITECTURE.md   single source for system design (merge DESIGN.md)
  STATUS.md         single source for "done / next" (merge the status from CLAUDE/HANDOFF/PRD/DESIGN)
  ROADMAP.md        phases + sequencing
  RUNBOOK.md GUIDE.md TOKENS.md TEAM.md PRD.md   (moved from root)
  SECURITY.md       ✅ the living security posture + checklist (from §5A here)
  business/BUSINESS_IDEA.md
  adr/              ✅ immutable decision records (workspaces, products-scoping, content-only gen,
                       pluggable payments, SmartSeller rebrand/domain, schema-embed, route-groups…)
  plans/            WORKSPACE_PLAN CRM_PLAN WEBSITE_PLAN RESTRUCTURE_PLAN (archived once shipped)
```

**Single-source-of-truth rules:** status only in `docs/STATUS.md`; architecture only in
`docs/ARCHITECTURE.md`; decisions only in `docs/adr/`; plans dated + archived when shipped. Add a CI
**link-checker** so moves don't rot links. Docs are part of "done" (TEAM.md SOP §7).

---

## 3.5 Centralisation & single source of truth (no scattered hardcoding) — the user's focus

A re-audit (2026-06-12) found the same fact hardcoded in many places. Each is a future drift bug and a
multi-file edit waiting to happen. The principle: **every constant, string, limit, URL, price, and
colour has exactly ONE definition; everything else imports it.**

### 3.5.1 Hardcoding hotspots found (grounded)

| What | Where today | Risk | Target |
|---|---|---|---|
| **Root domain `smartseller.in`** | **42 occurrences** across `middleware.ts`, `robots.ts`, `sitemap.ts`, `layout.tsx`, `storefront/*`, `website/*`, `settings`, `login`, `marketing` — despite `lib/host.ts` already having `const ROOT = "smartseller.in"` | a domain change = 42-site sweep | one `web/lib/config.ts` (`ROOT_DOMAIN`, `storefrontUrl(slug)`, `appUrl()`); everything imports it |
| **Pricing tiers** (₹999 / ₹2,499 / ₹4,999 + features) | `web/app/settings/page.tsx`, `site/components/Pricing.tsx`, `site/app/layout.tsx` (structured data) — **3+ places, 2 apps** | price/feature change drifts across surfaces | one shared `PLANS` definition (also the source for `workspaces.plan` labels) |
| **`API_BASE`** (`process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8080"`) | re-declared in `lib/api.ts` **and** `storefront/[slug]/page.tsx` **and** `opengraph-image.tsx` | fallback/url divergence | one `lib/config.ts` export, imported everywhere |
| **Support email `hello@smartseller.in`** | `settings`, `marketing`, `login` (3 files) | drift | one `SUPPORT_EMAIL` constant |
| **Brand name / wordmark** ("Smart" + "Seller") | inline JSX in `Chrome.tsx`, `Sidebar.tsx`, `site/*` | rebrand = hunt-and-replace (we just felt this) | one `<BrandMark/>` + `BRAND` constant |
| **~199 colour hex literals** in `web/app` + `web/components` | inline `#…` despite `globals.css` CSS custom props (`var(--brand)`, `--bg-card`, …) | can't retheme in one place; palette drift | use the existing CSS tokens; lint against raw hex in TSX |
| **WhatsApp limits** | ✅ already centralised in `internal/outbound/message.go` | — | this is the model to copy elsewhere |

### 3.5.2 Target — the single-source map

```
web/lib/config.ts        ✅ ROOT_DOMAIN, appUrl(), storefrontUrl(slug), SUPPORT_EMAIL, BRAND, social
web/lib/plans.ts         ✅ PLANS (id, name, price, limits, features) — used by settings + (imported) site
web/lib/api/             ✅ ONE API_BASE (no re-declared fallbacks); per-domain slices import it
web/app/globals.css      ✅ the ONLY place colours/fonts are defined; TSX uses var(--…), never raw hex
web/components/Brand*.tsx ✅ the ONLY brand wordmark
site/lib/config.ts       shared-or-mirrored brand/domain/plans for the marketing app (or a tiny shared pkg)

Go side:
internal/outbound/message.go   ✅ WhatsApp limits (already the single source — keep, replicate the pattern)
internal/config/               ✅ ALL env reads in one place (audit: no os.Getenv scattered in handlers)
internal/website/templates.go  ✅ reserved slugs / theme presets defined once
```

> Cross-app note: `web/` and `site/` are separate Next apps, so a constant truly shared by both (brand,
> domain, plans) either lives in a tiny shared package or is mirrored with a comment pointing at the
> canonical copy. Decision **D-C1**.

### 3.5.3 How we keep it centralised (not just fix it once)
- **Lint guards:** an ESLint rule banning raw hex colours in TSX (use tokens) and a check for
  `smartseller.in` / `localhost:8080` literals outside `lib/config.ts`. Catches regressions in review.
- **Go:** keep all `os.Getenv` in `internal/config`; no magic numbers in handlers (named consts).
- **DoD rule:** "new constant? it has exactly one definition" added to the review checklist (TEAM.md).

This work is **behaviour-preserving** (replace a literal with an import of the same value) → safe under
Principle #1, and folds into R3 (web) + a small Go pass.

### 3.5.4 Two tiers of config — code/env vs. database (D-C2)

A constant can live in **code**, in **env**, or in the **database**. They are not interchangeable —
the right tier depends on *what the value is*:

| Tier | What belongs here | Examples | Why it can't move down |
|---|---|---|---|
| **Code (`config.ts` / Go consts)** | **Bootstrap** values + true constants | `ROOT_DOMAIN`, `API_BASE`, `BRAND`, WhatsApp limits | You need them to even *reach* the DB (chicken-and-egg). The **marketing `site/` is a static, 0-backend app** (SEO/perf win) — it has no DB to read. |
| **Env (`internal/config`)** | Secrets + per-deploy values | `GEMINI_API_KEY`, `DATABASE_URL`, `ENCRYPTION_KEY`, `NEXT_PUBLIC_API_BASE` | Must differ per environment / never be in the repo. |
| **Database (optional next tier)** | **Editable business data** that changes without a deploy | **plans & pricing**, support email, feature flags, plan limits | Lets an admin change pricing live; one source the CRM API serves to every surface. |

**The recommendation (so we get the best of both):**
- Keep the `config.ts` / `plans.ts` we just built as the **single code-level source + safe fallback
  defaults**. (Done — domain/API/brand/email/plans are now one definition each.)
- For the **editable** values (start with **plans/pricing**), add a small DB layer *on top*: a
  `plan_config` table (migration 0015), a read API (`GET /api/plans`, cached), and an admin editor.
  - The **CRM (`web/`)** reads pricing from the API at runtime → edit price once, reflected everywhere.
  - The **marketing site (`site/`)** reads it at **build/ISR time** (revalidate) so it **stays static
    and SEO-fast** — it never becomes a live DB-dependent page. `plans.ts` remains the fallback if the
    API is unreachable.
- **Never** put `ROOT_DOMAIN` / `API_BASE` / secrets in the DB.

This is a **real architecture step** (schema + API + admin UI + wiring both apps + keeping the site
static), not a behaviour-preserving cleanup — so it's recorded as decision **D-C2** for sign-off, to
land as its own phase after the structural foundation, not silently. The centralisation we just did is
the prerequisite that makes it a clean, one-place swap when we do it.

---

## 4. Migration plan (phased, additive, live-safe)

Each phase: independently shippable, green builds, **live-bot gate + storefront smoke test**. Pure
moves are separate commits from logic. Ordering puts zero-risk work first and live-critical web paths
last.

```
R0 — Docs reorg + cruft cleanup (zero code risk)
   docs/ tree; merge STATUS/ARCHITECTURE/ROADMAP; move plans→docs/plans, add adr/ + SECURITY.md;
   slim CLAUDE/HANDOFF/DESIGN to pointers; fix links. Remove web/memory/ + fly.toml; gitignore them.
   Sweep for residual OnlineDukan/onlinedukan.in strings. DoD: links resolve; no fact stated twice.

R1 — Go low-risk wins (mechanical, behaviour-preserving)
   Split postgres.go into per-aggregate files (same package); pull orders/website SQL together;
   extract internal/crypto; move in-memory ConvoLog. Build/test green; live-bot gate.

R2 — Schema single-source + domain types (behaviour-preserving)
   D-B2: embed migrations, run ordered at boot, delete schemaSQL (test on scratch DB first).
   Introduce internal/domain; repoint store/service to it, one aggregate at a time.

R3 — Webapp structure (the user's focus) — URL-PRESERVING
   D-F1: introduce (public)/(auth)/(builder)/(crm) route groups (no URL changes); shrink Chrome.tsx.
   D-F2: choose canonical homes; retire /bots/[id]/{orders,products,...} duplicates BEHIND REDIRECTS.
   Split lib/api.ts → lib/api/ slices; extract data hooks from fat pages; add features/ + components/ui/.
   Centralise hardcoding (§3.5): web/lib/config.ts (domain/appUrl/storefrontUrl/email/brand) +
   lib/plans.ts; replace the 42 domain literals + 3 API_BASE decls + duplicated pricing; swap raw hex
   for CSS tokens; add lint guards. Behaviour-preserving (literal → import of the same value).
   Touch middleware.ts / storefront / chat LAST, behind the storefront smoke test.

R4 — Security hardening (see §5A; ships with R3 where it touches the web)
   robots allowlist + AI-scraper block; edge bot rules; security headers/CSP; tiered rate limits;
   IDOR test suite; token budget breaker; secret scan + key rotation in CI.

R5 — Then build new features INTO the clean structure
   Real Razorpay, product photo storage, switch-template, Instagram — land in the right packages
   with no god-package, no route duplication, no schema drift.
```

**Recommended sequencing (D-S1):** R0 + R1 + R2 + **R3** + R4 *before* the next big feature build,
because those are precisely the areas the next features will pile onto. R0 can start immediately
(no code risk). The optional Go renames (D-A1 phase b) can trail.

---

## 5. Enhancements & optimizations backlog (tracked, prioritised separately)

| # | Improvement | Hat | Value | Effort |
|---|---|---|---|---|
| E1 | Embed migrations, delete `schemaSQL` (kills drift — now an active bug) | DB | high | M |
| E2 | Split `lib/api.ts` + extract page data-hooks | FE | testability/reuse | M |
| E3 | `httpapi`/transport handler tests (thin today) | QA | refactor safety net | M |
| E4 | Web component/integration tests (none) | QA | regression safety | L |
| E5 | Canonical `components/ui/` primitives ([feedback_ui_quality]) | UI/UX | stops one-offs | M |
| E6 | Remove dead `fly.toml` + stray `web/memory/`; gitignore | Infra | clarity | S |
| E7 | Structured error types + consistent API error envelope | BE | DX | M |
| E8 | CI: build+vet+test+`npm run build`+link-check+secret-scan+`govulncheck`/`npm audit` | QA/Sec | enforces DoD | M |
| E9 | Gemini context-cache the per-bot system prompt | AI/Token | input-cost cut | M |
| E10 | Track input/output tokens separately for exact cost | AI/Token | accuracy | M |
| E11 | Decide module rename or document `wabot`↔SmartSeller mapping | Architect | clarity | S |
| E12 | `.env.example` completeness audit vs all read env vars | DX | onboarding | S |
| E13 | Centralise domain/URL/email/brand → `web/lib/config.ts` (kills 42 `smartseller.in` literals + 3 `API_BASE` decls) | FE | single source | M |
| E14 | Single `PLANS` source (pricing/features) shared by `web/` + `site/` (today in 3+ places) | FE/PM | drift-proof pricing | S |
| E15 | Replace ~199 raw hex colours with CSS tokens + ESLint guard banning raw hex/domain literals | UI/UX | one-place theming | M |
| E16 | Go: confine all `os.Getenv` to `internal/config`; no magic numbers in handlers | BE | single source | S |

---

## 5A. Security architecture & hardening (Security/Privacy) 🔒

The user's explicit requirement: **the site (especially storefronts) must be hard to abuse — no API
farming, no data scraping, no attacks — and only Google/legitimate search-ranking crawlers may crawl
us; all other crawlers/scrapers blocked.** Important nuance preserved from v1: storefronts **must**
stay indexable by real search engines (SEO is the Website pillar's value), while the app/API must be
crawlable by no one.

### 5A.1 What already shipped (keep + document in docs/SECURITY.md)
- Auth: Supabase JWT via JWKS (ES256); workspace scoping (`requireWorkspace`); admin routes separated.
- WhatsApp webhook HMAC verified; inbound dedup.
- Per-bot WhatsApp tokens encrypted at rest (AES-256-GCM, write-only).
- Public chat/widget guardrails: per-IP + per-bot rate limits, atomic daily token cap, input caps,
  separate CORS, `notify` stripped, per-bot kill switch.
- Payments (G1.5): server-side amount, server-confirmed `Verify`, dummy provider models the real one.
- **SEO/crawl basics: `robots.ts` + `sitemap.ts` + structured data + per-store OG cards.**

### 5A.2 The crawler gap (this is what the user is asking for)
Today `web/app/robots.ts` returns **`User-agent: *  Allow: /`** for storefronts (everyone) and
`Disallow: /` for the CRM. So:
- ✅ CRM/app correctly kept out of search.
- ❌ Storefronts are open to **every** bot — including AI-training scrapers (GPTBot, CCBot, ClaudeBot,
  Bytespider, Amazonbot…) and content thieves. The user wants only search engines.
- ❌ No **enforcement** — `robots.txt` is advisory; bad bots ignore it.

**Plan:**
- **Layer 1 (declarative):** rewrite storefront `robots.txt` to **allow-list** reputable search
  engines and **block** known AI/scraper agents; keep CRM/API/`/chat`/`/admin` `noindex`+`Disallow`.
  Per-store "allow indexing" toggle + each store's `sitemap.xml` + canonical tags (good SEO).
- **Layer 2 (enforcement, because Layer 1 is advisory):** edge rules at **Vercel Firewall** (D-SEC2)
  — verify Googlebot/Bingbot by **reverse-DNS** (UA is spoofable), allow them, and rate-limit /
  challenge / deny everything else on public routes. Add **velocity throttling** (a client sweeping
  many slugs/products fast is throttled regardless of UA). Ensure **no bulk endpoints** (everything
  per-slug, rate-limited, cached) so even a determined scraper is slow and cheap to us.

### 5A.3 API hardening (anti-abuse / anti-theft)
- Default-deny authz; per-resource **IDOR tests** (user B → 404 on user A's bot/order/site).
- **Tiered rate limits** (extend `ratelimit.go`): public per-IP+per-resource, authed per-workspace,
  edge burst caps so floods never reach Render (free tier).
- Anti-scraping: cached + paginated public reads; return only published, non-sensitive fields.
- Injection/XSS: parameterised SQL (pgx); render AI/website content as **text into fixed components**,
  never `dangerouslySetInnerHTML`; slug allowlist (block `www app api admin chat` + traversal).
- LLM-cost defence: keep daily cap; add **per-bot token budget circuit-breaker**; rotate Gemini key.
- Secrets: env only, never logged; **secret scanner + dependency scan in CI** (E8).

### 5A.4 HTTP security headers (storefront + app)
HSTS, X-Content-Type-Options nosniff, X-Frame-Options/frame-ancestors (allow only our widget origins),
Referrer-Policy, Permissions-Policy, and a tight **CSP** on storefronts (lock scripts/styles/images
to known origins). Set via Next middleware/config + Go middleware.

### 5A.5 Payments, privacy & ops
- Payments (with real Razorpay, R5): server amount + server `Verify` + **signature-verified callbacks**
  + **idempotency** (no replay/double-charge); gateway keys in secrets; minimise PCI scope (hosted fields).
- Privacy: PII scoped per workspace, never on public routes, never logged; design account/workspace
  **delete-cascade** + retention; DPDP pre-go-live checklist.
- Ops: alert on auth-failure spikes / rate-limit trips / payment-verify failures; key-rotation runbook.

### 5A.6 Security backlog (prioritised; folds into R4)
| # | Item | Priority | Effort |
|---|---|---|---|
| S1 | robots allow-list search engines + block AI/scraper UAs; per-store index toggle | **P0** | S |
| S2 | Edge enforcement (Vercel Firewall): reverse-DNS verify Googlebot, throttle/deny rest (D-SEC2) | **P0** | M |
| S3 | Security headers + storefront CSP | **P0** | M |
| S4 | Tiered rate limits (per-IP + per-workspace + edge) | **P0** | M |
| S5 | IDOR/authz test suite (cross-workspace 404s) | **P0** | M |
| S6 | Per-bot token budget / circuit-breaker | **P0** | M |
| S7 | Rotate Gemini key + secret/dep scan in CI (=E8) | **P0** | S–M |
| S8 | Pagination/size caps; no bulk public endpoints; cache public reads | P1 | M |
| S9 | Payments hardening checklist enforced in review (with real Razorpay) | P0 (R5) | — |
| S10 | Data delete/retention + DPDP checklist | P1 | M |

---

## 6. Risks & mitigations (QA + Senior Reviewer)

| Risk | Likelihood | Mitigation |
|---|---|---|
| A move changes behaviour / breaks the live site | Med | Pure-move commits; green builds + **live-bot gate + storefront smoke test** every phase (Principle #1) |
| Retiring `/bots/[id]/*` breaks a bookmark/link | Med | **Redirects** from every retired path; route groups change no URLs |
| Touching `middleware.ts`/storefront breaks live stores | Low-Med | Touched **last**, isolated commit, behind the storefront smoke test |
| Schema-embed misorders / diverges from Supabase | Low | Ordered idempotent files; scratch-DB test before Supabase; diff vs current schema |
| Restructure collides with feature work | Med | D-S1: foundation first; freeze one lane while moving the other |
| Doc moves rot links | Med | Link-checker (E8); R0 as one atomic PR |
| Big-bang temptation | Med | Phased; each phase independently reviewable + Senior gate |

---

## 7. Definition of Done

- [ ] §9 decisions resolved + recorded as ADRs.
- [ ] `docs/` is the single source of truth (STATUS/ARCHITECTURE/ROADMAP/SECURITY); no fact duplicated.
- [ ] `internal/bot` god-package split (domain types + per-aggregate stores) to the agreed degree (D-A1);
      `postgres.go` no longer a catch-all; orders/website stores relocated.
- [ ] Schema has one source of truth (D-B2); no more `schemaSQL` drift.
- [ ] Web uses route groups (D-F1, URL-preserving); duplicate `/bots/[id]/*` screens retired behind
      redirects (D-F2); `lib/api/` split; `features/` + `components/ui/` established.
- [ ] **Centralised, single-source constants (§3.5):** domain/URL/email/brand/plans each defined once
      (`web/lib/config.ts` + `lib/plans.ts`); 42 domain literals + 3 `API_BASE` decls + duplicated
      pricing removed; raw hex → CSS tokens; lint guards in place; Go env reads confined to `config`.
- [ ] Security: storefront crawler allow-list + AI-bot block + edge enforcement (S1–S3); P0 security
      backlog landed.
- [ ] `go build/vet/test` + `npm run build` green at **every** phase boundary.
- [ ] **Live-bot gate + storefront smoke test pass after each phase** (Principle #1).
- [ ] Cruft removed (`fly.toml`, `web/memory/`); rebrand sweep clean.
- [ ] CLAUDE.md / HANDOFF.md point at the new structure; Senior review passed per phase.

---

## 8. What changed vs v1 (for reviewers)

- **Rebrand applied** throughout (OnlineDukan → SmartSeller; domain smartseller.in).
- **Status updated**: F.5/G1/G1.5 + rebrand + SEO are DONE; several v1 proposals already landed
  (top-level products/orders, separate website/payment packages, robots/sitemap).
- **Thesis upgraded from prediction to evidence** (god-package + api.ts grew, route duplication appeared,
  schema drifted) — §0 table.
- **New first-class section**: §3.3 + R3 webapp structure correction (the user's explicit ask), built on
  **URL-preserving route groups + redirects** so nothing breaks.
- **Principle #1 ("don't break the live website")** added as the overriding constraint with concrete
  web-safety rules + a storefront smoke-test gate.
- **Security §5A updated** to reflect what shipped (robots/sitemap) and to target the real remaining
  gap (storefront allows all bots → allow-list search engines + block AI scrapers + edge enforcement).
- **New §3.5 Centralisation / single source of truth** (the user's added focus): grounded inventory of
  scattered hardcoding (42 domain literals, pricing in 3 places, 3 `API_BASE` decls, 199 raw hex
  colours, brand/email strings) → one-definition targets + lint guards to keep it that way.

---

## 9. Open decisions for sign-off

| # | Decision | Options | Team lean |
|---|---|---|---|
| **D-A1** | Go split aggressiveness | (a) pragmatic: split postgres + extract crypto + `domain`. (b) also rename `httpapi→transport`, `processor→service`. | **(a) now**, (b) later |
| **D-B2** | Schema source of truth | (A) embed migrations, delete `schemaSQL`. (B) keep `schemaSQL` only. | **(A) embed** |
| **D-F1** | Adopt `(public)/(auth)/(builder)/(crm)` route groups now? | (a) yes (URL-preserving). (b) defer. | **(a) yes** |
| **D-F2** | Resolve `/orders` & `/products` duplication | (a) top-level canonical; retire `/bots/[id]/*` dupes behind redirects; WhatsApp screens → `(crm)/whatsapp/*`. (b) keep both. | **(a)** |
| **D-S1** | Sequencing vs next feature build | (a) restructure foundation (R0–R4) first. (b) build first. (c) interleave. | **(a) foundation first** |
| **D-D1** | Docs: merge DESIGN→`docs/ARCHITECTURE.md`? | (a) merge + thin PRD. (b) keep separate, dedupe status only. | **(a) merge** |
| **D-N1** | Module/repo rename `wabot`→SmartSeller? | (a) rename (invasive). (b) leave + document mapping. | **(b) leave + document** |
| **D-C1** | Constants shared by `web/` + `site/` (brand/domain/plans) | (a) tiny shared package. (b) mirror with a canonical-copy comment. | **(b) mirror now**, (a) if it grows |
| **D-C2** | Store editable config (plans/pricing/email) in the **DB**? (§3.5.4) | (a) DB layer on top of `config.ts` defaults; CRM reads via API, site via ISR (stays static). (b) keep code-only for now. | **(a) as its own phase** — code stays the fallback; bootstrap consts never in DB |
| **D-SEC2** | Crawler enforcement layer | (a) Vercel Firewall + UA allow-list + reverse-DNS verify. (b) Cloudflare in front. | **(a) Vercel first**, Cloudflare if needed |

---

## 10. Sign-off

No code is written until reviewed + agreed:

- [ ] **PM** — scope + foundation-first sequencing accepted; doesn't block the next feature build.
- [ ] **Architect** — target layout + D-A1 degree approved.
- [ ] **DB** — schema-source-of-truth (D-B2) approved.
- [ ] **Frontend** — route groups + duplication resolution + redirects (D-F1/D-F2) approved.
- [ ] **UI/UX** — `components/ui/` primitives meet the production bar.
- [ ] **Security/Privacy** — crawler policy (S1–S2/D-SEC2) + P0 security backlog accepted.
- [ ] **Docs/PM** — docs reorg + single-source rules approved.
- [ ] **QA + Senior Reviewer** — phased, behaviour-preserving, **live-safe** plan accepted (Principle #1).

*Once signed off, we open R0 (docs + cruft — zero code risk), then proceed phase by phase. Every phase
is a small, reviewable, green-building slice gated by the live-bot + storefront smoke tests. The live
website is never at risk.*
