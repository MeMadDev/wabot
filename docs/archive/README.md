# Archived plans and history

These are **point-in-time documents for work that has shipped**, plus the old hand-off log.
They're kept for history — *how* and *why* we built each thing — but they are **not** current
state and **not** instructions. For what's live now, read [docs/kb/STATE.md](../kb/STATE.md);
to find the right doc for a task, [docs/kb/INDEX.md](../kb/INDEX.md).

| File | What it is | Status |
|---|---|---|
| [HANDOFF_HISTORY.md](HANDOFF_HISTORY.md) | The old `HANDOFF.md` (June–December 2026) and the pre-slim `CLAUDE.md`, verbatim | moved 2026-12-10 |
| [CRM_PLAN.md](CRM_PLAN.md) | Dark CRM sidebar shell, dashboard, onboarding | ✅ shipped |
| [WORKSPACE_PLAN.md](WORKSPACE_PLAN.md) | Workspace isolation + self-serve signup (Phase F) | ✅ shipped |
| [WEBSITE_PLAN.md](WEBSITE_PLAN.md) | Shared catalogue (F.5) + Website Builder MVP (G1) | ✅ shipped |
| [WEBSITE_V2_PLAN.md](WEBSITE_V2_PLAN.md) | Templates, image upload, customer accounts (W-A…W-E) | ✅ shipped |
| [WEBSITE_V3_PLAN.md](WEBSITE_V3_PLAN.md) | Builder v3 + marketing-site overhaul + storefront commerce | ✅ shipped |
| [REVIEWS_PLAN.md](REVIEWS_PLAN.md) | Reviews pillar — Google reputation via QR | ✅ shipped (OAuth phase deferred) |
| [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) + `WEBSITE_V4_EDITOR_SPEC`, `_S4_SECTIONS_SPEC`, `_S5_EDITOR_UX_SPEC`, `_S6_SECTIONS_SPEC`, `_S9_MULTIPAGE_SPEC`, `_S10_CODE_CAGE_SPEC`, `_S10_EDITOR_UX_SPEC` | Website builder v4 (S1–S11) and its slice specs | ✅ shipped Jul 2026; moved 2026-12-10 |
| [WEBSITE_AI_V2_PLAN.md](WEBSITE_AI_V2_PLAN.md) | Website AI v2 (composition, critique, chat-to-edit, brand extraction) | ✅ shipped Jul 2026; moved 2026-12-10 |
| [WEBSITE_FLEX_SECTION_SPEC.md](WEBSITE_FLEX_SECTION_SPEC.md), [WEBSITE_SECTION_OPTIONS_SPEC.md](WEBSITE_SECTION_OPTIONS_SPEC.md), [WEBSITE_TEMPLATE_REFRESH_SPEC.md](WEBSITE_TEMPLATE_REFRESH_SPEC.md) | FLEX section, section display options, template refresh | ✅ shipped Jul 2026; moved 2026-12-10 |
| [BRAIN_V2_PLAN.md](BRAIN_V2_PLAN.md) + `BRAIN_V2_S2_DASHBOARD_SPEC`, `_S3_SENDFLOW_SPEC`, `_S5_SPEC` | Brain v2 (Growth Intelligence Engine) and its slice specs | ✅ shipped 2026-07-12; moved 2026-12-10 |

The "Status" line inside some of these files still says ACTIVE or DRAFT: that was true when it
was written. They were moved on the strength of the ship records in the old `CLAUDE.md` /
`HANDOFF.md` (now in `HANDOFF_HISTORY.md`).

## Shipped plans that are still in `docs/plans/` (on purpose)

Code comments cite these paths, and one citation sits in a migration that must never be edited.
Moving them needs a sweep of those comments first (a ticket), so they stay for now:
`PRODUCTS_PLAN.md`, `DOCS_CENTER_PLAN.md`, `DOCS_CENTER_DESIGN_SPEC.md`,
`WEBSITE_V4_S7_ONBOARDING_SPEC.md` (cited by `migrations/0018_activation_events.sql`),
`WEBSITE_V4_S8_ASSISTANT_SPEC.md`.

## Links that still point at the old `docs/plans/` location (2026-12-10)

Files outside the scope of the move, to be fixed by their owners: `DOCS_INDEX.md`,
`INTELLIGENCE_PLAN.md`, `docs/research/WEBSITE_V4_MARKET_RESEARCH.md`,
`docs/research/PRODUCT_IMPORT_RESEARCH.md`, and in `docs/plans/`: `WHATSAPP_UX_PLAN.md`,
`WEBSITE_DOMAINS_LANDING_PLAN.md`, `WEBSITE_V4_S7_ONBOARDING_SPEC.md`,
`WEBSITE_V4_S8_ASSISTANT_SPEC.md`, `DOCS_CENTER_DESIGN_SPEC.md`.

Code and migration comments cite the moved plans by bare file name (about 136 places, e.g.
`BRAIN_V2_PLAN §5.1`), never by path, so those citations still resolve by a name search here.

Internal links in archived files point back up with `../../` to the root docs and `../plans/`
to plans that are still live.
