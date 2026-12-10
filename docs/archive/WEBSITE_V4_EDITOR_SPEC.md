# WEBSITE_V4_EDITOR_SPEC.md — S2 editor settings + S3 design system

**Status:** ✅ APPROVED (pm/orchestrator, 2026-07-05). **Author:** product-designer.
**For:** frontend-engineer (S2 editor build + S3 theme panel), backend-engineer (S3 structural build +
curated-look values), qa/security (verify against this). **Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md).

**Freeze-safe:** everything inside `/website/editor` + the storefront renderer. No nav/route changes.
**Default new-site generation is unchanged** — Looks/schemes are opt-in (`color_scheme==""` renders
identically), so the Meta reviewer walkthrough + every existing published storefront stay pixel-identical
until an owner chooses a Look. **0-token render preserved** (schemes render as inline CSS custom
properties: pure data → CSS). References: Shopify Dawn `settings_schema.json` (verified 2026-07-05),
[WEBSITE_V4_MARKET_RESEARCH](../research/WEBSITE_V4_MARKET_RESEARCH.md) Area 2,
[DOCS_CENTER_DESIGN_SPEC](../plans/DOCS_CENTER_DESIGN_SPEC.md) (control quality bar).

---

## 0. BACKEND CONTRACT (locked — the API forever)

### 0.1 The 7 scheme roles (final)

| # | Role id | Merchant label | Controls |
|---|---|---|---|
| 1 | `background` | Background | Section + card background fill |
| 2 | `heading` | Heading | h1/h2/h3 + product name ink (today `#111827`/`#1f2937`/`#0b1020`) |
| 3 | `text` | Body text | Paragraph/subheading/nav/contact/caption ink (today `#4b5563`/`#6b7280`/`#374151`) |
| 4 | `button` | Button & links | Primary action fill; price; active category-pill; Load-more border; wordmark (today `primary`) |
| 5 | `on_button` | Button label | Text/icon on a filled button (today implicit `#fff`) |
| 6 | `accent` | Accent | Heading rules, editorial tagline, gradient partner, decorative highlights (today `accent`) |
| 7 | `border` | Border | Hairlines + card/input borders (today `#eee`/`#ececec`/`#eef2f7`) |

`on_button` is distinct **on purpose**: gold/yellow buttons need dark labels — white-on-`#eab308`
fails at 1.7:1; dark-on-gold passes at 9:1.

### 0.2 Data shapes (extend `internal/website/config.go`; don't fork)

```go
type Scheme struct {
    ID, Label                                              string
    Background, Heading, Text, Button, OnButton, Accent, Border string // #rgb/#rrggbb (rgba ok for inverse borders)
}
// Theme additions — all optional; zero value = derive/legacy (feature-off):
Look          string   // applied curated-look id
Schemes       []Scheme // 1-6; Schemes[0] is always "Default" (id "scheme-1")
HeadingFont   string   // curated family id; "" → Font
BodyFont      string   // "" → Font
HeadingScale  int      // % 90-140 step5, 0→100
BodyScale     int      // % 90-125 step5, 0→100 (effective body never <16px mobile)
SectionSpacing int     // px 32-96 step4, 0→64
ContentWidth   int     // px 1040-1440 step40, 0→1152
CornerRadius   int     // px 0-32 step2 — 0 is VALID (sharp); use -1/unset sentinel
BorderWidth    int     // px 0-2, default 1
Shadow         string  // none|soft|medium, ""→soft
// Primary/Accent/Font retained as legacy anchors + Schemes[0] source.
```
`Section` gains: `ColorScheme string json:"color_scheme,omitempty"` — references a `Scheme.ID`;
`""` = legacy literal path. No migration (all inside the `website_config` JSONB / S2 columns).

### 0.3 Legacy safety by construction (byte-identity without golden tuning)

A section with `color_scheme==""` renders through **today's exact literal path** (`primary`/`accent`
+ current hardcoded neutrals + `bandBg` tint) — the scheme code path is never entered. Schemes engage
only when a section explicitly references a scheme id. Applying a Look (or picking a scheme) writes ids
onto sections. A merchant who never touches schemes → pixel-identical to today. `upgradeV1toV2`
synthesizes `Schemes[0]` "Default" from `primary/accent` (§B6) only so the panel can show/edit it; it
never changes a legacy render. **Renderer:** wrap each color decision in a resolver — scheme active →
`primary→var(--btn)`, `accent→var(--accent)`, `#111827→var(--heading)`, greys→`var(--text)`, section
bg→`var(--bg)`, borders→`var(--border)`; `color_scheme==""` → emit the current literal.

---

## PART A — S2 editor settings surface

### A0. Chrome (inside `/website/editor/page.tsx`)
Keep the three-pane desktop shell. S2 changes the **right panel** (registry-driven controls) + the
**top bar** (draft/publish). S5 later rebuilds the left tree/add-drawer — leave the current left list
for S2. Top bar: `← Exit · {Business name} · [Live/Draft badge] · Preview↗ · View live↗ · History⤺ ·
Save draft · Publish`.

### A1. Per-kind controls (from `GET /api/website/registry`)
Reuse CRM tokens + existing `field`/`Labeled` primitives. Anatomy: label (`text-xs font-semibold
uppercase tracking-wider`, `--text-muted`) → control → help (`text-[11px]`, `--text-muted`) → error
(`text-[11px] text-red-400`, replaces help). `space-y-4`.

- **text / textarea:** input/auto-textarea + `{n}/{max}` counter (amber ≥90%, red over).
- **richtext:** S2 = textarea + honest "Line breaks are preserved" (stored value is a flat string — NO
  fake WYSIWYG; real inline-richtext deferred until the stored shape supports it).
- **image:** `ImageUpload` for URL + a **16:10 focal frame** (draggable 24px ring dot → `focal_x/y` in
  `[0,1]`, "Reset to center"). Stores `{url, focal_x, focal_y}` from day one.
- **color_scheme:** swatch dropdown — button shows scheme name + mini trio (background/button/accent
  dots); popover lists site schemes (trio + label + check); "Manage schemes →" jumps to Theme ▸ Colours.
- **range:** styled slider (track `--border`, filled `--brand`, 20px thumb) + live value+unit; −/+
  steppers ≥768px.
- **select:** native styled select; segmented pill group only when ≤3 short options (Shadow).
- **checkbox:** toggle **switch** (36×20 pill), not a bare checkbox (reuse for `section.visible`).
- **product_list:** searchable, **reorderable** picker (selected = thumb+name+drag-handle+remove;
  "+ Add products" popover with search; enforce `MaxItems`; empty catalogue → link to Products).
- **url:** input, on-blur `https?://` validation.

Panel header: section `Label` (registry, not raw type) + Visible toggle top-right; "Delete this
section" ghost-red at bottom.

### A2. Draft/publish (top bar) — backed by S2 `draft_config` + `website_versions`
- **Badge:** `Draft` amber pill when `draft != published`/never published ("You have unpublished
  changes"); `Live` green pill when published & clean.
- **Save draft** (secondary): persists `draft_config`; "Saving…" → "Saved ✓"; disabled when not dirty.
- **Publish** (primary): `PublishModal` (+ slug step on first publish) → atomic `draft→config` snapshot
  + `website_versions` publish row → badge Live.
- **Unpublished-changes strip** (dirty AND previously published): `--bg-card-alt`, "You have
  unpublished changes." + **Discard** (ghost-red → confirm → revert draft to last published) +
  **Publish changes**. The safety net.
- **Autosave** ~30s inactivity → `draft_config` + rolling `autosave` version; quiet "Saved · just now";
  never publishes.

### A3. Version history + restore
**History⤺** → right drawer (420px; overlay <768px). Rows: kind pill (Published green/Autosave muted)
+ relative time + optional note; current published = "Current" chip. **Restore = restore-to-draft**
(never straight to live) → loads into `draft_config`, badge → Draft, toast "Restored to a draft —
review, then Publish." Retention last ~20 publishes + rolling autosaves (autosaves under an expandable
group). Empty → "No saved versions yet."

### A4. Responsive editor
- **≥1280:** full three-pane (left 224px, right 320px, preview flex).
- **768-1279:** left → 56px icon strip (labels in tap-flyout); right panel 300px.
- **360-767:** single pane + **bottom tab bar** (Edit / Preview / Theme — Shopify-mobile pattern);
  tapping a section pushes its settings full-width with a back chevron; top bar condenses to `← · badge
  · ⋯` (Save/Publish/History in a sheet); controls ≥44px; sliders get −/+; scheme popover + product
  picker become bottom sheets; no horizontal scroll at 320px.

---

## PART B — S3 design system

### B1. Element → role mapping (renderer source of truth)
background/card→`background`; h1-3 + product name→`heading`; body/subheading/nav/contact/captions/More→
`text`; primary+cart button, price, active category-pill, Load-more border, wordmark, testimonial
author→`button`; button label/icon→`on_button`; heading rule, editorial tagline, hero/CTA gradient
partner, Buy→/Book→ hint→`accent`; hairlines, card/media/input borders→`border`. Hero/banner image
overlay text = **forced light `#fff`** with the existing dark scrim (guaranteed contrast). Header/footer
= site base `Schemes[0]`; footer keeps fixed-dark chrome in v1. Gradients: hero split/centered =
`button`@0a→`accent`@14; cta+banner = `linear-gradient(135deg, button, accent)`; on-gradient text =
`on_button`/forced light.

### B2. Per-section schemes render (0-token, SSR-safe)
Renderer resolves `section.color_scheme → Schemes.find(id)` (fallback `Schemes[0]`) and sets **inline
CSS custom properties on the `<section>` wrapper**:
```jsx
<section style={{ ['--bg']: sc.background, ['--heading']: sc.heading, ['--text']: sc.text,
  ['--btn']: sc.button, ['--on-btn']: sc.on_button, ['--accent']: sc.accent, ['--border']: sc.border,
  backgroundColor: 'var(--bg)', color: 'var(--text)' }}>
```
Children read `var(--heading)` etc. Pure data→CSS: no `<style>` injection, identical SSR + editor
preview, works on ₹15k-Android/4G (custom properties universal; no `color-mix` needed). **Banding:**
`bandBg()` auto-tint applies only when `color_scheme==""`; once a look/scheme is assigned, alternating
bands come from the section's chosen scheme (looks assign "Subtle" to alternating sections).

### B3. Global Theme panel vs per-section (Shopify's split)
The **⚙ Theme** entry (today "Style & colours") = the **global gear**; the section panel = per-section.
Global Theme panel (collapsible groups): **1 Looks** (gallery of the 10 looks as preview cards; applying
writes `theme.look`, replaces `schemes`, sets fonts/scale/shape, assigns `color_scheme` ids across
sections; "keeps all your text & images"). **2 Colours** (scheme editor: 4-6 schemes, each 7 color
inputs w/ native picker + hex + live contrast read-out; add ≤6/remove ≥1; `Schemes[0]` locked
"Default"). **3 Typography** (heading+body font pickers from the curated list; heading scale 90-140;
body scale 90-125). **4 Layout & spacing** (section spacing 32-96; content width 1040-1440). **5 Shape**
(corner radius 0-32; border width 0-2; shadow none/soft/medium segmented). **6 Announcement bar**
(existing). **7 Template/Style** (the 10 layout styles — now purely layout, orthogonal to colour/token).

### B4. Tokens + ranges
**Fonts** (curated; each store loads only its 2 families, `display=swap` + preconnect): Sans — Inter,
Poppins, Nunito, DM Sans, Work Sans; Serif/Display — Playfair Display, Fraunces, Lora, Cormorant
Garamond. `heading_scale` 90-140 step5 default100; `body_scale` 90-125 step5 default100 (clamp so
effective mobile body ≥16px) — applied as root CSS-var multipliers. **Spacing:** `section_spacing`
32-96 step4 default64 (=`py-16`); `content_width` 1040-1440 step40 default1152 (=`max-w-6xl` band).
**Shape:** `corner_radius` 0-32 step2 (replaces per-template fixed radius); `border_width` 0-2 default1;
`shadow` none|soft|medium → none/shadow-sm/shadow-md. Validate ranges server-side (clamp like
`Commerce.normalise`).

### B5. The 10 curated Looks (exact values; all pairs contrast-verified ≥4.5:1)
Per scheme: `bg / heading / text / button / on_button / accent / border`. `S1`=light base, `S2`=alt
band, `S3`=bold/inverse (hero/CTA).

**1 · Clean Retail** — *classic-store, modern-grid* · Inter/Inter · radius 12, border 1, soft
- S1 `#ffffff / #0f172a / #475569 / #4f46e5 / #ffffff / #6366f1 / #e2e8f0`
- S2 `#f8fafc / #0f172a / #475569 / #4f46e5 / #ffffff / #6366f1 / #e2e8f0`
- S3 `#4338ca / #ffffff / #dbeafe / #ffffff / #4338ca / #c7d2fe / rgba(255,255,255,.22)`

**2 · Warm Handmade** — *warm-craft* · Poppins/Nunito · radius 24, border 1, soft
- S1 `#fffaf5 / #43241a / #6b4f3f / #c2410c / #ffffff / #ea580c / #f0e0d4`
- S2 `#fbeee3 / #43241a / #6b4f3f / #c2410c / #ffffff / #ea580c / #ecdccb`
- S3 `#9a3412 / #fff7ed / #fde8d7 / #ffffff / #9a3412 / #fdba74 / rgba(255,255,255,.22)`

**3 · Premium Editorial** — *elegant, boutique-luxe, studio-folio* · Playfair Display/Inter · radius 0, border 1, none
- S1 `#ffffff / #1c1917 / #57534e / #1c1917 / #ffffff / #a16207 / #e7e5e4`
- S2 `#faf9f6 / #1c1917 / #57534e / #1c1917 / #ffffff / #a16207 / #eceae6`
- S3 (gold CTA) `#1c1917 / #ffffff / #e7e5e4 / #eab308 / #1c1917 / #eab308 / rgba(255,255,255,.18)`  ← the `on_button=dark` case

**4 · Fresh Grocery** — *fresh-market* · DM Sans/DM Sans · radius 16, border 1, soft
- S1 `#ffffff / #1a2e05 / #44554a / #15803d / #ffffff / #4d7c0f / #e3ebe0`
- S2 `#f4f9f1 / #1a2e05 / #44554a / #15803d / #ffffff / #4d7c0f / #dfe8db`
- S3 `#166534 / #ffffff / #dcfce7 / #ffffff / #166534 / #86efac / rgba(255,255,255,.22)`

**5 · Clinical Trust** — *care-clinic* · Inter/Inter · radius 16, border 1, soft
- S1 `#ffffff / #0f2f3d / #475569 / #0e7490 / #ffffff / #0891b2 / #e2e8f0`
- S2 `#f0f9fb / #0f2f3d / #475569 / #0e7490 / #ffffff / #0891b2 / #dcecef`
- S3 `#155e75 / #ffffff / #cffafe / #ffffff / #155e75 / #67e8f9 / rgba(255,255,255,.22)`

**6 · Bold Food** — *bold-shop* · Poppins/Nunito · radius 18, border 1, medium
- S1 `#ffffff / #1c1917 / #57534e / #dc2626 / #ffffff / #ea580c / #ececeb`  (label 4.8; use `#c81e1e`=5.7 for margin)
- S2 `#fff7ed / #1c1917 / #57534e / #dc2626 / #ffffff / #ea580c / #f0e7db`
- S3 `#b91c1c / #ffffff / #fee2e2 / #ffffff / #b91c1c / #fca5a5 / rgba(255,255,255,.22)`

**7 · Minimal Mono** — *minimal* · Inter/Inter · radius 20, border 1, none
- S1 `#ffffff / #171717 / #525252 / #171717 / #ffffff / #171717 / #e5e5e5`
- S2 `#fafafa / #171717 / #525252 / #171717 / #ffffff / #171717 / #e5e5e5`

**8 · Studio Folio** — *studio-folio* · Fraunces/Inter · radius 0, border 1, none
- S1 `#ffffff / #111111 / #4b4b4b / #111111 / #ffffff / #111111 / #e6e6e6`
- S3 (ink) `#111111 / #ffffff / #d4d4d4 / #ffffff / #111111 / #ffffff / rgba(255,255,255,.2)`

**9 · Jewellery Luxe** — *boutique-luxe* · Cormorant Garamond/Inter · radius 0, border 1, soft
- S1 `#fffdf7 / #1b3a2f / #57534e / #14432f / #fdf6e3 / #7a5f10 / #ece5d3`  (accent-gold darkened from #9a7b1f → 5.9)
- S3 `#14432f / #f5efe0 / #e8e2d0 / #fdf6e3 / #14432f / #caa53d / rgba(245,239,224,.2)`

**10 · Festive Vibrant** — *cross-cutting; pairs with offer-festival (S4)* · Poppins/Nunito · radius 18, border 1, medium
- S1 `#fffbf5 / #500724 / #6b2145 / #be123c / #ffffff / #b45309 / #f3e6dd`
- S3 (marigold CTA) `#9d174d / #ffffff / #fce7f3 / #fbbf24 / #9d174d / #fbbf24 / rgba(255,255,255,.2)`

Backend implements as expanded `ThemePresets` (Look = schemes+fonts+shape, superseding primary/accent
presets; keep old 6 preset ids resolvable). Contrast ≥4.5:1 enforced in `Validate()` (editor also shows
a live read-out — this is the backstop).

### B6. Legacy synthesis (`primary/accent` → `Schemes[0]`)
```
Schemes[0] = { id:"scheme-1", label:"Default",
  background:"#ffffff", heading:"#111827", text:"#4b5563",
  button: theme.primary, on_button:"#ffffff", accent: theme.accent, border:"#ececec" }
```
Does not change any legacy render (§0.3 — legacy sections keep `color_scheme==""`). `primary/accent/font`
never removed.

## Validator limits
schemes 1-6, `Schemes[0]` label "Default", ids `^scheme-[0-9]+$` unique; role values valid hex/rgba;
scheme contrast text/bg ≥4.5 AND on_button/button ≥4.5 (clamp/reject); `section.color_scheme` resolves
or coerces to `""`; scales/spacing/width/radius/border clamped to ranges (corner_radius 0 valid via
sentinel); shadow ∈ set; fonts ∈ curated list; look ∈ 10 ids or `""`; focal x/y ∈ [0,1]. All clamps
degrade gracefully (never reject the whole config).

## Kept out (v1)
Full WYSIWYG richtext (flat string today); per-scheme shadow color / gradient backgrounds; continuous
per-element color overrides; section-tree drag/add-drawer/undo (= S5); footer scheme role; `color-mix`
derived inks.

## Compliance
Freeze respected (inside /website/editor + renderer; default generation unchanged; opt-in schemes).
0-token render (inline CSS vars; numeric tokens). Legacy safety by construction. **Locked for the
parallel backend build:** the 7 role ids + `Section.ColorScheme` + the §0.2 Theme field names + the 10
§B5 palettes.
