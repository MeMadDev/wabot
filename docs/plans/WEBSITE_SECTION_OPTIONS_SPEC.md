# WEBSITE_SECTION_OPTIONS_SPEC.md — Per-section display options ("make it yours")

**Status:** SPEC — ready to build. **Author:** product-designer (2026-07-09).
**For:** backend-engineer (registry defs + `Appearance` flag + vocab gating + tests) and
frontend-engineer (SnapCarousel + renderer branches + editor grouping).
**Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) · builds on the S6 gallery-upgrade pattern
([WEBSITE_V4_S6_SECTIONS_SPEC.md](WEBSITE_V4_S6_SECTIONS_SPEC.md) §8) and the S4 hero extras.
**Founder ask (2026-07-09):** "give the user different options for how they want cards or each
section — like the gallery has square/round image options — add these kinds of features to EACH
section, make the website more customizable, keep the user free."

**Freeze-safe:** every option is a bounded `KindSelect`/`KindCheckbox` whose **default = today's exact
render**; each renderer enters its new branch ONLY when a non-default value is set (the proven S6
gallery `upgraded` guard), so a config that sets nothing is **byte-identical** — published stores and
the Meta-reviewer DOM unchanged. **0-token render** (pure data → React; no LLM at render). **Colours
never leave the scheme cage** (carousel dots/arrows use `C.*` roles only). **No new validator code**
(closed enums ride the existing `ValidateValue`/`normalizeSettingsMap` machinery).

---

## 0. The design position

Two businesses on the same template must not look like twins. Today the section library is rich in
*content* knobs but thin in *display* knobs: only gallery (aspect/columns), hero (layout/overlay/
align), team (layout/shape), google-reviews (grid/carousel) and a few style toggles exist. The
biggest storefront surface — the **product grid** — has **zero** display options; testimonials have
none; the flex composer can't slide.

This spec adds **18 bounded display options across 11 sections** and deliberately leaves **12
sections untouched** (restraint is design — §3 names every skip with a reason). The flagship moves:

1. **Per-section product-card style** (`services.card_style`) — the five proven card variants
   (overlay / flat / bordered / elevated / editorial) become an owner choice, not only a template fate.
2. **Carousel as a shared layout value** (`layout: grid|carousel`) on services, gallery,
   testimonials, offer-festival and **flex** — reusing the shipped google-reviews snap-x pattern.
   Flex + instagram blocks + carousel = the founder's "6 reels sliding one by one".

## 1. THE prompt-budget strategy (decide first — this gates everything)

Measured 2026-07-09 (`go test -run '...PromptBudget'`):

| Prompt | chars | est tokens | budget | headroom |
|---|---|---|---|---|
| Compose (system+user) | 15,882 | 3,970 | 5,000 | ~1,030 tok |
| **Critique** (system+user) | **19,894** | **4,973** | **5,000** | **~27 tok (108 chars)** |
| Assist (system+user) | 10,669 | 2,667 | 5,000 | ~2,300 tok |

Naively adding 18 options to `sectionVocab` (~30–60 chars each ≈ 700+ chars) **busts the critique
tripwire immediately**. Decision — **option (a), the `Appearance` flag, adopted decisively**:

**1a. New registry field** (`internal/website/registry.go`):
```go
// Appearance marks a pure-visual display option: the editor groups it under an
// "Appearance" header, and the GENERATION vocab (compose/critique) omits it.
// The AI designs content + structure; owners tune appearance in the panel —
// and Assist still sees these in the focused section's vocab, so chat requests
// like "make my reviews slide" work.
Appearance bool `json:"appearance,omitempty"`
```

**1b. Vocab gating** (`assist_prompt.go` + `generate.go`): `sectionVocab(def, forAssist bool)` —
`planVocabulary()` (compose + critique, generate.go ~154) passes `false` → skip `st.Appearance`
settings; the assist FOCUSED-section line (assist_prompt.go ~182) passes `true` → full vocab.

**1c. All 18 new options are `Appearance: true`** ⇒ compose/critique prompts stay **byte-identical**
(tripwires stay at 3,970 / 4,973). Assist grows by ≤ ~140 chars only when the focused section is
one of the option-rich ones — trivially inside its 2,300-token headroom.

**1d. Paired compaction (buys back headroom for the future):** in the *generation* vocab only, drop
the per-setting `KindImage` suffix `"(leave empty — the owner uploads photos in the editor)"`
(≈52 chars × ~7 non-legacy image settings ≈ **360 chars ≈ 90 tokens freed in compose AND critique**).
It is redundant there — the compose SAFETY RULES already command "NEVER invent an image URL … leave
image/url settings out entirely". **Keep the suffix in the assist vocab** (`forAssist=true`), where
per-setting hints prevent refusals. Critique lands at ≈4,883 with ~117 tokens of real headroom.

**1e. AI still *designs* with the flagship option — via a preset, not vocab:** add ONE curated
preset, `flex-reel-carousel` ("Instagram reel strip": `layout:"carousel"`, `columns:"3"`, 3 empty
`instagram` blocks — empty embeds show the designed placeholder per the S6 add-section contract).
Preset ids already ride the generation vocab (~20 chars, paid for by 1d), so compose/assist can add
a sliding reel strip by preset id without ever seeing the `layout` setting.

**1f. The standing rule (enforce in review):** any FUTURE `Appearance:false` setting must ship with
an equal-or-greater vocab compaction — the 5,000 tripwires are the law, never raised.

**1g. Tests (backend-engineer):** `TestGenerationVocabOmitsAppearance` (no appearance id appears in
`planVocabulary()`), `TestAppearanceDefaultsFreezeSafe` (every `Appearance` setting has a `Default`
and it maps to the legacy render), and the three existing budget tripwires unchanged.

## 2. Shared machinery (build once)

**2a. Shared enums (Go, `registry_sections.go` idiom):**
- `layoutOptions() = opts("grid", "carousel")` — shared by services/gallery/testimonials/
  offer-festival/flex (google-reviews already uses these exact values; same ids, same meaning).
- `ratioOptions()` (exists: `4-3|1-1|16-9|3-4`) — reused by `about.ratio`.
- `cardStyleOptions = opts("auto","overlay","flat","bordered","elevated","editorial")` — services only.
- `imageAspectOptions = opts("auto","square","portrait","landscape")` — square→`aspect-square`,
  portrait→`aspect-[3/4]`, landscape→`aspect-[4/3]` (the gallery vocabulary, minus `wide` — a 16:9
  product card reads as a banner, not a card).

**2b. `SnapCarousel` (NEW, `web/components/website/sections.tsx`)** — generalise the shipped
ReviewsCarousel (~236–313) into a shared leaf. **Do NOT refactor ReviewsCarousel itself in this
slice** (freeze; fold it in later behind its own QA pass).
- Props: `slides: ReactNode[]`, `C: ColorFns`, `ariaLabel: string`,
  `slideClass = "w-[85vw] sm:w-[45%] lg:w-[31%]"` (the reviews geometry: 1 card + peek at 360,
  2 at 768, 3 at 1280).
- Scroller: `flex snap-x snap-mandatory gap-4 overflow-x-auto pb-2 px-[7.5vw] sm:px-0`
  `[scrollbar-width:none] [&::-webkit-scrollbar]:hidden`; each slide `shrink-0 snap-center`;
  `tabIndex=0 role="region" aria-roledescription="carousel" aria-label={ariaLabel}` (keyboard
  arrows work natively on a focused scroll container).
- **Dots** (reuse the reviews idiom exactly): `h-1.5`, active `width:18` `C.btn("#111827")`, idle
  `width:6` `C.border("#d1d5db")`; active index from `scrollLeft`; **hidden when
  `scrollWidth <= clientWidth`** (everything fits → no fake affordance).
- **Arrows:** `hidden lg:flex` 44×44 round buttons flanking the scroller (`C.bg` fill, `C.border`
  hairline, `C.heading` chevron), `aria-label="Previous"/"Next"`, disabled at the ends
  (`opacity-40`, `aria-disabled`), visible focus ring, `scrollBy({left: ±clientWidth*0.9,
  behavior: reducedMotion ? "auto" : "smooth"})` via the existing `usePrefersReducedMotion`.
- **No autoplay, ever** (reduced-motion, CLS, taste). **`<2` slides ⇒ the caller renders its grid
  path instead** (a one-item carousel is dishonest UI).
- SSR: scroller + slides server-render (content crawlable, zero CLS); dots/arrows hydrate at index 0.

**2c. Renderer guard (freeze law):** legacy sections (services/gallery/about/testimonials/cta) enter
a new branch only when the setting is present AND ≠ default — the exact S6 gallery `upgraded`
pattern (SiteRenderer ~662–734). New-type sections (flex, offer-festival, …) read with defaults, so
unset = today by construction.

**2d. Storage:** all new ids are non-flat → they ride `Section.Settings` automatically
(`settingBinding` in `editor/controls.tsx` routes any non-`LEGACY_FLAT_FIELDS` id to `settings`;
proven by hero layout/overlay and gallery aspect/columns). Zero storage work.

**2e. TS contract:** `appearance?: boolean` on the setting type in `web/lib/api.ts`; the §8.1
Go↔TS registry contract test picks it up.

## 3. THE MATRIX — all 23 sections

Legend: **HAS** = display options already shipped (not re-specced). **ADD** = this spec.
All ADDs are `KindSelect` unless noted, `Appearance: true`, default first = today's render.
"Shares" names the shared enum (§2a).

| # | Section | HAS today | ADD (id · values · default) | Shares | Skip / notes |
|---|---|---|---|---|---|
| 1 | **hero** | layout(6) · overlay(0-70) · content_align | — | — | **SKIP: already the richest section (3 display options × 13 templates); more knobs = incoherent combos.** |
| 2 | **services** | *nothing* | `layout` grid\|carousel · `columns` auto\|2\|3\|4 · `card_style` auto\|overlay\|flat\|bordered\|elevated\|editorial · `image_aspect` auto\|square\|portrait\|landscape | layout, cardStyle, imageAspect | **The #1 gap — flagship.** §4.1 |
| 3 | **gallery** | aspect(4) · columns(4) · image blocks | `layout` grid\|carousel | layout | columns applies to grid only (help text). §4.4 |
| 4 | **about** | *nothing* | `image_side` left\|right · `ratio` 4-3\|1-1\|16-9\|3-4 | ratioOptions | ids match image-with-text exactly. §4.5 |
| 5 | **testimonials** | *nothing* | `layout` grid\|carousel · `columns` auto\|2\|3 | layout | §4.3 |
| 6 | **contact** | *nothing* | — | — | **SKIP: a split/map contact would duplicate hours-location; keep one obvious tool per job.** |
| 7 | **cta** | *nothing* | `style` gradient\|solid | — | solid = premium-look ask. §4.6 |
| 8 | **price-list** | layout list\|two-col · currency | `density` comfortable\|compact *(slice 2)* | — | compact: row `py-2`, desc hidden on 360 |
| 9 | **google-reviews** | layout grid\|carousel · count · show_summary | — | — | **SKIP: already complete — it's the pattern the rest copy.** |
| 10 | **hours-location** | show_map · show_open_now | `map_side` right\|left *(slice 2)* | — | md+ only; 360 always stacks hours→map |
| 11 | **trust-strip** | align center\|spread | — | — | **SKIP: it's a strip; badge kinds are the personality.** |
| 12 | **whatsapp-banner** | style band\|boxed | — | — | **SKIP: has its one option; a CTA band must stay unmistakable.** |
| 13 | **booking-cta** | *(service chips)* | — | — | **SKIP: conversion surface; chips + one button is the design.** |
| 14 | **offer-festival** | show_countdown · expired | `layout` grid\|carousel *(slice 2)* | layout | offer cards as slides; countdown unchanged |
| 15 | **before-after** | ratio · start · mobile_layout · labels | — | — | **SKIP: fully optioned in S6.** |
| 16 | **instagram-embed** | media_type post\|reel · handle | — | — | **SKIP: single-post by design — multi-reel sliding = flex carousel (§5), don't fork it.** |
| 17 | **video** | *(facade)* | `width` narrow\|wide *(slice 2)* | rich-text's enum | narrow=max-w-3xl (today) · wide=max-w-5xl |
| 18 | **faq** | first_open · layout list\|two-col | — | — | **SKIP: accordions want zero decoration.** |
| 19 | **image-with-text** | image_side · ratio | — | — | **SKIP: it already IS the flexible primitive.** |
| 20 | **multicolumn** | columns 2-4 · icons(12) | `align` center\|left · `icon_style` plain\|badge *(slice 2)* | — | badge = 48px `C.accent`-tinted circle chip (color-mix 12%, the team-monogram idiom) |
| 21 | **team** | layout grid\|row · shape circle\|rounded | — | — | **SKIP: the founder's "square/round" example already served here.** |
| 22 | **rich-text** | width · align | — | — | **SKIP: complete in S9.** |
| 23 | **flex** | columns 1-3 · align · block ratio | `layout` grid\|carousel | layout | **The reel-slider.** §5 |

**Totals: 18 new options · 11 sections touched · 12 deliberately untouched.**

## 4. Slice-1 option specs (per section, 3 breakpoints, states)

### 4.1 services — the product grid grows a wardrobe
*File: `SiteRenderer.tsx` (services case ~654) + `ProductGrid.tsx` + `ProductCard.tsx`. Guard: any
non-default setting present (§2c); otherwise the exact current `<ProductGrid>` call renders.*

- **`layout: grid | carousel`** (default grid = today).
  - *Carousel:* each selected product renders the SAME `ProductCard` (identical click/quick-view/
    `productHref`/ratings behaviour) inside `SnapCarousel`. 360: one card 85vw + peek, swipe,
    dots; 768: 2 in view; 1280: 3 in view + arrows. Load-more doesn't apply (the owner picked the
    products; all become slides — bounded by the existing `maxProductIDs`). `<2` products ⇒ grid
    path (§2b). Empty ⇒ the existing empty handling, unchanged.
- **`columns: auto | 2 | 3 | 4`** (default auto = the template's `style.cols`). Explicit value
  feeds the existing `gridCols(n)` map — 2: 1-col mobile → `sm:grid-cols-2`; 3: `sm:2 lg:3`;
  4: `2 / sm:3 / lg:4`. One-line effective-cols change; grid layout only.
- **`card_style: auto | overlay | flat | bordered | elevated | editorial`** (default auto = the
  template's `style.card`). Implementation: `effStyle = v==="auto" ? style : {...style, card: v,
  cardHover: style.cardHover ?? (v==="editorial" ? "zoom" : v==="bordered" ? "lift" : style.cardHover)}`
  — the hover backfill exists ONLY inside the override branch, so v1 templates that never set
  `card_style` keep `cardHover: undefined` (the `v2Card` freeze signal stays honest). All five
  variants already handle sold-out/discount/low-stock/no-image/long-name states — no card work.
- **`image_aspect: auto | square | portrait | landscape`** (default auto = each variant's baked
  aspect). ProductCard gains an optional `imageAspect?: string` class prop replacing
  `aspect-square`/`aspect-[4/3]`/`aspect-[4/5]` per branch when set — **including the no-image
  fallbacks/`MonogramFallback`** (empty catalogue stays intentional, zero CLS).

### 4.2 Why services first
It is the money surface on every store, the only major section with zero display options, and
`card_style` alone makes two same-template stores visibly different — the founder's core ask.

### 4.3 testimonials
- **`layout: grid | carousel`** (default grid). Carousel slides = today's exact quote cards
  (`C.bg` card, `ds.shadow`, italic body, `C.btn` author) in `SnapCarousel`, reviews geometry.
  Long quotes: add `line-clamp-6` **in the carousel branch only** (slides must match heights;
  the grid path stays unclamped = byte-identical).
- **`columns: auto | 2 | 3`** (default auto = `sm:2 lg:3`, today). 2 ⇒ `sm:grid-cols-2` (stays
  2-up at 1280 — bigger, calmer quotes). Grid only. 360 always 1-col.

### 4.4 gallery
- **`layout: grid | carousel`** (default grid). Extends the S6 `upgraded` guard: `layout` set to
  carousel ⇒ upgraded. Slides = the same ordered images (own-image blocks first, focal-cropped,
  then product images) at the section's `aspect`, slide geometry per §2b; product images keep
  their click/`productHref` behaviour. `columns` help text gains "applies to the grid layout".

### 4.5 about
- **`image_side: left | right`** (default left = today). Mirrors image-with-text: image gets
  `md:order-2`, text `md:order-1` when right. 360/768-stack: image first in DOM both ways.
- **`ratio: 4-3 | 1-1 | 16-9 | 3-4`** (default 4-3 = today's `aspect-[4/3]`), `ratioOptions()`.
  Guard per §2c — both unset ⇒ the exact current markup. Image-less about: both settings ignored
  (renderer already branches on `section.image`).

### 4.6 cta
- **`style: gradient | solid`** (default gradient = today's btn→accent 135° band, byte-identical).
  *Solid:* `backgroundColor: var(--btn)` (scheme) / `primary` (legacy); heading + body in
  `var(--on-btn)` / white; the white pill button unchanged (its text already uses `C.btn`).
  AA holds by construction — on_button/button legibility is already enforced by the scheme cage.

## 5. The FLEX carousel (the founder's "6 reels sliding one by one")

**`flex.layout: grid | carousel`** (default grid = today's exact 1/2/3-col grid).

- **Slides:** each block (in order) becomes one slide — `instagram` blocks render the existing
  sandboxed `InstagramFrame` (9:16 pad for reels via the block's existing rendering), `video` the
  `VideoFacade`, `image`/`text`/`button` their existing leaf components. **`spacer` blocks are
  skipped in carousel mode** (meaningless as a slide; panel help: "Spacers apply to the grid
  layout"). Cap = existing `maxFlexBlocks` (8).
- **Slides-in-view (desktop) follows the existing `columns` setting** — the owner already has the
  knob: `1` ⇒ one wide slide (`w-[85vw] sm:w-[70%] lg:w-[46%]`), `2` ⇒ `lg:w-[47%]`, `3` (the reel
  case) ⇒ the standard `lg:w-[31%]`. **360 is ALWAYS one slide + peek** (`w-[85vw]`, or
  `w-[75vw] max-w-[340px]` for 9:16 reel-heavy strips so a full reel never overflows the viewport
  height) — one reel at a time, swipe, dots. 768: 2 in view.
- **Dots + arrows + reduced-motion + a11y:** all inherited from `SnapCarousel` (§2b). No autoplay.
- **Empty/live rules unchanged:** `flexLiveContent` still decides visibility; a carousel whose
  blocks are all empty hides live / shows the editor placeholder exactly as today.
- **The recipe:** preset `flex-reel-carousel` (§1e) = Custom layout, `columns:"3"`,
  `layout:"carousel"`, 3 empty instagram blocks → owner pastes 3–6 reel links → done. Assist path:
  "make my reels slide" with the flex section focused ⇒ `edit_section {layout:"carousel"}` (the
  focused vocab includes Appearance options).

## 6. Editor UX

- **Auto-render confirmed:** `SectionPanel.tsx` maps `def.settings` → `SettingControl`; every new
  select/checkbox appears with zero panel code. Presets seed defaults on add (`CanonicalBlockList`
  / `seedSectionSettings`), so nothing lands undefined.
- **Grouping (needed — services hits 8 controls):** settings with `appearance:true` render LAST,
  under a micro-header — `Appearance`, the existing `text-xs font-semibold uppercase tracking-wider
  text-muted` idiom (the "Content" blocks header) with a `border-t` divider. The `color_scheme`
  picker (already appended last by `init()`) renders inside this group — it *is* appearance.
  Grouping keys off the flag, not ordering (provable); registry defs still list appearance settings
  last by convention for JSON readability. **No collapse** — 5 grouped controls scan fine, and
  collapsing hides discoverability (the founder wants these found).
- Selects stay the CRM-style dropdowns (house rule: no chip grids). Range/checkbox unchanged.
- Worst counts after grouping: services 3 content + 5 appearance; flex 2 + 3; all others ≤ 3 + 3.

## 7. Validator + content limits (hand-off to backend-engineer)

- **No new free text anywhere** ⇒ no new MaxLen caps. Every ADD is a closed `KindSelect` enum or a
  `KindCheckbox` — `ValidateValue` + `normalizeSettingsMap` already reject/drop out-of-enum values.
  **Zero new validation code**; the whole surface is registry data.
- Bounds that already exist and are reused: `maxProductIDs` (services slides), `maxFlexBlocks` = 8
  (flex slides), `maxItems` (testimonial slides), `maxGalleryImages`, `maxOfferCards`.
- Tests: §1g pair + one golden per touched legacy section proving unset ⇒ byte-identical
  (the existing `TestValidate_GalleryUpgrade_ByteIdentityWhenEmpty` pattern).

## 8. Build order

| Slice | Contents | Options |
|---|---|---|
| **A (first)** | §1 plumbing (Appearance flag, vocab gating, compaction, tests) + §2b SnapCarousel + **services (4)** + **flex carousel (1)** + `flex-reel-carousel` preset | 5 |
| **B** | testimonials (2) · gallery (1) · about (2) · cta (1) + §6 panel grouping | 6 |
| **C (long tail)** | offer-festival (1) · video (1) · multicolumn (2) · price-list (1) · gallery show_captions (1) · hours-location (1) | 7 |

Slice A ships the founder's two headline asks (card choice + sliding reels) and the entire safety
rail; B completes the high-traffic sections; C is opportunistic polish, each independently shippable.
(`gallery.show_captions`, checkbox, default false: shows the S6 block captions as an overlay pill —
today they are alt-text only.)

## 9. Freeze & compliance

- **Meta-review freeze respected:** no nav/route/default-theme change; all additive section
  settings, default = today's render, published DOM byte-identical when unset (§2c guards + §7
  goldens prove it).
- **0-token rule respected:** every option is registry data → React branches; generation cost is
  *reduced* (§1d) — critique ≈4,883/5,000 with the flag strategy, vs busted without it.
- **Scheme cage respected:** no new colour inputs; dots/arrows/badges use `C.*` roles.
- **A11y:** carousels are focusable regions with native keyboard scroll, 44px arrows, honest dots
  (hidden when content fits), no autoplay, reduced-motion honoured; AA contrast inherited from the
  scheme validator.

## 10. Deliberately kept out (and why)

- **Hero additions & team additions** — already optioned; more knobs there = combinatorial mud, not freedom.
- **Autoplay / auto-sweep carousels** — motion without consent; reduced-motion + trust rules say no.
- **Per-section fonts or colour pickers beyond `color_scheme`** — the scheme/theme cage IS the
  design system; per-section paint forks it into ransom notes.
- **Free-form aspect ratios / arbitrary column counts** — bounded enums only (validator, taste, CLS).
- **Masonry gallery** — CLS + fragile with messy merchant images; aspect-locked grids stay honest.
- **Lightbox** — new interaction surface; separate spec if asked.
- **`wide` (16:9) product cards** — banners pretending to be cards.
- **Refactoring ReviewsCarousel onto SnapCarousel now** — freeze discipline; fold in later behind QA.
