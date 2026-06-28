# PILLARS_PLAN.md — make the two live pillars best-in-class

**Status**: 🟡 DRAFT for sign-off (plan-first per [TEAM.md](../reference/TEAM.md) §3.1 — nothing built until §7 priorities are picked).
**Scope**: Website Builder + WhatsApp AI **only**. Instagram + Facebook come *after* these two are excellent.
**Author**: cross-functional team (PM · Architect · Backend · DB · Frontend · UI/UX · AI/Token · QA · Security · Senior Reviewer).
**Date**: 2026-06-15. **Prereqs**: [PRD.md](../reference/PRD.md) · [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [TEAM.md](../reference/TEAM.md) · [TOKENS.md](../reference/TOKENS.md) · [INTEGRATIONS_PLAN.md](INTEGRATIONS_PLAN.md) · [RESTRUCTURE_PLAN.md](RESTRUCTURE_PLAN.md).

> The brief: "make every pillar best — more integrated, more realistic. Think the new-user end-to-end
> journey and what's required." This plan maps that journey, finds where a real SMB drops off, and
> sequences the work to fix it.

---

## 1. The new-user end-to-end journey (and where it breaks today)

A real shop owner (salon, boutique, home chef…) must get from "signed up" to "taking a real, paid order
that the bot helps close." Today:

| # | Step | State today | The gap (why a real owner stalls) |
|---|---|---|---|
| 1 | Land → **Start free** → sign up | ✅ works | — |
| 2 | First login → **"what now?"** | ⚠️ dropped here | No guided first-run. The 5-step tour is still unbuilt; the dashboard doesn't say "do these 3 things." |
| 3 | **Create website** (URL/describe → AI builds) | ✅ strong | Owner may not know to start here; no checklist nudging it. |
| 4 | **Add products / categories / photos** | ✅ works (upload + categories now) | Needs a clear "your store looks empty → add 3 products" nudge; sample products help but flagged. |
| 5 | **Publish** → `slug.smartseller.in` | ✅ works | No "share kit" (QR, copy-paste links, social) at the moment of triumph. |
| 6 | **Connect WhatsApp** so the bot answers | 🔴 hardest friction | Manual Meta app + paste access token + phone-number-id. An SMB owner cannot do this alone. This is the #1 blocker to the WhatsApp pillar. |
| 7 | Customer buys → **order in CRM** → fulfil → WhatsApp status | ✅ works | Two "orders" worlds (commerce `orders` vs bot `events`) confuse (we just hit this on the dashboard). |
| 8 | **Get paid** | 🔴 sandbox only | `DummyProvider` — no real money. Not "realistic." Razorpay is designed-for but unbuilt. |
| 9 | **See results** | 🔴 none | No storefront/bot analytics. Owner can't tell what's working → churns. |
| 10 | **Pay us** (subscribe) | 🔴 none | No billing. No revenue, no plan enforcement. |

**PM read:** the product *builds* beautifully (steps 3–5) but **can't yet be lived end-to-end** by a
real business — it stalls at first-run (2), WhatsApp connect (6), real payment (8), and gives no
feedback loop (9) or business model (10). Polishing features further has less impact than closing
these journey gaps. "Best pillars" = a journey an owner completes **alone, to real money, and comes
back to.**

---

## 2. What each hat says is required

- **Product Manager** — Sequence by *activation*, not feature count. The ordered blockers are: first-run
  guidance → real payments → WhatsApp made easy → analytics → billing. Cut gold-plating (more
  templates, more storefront widgets) until the journey closes. Success = a new signup reaches a
  published store + one real test order **without help**.
- **Architect** — Two debts threaten scale *before* we add Instagram/FB: the `internal/bot` god-package
  + `postgres.go` size, and the `schemaSQL`↔`migrations` dual source (RESTRUCTURE_PLAN). Also: unify the
  **two order models** (commerce `orders` vs bot `events`) behind one "Activity/Inbox" concept so the
  pillars stop disagreeing (the dashboard-count confusion was a symptom).
- **Backend** — Razorpay is one `payment.Provider` adapter (the seam exists) + webhook signature verify
  + idempotency we already designed. Unify notifications so web + WhatsApp orders share one path.
- **DB** — New tables stay additive/idempotent + mirrored once. Candidates: `analytics_events`
  (storefront/bot), `subscriptions`/`invoices` (billing). Fix schemaSQL drift first (one source).
- **Frontend** — A persistent **Setup checklist** on the dashboard beats a one-shot joyride tour
  (re-entrant, always shows the next step). Reuse `components/ui/`; kill the duplicate orders screens.
- **UI/UX** — Every empty state must point to the next action. A "Share your store" kit (link + QR +
  wa.me + social) at publish. Trust polish on the storefront (receipts, delivery info, real domain).
- **AI/Token** — Keep the bot reply on one call. New value cheaply: order-status & "where's my order"
  answered from data (no LLM), proactive abandoned-cart/"thank you" nudges as templates (0 tokens),
  a per-bot **quality eval** harness offline (not on the hot path).
- **QA** — We have almost no flow tests for the crown jewels. Add integration tests: signup→generate→
  publish→order→pay. A storefront smoke test in CI. Protect the live bot.
- **Security** — Razorpay keys server-only; webhooks signature-verified; billing routes authed +
  workspace-scoped; analytics must not leak PII; keep the public crawl/abuse policy.
- **Senior Reviewer** — Don't start Instagram/FB on top of unpaid debt. Each phase ships in small,
  reviewable, green commits; live site + bot never break.

---

## 3. The plan — phased, activation-ordered

Each phase is independently shippable and makes the journey demonstrably better.

### P0 — Foundation (pay down debt first; partly parallel)
- Make **schema a single source** (collapse `schemaSQL` drift → migrations the truth) — RESTRUCTURE_PLAN.
- Split the `internal/bot` god-package / `postgres.go` by aggregate (orders, website, categories,
  reviews already have files — finish the seams). Behaviour-preserving (R6).
- **Flow tests** for the crown-jewel journey (signup→generate→publish→order). *Why first:* every later
  phase rides on these; debt compounds once Instagram/FB land.

### P1 — Activation & first-run (make a new user succeed alone)
- **Setup checklist** on the dashboard: ① Create your website ② Add products ③ Connect WhatsApp
  ④ Share your store ⑤ Take a test order — each item links to the action, ticks when done, dismissable.
- **Empty-state → next-step** copy across dashboard/products/website/orders.
- **Share kit** at publish: storefront link, **QR code**, wa.me link, one-tap social/WhatsApp share.
- **Workspace/business name** in Settings (the last open Phase-F item).

### P2 — Real commerce (make it real money)
- **Razorpay** `payment.Provider` (live + test keys via `internal/config`), webhook **signature-verified**,
  order create/confirm **idempotent** (seam + rules already designed in G1.5). Storefront pay screen → real.
- **Receipts/order confirmation** (web + WhatsApp), delivery info on the order, clearer status timeline.
- *Defer:* full invoicing/GST documents unless asked.

### P3 — WhatsApp made easy (the biggest friction)
- **Guided connect flow**: a step-by-step "Connect WhatsApp" with validation + a "send yourself a test"
  button, so the manual path is at least *doable* and self-checking.
- **Embedded Signup (one-click)** — the real fix ([INTEGRATIONS_PLAN.md](INTEGRATIONS_PLAN.md)); gated on
  Meta Tech-Provider approval (long lead → **start the application now**, ship the guided flow meanwhile).
- **Unify orders/notifications**: one "Inbox/Activity" model so web + WhatsApp orders + enquiries are
  coherent (kills the two-worlds confusion); retire the duplicate `/bots/[id]/orders` vs `/orders` split.

### P4 — See results (retention)
- **Storefront analytics** (views, top products, add-to-cart→order conversion) + **bot analytics**
  (conversations, orders assisted, needs-reply) — privacy-safe, 0 LLM. A simple, honest dashboard.

### P5 — Monetize (the business model)
- **Billing/subscription** on Razorpay tied to `web/lib/plans.ts` (₹999/₹2,499/₹4,999); plan
  enforcement (limits/locked pillars); upgrade flow. *Reuses the same Razorpay integration as P2.*

---

## 4. Sequencing & rationale
Recommended order: **P0 → P1 → P2 → P3 → P4 → P5**, with P0 partly in parallel.
- P1 before P2/P3 because an un-onboardable product wins nothing from more features.
- P2 (real money) before P3's heavy Embedded-Signup, because Razorpay also unlocks P5 billing and is
  smaller/owned-by-us (no external approval), so it de-risks fastest.
- P3's Embedded-Signup has the **longest external lead time** (Meta approval) → begin the *application*
  during P1/P2 even though the feature ships in P3.

## 5. Success metrics (how we know the pillars are "best")
- **Activation:** % of new signups that reach a *published store* and *one test order* unaided.
- **Realness:** a real (Razorpay test→live) paid order completes end-to-end; WhatsApp status delivered.
- **WhatsApp connect rate:** % of workspaces that successfully connect a number.
- **Retention signal:** return visits to the analytics/orders screens.
- **Quality:** crown-jewel flow tests green in CI; live bot + storefront never break.

## 6. Explicitly deferred (guard against gold-plating)
- More templates/storefront widgets, wishlist/recently-viewed, blog/CMS, multi-language — until the
  journey closes. Instagram + Facebook pillars — **after** P1–P3 land.

---

## 7. Decisions needed before building (sign-off)
1. **Approve the activation-first order** (P0→P5) or re-rank?
2. **First milestone to build now** — which one phase do we start? (PM recommends **P1 Activation**,
   with the **Razorpay** groundwork + **Meta Embedded-Signup application** kicked off in parallel.)
3. **Real payments scope** — Razorpay test-mode first (safe, no KYC) then live, or wait?
4. **WhatsApp** — ship the *guided manual connect* now and pursue Embedded-Signup in the background?

*Pick the first phase and I'll decompose it into a tracked task list and ship it in small reviewable
slices per the SOP.*

---

## 8. Decisions taken (2026-06-15)
- **First milestone: P3 — WhatsApp made easy.** Build the guided connect flow now; unify the two order
  worlds; start the Meta Embedded-Signup application in parallel (long external lead).
- **Payments: Razorpay test-mode now, live later (P2 option 1).** Owner to **open a Razorpay account**
  and share **test API keys**; we build against test mode, flip to live keys after KYC. (Razorpay also
  powers P5 billing later — one integration, two uses.)
- **Two external sign-ups the owner actions in parallel** (we can't code past them): **Razorpay account**
  (for payments) and **Meta Embedded Signup / Tech-Provider** (for one-click WhatsApp). Both have lead
  time, so start them now while we build P3's guided flow.
