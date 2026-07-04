# DOCS_CENTER_PLAN.md — the CRM Documentation Center

**Status:** 🟢 ACTIVE — scoped 2026-07-04 (pm-tech-lead). **Board:** dev-flow `docs-center`.
**Founder ask:** end-user documentation of ALL pillars, "like Facebook/Google have for their panels" —
well-organized, users find everything themselves.
**Framing:** the Documentation Center **is the existing Help Center grown up** — same `/help` route,
same content library, upgraded shell + full pillar coverage. No second surface (R3); no nav change
(⛔ Meta-review freeze — renaming "Help"→"Documentation" is PARKED post-review); `web/lib/help`
remains the single source (R1).

**⚠️ Truth emergency found at scope time:** the live help center claims Razorpay is "coming", billing
is "contact support", and SmartSeller has "four channels" — all stale (per-merchant Razorpay shipped
migration 0022; self-serve `/billing` live; Reviews is the 5th pillar). The truth-pass in DC-S2 is the
highest-priority content work, not polish.

## Information architecture (v1)

**10 categories** (render only when non-empty): Getting started · Website & storefront · WhatsApp AI ·
Products & orders · **Reviews (NEW)** · Customers (Wave 2) · Instagram (overview v1; how-tos gated on
IG go-live) · Marketing (overview v1; how-tos Wave 2) · **Billing & your plan (NEW)** ·
Troubleshooting. The old `account` category dissolves (share-link → WhatsApp AI; plan → Billing).

**v1 ≈ 33 articles** (18 existing truth-passed/moved + ~15 new; full list with abstracts in the scope
— see the dev-flow scope ticket). Priority order by user pain: connect WhatsApp (#1 support driver) →
"Your first week" activation article → billing/paywall trio → website build+publish → catalogue →
Reviews ×5 (shipped pillar, zero docs, physical QR dependency) → orders/payments truth-fix →
troubleshooting ×2 → orientation updates.

**Article anatomy upgrades** (`/help/[slug]`): keep breadcrumbs/lede/related/support-footer; add
on-this-page TOC (sticky right rail lg+, disclosure on mobile; only when ≥3 sections), prev/next
within category, "Was this helpful?" (thumbs; down → prefilled mailto — zero backend), optional
"Updated <date>", and a **docs rail** (persistent left in-content rail on lg+: categories + articles,
current highlighted — this is what makes it feel like a documentation center; the frozen CRM sidebar
is untouched).

**Hub `/help`:** hero search + popular stay; category cards link to real category pages.
**Category pages:** `/help/<category>` — the existing `[slug]` route dispatches category-vs-article
(slugs disjoint, build-time test). **All 18 existing URLs preserved. Zero new top-level routes.**

## Content architecture (decisions)

- **Typed TS modules, split per category** — `web/lib/help/` (types.ts, primitives.tsx + NEW
  Steps/Warning/Figure/Table, one file per category, index.ts preserving the exact current export
  surface). MDX rejected: bodies interpolate config (`{WEBHOOK_URL}` etc.), Next 16 unfamiliarity
  (web/AGENTS.md), and TS gives build-time slug/link integrity. **Adding an article = append one
  object to one category file** (how Website-v4 slices will document themselves).
- **Content model:** `sections?: [{id,title,body}]` (TOC derives from it; body XOR sections enforced
  by unit test), `updated?`, `related?`.
- **Search:** existing client-side AND-substring stays (fine at ~40 articles); add category titles to
  the haystack + group results by category. Body-text search = follow-up.
- **Screenshots deferred:** `Figure` primitive ships with styled placeholders; real screenshots wait
  for CRM_IA (post-review new chrome) so they're shot once. Stale screenshots are worse than none.
- **GUIDE.md folds in:** after content wave 1, docs/reference/GUIDE.md becomes a pointer to
  `app.smartseller.in/help`; `web/lib/help/` is THE single end-user docs source.

## Tickets (dev-flow `docs-center`)

| Ticket | Owner | Deliverable |
|---|---|---|
| DC-S0 | product-designer | Docs shell design spec: hub, category, article anatomy (rail/TOC/prev-next/feedback/Figure), mobile collapse behaviour, gated-pillar availability-note pattern; dark tokens; 375px audit |
| DC-S1 | frontend-engineer | Shell + content architecture: `web/lib/help/` split (surface-preserving), slug-dispatch + category pages + generateStaticParams, anatomy upgrades, docs rail, search tweaks, mailto feedback, slug/body-xor-sections unit tests; `npm run build` green; no content edits beyond mechanical moves |
| DC-S2 | frontend-engineer (writes) + pm-tech-lead (truth+tone review per batch) | Content wave 1: truth-pass all 18 existing + ~15 new per IA; MANIFESTO §2.1 voice (SmartSeller-as-doer, never "AI agent"); writer verifies every claimed button/label against the live pages; GUIDE.md fold-in |
| DC-S3 | qa-blackbox + security-auditor | QA: crawl every slug, prev/next/TOC/breadcrumbs, search scenarios ("reviews qr", "go live", "payment", "template"), 375px, both themes, 10 random how-to claims reproduced against the live CRM. Security (light): no secrets in content, freeze untouched, mailto injection-safe, no new deps |
| DC-S4 | pm-tech-lead | Final review: ship / fix-then-ship / block |
| DC-S5 (Wave 2) | frontend + pm, qa delta | Marketing how-tos ×4, Customers ×2-3, payments deep-dive (after owner-facing Razorpay copy resolved), Instagram how-tos ×3 (**additionally gated on IG go-live**) |

**Out of bounds:** `site/` (parallel agent works there), `internal/`, DB, `web/middleware.ts`,
nav/sidebar/theme. Commits limited to `web/lib/help*`, `web/app/help/`, `docs/reference/GUIDE.md`,
doc-index updates.

## Post-review follow-ups (parked, in order)
1. Sidebar "Help" → "Documentation" rename (bundle with CRM_IA).
2. Screenshot wave (after CRM_IA chrome lands).
3. Public docs site (`smartseller.in/docs`, reusing the content modules — new public surface;
   coordinate with the site/ agent).
4. Body-text search + highlighting. 5. Real feedback telemetry. 6. One docs ticket per shipped
   Website-v4 slice (added to v4's definition of done). 7. Vernacular docs (mirrors the v4 decision:
   not now).

**Cut from v1:** MDX/CMS, docs versioning, video embeds, AI answer-bot, per-article analytics, i18n,
in-docs product tours.
