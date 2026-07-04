# WEBSITE_V4_S4_SECTIONS_SPEC.md — India P0 section library (wave 1)

**Status:** ✅ APPROVED (2026-07-05). **Author:** product-designer. **For:** backend-engineer (registry
entries + Go validator) + frontend-engineer (TS renderers). **Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md)
§5; role system + controls in [WEBSITE_V4_EDITOR_SPEC.md](WEBSITE_V4_EDITOR_SPEC.md).

All 0-token (data → components, no LLM at render), mobile-first (67–76% mobile), tap targets ≥44px
(48px primary, 56px FAB), freeze-safe (all inside `/website/editor` + storefront renderer; **new fields
default off → published stores + Meta-reviewer walkthrough byte-identical until opt-in**). Grounded on
live Indian storefronts: Suta (trust bands), Gynoveda (Google-review summary + Book CTA), Looks Salon
(category service menu), Okhai (offer band).

---

## 0. Shared contracts

### 0.1 Section storage (backend structural ask — additive)
Add two fields to `Section` (config.go); legacy 7 types keep flat fields → byte-identical:
```go
type Section struct {
    // …existing flat fields unchanged…
    Settings map[string]any `json:"settings,omitempty"` // new-type section settings
    Blocks   []Block        `json:"blocks,omitempty"`    // repeating rows
}
type Block struct { Type string `json:"type"`; Settings map[string]any `json:"settings"` }
```
Mirrors the registry Preset/PresetBlock shape → a preset drops straight into a live section. New types
validate via `Setting.ValidateValue` + block max-count checks; legacy types keep `normalizeSection`.
**No migration** (inside `website_config`/`draft_config` JSONB).

### 0.2 Two additive setting kinds (never repurpose an existing kind)
1. **`KindDate`** — offer end dates. Native date picker; stored ISO `yyyy-mm-dd`; validator accepts `""`
   or a parseable date else `""`. (Countdown integrity needs a real date.)
2. **`KindEmbedURL` + `Setting.AllowHosts []string`** — the `hours-location` Maps iframe (+ S6 embeds).
   Validates `https://` **and** host ∈ AllowHosts else `""`. **S4 allow-list = `google.com`,
   `www.google.com`, `maps.google.com` (path starts `/maps`).** Security-sensitive `<iframe src>` sink
   — **security-auditor owns the final cage.** WhatsApp/directions links stay `KindURL` (outbound `<a>`).

### 0.3 Scheme-role wiring (EDITOR_SPEC §B1/B2)
Every element maps to a role: `--bg background · --heading · --text · --btn button · --on-btn button
label · --accent · --border`. Renderer sets inline CSS vars per `<section>` from its resolved scheme;
`color_scheme==""` → today's literals (byte-identical). All 7 sections expose `color_scheme`
(KindColorScheme) + `visible` (checkbox) — omitted per-list for brevity.

### 0.4 New length caps (config.go const block)
`maxRowName=60 maxRowDesc=120 maxPrice=24 maxTerms=200 maxPrefill=300 maxBadgeLabel=30 maxHoursText=40
maxServiceName=40 maxOfferTitle=60 maxCode=24`. Block max-counts: price-list categories 8 · rows/cat 12
(96 total) · hours 7 · badges 6 · booking services 12 · offer cards 4 · google-reviews count 3–12.
Clamp/trim, never reject (match `Commerce.normalise`).

### 0.5 States
Sections are SSR/static (Google-reviews data embedded server-side via the `googleReviews` prop → no
render-time loading state on the storefront). A customer-facing page never shows an empty grey box —
empty either renders nothing (live) or a guide placeholder (editor preview only). Each spec defines
empty/expired.

---

## 1. `price-list` — service menu / price rows
**Settings:** `heading` text(80, "Our services & prices") · `subheading` textarea(200) · `layout`
select(list|two-col, list) · `currency` text(4, "₹").
**Blocks:** `category` (≤8): `title` text(60). `row` (≤12/cat, ≤96 total): `name` text(60, req) · `desc`
text(120) · `price` text(24 — "₹1,499"/"From ₹499"/"₹499–₹999") · `from` checkbox. **Recommend flat rows
with optional `category_id`** (Shopify flat block model); frontend groups at render.
**Preset "Salon menu":** Hair (Haircut&style/Wash,cut,blow-dry/From ₹499; Hair spa/₹1,299; Global
colour/From ₹2,499), Skin (Clean-up/Express glow 30 min/₹799; Gold facial/60 min/₹1,899), Nails (Classic
manicure/₹599; Gel extensions/From ₹1,499).
**Layout:** 360 single-col, name left/price right baseline-aligned, desc below in `--text` 13px, hairline
`--border` per row, category title 15px `--heading` uppercase + `--accent` rule; 768 two-col splits
categories; 1280 `max-w-3xl`(list)/`max-w-5xl`(two-col). Rows ≥44px.
**Roles:** bg `--bg` · heading+category+name+price `--heading` (price is legible ink, NOT `--btn`) · desc
+"from" `--text` · category rule `--accent` · row hairlines `--border`.

## 2. `google-reviews` — live Google reputation (Reviews pillar)
Data already reaches the renderer as `googleReviews: ReputationResponse[]` (approved, when Reviews config
`show_on_website`). **No blocks** — live data, never authored. `ReputationResponse` has NO reviewer name
→ **render stars + quote + relative date only, never fabricate names.**
**Settings:** `heading` text(80, "Loved by our customers") · `layout` select(grid|carousel, grid) ·
`count` range(3–12 step3, 6) · `show_summary` checkbox(true).
**Summary (honest):** big `avg ★` + "Based on N reviews" computed from the reviews actually available
(or an optional `reviewsSummary?:{avg,count}` prop from backend); **never a Google total that doesn't
match visible reviews.**
**Layout:** 360 summary centered + 1-wide stack (grid) or 85vw scroll-snap carousel (dots, no arrows);
768 `sm:grid-cols-2`; 1280 `lg:grid-cols-3` `max-w-5xl`. Card: Stars 16px · quote 14px `--text`
line-clamp-5 · date. Card `--bg`+`--border`, theme radius/shadow.
**States:** live 0 reviews → render nothing; editor 0 → dashed placeholder "Your approved Google reviews
will show here… collect with your Reviews QR, then approve" + muted star skeleton; fewer than count →
show what exists.
**Dedup:** when a `google-reviews` section is present, **suppress the legacy auto-appended reviews band**
(else duplicated); absent → keep the auto-band (legacy unchanged).
**Roles:** bg `--bg` · heading+summary+stars `--heading` (stars may keep fixed gold `#f5b301` — note it)
· quote+date `--text` · card border `--border` · dots-active/chevrons `--btn`/`--on-btn`.

## 3. `hours-location` — hours + address + map
**Settings:** `heading` text(80, "Visit us") · `address` textarea(200, falls back to `Business.Address`)
· `show_map` checkbox(true) · `map_embed` **embed_url**(google-maps allow-list, optional) · `show_open_now`
checkbox(true).
**Blocks:** `hours` (≤7, one/day): `day` select(mon…sun, unique) · `hours` text(40 — "10 AM–2 PM, 4–8 PM")
· `closed` checkbox.
**Derived directions link** (safe outbound `<a>`): `https://www.google.com/maps/search/?api=1&query={enc(address)}`.
**"Open now"** computed client-side from hours vs local time; **omit the pill if a day can't be parsed**
(a wrong "Open" is a trust hit).
**Preset "Visit us":** Mon–Sat "10:00 AM – 8:00 PM", Sun closed, address "123 MG Road, Bengaluru 560001",
map_embed "" (owner pastes).
**Layout:** 360 stacked (heading → open-now pill → hours mini-table [today bolded + `--accent` marker] →
address → full-width Directions button ≥48px → lazy map iframe 16:9 `border --border` `title` set); 768
two-col (left hours/address/directions, right map min 280px); 1280 `max-w-5xl`.
**Security:** `map_embed` is the ONLY iframe in S4 — `KindEmbedURL` allow-list; `loading="lazy"`,
`referrerpolicy="no-referrer-when-downgrade"`, aspect-boxed (zero CLS).
**States:** no map → hide iframe keep address+directions; no hours → fall back to `Business.Hours` string
else hide; empty all → section hidden.
**Roles:** bg `--bg` · heading+day labels `--heading` · times+address `--text` · today-marker `--accent`
· directions+open-pill `--btn`/`--on-btn` (closed = fixed muted red) · borders/map-frame `--border`.

## 4. `trust-strip` — UPI/COD/secure badges + terms (CONTENT ONLY)
Reads existing config/flags; builds no payment feature.
**Settings:** `heading` text(80, "") · `terms` textarea(200, "Cash on Delivery available · UPI & cards
accepted · 7-day easy returns") · `align` select(center|spread, center).
**Blocks:** `badge` (≤6): `kind` select(upi|cod|razorpay_secure|easy_returns|free_delivery|secure_checkout|custom)
· `label` text(30, custom only). Each known kind ships a **bundled inline icon** (no external fetch).
**`razorpay_secure` auto-dropped when the store isn't Razorpay-connected** (backend passes
`razorpaySecure:bool`) — never claim a security we don't have.
**Preset:** align center, terms as default, badges [cod, upi, secure_checkout].
**Layout:** 360 badges wrap-center (icon 20px + label 12px, ≥44px rhythm), terms below centered 12px
`--text` line-clamp-2, `py-4`, `--border` hairlines top+bottom, **no horizontal scroll (wrap)**; 768
single row justify-center/between; 1280 `max-w-5xl`.
**States:** 0 badges → terms alone; 0 badges + empty terms → hidden.
**Roles:** bg `--bg` · labels+terms `--text` · badge icons `--accent` (UPI may keep its brand colour) ·
hairlines `--border`.

## 5. `whatsapp-banner` (section) + floating WhatsApp button (theme)
Number/prefill from `Business.WhatsApp` (fallback `Phone`) via existing `waLink()`.
**5a section settings:** `heading` text(80, "Message us on WhatsApp") · `subtext` textarea(160) ·
`button_label` text(30, "Chat on WhatsApp") · `prefill` textarea(300, "Hi! I have a question.") ·
`number` text(optional override) · `style` select(band|boxed, band).
**Layout:** 360 band full-width `py-10` centered (glyph + heading `--heading` 22px → subtext `--text` →
full-width button ≥48px `--btn`/`--on-btn` glyph-left); boxed = card on `--bg` with `--border`; 768/1280
`max-w-3xl`.
**States:** no number → editor warning "Add your WhatsApp number in Business settings"; live no number →
**hide section** (a dead button is worse than none).
**5b floating button — GLOBAL THEME (add to Theme; all default off → freeze-safe):** `WhatsAppFloat bool`
(default false) · `WhatsAppFloatText string` · `WhatsAppFloatLabel string`(≤30) · `WhatsAppFloatColor
string`(whatsapp|button). Render: fixed bottom-right, `bottom:max(16px,safe-area)`+`right:16px`, circular
FAB ≥56px, WhatsApp glyph white on `#25D366` default (brand recognition = trust) or `--btn`/`--on-btn`,
medium shadow, idle pulse (respect `prefers-reduced-motion`), ≥768 optional pill w/ label on hover,
z-index above content but **below** open cart/product modal, `aria-label`, real `<a href=waLink()>`.
Doesn't render if no number even when enabled. **Coexist with the S11 sticky buy bar (sit above it).**
Stored default OFF; recommend generation turns it ON for **new** sites only (PM flag).

## 6. `booking-cta` — "Book on WhatsApp" (NO slot calendar — founder decision)
**Settings:** `heading` text(80, "Book your appointment") · `subtext` textarea(160) · `button_label`
text(30, "Book on WhatsApp") · `prefill` textarea(300) · `number` text(optional).
**Blocks:** `service` (≤12): `name` text(40). ≥1 → chip picker; selecting composes `"{prefill} for
{service}."`. 0 → single Book button.
**Preset:** services [Haircut, Facial, Hair Spa, Bridal makeup].
**Layout:** 360 centered (heading → subtext → wrapping service chips ≥44px [`--border`/`--text` default,
`--btn`/`--on-btn` selected] → full-width Book button ≥48px); 768/1280 `max-w-2xl`.
**States:** no number → hide button live/warn editor; no services → single Book button; selected chip
contrast ≥3:1.
**Roles:** bg `--bg` · heading `--heading` · subtext `--text` · unselected chip `--border`/`--text`,
selected `--btn`/`--on-btn` · Book `--btn`/`--on-btn` · "opens WhatsApp" hint `--accent`.

## 7. `offer-festival` — festival cards + honest countdown (CCPA-safe)
**Settings:** `heading` text(80, "Festive offers") · `subheading` textarea(200) · `show_countdown`
checkbox(true) · `expired` select(hide|show_ended, hide).
**Blocks:** `offer` (≤4): `title` text(60) · `description` text(120) · `code` text(24, optional) ·
`end_date` **date**(optional) · `cta_label` text(30, optional) · `image` image(optional, focal).
CTA target derived-safe → WhatsApp link (no free-text href).
**Countdown rule (integrity):** renders ONLY if `show_countdown` AND `end_date` parses AND is future
(end-of-day store-local); ticks to that instant, **no loop/reset**; on expiry `hide` → remove card,
`show_ended` → muted "Offer ended", no timer, CTA removed; empty `end_date` → no countdown, card shows
(standing offer). **Preset ships empty `end_date`** (never a stale hardcoded date) + editor help "Set an
end date to show a live countdown."
**Preset "Festive special":** offer {Festive Special / Flat 15% off everything / FESTIVE15 / end_date "" /
Claim on WhatsApp}.
**Layout:** 360 1-wide cards (optional image 16:9 focal lazy → title `--heading` 20px → description
`--text` → code dashed pill tap-to-copy ≥44px `--accent` → countdown 4 boxes DD·HH·MM·SS [`--heading` on
`--btn`@low-alpha chips, labels `--text`] → CTA ≥48px `--btn`/`--on-btn`); 768 `sm:grid-cols-2`; 1280
`lg:grid-cols-2` `max-w-5xl`.
**States:** all expired + hide → nothing live (editor shows greyed "ended"); copy-code "Copied ✓";
reduced-motion = no anim.
**Roles:** bg `--bg` (Festive Vibrant palette) · heading+title+digits `--heading` · description+labels
`--text` · code pill+"ends in" `--accent` (dashed `--accent`) · CTA `--btn`/`--on-btn` · card border
`--border`; bold header band `linear-gradient(135deg,var(--btn),var(--accent))` + `--on-btn`.

## 8. Hero: layout variant + focal point (extend `hero`; additive, empty=inherit → byte-identical)
New settings: `layout` select(auto|centered|split|banner|editorial|compact, auto) · `overlay`
range(0–70 step10 %, 45 for image heroes) · `content_align` select(auto|left|center, auto). `image`
upgrades to `{url,focal_x,focal_y}` ImageValue → `object-position:{fx*100}% {fy*100}%`. Hero overlay text
stays **forced light `#fff`** over the scrim (contrast guaranteed regardless of scheme).

## 9. `services` → "Featured products" (LABEL ONLY)
Registry sets `Label:"Featured products"` for type `services` (id unchanged, no migration, anchor stays).
Frontend UI copy only (add-drawer, panel header); storefront render unchanged.

## 10. Validator limits (Go) — clamp/trim/drop, NEVER reject whole config
Per §0.4 caps + per-section: price-list `layout∈{list,two-col}`, drop empty-name rows · google-reviews
`layout∈{grid,carousel}`, `count∈[3,12]step3`, summary from real data · hours-location `day∈{mon..sun}`
unique, `map_embed`=embed_url allow-list · trust-strip `kind∈{…}`, drop razorpay_secure if not connected
· whatsapp-banner/booking-cta number digits-only ≥8 else business fallback · offer-festival `end_date`=
KindDate, `expired∈{hide,show_ended}`, image=ImageValue · hero `layout∈{auto,centered,split,banner,
editorial,compact}`, `overlay∈[0,70]step10`, focal∈[0,1] · theme float `WhatsAppFloatColor∈{whatsapp,
button}`, default off. Unknown block types dropped; over-count truncated. `ValidateRegistry` (CI) enforces
every new preset passes `validatePreset`.

## 11. Kept OUT of wave 1
Slot-picking calendar (Operations pillar) · standalone countdown (dark-pattern; only inside offer-festival
w/ real date) · review author names/photos (QR captures no identity — dishonest to invent) · payment
logic in trust-strip (content only) · multi-select kind (use blocks) · "open now" as a hard promise
(best-effort, omit if unparseable) · Instagram/YouTube iframes (S6; only Maps allow-listed now) · richtext
WYSIWYG (flat strings).

## 12. Backend asks recap
(1) `Section.Settings map[string]any` + `Section.Blocks []Block`; (2) `KindDate`; (3) `KindEmbedURL` +
`Setting.AllowHosts []string` (S4 allow-list = google maps; security signs the sink); (4) new length
consts §0.4; (5) theme float-button fields §5b; (6) optional `reviewsSummary`/`razorpaySecure` renderer
flags. **Compliance:** 0-token render, freeze respected (new fields default off), scheme-native, mobile
360/768/1280, ≥44px targets, iframe lazy+aspect-boxed, honest empty/expired states.
