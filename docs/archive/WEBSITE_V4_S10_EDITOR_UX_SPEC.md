# WEBSITE_V4_S10_EDITOR_UX_SPEC.md — Custom CSS (the bounded code layer)

> **SHIPPED-STATE CORRECTION (2026-07-08):** where this draft says `theme.custom_css`, the shipped
> design uses **two TOP-LEVEL `Config` fields**: `Config.CustomCSSSource` (the RAW input the editor box
> binds to — lossless round-trip; stripped from `PublicView`, never rendered) and `Config.CustomCSS`
> (the sanitized, `#ss-store`-scoped field that Validate derives from the source — this is the ONLY one
> rendered, and it's kept in `PublicView`). This is a better data model than the single
> `theme.custom_css` field drafted here (it makes the box lossless). Read this spec for the UX; the
> field model above + the [S10 code-cage spec](WEBSITE_V4_S10_CODE_CAGE_SPEC.md) §2.1 are authoritative
> for the data shape.

**Status:** ✅ SHIPPED (2026-07-08, commit `8503cd1`). **Author:** product-designer.
**For:** frontend-engineer (build) + backend-engineer (the sanitize-preview endpoint) + security-auditor
(owns the cage this surface consumes). **Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) S10 + §6.3
(founder-LOCKED: custom CSS + curated embeds only; no custom HTML in v1; no raw JS ever) +
[WEBSITE_V4_EDITOR_SPEC.md](WEBSITE_V4_EDITOR_SPEC.md) + [WEBSITE_V4_S5_EDITOR_UX_SPEC.md](WEBSITE_V4_S5_EDITOR_UX_SPEC.md)
+ [WEBSITE_V4_S8_ASSISTANT_SPEC.md](../plans/WEBSITE_V4_S8_ASSISTANT_SPEC.md).
**Companion (authoritative for the sanitizer):** [WEBSITE_V4_S10_CODE_CAGE_SPEC.md](WEBSITE_V4_S10_CODE_CAGE_SPEC.md)
(security-auditor, in parallel) — this spec covers ONLY the human surface and defers every strip/block/scope
RULE to the cage.

**Freeze-safe:** all UI inside `web/app/website/editor/`; the endpoint under the existing `/api/website`
group; the sole renderer change is additive and **byte-identical when `theme.custom_css` is empty** (no
`<style>`, no scoping class → published + Meta-reviewer DOM unchanged). **0-token render** (custom CSS is
pure data → a `<style>` text node, like `announcement`/schemes; no LLM at render). **Zero new npm deps** —
a dependency-free monospace editor (no CodeMirror/Monaco); syntax highlighting is an explicit *later* dep
decision (§3), not assumed. Voice: warm, plain, owner-in-control, honest — this is a **tool, not AI**, so
never "trust the AI"; the doer of the safety adjustments is *SmartSeller* (the cage), surfaced, never silent.

## 0. The one principle
**A custom-CSS edit is just another `history.update(nextConfig)`** — the textarea writes
`theme.custom_css` (raw) through the same `useEditorHistory` stack as every other edit, so the whole
S2/S5 safety system is reused for free: it lands in the **draft** (never live), coalesces into discrete
undo steps, re-arms the 30s autosave, flips the Draft badge + unpublished-changes strip, is captured by
Version history, and goes live ONLY on Publish. No second edit path, no bespoke "save CSS" button.
**Corollary (the honesty axiom):** the preview and the "we adjusted N things" surface are driven by the
**same server sanitizer that ships** (§4) — so what the owner is told is, by construction, what publishes.

## 1. Where it lives
A **dedicated left-rail entry that opens Custom CSS as a mode of the right settings panel** — the exact
pattern S8's assistant established. It joins the store-level nav group at the bottom of `leftNav`
(page.tsx ~584–589), directly **after** Theme / Business / SEO / Checkout, visually separated and marked
with a code glyph: `</> Custom CSS`. Selecting it sets `tab="css"` and swaps the 320px right aside to the
CSS panel; the centre preview stays visible so a change reads instantly.

**Why here (justified against the IA), not the two alternatives:**
- *Not a section under Theme "Advanced":* Theme is already a 7-group scrolling accordion of visual
  **tokens**; a full-height code box nested in a collapsible would be cramped (especially on mobile) and
  mis-frames CSS as "a theme setting." Custom CSS is **store-level config that is not a section setting
  and not a token** — it belongs with the other hand-built store-level panels (Business / SEO / Checkout),
  which is exactly the group it joins.
- *It sits LAST and wears a code glyph* → discoverable for the power user, clearly the deepest layer, and
  out of the beginner's face (below the section tree, the theme gear, and every everyday control).
- Editor-internal nav is **NOT** the frozen CRM nav (per S8) → adding one `Tab` value + one rail button is
  freeze-safe.

## 2. Files
| File | Action |
|---|---|
| `web/components/website/editor/CssPanel.tsx` | NEW — the panel: intro/scope line, monospace editor, size meter, adjustments surface, safety + reversibility notes, Clear, Expand ⤢ |
| `web/components/website/editor/useCssPreview.ts` | NEW — debounced hook: raw CSS → the sanitize-preview endpoint → `{sanitized, notes, bytes, limit, status}`; last-good fallback; abort in-flight on new input |
| `web/app/website/editor/page.tsx` | EDIT — add `"css"` to `Tab`; a `</> Custom CSS` `navBtn` in the store-level group; route the preview through a `sanitized`-substituted config; on `<1024` it opens full-width in the Edit tab via the existing `mobileFocus` path (no new mobile tab) |
| `web/components/website/SiteRenderer.tsx` | EDIT (additive) — in `StoreChrome`, ONLY when sanitized CSS is non-empty, add a scope class to the root `<div>` + render `<style>` after `<FontLoader>` (§10). Empty → byte-identical |
| `web/lib/api.ts` | EDIT — `cssPreview()` method + `CssNote`/`CssPreviewResponse` types; add `custom_css?: string` to `WebsiteTheme` |

Optional (Expand overlay, §8): `CssPanel` renders it inline; no extra file required.

## 3. The editor control — dependency-free monospace (v1 default)
A hand-rolled `<textarea>`, styled to read as code, reusing CRM tokens — **no editor dependency**:
- **Type:** `font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`; **≥16px** (a11y +
  prevents iOS zoom); line-height ~1.6; `spellcheck=false autocapitalize=off autocorrect=off
  autocomplete=off`. Box: `--bg-app` fill, `--text-primary` ink, `1px --border`, focus-visible ring
  `--brand`; over-cap → red border (`#f87171`).
- **Wrap:** **soft-wrap ON** (`wrap="soft"`, `white-space: pre-wrap; word-break: break-word`) so a long
  line never forces horizontal scroll on a phone — monospace keeps the "code" feel without a gutter.
  (True no-wrap + line-number gutter is a syntax-highlight-dep enhancement — see below.)
- **Tab-to-indent (with an a11y escape):** `Tab` inserts two spaces at the caret; `Shift+Tab` outdents the
  line; **`Esc` blurs the box** (moves focus to the panel) so keyboard/AT users are never trapped. A
  persistent hint line + `aria-keyshortcuts="Tab Escape"` announce it: *"Tab indents · Esc leaves the box."*
- **Size:** min-height ~220px (desktop) / grows with content to ~50vh then scrolls internally; full panel
  width. **Placeholder ghost:** `/* Example: tighten your headings */` newline `h1 { letter-spacing: -.02em; }`.
- **Meter (below the box):** `"{used} KB of {limit} KB"` — a thin bar (`--brand` fill) + text equivalent;
  amber (`#f59e0b`) at ≥90%, red over cap (never color-only — the text says "Over the limit").
- **Control states:** empty (placeholder) · focused (ring) · typing (debounced "Checking…" pill, §4) ·
  valid-applied (subtle ✓ `--emerald` + meter) · partially-sanitized (adjustments card, §4) · over-cap
  (red meter + border + note) · lint-error (last-good preview + soft "Retry", §9) · loading (skeleton box
  while the config loads) · cleared (empty + "Undo").

**Explicit dep decision (defaulted):** v1 ships the plain monospace textarea above. **Syntax highlighting
(CodeMirror/Monaco) is a dependency and is deliberately deferred** to a later, explicit decision. If we ever
want highlighting without a heavyweight dep, the cheapest zero-dep path is a read-only highlighted `<pre>`
layer positioned behind a transparent textarea (hand-rolled tokenizer) — flagged, **not** assumed here.

## 4. Live feedback + the honesty contract (the critical section)
**The owner must always see, and be told about, exactly what will ship. Never silently drop.**

**The loop (WYSIWYG-sanitized):**
1. Typing writes `theme.custom_css` (RAW, lossless — their code is never mangled in the box) via
   `history.update(next, "theme:custom_css")` (coalesced 700ms like other text kinds → one undo step per
   burst; Clear is its own step).
2. ~500ms after the last keystroke, `useCssPreview` calls the **sanitize-preview endpoint** (§4.1). The
   centre preview re-renders with the **sanitized** result substituted into a preview-only config (the
   draft keeps RAW) — so the preview is byte-for-byte what the live store will render.
3. The response drives two surfaces below the editor: the **size meter** and the **adjustments card**.

**The adjustments card (the honesty surface).** When `notes.length > 0`, a card renders under the editor
(`--bg-card-alt`, hairline `--border`, `role="status" aria-live="polite"`):
- Header (doer = SmartSeller, warm, non-scary): **"SmartSeller adjusted {n} thing/things to keep your store
  safe and fast."**
- One row per note: a severity icon (aria-hidden) + `note.message` (the plain sentence) + an optional
  monospace **snippet chip** (truncated, so they can find the line) + optional "Why?" disclosure. Severity
  → treatment: `removed` (scissors/shield, amber ink), `rescoped` / `info` (info dot, muted ink),
  `skipped` (question, muted). **Never color-only** — the message names what happened.
- Nothing here blocks Save or Publish. The safe subset applies; the owner is informed; they fix at leisure.

**The bad pattern we are explicitly beating.** A *silent strip* — Shopify's raw `Edit code` / a plain
custom-CSS box that just doesn't apply a disallowed rule — makes the owner think **SmartSeller is broken**:
they retype the same rule, watch it "not work," lose trust, and file a support ticket. Surfacing every
adjustment (what + why + where) turns a scary black box into a tool the owner trusts. This is the core
builder honesty principle; it is non-negotiable for S10.

**Message copy is the human surface (mine); the trigger is the cage's (theirs).** The UI renders
`note.message` verbatim from the endpoint. The copy templates in §5 are the agreed VOICE for each note
family; the cage decides which rule fires which family/`code`. Designer + security-auditor align the final
strings before build.

### 4.1 Backend contract (the interface the surface consumes — sanitizer internals deferred to the cage)
**`POST /api/website/css/preview`** (authed, workspace-scoped, `/api/website` group; **0-token**, pure-CPU;
debounced ~500ms client-side; rate-limited ~30/min/ws — final route name + limit are backend's, this is the
shape the UI needs). It runs the **exact same Go sanitizer that render/publish use** — one implementation,
one thing for security-auditor to fuzz, **zero client/server drift** (this is what makes the honesty
contract true by construction; see §0 corollary).
- **Request:** `{ css: string }` (body-capped).
- **Response:** `{ sanitized: string, notes: CssNote[], bytes: number, limit: number }` where
  `CssNote = { code: string, severity: "removed"|"rescoped"|"skipped"|"info", message: string, snippet?: string, count?: number }`.
- **Graceful degradation (required):** on failure/timeout the hook keeps the **last-good sanitized** in the
  preview (NEVER the raw, unsanitized string — that would preview something that won't ship and could show
  something unsafe) and shows a soft, retryable note (§9). Save/publish re-sanitize server-side regardless,
  so nothing unsafe can ship even if the preview call never succeeds.

> **Rejected alternative — a client-side sanitizer mirror.** Instant, no round-trip, but it duplicates the
> cage in JS: the two implementations *will* drift, and the moment they do the "we adjusted 2 things" surface
> lies about what shipped — breaking the one principle. A 0-token, rate-limited, debounced server call is
> cheap and the *only* design that keeps the honesty axiom honest. **This is my single strongest recommendation.**

## 5. Trust + framing — copy deck (warm, plain, owner-in-control; not AI)
- **Rail entry:** `</> Custom CSS` (tooltip/subtitle: *"Advanced — fine-tune your design with code."*)
- **Panel title:** `Custom CSS`
- **Scope line (top, always):** *"Applies across your whole store, on every page."* (§6)
- **Empty state:** *"Add custom CSS to fine-tune fonts, spacing and colours beyond the theme controls. Most
  stores never need it — the Theme panel and section settings already cover almost everything."*
- **Cross-pointers (empty state, ties the "go deeper" story — §7):** *"Prefer to just describe a change?
  **Ask SmartSeller.** Want to drop in a video or Instagram post? **Add a Video or Instagram section.**"*
- **Safety note (persistent, under the box):** *"Your CSS only styles your storefront — it can't run code
  or affect anything else."*
- **Reversibility note:** *"Every change stays in your draft until you Publish. Clear the box anytime to
  remove it."*
- **Editor hint:** *"Tab indents · Esc leaves the box"* (+ on coarse/narrow: *"· easiest on a computer"*).
- **Checking:** `Checking…` · **Applied (clean):** `Applied to your store ✓`
- **Adjustments header:** *"SmartSeller adjusted {n} thing/things to keep your store safe and fast."*
- **Note families (message templates — voice mine, trigger the cage's):**
  - `@import` removed → *"Removed an @import. External stylesheets aren't allowed — they slow your store and
    can be a security risk."*
  - external `url()` removed → *"Removed a link to {host}. Custom CSS can only use your own store's images
    and files."*
  - `javascript:`/script-like removed → *"Removed something that tried to run code. Custom CSS can style your
    store, but it can never run scripts — that keeps every store on SmartSeller safe."*
  - selectors rescoped → *"Scoped {n} rules to your storefront so they only affect your store — not your
    SmartSeller dashboard or anything else."* (severity `info`)
  - unreadable rule skipped → *"Skipped a line I couldn't read: `{snippet}`. Check for a missing bracket or
    semicolon."* (severity `skipped`)
- **Over cap:** *"Your CSS is over the {limit} KB limit. The part past the limit isn't applied — trim it to
  fit."*
- **Lint error:** *"Couldn't check your CSS just now — showing your last saved version. Retry"*
- **Cleared:** *"Custom CSS cleared. Undo"*

## 6. Scope model surfaced to the user
v1 custom CSS is **site-wide** (plan S10: "per-site, scoped to the storefront container") — one CSS layer
for the whole store, every page. Both facts are surfaced so expectations are right:
- **Reach:** the top scope line — *"Applies across your whole store, on every page."* — sets that it is
  global (not per-section, not per-page). This matches Wix's global `global.css` mental model.
- **Containment (safety, from the cage):** the safety note + the `rescoped` adjustment tell the owner their
  rules are automatically confined to their storefront and cannot touch the SmartSeller dashboard or any
  other store. The owner never types a scope prefix; SmartSeller does it and says so.

## 7. Curated embeds — the coherent "go deeper" story
Embeds already ship as S6 **sections** (`video`, `instagram-embed`) — do not redesign them. The mental model
is **three depths of customization**, cross-linked, not merged:
1. **Theme + section settings** — no code (everyone).
2. **Ask SmartSeller** — describe the change in words (S8).
3. **Custom CSS + embed sections** — for people comfortable with code/content (S10 + S6).
CSS and embeds share the depth-3 narrative but are **different mechanisms and stay on their native surfaces**:
an **embed is content** you add where it should appear (`+ Add section` → Video/Instagram, in the page flow);
**CSS is a global style layer** (the store-level rail entry). Merging them into one "Code" tab would wrongly
imply an embed is global styling, or that CSS drops a visible block. Tie them with **one line of cross-copy
each** (the empty-state pointer above; the Add-section drawer's existing blurbs already frame the embed
sections) — coherent story, separate, correct surfaces.

## 8. Responsive + a11y (360 / 768 / 1280)
- **1280+ (three-pane):** CSS = the 320px right-panel mode; monospace soft-wrap box + meter + adjustments
  below; centre preview live-updates with the sanitized CSS. A **`Expand ⤢`** button (panel header) opens a
  full-height editing overlay — **two panes: code left (~46%) + live preview right**, dimmed canvas behind,
  Esc-close + focus-trap + return-focus (reuses `AddSectionDrawer` overlay mechanics). This is the
  "professional, not a scary box" upgrade. *(RECOMMENDED; may fast-follow if S10 scope is tight — the
  320px baseline is fully functional because the centre preview already shows the result.)*
- **768–1023 (tablet / mobile shell):** opens **full-width in the Edit tab** via the existing `mobileFocus`
  push (a `‹ Back` chevron), exactly like SEO/Checkout today — no new bottom tab. The **Preview** bottom tab
  shows the result; Expand → full-screen sheet.
- **360 (phone):** full-width; **≥16px** monospace, soft-wrap (no h-scroll at 320px); meter + adjustments
  stack; a soft, **non-blocking** hint *"…easiest on a computer."* We keep it fully functional — pasting a
  snippet a developer sent is a real phone task; blocking would be paternalistic and the box works.
- **a11y:** textarea `aria-label="Custom CSS"`, `aria-describedby` → the hint + safety note; Esc-to-exit +
  `aria-keyshortcuts`; adjustments region `role="status" aria-live="polite"` (AT hears "SmartSeller adjusted
  2 things"); notes are icon+**text** (never color-only); meter has a text equivalent + "over the limit"
  wording (not just red); focus-visible rings on box + every button; **≥44px** targets for Expand / Clear /
  Retry / note disclosures.

## 9. States coverage
Empty (placeholder + empty-state copy) · focused · typing (`Checking…` pill; preview holds last-good until
the new result lands) · **valid-applied** (`Applied ✓` + meter) · **partially-sanitized** (adjustments card
lists every change) · **over-size-cap** (red meter + red border + over-cap note; overflow not applied, rest
still applies + publishes) · **lint-error/offline** (last-good sanitized stays in preview + soft "Retry";
save re-sanitizes anyway) · **cleared/reset** (box empties, one undo step, "Undo" affordance — no scary
`confirm()`) · **draft-vs-published** (CSS rides the existing Draft/Live badge + the "You have unpublished
changes" strip + Publish + Version history — nothing new; the existing surfaces already say it's in the
draft and not live yet) · loading (skeleton box).

## 10. Storefront render (additive; byte-identical when empty)
- **Field:** `theme.custom_css` (RAW, optional; `"" `/absent = feature off), added to `WebsiteTheme` — lives
  in the `website_config` JSONB, **no migration** (like `schemes`/tokens).
- **Injection (SiteRenderer `StoreChrome`):** ONLY when the sanitized CSS is non-empty →
  (a) add a scope class to the existing root `<div className="min-h-full w-full">` (the cage's prefix
  target), and (b) render `<style>{sanitizedCss}</style>` immediately after `<FontLoader>` (mirrors how
  `page.tsx` injects `ASSIST_PULSE_CSS`). **Empty → no class, no `<style>` → DOM byte-identical to today**
  (freeze + legacy-render safety, proven by the S2 golden snapshots).
- **Sanitized, always:** the public SSR renders the **server-sanitized, scoped** CSS; the editor preview
  substitutes the sanitized string (from §4.1) into a preview-only config so WYSIWYG matches exactly. The
  draft/saved config keeps RAW so the box round-trips losslessly.
- **0-token:** pure data → a `<style>` text node; no LLM at render (same class as `announcement`/schemes).
- **Deferred to the cage (security-auditor):** the exact scope-prefix token/mechanism, every strip/block/
  scope RULE, and whether the sanitized output is **persisted** (recommended: sanitize-on-publish into a
  stored field for render perf + auditability) vs computed on read — db-architect + backend + cage decide.

## 11. Limits / validator (surface-level; cage is authoritative)
- `custom_css` size-capped (recommend ~**20 KB** — generous for "fine-tuning," comfortably inside the plan's
  256 KB total-config budget; **backend sets the final number**). **Over-cap truncates, never rejects the
  whole config** (matches EDITOR_SPEC "all clamps degrade gracefully"); the overflow is surfaced (§9).
- The authoritative sanitizer runs at **save + publish** and **backs the preview endpoint** — one source of
  truth (§4.1).
- Preview endpoint: 0-token, debounced, rate-limited. Everything else = the cage.

## 12. Kept out (v1)
Custom-HTML section (founder-LOCKED → v2) · raw JS (permanent) · syntax highlighting / CodeMirror-Monaco (a
dep — explicit later decision; §3) · line-number gutter + inline linting-as-you-type (need the highlight
dep) · per-section / per-page CSS scoping (v1 is site-wide) · SCSS/LESS, a CSS-variable UI, theme-token
autocomplete · "reveal the generated theme CSS" · importing external stylesheets/fonts (blocked by the cage;
fonts come from the curated Theme list) · a merged "Code" tab for CSS + embeds (§7).

## 13. Compliance
Freeze respected (UI inside `/website/editor`; endpoint in the `/api/website` group; the sole renderer change
is additive and **byte-identical when `theme.custom_css==""`** → published storefronts + the Meta-reviewer
walkthrough unchanged; no nav/route/default-generation change). **0-token render** (data → a `<style>` text
node). **Zero new deps** (dependency-free monospace textarea; highlighting is a flagged later decision).
**Honesty:** every sanitizer adjustment is surfaced with what/why/where — never silently dropped; the surface
is driven by the same sanitizer that ships. Familiar to switchers (Squarespace live-apply + usage meter +
surfaced errors; Wix global site-wide CSS) with our honesty upgrade. Three breakpoints, ≥44px targets, ≥16px
input, focus states, `aria-live` adjustments, no horizontal scroll at 320px. **The sanitizer rules, scope
mechanism, and XSS corpus are owned by [WEBSITE_V4_S10_CODE_CAGE_SPEC.md](WEBSITE_V4_S10_CODE_CAGE_SPEC.md)
(security-auditor) — this spec consumes that cage; it does not define it.**
