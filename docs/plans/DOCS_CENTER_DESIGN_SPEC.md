# DOCS_CENTER_DESIGN_SPEC.md — DC-S0 docs shell design spec (`/help`)

**Status:** ✅ APPROVED (pm review 2026-07-04). **Author:** product-designer (ticket `fa9d4865`).
**Consumers:** frontend-engineer (DC-S1 builds exactly this), qa-blackbox + security-auditor (DC-S3
verify against this). **Parent plan:** [DOCS_CENTER_PLAN.md](DOCS_CENTER_PLAN.md).

**Scope:** hub, category pages, article anatomy, new primitives, gated-pillar note, states, tokens.
Everything lives under `/help`. No changes to `web/components/Sidebar.tsx`, `Chrome.tsx`, or
`web/app/globals.css` (Meta-review freeze + commit boundary). Zero new npm deps. All rendering is
static/data-driven — 0 LLM tokens at render.

**Files in play:** `web/app/help/page.tsx`, `web/app/help/[slug]/page.tsx`, and the new
`web/lib/help/` split (types.ts, primitives.tsx, category files, index.ts preserving today's export
surface per DOCS_CENTER_PLAN.md).

**References studied:** Stripe Docs (left rail + right "On this page" scroll-spy + feedback widget),
Linear Docs (dark-first rail, prev/next cards, quiet group labels), Shopify Help Center (hub
hierarchy, topic browse). We take Stripe's three-zone article anatomy, Linear's dark-theme restraint,
Shopify's hub organization.

---

## 0. Foundations

### 0.1 Shell facts the layout depends on (verified)

- The **window scrolls** (the shell's outer flex is `min-h-screen`, so `main`'s `overflow-y-auto`
  never activates). Therefore: `position: sticky` rails work against the viewport, and
  `html { scroll-behavior: smooth }` in globals.css gives smooth anchor jumps for free.
- On `<lg` a **sticky 60px mobile top bar** overlays scrolled content → every anchor target needs
  `scroll-mt-20 lg:scroll-mt-8`.
- The CRM sidebar occupies **240px at lg+ (76px collapsed)**. Design for the 240px (expanded) case.
- **Light mode exists** (`[data-theme="light"]` set by the Sidebar theme toggle, persisted as
  `od-theme`). Every surface below is specified in tokens so it works in both themes. `text-white` on
  elements with an inline `background` style stays white in light mode (globals.css override) — brand
  CTA buttons are safe as-is.

### 0.2 Token map (no raw hex anywhere; inline `style={{ … var(--…) }}` or Tailwind arbitrary `bg-[var(--bg-hover)]`)

| Surface | Token |
|---|---|
| Page background | inherited `--bg-app` |
| Cards (rows, prev/next, related, support footer, category cards) | `--bg-card` + `1px solid var(--border)` |
| Quiet panels (TOC disclosure, Figure frame, AvailabilityNote) | `--bg-card-alt` + `--border` (Figure: dashed) |
| Hover fill (all rows/cards/buttons) | `--bg-hover` — **replaces every `hover:bg-white/5` / `hover:bg-white/10` in the current help pages** (they break in light mode) |
| Hairlines (dividers, rail lines, table row borders) | `--border-soft` |
| Headings / titles / current-rail-item emphasis | `--text-primary` |
| Body prose, ledes | `--text-secondary` |
| Meta (breadcrumbs, captions, counts, "Updated", group labels) | `--text-muted` |
| Accent (links, active TOC/rail item, counts on cards, Steps numbers) | `--brand`; hover `--brand-hover` |
| Accent fills (icon tiles, Steps circles, active rail bg) | `--brand-soft` |
| Hero tint | `--brand-soft` gradient (see 1.1) — **removes the current hard-coded `rgba(37,211,102,…)` WA-green tint** (WA green is reserved for chat UI per brand guidelines) |
| Tip / success | existing Tip pattern (`--emerald` label, emerald rgba fills — unchanged) |
| Warning | amber ramp (`text-amber-500` + rgba amber fills, mirroring Tip's implementation pattern — globals.css leaves amber for warnings) |
| Search input | `--input-bg` + `--input-border` |
| Focus | global `*:focus-visible` (2px `--brand` outline) — use real `<a>`/`<button>`/`<summary>` elements everywhere and this is free |

### 0.3 Type scale (docs-specific; Inter inherited)

| Role | Spec |
|---|---|
| Hub hero H1 / Page H1 | `text-2xl sm:text-3xl font-bold`, `--text-primary` |
| Lede / summary | `text-[15px]`, `--text-secondary`, `leading-relaxed` |
| Section H2 (in-article) | `text-lg font-semibold`, `--text-primary`, `mt-10 mb-3` (first: `mt-8`) |
| Article body | `text-[15px] leading-relaxed`, `--text-secondary` (up from today's 14px — docs readability; the CRM's 14px density stays elsewhere). Add `[&_strong]:font-semibold [&_strong]:[color:var(--text-primary)]` on the body wrapper |
| Row titles (lists) | `text-sm font-medium`, `--text-primary` |
| Row summaries | `text-[13px]`, `--text-muted` |
| Rail/TOC links | `text-[13px]` |
| Group labels ("On this page", rail header, result groups) | `text-[11px] font-semibold uppercase tracking-wider`, `--text-muted` |
| Meta lines (breadcrumbs, Updated, captions) | `text-xs`, `--text-muted` |

### 0.4 Breakpoint plan (one deliberate deviation from the ticket, justified)

| Range | Layout |
|---|---|
| 360–767 | Single column. No rails. TOC = `<details>` disclosure above body. Touch targets ≥44px; no horizontal page scroll (tables scroll inside their own wrapper) |
| 768–1023 | Same as phone, wider paddings (`sm:p-6`); hub grid 2-col |
| 1024–1279 (lg) | Article page: **2-col grid `[200px_minmax(0,1fr)]`** — docs rail appears. TOC stays a disclosure |
| ≥1280 (xl) | Article page: **3-col grid `[200px_minmax(0,1fr)_176px]`** — TOC right rail appears, disclosure hides |

**Why TOC is xl+ not lg+:** the CRM sidebar consumes 240px. At 1024px viewport the content area is
784−64 padding = 720px; three columns would leave the article ~440px — below the readability floor.
At 1280px: 976 usable = 200 (rail) + 32 + 536 (article) + 32 + 176 (TOC). At 1440px+ the article
column reaches its `max-w-2xl` (672px) cap.

Article grid container: `mx-auto max-w-[1120px] px-4 sm:px-6 lg:px-8`,
`lg:grid lg:grid-cols-[200px_minmax(0,1fr)] lg:gap-8 xl:grid-cols-[200px_minmax(0,1fr)_176px]`.
Article column `min-w-0`, inner content `max-w-2xl`. Hub container stays `max-w-5xl`; category page
`max-w-3xl`. Keep the existing `p-4 sm:p-6 lg:p-8` + `animate-fade-up` page-level pattern.

---

## 1. Hub `/help` — changes vs today

Order: hero search → Popular articles → Browse by topic (10-category grid) → support footer.
**The per-category full-listing sections at the bottom of today's hub are removed** — category pages
replace them; the hub becomes short and calm (Shopify pattern).

### 1.1 Hero + search
- Container: `rounded-2xl px-6 py-10 sm:py-12 text-center`, `style={{ background:
  "linear-gradient(135deg, var(--brand-soft) 0%, transparent 70%)", backgroundColor:
  "var(--bg-card-alt)", border: "1px solid var(--border)" }}`. Replaces the indigo→WA-green gradient;
  adapts to both themes.
- H1 "How can we help?" + sub-line copy unchanged; sizes per 0.3.
- Search input: keep anatomy (magnifier left, clear right). Changes:
  - **Remove `autoFocus`** (pops the mobile keyboard on every visit).
  - **`/` shortcut**: document keydown listener; when key is `/` with no modifiers and target isn't an
    input/textarea/contentEditable → `preventDefault()`, focus search. Hint chip inside input's right
    edge at lg+ only: 20px rounded-md keycap "/" — `text-[11px]`, `--text-muted`,
    `border: 1px solid var(--border)`, `background: var(--bg-card)`; hidden when input has a value.
  - Clear button hover: `hover:bg-[var(--bg-hover)]` (fixes light-mode bug).
  - Input row height ≥44px.

### 1.2 Popular articles
- Heading "Popular articles" (`text-lg font-semibold`). 5 rows via existing `ArticleRow` with
  `showCategory` chip. NEW row hover: `hover:bg-[var(--bg-hover)]` + existing arrow nudge. Row
  min-height ≥44px. Chip stays `--bg-hover` bg / `--text-muted` text.

### 1.3 Browse by topic — 10-category card grid
- Grid: `grid gap-3 sm:grid-cols-2 lg:grid-cols-3`.
- **Cards link to real category pages** `/help/<category-slug>` (today: dead `#anchors`).
- Card anatomy (whole card is the `<Link>`): `rounded-xl p-4`, `--bg-card` + `--border`:
  1. **Icon tile** (replaces bare emoji): 40×40 `rounded-lg`, bg `--brand-soft`, 20px inline-SVG
     stroke icon `color: var(--brand)`. Reuse Sidebar.tsx path data where a match exists (Website
     globe, WhatsApp, Instagram, Marketing megaphone, Billing card, Products cube, Reviews star,
     Customers); add tiny new paths: rocket (Getting started), wrench (Troubleshooting); Products cube
     doubles for Products & orders. Keep `HelpCategory.icon` (emoji) as data fallback rendered inside
     the same tile.
  2. Title `text-sm font-semibold`, `--text-primary`, `mt-3`, truncate.
  3. Description `text-[13px]`, `--text-muted`, `line-clamp-2`, `mt-1`.
  4. Count `text-xs font-medium`, `color: var(--brand)`, `mt-3`: "N articles →" — arrow nudges
     `translate-x-0.5` on hover.
- Hover: keep `-translate-y-0.5` lift + add `hover:bg-[var(--bg-hover)]`, `transition-all`.
- **Only render categories with ≥1 article** (hides Customers until Wave 2).
- Slugs (disjoint from article slugs — build-time test): `getting-started`, `website`, `whatsapp`,
  `products-orders`, `reviews`, `customers`, `instagram`, `marketing`, `billing`, `troubleshooting`.

### 1.4 Search results (while `q` set — same mechanic, new presentation)
- Count line: "N results for “q”" `text-sm`, `--text-muted`, `mb-4`.
- **Group by category** in `CATEGORIES` order: group label (`text-[11px] uppercase tracking-wider
  font-semibold`, `--text-muted`, `mt-6 first:mt-0 mb-2`) then `ArticleRow`s **without** the chip.
- Add category titles to the search haystack.
- No-results state: §6.1.

### 1.5 Support footer — keep exactly (already token-clean).

---

## 2. Category page `/help/<category>` (new)

Served by the existing `[slug]` route: dispatch `getCategory(slug)` first, then `getArticle(slug)`,
else `notFound()`. All 18 existing article URLs unchanged. `generateStaticParams` covers both sets.
Container `max-w-3xl mx-auto`, standard page padding, `animate-fade-up`.

1. **Breadcrumb**: `Help / <Category>` — style per §3.2; "Help" → `/help`; current crumb
   `--text-secondary`, not a link.
2. **Header** (`mt-2`): 48×48 icon tile (`rounded-xl`, `--brand-soft` bg, 24px brand SVG) beside the
   text (`flex items-start gap-4`; stacked at 360px). H1 per 0.3; description `text-[15px]`,
   `--text-secondary`, `mt-1`; count "N articles" `text-xs`, `--text-muted`, `mt-2`. Bottom hairline
   `border-b` `--border-soft`, `pb-6 mb-6`.
3. **AvailabilityNote** for `instagram`/`marketing` (§5) between header and list.
4. **Article list** — curated order = array order. Rows: `rounded-xl px-4 py-3.5`, `--bg-card` +
   `--border`, `space-y-2`; title `text-sm font-medium` `--text-primary` (**wraps, no truncate** —
   browse surface); summary `text-[13px]` `--text-muted` `line-clamp-2 mt-0.5`; trailing arrow as
   `ArticleRow`; hover `hover:bg-[var(--bg-hover)]` + nudge. Min height ≥44px.
5. **Support footer**: reuse article-page footer; left button "← All topics" → `/help`.
6. **Empty category**: never reachable — hidden from hub/rail/search; direct URL → `notFound()`.

---

## 3. Article page `/help/<article>` anatomy

Grid per 0.4. DOM order: docs rail (aside) → article column → TOC rail (aside). Both rails `<aside>`
with `aria-label`s ("Documentation" / "On this page").

### 3.1 Docs left rail (lg+, article pages only)
- Column 200px; `hidden lg:block`; `sticky top-8 self-start max-h-[calc(100vh-4rem)] overflow-y-auto`
  `pr-2 overscroll-contain`.
- Header: "Documentation" group label (0.3), `mb-3`.
- **Accordion of non-empty categories**, current article's category auto-open, others closed;
  independent toggles; local `useState` in a client `DocsRail` component; no persistence.
- Category row (`<button>`, full-width): `flex items-center justify-between gap-2 rounded-lg px-2.5
  py-2 text-[13px] font-medium`, `--text-secondary`, hover `--text-primary` +
  `hover:bg-[var(--bg-hover)]`; 12px chevron rotating 90° when open. Current category row:
  `--text-primary`. **No icons in the rail** (Linear-quiet).
- Article links under an open category: `block pl-3 ml-2.5 py-1.5 text-[13px]`, group container has
  `border-left: 1px solid var(--border-soft)` (continuous rail line); link `--text-muted`, hover
  `--text-secondary`; `line-clamp-2`.
- **Current article**: `color: var(--brand)`, `font-medium`, 2px `--brand` left border overlaying the
  hairline (`margin-left: -1px`).

### 3.2 Breadcrumbs
- `Help / <Category> / <Article title>` — `text-xs`, `--text-muted`, `flex items-center gap-1.5
  min-w-0`; "Help" → `/help`; category crumb → **`/help/<category>` (real page — today a dead
  `#anchor`)**; current crumb `--text-secondary`, `truncate` (`min-w-0`). Link hover: underline.

### 3.3 Header block
- H1 per 0.3. Lede = `summary`: `text-[15px]`, `--text-secondary` (promoted from muted), `mt-2`.
- "Updated 4 Jul 2026" (`updated?` ISO, rendered `en-IN` short-month): `text-xs`, `--text-muted`,
  `mt-3`; omit when absent.
- AvailabilityNote for gated-category articles (§5). Hairline `border-b` `--border-soft`, `pb-6 mb-6`.

### 3.4 TOC — "On this page" (only when `sections?.length ≥ 3`)

**xl+ right rail** (176px, `hidden xl:block`, `sticky top-8 self-start max-h-[calc(100vh-4rem)]
overflow-y-auto`):
- Label "On this page" (0.3), `mb-3`. List with `border-left: 2px solid var(--border-soft)`; items
  `block pl-3 py-1 text-[13px]`, `--text-muted`, hover `--text-secondary`, `line-clamp-2`.
- **Active item** (scroll-spy): `color: var(--brand)`, `font-medium`, 2px `--brand` left border
  overlaying (`margin-left: -2px`).
- Scroll-spy: client component, `IntersectionObserver` on section `<h2>`s, `rootMargin:
  "0px 0px -70% 0px"`; active = last heading above the top-30% line; on click set active immediately,
  native anchor + html smooth-scroll moves, `history.replaceState` the hash. SSR renders the full list.
- Articles with <3 sections at xl: the grid column stays, cell empty (Stripe behaviour).

**Below xl — `<details>` disclosure above body** (zero JS):
- `rounded-xl`, `--bg-card-alt`, `--border`, `mb-6`, `xl:hidden`.
- `<summary>`: `flex items-center justify-between px-4 py-3 text-[13px] font-medium`,
  `--text-secondary`, `cursor-pointer`, marker hidden (`[&::-webkit-details-marker]:hidden`,
  `list-none`), 14px chevron rotating 180° via `group-open:`; ≥44px tall; closed by default.
- Content: `px-4 pb-3`; links `flex items-center min-h-[44px] px-1 text-[13px]`, `--text-muted`,
  hover `--text-secondary`, `divide-y` with `--border-soft`. No scroll-spy inside.

### 3.5 Body
- Wrapper: `text-[15px] leading-relaxed`, `color: var(--text-secondary)`, + the `[&_strong]` lift.
- **Sections model** (`sections: [{id, title, body}]`): each renders `<section>` → `<h2 id={id}>` in
  the H style with `scroll-mt-20 lg:scroll-mt-8`, then body nodes. Legacy `body` articles render
  identically (upgraded `H` uses the same style). Body XOR sections enforced by unit test.
- **Anchor affordance** on section H2s: `group relative` heading; `<a href="#id">` rendering "#"
  `absolute -left-5`, `opacity-0 group-hover:opacity-100 focus-visible:opacity-100`,
  `color: var(--text-muted)`, hover `--brand`, `hidden lg:inline`, `aria-label="Link to <title>"`.

### 3.6 Prev / next footer cards
- Within the category's curated order. Render when the category has ≥2 articles; first article gets
  Next only, last gets Prev only (missing side = empty grid cell so Next stays right-aligned).
- `mt-10 grid gap-3 sm:grid-cols-2` (stacks at 360px).
- Card (`<Link>`): `rounded-xl p-4`, `--bg-card` + `--border`, hover `hover:bg-[var(--bg-hover)]`;
  label "← Previous"/"Next →" `text-[11px] uppercase tracking-wider font-semibold`, `--text-muted`,
  `mb-1`; title `text-sm font-medium`, `--text-primary`, `truncate`. Next card `text-right`. ≥44px.

### 3.7 "Was this helpful?" feedback bar
- Slim inline bar: `mt-10 pt-6`, `border-t` `--border-soft`; `flex flex-wrap items-center gap-3`.
- Prompt "Was this helpful?" `text-sm`, `--text-secondary`.
- Buttons "Yes"/"No" with 16px thumb SVGs; `h-11 sm:h-9 px-4 rounded-lg text-sm font-medium`,
  `--text-secondary`, `border: 1px solid var(--border)`, hover `hover:bg-[var(--bg-hover)]`.
- **Yes** → swaps to "Thanks for the feedback." + 16px check in `--emerald`. Local state only.
- **No** → opens `mailto:${SUPPORT_EMAIL}?subject=${encodeURIComponent("Docs feedback: " +
  article.title)}&body=${encodeURIComponent("Article: " + window.location.href + "\n\nWhat was
  missing or unclear?\n")}` and swaps to thanks. `encodeURIComponent` every part (S3 checks).
  Client component; compose href at click time.

### 3.8 Related articles
- Keep existing card design. Sourcing: `article.related` (curated slugs, dead slugs fail the unit
  test) else same-category minus self **minus the prev/next pair**; **cap 4**. Row hover
  `hover:bg-[var(--bg-hover)]` (fixes light-mode bug). Omit when empty.

### 3.9 Support footer
- Keep existing card; left button becomes "← <Category title>" → `/help/<category>`.

Footer stack order: feedback bar → prev/next → related → support footer.

---

## 4. Primitives — `web/lib/help/primitives.tsx`

Existing `P`, `UL`, `OL`, `Tip` unchanged. Two upgrades, four new. All server-safe, token-styled;
block primitives `my-4` (Tip/Warning/Figure/Table) or heading rhythm (H).

- **`H` (upgrade):** `text-lg font-semibold mt-10 mb-3`, `--text-primary`, `scroll-mt-20
  lg:scroll-mt-8` — identical to section-title H2s so legacy and sectioned articles match.
- **`Code` (upgrade):** add `break-all` (fixes `{WEBHOOK_URL}` overflow at 360px). Keep bg
  `--bg-hover` / text `--brand`.
- **`Steps`** — numbered how-to. `<Steps><Step title="Open the editor">…</Step>…</Steps>`. `Steps` =
  `<ol>` mapping children with indices. Each `Step`: grid `[24px 1fr] gap-x-3`; number circle
  `w-6 h-6 rounded-full grid place-items-center text-xs font-semibold`, bg `--brand-soft`, color
  `--brand`; 1px vertical connector (`border-left: var(--border-soft)`) from circle bottom to next
  step (absolute in the number column; omitted on last); optional `title` `text-sm font-medium`,
  `--text-primary`, `leading-6`; body below in article style; steps `pb-6 last:pb-0`. Max 9 steps.
- **`Warning`** — mirrors Tip's pattern on amber: `my-4 rounded-xl p-3 text-sm`, bg
  `rgba(245,158,11,0.08)`, border `1px solid rgba(245,158,11,0.25)`, label `Warning · `
  `font-semibold text-amber-500`, body inherits.
- **`Figure`** — `<Figure caption src? alt? ratio?="16/10" />`. Without `src` → **placeholder frame**:
  `rounded-xl aspect-[16/10]`, bg `--bg-card-alt`, `border: 1px dashed var(--border)`, centered 20px
  image-glyph SVG (`--text-muted`) + "Preview coming soon" `text-[11px]`, `--text-muted`, `mt-1.5`.
  Caption below: `text-xs`, `--text-muted`, `mt-2`, left-aligned. With `src` (post-review wave):
  `<img loading="lazy" decoding="async">`, `rounded-xl`, `border --border`, alt defaults to caption.
  Block spacing `my-5`.
- **`Table`** — `<Table head={[…]} rows={[[…],…]} />`. Wrapper `my-4 overflow-x-auto rounded-xl`,
  `border --border` (scroll INSIDE the wrapper, never the page). `<table class="w-full text-sm">`;
  `<th>`: `text-left text-[11px] font-semibold uppercase tracking-wider px-4 py-2.5`, `--text-muted`,
  header row bg `--bg-card-alt`; `<td>`: `px-4 py-2.5`, `--text-secondary`, rows `border-t`
  `--border-soft`. No zebra. Max 5 columns.

---

## 5. Gated-pillar AvailabilityNote (Instagram / Marketing)

One component `<AvailabilityNote pillar="instagram"|"marketing" />`, rendered (a) on the category
page under the header, (b) on each article in that category under the lede. Never amber/red.

- Visual: `rounded-xl p-4`, `--bg-card-alt` + `--border`, `flex gap-3 items-start`; 18px
  clock/rollout SVG in `--brand`, `mt-0.5`; title `text-sm font-medium`, `--text-primary`; body
  `text-[13px]`, `--text-secondary`, `mt-1`; optional link "See your plan →" `text-[13px]
  font-medium`, `--brand` → `/billing`.
- Draft copy (DC-S2/pm owns final; MANIFESTO §2.1 voice, no dates promised):
  - Instagram — "Instagram is rolling out" / "These guides show how Instagram works in SmartSeller
    once it's switched on for your workspace. You can read ahead now — everything here will match
    what you see when it goes live for you."
  - Marketing — "Marketing is coming to your plan" / "These guides preview what SmartSeller's
    Marketing tools will do for you. They're not switched on for everyone yet — check Subscriptions
    to see what's included in your plan."

---

## 6. States and edge cases

1. **Search no-results:** centered `py-10 text-center`: 24px magnifier glyph (`--text-muted`) →
   "No results for “{q}”" `text-sm font-medium` `--text-primary` → "Check the spelling or try more
   general words." `text-[13px]` `--text-muted` `mt-1` → actions `mt-4 flex justify-center gap-2`:
   ghost "Browse all topics" (clears query; `h-11 sm:h-9 px-4 rounded-lg border --border`,
   `--text-secondary`, hover `--bg-hover`) + "Contact support" mailto (`text-sm`, `--brand`).
2. **Empty category:** never rendered (hidden from hub/rail/search; direct URL → `notFound()`).
3. **Long titles:** H1 wraps; breadcrumb current-crumb truncates; hub/popular/search rows truncate
   1 line; category-page rows wrap; rail + TOC links `line-clamp-2`; prev/next truncate 1 line.
4. **Keyboard/focus:** real `<a>`/`<button>`/`<summary>` everywhere → global `:focus-visible` 2px
   `--brand` outline; "#" anchor reveals on `focus-visible`; `/` never steals focus from a field;
   `<details>` natively keyboard-operable. Tab order = DOM order.
5. **Both themes:** audit — (a) all hover fills `hover:bg-[var(--bg-hover)]`, zero `bg-white/*`;
   (b) hero gradient per §1.1; (c) `text-white` only on inline-background elements; (d) Tip/Warning
   rgba tints verified on both `--bg-card` values at QA; (e) icon tiles use theme-defined tokens.
6. **Loading/empty:** everything SSG + instant client search — no spinners/skeletons; article with no
   `related` and 1-article categories omit those blocks.

---

## 7. Content limits (enforced in DC-S1 unit tests alongside body-XOR-sections)

| Field | Limit |
|---|---|
| Article title | ≤ 60 chars |
| Summary | ≤ 140 chars |
| Section title | ≤ 48 chars |
| Section id | kebab-case `^[a-z0-9]+(-[a-z0-9]+)*$`, unique within article |
| Category description | ≤ 90 chars |
| `updated` | ISO `YYYY-MM-DD` |
| `related` | ≤ 4 slugs, all must resolve |
| Keywords | ≤ 200 chars |
| Slugs | kebab-case; article ∪ category slugs globally disjoint |
| Steps | ≤ 9 per block |
| Table | ≤ 5 columns; header cells ≤ 24 chars |
| Figure caption | ≤ 120 chars |

---

## 8. Deliberately kept out

Cmd+K modal (the `/` shortcut is 90% of the value) · body-text search + highlighting (follow-up #4) ·
scroll-spy in the mobile disclosure · copy-link toasts on headings · reading-time estimates ·
feedback telemetry (follow-up #5) · container-query layout (optional later) · cross-category
prev/next chaining · rail localStorage persistence.

## 9. Compliance

- **Freeze:** everything under `/help`; no edits to Sidebar/Chrome/globals.css/middleware; the CRM
  nav item stays "Help".
- **0-token rule:** static TS content modules, SSG via `generateStaticParams`; client JS limited to
  search, rail accordion, scroll-spy, feedback.
- **Zero new npm deps:** native `<details>`, `IntersectionObserver`, inline SVGs, Tailwind only.
