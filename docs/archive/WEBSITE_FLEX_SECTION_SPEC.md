# WEBSITE_FLEX_SECTION_SPEC.md — the `flex` section (compose any layout, no code)

**Status:** 🟢 DRAFT — scoped 2026-07-09 (product-designer), awaiting founder + security-auditor sign-off.
**Author:** product-designer (spec + design-QA; read-only — frontend/backend implement).
**For:** backend-engineer (registry def + Validate + compose vocab in `internal/website`) +
frontend-engineer (one new renderer in `web/components/website/sections.tsx`) + security-auditor
(**leads the button-target cage review** — the one link vector) + qa-blackbox (mobile matrix).
**Derives from:** the founder's ask (2026-07-09) — *"the AI should be able to build almost any section
layout WITHOUT raw HTML/CSS: a flexible typed section."* Sits on top of
[WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) (§4 rule 4: sections/blocks/presets, never freeform canvas) +
[WEBSITE_AI_V2_PLAN.md](WEBSITE_AI_V2_PLAN.md) (§3 the compose contract this section plugs into).
Subordinate to [MANIFESTO.md](../../MANIFESTO.md) (§2.1 copy rules) + the storefront freeze.

---

## 0. The one principle

**`flex` is one more registry section type — not a new engine.** It composes bespoke layouts from the
*existing* typed-block model (`internal/website/blocks.go`), the *existing* setting kinds
(`registry.go`), the *existing* Validate cage (`config.go` → `registry_validate.go`), the *existing*
compose path (`compose.go` `composeSection` → `mergeBlockSettings`), and the *existing* scheme render
(`scheme.ts` `colorFns`/`schemeVars`). Every layout choice is a **SELECT / RANGE / enum** so `Validate`
bounds it and **zero raw style, zero raw URL, zero raw colour** ever reaches the renderer. If a control
can't be expressed as a bounded typed value, it is out of scope. This is the same discipline that let
price-list (`category`+`row` flat blocks grouped at render) and multicolumn ship freeze-safe and 0-token
— `flex` is that pattern, generalised one level.

## 1. What it is (and the layout model)

A `flex` section renders a **vertical stack of ROWS; each row is a set of COLUMNS; each column is a
stack of typed CONTENT blocks** (image / heading / text / button / spacer / divider). The block list is
**flat** (as everywhere in the codebase); structure is expressed by two *layout-divider* block types and
reconstructed at render — **exactly** how `PriceListSection` groups flat `row` blocks under `category`
blocks today (`sections.tsx` §1, the leading-untitled-group walk). No nested data model, no new
machinery beyond a render-time grouping walk.

```
flex section
├─ (section settings: heading, subheading, width, spacing, align, color_scheme)
├─ row      ← opens a horizontal band (columns: 1–4, valign, reverse_mobile)
│  ├─ column   ← opens a cell (width: auto/narrow/normal/wide, align)
│  │  ├─ image     ← a content block
│  │  ├─ heading
│  │  └─ text
│  └─ column
│     ├─ heading
│     ├─ text
│     └─ button   ← safe target only (§4)
└─ row …
```

**Render grouping rule (the renderer's contract, mirrors price-list):** walk `section.blocks` in order.
A `row` block starts a new row; a `column` block starts a new column inside the current row; any content
block appends to the current column. Content blocks that appear before any `row`/`column` create an
implicit single-column first row (so a flat "heading, text, button" with no dividers still renders as one
centred column — never dropped, never a grey box).

## 2. Block vocabulary (existing setting kinds ONLY)

Every setting below reuses a kind already in `settingKinds` (`registry.go`). **No new kind is
introduced.** Caps reference (or add beside) the `blocks.go` const block. Per-type `Max` counts bound
the section; over-count blocks are truncated by `normalizeBlocks`, never rejected.

### 2.1 Layout dividers

| Block | Max | Setting | Kind | Options / bound | Default | Note |
|---|---|---|---|---|---|---|
| **`row`** | 6 | `columns` | `KindSelect` | `1｜2｜3｜4` | `2` | max columns at desktop |
| | | `valign` | `KindSelect` | `top｜center｜bottom` | `top` | vertical align of the row's columns |
| | | `reverse_mobile` | `KindCheckbox` | — | `false` | reverse column order when stacked on phone (so "image right on desktop" can lead on mobile) |
| **`column`** | 16 | `width` | `KindSelect` | `auto｜narrow｜normal｜wide` | `auto` | relative width hint (auto = equal share) |
| | | `align` | `KindSelect` | `left｜center｜right` | `left` | inline/text alignment inside the cell |

`row`/`column` are pure structure — they carry **no copy, no colour, no URL**. Their only job is the
grid. (`column.width` maps to a fixed fr-weight class map in the renderer, §5 — never inline CSS.)

### 2.2 Content blocks

| Block | Max | Setting | Kind | Bound | Default | Note |
|---|---|---|---|---|---|---|
| **`image`** | 16 | `image` | `KindImage` | url+focal, `safeImageURL` | — | focal point stored per image (§8.3 pattern) |
| | | `ratio` | `KindSelect` | `4-3｜1-1｜16-9｜3-4` | `4-3` | reuse `ratioOptions()` → `ratioPad` zero-CLS box |
| | | `caption` | `KindText` | `MaxLen 120` (`maxCaption`) | — | optional caption under the image |
| **`heading`** | 16 | `text` | `KindText` | `MaxLen 80` (`maxHeading`) | — | escaped text |
| | | `level` | `KindSelect` | `h2｜h3` | `h2` | semantic level — **never h1** (the hero owns the page h1) |
| | | `size` | `KindSelect` | `sm｜md｜lg｜xl` | `md` | maps to the template heading class ramp (§5); no raw px |
| **`text`** | 16 | `body` | `KindTextarea` | `MaxLen 600` (`maxIWTBody`) | — | escaped, `whitespace-pre-line` |
| **`button`** | 8 | `label` | `KindText` | `MaxLen 30` (`maxBadgeLabel`) | — | |
| | | `action` | `KindSelect` | `whatsapp｜anchor｜none` | `whatsapp` | **closed target set — see §4** |
| | | `anchor` | `KindSelect` | `shop｜gallery｜about｜contact｜top` | `shop` | used when `action=anchor` |
| | | `prefill` | `KindTextarea` | `MaxLen 300` (`maxPrefill`) | — | WhatsApp message prefill (used when `action=whatsapp`) |
| | | `variant` | `KindSelect` | `solid｜outline｜link` | `solid` | maps to the scheme button role |
| **`spacer`** | 6 | `size` | `KindSelect` | `sm｜md｜lg` | `md` | vertical space; shrinks one step on mobile |
| **`divider`** | 6 | (none) | — | — | — | a hairline rule using the scheme `border` role |

**Caps to add to `blocks.go`** (distinct names, matching the file's convention): `maxFlexRows=6`,
`maxFlexColumns=16`, `maxFlexContent=16` (per content type), `maxFlexButtons=8`, `maxFlexSpacers=6`,
`maxFlexDividers=6`, `maxFlexBody=600` (reuse `maxIWTBody`). One integrity rule in `keepBlock`
(`blocks.go`): a `heading`/`text` with empty copy and an `image`/`button` with no image/label are
dropped (degrade gracefully, never an empty cell) — same shape as the price-row "must have a name" rule.

**Total-section bound:** the 256KB `maxConfigBytes` cap (`config.go`) and the per-type Max counts bound
a `flex` section hard (≤ ~80 blocks total). The 12-section cap (`maxSections`) is unchanged.

## 3. Section-level settings (`flex` def)

| Setting | Kind | Options / bound | Default | Note |
|---|---|---|---|---|
| `heading` | `KindText` | `MaxLen 80` | — | optional section title above the rows |
| `subheading` | `KindTextarea` | `MaxLen 200` (`maxSubheading`) | — | |
| `width` | `KindSelect` | `normal｜wide｜full` | `normal` | content band: `normal`=`maxW`, `wide`=wider max, `full`=edge-to-edge (class map) |
| `spacing` | `KindRange` | `Min 32 Max 96 Step 8 Unit px` | `0`=derive | per-section vertical padding; `0`/unset → the theme `section_spacing` token (byte-safe) |
| `align` | `KindSelect` | `left｜center` | `center` | default alignment of the section heading |
| `color_scheme` | `KindColorScheme` | (auto-appended by `registry.go init()`) | `""` | whole-section palette via the 7-role scheme — the ONLY colour lever |

Background is a **scheme role, never a raw colour** — inherited from the standard `schemeColorSetting`
every section gets. Per-*row* background bands are a fast-follow (§7), not v1.

## 4. Security posture — the button is the only vector, and it is closed

`flex` adds **no new sink**. Every value routes through the exact primitives S8 + AI-1 proved:
image → `safeImageURL`; text/heading → `trim`/escaped; select/range → `ValidateValue` closed-set +
clamp; colour → the scheme cage (`normalizeSchemes`/`clampContrast`); block ids → `cleanSettings` drops
anything not registry-declared. There is **no `KindURL`, no `KindEmbedURL`, no raw href** in v1.

**The button target is a CLOSED SAFE SET — confirmed no free URL:**
- `action` is a `KindSelect` of `whatsapp｜anchor｜none`. There is no "custom URL" option.
- `action=whatsapp` → the renderer builds a `wa.me` link from **`Business.WhatsApp` (server-owned)** +
  the caged `prefill`. The block **cannot** supply its own number (unlike `booking-cta`, which allows a
  `number` override — deliberately dropped here to keep the vector fully shut).
- `action=anchor` → an in-page `#shop`/`#gallery`/`#about`/`#contact`/`#top` — a closed enum, resolved
  through the existing `anchorPrefix` logic (`SiteRenderer.tsx`), so it is a same-origin scroll, never an
  outbound href.
- Contrast this with `image-with-text`'s `button_link` (`KindURL` → `safeHttpUrl`, `sections.tsx`
  L1189): that is a genuine outbound-URL sink. `flex` **deliberately does not reuse it** — the whole
  point is that a flex button can never smuggle a link.

This is why "a page" as a target (founder's list) is a **fast-follow, not v1** (§7 item a): page linking
needs a valid-page-handle set threaded through `sanitizeSections` (alongside `validProductIDs` /
`validSchemes`) so a handle is filtered to the site's real pages exactly like a product id. That is a
clean, precedented extension, but it widens the review surface by one field — so it ships *after* the
core lands green, with security-auditor signing the handle-threading. v1 stays byte-identical in security
surface to what's already deployed.

## 5. Responsive rules (the renderer's job — spec so 320px never breaks)

The renderer is a new `FlexSection` in `sections.tsx`, dispatched from `renderNewSection` + added to
`NEW_SECTION_TYPES`. It uses **fixed Tailwind responsive class maps only** (like `MULTICOL_LG` /
`GALLERY_COLS`) — no computed inline CSS beyond scheme vars (`sectionStyle`) and the aspect `paddingTop`
(`ratioPad`).

- **Desktop (≥1024, `lg:`):** a row is a CSS grid with `row.columns` columns via a class map
  `{1:"lg:grid-cols-1",2:"lg:grid-cols-2",3:"lg:grid-cols-3",4:"lg:grid-cols-4"}`. `column.width`
  (`narrow｜normal｜wide`) maps to a `lg:col-span-*` weight on a 12-track grid (e.g. wide=7/narrow=5 in a
  2-col row) via a small static map; `auto` = equal.
- **Tablet (768, `sm:`):** 3- and 4-column rows collapse to `sm:grid-cols-2`; 1- and 2-column rows keep
  their count. (Same rhythm as `MulticolumnSection`: `sm:grid-cols-2 lg:grid-cols-N`.)
- **Mobile (<640, base):** **every row is `grid-cols-1`** — columns stack in DOM order (or reversed when
  `row.reverse_mobile`). Full-width. This is the hard guarantee: **no horizontal scroll at 320px, ever.**
- **Images** keep their aspect box (`ratioPad`) at every width → zero CLS; `loading="lazy"` except an
  LCP-candidate first image (leave eager only when it's the first block of the first row).
- **Buttons** are `min-height:44px`; full-width (`w-full`) on mobile inside a stacked column, auto width
  on desktop; visible focus ring (inherit the storefront focus style).
- **Spacer** `md`/`lg` drop one step below `sm:` so phones don't get cavernous gaps.
- **Alignment/valign** apply via `items-*`/`text-*` classes, not inline styles.

Empty/degenerate states: a `flex` with no content blocks renders nothing on the live store (like every
new-type section's `if (…length===0) return null`); in the editor preview it shows the standard "add
content" guidance (consistent with `google-reviews`/`booking-cta` placeholders, `editorPreview`).

## 6. Presets (4 beautiful starters — "add flex" is never a grey box)

Each ships filled blocks with Indian sample copy (Priya-voice, per the existing presets) so
`ValidateRegistry`'s add-section contract holds and the AI has a concrete seed to overlay.

1. **`flex-feature-trio`** — one `row` (columns 3); three `column`s, each = `image`(1-1) + `heading`(h3)
   + `text`. *"Three things you're proud of."* (The gap multicolumn's icon-only columns can't fill:
   real photos + copy.)
2. **`flex-image-split`** — one `row` (columns 2); `column`(wide) = `image`(4-3); `column`(normal) =
   `heading`(h2) + `text` + `button`(whatsapp). The button-carrying, freely-composed cousin of
   `image-with-text`.
3. **`flex-statement`** — one `row` (columns 1, align center); `heading`(xl) + `text` + `button`(anchor
   → shop). *"A bold line and a call to action."*
4. **`flex-quartet`** — one `row` (columns 4); four `column`s each one `image`(1-1). A press/lookbook/
   "our work" strip (images only) — fills the "logo/press strip" and mini-gallery need without a section
   of its own.

## 7. Scope — ONE slice, with named fast-follows

**Slice 1 (smallest lovable — ship this):** the `flex` def (rows/columns + image/heading/text/button/
spacer/divider) with the 4 presets, the `FlexSection` renderer + responsive collapse, scheme support,
`button` targets = **whatsapp + anchor only**, and the AI vocab hint (§8). Everything flows through the
existing `composeSection`/`mergeBlockSettings`/`Validate`/`renderNewSection` paths — **no new setting
kind, no new sanitizer, no new API.** This alone delivers the founder's core ask: the AI (and owner) can
compose bespoke image/text/button layouts without code.

**Fast-follows (each a small, independently reviewable add):**
- **(a) `button` → page target.** `action=page` + a `page` handle filtered to `config.Pages` via a new
  `validPageHandles` set threaded through `sanitizeSections` (the founder's "a page" target).
  security-auditor signs the handle threading.
- **(b) `embed` content block.** Reuse the proven `KindEmbedURL` cages verbatim: one `embed` block with
  `provider`(`youtube｜instagram｜map`) + three provider-scoped url settings (`youtube_url` Embed:youtube,
  `instagram_url` Embed:instagram, `map_url` maps-host allow-list) — the renderer reads only the
  provider-matching caged value. Held out of v1 only because dedicated `video`/`instagram-embed`/
  `hours-location` sections already exist and the 3-url shape wants its own security nod.
- **(c) Per-`row` background band** — a `bg` `KindSelect` (`none｜subtle｜bold`) mapping to
  scheme-derived surface/muted/inverse fills (no raw colour), so a flex section can alternate bands.
- **(d) Editor niceties** — drag-to-reorder blocks *within* a flex row/column in the section tree (the
  S5 tree already does block reorder; extend to the two-level hierarchy) and a per-block `color_scheme`.
- **(e) `icon` content block** reusing the `BadgeIcon` set (`sections.tsx`) — an icon+heading+text cell
  without needing an image, for value props.

## 8. How the AI uses it (zero new AI surface)

`flex` is picked up **for free** by generation + chat:
- `planVocabulary()` (`generate.go`) already enumerates every registry type via `sectionVocab` +
  `describeSetting` — `flex`'s settings, block types, and Max counts appear automatically. Add one line
  to `sectionUseHints`: *`"flex": "build a custom layout — rows of columns with images, headings, text
  and buttons; use when the standard sections can't express what this business needs"`*, and a one-line
  vibe so the model doesn't overuse it (prefer a purpose-built section when one fits).
- The model emits a `flex` section the same way it emits `price-list`: `{"type":"flex","blocks":[{"type":
  "row","settings":{"columns":"3"}},{"type":"column"},{"type":"image","settings":{…}},…]}` → `composeSection`
  seeds the preset, then `mergeBlockSettings` overlays the AI's blocks (registry-declared ids only, unknown
  dropped) → `Config.Validate`. **The AI supplies words + structure choices from the closed vocabulary;
  the shape and the cage are ours.**
- S8 chat: `add_section type=flex`, `edit_block` (add/edit a row/column/content block), `reorder_section`
  all work unchanged — `flex` is just another type in `knownTypesList()`.
- **Token note:** `flex` is richer than a legacy section, so a flex-heavy plan costs a little more per
  generation (still one-time, still well inside the WEBSITE_AI_V2 §7 budget). The tight per-block caps
  (§2) keep it bounded. Render stays **0 tokens** (pure data → grid classes).

## 9. Freeze-safety · 0-token · security compliance

- **⛔ Freeze-safe:** `flex` is a NEW section type. A legacy config never carries it, so
  `normalizeSection`/`normalizeBlocks` stay no-ops on legacy sections and every published storefront
  renders **byte-identical** (the golden `upgrade_test.go` snapshots are the tripwire — add a flex case).
  Lives entirely inside `internal/website` + `sections.tsx`; no nav/route/default-theme change; live bot
  untouched.
- **0-token render:** pure data → fixed Tailwind classes + scheme CSS vars; no LLM at render, exactly
  like every other section.
- **Security:** no new sink; the button-target set is closed (§4); every value passes the same
  `Config.Validate` a human edit runs. security-auditor leads the button-target + (fast-follow) page-
  handle review.

## 10. Deliberately kept out (with why)

- **Raw HTML / CSS / JS per block** — permanent no (WEBSITE_V4 §2.5, WEBSITE_AI_V2 §9); the whole design
  is "expressive within a typed cage."
- **Free/custom button URLs** — the one link vector; closed by design (§4). Outbound links stay the
  purpose-built `image-with-text` `KindURL` field, not a flex primitive.
- **Nested flex-in-flex / arbitrary grid spans / drag-anywhere canvas** — WEBSITE_V4 §4 rule 4 (sections/
  blocks/presets, not a freeform canvas); rows→columns→stack is enough for real SMB layouts and stays
  bulletproof at 320px.
- **Per-block raw colour** — colour is a scheme role only (the design-system contract); no eyedropper on
  a block.
- **Embeds, page targets, per-row bands, in-flex drag** — real, but sequenced as §7 fast-follows so
  slice 1's security surface is identical to what's already shipped.

---

### Hand-back
- **Spec:** the `flex` section — layout model (§1), block vocabulary using existing kinds only (§2–3),
  the closed button-target cage (§4), responsive collapse at the 3 breakpoints (§5), 4 presets (§6).
- **Tokens/variants to extend:** `internal/website/registry_sections.go`-style def (new file
  `registry_sections_flex.go`) + caps in `blocks.go` + `keepBlock` integrity rule; renderer
  `FlexSection` in `sections.tsx` + `renderNewSection`/`NEW_SECTION_TYPES`; one `sectionUseHints` line.
  **No new `SettingKind`, no new sanitizer, no migration.**
- **Content limits for the validator:** all in §2–3 (per-block `MaxLen`/`Max`, the closed selects, the
  256KB + 12-section caps unchanged).
- **Kept out:** §10 — raw code, free URLs, nesting, per-block colour; embeds/page-targets/row-bands
  sequenced as fast-follows.
