# BRAIN_V2 S2 — Daily Brief "SmartSeller recommends" — Design Spec

**Status**: 🟢 ACTIVE — product-designer spec for BRAIN_V2 S2 (dev-flow `brain-v2`, ticket a242024e).
**Author**: product-designer. **Date**: 2026-07-09. Implements [BRAIN_V2_PLAN.md](BRAIN_V2_PLAN.md) §4.
Read-only spec for the frontend engineer. In-place component work on `web/components/DailyBrief.tsx`
(+ new `web/components/BriefAction.tsx`) — no nav/route changes. **Line numbers below are HINTS —
verify against the current files (page.tsx is edited by parallel sessions).**

## 0. One-paragraph intent
The Brief is the owner's most valuable 30 seconds. It reads top-to-bottom as: **summary (the voice) →
the ONE thing to do (hero) → two more, quietly → everything else folded away.** One decisive card
dominates; nothing else competes with it. The founder's three hates — walls of cards, duplicate blocks,
long mobile stacks — are the acceptance test.

## 1. KEEP / CHANGE / DROP in the current `DailyBrief.tsx`
**KEEP:** the `enabled === false → return null` silent-degrade; the Prepare → `draftRecommendation` →
editable textarea → audience-count flow (becomes the shared draft panel); the `{name}` hint + the
"nothing sends until you review and approve it" footer (verbatim — approve-first reassurance); optimistic
dismiss via `act(r,"dismissed")`; the `min-h-[44px] … sm:min-h-0` thumb-target pattern on every button;
the header (✨ chip + "SmartSeller recommends" + Refresh); the refresh-in-place ThinkingChain swap.
**CHANGE:** `CHAIN_STEPS` hardcoded 4 agents (missing Care) → build from the real roster via
`getIntelAgents()` (§6); flat `recs.map` list → hero + 2 secondary + collapsible (§4); initial grey
pulse → structured skeleton that upgrades to ThinkingChain after 1.5s (§5); raw hex → tokens
(`#10b981`→`var(--emerald)`, `#25D366`→`var(--wa-green)`); empty-state one-liner → the healthy state (§5).
**DROP:** the undifferentiated single list.
**Do NOT build in S2:** real send. The local `setSent(...)` flip + the honest "connect WhatsApp in
Marketing to send" copy STAYS as-is — S3 replaces it. Keep the button honest; do not wire a live send.

## 2. Types to add (`web/lib/api.ts`)
- `Recommendation.urgency: "do_now" | "today" | "this_week"` (S1 ships it on `/api/brief`).
- `Brief.proof?: { actions_7d: number; customers_returned: number; revenue_paise: number }` (S3-fed; optional).
- `BriefSnapshot`: add the S1 fields + the already-missing `complaints_count`. S2 doesn't render most
  snapshot fields, but add `complaints_count` and keep the type honest.

## 3. Token additions (`web/app/globals.css`) — the ONE addition authorised
No warning/amber token exists (raw `#f59e0b` is used inline in page.tsx). Add:
```css
:root {                       /* dark (default) */
  --warn:      #F59E0B;
  --warn-soft: rgba(245,158,11,0.14);
}
[data-theme="light"] {
  --warn:      #B45309;       /* amber-700 — AA-safe as text on the pale tint */
  --warn-soft: rgba(245,158,11,0.12);
}
```
Amber #F59E0B on light `--bg-card` is ~2.1:1 (fails AA for text); the darker light-mode value keeps the
chip label readable. The accent bar (graphic, not text) may use `--warn` in both themes. Only new token.

## 4. Urgency model — rank + colour mapping
Deterministic rank drives ordering AND colour. Extract as a pure, testable helper (§9).

| urgency | label chip | rank | chip bg / text | hero accent bar | secondary dot |
|---|---|---|---|---|---|
| `do_now` | **Do now** | 0 | `--warn-soft` / `--warn` | 4px `--warn` | `--warn` |
| `today` | **Today** | 1 | `--brand-soft` / `--brand` | 4px `--brand` | `--brand` |
| `this_week` | **This week** | 2 | `--bg-hover` / `--text-muted` | none (calm) | `--text-muted` |

Chip: `inline-flex px-2 py-0.5 rounded-md text-[11px] font-bold uppercase tracking-wide`. The tier is the
ONLY colour signal — buttons stay `--brand` regardless. Live-green (`--emerald`) is reserved for the
proof strip and send-success only; never a tier colour.

## 5. Layout, states, hierarchy
Container unchanged: `rounded-2xl p-4 sm:p-5` · `bg --bg-card` · `1px --border` · inner `space-y-4`.
Order: **(1) Header** (keep). **(2) Summary line** — `text-sm sm:text-[15px] leading-relaxed`,
`--text-secondary`, under header; hidden during `thinking`. **(3) Body** — one state:
- **`loading` (<1.5s):** structured skeleton — `h-4 w-2/3` summary bar + one `h-28` hero block + two
  `h-12` rows, `rounded-xl animate-pulse bg --bg-hover`.
- **`thinking` (refresh, OR initial load still pending >1.5s):** ThinkingChain (§6) in `rounded-xl p-4
  bg --bg-hover`. The >1.5s upgrade is the S1 stale-morning-regen case — reads "your team is working."
- **`empty` (0 recs):** warm block (reuse emerald pattern): `bg rgba(35,180,134,0.08)`, `1px
  rgba(35,180,134,0.18)`, ✅ + **"You're on top of things — SmartSeller is watching for new
  opportunities."** Summary still renders above if present. Never a grey box.
- **`healthy` (recs exist but none `do_now`/`today` — only `this_week`):** warm lead-in `text-sm
  --text-secondary` — **"All caught up — here's one idea when you have a minute:"** — then the top
  `this_week` rec as the hero in calm variant (no amber, `this_week` chip, no accent bar). Remaining go
  behind Show more.
- **`active` (≥1 `do_now`/`today`):** hero + secondary + collapsible.
- **`prepared-draft`:** any action's Prepare expands its draft panel inline, replacing that action's
  button row (identical in hero and secondary).

**Active layout top→bottom:** (1) HERO = `sorted[0]` (§7). (2) SECONDARY = `sorted[1..2]` compact rows
(§8), no group header (each row carries its own urgency dot). (3) "Show N more" — full-width `min-h-11
text-xs font-semibold --text-muted` toggle, `N = sorted.length - 3`, only when N > 0; expanded region
groups the remainder under small tier headers (`text-[11px] font-semibold uppercase tracking-wide
--text-muted` + tier dot) — grouping lives ONLY here. (4) Proof strip (S3) — slim receipt above footer,
ONLY when `brief.proof && proof.actions_7d > 0`: `text-xs`, "This week: 4 actions → 3 customers returned
· ₹2,400" with numbers in `--emerald`, connective words `--text-muted`, on `rounded-lg px-3 py-2
bg --bg-hover`. Hidden until S3 data exists — no zero placeholder. (5) Footer reassurance — keep.

## 6. ThinkingChain from the real roster
On mount, `getIntelAgents()` → cache in state. Steps: `"Reading your business data"` → for each enabled
agent ordered by position: `` `${agent.name} analysing` `` → `"Grounding & ranking"` → `"Writing your
brief"`. Real seed names: **Customer Care, Retention Specialist, Sales Specialist, Insights Analyst,
Marketing Strategist** (5, not 4). Filter `enabled`, sort by `position`. On fetch failure, fall back to a
generic 5-step list (include "Customer Care analysing"). Keep the existing 850ms paced animation + ✓/ping/
number dot styling; only the label source changes.

## 7. Hero card anatomy
Container: `rounded-xl p-4 bg --bg-hover`, `1px --border`, + **`border-left: 4px solid <accent>`** (§4).
For `do_now` add `box-shadow: 0 8px 24px -14px rgba(245,158,11,0.35)`. `this_week`/healthy: no accent, no
shadow. Vertical stack: (1) Urgency chip. (2) Title `mt-2 text-lg sm:text-xl font-bold tracking-tight
--text-primary`, ≤2 lines (rupee stake reads big because the whole title is bold 18-20px and the backend
embeds the ₹ figure — do NOT re-format; `formatINR` is only for numbers WE render, i.e. proof revenue).
(3) Rationale `mt-1 text-sm --text-secondary line-clamp-3`. (4) Actions `mt-3`: **Prepare** primary
`bg --brand text-white text-sm font-semibold rounded-lg px-4 py-2.5 min-h-[44px]` hover `--brand-hover`;
**Dismiss** secondary text button `--text-muted`→hover `--text-secondary` `min-h-[44px]`; mobile (<640)
Prepare `w-full`, Dismiss full-width beneath; `sm`+ inline. (5) Prepared-draft panel (replaces actions):
`rounded-lg p-3 bg --bg-card` (recessed vs bg-hover hero), `1px --border`, `space-y-2`; label `text-[11px]
uppercase tracking-wide --text-muted` "Ready to send · N customers (Aarti Joshi, …)"; textarea `rows-3
bg --bg-hover 1px --border --text-primary`; `{name}` hint `text-[10px] --text-muted`; Send `bg --wa-green
text-white min-h-[44px]` (S2 fake-send + honest copy); success `--emerald`; Dismiss text button beside it.

## 8. Secondary row anatomy (compact, max 2)
Shared component with hero — build `BriefAction` with `variant: "hero" | "row"` up front (avoids
duplication). Row: `flex items-center gap-3 rounded-xl px-3 py-2.5 min-h-11`, flat (no fill — hero stays
dominant), separated by container `space-y-2`. **Urgency dot** `h-2 w-2 rounded-full` tier colour (a dot,
not a chip). Text (`min-w-0 flex-1`): title `text-sm font-semibold --text-primary truncate`; rationale
`text-xs --text-muted truncate` (1 line). **Prepare** compact text `text-[11px] font-semibold --brand
min-h-11`. **Dismiss** `✕` icon `h-11 w-11 --text-muted`. Prepare expands the same draft panel inline.
**Hierarchy contract:** exactly one raised/bordered/accented card (hero) then a quiet flat list — if you
can't tell the hero from the rows at a glance, the spec failed.

## 9. Selection helper (pure, unit-testable)
```ts
const RANK = { do_now: 0, today: 1, this_week: 2 } as const;
function selectBrief(recs: Recommendation[]) {
  const sorted = [...recs].sort(
    (a, b) => (RANK[a.urgency] - RANK[b.urgency]) || (b.impact_score - a.impact_score)
  );
  const healthy = sorted.length > 0 && sorted.every(r => r.urgency === "this_week");
  return { hero: sorted[0] ?? null, secondary: sorted.slice(1, 3), more: sorted.slice(3), healthy };
}
```
Unit-test: hero picks top `do_now` over a higher-impact `today`; healthy true only when all `this_week`;
stable tie-break by impact.

## 10. Responsive
- **375px:** single column; hero title wraps to 2 lines, rationale `line-clamp-3`; all actions ≥44px;
  Prepare full-width, Dismiss beneath; secondary rows single-line-truncate title + rationale (no h-scroll);
  Show-more full-width. Card sits in the dashboard `order-2` slot (after "Needs you now", before "Recent
  activity") — don't change that ordering.
- **768px (`sm`):** summary 15px; hero actions inline; secondary rows show rationale.
- **1280px+ (`lg`):** DailyBrief in the right column (`col-span-5`), beside left `col-span-7`. The
  `:has()`/`empty:hidden` full-width fallback already handles an empty right column — don't touch it.
Content-resilience: 8 recs → hero + 2 + "Show 5 more"; 60-char name truncates; `audience_count === 0`
disables Send (keep `disabled` + `opacity-50`); empty `rationale` renders title-only, no gap.

## 11. Cross-card duplication — FOUNDER-TASTE FIX (locked by orchestrator)
The dashboard's **"Needs you now"** card renders, from separate data, `reply` ("3 customers are waiting")
and `winback` ("5 customers haven't bought in 30 days") — which now DUPLICATE the Brain's `do_now` "Reply
to 3 waiting customers" and `this_week` "Win back 5 quiet regulars" on the same screen. **Resolution
(orchestrator-directed):** make the **Brain (DailyBrief) the single home for customer/revenue actions.**
In page.tsx, drop `reply` and `winback` from `actionTodos` so "Needs you now" carries only
operational/setup nudges the Brain does not cover (connect WhatsApp, publish site, add products — the
`golive`/`setup`/bot-setup tones). One-line filter change. The two surfaces must NOT echo each other on
one viewport. Coordinate the exact `actionTodos` filter with pm-tech-lead at review.

## 12. Freeze + 0-token
In-place component work on the existing dashboard route; no nav/route/default-theme changes; storefronts
untouched. Only files outside the two components: the 2-line token add in `globals.css` (§3), types in
`api.ts` (§2), and the §11 `actionTodos` filter in page.tsx. Render is 0-token (persisted data + a paced
CSS animation over a DB roster read).

## 13. Deliberately OUT
Real send (S3); rendering the rich snapshot as visible widgets (that's a wall of cards — the snapshot's
job is smarter recs, not chrome; only `complaints_count` added to the type, not shown); per-tier group
headers at the top (grouping confined to Show-more overflow); a separate proof/history panel (proof is one
slim S3-gated line); dismiss-undo/snooze (memory is S4; optimistic dismiss stays).

## Files
- `web/components/DailyBrief.tsx` (rewrite target)
- `web/components/BriefAction.tsx` (new — hero/row variants)
- `web/app/page.tsx` (placement + the §11 "Needs you now" `actionTodos` de-dupe)
- `web/app/globals.css` (add `--warn`/`--warn-soft`, §3)
- `web/lib/api.ts` (types §2)
