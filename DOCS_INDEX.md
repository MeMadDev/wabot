# DOCS_INDEX.md — the map of all project docs

Too many markdown files to scan? Start here. Grouped by purpose; **bold = read-first.**
Layout (done 2026-06-29): 8 entry/vision docs at root; everything else under `docs/` — see the bottom note.

## 🧭 Start here (entry + active)
- **[README.md](README.md)** — project overview / quickstart.
- **[CLAUDE.md](CLAUDE.md)** — architecture reference for AI agents (read first when coding).
- **[HANDOFF.md](HANDOFF.md)** — live "what's done / what's next" (resume here each session).
- **[docs/plans/PHASE1_LAUNCH.md](docs/plans/PHASE1_LAUNCH.md)** — 🟢 **ACTIVE (2026-11-21): launch the WhatsApp bot only to the first 100 businesses** — scope, what's hardened, launch checklist, onboarding + live-gate runbooks.
- [docs/plans/CRM_ASSISTANT_PLAN.md](docs/plans/CRM_ASSISTANT_PLAN.md) — Brain upgrade + Meera in the CRM (A1 ✅ shipped 2026-11-21; next B1+B3 → B2+B4 → A2).
- [docs/plans/COPY_RECOMMENDATIONS.md](docs/plans/COPY_RECOMMENDATIONS.md) — 🟡 PROPOSED site/CRM titles + descriptions (current → recommended; "AI sales assistant", no channel names) — awaiting founder.
- [EXECUTION_PLAN.md](EXECUTION_PLAN.md) — 🗄️ historical July sprint (superseded by PHASE1_LAUNCH).
- **[INTELLIGENCE_PLAN.md](INTELLIGENCE_PLAN.md)** — 🟡 DESIGN: the Brain (multi-agent Growth Intelligence Engine).

## 🌟 Vision & strategy (the "why")
- **[MANIFESTO.md](MANIFESTO.md)** — founder north star: Business Growth OS (source of truth for positioning).
- **[MANIFESTO_ALIGNMENT.md](MANIFESTO_ALIGNMENT.md)** — gap map + sequencing from manifesto → plan.
- [BUSINESS_IDEA.md](docs/reference/BUSINESS_IDEA.md) — market, GTM, competitive, financials.
- [PRD.md](docs/reference/PRD.md) — product spec + phased plan.

## 🛠️ Process & reference (how we build / operate)
- [TEAM.md](docs/reference/TEAM.md) — roles, SOP, definition-of-done.
- [DESIGN.md](docs/reference/DESIGN.md) — design rationale.
- [RUNBOOK.md](docs/reference/RUNBOOK.md) — setup & deploy procedures.
- [GUIDE.md](docs/reference/GUIDE.md) — end-user walkthrough.
- [TEST.md](docs/reference/TEST.md) — testing notes/procedures.
- [TOKENS.md](docs/reference/TOKENS.md) — LLM token/cost strategy.
- [ARCHITECTURE_AUDIT.md](docs/reference/ARCHITECTURE_AUDIT.md) — schema/route/consistency audit (debt tracker).
- [ADMIN_FEATURES.md](docs/reference/ADMIN_FEATURES.md) — admin panel + observability.

## 📋 Plans (active / upcoming pillars)
- [WHATSAPP_PILLAR_BACKLOG.md](docs/plans/WHATSAPP_PILLAR_BACKLOG.md) — the WhatsApp pillar's itemised backlog (Phase 1 product).
- [RANK_ON_GOOGLE_PLAN.md](docs/plans/RANK_ON_GOOGLE_PLAN.md) — Reviews → Rank on Google (built on an unmerged branch; post-Phase 1).
- **[WEBSITE_V4_PLAN.md](docs/plans/WEBSITE_V4_PLAN.md)** — ✅ SHIPPED (S1–S11, Jul 2026; post-Phase 1 delivery): the builder that wins switchers — product import, section registry/blocks/presets, design system, Shopify-familiar editor, AI chat-to-edit. Board: dev-flow `website-v4`.
- [docs/research/](docs/research/) — WEBSITE_V4_MARKET_RESEARCH.md + PRODUCT_IMPORT_RESEARCH.md (verified 2026-07-04; feed WEBSITE_V4_PLAN).
- [INTEGRATIONS_PLAN.md](docs/plans/INTEGRATIONS_PLAN.md) — one-click OAuth onboarding (WhatsApp Embedded Signup ✓, Instagram, Google).
- [WHATSAPP_EMBEDDED_SIGNUP_SETUP.md](docs/plans/WHATSAPP_EMBEDDED_SIGNUP_SETUP.md) — Embedded Signup setup steps.
- [MARKETING_PLAN.md](docs/plans/MARKETING_PLAN.md) — WhatsApp marketing (M0–M3 ✓); evolves into ad-intelligence (EXECUTION_PLAN §8).
- [PAYMENTS_DELIVERY_PLAN.md](docs/plans/PAYMENTS_DELIVERY_PLAN.md) — per-merchant Razorpay ✓; Shiprocket delivery next.
- [PRODUCTS_PLAN.md](docs/plans/PRODUCTS_PLAN.md) — per-pillar packaging + entitlements/billing (shipped).
- [PILLARS_PLAN.md](docs/plans/PILLARS_PLAN.md) — making the live pillars best (activation journey).
- [CRM_REFRAME_PLAN.md](docs/plans/CRM_REFRAME_PLAN.md) — CRM reframe toward the Business Growth OS feel.
- [CRM_IA.md](docs/plans/CRM_IA.md) — 🟡 CRM nav restructure (partly superseded — Meta review passed; parts already shipped).
- [ADMIN_TASKS_LOGGING_PLAN.md](docs/plans/ADMIN_TASKS_LOGGING_PLAN.md) — admin Tasks board + Logs/Analytics.
- [RESTRUCTURE_PLAN.md](docs/plans/RESTRUCTURE_PLAN.md) — repo restructure + docs architecture + security hardening.

## 🗄️ Archive
- [docs/archive/](docs/archive/) — fully-shipped plans kept for history (WEBSITE_PLAN, WEBSITE_V2/V3, REVIEWS_PLAN, CRM_PLAN, …).

---

**Folder layout (done 2026-06-29):** only **8 entry/vision docs stay at root** (README, CLAUDE, HANDOFF,
EXECUTION_PLAN, INTELLIGENCE_PLAN, MANIFESTO, MANIFESTO_ALIGNMENT, DOCS_INDEX). Everything else moved under
`docs/`, with all cross-links updated in lockstep:
- `docs/reference/` — stable reference + process (DESIGN, PRD, TEAM, TOKENS, RUNBOOK, GUIDE, TEST,
  ADMIN_FEATURES, ARCHITECTURE_AUDIT, BUSINESS_IDEA).
- `docs/plans/` — active/upcoming plans (INTEGRATIONS, MARKETING, PAYMENTS_DELIVERY, PILLARS, PRODUCTS,
  RESTRUCTURE, ADMIN_TASKS_LOGGING, CRM_REFRAME, WHATSAPP_EMBEDDED_SIGNUP_SETUP).
- `docs/archive/` — fully-shipped plans kept for history.

New docs: entry/vision at root, everything else under the right `docs/` subfolder; add a one-line pointer here.
