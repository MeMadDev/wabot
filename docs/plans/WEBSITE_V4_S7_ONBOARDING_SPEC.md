# WEBSITE_V4_S7_ONBOARDING_SPEC.md — import-first onboarding + activation funnel

**Status:** ✅ APPROVED (2026-07-05). **Author:** product-designer. **For:** frontend-engineer (build) +
backend-engineer/db-architect (activation events). **Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) S7;
research in [WEBSITE_V4_MARKET_RESEARCH.md](../research/WEBSITE_V4_MARKET_RESEARCH.md) Area 4.

**Freeze-safe:** content inside 3 existing routes (`/`, `/website/new`, `/website/editor`); no new
nav/route/default-theme; `?import=<jobId>` query param is not a route change. 0-token (only the existing
single generateWebsite call). Voice = SmartSeller-as-doer (§2.1: "SmartSeller is building your store",
never "our AI"). **Zero new deps** (confetti hand-rolled; QR via the already-present qrcode.react).
Breakpoints 360/768/1280, ≥44px, ≥16px inputs, no h-scroll at 320px.

## FLOW 1 — import-first /website/new wizard
**Screen 1 (fork):** PRIMARY card "Bring your store across" — a hero URL field + the ownership checkbox
("This is my store…", reuse StartForm's `owns` gate) + CTA "Bring my store across →" (disabled until URL
+ owns). SECONDARY card "Start from scratch — describe your business" (today's business-name + describe +
VoiceInput → today's exact generate() path). Stacked (primary dominant), max-w-2xl, never two-column.
Business name is one source; never block import on a name (derive from the store title/OG, rename later).

**Concurrency (no new backend, client-orchestrated):** on "Bring my store across", fire `startImport(url)`
AND `generateWebsite({business_name, template, theme, description:"", url})` in the SAME tick. Import lane
polls getImport every 1.5s; at preview_ready with NO hard warning → auto `confirmImport(jobId,{})` (owner
attested; re-import non-destructive); currency warning → the one decision card (§1.6). Draft lane awaits
generate → saveWebsite → navigate to `/website/editor?import=<jobId>` WITHOUT waiting for import `done`.
The editor polls the job + shows a non-blocking pill until done; product sections are data-driven so
imported items appear as they land. Draft gates the reveal (need something to show); slow image re-hosting
finishes invisibly in the editor.

**Screen 2 (Building — two lanes):** extend BuildingScreen. Lane A "Designing your store" = the existing
BUILD_STEPS ticker. Lane B "Bringing your products across" driven by job.status: pending/fetching →
"Detecting… ✓ {source} found", reading → "Reading your products… (N found)", importing → "Re-hosting your
photos… N of T", done → "✓ N products ready", failed → inline degrade (§1.5). 360 stacks; ≥768 may go
side-by-side.

**Screen 3 (Reveal):** editor renders the site with THEIR real products. Non-blocking import pill
(🔄 → ✓ "{imported} products added · Review products", auto-dismiss ~6s; failed>0 → "{failed} skipped").
One-time "Your store is ready" card (brand-soft, fade-up) → highlights Publish.

**§1.5 failure degrade:** import failed (WAF/password/unsupported 422) → Lane B flips to a CSV-upload
recovery card (reuse StartForm CSV + sample link → startImportCSV); **Lane A keeps running and still
reveals** (worst case = sample products the owner replaces — "never blank" holds).

**§1.6 currency gate (only interrupt):** reuse ImportModal's currency overlay; keep-as-is → confirmImport
{currency_decision:"keep"}; cancel → skip products, continue draft+samples. Never blocks Lane A.

**§1.7 limits:** URL http(s) ≤2048 single-host (server SSRF caps, S1); business name 1–60 (add cap);
description ≤1000 (MAX_DESC); ownership required before any import call.

## FLOW 2 — activation checklist (dashboard, aimed at FIRST ORDER)
Rework `SetupChecklist` → `ActivationChecklist` with a progress ring. 3 steps (research: keep 3, first
auto-completed, aim at first order not "complete setup"):
1. **Your store is ready** — done when `site.exists` (auto ✓ after generation) → "Preview & edit".
2. **Make it yours** (add products & connect WhatsApp) — done when products>0 AND WhatsApp connected;
   products auto-tick for switchers; two-dot sub-row shows which half is pending; never blocks.
3. **Go live & get your first order** — done when orders>0; if unpublished → "Go live" (PublishModal),
   if live → "Share your store" (ShareButton: copy · WhatsApp · QR via QRCodeCanvas).
A switcher lands **2/3 done** (store ✓, products ✓). Ring = complete/3 (`--brand` arc, `--emerald` check).
Deferred group (collapsed "After your first order": domain, SEO, shipping). 360 ring above rows; 768 ring
inline-left; 1280 right rail (or IS the dashboard for a new workspace). All-done → slim "🎉 first order"
strip → normal dashboard.

**Celebrations (new `web/components/Celebrate.tsx`, dep-free, reduced-motion-aware, once-only):**
- **Moment A (publish/go-live):** hook the editor doPublish success → confetti + go-live card ("🎉
  {business} is live!" + live URL + share kit + COD line). Also a one-time next-dashboard banner.
- **Moment B (first order — the retention milestone, BIGGER):** dashboard detects first-ever order →
  full-width banner + confetti "🎉 Your first order! ₹{amount} from {customer}" → "Reply on WhatsApp" /orders.
Once-only via the backend `celebrate[]` signal (below) or localStorage `ss:celebrated:{event}` fallback.

## FLOW 3 — COD-first framing (copy only, no payment feature)
1. PublishModal under the address field: "Go live today — take Cash-on-Delivery orders right away. You can
   add online payments whenever you're ready." 2. Checklist step 3 helper (unpublished): "No payment setup
   needed to launch — start with Cash-on-Delivery." 3. Go-live card chip: "Taking COD orders now · add
   online payments anytime." Outcome+relief+control, CCPA-safe (no urgency).

## Activation ladder — BACKEND CONTRACT (the one real backend ask)
No activation-event infra exists today. The checklist done-states derive from existing data (site.exists/
products/published/orders) — they need NONE of this; events are for funnel measurement + clean once-only
celebrations.

| Event | Fires when | Fire point (SERVER — don't trust client for funnel) |
|---|---|---|
| `signup` | workspace/account created | workspace creation |
| `draft_generated` | a site draft first generated+saved | generateWebsite/saveWebsite handler (both paths) |
| `published` | store goes live (post-paywall) | publishWebsite handler on success |
| `first_edit` | first editor change AFTER draft_generated | first save/autosave where a draft already existed |
| `first_order` | workspace's first-ever order | public order-create path, guarded once |

**Additive + idempotent:** `activation_events` table: workspace_id, event text, created_at, meta jsonb;
**partial unique (workspace_id, event)** so re-fires are no-ops + funnel counts clean. Emit helper at the 5
points (server-side). Once-only celebration signal: cheapest = a `celebrate: string[]` on the existing
GET /api/website (or dashboard stats) response listing fired-but-unacked milestones + a tiny
`POST /api/activation/ack` to clear; if out of scope, the frontend uses localStorage. Everything else rides
EXISTING endpoints (startImport/getImport/confirmImport/generateWebsite/saveWebsite/publishWebsite/
listOrders/dashboardStats).

## Kept out: pre-submit live platform detection (needs a new endpoint; Lane B shows detection already);
blocking per-row preview on the happy path (non-blocking "Review products" after reveal — ownership
attestation is the gate); domain/SEO/shipping in the checklist (deferred); WhatsApp/IG catalog import in
onboarding (catalog_management App Review); a confetti npm lib; any nav/route/theme change.

## Reuse (no parallel system): ImportModal (StartForm/PreviewPane/currency gate) + ImportPreviewTable +
warnings.ts; BuildingScreen + BUILD_STEPS; SetupChecklist + ShareButton + DailyBrief; PublishModal +
doPublish; qrcode.react (QRCodeCanvas, already a dep); tokens + animate-fade-up + matchMedia
reduced-motion (sections.tsx:112 pattern). Key files: web/app/website/new/page.tsx, web/app/page.tsx,
web/app/website/editor/page.tsx, web/components/website/editor/PublishModal.tsx, web/components/import/*,
NEW web/components/Celebrate.tsx.
