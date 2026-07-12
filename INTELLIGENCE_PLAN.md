# INTELLIGENCE_PLAN.md — the Brain (SmartSeller Growth Intelligence Engine)

**Status**: 🟡 DESIGN (v1 shipped 2026-06-29) — **superseded-in-part by
[BRAIN_V2_PLAN.md](docs/plans/BRAIN_V2_PLAN.md)** (2026-07-08): the five-layer architecture below
stands; §5 "weekend v1 scope" and the §6 open decisions are resolved there. Architecture for the
multi-agent reasoning layer that turns the unified business
data into conclusions + recommended actions. The manifesto's "experienced business management team" and
"Daily Business Brief," realized.
**Created**: 2026-06-28. **Subordinate to** [MANIFESTO.md](MANIFESTO.md) (Intelligent Business Management +
Daily Business Brief) and [EXECUTION_PLAN.md](EXECUTION_PLAN.md) (this is Stage B/C, properly architected).
**Reads**: the unified customer spine (`customer_profiles`, shipped) + orders/products/reviews/marketing.

> **Founder ask (2026-06-28):** a proper LLM/AI graph mechanism — many AI agents work together, read every
> business carefully step-by-step, know our capabilities (what SmartSeller can do), and conclude/recommend.
> A layered "memory graph"–style structure. A **major core** of the product. Build over the weekend with good
> models (open to going beyond Gemini for this). Architecture must not be boxed in by today's design.

---

## 0. What it is, in one paragraph

The Brain is a **multi-agent reasoning engine**. For each business it (1) assembles a compact, structured
**Business Context** from the spine (who the customers are, what they bought, what's happening), (2) gives a
team of **specialized AI agents** that context + a catalog of **what SmartSeller can do**, (3) each agent
reasons over its domain (sales, retention, marketing, operations, insights) and proposes **findings + a
recommended action drawn from the capability catalog**, (4) a **synthesizer** dedups, ranks by business
impact, and emits the **Daily Business Brief**: yesterday's numbers + today's prioritized, one-tap actions.
Approved actions execute via existing engines (WhatsApp/marketing), and outcomes feed back so the Brain
**learns what works** for that business. It is model-agnostic and token-frugal by construction.

---

## 1. The five layers (the "graph")

```
  ┌─────────────────────────────────────────────────────────────────────┐
  │ 5. EXECUTION + FEEDBACK   approve-first actions → existing engines →  │
  │                           outcomes logged → learning ("what worked")  │
  ├─────────────────────────────────────────────────────────────────────┤
  │ 4. ORCHESTRATION + SYNTHESIS   run agents → dedup → rank by impact →   │
  │                                Daily Business Brief + next-best-actions│
  ├─────────────────────────────────────────────────────────────────────┤
  │ 3. AGENT TEAM   Sales · Retention · Marketing · Operations · Insights │
  │                 (each: focused role + structured I/O, validated JSON)  │
  ├─────────────────────────────────────────────────────────────────────┤
  │ 2. CAPABILITY REGISTRY   declarative catalog of what SmartSeller can DO│
  │                          (win-back, campaign, upsell, review-request…) │
  ├─────────────────────────────────────────────────────────────────────┤
  │ 1. KNOWLEDGE / BUSINESS CONTEXT   structured snapshot assembled from   │
  │    the spine: metrics, segments, signals, entities + relationships     │
  └─────────────────────────────────────────────────────────────────────┘
            ▲ reads the UNIFIED SPINE (customer_profiles + linked rows) — single source
```

### Layer 1 — Knowledge / Business Context (the "graph", v1)
A typed `BusinessContext` assembled from the relational spine via SQL aggregates — **not** a separate graph
DB (overkill at SMB scale; revisit a graph/embedding store only when semantic memory demands it). It is the
*relationships we already have* (customer→orders→products, customer→channels→touchpoints→ads,
customer→reviews) rendered as a compact, **token-frugal** snapshot:
- **Metrics**: revenue (yesterday/7d/30d), orders, conversion, repeat rate, AOV, response time.
- **Segments**: new / active / at-risk / dormant / VIP (computed from the spine, not LLM).
- **Signals**: abandoned checkouts, stale high-value customers, low-stock-on-bestseller, unanswered chats,
  rating dips, opted-in audience size.
- **Entities**: top customers, top/declining products — as summaries, never raw row dumps.
Internal package `internal/intel/context` (leaf; reads the store). Pure aggregation = **0 LLM tokens**.

### Layer 2 — Capability Registry (what SmartSeller can DO)
A declarative Go catalog so every recommendation is **actionable**, not abstract advice. Each capability:
`{id, title, description, preconditions, inputs_needed, executor}` — e.g. `winback_whatsapp`,
`abandoned_cart_nudge`, `launch_campaign`, `recommend_upsell`, `request_review`, `restock_alert`. Executors
**reuse existing engines** (marketing campaign worker, ManualReply, etc.). Agents may only recommend
capabilities that exist → no hallucinated actions. This is also the "knows our capabilities" the founder asked for.
Package `internal/intel/capabilities`.

### Layer 3 — Agent Team (the "AI management team") — DATA-DRIVEN + ADMIN-EDITABLE
**The roster is data, not code** (founder, 2026-06-28): agents live in an `intel_agents` table and are
**edited from the admin panel** — exactly like `bots` (DB config + UI editor). The admin can add a specialist,
**edit its skill (prompt)**, set its model tier and data scope, enable/disable it. The orchestrator loads the
enabled roster and runs each as a focused LLM call (skill prompt + its Context slice + the capability catalog),
returning **validated JSON** (Generator→Validator discipline — no free-form prose). Each agent row:
`{slug, name, description, skill_prompt (editable), model_tier (fast|smart), data_scope, allowed_capabilities,
enabled, position}`.

Seeded starter roster (all editable):
- **Retention** — win-back, repeat-purchase, churn risk.
- **Sales/Conversion** — abandoned carts, high-intent leads, upsell/cross-sell.
- **Insights** — performance summary, anomalies, "what changed."
- **Marketing** — campaign/audience ideas (→ **ad-spend analysis** when ad data lands, EXECUTION_PLAN §8).
- **Website analytics** — landings, traffic→buyer conversion (when site analytics land).
- **Google Ads / Meta Ads** specialists — analyze ad data, recommend scale/pause/creative (when ad data lands).

Each emits `findings[]` → `{observation, recommended_capability_id, target (audience/customer), rationale,
impact_estimate, confidence}`. Package `internal/intel`. **Admin panel `/admin/agents`** = the roster editor.

**Per-business customization (one-on-one mapping, founder 2026-06-28).** Every business has different goals,
so each workspace gets its **own** intelligent system — not one global config. Two levels:
- **Global templates** (`intel_agents`) — the default roster + skills the admin maintains ("initially similar
  skills to all businesses").
- **Per-business overrides** (`workspace_intel_agents`) — a workspace can override any agent's **skill prompt**,
  enable/disable it, and set a per-agent **goal**; NULL = inherit the global template. Effective agent =
  template ⊕ override.
- **Business goals** (`workspaces.growth_goals`) — a short owner-set statement of what THIS business wants
  (e.g. "grow repeat customers", "fill weekday slots"); fed into every agent's context so the whole roster
  pulls toward that business's goal.
Agents can be product/channel-oriented (a "push the website" sales agent, a "WhatsApp closer", a "Google Ads
analyst") — all just rows with editable skills. A central default keeps new businesses productive from day one.

### Layer 4 — Orchestration + Synthesis
An orchestrator runs the agents (parallel where independent), collects findings, then a **synthesizer agent**
dedups overlapping recommendations, ranks by **North Star impact** (revenue · conversion · CLV · repeat ·
efficiency · satisfaction), and produces the **Daily Business Brief** (yesterday's numbers + today's
top N actions). Deterministic ranking where possible; LLM only for synthesis/wording. Package
`internal/intel/orchestrator`.

### Layer 5 — Execution + Feedback (the "memory")
Recommended actions are **approve-first, one-tap** (founder-locked): owner reviews → execute via the
capability's executor. Every recommendation + its outcome is logged (`recommendations` table). The outcome
("win-back sent → 3 of 12 bought") feeds back into ranking and becomes the business's **memory of what
works** — the seed of the learning graph. v1 logs + simple outcome attribution; richer learning later.

---

## 2. Model strategy (tiered, model-agnostic)

Everything sits behind the existing swappable `llm.Provider`, so models are a per-task choice, never a
lock-in (the architecture invariant the founder asked for):
- **Cheap tier (extraction agents)** — high-volume, structured, low-judgment → `gemini-2.5-flash` (current).
- **Strong tier (synthesis / ranking / judgment)** — low-volume, high-judgment → a stronger model.
  Candidates: `gemini-2.5-pro` (already integrated, low cost) or **Claude (Sonnet/Opus)** for best reasoning.
  Decision pending (see §6). The interface makes this a config flip, not a rewrite.
- **Token discipline (founder cares):** agents read Context **summaries**, never raw rows; runs on a
  **schedule** (daily) or on-demand, not per page-view; the Brief is **cached/persisted**; per-workspace
  token budget + logging (reuse the `bot_usage` pattern). Target: a full daily Brief ≈ a few k tokens/business.

---

## 3. Data model (additive, spine-anchored)
- `recommendations` (workspace_id, kind, capability_id, title, rationale, target jsonb, impact_score,
  status: suggested|approved|dismissed|executed, outcome jsonb, created_at, acted_at).
- `business_briefs` (workspace_id, brief_date, metrics jsonb, generated_at) — the persisted morning brief.
- *(later)* `customer_touchpoints` for ad attribution (EXECUTION_PLAN §8) — feeds the Marketing agent.
All workspace-scoped, FK-cascade, additive/idempotent, schema-source = prod parity (the §2 quality bar).

## 4. Scheduling
A daily job computes + persists each active workspace's Brief (in-process scheduler or cron, reusing the
warm-keep pattern); the CRM dashboard reads the persisted Brief (fast, 0 tokens/view) + an on-demand
"refresh" that recomputes. Material events (new abandoned cart) can enqueue a lighter incremental update later.

## 5. Weekend v1 scope (shippable, then iterate)
1. `internal/intel/context` — BusinessContext assembler from the spine (0-token aggregates) + tests.
2. `internal/intel/capabilities` — registry of ~6 capabilities wired to existing executors.
3. `internal/intel/agents` — Retention + Sales + Insights agents (validated JSON I/O).
4. `internal/intel/orchestrator` — run + synthesize → Brief + ranked actions; persist.
5. `recommendations` + `business_briefs` tables (migration 0012).
6. CRM: the dashboard Daily Brief becomes **real** (persisted Brief + one-tap approve→execute via marketing engine).
7. Tiered models behind `llm.Provider`; per-workspace token logging; everything gated by the §2 quality bar.
**Out of v1 (fast-follow):** Marketing/ad-spend agent, Operations agent, the learning/feedback ranking, graph/embedding memory.

## 6. Decisions needed before building (§ "don't face architecture issues")
1. **Strong-tier model** for synthesis/judgment: Gemini 2.5 Pro (cheapest, integrated) vs add Claude
   (best reasoning, new dependency + cost) vs both (flip per workspace/plan). *Recommendation: ship v1 on
   Gemini Pro behind the interface; add Claude as a config-flip strong tier for premium once proven.*
2. **Weekend scope**: the full v1 above, or a thinner first cut (Context + 1 agent + Brief) to validate the
   loop before the full roster.
3. **Run cadence**: daily scheduled Brief (recommended) vs on-demand-only for v1.
