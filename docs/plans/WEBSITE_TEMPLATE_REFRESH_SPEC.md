# WEBSITE_TEMPLATE_REFRESH_SPEC.md — better templates (and a few new ones)

**Status:** 🟢 DRAFT — scoped 2026-07-09 (product-designer), awaiting founder sign-off on §3 + §6.
**Author:** product-designer (spec + design-QA; read-only — frontend implements).
**For:** frontend-engineer (`templateStyles.ts` descriptors + `SiteRenderer.tsx`/`ProductCard.tsx`
render polish) + backend-engineer (`templates.go` rows + the template↔look↔recipe map in `recipes.go`/
`generate.go`) + qa-blackbox (freeze golden-render regression is the gate).
**Derives from:** the founder's ask (2026-07-09) — *"improve the existing template designs, and add new
ones if you want."* This **re-authorises new templates** for this work (superseding WEBSITE_V4 §3's "never
an 11th template" strategy call, which was about not using template-count as the variety mechanism — the
design system stays the primary variety lever; templates get a quality pass + fill real vibe gaps).
Subordinate to [MANIFESTO.md](../../MANIFESTO.md) + the storefront freeze.

---

## 0. The one principle

**A template is a data-driven *style descriptor* (`templateStyles.ts`) read live at render — so improving
one in place changes every published store on it. The freeze is absolute (it held through all of v4). So
every visual improvement here reaches an owner by ONE of exactly two freeze-safe routes: (1) a NEW
template id (frozen ids stay byte-identical), or (2) a renderer enhancement gated on a NEW optional
descriptor/config flag that legacy leaves unset ⇒ today's exact render.** A passive live store — one whose
owner does nothing — is never touched. Improvements land through **new generation, an owner's explicit
"switch template," or an owner's explicit "refresh my design."** Consent, never a silent repaint.

## 1. Audit — the current 10 templates (`templateStyles.ts` + how they render)

The descriptor vocabulary is thin: 5 hero variants (`centered｜split｜editorial｜compact｜banner`,
`SiteRenderer.tsx` `Hero`) × 3 card variants (`elevated｜flat｜overlay`, `ProductCard.tsx`) × a few flags
(`cols`, `radius`, `heading`, `heroTitle`, `rule`, `uppercaseNav`, `tint`). Colour is orthogonal (it
comes from the look/theme), so once you strip colour, **two templates that share `hero`+`card` read as
twins.** That is the core finding: **structural distinctiveness is bottlenecked by the descriptor
vocabulary**, and personalisation currently rides mostly on the look + the owner's content, not on
structural variety.

**Same-ish clusters (the real problem):**

| Cluster | Templates | Shared spine | What actually differs |
|---|---|---|---|
| Centered | `classic-store`, `warm-craft`, `care-clinic` | `hero=centered` + elevated/flat card | only `tint`/`radius`/`cols`/`rule` — feel like re-skins |
| Split | `modern-grid`, `fresh-market` | `hero=split` + `cols=4` | card overlay vs elevated + tint |
| Editorial | `elegant`, `studio-folio` | `hero=editorial` + `rounded-none` + uppercase | card flat vs overlay + heroTitle |
| Banner | `bold-shop`, `boutique-luxe` | `hero=banner` + overlay card | `radius`/`tint`/weight |

**Per-template critique (concrete weaknesses):**

- **`classic-store`** (the default everyone lands on — highest leverage): `hero=centered` with no image
  is a **flat two-tone gradient wash** (`Hero` final branch, L938) — no structure, no kicker, weak focal
  hierarchy. `heading=text-3xl font-bold` is generic; no section dividers; the `rule` under headings is
  the only accent. It is *safe* but says nothing. **Biggest single win in the whole set.**
- **`warm-craft`**: nearly identical spine to `classic-store` (`centered`+`elevated`), differentiated only
  by `tint=warm`, `rounded-3xl`, `cols=2`. "Warm/handmade" deserves a *display* heading and softer card
  padding, not just a warmer band — right now the warmth is all colour (the look), not structure.
- **`care-clinic`**: again `centered`, `flat` cards, `cols=3`. Trust-first, but visually the same centered
  gradient hero as classic — no "clinic" signal in structure (hours/credentials belong up front, but the
  template can't say that; that's the recipe's job — noted in §5).
- **`elegant`** vs **`studio-folio`**: both `editorial` hero = centred text + tagline eyebrow + a 1px
  hairline (L900). Elegant should feel **salon-premium** (air, fine rules, refined serif); studio-folio
  should feel **gallery-stark** (edge-to-edge imagery, near-zero chrome). Today they're a card-variant
  apart.
- **`modern-grid`** vs **`fresh-market`**: both `split` + `cols=4`. `cols=4` product grids get **cramped
  and text-truncated** on the overlay card (name `truncate`, L162) at ~300px column widths. Fresh-market's
  "dense category grid" intent isn't actually denser than modern-grid.
- **`bold-shop`** vs **`boutique-luxe`**: both `banner`+`overlay`; genuinely the most distinct pair
  (weight + radius + case carry it), but the no-image banner is a **radial-dot gradient** (L889) that
  looks dated next to a real Shopify hero.
- **`minimal`**: `compact` hero + `flat` card + `rounded-3xl` can read **unfinished/empty** — a small
  `text-2xl` heading and lots of white with no rhythm. Needs intentional restraint (type scale + spacing),
  not just less.

**Card weaknesses (`ProductCard.tsx`, every store's most-repeated element):**
- Three variants, all decent, but the type scale is flat (`text-sm` name + `text-sm` price everywhere);
  price/MRP baseline isn't aligned in `elevated` (name is `items-start`, price `shrink-0` — they don't
  share a baseline). `overlay`'s floating white price chip can collide with a busy image corner. No
  consistent hover language across variants (overlay scales the image, elevated lifts the card, flat does
  nothing). Empty-image fallback is a grey box with the name — functional but "template-y."

## 2. The freeze-safe improvement mechanism (how each change reaches owners without touching live stores)

Two allowed routes, applied per change:

**A. Renderer polish behind new OPTIONAL descriptor flags (unset ⇒ today's render).** Extend
`TemplateStyle` with new *optional* fields; the renderer falls back to today's exact output when they're
unset — the same "unset ⇒ derive today" discipline the design-system tokens use (`scheme.ts`
`designSystem`, `SiteRenderer` `ds.*` guards). Proposed additions (all optional):
- `heroKicker?: boolean` — an eyebrow/kicker (tagline or a lead word) above the hero h1.
- `heroTreatment?: "gradient" | "panel" | "framed" | "editorial-split"` — richer no-image hero
  structure (a real content panel / framed rule / asymmetric split), replacing the flat wash. Unset =
  today's gradient.
- `card?: "…" | "bordered" | "editorial"` — extend the card enum: `bordered` = hairline card, no shadow;
  `editorial` = no card chrome, image + caption-style text below with generous gap.
- `typeScale?: "compact" | "standard" | "expressive"` — a coordinated h1/h2/body ramp (replaces the
  ad-hoc per-template `heading`/`heroTitle` strings with a consistent scale).
- `sectionRhythm?: "tight" | "standard" | "roomy"` — vertical spacing rhythm (py class map).
- `divider?: boolean` — hairline dividers between sections (editorial polish).
- `cardHover?: "lift" | "zoom" | "none"` — one consistent hover language per template.

**Crucial freeze rule:** setting any of these on an EXISTING id's descriptor object *would* change that
id's live stores → **not allowed.** So route A is used only for the NEW ids in §3, OR gated additionally
by route B for existing owners who opt in.

**B. Owner-initiated "refresh" (explicit consent).** For an existing owner to get the improved look on
their *same* template, add a per-config opt-in (reuse the v4 pattern: a small optional
`config.template_version`, default absent = legacy descriptor). New generation stamps the current
version; the renderer selects the refreshed descriptor variant only when stamped. A passive live store has
no stamp → legacy descriptor → **byte-identical forever.** The editor surfaces this as an explicit
*"Refresh my design"* action (owner-in-control voice, MANIFESTO §2.1 — *"SmartSeller freshens up your
look"*, never "the AI changed your site"), with a preview + one-click undo (drafts + versions from v4 S2
make this safe).

**Net:** new-generation stores get the good defaults immediately; existing owners upgrade by switching
template or tapping Refresh; nobody is repainted without asking. The golden-render tests
(`upgrade_test.go` + the TS render snapshots) stay green because every legacy descriptor object is
untouched.

## 3. Concrete improvements to the existing templates (applied to new-gen / switched / refreshed)

Delivered via the route-A flags above on refreshed descriptor variants (never mutating the frozen
objects). Highlights per cluster:

- **`classic-store` (do first):** `heroTreatment=panel` (a real content panel with a kicker, a tighter
  `typeScale=standard`, and a bordered card), `divider=true`, `cardHover=lift`. Turns the flat wash into
  a structured, Dawn-class opener. This is the fallback template — it sets the quality bar everyone sees.
- **Break the Centered cluster:** `warm-craft` → `typeScale=expressive` + a display heading pairing (via
  its look) + `card=elevated` with roomier padding + `sectionRhythm=roomy` (lean into cosy). `care-clinic`
  → `card=bordered` + `heroKicker` naming the credential/assurance + `divider=true` (calm, precise).
- **Break the Editorial cluster:** `elegant` → `heroTreatment=editorial` refined (more air, hairline
  rules, `sectionRhythm=roomy`, `card=editorial` caption-under). `studio-folio` → full-bleed imagery,
  `card=overlay` edge-to-edge, near-zero chrome, `typeScale=expressive`.
- **Break the Split cluster:** `modern-grid` keeps `cols=4` but tightens the overlay card (2-line name
  clamp instead of truncate, aligned price). `fresh-market` genuinely densifies (a compact `bordered`
  card + `sectionRhythm=tight`) so "scan lots of items fast" is real.
- **Banner pair:** replace the no-image radial-dot hero with a `heroTreatment=gradient` refresh (a
  modern mesh/duotone from the scheme, still 0-token, still no raw colour — derived from scheme roles);
  `bold-shop` `cardHover=zoom`, `boutique-luxe` `card=editorial`.
- **`minimal`:** intentional restraint — `typeScale=standard` (bump the tiny heading), `sectionRhythm=
  roomy`, `divider=true`, `cardHover=none`. Restraint by rhythm, not by emptiness.
- **Card pass (all variants, via new-gen/refresh only — gated so live stores unchanged):** align price/MRP
  to a shared baseline in `elevated`; 2-line name clamp instead of `truncate`; one hover language per
  template (`cardHover`); move the `overlay` price chip to a full-width gradient-scrim strip so it never
  collides with the image; a nicer empty-image fallback (monogram/gradient like the team-member monogram,
  `sections.tsx` L1297 — never a bare grey box).

## 4. New templates (2–3, filling real vibe gaps)

Each = a `templates.go` row (id/name/BusinessType/BestFor/Description/Sections) + a `templateStyles.ts`
descriptor (using the route-A flags) + a curated look pairing. All 0-token, all inside the one renderer.

1. **`bold-modern`** — *the DTC / brand template the set lacks.* `modern-grid` is a retail grid, not a
   bold brand. High-contrast, big expressive type, generous whitespace, sharp corners (Framer / boAt /
   Gymshark-class). Descriptor: `heroTreatment=editorial-split` (big left-aligned lede + product/image
   right), `card=bordered`, `cols=3`, `typeScale=expressive`, `uppercaseNav`, `divider=true`, `radius=
   rounded-lg`. Look: **clean-retail** (or a new bold-ink look). Business types: electronics, gadgets,
   fitness, apparel/streetwear brands, D2C.
2. **`editorial-lux`** — *lifestyle/wellness editorial beyond salon "elegant".* Asymmetric image↔text
   rhythm, big serif display, wide margins, magazine feel. Descriptor: `hero=editorial` +
   `heroTreatment=framed`, `card=editorial`, `cols=2`, `typeScale=expressive`, `sectionRhythm=roomy`,
   `rounded-none`. Look: **premium-editorial** or **jewellery-luxe**. Business types: skincare, wellness,
   premium home/décor, ateliers, slow-fashion.
3. **`playful-pop`** — *fun, rounded, colourful — the set has no joyful vibe.* Big rounded shapes, chunky
   display font, elevated `rounded-3xl` cards, warm energy. Descriptor: `hero=centered` +
   `heroTreatment=panel`, `card=elevated`, `radius=rounded-3xl`, `typeScale=expressive`, `tint=warm`,
   `cardHover=zoom`. Look: **festive-vibrant** or **warm-handmade**. Business types: bakeries/dessert,
   kids & toys, party/gifting, cafés, home bakers.

(A fourth — a bare "service-local" for tutors/repair/cleaning — is covered well enough by an improved
`minimal` + `care-clinic`; not proposed.)

## 5. Templates ↔ looks ↔ business-recipe map (so generation picks a coherent trio)

Today the AI picks template + look *independently* (`generate.go` `planVocabulary` lists both), the recipe
is keyed off `template.BusinessType` (`recipeFor`, `recipes.go`), and the frontend `recommendTemplateId`
keyword-maps separately — three loosely-joined signals that can produce incoherent pairings (e.g.
`boutique-luxe` template + `fresh-grocery` look). Fix: a single **default (template, look) recipe per
business vibe**, so the AI's independent picks have a coherent default and never clash. Add it as a
`defaultLookFor(businessType)` (or a `{template, look}` pair table) the compose path consults when the AI
leaves the look empty, and echo the pairing in the prompt so the AI's own pick trends coherent.

| Business vibe | Template (default) | Look (default) | Recipe (`recipes.go`) |
|---|---|---|---|
| Salon / spa | `elegant` | `warm-handmade` | `salonRecipe` |
| Clinic / wellness | `care-clinic` | `clinical-trust` | `clinicRecipe` |
| Restaurant / café | `bold-shop` | `bold-food` | `restaurantRecipe` |
| Home chef / tiffin | `warm-craft` | `warm-handmade` | `homeChefRecipe` |
| Boutique / retail | `modern-grid` | `clean-retail` | `retailRecipe` |
| Jewellery / premium | `boutique-luxe` | `jewellery-luxe` | `retailRecipe` |
| Grocery / kirana | `fresh-market` | `fresh-grocery` | `retailRecipe` |
| DTC / brand *(new)* | `bold-modern` | `clean-retail` | `retailRecipe` |
| Lifestyle / wellness brand *(new)* | `editorial-lux` | `premium-editorial` | `genericRecipe` |
| Bakery / kids / gifting *(new)* | `playful-pop` | `festive-vibrant` | `retailRecipe` |
| Portfolio / studio | `studio-folio` | `minimal-mono` | `genericRecipe` |
| Personal / general | `classic-store` | `clean-retail` | `genericRecipe` |

This is data (a lookup table + prompt lines), 0-token, no new sink. The 3 new templates need
`BusinessType` keys wired into `recipeFor` (map DTC→retail, lifestyle→generic, playful→retail) so a new
template still gets a full India-P0 recipe spine.

## 6. Sequence (highest-impact first)

1. **Slice 1 — the flag vocabulary + `classic-store` refresh + card pass (highest leverage).** Add the
   route-A optional `TemplateStyle` flags + the route-B `template_version` opt-in; ship the refreshed
   `classic-store` (the default everyone lands on) + the gated card polish. Proves the freeze-safe
   mechanism end-to-end with golden-render regression as the gate. Founder sees the quality jump on the
   most-used template immediately.
2. **Slice 2 — de-twin the existing clusters** (§3): apply the flags to refreshed variants of the other
   9, breaking the Centered / Split / Editorial / Banner look-alikes.
3. **Slice 3 — the 3 new templates** (§4): `bold-modern`, `editorial-lux`, `playful-pop`.
4. **Slice 4 — the template↔look↔recipe map** (§5): wire `defaultLookFor` + prompt coherence so
   generation picks a coherent trio and the new templates get full recipes.

S5's undo/redo + S2 drafts/versions make the owner-initiated "Refresh my design" safe to ship in slice 1.

## 7. Freeze-safety · 0-token · security compliance

- **⛔ Freeze-safe:** the 10 existing descriptor objects are **frozen and untouched**; every improvement
  ships as a NEW id or behind an unset-default flag + explicit owner opt-in (§2). Passive live stores +
  the Meta-reviewer walkthrough are byte-identical (golden `upgrade_test.go` + TS render snapshots are the
  tripwire and the QA gate). No nav/route/default-theme change; the *default* template stays
  `classic-store`'s frozen id until an owner acts.
- **0-token render:** templates are pure data → variant classes; the new flags + new descriptors + the
  look/recipe map are all static data. No LLM at render, ever.
- **Security:** templates carry no user input and no sink; new-gen colour still comes only from the
  scheme cage (no raw colour from a "gradient" treatment — it's derived from scheme roles). No new
  attack surface.

## 8. Deliberately kept out (with why)

- **Mutating any existing descriptor object in place** — the one thing that would break the freeze;
  forbidden (§0/§2).
- **A template marketplace / unbounded template count** — WEBSITE_V4 §3 still holds as *strategy*: the
  design system (looks × schemes × section variants × the owner's content) is the primary variety lever;
  this work is a quality pass + 3 gap-fillers, not a pivot to template-count.
- **Per-template bespoke React trees** — every template stays one data-driven descriptor over the shared
  renderer (R3, `templateStyles.ts` header); no copied component trees.
- **New fonts/looks beyond the curated set** — pairings reuse the 10 `curatedLooks`; a genuinely new look
  is a separate design-system change (`looks.go` + contrast test), not smuggled in here.
- **Auto-migrating live stores to the new look** — only via explicit switch/refresh/new-gen (consent).

---

### Hand-back
- **Spec:** the audit of the 10 templates + concrete weaknesses (§1), the two freeze-safe improvement
  routes (§2), concrete per-template + card improvements (§3), 3 new templates with descriptors + look
  pairings (§4), the template↔look↔recipe coherence map (§5).
- **Tokens/variants to extend:** new *optional* `TemplateStyle` flags in `templateStyles.ts` +
  `SiteRenderer.tsx`/`ProductCard.tsx` render branches (unset ⇒ today); refreshed descriptor variants +
  the route-B `template_version` gate; 3 rows in `templates.go`; a `defaultLookFor` map + prompt lines in
  `recipes.go`/`generate.go`. No new setting kind; the only data-model touch is the optional
  `template_version` (additive, default-absent, upgrade-on-read like v4 S2).
- **First slice:** the flag vocabulary + `classic-store` refresh + the gated card pass (§6.1) — highest
  leverage, proves the freeze-safe mechanism with golden-render regression as the gate.
- **Kept out:** §8 — no in-place descriptor mutation, no marketplace, no per-template trees, no silent
  repaint of live stores.
