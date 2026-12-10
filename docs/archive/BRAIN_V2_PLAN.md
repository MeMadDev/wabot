# BRAIN_V2_PLAN.md — the Brain v2: a Daily Brief that runs the business

**Status**: 🟢 ACTIVE — approved plan (founder decisions locked 2026-07-08). Dev-flow development
`brain-v2`, scope ticket `4b527106`; slices S1 `baa90634` · S2 `a242024e` · S3 `f14c481f` · S4 `af029724`.
**Created**: 2026-07-08. **Subordinate to** [MANIFESTO.md](../../MANIFESTO.md) (UX philosophy: every
screen answers *"what should I do next?"*; SmartSeller is the doer, AI in the background) and
[TEAM.md](../reference/TEAM.md) (R1–R8). **Supersedes-in-part**
[INTELLIGENCE_PLAN.md](../../INTELLIGENCE_PLAN.md): the five-layer architecture, capability registry,
data-driven roster, and critic discipline all stand; this plan replaces its §5 "weekend v1 scope" and
resolves its §6 open decisions (model tier, cadence). Token discipline per
[TOKENS.md](../reference/TOKENS.md).

---

## 0. What and why, in one paragraph

The Brain v1 (shipped 2026-06-29: `internal/intel` engine, `internal/bot/intel_store.go` snapshot SQL,
`internal/httpapi/intel.go` API, `web/components/DailyBrief.tsx` UI, migrations `0012`/`0013`) proves
the loop — agents read a snapshot, recommend real capabilities, a critic grounds them, the owner
approves — but the snapshot is thin (11 counters + 10 customer names), the agents therefore say
shallow things, the synthesis is one cheap paragraph, "Send" doesn't actually send
(`DailyBrief.tsx:146` only flips local state), and nothing measures whether an approved action made
money. Brain v2 makes the Brief the owner's most valuable 30 seconds of the day: a **rich, 0-token
business snapshot** (trends, product intelligence, cart value, reviews pulse, campaign outcomes,
India festival calendar), **rewritten agent skills** over that data, a **chief-of-staff synthesis**
that dedups, resolves conflicts and assigns urgency, a **decisive one-hero-action dashboard**, **real
execution** through the existing marketing engine, **outcome attribution** ("3 of 12 came back ·
₹2,400") feeding the learning loop, and **agent memory** so the roster never nags about something the
owner dismissed last week. Everything stays approve-first, workspace-scoped, on-demand, and
token-frugal by construction.

---

## 1. Verified current state (read this before building)

| Piece | Where | Verified facts |
|---|---|---|
| Engine | `internal/intel/engine.go` (253 ln) | sequential agent runs; `groundFindings` critic; `rankFindings` = one rec per capability, cap **8**, score = impact×confidence/100 × feedback weight [0.5–1.5]; `synthesize()` = one **fast-tier** paragraph |
| Prompts | `internal/intel/agent.go` | anti-fabrication + plain-language guardrails are **composed in code**, not per-prompt; `scopeSnapshot` gives every agent the headline numbers |
| Capabilities | `internal/intel/capabilities.go` | 8 capabilities; `restock_alert` has **no critic precondition** (`critic.go:29` lets it through ungrounded) |
| Snapshot | `internal/bot/intel_store.go` (391 ln) | 11 counters + growth_goals + 5 top + 5 at-risk customers; all live SQL, 0 tokens; `ResolveAudience` cap **500**; `audienceSQL(request_review)` already excludes open complainants |
| API | `internal/httpapi/intel.go` (357 ln) | all owner routes inside the `requireWorkspace` group (`admin.go:38,147–155`); `GET /api/brief` returns the latest persisted brief and only generates when **none exists** — a stale brief from yesterday is served as-is |
| Draft/send | `intel_store.go:338`, `DailyBrief.tsx:143–148` | `SaveRecommendationDraft` stuffs `{draft_message, audience_count}` into the **`outcome`** jsonb; "Send to N" sets `sent[r.id]=true` locally and shows "connect WhatsApp in Marketing" |
| UI | `web/components/DailyBrief.tsx` (163 ln) | flat card list, no urgency, no rupees in framing; `CHAIN_STEPS` (lines 6–14) hardcodes 4 agents and **misses the Care agent** (seeded in `0013`, position 5) |
| Marketing engine | `internal/httpapi/marketing.go` | `createCampaign` **requires a Meta-APPROVED template**; `sendCampaign` gates on `products.WhatsApp` entitlement + `MarketingCreds` connected number; audience = **opted-in contacts filtered by tags** (opt-in compliance is enforced at send time by `ListOptedInContacts`) |
| Schema facts | `migrations/0001_init.sql`, `0004`, `0010` | `orders.items` jsonb (`product_id,name,qty,amount_each,…`); `products.stock` text (`''`=untracked, `'0'`=sold out, `'N'`=count — single source `internal/importer/importer.go:94`); `marketing_campaigns` carries `sent/delivered/read_count`; `reputation_responses(rating, route, handled, created_at, customer_profile_id)`; `customer_profiles(first_seen_at, last_activity_at)` |
| Models | `cmd/server/main.go:218` | `Smart: websiteProvider` = `WEBSITE_LLM_MODEL` (**default flash**) — see §10 flag 1 |

Latest migration on disk: `0018_activation_events.sql`. Next free: **0019** (S1), **0020** (S3).
*(Orchestrator note: because `schema_migrations` tracking means an applied migration must never be
edited, S1's two gated checkpoints use separate files — 0019 = urgency column (checkpoint a),
0020 = prompt reseed (checkpoint b) — and S3's execution migration becomes **0021**.)*

---

## 2. Founder decisions (2026-07-08, LOCKED)

1. **All four slices approved**: S1 Snapshot v2 + prompts + chief-of-staff synthesis → S2 Dashboard v2
   → S3 real execution + outcome attribution → S4 agent memory.
2. **Smart tier stays Gemini 2.5 Pro.** No Claude dependency now; the `llm.Provider` flip stays open.
   (Implementation note: this must be *made* true — see §10 flag 1 — via a dedicated
   `INTEL_SMART_MODEL` env in `internal/config` defaulting to `gemini-2.5-pro`; Pro rejects
   thinking-budget 0, already handled in `internal/llm`.)
3. **The Brief stays ON-DEMAND — no daily scheduler.** But `GET /api/brief` must regenerate when the
   latest brief is stale (generated on a previous day, **Asia/Kolkata** day boundary) so owners never
   see an old brief.

---

## 3. S1 — Snapshot v2 + skill prompts + chief-of-staff synthesis (backend)

**Owner: backend-engineer** (db-architect consult only for the migration review). Additive
migrations only; **no new tables**.

### 3.1 Snapshot v2 — new fields (all 0-token SQL over existing tables)

Extend `intel.Snapshot` (`internal/intel/types.go`) and `BusinessSnapshot`. The snapshot SQL moves to
a new **`internal/bot/intel_snapshot.go`** — `intel_store.go` is at 391 lines and v2 would blow the
~400-line budget (R2). New compact types in `types.go`: `ProductBrief{Name, Qty, RevenuePaise}`,
`StockBrief{Name, Stock, Sold30d}`, `Festival{Name, Date, DaysAway}`, `CampaignBrief{Name, Sent,
Delivered, Read, SentAt}`.

| Field | Type | Source / SQL sketch |
|---|---|---|
| `identity` | string ≤300 chars | assembled **at snapshot time, never stored** (R1 — it's a derived view): workspace name + bot name + first line of `bots.system_prompt` (head ~200 chars) + `website_config` `Business.Tagline`/`About` head. One compact line: what this business is and sells |
| `revenue_prev7d_paise`, `orders_7d`, `orders_prev7d` | int64/int | direct SQL, one query, two filter windows: `sum(amount) filter (where payment_status='paid' and created_at >= now()-'7 days')` vs `… between now()-'14 days' and now()-'7 days'`. **Decision: direct SQL only, no diffing vs previous `business_briefs.metrics`** — the orders table is the single source (R1); persisted-brief diffing drifts |
| `top_products_7d`, `top_products_30d` | []ProductBrief, max **5** each | `select i->>'name', sum((i->>'qty')::int), sum((i->>'amount_each')::bigint*(i->>'qty')::int) from orders o, jsonb_array_elements(o.items) i where workspace_id=$1 and payment_status='paid' and created_at>=… group by 1 order by 3 desc limit 5` (key by `product_id` where present, fall back to name) |
| `declining_products` | []ProductBrief, max **3** | sold in the prior 7d window, ≤ half that qty in the recent 7d |
| `restock_alerts` | []StockBrief, max **5** | top sellers 30d joined to `products` where `stock='0'` or (tracked and `stock::int <= 5`). **This finally grounds `restock_alert`: add the critic precondition** `len(s.RestockAlerts) > 0` in `critic.go` (removes the `default: true` hole for it) |
| `never_sold` | []string, max **5** | active products with no matching paid `orders.items` entry (names only) |
| `abandoned_value_paise`, `abandoned_products` | int64, []string max **5** | `sum(amount) filter (where payment_status not in ('paid','refunded'))` + distinct item names in those orders |
| `aov_30d_paise` | int64 | paid revenue 30d ÷ paid orders 30d |
| `repeat_rate_pct` | int | profiles with ≥2 paid orders ÷ profiles with ≥1 paid order × 100 |
| `new_customers_7d` | int | `customer_profiles where first_seen_at >= now()-'7 days'` |
| `enquiries_7d` | int | `events` (kind='enquiry', created 7d) joined via bots to the workspace. **Median-response-time proxy: DEFERRED** — `events` has no `handled_at` and the only path is a messages self-join; not cheap, marginal signal. Ships as enquiry count + existing needs-reply only |
| `reviews_avg_30d`, `reviews_count_30d` | float, int | `avg(rating), count(*) from reputation_responses where workspace_id=$1 and created_at >= now()-'30 days'` (the Reviews pillar table — there is no separate `reviews` table; see §10 flag 4) |
| `last_campaign` | *CampaignBrief | most recent `marketing_campaigns` row: name + `sent_count/delivered_count/read_count` + `updated_at` |
| `upcoming_festivals` | []Festival | **new `internal/intel/festivals.go`**: static Go table of major India festivals + wedding-season windows for **2026–2027** (Makar Sankranti, Holi, Eid al-Fitr, Raksha Bandhan, Ganesh Chaturthi, Onam, Navratri, Dussehra, Karva Chauth, Diwali, Bhai Dooj, Christmas, Pongal; wedding windows Nov–mid-Dec, mid-Jan–Feb, Apr–Jun). `Upcoming(now, 21*24h)` returns festivals within **21 days**. Deterministic, 0 tokens. ⚠️ Maintenance note: dates must be extended yearly (add 2028 by late 2027) — record as a recurring chore on the board |

`scopeSnapshot` (`agent.go`) mapping: `identity`, trends, festivals → headline block (every agent, same
anti-scope-blindness rationale as v1); product intelligence + abandoned value → `orders` (+
`marketing`); reviews pulse → `customers`; `last_campaign` → `marketing`. Mirror all new fields into
`web/lib/api.ts` `BriefSnapshot` (rides S2, and add the **already-missing `complaints_count`** — §10
flag 8).

### 3.2 Skill prompts v2 (5 rewrites) + seed-update mechanism

Rewrite the five seeded prompts (`care`, `retention`, `sales`, `insights`, `marketing`) against the
richer snapshot, all on one skeleton — **identity → what to look for → how to decide → one
good-output example**. The plain-language and anti-fabrication guardrails **stay composed in
`agent.go`** (verified lines 24–41), never duplicated per prompt (R1). Prompts now direct agents at
the new fields (e.g. sales: abandoned **value** and the products sitting in unpaid orders; marketing:
festival windows + last-campaign outcomes; insights: WoW trend + declining products; care: unchanged
priorities, richer evidence).

**Seed-update mechanism — DECIDED: migration UPDATE-where-unedited.** The reseed migration runs, per
slug, `update intel_agents set skill_prompt=<v2> where slug=$1 and skill_prompt=<exact v1 literal
from 0012/0013>`. Admin-edited prompts no longer match the literal and are left alone; per-workspace
overrides live in a separate table and are untouched by definition. No new rows, no versioning
columns, idempotent. (Rejected: new default rows — duplicates the roster and breaks the
one-slug-one-agent model.)

### 3.3 Chief-of-staff synthesis (replaces `synthesize()`)

New **`internal/intel/synthesis.go`** (move out of `engine.go`; keeps both files under budget, R2).
One **smart-tier** call that sees ALL grounded findings + the FULL snapshot (not the post-dedup recs
only), and returns validated JSON keyed by `capability_id` (unique pre-persist because `rankFindings`
keeps one rec per capability — **the per-capability dedup stays as the deterministic pre-filter**):

```json
{"summary":"2-3 plain sentences, rupees, no jargon",
 "actions":[{"capability_id":"…","urgency":"do_now|today|this_week","drop":false,"reason":""}]}
```

Its job: semantic dedup across capabilities, conflict resolution (an open complaint suppresses/de-tiers
a promo touching the same people — the hard per-person exclusion lands in S3 §5.2), urgency tiers, and
the summary. **Deterministic cage around it (Generator→Validator discipline):**
- unknown `capability_id` refs ignored; recs the model didn't mention keep their deterministic default
  tier (`reply_enquiry`/`address_complaint` → `do_now`; `abandoned_cart_nudge`/`restock_alert` →
  `today`; rest → `this_week`);
- **tier floor: `reply_enquiry` and `address_complaint` are ALWAYS `do_now`** and may never be dropped,
  regardless of model output;
- drops honored only with a non-empty `reason`, and at most half the recs may be dropped;
- parse/LLM failure → full deterministic fallback: default tiers + the existing fast-model one-liner
  (current `synthesize` body survives as the fallback path).

`Recommendation` gains `Urgency string`; persisted via `0019`:
`alter table recommendations add column if not exists urgency text not null default 'this_week';`
(read/write in `SaveBrief`/`ListRecommendations`).

### 3.4 Stale-brief regeneration (founder decision 3)

`getBrief` (`httpapi/intel.go`): after `LatestBrief`, if `brief.GeneratedAt` falls on a **previous
Asia/Kolkata calendar day**, regenerate synchronously (same path as refresh) and return the fresh
brief. Two guards: (a) a **per-workspace singleflight** in the engine (mutex map) so two morning tabs
don't double-generate/double-spend; (b) a **≥60s per-workspace throttle** shared with
`POST /api/brief/refresh` to bound token spend (currently uncapped). S2 makes the initial-load UI show
the ThinkingChain when the GET is slow (>1.5s), so the morning regen reads as "your team is working",
not a hang.

### 3.5 S1 token impact & tests

- **Token impact:** snapshot v2 roughly doubles each agent's user message (~1.0–1.8k tokens scoped).
  Budget: 5 agents × ~2.5k in + ~400 out ≈ **14.5k**, chief-of-staff pass ~4–5k in + ~600 out.
  **Re-baselined 2026-07-09 (S1 checkpoint b) to the measured value: ~21.7–24.7k tokens per full
  brief** — the S1 black-box gate measured real briefs at this range (snapshot v2 is richer than the
  first estimate). The chief-of-staff call now sends only the snapshot **headline** numbers (not every
  list), saving ~0.7k there with no quality loss; we deliberately do **not** downgrade agent model
  tiers to chase the old ≤20k estimate, because the black-box gate praised the current output quality.
  Acceptable at most ~once/day/workspace + throttled manual refreshes. Brief stays persisted = **0
  tokens per dashboard view**. Render = pure substitution.
- **Tests (R7):** unit tests for every new aggregate (live-DB-gated, following
  `internal/bot/intel_store_test.go`); `festivals.go` window/edge/year-rollover tests; the new
  `restock_alert` precondition in `critic_test.go`; synthesis validator table tests (unknown ref,
  tier floor, drop cap, fallback on garbage JSON); `scopeSnapshot` v2 field-mapping test; staleness
  regen test (IST boundary; singleflight); migration idempotence (run twice); prompt-reseed
  leaves an "edited" row untouched.

---

## 4. S2 — Dashboard v2 (frontend)

**Owner: frontend-engineer** (product-designer spec first; founder taste: hates walls of cards and
duplicate blocks — action-first). All changes are **in-place component work on the existing dashboard
route** — no nav/route changes (freeze, §7.3).

- `DailyBrief.tsx` becomes: summary line → **ONE hero action** (the top `do_now`, else top-ranked) as
  a large decisive card → **max 2 secondary** compact rows → "Show N more" collapsible for the rest
  (≤8 persisted). Urgency-tier group labels ("Do now" / "Today" / "This week"). Split the action card
  into `BriefAction.tsx` if the file nears ~400 lines (R2).
- **Rupee framing** in titles/rationales wherever the snapshot provides value (`abandoned_value_paise`,
  product revenue): "₹4,200 is sitting in unfinished orders" — prompts (S1) instruct agents to use the
  real numbers; the UI formats paise with the existing `formatINR` helper (R3 — reuse, don't re-derive).
- **Proof strip**: "This week: N actions → M customers returned · ₹X" fed by S3's aggregate on
  `GET /api/brief`. Until S3 data exists the strip is **hidden entirely** (no zero-noise placeholder).
- **ThinkingChain from the real roster**: fetch `GET /api/intel/agents` (exists) and build steps
  "Reading your business data" → one `"${agent.name} analysing"` per *enabled* agent → "Grounding &
  ranking" → "Writing your brief". Fixes the hardcoded 4-name list that misses the Care agent
  (`DailyBrief.tsx:6–14`, verified). Cache the roster in state; fall back to the generic steps if the
  fetch fails.
- **Initial load**: show the ThinkingChain (not the grey pulse) when the first GET takes >1.5s — this
  is the S1 stale-morning-regen case.
- **Positive healthy/empty state**: a warm "all caught up" with the one gentle growth idea if present —
  never an empty grey box (MANIFESTO: every screen answers "what should I do next?").
- Types: extend `BriefSnapshot`/`Brief`/`Recommendation` in `web/lib/api.ts` (urgency, proof, new
  snapshot fields, the missing `complaints_count`).

**Token impact:** zero (reads persisted data; the roster fetch is a DB read).
**Tests (R7):** `npm run build` green; hero/grouping selection logic extracted into a pure helper and
unit-tested if a test rig exists, else covered by qa-blackbox scenarios (§7.4); mobile pass at 375px
(min-44px targets already in place — keep them).

---

## 5. S3 — Real execution + outcome attribution

**Owner: db-architect (migration) → backend-engineer → frontend-engineer.** Today "Send to N" only
flips local state (`DailyBrief.tsx:146`, verified) and `SaveRecommendationDraft` overloads the
`outcome` column with the draft (verified `intel_store.go:338–344`).

### 5.1 Migration `0021_recommendation_execution.sql` (additive, db-architect final say)

- `alter table recommendations add column if not exists audience jsonb not null default '{}';`
  — resolved audience at approve time: `{phones:[…], count, opted_in_count, campaign_id, sent_at}`.
- `alter table recommendations add column if not exists draft jsonb not null default '{}';`
  — `{message, created_at}`. **`outcome` is repurposed to hold outcomes ONLY** (`{sent, returned,
  revenue_paise, computed_at, final}`); `SaveRecommendationDraft` moves to the new columns. No
  backfill needed — the DB is disposable test data except the live admin/Meera workspaces
  (Test-Data-Freedom), and old `outcome` draft blobs simply become inert.
- Index if needed for attribution scans: `recommendations (workspace_id, status, acted_at)` — measure
  first; the existing `(workspace_id, status, created_at desc)` may suffice at SMB scale.

### 5.2 Execution lanes (reuse the existing engines — no new send path)

New `POST /api/recommendations/{id}/send` (placement: `internal/httpapi/intel_exec.go` — `intel.go` is
at 357 lines; R2). `intel` stays a **leaf package** (imports `llm` only): orchestration lives in
httpapi like `draftRecommendation` does today, with store helpers in `internal/bot/intel_store.go`.

- **Inbox lane** — `reply_enquiry`, `address_complaint`: these are per-person conversations, not
  broadcasts; blasting one canned text at different questions would be fiddly-bad. Execute = navigate:
  the CRM takes the owner to the needs-reply Conversations view / the Reviews feedback tab, with the
  drafted text available as a quick-reply chip (the existing staff-reply path = `Processor.ManualReply`,
  which is the 24h customer-service window — correct and already live). Marking the rec `executed` on
  first staff reply is v2-nice-to-have; v1 marks it when the owner clicks through.
- **Campaign lane** — `winback_whatsapp`, `abandoned_cart_nudge`, `launch_campaign`,
  `recommend_upsell`, `request_review`: create a **DRAFT campaign in the existing marketing engine**.
  Mechanics: resolve the audience (existing `ResolveAudience`, cap 500) → **intersect with
  `marketing_contacts` and tag matching contacts** with a per-recommendation tag (`brain-<rec8>`) →
  `CreateMarketingCampaign(status=draft, audience={tags:[brain-<rec8>]})`. Opt-in compliance is then
  enforced by the engine itself at send time (`ListOptedInContacts`) — we add no second opt-in
  implementation (R3). The UI shows the honest sendable count: "12 match, 9 have opted in to messages".
  - **Approved-template gate (verified constraint):** `createCampaign` requires a Meta-APPROVED
    template. If the workspace has an approved template with ≥1 body variable, bind the Brain's
    drafted message as the literal variable and create the draft campaign, returning `{campaign_id}` —
    the owner reviews & sends in Marketing (or via a send button that calls the existing
    `sendCampaign`, which enforces the **WhatsApp entitlement + connected-number gates unchanged**).
    If not, return `{handoff:"template_needed"}` and deep-link to Marketing → Templates prefilled
    with the drafted text (query param) — honest copy, no dead button.
  - **Complaint-suppression (hard version of the S1 synthesis rule):** every promo-lane audience SQL
    gains the exclusion `request_review` already has (verified in `audienceSQL`): skip customers with
    an unhandled low-rating/feedback row.
- Persist on the rec: `audience` (phones + counts + `campaign_id`). `sent_at` is **derived from the
  linked campaign row** (single source, R1), not duplicated — store `campaign_id` and read the
  campaign's send state; rec flips to `executed` when its campaign leaves `draft`.
- Idempotency: re-approving an already-linked rec returns the existing campaign, never a duplicate.

### 5.3 Outcome attribution (at brief-generation time — no scheduler)

At the start of `GenerateBrief` (before the snapshot), a store method `ComputeOutcomes(wsID)` scans
this workspace's executed/sent recommendations from the last ~30d whose outcome isn't `final`:
audience phones with a **paid order created within 7 days of the campaign send** →
`outcome = {sent, returned, revenue_paise, computed_at, final: sent_at < now()-7d}`. Pure SQL
(`customer_profiles.phone_normalized` ⋈ `orders.customer_profile_id`), 0 tokens.

- **Learning loop:** extend `CapabilityFeedback` SQL to also aggregate `outcome->>'returned'` /
  `outcome->>'sent'`; `Feedback.weight()` gains a conversion factor in **[0.8, 1.3]** (neutral 1.0
  with no send history) multiplied with the existing approve/dismiss weight [0.5, 1.5] — capabilities
  that provably bring customers back rise in `rankFindings`.
- **Proof aggregate:** `GET /api/brief` carries
  `proof: {actions_7d, customers_returned, revenue_paise}` — one SQL aggregate over outcomes in the
  last 7d. Feeds the S2 proof strip.

**Token impact:** zero new LLM calls (the draft call already exists; attribution and campaign creation
are SQL/engine work).
**Tests (R7):** executor lane selection; tag-and-draft-campaign creation (with approved template);
`template_needed` handoff; opt-in intersection counts; complaint exclusion in each promo audience;
idempotent re-approve; attribution window in/out (order at day 6 counts, day 8 doesn't); weight
combination math; migration idempotence; the draft no longer written to `outcome`.

---

## 6. S4 — Agent memory

**Owner: backend-engineer.** Each agent's user message (`buildAgentUserMessage`) gains a compact
**recent-history block**: the last **10** of this workspace's recommendations — one line each,
`title · capability · status · outcome summary` ("won back 3 · ₹2,400" / "dismissed") — via a new
store method `RecentRecommendationHistory(wsID, 10)`. Token-frugal rendering: plain lines, no JSON
keys repeated, ~25 tokens/line → **~+250 tokens per agent, ~+1.3k per brief** (inside the §3.5 20k
budget).

Guardrails, composed in `agent.go` (with the existing ones — R1): *never re-recommend something the
owner dismissed in the last 14 days unless the data changed materially; when a past action worked,
say so and suggest the follow-up.* Deterministic backstop in the engine (LLMs can't be trusted to
self-police): a finding whose capability was dismissed **≥2× within 14 days** is dropped pre-ranking
(the softer single-dismissal case is left to the prompt + the existing feedback weight, because
"data changed materially" is a judgment call).

**Tests (R7):** history-block rendering + token-cap test; the ≥2×/14d suppression rule; prompt
composition test (guardrail present exactly once).

---

## 7. Cross-cutting

### 7.1 Explicit caps & budgets (single place, keep these numbers honest)

| Thing | Number |
|---|---|
| Recommendations per brief (persisted) | **8** (`rankFindings`) |
| Dashboard | **1 hero + 2 secondary**, rest behind "show more" |
| Audience resolution | **500** phones |
| Audience sample shown | **5** names |
| Snapshot lists | 5 top / 5 at-risk customers; 5+5 top products; 3 declining; 5 restock; 5 never-sold; 5 abandoned products |
| Festival lookahead | **21 days** |
| Agent memory | last **10** recs; dismissal window **14 days** |
| Attribution window | paid order within **7 days** of send |
| Full brief generation | **~21.7–24.7k tokens** (re-baselined 2026-07-09 to the S1-gate measurement; was a ≤20k estimate — snapshot v2 is richer; synthesis sends headline-only); **0 tokens/view** (persisted); regen ≥60s apart per workspace |
| Recommendation list API | 50 rows |

### 7.2 Security

All new/changed owner routes (`/brief`, `/recommendations/{id}/send`) live inside the existing
`requireWorkspace` group — every read and write is workspace-scoped (verified pattern,
`admin.go:37–38`). The executor adds **no new send machinery**: live sends flow only through the
existing `sendCampaign` (WhatsApp entitlement + connected number + opt-in) and `ManualReply` (authed
staff reply). `recommendations.audience` holds phone numbers (PII) — it is **never returned by list
endpoints**; responses carry counts + the 5-name sample only (matches today's draft response). The
refresh/regen throttle (§3.4) bounds token abuse. No admin-route changes.

### 7.3 Live bot, Meera, storefront, Meta-review freeze

- The Brain **shares the Supabase DB with the live bot** but touches only read-only SQL aggregates and
  its own tables — no messaging-path, webhook, processor, or registry changes in any slice. Stated for
  the record even though risk is nil by construction.
- **Never** generate test briefs, seed data, or wire campaigns against the live/Meera workspace
  (`smartseller.service@gmail.com`, workspace `9a1345fa-…` — the Meta reviewer's login). QA uses the
  black-box test workspace (`memadmax0309@gmail.com`, "Noida Selon") or fresh seeded workspaces.
- **Freeze posture:** WhatsApp App Review still in flight. No navigation/route changes in any slice
  (S2 is in-place component work on the dashboard; the founder already overrode the freeze for the
  07-05 dashboard redesign, so this posture is confirmed — but nav/routes stay untouched regardless).
  Storefronts: untouched, byte-identical. Migrations are additive + idempotent and touch no
  table the webhook path reads.

### 7.4 QA (qa-blackbox, per slice gate)

Re-run the four v1 black-box businesses (salon · boutique · home-chef · **dry-cleaner healthy trap**)
after S1 — the healthy shop must still get ≤2 gentle ideas and zero fabrications with the bigger
snapshot. New scenarios: festival window (brief 10 days before Diwali mentions it; 40 days before
doesn't); restock trap (sold-out best-seller → alert; healthy stock → the critic now blocks it);
stale-morning regen (yesterday's brief auto-regenerates, IST); dismissed-memory trap (dismiss twice →
gone for 14 days); attribution loop (seeded send + in-window paid order → proof strip shows real
rupees); opt-in compliance (resolved audience member without opt-in is not sent).

---

## 8. Out of scope (explicit — do not build)

- **Daily scheduler / cron briefs** — on-demand + stale-regen only (founder decision 3).
- **Claude smart tier** — Gemini 2.5 Pro only; the `llm.Provider` seam stays open.
- **Website-analytics agent scope** — the `website` data scope stays empty until site analytics land.
- **Google/Meta Ads agents** — only once ad data is ingested (EXECUTION_PLAN §8).
- Also not in v2: LLM critic layer (deterministic critic only), graph/embedding memory,
  median-response-time signal (§3.1), auto-send without approval (approve-first is founder-locked),
  new capabilities beyond the existing 8.

---

## 9. Sequencing & hand-off order

S1 (backend + migrations; db-architect reviews) → S2 (product-designer spec → frontend) →
S3 (db-architect migration → backend → frontend) → S4 (backend). qa-blackbox gates each slice;
security-auditor gates S3 (new send-adjacent surface) and reviews S1's regen throttle. pm-tech-lead
reviews the combined output per slice. Each slice is independently shippable: S1 alone makes today's
UI noticeably smarter; S2 alone makes today's data decisively presented; S3 closes the loop; S4
polishes trust.

**S1 ships as two gated checkpoints (board adjustment, accepted):**
(a) snapshot v2 + festivals + critic + stale-regen + `INTEL_SMART_MODEL` (deterministic, low-risk;
migration 0019 = urgency column) → (b) the 5 prompt rewrites + chief-of-staff synthesis (the riskiest
LLM-behaviour change in the plan; migration 0020 = prompt reseed), with the §7.4 black-box re-run
gating (b) specifically.

---

## 10. Verification notes — analysis claims checked against code (flags, not silent fixes)

1. **"Smart tier stays Gemini 2.5 Pro" — currently NOT true in code.** `cmd/server/main.go:218` wires
   `Smart: websiteProvider`, i.e. `WEBSITE_LLM_MODEL`, which **defaults to flash**
   (`internal/config/config.go:59–62`). Unless Render sets `WEBSITE_LLM_MODEL=gemini-2.5-pro`, the
   "smart" agents run on flash today — and the Brain's tier is coupled to the website builder's model
   choice. S1 must add a dedicated `INTEL_SMART_MODEL` env (in `internal/config`, R1) defaulting to
   `gemini-2.5-pro` to make the founder decision true and decouple the concerns.
2. **"S1 … ~no migration" — slightly wrong.** S1 needs small additive migrations: the
   `recommendations.urgency` column + the skill-prompt reseed UPDATEs. No new tables.
3. **"Current snapshot is ~15 numbers"** — it's exactly **11 counters** + growth_goals + 2×5 customer
   briefs (`types.go:56–74`). Direction unchanged; stating the precise count.
4. **"reviews/reputation_responses"** — there is only `reputation_responses` for the Reviews pillar
   (no `reviews` table); storefront product star-ratings are a separate website concern and out of
   scope here.
5. **Verified exactly as claimed:** `DailyBrief.tsx:146` local-state-only send; `SaveRecommendationDraft`
   overloading `outcome`; ThinkingChain hardcoding 4 agents and missing Care; `restock_alert` ungated
   in the critic; stock semantics `''/'0'/N`; guardrails composed in `agent.go` not per-prompt;
   `GET /api/brief` serving yesterday's brief; all intel routes workspace-scoped.
6. **Not called out in the analysis but load-bearing for S3:** `createCampaign` **requires a
   Meta-approved template**, and campaign audiences are **tags over opted-in contacts** — hence the
   tag-bridge + `template_needed` handoff lane in §5.2. The analysis's "wire into the existing
   marketing engine as a draft campaign" is right but under-specified without this.
7. **"the whole engine, 785 lines"** — non-test engine code is 636 lines (engine 253 + agent 121 +
   types 110 + draft 56 + capabilities 50 + critic 46); ~785 includes tests. Immaterial.
8. **Pre-existing TS gap:** `web/lib/api.ts` `BriefSnapshot` is missing `complaints_count` (the Go
   snapshot sends it). Fix rides S2.

---

## 11. Board adjustments (recommendation only — board not edited)

- **S1 (`baa90634`) — split into two review checkpoints (or two sub-tickets).** S1 bundles four
  concerns: (a) snapshot v2 + festivals + critic + stale-regen (deterministic, low-risk), and
  (b) the 5 prompt rewrites + chief-of-staff synthesis (the riskiest LLM-behaviour change in the whole
  plan — it can regress the hard-won black-box quality bar). Ship (a) first, then (b) against the
  richer snapshot, with the §7.4 black-box re-run gating (b) specifically. One ticket with two gated
  commits is acceptable; one blob review is not.
- **S2 (`a242024e`) — fine as cut**, with two dependency notes: it consumes S1's stale-regen semantics
  (ThinkingChain on slow initial load), and its proof strip ships **hidden until S3 data exists** — do
  not blocker-chain S2 on S3.
- **S3 (`f14c481f`) — fine as one ticket, but enforce the internal order** db-architect (migration) →
  backend (executor + attribution) → frontend (send wiring + proof strip), and add the
  approved-template/`template_needed` lane (§5.2) to the ticket body — as cut, it implies a
  straight-to-campaign wiring that the verified `createCampaign` gate does not allow.
- **S4 (`af029724`) — fine as cut**; smallest slice, keep it last. No resequencing needed overall:
  S1 → S2 → S3 → S4 is the correct value-and-risk order.

---

## 12. S5 — Entitlement-aware suggestions + gentle cross-sell (NEW, founder 2026-07-09)

**Founder intent (verbatim sense):** the Brain should advise a business on the pillars it has
**unlocked**, and only **lightly** cross-sell the pillars it hasn't — *"if the user has unlocked
WhatsApp, give insight to grow via WhatsApp; we can also suggest 'if you build a website here, we can
promote your business like this' — but not in an extended manner, just a promotion/suggestion, and the
suggestion should be related to that pillar."* Plus: when the owner approves an action, the system
auto-builds a **customized template** for that specific suggestion, **auto-selects the exact contact
list** (the people it applies to), the owner **saves** it, it goes for **(Meta) review**, then sends —
**automate this**. (The execution half is S3; S5 adds the entitlement-awareness + cross-sell.)

### 12.1 Entitlement model (verified)
Entitlements live in `workspace_products (workspace_id, sku, state, period, current_period_end, …)`.
`sku` ∈ the `internal/products` SKUs: **`website` · `whatsapp` · `reviews` · `instagram` ·
`marketing`** (`internal/products/products.go:16-20`). A pillar is **active** when a row exists with
`state` active (and, for paid periods, `current_period_end` in the future — confirm the exact active
predicate against the entitlement code, `EntitledTo`). The WhatsApp **marketing** send path rides the
`whatsapp` entitlement (per PRODUCTS_PLAN / memory), not a separate `marketing` SKU — verify.

### 12.2 Capability → pillar gating (the Brain never suggests an action the owner can't execute)
Add a required-SKU tag per capability; the scoping/critic drops any capability whose pillar isn't
active, so an owner only ever sees do-able advice. Proposed map (pm-tech-lead confirms):
- `winback_whatsapp`, `abandoned_cart_nudge`, `launch_campaign`, `recommend_upsell`, `reply_enquiry`
  → **`whatsapp`** (the send/inbox channel).
- `request_review` → **`reviews`**.
- `address_complaint` → `reviews` or `whatsapp` (whichever the complaint arrived through).
- `restock_alert` → **`website`** (storefront/catalogue stock) — or leave ungated (it's an internal
  heads-up, no customer send). Decide.
This reuses the same entitlement gate the marketing engine already enforces at send (R3) — the Brain
gate is *advisory* (don't suggest it), the engine gate is *authoritative* (don't send it).

### 12.3 Gentle cross-sell (the "grow into the next pillar" nudge)
When a pillar is **not** active AND a real signal says it would help, surface **exactly one** low-key
growth suggestion, framed as strategy (never a hard upsell):
- WhatsApp-only + steady orders → *"A website would let customers order 24/7, even when you're closed."*
- Happy customers but **no** Reviews pillar → *"Collecting Google reviews could bring in more walk-ins."*
- Active storefront + no WhatsApp → *"Answer every customer instantly on WhatsApp."*
Rules (founder's "not an extended manner"): **≤1 cross-sell per brief**, always the lowest tier
(`this_week`), never above a real do_now/today action, **suppressed by agent memory (S4)** so it never
nags (don't re-surface a dismissed cross-sell for N days), and only when the owning-pillar data
actually supports the pitch. Executor = **deep-link to `/billing`** to activate the pillar (NOT a
customer message send) — this is the one capability whose "action" targets the owner, not a customer.

### 12.4 Design decisions to lock (pm-tech-lead scope ticket)
1. **Cross-sell modelled as** — (a) new capabilities `crosssell_website`/`crosssell_reviews`/… with a
   billing-deep-link executor, or (b) a dedicated "Growth Advisor" agent, or (c) a deterministic
   synthesis-time injection. *Lean: (a) capabilities* — reuses the whole grounded-capability +
   critic + ranking + memory machinery, and keeps cross-sell honest (grounded on the same signals).
2. **Exact capability→SKU map** (§12.2) + the active-entitlement predicate.
3. **Cross-sell trigger signals + the ≤1/brief cap + the memory suppression window.**
4. **Snapshot:** add `entitlements []string` (active SKUs) to `intel.Snapshot` (0-token read from
   `workspace_products`) — every agent + the cross-sell logic reads it.
5. Interaction with the existing **paywall** (a suggested action for an active pillar always executes;
   a cross-sell action routes to billing) — no double-gating surprises.

**Sequencing:** after S3 (execution) + S4 (memory), because cross-sell honesty depends on both the
capability-execution plumbing and the anti-nag memory. Freeze-safe (advisory + billing deep-link; no
new send path). Token cost: entitlements is one more small snapshot field (~0 added tokens).
