# WEBSITE_AI_V2_PLAN.md — the AI designs the site for you

**Status:** 🟢 ACTIVE — scoped 2026-07-08 (pm-tech-lead); founder directive 2026-07-08 ("improve our
website ai… remove the custom css. work on the ai properly"). **AI-0 already SHIPPED** (`ec115ae`).
**Owner:** the agent team via the dev-flow board (development slug: `website-ai`).
**Derives from:** the founder's decision (2026-07-08) to (a) **remove custom-CSS code editing (S10)**
and (b) **invest heavily in AI website generation** — "the AI designs the site for you" is the
customization path for non-technical Indian SMB owners, not a code editor. Subordinate to MANIFESTO.md
(SmartSeller-as-doer, AI-in-the-background) + MANIFESTO_ALIGNMENT.md §2.1.
**Sits on top of:** WEBSITE_V4_PLAN.md (S1–S11 shipped: import, config-v2 registry, design system, the
22-type section library, the Shopify-familiar editor, chat-to-edit S8, multi-page, perf gate). This
program does NOT rebuild any of that — it teaches the **generator** to *use* it.

---

## 0. The decision (founder, 2026-07-08)

The customization lever for a salon owner, a home chef, a boutique, a clinic is **not** a CSS box —
they will never open it. The lever is: *"tell SmartSeller about your business, and it designs a real,
complete, on-brand site for you."* So: **remove the S10 custom-CSS code cage entirely**, and pour that
energy into making generation genuinely great. The wow we're buying is the first-run moment: paste a
line about your business (or your old store URL) and watch a *finished* site appear — the right
sections for a salon vs a restaurant, an on-brand colour look, real copy, an India-ready trust +
WhatsApp spine — not a same-as-everyone skeleton the owner then has to furnish by hand.

## 1. Program goal (North-Star framing)

**An Indian SMB owner describes their business in one or two lines and, in one generation, owns a site
that looks designed-for-them — the right sections, an on-brand look, real copy, ready to sell on
WhatsApp — without touching a single setting.** Moves the North Star on Conversion (India-P0 trust +
WhatsApp spine present by default, mobile-first), Revenue (a *complete* site is publish-ready sooner →
first order sooner), Operational Efficiency (zero furnishing by hand), Customer Satisfaction (the "it
gets my business" moment). The lane is the same wedge WEBSITE_V4 opened; this is the payload that makes
the wedge land for a non-technical owner.

## 2. The diagnosis — verified against the code (2026-07-08)

The v4 program built a **rich, safe editing surface** (22 section types, 7-role colour schemes, 10
curated looks, typed blocks, a proven Validate cage) and a **well-built chat-to-edit assistant** — but
the **generator never learned any of it**. Four findings, quantified:

### 2.1 The generator only COPYWRITES — template + colours are the owner's, not the AI's ✅
`internal/website/generate.go`. The owner picks the template + theme from a gallery (0 tokens); they
arrive as `GenerateInput.Template` / `.Theme`. The `metaPrompt` tells the model: *"You write the
website's TEXT CONTENT only — never HTML, CSS, code, layout, colours, or image URLs. A fixed visual
template renders your content."* `Generate()` then **overwrites** the model's structural choices:
`cfg.Template = in.Template`, `cfg.Theme = resolveTheme(in.Theme)`. **Consequence:** two businesses on
the same template + theme are structurally *and* chromatically identical — the AI contributes only
headings and paragraphs into a fixed 7-slot skeleton.

### 2.2 Generation can produce only the LEGACY 7 of 22 registered section types ✅ (highest-value gap)
The `metaPrompt` JSON schema hard-codes exactly seven section shapes and says *"Use ONLY the section
types shown above."* The full registry (`RegistryDefs()`) carries **22** types:

| Wave | Types the generator CAN emit | Types the generator CANNOT emit |
|---|---|---|
| Legacy 7 | `hero` · `services` · `about` · `gallery` · `testimonials` · `contact` · `cta` | — |
| S4 (India-P0) | — | `price-list` · `google-reviews` · `hours-location` · `trust-strip` · `whatsapp-banner` · `booking-cta` · `offer-festival` |
| S6 (proof/personality) | — | `before-after` · `instagram-embed` · `video` · `faq` · `image-with-text` · `multicolumn` · `team` |
| S9 | — | `rich-text` |

So **15 of 22 types — including every India-P0 section** (a restaurant's `price-list` +
`hours-location`, a salon's `booking-cta` + `before-after`, everyone's `trust-strip`) — are
**invisible to generation**. Worse, the new-type sections carry their data in
`Section.Settings map[string]any` + `Section.Blocks`, and the generator emits **only the flat fields**
— even if the prompt named `price-list`, the model has no way to fill its rows. This is the
load-bearing gap.

### 2.3 The design system (schemes + 10 looks) is never AI-driven ✅
`looks.go` ships 10 contrast-verified `curatedLooks`; `scheme.go` the 7-role model. The **chat
assistant** can `apply_look` — but **generation never picks one**. `Generate()` pins
`cfg.Theme = resolveTheme(in.Theme)` from the owner's legacy gallery swatch. The AI's design
intelligence over colour/type/shape — fully built, fully caged — is dormant at the one moment it
matters most.

### 2.4 One-shot, no critique loop; scraped sites are read as TEXT only ✅
The `Generate()` loop is a self-**correct** loop (≤2 attempts) that fires only on unparseable JSON or
a failed `Validate` — no quality critique against any rubric. And `scrape.Result` is
`{URL, Title, Text, Images}` — `buildUserMessage` feeds Title + Text only. **No brand extraction** —
a scraped Shopify store's actual palette is thrown away.

**Net:** the generator is a "fill-the-blanks copy engine" bolted under a 2026 design system it cannot
reach. The fix is not more templates — it is to let the AI **compose** from what already exists, safely.

## 3. The core design — the generation output contract v2 (the whole ballgame)

The key question: **how does the AI pick sections + look + order + copy while staying strictly inside
the validated registry** (never HTML/CSS/colours-as-freetext/invented products), so the entire existing
security cage and 0-token render rule are reused unchanged?

**The answer already exists in the codebase.** The S8 chat assistant solved exactly this problem: it
emits a **closed vocabulary of typed operations**, and the server applies each with its *own* trusted
logic, then runs the *same* `Config.Validate`. Generation v2 = **the same contract, reframed as a
from-scratch composition** instead of an incremental edit. The model outputs a **SITE PLAN**:

```jsonc
{
  "look_id": "warm-handmade",          // ONE of the 10 curated looks (looks.go). Palette is OURS.
  "template": "warm-craft",            // recommended template id (closed set; TemplateExists gates it)
  "business": { "name": "...", "tagline": "...", "about": "...", "phone": "...", "hours": "..." },
  "sections": [                        // ORDERED; each names a registry type + optional preset + copy
    { "type": "hero",       "heading": "...", "subheading": "...", "cta": "Book on WhatsApp" },
    { "type": "price-list", "preset": "price-list-salon", "heading": "Our services",
      "blocks": [                      // TEXT-ONLY block content the server maps into typed blocks
        { "type": "category", "settings": { "title": "Hair" } },
        { "type": "row", "settings": { "name": "Haircut & style", "price": "From ₹499", "category_id": "Hair" } }
      ] },
    { "type": "before-after", "heading": "See the transformation" },
    { "type": "google-reviews" },
    { "type": "trust-strip",  "preset": "trust-strip-default" },
    { "type": "whatsapp-banner" }
  ],
  "seo": { "title": "...", "description": "...", "keywords": ["..."] }
}
```

**How the server turns this into a validated Config (all reused primitives):**
1. **Look → theme.** `look_id` looked up in `curatedLooks`; palette/fonts/shape via `applyLookToTheme`
   — **the model never writes a colour.** Unknown id → the owner's gallery theme. Byte-for-byte the S8
   `apply_look` op.
2. **Template → structural renderer.** Gated by `TemplateExists`; unknown → the owner's pick or the
   business-type default. A closed set, exactly like today.
3. **Each section = preset seed + AI copy overlay.** `presetSection(def, preset)` seeds from the
   **trusted registry preset** (structure/keys/blocks are ours), then the AI's copy overlay via
   `applySectionSettings` and its `blocks[]` overlay via the same `mergeBlockSettings` path — **which
   only accepts registry-declared setting ids and drops everything else.** The AI supplies *words*;
   the *shape* is the preset's.
4. **`Config.Validate`** runs the identical gate a human edit runs: registry closed-set drop,
   `Setting.ValidateValue` per kind, block max-counts, `safeImageURL`, `safeColor`, contrast
   auto-clamp, the 12-section cap, the 256KB cap, product-id filtering to the real catalogue.

**Why this is the right contract:**
- **Zero new security surface.** Every AI-authored value flows through primitives already
  adversarial-tested for S8. No HTML/CSS/JS is ever emittable; block copy renders escaped; colours come
  only from `curatedLooks`; products are ids filtered to the workspace.
- **0-token render preserved.** Generation is the only place tokens are spent — one-time per site.
- **The AI genuinely DESIGNS.** In one call it (a) *selects* sections from all 22 types, (b) *chooses*
  a look, (c) *orders* them, (d) *writes* the copy — including real block content (a salon's actual
  price rows). The difference between "a skeleton with my words" and "a site built for me."

The one genuinely new capability vs S8: **the AI writes block CONTENT for sections it composes** (S8's
`add_section` only drops the generic preset) — and it reuses `mergeBlockSettings` verbatim.

## 4. Strategy calls (locked at scope time)

1. **Business-type RECIPES as a floor the AI tailors (hybrid).** A recipe = the deterministic section
   set + default look for a business type (keyed off the template's `BusinessType`). The AI receives it
   as *"the recommended spine — tailor it: drop what doesn't fit, add what the description/scrape
   reveals, order for conversion, fill every section with real copy."* Pure-LLM drifts and omits the
   India-P0 spine on thin input; pure-recipe is generic. Starter recipes:
   - **Salon / spa:** hero → booking-cta → price-list → before-after → google-reviews → hours-location → trust-strip → whatsapp-banner
   - **Restaurant / food:** hero → price-list (menu) → gallery → offer-festival → hours-location → google-reviews → trust-strip → whatsapp-banner
   - **Boutique / retail:** hero → services → gallery → offer-festival → trust-strip → testimonials/google-reviews → whatsapp-banner → contact
   - **Home chef / tiffin:** hero → about (their story) → services → price-list → faq (COD/delivery) → google-reviews → whatsapp-banner → hours/contact
   - **Clinic / wellness:** hero → services → multicolumn (credentials) → hours-location → faq → google-reviews → trust-strip → contact
   - **Every business floor (deterministic, always):** a hero, a WhatsApp entry point, a trust-strip,
     and contact — extend `ensureCoreSections` from its hero/services/contact floor to the full
     India-P0 floor, so even a thin generation yields a complete site.
2. **A single self-CRITIQUE pass, always-on in v1.** Call 1 composes; call 2 critiques the *validated
   draft* against a business-type rubric and returns an improved plan; if call 2 fails to validate,
   **fall back to call 1's validated output** (never worse than one-shot). Rubric: India-P0 spine
   present? copy specific to THIS business (no filler)? every block filled? ordered hero → value →
   proof → CTA? look on-brand? Hard 2-call ceiling — **no LLM-judge on any hot path** (TOKENS.md).
3. **Brand extraction from a scraped/imported site = FAST-FOLLOW (AI-4), not core.** v1: the AI picks
   the closest curated look to the described/scraped vibe. AI-4 extends `scrape.Result` with
   `Brand{Colors, Fonts, Logo}` and snaps to the nearest look OR synthesizes a scheme inside the
   existing contrast cage — never raw colours to the renderer.
4. **The AI recommends the template AND the look.** Both are closed sets, so no new risk; the owner can
   pre-pick or override in the editor; the AI's pick is the default when the owner has none.
5. **Chat-to-edit v2 = incremental, same cage.** Four prompt/context enrichments (slice AI-3):
   (a) coordinated vibe restyles ("make it feel more premium" → a batch: apply_look + spacing + hero
   layout + copy tone) via an intent→op-bundle library in the prompt; (b) proactive business-type-aware
   `suggest` (nudge the missing India-P0 sections); (c) per-section copy regenerate; (d) business-type
   in the `buildAssistUser` context. All prompt + context — zero new security surface.

## 5. Hard constraints (every slice) — freeze-safety

- **⛔ Meta-review freeze respected.** Everything lives inside the existing `/website/generate` +
  `/website/assist` routes and `internal/website` (leaf pkg). No nav/route/default-theme change.
- **Published storefronts never change under an owner's feet.** Existing configs never pass through
  `Generate` — this program changes *new generation only*. Golden byte-identity (upgrade_test.go) is
  the tripwire.
- **0-token render rule preserved.** LLM emits config JSON; render = pure substitution; every AI value
  passes the same server-side `Config.Validate`.
- **Live bot untouched.** No slice touches `internal/whatsapp`, the processor, or `smartseller-assistant`.
- **Draft-only.** Generation drops into the draft (v4 S2), never straight to a live storefront.

## 6. The slices (each independently shippable; stage-gated per TEAM.md)

Pipeline per slice: pm-tech-lead (scope) → product-designer (spec, where generated *output* changes) →
backend-engineer (contract + compose + recipes in `internal/website`) → frontend-engineer (minimal:
wizard copy + "designing your site…" state) → security-auditor (gate) → qa-blackbox → pm review.

| # | Slice | Size | Ships | Security/QA gate |
|---|---|---|---|---|
| **AI-0** | **Remove the S10 custom-CSS cage** | S | ✅ **SHIPPED `ec115ae` (2026-07-08)** — sanitizer/endpoint/Config fields/editor panel/tdewolff dep removed; embed cage + CSP tripwire + S8 assistant + S11 perf kept; byte-identity goldens green. The S3 design system (10 looks, 7-role schemes, type/spacing/shape tokens — all chat-reachable) covers the non-dev customization need; no low-level knob added. | Done — removal of a trust boundary; builds green; grep-clean. |
| **AI-1** | **Composition engine — "it built a real, complete, on-brand site"** (the flagship; riskiest-first) | L | The site-plan output contract (§3): model emits `look_id` + `template` + ordered `sections[]` (type + preset + copy + text-only blocks) + business/seo. Server compose = `presetSection` seed → `applySectionSettings`/`mergeBlockSettings` overlay → `applyLookToTheme` → `Config.Validate`. Business-type recipes as the tailored floor (§4.1); full India-P0 `ensureCoreSections` floor. Rewrite `metaPrompt` + `buildUserMessage` to teach the full registry vocab compactly (reuse the S8 `sectionVocab`/`describeSetting` describers). AI recommends template + look. | security-auditor confirms the compose path routes EVERY AI value through the same normalize/ValidateValue/apply-look primitives S8 proved (no new sanitizer); prompt-injection: description text can't smuggle a type/colour/product/URL past Validate. QA personas: salon/boutique/home-chef/clinic/restaurant × one-sentence description × scraped-URL. Golden byte-identity. |
| **AI-2** | **Self-critique quality pass** | M | Second bounded LLM call: validated draft + business-type rubric → improved plan → Validate; **fall back to AI-1 output on any failure**. Hard 2-call ceiling. Telemetry: a generation-quality score for tuning. | QA: the fallback is provably never-worse-than-one-shot (adversarial: force call-2 garbage → AI-1 output returned). Token-budget assertion (§7). |
| **AI-3** | **Chat-to-edit v2** (disjoint surface; ∥ AI-2) | M | Coordinated vibe restyles (intent→op-bundle library), proactive business-type-aware `suggest`, per-section copy regenerate, business-type in assist context. Same op vocabulary, same Validate. | Reuse the S8 prompt-injection gate; QA adversarial "make it premium / festive / minimal" batches all land inside the cage. |
| **AI-4** | **Brand extraction from scraped/imported sites** (fast-follow) | M | Extend `scrape.Result` with `Brand{Colors, Fonts, Logo}`; map to the nearest curated look OR synthesize a scheme inside `normalizeSchemes`/`clampContrast`. Feed brand voice into copy. | SSRF re-audit on any new fetch surface (reuse S1's rules); colours provably pass the contrast cage; QA: a captured real-store payload yields an on-brand, contrast-safe look. |

**Sequencing:** AI-0 ✅ → **AI-1 (the flagship, most wow)** → AI-2 ∥ AI-3 (disjoint surfaces) → AI-4.

## 7. Token / cost verdict

- **Today:** ~1.9k tokens/site (content-only, 7 flat sections) — TOKENS.md, live-verified.
- **AI-1** (full library + block copy): estimate **~4–6k tokens/site**.
- **AI-2** (critique + revise): a second similar pass → **~8–12k tokens/site total.**
- **Cost:** at gemini-2.5-flash pricing this is a **fraction of a cent (< ₹0.5) per site, one-time** —
  not per view (render stays 0 tokens), not per chat turn (chat stays 1 call + ≤1 correct).
- **Verdict: ship the critique pass always-on.** The only rules held: the 2-call ceiling and no
  LLM-judge on the reply hot path.

## 8. The custom-CSS removal — confirmed clean (executed as AI-0)

- Freeze-safe: the two fields were the last Config fields, both `omitempty` → removal is provably
  render-identical; all website data was test data. Shipped `ec115ae`.
- Nothing the AI must newly cover: the S3 design system already provides the fine-grained control
  (10 looks, ≤6 schemes × 7 roles, type/spacing/width/radius/border/shadow), all chat-reachable.
  If a power-user need ever emerges, it re-enters only behind the WEBSITE_V4 §6.3 storefront-hardening
  entry criteria (nonce CSP, no `unsafe-inline`) — not in this program.

## 9. Deliberately NOT building (v1)

Raw merchant JS/CSS/HTML (permanent) · an 11th template / marketplace (the AI composes *within* the
existing renderers) · per-view or per-turn token increases · an LLM-judge on the reply hot path ·
image *generation* (products/uploads carry their own images; the AI never emits image URLs) ·
vernacular generation (deferred) · slot-picking booking (Operations pillar) · brand extraction beyond
colours/fonts/logo.

## 10. Team + process notes

- The whole program lives in `internal/website` (leaf pkg) + `internal/scrape` + the two existing
  `/website` API handlers + minimal wizard frontend. **No migration** (config shape unchanged; AI-1–AI-4
  only change *how* the existing fields are populated).
- Board: development `website-ai`; tickets per slice as it becomes active.
- Every slice ends: `go build/vet/test` + `npm run build` green; live bot + a published storefront
  smoke-verified; a fresh generation demoed for ≥3 business-type personas; the golden legacy-render
  snapshots green (the freeze tripwire).
