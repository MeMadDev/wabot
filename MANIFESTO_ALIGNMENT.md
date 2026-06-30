# MANIFESTO_ALIGNMENT.md — turning the manifesto into the plan

**Status**: 🟢 ACTIVE — the master strategy + gap map + sequencing for the manifesto reframe.
**Date**: 2026-06-26. **Author**: cross-functional team (per [TEAM.md](docs/reference/TEAM.md)).
**Derives from**: [MANIFESTO.md](MANIFESTO.md) (vision) + `img&doc/SmartSeller_Official_Brand_Guidelines.pdf` (visual brand).
**Subordinates**: every other plan doc (INTEGRATIONS, MARKETING, PRODUCTS, PILLARS, PAYMENTS_DELIVERY,
RESTRUCTURE, ADMIN_*) is now an *execution plan for a piece of this* — re-sequenced below.

> **Founder decisions (2026-06-26), locked:**
> 1. **Full category pivot** — lead everywhere with the **Business Growth OS**; tagline **"Grow your
>    business. We'll handle the rest."** SmartSeller is the doer; reframe the 5 pillars as **what
>    SmartSeller does for you** across the **Growth Lifecycle**; **sell outcomes**.
> 2. **Marketing site first, then CRM** — one continuous reframe program.
> 3. **Modular pricing kept** — "one SmartSeller; choose the channels it runs" + All-Access; reuses the
>    shipped per-SKU billing engine (presentation reframe, not a rebuild — see §4).
> 4. **Evolve the visuals, don't rebuild** — the brand system already matches the guidelines; spend
>    the effort on narrative, IA, and new sections.
> 5. **AI in the background** — SmartSeller (the brand) is the named doer; the owner stays in control;
>    AI/automation is the quiet engine, never the pitch (§2.1). *Baked into the manifesto itself
>    (revised 2026-06-26): the "AI Business Manager" product framing was removed in favour of
>    "SmartSeller handles it; you stay in control."*

---

## 0. The one-paragraph reframe

SmartSeller stops describing itself as "an all-in-one platform with 5 pillars" and becomes **the
Business Growth OS — one platform that runs a business's growth end to end, so the owner can focus on
growing**. The same engine we've built (WhatsApp AI, website/storefront, catalogue, payments, orders,
reviews, marketing) is re-told as **what SmartSeller does for you** across **one customer lifecycle**
(Discover → Engage → Convert → Deliver → Grow), and is upgraded from *reactive tools the owner
operates* to a system that *handles the repetitive work, recommends what to do next, and delivers a
Daily Business Brief* — while the owner stays in control. **Nothing built is thrown away — it is
reframed and connected.**

---

## 1. Manifesto → current reality (the gap map)

What each manifesto concept demands, and how close we are. ✅ done · 🟡 partial · 🔴 missing.

### 1.1 By capability (what SmartSeller does for you)

| Capability | Built today (reframed) | Gap to the manifesto |
|---|---|---|
| **Sales** | 🟡 WhatsApp AI bot ✅, AI website + storefront ✅, catalogue ✅, orders ✅, payments (sandbox + per-merchant Razorpay) ✅, related-products ✅ | abandoned-cart **recovery** 🔴, genuine **upsell/cross-sell** logic 🔴 |
| **Marketing** | 🟡 WhatsApp marketing M0–M3 ✅ (contacts, templates, campaigns, order automations), Instagram v1 (DM auto-reply + comment-to-DM) 🟡 **built, pending App Review** | Google/Meta ads 🔴, **content/campaign generation** 🔴, **audience segmentation** 🔴 |
| **Customer Success** | 🟡 bot Q&A ✅, bookings ✅, Reviews/QR pillar ✅, staff inbox ✅ | **appointment reminders** 🔴, **proactive follow-ups** 🔴 |
| **Operations** | 🟡 orders ✅, inventory/stock ✅, order-status→WhatsApp ✅ | **invoices** 🔴, **delivery/AWB** 🔴 (Shiprocket planned), pickup/logistics 🔴 |
| **Insights & guidance** | 🔴 admin-only logs/analytics ✅ (internal, not merchant-facing) | **merchant analytics** 🔴, **Daily Business Brief** 🔴, **predictions/forecasting** 🔴, **next-best-action recommendations** 🔴, **Business Health Dashboard** 🔴 |

### 1.2 By lifecycle stage

| Stage | State | Note |
|---|---|---|
| **Discover** | 🟡 | SEO + storefront ✅; Instagram v1 🟡 built (pending App Review); ads, broader discovery 🔴 |
| **Engage** | ✅ | the strongest stage — WhatsApp AI + catalogue + recommendations |
| **Convert** | 🟡 | order + payment ✅; **invoice + delivery booking** missing from "everything happens automatically" |
| **Deliver** | 🟡 | reviews ✅, status→WhatsApp ✅; **delivery tracking + proactive support/reminders** 🔴 |
| **Grow** | 🔴 | repeat-purchase prediction, personalised campaigns-from-data, win-back, loyalty — **not built** |

### 1.3 The two structural prerequisites (the soul gap)

The manifesto's heart — **a proactive manager that acts, recommends, and briefs from one unified
view** — rests on two things we **don't have yet** (both already flagged in
[ARCHITECTURE_AUDIT.md](docs/reference/ARCHITECTURE_AUDIT.md)):

1. **One customer profile / one timeline (Engineering Philosophy).** Identity is fragmented today:
   `messages` (WhatsApp) · `customers` (storefront accounts) · `marketing_contacts` (marketing) ·
   `events`/`orders` (commerce). The manifesto's "one customer profile, one conversation history,
   one order timeline, one AI" **does not exist**. This is the spine everything proactive needs.
2. **An intelligence/recommendation layer.** Nothing computes "what happened" + "what to do next."
   The admin Logs/Analytics work proves we can capture and reason over data — but it's internal,
   not the merchant-facing guidance layer.

**Implication:** the *story* (marketing site) can ship immediately; the *product truth* behind it
(the guidance layer + Daily Business Brief) is a real build that needs the unified data spine first. We are
honest in copy — only claim live features (brand guideline §8) — so the site sells the Engage/Convert
strength now and frames the rest as the journey, while Track B builds the proactive layer.

---

## 2. The new narrative model (how we talk about everything)

Use this consistently across site, CRM, and docs (full category pivot).

- **Category:** Business Growth OS · **Product:** SmartSeller (the platform itself) · **Tagline:**
  *Grow your business. We'll handle the rest.* · **Promise:** *More customers. Less work. Smarter
  decisions.*
- **The pillars are retired as a customer-facing concept.** They become **what SmartSeller does for
  you** across the **Growth Lifecycle** (Discover → Engage → Convert → Deliver → Grow).
  Internally/SEO we may still say "WhatsApp AI" etc., but the lead concept is SmartSeller + the outcome.
- **SmartSeller is the doer; the owner stays in control; AI is the quiet engine** (§2.1).
- **Sell outcomes, not features** (Marketing Philosophy): "Never miss another customer enquiry",
  "Every customer relationship stays organized automatically", "Know exactly what to do next to grow".
- **North Star filter:** every new feature must move Conversion · Revenue · CLV · Repeat Purchase ·
  Operational Efficiency · Customer Satisfaction. If not, we don't build it.

### 2.1 Messaging principle — SmartSeller-as-doer, AI in the background (founder-locked 2026-06-26)

Critical for trust with skeptical SMB/startup owners: **do not ask the customer to "trust an AI to run
their business."** That *loses* trust. Instead:
- **SmartSeller is the hero/doer**, not "an AI." "SmartSeller answers every customer / takes the order /
  follows up." The brand name is the agent (the manifesto's own punchline: *"Who manages your business?
  → SmartSeller"*).
- **Lead with outcomes + relief**, then **"you're always in control — step in anytime"** (real trust
  builder; the staff-inbox/handoff already exists).
- **AI is the quiet engine** — mentioned lightly for credibility ("smart", "automatically"), **never the
  thing you hand control to.** This is the manifesto's *own* Marketing Philosophy ("sell outcomes, not
  features") applied correctly — "AI" is a mechanism, not an outcome.
- **Two registers:** *internal/vision/investor* = "AI Business Manager" (keep in MANIFESTO.md);
  *customer-facing site & CRM copy* = SmartSeller-as-doer + outcomes + control, AI backgrounded.
- "Business Growth OS" stays customer-facing (a *system that grows your business*, not scary-AI).

---

## 3. Website redesign brief — Track A (the founder's #1 priority)

**Decision: marketing site first, evolve the visuals (keep brand system), full category pivot copy.**
The current `site/` already uses the locked brand (Indigo→Violet, Live-Green dot, Dark Slate, Inter)
— so this is a **narrative + IA + new-sections** rebuild, not a colour overhaul.

### 3.1 Current sections (to be re-cast)
`Nav · Hero · Problem · Features(pillars) · FlowScene · HowItWorks · UseCases · Showcase · Pricing ·
Faq · CtaBanner · Footer` + `Meera` companion. Open issues from
[site/SITE_IMPROVEMENT_PLAN.md](site/SITE_IMPROVEMENT_PLAN.md): no social proof, hidden setup fee,
inconsistent "how many things" story, product never shown.

### 3.2 New IA (top → bottom)
1. **Nav** — wordmark + "Business Growth OS"; primary CTA "Try Free".
2. **Hero** — *Grow your business. We'll handle the rest.* / "SmartSeller runs it for you — and you're
   always in control." / *More customers. Less work. Smarter decisions.* CTA: Try Free · See it work.
   Visual: the live WhatsApp Engage→Convert mock + a glimpse of the **Daily Business Brief**.
3. **How it works** — the signature scroll scene (`FlowScene`, restored from the live site — founder
   loves it): every channel (WhatsApp/website/Instagram/ads) converges into one SmartSeller — "every
   channel, one platform." (Used *instead of* a "new category" section, per founder.)
4. **What SmartSeller does for you** — clear **deliverable** cards (Website+Store · WhatsApp AI ·
   Reviews · Instagram · Marketing) under the loved heading "Everything a growing business needs.
   Handled.", sourced from the single product list (`lib/products.ts`); outcome-led, honest
   live/coming badges. (Keeps the loved "what we deliver" cards under the new heading.)
5. **The Business Growth Lifecycle** — Discover → Engage → Convert → Deliver → Grow (merges/retires
   `FlowScene` + `HowItWorks` into one coherent journey; mark Grow/Operations honestly as "rolling out").
6. **The Daily Business Brief** — a signature section: a realistic morning-brief mock (revenue,
   lost opportunities, recommended next actions). This *is* the product's soul, shown — honestly badged.
7. **Outcomes / proof of value** — the North Star metrics as benefits (more conversion, more repeat
   purchases, hours saved), with honest pilot/founder framing until customer numbers exist.
8. **Show the product** — a polished CRM screenshot ("Run everything from one place"). (SITE P1.)
9. **Social proof** — testimonial wall + "trusted by" (honest pilot/beta until real). (SITE P0-1.)
10. **Pricing** — the AI-Manager plans (see §4), setup fee stated transparently or removed. (SITE P0-2.)
11. **FAQ · CTA banner · Footer** — outcome-led; consistent single CTA label/casing. (SITE P1-7.)

### 3.3 Copy rules (brand §8 + Marketing Philosophy)
Plain & direct, warm, outcome-led; only claim live features; one CTA label site-wide; thread ONE
narrative count (the 5 AI managers) through hero → team → lifecycle → pricing.

### 3.4 Build approach
Reuse `site/components/ui.tsx`, `Reveal`, brand tokens in `globals.css`, `lib/config.ts`,
`lib/products.ts`. Final components: `Hero` (rewritten), `FlowScene` (kept = How it works),
`Deliverables` (new, from `lib/products.ts`, replaces `Features`), `GrowthLifecycle` (new),
`DailyBrief` (new), `Pricing` (reworked, modular + All-Access). Removed: `CategoryShift`,
`AiManagementTeam`, old `Features`, `HowItWorks`. Still to add: `SocialProof`, a real `ProductShot`
(polish `Showcase`). Keep `Meera`. Each slice: `npm run build` green, tokens not raw hex (R1/R5).

---

## 4. Pricing reframe — AI-Manager plans (founder decision #3)

Today (shipped, live, Razorpay): à-la-carte **₹99/mo per pillar** + **All-Access ₹299/mo**, entitlements
in `workspace_products` (migration 0026), gated on go-live endpoints. The manifesto sells **one
SmartSeller** (the platform), not a parts list of pillars.

### 4.1 The model — "One SmartSeller; choose the channels it runs" (founder-locked 2026-06-26)

Rigid tiers (Starter/Growth/Scale) were rejected because they **force narrow-need users** (WhatsApp-only,
Instagram-only, Website+WhatsApp) to buy channels they don't want. The resolution: the à-la-carte model
wasn't wrong, it was **named** wrong. We keep modular activation but re-tell it as one manager.

- **The core = SmartSeller's connective layer** — unified customer profile, inbox/CRM, and (as it ships)
  the Daily Business Brief. This is what makes it *one platform*, not five tools; it's the connective
  tissue that makes a bundle worth more than the parts.
- **Channels you activate** — pick only what you need, each presented as an **outcome, not a feature**:
  - WhatsApp AI — "Never miss a customer"
  - Website + Store — "Sell online 24/7"
  - Instagram — "Turn followers into buyers"
  - Reviews — "Win more Google reviews"
  - Marketing — "Bring customers back"
- **All-Access** — "your full SmartSeller," every channel at a discount (best value).
- **Narrow needs are served directly:** WhatsApp-only → activate WhatsApp; Instagram-only → activate
  Instagram; Website+WhatsApp → activate two; everything → All-Access. **Start with one, add anytime;**
  the CRM **cross-sells** the rest ("your manager can also run Instagram →").
- **Upsell ladder = depth, not channel bundles.** As Phase 2 (Operations) and Phase 3 (Daily Brief +
  Growth intelligence) ship, they raise the value of All-Access — no need for rigid feature walls.

### 4.2 Why this is least-rework + live-safe (TEAM Principle #1)
- The shipped entitlement engine (`workspace_products`, `EntitledTo`, Razorpay checkout +
  signature-verified idempotent webhook) is **already per-SKU/modular** → this model **keeps it as is**.
  We change only the **presentation**: outcome-named modules + the All-Access bundle + cross-sell. No
  re-walling of existing users; existing entitlements map 1:1; the live bot/storefront never paywall-break.
- "Starter/Growth/Scale" naming is **dropped as feature-walls**; optionally kept as 3 *recommended
  setups* ("Just WhatsApp" / "Sell online" / "Grow everywhere") purely as guidance over the modular grid.

### 4.3 To do (small slices, after the site narrative)
- Reframe `web/lib/products.ts` + `site/lib/products.ts` + `internal/products` SKU display names →
  outcome labels (no SKU/engine change). Update PRODUCTS_PLAN.md (engine kept; packaging reframed).
- Pricing section on the site presents the modular grid + All-Access (current ₹99/₹299 defaults,
  admin-editable) with transparent setup-fee handling (SITE_IMPROVEMENT P0-2).

---

## 5. Reprioritised roadmap (mapped to the manifesto's 4 phases)

The manifesto's phases re-sequence our backlog. Existing plan docs slot in as the execution detail.

### Phase 1 — Customer Acquisition & Sales ("capture every lead, convert every conversation") — *mostly built; finish + connect*
- ✅ AI Website Builder, WhatsApp AI, Catalog, Payments (sandbox + per-merchant), Orders, CRM.
- ✅ **WhatsApp one-click Embedded Signup** — built & live; **Meta App Review submitted 2026-06-28**
  (messaging + management + public_profile). Stores on the bot row; `connections` table deferred.
- ✅ **Customer 360 (read-only unified view)** — shipped (`/customers`, by phone). The deeper *write/identity
  spine* (true single profile/merge) is still pending — see §1.3.
- 🔴 **Real payments live** (Razorpay test→live) — [PAYMENTS_DELIVERY_PLAN](docs/plans/PAYMENTS_DELIVERY_PLAN.md) A.
- 🔴 **Abandoned-cart recovery** + upsell (Sales Manager) — needs the deeper unified profile (§1.3).
- 🟡 **Instagram v1 — BUILT** (DM auto-reply + comment-to-DM, on the unified spine), **pending its own App
  Review + Render env** — [INTEGRATIONS_PLAN](docs/plans/INTEGRATIONS_PLAN.md) P3; detail in [HANDOFF](HANDOFF.md) (2026-07-01).

### Phase 2 — Business Operations ("reduce manual work")
- 🔴 **Delivery** (Shiprocket/NimbusPost) — [PAYMENTS_DELIVERY_PLAN](docs/plans/PAYMENTS_DELIVERY_PLAN.md) B.
- 🔴 **Invoices**, appointments/reminders.
- ✅/🟡 Broadcasts + marketing automation — [MARKETING_PLAN](docs/plans/MARKETING_PLAN.md) M0–M3 (done), STOP opt-out TODO.
- 🟡 Advanced CRM = the unified inbox/profile from Phase 1.

### Phase 3 — Business Growth ("scale intelligently") — *the manifesto's soul; largely new*
- 🔴 **Daily Business Brief** + **next-best-action** recommendations (the guidance layer).
- 🔴 **Merchant analytics** (storefront + bot), **Business Health Score**, **revenue forecasting**.
- 🔴 **Predictive** repeat-purchase, **segmentation**, **campaign generator**, win-back.
- *Reuses* the internal observability engine (`internal/obs`, [ADMIN_FEATURES](docs/reference/ADMIN_FEATURES.md)) as a
  proven pattern for capturing + reasoning over data — now turned merchant-facing.

### Phase 4 — Business Growth OS ("the intelligence layer")
- One dashboard, one AI across every department — the convergence of Phases 1–3 + the UX philosophy
  ("every screen answers: what should I do next?").

### Foundation that unblocks the above (do early, partly parallel)
- **Unified customer profile** (merge identity) — the #1 enabler; aligns with ARCHITECTURE_AUDIT B3
  + RESTRUCTURE. Without it, Grow/Brief/recovery can't be built.
- Schema single-source + god-package split — [RESTRUCTURE_PLAN](docs/plans/RESTRUCTURE_PLAN.md) / done where shipped.

---

## 6. Documentation reframe (what changes, where)

Single-source rule (TEAM R1/R8): positioning lives in [MANIFESTO.md](MANIFESTO.md); everything else
points to it.

| Doc | Action |
|---|---|
| `MANIFESTO.md` | ✅ created — the vision source of truth. |
| `MANIFESTO_ALIGNMENT.md` | ✅ this — the gap map + sequencing source of truth. |
| `BUSINESS_IDEA.md` | **Rewrite** the conceptual half to Business-Growth-OS / SmartSeller-as-doer / lifecycle (Deliver) / Daily Business Brief; keep market size, GTM, competitive, financials, tech-built (updated to reality). |
| `CLAUDE.md` · `DESIGN.md` · `PRD.md` · `HANDOFF.md` | Update the "What this is" opener to the new positioning + add a one-line pointer to MANIFESTO.md. **Don't** restate; keep their technical content. |
| `PRODUCTS_PLAN.md` | Add a header note: pricing moves to AI-Manager tiers (§4) — engine kept, packaging reframed; details in a follow-up slice. |
| `site/` copy + components | Rebuilt per §3. |
| Other plans (INTEGRATIONS/MARKETING/PAYMENTS_DELIVERY/PILLARS/RESTRUCTURE/ADMIN_*) | Unchanged as execution detail; re-sequenced by §5. Add a one-line "subordinate to MANIFESTO_ALIGNMENT" pointer when next touched. |

---

## 7. Execution order (this program)

1. ✅ `MANIFESTO.md`.
2. ✅ `MANIFESTO_ALIGNMENT.md` (this).
3. **Rewrite `BUSINESS_IDEA.md`** + update positioning/pointers in CLAUDE/DESIGN/PRD/HANDOFF + PRODUCTS_PLAN note.
4. **Redesign the marketing site** (`site/`) per §3 — the founder's first priority — in reviewable slices.
5. **CRM reframe toward the Business Growth OS feel** (the "what should I do next?" UX + Daily Business
   Brief + next-best-action + unified-profile groundwork) — the continuous follow-on (decision #2).
6. **AI-Manager pricing** packaging slice (§4) + PRODUCTS_PLAN update.
7. Resume feature build **into** the manifesto phases (§5), each gated by live-bot + storefront smoke
   tests (TEAM Principle #1).

Every step: `go build/vet/test` + `npm run build` (web + site) green; live bot (`indian-blocks-print`) +
a published storefront verified; nothing live ever breaks.
