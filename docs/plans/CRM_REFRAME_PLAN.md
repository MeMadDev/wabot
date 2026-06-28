# CRM_REFRAME_PLAN.md — reframing the CRM into the Business Growth OS

**Status**: 🟢 ACTIVE — step-by-step execution plan. **Date**: 2026-06-26.
**Derives from**: [MANIFESTO.md](../../MANIFESTO.md) + [MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md) §5 (the
"CRM reframe" follow-on). Quality bar + live-safety per [TEAM.md](../reference/TEAM.md) (Principle #1).

> **Goal:** make the *product* embody the manifesto — the CRM should feel like "SmartSeller handles
> it; you stay in control; here's what to do next," not "a CRM with dashboards." Manifesto UX law:
> **every screen answers "What should I do next?"** Engineering law: **one customer, one timeline.**

## Non-negotiable safety (every step)
- The **live WhatsApp bot** (`indian-blocks-print`), **storefronts**, **billing/entitlements**, and the
  **admin panel** keep working at every step. Backend logic (webhook, processor, billing, payments) is
  **not touched** until a step explicitly requires it — and then only additively.
- Every step: `cd web && npm run build` green (and `go build/vet/test` if backend touched). DB changes
  are **additive + idempotent + backfill-before-enforce**, mirrored in the single schema source.
- Frontend route changes are **URL-preserving** (or ship with a redirect). Steps ship one at a time.

---

## The steps (sequenced safest → deepest)

### Step 1 — Positioning copy pass (frontend only · no logic · no DB) ⟵ START HERE
Bring the CRM's voice in line with the manifesto: SmartSeller is the doer, you're in control, we are
*not* "a CRM." Pure text/label changes; **no routes, no logic, no data**.
- `web/lib/products.ts` — align product **names + outcomes + taglines** to the marketing site
  (`site/lib/products.ts`) so billing, the sidebar, and dashboard channel cards all speak one language
  (R1 — these two files are meant to mirror).
- Login (`app/login`) — drop "CRM dashboard" → "your SmartSeller dashboard."
- Dashboard (`app/page.tsx`) — welcome + a subtle "you're in control" reassurance; channel-card copy.
- Billing (`app/billing`) — All-Access + product taglines → outcome/"your full SmartSeller" language.
- Instagram/Marketing teasers + key empty states → action/outcome-led, honest.
- **Gate:** web build green. Low risk. **Ship.**

### Step 2 — Dashboard → "What needs you today" (frontend · reads EXISTING data · no DB)
Make the dashboard answer "what should I do next?" using data we already have (no backend change):
- A **"Today" panel**: needs-reply chats, new/unhandled orders & enquiries, WhatsApp-not-connected,
  no-published-website, empty-catalogue → each a one-tap recommended action.
- A **setup/activation checklist** for new workspaces (create website · add products · connect WhatsApp
  · take a test order) — the honest, present-day seed of the Daily Business Brief.
- Reuses `dashboardStats` / `listBots` / `getWebsite` / `myProducts`. **Gate:** build green. **Ship.**

### Step 3 — Sidebar / IA tidy to the Growth-OS model (frontend · URL-preserving)
Light regroup/relabel for one coherent language (e.g. "Smart Reviews"→"Reviews", "Subscriptions"
vs "Billing" consistency), keep **all routes + entitlement gating** intact. Retire the dead
`/bots/[id]/products` stub (already a pointer). **Gate:** build green; every nav link still resolves;
locked/owned states correct. **Ship.**

### Step 4 — Unified Customer Profile ("Customer 360") — the foundation (backend + DB + frontend)
The manifesto's "one customer, one timeline." Today identity is fragmented across `messages` (wa_id),
`orders` (phone), `marketing_contacts` (phone), storefront `customers` (email). Build a unified view
**keyed by normalized phone** (primary identity for Indian SMBs), additively:
- **4a (backend, read-only):** an aggregation API — `GET /api/customers` (list) + `GET /api/customers/{phone}`
  (profile) that joins, by normalized phone within the workspace: WhatsApp conversation, orders,
  marketing opt-in/tags, reviews. **No schema change if a query/view suffices**; if a link table or a
  `customers.phone` index helps, add it **additively + backfilled**. Decide at scoping; nothing
  destructive. Live bot/storefront untouched (pure reads).
- **4b (frontend):** a **Customers** section — searchable list (name/phone, last activity, total spend).
- **4c (frontend):** the **Customer 360 profile** — one timeline: chats + orders + reviews + campaigns,
  with the existing "reply"/"view order" actions wired in.
- **Gate:** `go build/vet/test` + web build green; live-bot + storefront smoke test; IDOR test
  (workspace B can't read workspace A's customers). Ships in 4a → 4b → 4c sub-slices.

### Step 5 — Daily Business Brief (backend compute + frontend)
With unified data, compute the real morning brief (read-only over existing tables): yesterday's
revenue / orders / conversations / new customers + **recommended next actions** (high-intent
follow-ups, abandoned checkouts, restock, win-back). Upgrades Step 2's "Today" panel into the brief.
- **Gate:** read-only; build green; numbers reconcile with `/api/stats`. **Ship.**

### Step 6 — Proactive actions (later · manifesto Phase 3)
One-tap "do it for me" on recommendations (win-back nudge, abandoned-cart recovery) reusing the
marketing engine. **Deferred** until Steps 1–5 land.

---

## Sequencing & rationale
**1 → 2 → 3 → 4 → 5**, with Step 4 (unified profile) the load-bearing one everything proactive needs
(Step 5 depends on it). Steps 1–3 are frontend-only and ship fast to make the CRM *feel* like the
Growth OS immediately; Step 4 is the real engineering investment; Step 5 is the payoff (the Brief).
Each step is independently shippable and reversible.

## Progress
- [x] Step 1 — positioning copy pass (shipped)
- [x] Step 2 — "What needs you today" dashboard (shipped)
- [x] Step 3 — sidebar/IA tidy (shipped)
- [x] Step 4 — unified Customer 360 (4a API · 4b list · 4c profile) (shipped)
- [x] Step 5 — Daily Business Brief (yesterday's numbers + next actions, on the dashboard) (shipped)
- [ ] Step 6 — proactive actions (deferred — manifesto Phase 3)
