# WEBSITE_V4_S5_EDITOR_UX_SPEC.md — section tree · add-drawer · undo/redo

**Status:** ✅ APPROVED (2026-07-05). **Author:** product-designer. **For:** frontend-engineer.
**Parent:** [WEBSITE_V4_EDITOR_SPEC.md](WEBSITE_V4_EDITOR_SPEC.md) (§A0/A4).
**Scope:** inside `web/app/website/editor/` + editor components + **one additive, output-neutral export**
on the storefront renderer. No new registry knobs / theme / nav / route / default-generation changes.
0-token render preserved (previews reuse the same data→DOM SiteRenderer). Freeze-safe. **Zero new deps.**

## 0. Files
| File | Action |
|---|---|
| `web/components/website/editor/SectionTree.tsx` | NEW — left tree (sections + block children, DnD, eye, delete, add-section trigger, empty state) |
| `web/components/website/editor/AddSectionDrawer.tsx` | NEW — drawer/sheet: mini-render preview cards + search + add-block chooser |
| `web/components/website/editor/useEditorHistory.ts` | NEW — undo/redo stack hook (coalescing + shortcuts) |
| `web/components/website/editor/sectionMeta.ts` | NEW — editor-only `SECTION_BLURBS` + `ADD_ORDER` + `SAMPLE_PRODUCTS` |
| `web/components/website/SiteRenderer.tsx` | EDIT (additive) — export a render-neutral `SectionPreview` wrapping the existing local `SectionView`. **No output change.** |
| `web/app/website/editor/page.tsx` | EDIT — swap inline section-list for `<SectionTree>`; route `update()` through the history hook; add undo/redo/reorderSection/reorderBlock/addBlock handlers + toolbar + shortcuts; open the drawer; add `selectedBlock` |
| `web/components/website/editor/SectionPanel.tsx` | EDIT (small) — accept `focusBlock` → scroll-to + pulse that block's card |

## PART 1 — Section tree
Replaces the section-list part of the current `leftNav` (page.tsx ~238–271); keeps the Theme/Business/SEO/
Checkout nav + "Start over". Removes the `+ {label}` chip-wrap and `↑/↓`-only rows.

**Row (36px desktop / ≥44px coarse pointer):** drag handle (6-dot grip, drag starts ONLY here) · disclosure
caret (only for types with blocks: testimonials, price-list, hours-location, trust-strip, booking-cta,
offer-festival — else 16px spacer) · label (registry `def.label`, truncate; hidden → `--text-muted` +
"· hidden") · eye toggle (always shown when hidden, else hover; `⌘/Ctrl+Shift+H`) · delete (hover; inline
confirm, no window.confirm; on coarse pointer moves into a `⋮` overflow menu w/ Move up/down). Selected =
`--brand-soft` + 2px `--brand` left accent + `--brand` label. Rows `tabIndex=0 role=button` (Enter/Space
select, Alt+↑/↓ move).

**Block child rows (indented ~20px, under an expanded section):** read the section's storage shape — legacy
(`def.legacy`) → `section.items`; S4 → `section.blocks` (`{type,settings}[]`; price-list flat category/row
in stored order). Row = scoped grip + label (`blockDef.label · firstText`, reuse `blockPreview()`) + delete;
NO eye (blocks have no `visible`). Click → `onSelectBlock(i,blockIdx)` selects the section + pulse-jumps to
that block card in SectionPanel. Bottom: `+ Add {blockLabel}` row (disabled + "Max N" at `block.max`).

**"+ Add section":** full-width dashed button under the list → opens AddSectionDrawer. Optional soft cap at
20 sections (FLAG: optional server `maxSections` — not required).

**Block jump/pulse:** SectionPanel gains `focusBlock?` → `scrollIntoView` + a one-shot `.pulse-ring`
(box-shadow keyframe 900ms). Reuse existing inline block editors (ItemBlockList/CanonicalBlockList); keep
their `↑/↓/✕`.

**DnD (HTML5, zero-dep):** row `draggable`, `onDragStart` guarded by a `pointerDownOnHandle` ref (grip
`onPointerDown` sets it) → cancel drag if not from the handle. Dragged row `opacity-40`; list `select-none`;
2px `--brand` drop line at the insertion gap (from `clientY` vs row midpoints). Sections reorder among
sections; blocks only WITHIN their section (reject cross-section → snap-back). Commit = splice-move,
selection follows. Snap-back on self/outside/invalid. Autoscroll near edges (SHOULD). **Touch/keyboard
fallback (required — native DnD is mouse-only):** Alt+↑/↓ move (announce via `aria-live=polite`); the `⋮`
overflow menu offers Move up/down (44px). This makes reorder work at all 3 breakpoints.

**States:** empty (0 sections → "No sections yet" card + prominent + Add section; never blank), mid-drag,
selected, hover, focus-visible, disabled-at-max.

## PART 2 — Add-section drawer
**Preview = real scaled mini-render of the preset (DECISION), themed with the merchant's CURRENT
config.theme.** Why: it's the same 0-token data→DOM substitution already running; personalised (each store
sees ITS brand); zero drift vs hand-made thumbnails; bounded cost (cards inert `pointer-events-none
aria-hidden inert`, mounted only while open, `content-visibility:auto; contain-intrinsic-size:0 160px`,
reuse already-loaded fonts).

**The one renderer touch (additive, render-neutral, freeze-safe):** `SectionView` is a local fn in
SiteRenderer.tsx — add `export function SectionPreview({config, section, products})` that computes
ds/style/scheme/primary/accent/wa exactly as SiteRenderer's `.map()` call site and renders ONE
`<SectionView … editorPreview/>` (no header/footer/FontLoader/announcement; null section-anchor ids to
avoid dup ids). Published render unchanged (only adds an export). *Fallback:* replicate the ~8 lines +
call renderS4Section + a legacy switch (duplicates logic — the export is preferred single-source).

**Card:** synthetic single-section config: `theme`=current, `business`=current, `sections=[presetSection
seeded via existing seedSectionSettings() + addSection block-seeding]`, `products`=real catalogue OR
`SAMPLE_PRODUCTS` (3 placeholders) when empty. Render into a fixed 1024px wrapper `transform:scale(w/1024);
origin top-left`, cropped by `overflow-hidden`, height 160px (desktop)/140px (mobile). Card = preview frame
(inert) + Label (`def.label`) + one-line blurb (`SECTION_BLURBS[type].description`, line-clamp-1). Click →
`addSection(type)` (existing handler — seeds full preset, selects, opens panel), close, scroll tree to new row.

**Search + order + empty:** pinned "Search sections…" field, client filter over label+description+type+
`keywords`. Order via `ADD_ORDER` (India-P0 first): hero · services(Featured products) · price-list ·
google-reviews · whatsapp-banner · booking-cta · hours-location · trust-strip · offer-festival · gallery ·
about · testimonials · contact · cta. No results → "No sections match '{q}'".

**"+ Add block" (§2.5, lighter — no previews):** single allowed type → insert directly; multiple (only
price-list: category|row) → small popover (desktop)/mini-sheet (mobile) of labelled rows. Respect
`block.max`. New hoisted page handler `addBlock(sectionIdx, blockType)` (parallels CanonicalBlockList.add),
shared by tree + panel.

**Responsive drawer:** ≥1024 left-anchored 400px drawer over a dimmed canvas (site visible behind), Esc +
focus-trap + return focus; <1024 bottom sheet ~90vh, grab handle, sticky search, full-width cards.

## PART 3 — Undo/redo (`useEditorHistory.ts`)
`useEditorHistory(initial) → {config, update(next, coalesceKey?), reset(cfg), undo, redo, canUndo,
canRedo}`. Internals: `past[]` (≤50, drop oldest), `present`, `future[]`. **Rule: never mutate config in
place** (edits are already copy-on-write). Route `page.update()` through the hook: push present→past, clear
future, setDirty(true). **Coalescing:** `update(next, coalesceKey)` — same key within 700ms → replace
present without a new past entry. Text-like controls (kinds text|textarea|richtext) pass
`sec:{i}:{settingId}`/`theme:{field}`; STRUCTURAL edits (add/remove/reorder section/block/product, toggle
visible, pick scheme, apply Look) pass NO key → discrete steps. `reset(cfg)` clears past+future (new baseline).

**Autosave interplay (explicit):** history is in-memory only; autosave/save/publish persist bytes, never
touch the stack; autosave does `setSite/setDirty` and never `setConfig` (keep it that way) → cannot disturb
undo. Undo/redo mutate config → setDirty → the existing autosave effect re-arms → undone state autosaves in
~30s (durable). **Do NOT clear history on autosave/Save/Publish** (this beats Shopify, whose undo dies on
save). Cross-session recovery = the existing Version-history/autosaves (restore-to-draft); the stack itself
doesn't survive a full reload (acceptable).

**Shortcuts/toolbar:** `Cmd/Ctrl+Z` undo, `Cmd/Ctrl+Shift+Z`/`Ctrl+Y` redo (window listener, preventDefault;
SUPPRESSED while the add-drawer/PublishModal/History drawer is open). Two icon buttons `↶ ↷` in the top bar
left of History, disabled per canUndo/canRedo. After undo/redo **clamp selection** into range (never point
at a removed section/block).

## PART 4 — Responsive (extends built modes)
≥1024 three-pane: tree in the 224px left rail; add = left drawer; undo/redo in top bar; blocks expand
inline. <1024 bottom-tab (Edit/Preview/Theme): Edit tab holds the full tree; add = full bottom sheet;
undo/redo = two ≥44px top-bar icons (History/Save/Publish in the `⋯` sheet); reorder via `⋮` Move up/down;
select section → settings full-width w/ `‹ Back` (existing mobileFocus); select block → same + pulse.
Tablet 768–1023: same bottom-tab shell (the S2 optional 56px icon-rail is NOT built — S5 doesn't need it;
spec-compatible if it lands later). Universal: ≥44px coarse targets, truncate, previews scale to width (no
h-scroll at 320px), visible focus, aria-live reorder announcements.

## 5. Deps: NONE. (FLAG optional, not S5: `@dnd-kit/core`+`/sortable` ~12kb for true touch-drag parity —
ship zero-dep first, revisit on merchant feedback.)

## 6. No registry/theme/section changes. Reuse UI tokens (--brand/-soft, --bg-*, --border, --text-*,
--emerald). Two editor-only maps in sectionMeta.ts (NOT the Go↔TS contract): `SECTION_BLURBS` (below) +
`SAMPLE_PRODUCTS`. FLAG: blurb ideally becomes a Go `SectionDef.Description` later (single source; kept
client-side for S5 to avoid a contract change mid-freeze). Respect `block.max` + `product_list.max_items`
client-side; optional soft ~20 section cap.

**SECTION_BLURBS** (≤~60 chars, benefit-first, SmartSeller-as-doer): hero "A bold headline, image and
button — your first impression." · services "Show your best products in a shoppable grid." · price-list "A
tidy menu of your services and prices." · google-reviews "Your live Google star reviews, front and centre."
· whatsapp-banner "A big 'Message us on WhatsApp' band." · booking-cta "Let customers book an appointment
on WhatsApp." · hours-location "Opening hours, address and a map." · trust-strip "Badges that reassure: UPI,
COD, secure checkout." · offer-festival "Highlight a festival offer with an honest countdown." · gallery "A
photo grid of your work or products." · about "Tell your story with a photo and a few lines." · testimonials
"Quote happy customers in their own words." · contact "Invite customers to call, message or visit." · cta
"One clear prompt to chat, book or buy." (keywords per type for search: menu→price-list, map/timings→
hours-location, reviews/stars→google-reviews, badges/upi/cod→trust-strip, sale/diwali/countdown→offer-festival, …)

## 7. Kept out: block-level hide (no `visible` on blocks — schema change; S6); copy/paste + duplicate
section (cheap follow-up); true touch-drag (arrows/menu cover it); block-chooser mini-previews (labelled
list is lighter); registry `description` field (client-side for now); AI add-by-describing (later pillar);
cross-page move (one page/store); hard section cap UI.

## 8. Compliance: freeze respected (inside /website/editor; the only renderer change is an additive
output-neutral `SectionPreview` export → published storefronts + Meta-reviewer byte-identical; no nav/route/
default change); 0-token render (previews = same data→DOM; lazy-mount + content-visibility for INP on
mid-range Android); Shopify-familiar tree+drawer+undo, personalised previews, full states, ≥44px, no
h-scroll at 320px, keyboard + aria-live, undo survives saves.
