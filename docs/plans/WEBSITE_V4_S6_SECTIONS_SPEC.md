# WEBSITE_V4_S6_SECTIONS_SPEC.md — section library wave 2 (personality + proof)

**Status:** ✅ APPROVED (2026-07-05). **Author:** product-designer. **For:** backend-engineer (registry +
validator + embed normalizers), frontend-engineer (renderers), security-auditor (embed cage). **Parent:**
[WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) §5; shape in [WEBSITE_V4_S4_SECTIONS_SPEC.md](WEBSITE_V4_S4_SECTIONS_SPEC.md);
roles in [WEBSITE_V4_EDITOR_SPEC.md](WEBSITE_V4_EDITOR_SPEC.md) §B1/B2.

Plugs into the SAME registry (`registry_sections.go` → append an `s6SectionDefs` slice in `init()`), block
model (`blocks.go`), `ValidateValue`/`validatePreset` path, and renderer dispatch (`sections.tsx`
`renderS4Section` + `S4_SECTION_TYPES`). All 0-token, mobile-first, ≥44px, freeze-safe (new types never in
a legacy config; the two legacy upgrades — gallery, and the hero precedent — are additive-and-empty-inherits).

## 0. Shared contracts

### 0.1 Embed cage — SECURITY-CRITICAL (reconstruct, don't allow-list)
YouTube/Instagram must NOT ride the raw Maps path. The normalizer **extracts a charset-constrained id and
reconstructs a fixed-template src** — so the only attacker-influenced bytes reaching `<iframe src>` are
`[A-Za-z0-9_-]`. Strictly stronger than the host allow-list.

**Backend (additive):** add `Embed string json:"embed,omitempty"` to `Setting` (values `""`|`"youtube"`|
`"instagram"`). Route `KindEmbedURL` in `ValidateValue` by `st.Embed`:
- `""` → existing `safeEmbedURL(s, st.AllowHosts)` — **Maps untouched** (keep the 35-input-proven path).
- `"youtube"` → `safeYouTubeEmbed(s)`; `"instagram"` → `safeInstagramEmbed(s)`.
`AllowHosts` still declared on YT/IG settings (defense-in-depth on input hosts).

**`safeYouTubeEmbed(raw) → "" | "https://www.youtube-nocookie.com/embed/{id}"`**: require https; host ∈
{youtube.com, www.youtube.com, m.youtube.com, youtu.be, www.youtube-nocookie.com}; extract 11-char id from
`watch?v=` / `youtu.be/<id>` / `embed/<id>` / `shorts/<id>`; **id must match `^[A-Za-z0-9_-]{11}$`** (else
`""`); reconstruct nocookie embed. Optional `?start=N` only if a `t=`/`start=` param is **digits-only**.

**`safeInstagramEmbed(raw) → "" | "https://www.instagram.com/{p|reel|tv}/{code}/embed"`**: require https;
host ∈ {instagram.com, www.instagram.com}; find a `p|reel|tv` segment, take the NEXT segment as shortcode;
**shortcode `^[A-Za-z0-9_-]{1,24}$`** (else `""`); reconstruct media-only `/embed` (NOT `/embed/captioned`
— our own `caption` setting supplies text). Operate on parsed components, never concat raw input.

**iframe sandboxes (frontend, minimal grant, mirror the Maps iframe, NO allow-top-navigation):**
- YouTube: `sandbox="allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox
  allow-presentation"`, `allow="encrypted-media; picture-in-picture; fullscreen"` (+ `autoplay` only on the
  click-injected iframe whose src gains `?autoplay=1`), `referrerpolicy="strict-origin-when-cross-origin"`,
  `loading="lazy"`, `title`.
- Instagram: `sandbox="allow-scripts allow-same-origin allow-popups allow-popups-to-escape-sandbox"`,
  `referrerpolicy`, `loading="lazy"`, `title`. Frame is cross-origin so allow-same-origin scopes to the
  provider, not our page.

**CSP (flag to security/infra):** storefront CSP must add `frame-src`/`child-src`:
`https://www.youtube-nocookie.com https://www.instagram.com`; `img-src`: `https://i.ytimg.com` (YT facade
poster). If CSP can't widen, the video facade degrades to the scheme-gradient placeholder.

### 0.2 New length caps (blocks.go): `maxFAQQuestion=160 maxFAQAnswer=600 maxColTitle=60 maxColText=200
maxTeamName=60 maxTeamRole=60 maxTeamBio=200 maxCaption=200 maxCompareLabel=24 maxIWTBody=600`.
### 0.3 Block max-counts: `maxFAQItems=12 maxColumns=4(min 2) maxTeamMembers=12 maxGalleryImages=24`.
### 0.4 No new SettingKind (reuse Text/Textarea/Image/Select/Checkbox/Range/URL/EmbedURL); only structural
add is `Setting.Embed`.
### 0.5 States: live = render nothing / single available asset; editor preview = designed placeholder,
never a raw box; presets ship copy so it reads intentional.
### 0.6 Scheme roles via `colorFns`; `color_scheme==""` → today's literals; all inherit color_scheme +
visible from the shared init append.

## 1. `before-after` — paired-image comparison (native input[type=range] reveal)
**Settings:** heading text(80,"See the transformation") · subheading textarea(200) · before_image image ·
after_image image · before_label text(24,"Before") · after_label text(24,"After") · ratio select(4-3|1-1|
16-9|3-4, 4-3) · start range(0-100 step5, 50) · mobile_layout select(slider|stack, slider). No blocks.
**Render:** after = base layer, before = top layer revealed by `clip-path: inset(0 calc(100% - var(--reveal))
0 0)`; a native range input (transparent track, 44px thumb + chevrons, aria-label/aria-valuetext) drives
`--reveal`; both object-cover + focal (zero CLS). No-JS → `--reveal:50%` static side-by-side. Reduced-motion
→ no auto-sweep (never sweeps on load anyway). Label pills on a 45% dark scrim (forced light). One image →
show alone; zero → editor placeholder / live hidden. **Roles:** bg `--bg`, heading/sub `--heading`/`--text`,
handle+thumb `--btn`/`--on-btn`, labels forced-light on scrim, border `--border`.

## 2. `instagram-embed` — one post/reel (heading/caption OUTSIDE the frame)
**Settings:** heading text(80,"From our Instagram") · url embed_url(Embed:"instagram", AllowHosts instagram
hosts) · caption textarea(200) · media_type select(post|reel, post → aspect post 4-5 / reel 9-16) · handle
text(30, optional "@handle"). No blocks. **Render:** heading → aspect-boxed sandboxed iframe (lazy) →
caption (line-clamp-3) → "View on Instagram ↗" real `<a target=_blank rel=noreferrer noopener>` (derived-safe
from the shortcode). Empty/invalid url → editor placeholder / live hidden. **Roles:** bg `--bg`, heading
`--heading`, caption `--text`, link `--accent`, border `--border`.

## 3. `video` — YouTube (youtube-nocookie), FACADE-first (CWV-safe)
**Settings:** heading text(80,"Watch how it works") · url embed_url(Embed:"youtube", AllowHosts YT hosts) ·
caption textarea(200). Accept the friendly URL (watch?v= / youtu.be / shorts / embed) — normalizer derives
the nocookie src. No blocks. **Render:** 16:9 box (zero CLS); poster = `i.ytimg.com/vi/{id}/hqdefault.jpg`
lazy img (onerror → `--btn`→`--accent` gradient); 64px circular play button (`--btn`/`--on-btn`, ≥44px,
aria-label); click swaps poster → sandboxed iframe `…/embed/{id}?autoplay=1&rel=0` (click = gesture). SSR
core + client hook. Optional caption. **Roles:** bg `--bg`, heading `--heading`, caption `--text`, play
`--btn`/`--on-btn`, border `--border`.

## 4. `faq` — accordion (native <details>, zero-JS)
**Settings:** heading text(80,"Frequently asked questions") · subheading textarea(200) · first_open
checkbox(default true) · layout select(list|two-col, list). **Blocks:** item(max 12): question
text(160, req — keepBlock drops empty) · answer textarea(600). **Preset:** COD / delivery-time / returns
Q&As, first_open true. **Render:** each item native `<details><summary>` + `+/−` chevron rotating via
`[open]` CSS (zero JS); first_open → first `<details open>`; summary ≥44px, focus-visible `--accent`,
hairline `--border`; answer `whitespace-pre-line`. two-col → `columns-2 break-inside-avoid`. **Roles:** bg
`--bg`, question+chevron `--heading`, answer `--text`, dividers `--border`, focus `--accent`.

## 5. `image-with-text` — flexible layout primitive
**Settings:** image image(focal) · image_side select(left|right, left) · heading text(80,"Crafted with
care") · body textarea(600) · button_label text(30, empty⇒no button) · button_link url(KindURL, https-only)
· ratio select(4-3|1-1|16-9|3-4, 4-3). No blocks. **Render:** 360 stacks (image top always); 768 2-col
`md:grid-cols-2` w/ order from image_side; 1280 `max-w-6xl` gutter. No image → text column centered
(graceful). **Roles:** bg `--bg`, heading `--heading`, body `--text`, button `--btn`/`--on-btn`, image
border/radius `--border`/theme.

## 6. `multicolumn` — 2-4 value-prop columns
**Settings:** heading text(80,"Why shop with us") · subheading textarea(200) · columns select(2|3|4, 3;
clamps to block count, min 2). **Blocks:** column(max 4): icon select(none|star|truck|shield|heart|leaf|
clock|sparkle|gift|check|phone|pin, star — bundled inline SVGs currentColor, extend the trust-strip BadgeIcon
map) · title text(60) · text textarea(200). **Preset:** truck/Fast delivery, leaf/Made with care,
shield/Shop with confidence. **Render:** 360 1-col stacked centered; 768 `sm:grid-cols-2`; 1280
`lg:grid-cols-{columns}` `max-w-5xl` equal-height. **Roles:** bg `--bg`, icon `--accent`, title `--heading`,
text `--text`, optional hairline `--border`.

## 7. `team` — NEW section (do NOT graft onto legacy `about` — freeze risk)
**Settings:** heading text(80,"Meet the team") · subheading textarea(200) · layout select(grid|row, grid) ·
shape select(circle|rounded, circle). **Blocks:** member(max 12): photo image(focal) · name text(60, req —
keepBlock drops empty) · role text(60) · bio textarea(200, optional). **Preset:** Priya Sharma/Founder,
Aarav Mehta/Colourist, Neha Rao/Skin Therapist (photos empty). **Personalized fallback:** no-photo member →
**initials monogram** (first letters on a `--btn`@12% disc, `--heading` initials) — never a grey box. 360
grid 2-up / row scroll-snap; 768 `sm:grid-cols-3`; 1280 `lg:grid-cols-4`. **Roles:** name `--heading`, role
`--accent`, bio `--text`, monogram `--btn`@alpha + `--heading`, border `--border`.

## 8. `gallery` upgrade — focal + aspect lock (ADDITIVE to the legacy renderer; hero §8 precedent)
Add to the existing `gallery` SectionDef: `aspect` select(square|portrait|landscape|wide, square=today) ·
`columns` select(auto|2|3|4, auto=today's 2/sm:3/lg:4). Add optional `image` blocks (max 24): image
image(focal) · caption text(200). **Freeze-safe:** no aspect/columns/image-blocks set → **today's EXACT
output** (legacy path not entered — golden test in upgrade_test.go must prove byte-identity when empty). When
set: apply ratio + column override; own-image blocks render first then product images, all in one grid, lazy
+ focal.

## 9. Validator (Go) — clamp/trim/drop, never reject: per §0.2/0.3 + per-section enum clamps (ratio/
layout/side/columns/icon/shape/media_type sets); before-after start∈[0,100]; instagram url via
Embed:"instagram", video url via Embed:"youtube"; faq item requires question; team member requires name;
button_link via KindURL (drops unsafe schemes); unknown blocks dropped, over-count truncated.
`ValidateRegistry` (CI) passes every new preset through validatePreset. **Add adversarial unit tests for
safeYouTubeEmbed/safeInstagramEmbed** mirroring the Maps rigor (traversal, unicode, extra segments, wrong
host, non-11-char id, javascript: scheme, open-redirect paths).

## 10. Kept out: instagram /embed/captioned (CLS); YT autoplay-on-scroll/bg video; multi-embed carousels;
Vimeo/TikTok/FB (tight host list — add later per-provider w/ the same reconstruct cage); before-after
auto-sweep; rich-text FAQ answers; internal-anchor CTAs (KindURL https-only); extending legacy about;
masonry gallery.

## 11-12. Backend asks: Setting.Embed + the two normalizers routed from ValidateValue (Maps untouched);
new consts/max-counts; 7 new SectionDefs (append s6SectionDefs) + gallery additive settings/blocks; keepBlock
rules (faq→question, team→name); presets + embed adversarial tests. Frontend: renderers in sections.tsx +
extend renderS4Section/S4_SECTION_TYPES (rename→NEW_SECTION_TYPES) for the 6 new + team; video + before-after
= client hooks w/ SSR cores; extend BadgeIcon map; gallery upgrade edits the LEGACY renderer in
SiteRenderer.tsx — byte-identical when empty (golden test); mirror Setting.Embed in api.ts.

## 13. Compliance: 0-token; freeze respected (new types absent from legacy configs; gallery additive
inherits today when empty); scheme-native; mobile 360/768/1280; ≥44px (48 primary, 44 slider/summary); all
iframes lazy + sandboxed + aspect-boxed (zero CLS); honest empty states; **embed cage = reconstruct-not-
allow-list, hosts youtube-nocookie.com + instagram.com, sandboxes + CSP frame-src/img-src additions above.**
