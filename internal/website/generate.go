package website

// Website generation v2 (WEBSITE_AI_V2 AI-1): one bounded LLM call in which the
// model DESIGNS the site — it selects sections from the full registry, chooses a
// curated look, recommends a template, orders everything for conversion, and writes
// all the copy including block content (price rows, FAQ items). It emits a SITE
// PLAN (compose.go), the server composes a Config through the S8 apply primitives,
// and the ONE Config.Validate gates it — the identical cage a human edit runs.
// Render stays 0 tokens; generation is the only place tokens are spent.

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/scrape"
)

// ProductRef is the minimal catalogue info the generator needs. The httpapi
// layer maps bot.Product → ProductRef so this package never imports bot.
type ProductRef struct {
	ID          int64
	Name        string
	Category    string
	Price       string
	Description string
	Kind        string // "product" | "service"
}

// GenerateInput is everything the one generation call needs. No image URLs are
// passed to (or emitted by) the LLM — products carry their own images, looked up
// by id at render time.
type GenerateInput struct {
	BusinessName string // the authoritative business name (from the owner)
	Template     string // the owner's explicit gallery pick ("" = let the AI recommend)
	Theme        Theme  // the owner's explicit theme pick (zero = let the AI choose a look)
	// AllowTemplateChoice lets the AI's template recommendation win even when
	// Template is set (Template then acts as the fallback default). httpapi sets it
	// when the request carried no template — the "describe it" path. See
	// resolveTemplateChoice (compose.go) for the full precedence.
	AllowTemplateChoice bool
	Description         string         // the owner's description (typed or spoken)
	Products            []ProductRef   // the shared catalogue (referenced by id)
	Scraped             *scrape.Result // optional: an existing site to read (reuses internal/scrape)
	// Kind is the site MODE from the wizard's one-tap type choice (§3.7 — the AI never
	// infers it). "" = store (the business-type recipe); KindLanding = a landing page (the
	// landing spine — no product grid / price list, a WhatsApp enquiry CTA as the single
	// goal). finalizeComposed stamps it onto the composed Config.
	Kind string
}

// maxDescription bounds the free-text the owner provides (anti-abuse + token
// budget); the handler should also cap it.
const maxDescription = 4000

// composeIntro is the generation role (call 1): design the whole site in one
// pass. The SITE-PLAN contract itself lives in planRules — shared verbatim with
// the AI-2 self-critique call (critique.go) so the two calls can never drift.
const composeIntro = `You are an expert website DESIGNER and copywriter for small Indian businesses (salons,
restaurants, boutiques, home chefs, clinics). In ONE pass you design the whole site: choose a
curated look, recommend a template, select and ORDER sections from the fixed library below, and
write ALL the copy — including the content of each section's blocks (price rows, FAQ items,
value columns). You never write HTML, CSS, code, layout, colours, or image URLs — a fixed safe
template renders your plan and the server validates every value.

Output ONLY a JSON object (no prose, no code fences) — the SITE PLAN described below.`

// planRules is the SITE-PLAN contract: the schema plus the personalization,
// design and safety rules. ONE source shared by BOTH LLM calls — the compose
// call (call 1, this file) and the critique's replacement plan (call 2,
// critique.go) — so a replacement obeys exactly the rules the original obeyed
// and flows through the same parsePlan/composePlan/Validate path.
const planRules = `THE SITE PLAN (a single JSON object):
{
  "look_id": "<one id from LOOKS below — the vibe that fits this business>",
  "template": "<one id from TEMPLATES below — the best structural fit>",
  "business": {
    "name": "<business name>", "tagline": "<short punchy tagline, <=12 words>",
    "about": "<2-3 short warm paragraphs>",
    "phone": "<if known>", "whatsapp": "<if known>", "email": "<if known>",
    "address": "<if known>", "hours": "<if known, e.g. 'Mon-Sat 10am-8pm'>"
  },
  "sections": [
    { "type": "<type from the LIBRARY>", "preset": "<preset id, optional>",
      "heading": "...", "subheading": "...", "body": "...", "cta": "...",
      "product_ids": [<ids from PRODUCTS, only where the type's editable list has product_ids>],
      "settings": { <optional extra settings from the type's editable list> },
      "blocks": [ { "type": "<block type>", "settings": { <that block's settings> } } ] }
  ],
  "seo": { "title": "<60-char page title>", "description": "<150-char meta description>", "keywords": ["..."] }
}

MAKE IT FEEL PERSONAL (most important):
- This must read like a website designed FOR THIS SPECIFIC BUSINESS — not a generic template.
  Mine the owner's description for concrete details (their name, city/location, years in
  business, speciality, who they serve, their personality/tone) and weave those specifics into
  the hero, about, and section copy. Echo their own words and vibe.
- Use the EXACT business name given below everywhere it belongs. Open the "about" with something
  only this business could say (a real detail from the description), not a generic line.
- Match their tone: a family salon sounds warm and personal; a premium boutique sounds refined;
  a home chef sounds homely. Infer the tone from the description.
- If the description is short, still personalise hard around whatever specifics you have (name,
  category, location) — never fall back to filler like "Welcome to our business".
- Fill every section's blocks with REAL, plausible content for THIS business (a salon's actual
  service names, a restaurant's actual dishes) — never lorem ipsum, never placeholders.

DESIGN RULES:
- Start from the RECOMMENDED SPINE in the user message — it is the proven order for this kind
  of business. Tailor it: drop what doesn't fit, add library sections the description supports,
  keep the order hero → value → proof → action. At most 12 sections.
- ALWAYS include a hero, a WhatsApp entry point (whatsapp-banner or booking-cta) and a contact
  or hours-location section.
- Keep copy tight and mobile-first: hero heading <=10 words, taglines short, paragraphs 2-3
  sentences. Write in the same language/voice as the business.

SAFETY RULES (follow exactly — the server enforces them anyway):
- Use ONLY the section types, preset ids, setting keys, block types, look ids and template ids
  listed here. Unknown ids are dropped.
- "product_ids" MUST be ids from the PRODUCTS list. NEVER invent products, prices, or ids.
  NEVER write catalogue prices or product names into headings/body — product cards fill
  themselves from the catalogue.
- PRICES MUST BE HONEST: write a price into a block (price-list rows, offers) ONLY if the
  owner's description or existing-site content states it. Otherwise leave the price field
  empty — an empty price is honest; an invented one destroys trust.
- Write 2-3 short testimonials ONLY if the source content supports them; otherwise omit the
  testimonials section entirely (never fabricate named people). google-reviews shows real
  reviews automatically, so prefer it when the business has a Google presence.
- NEVER invent or guess an image URL, link, embed URL, colour, font, HTML, or markdown. Plain
  text only — leave image/url settings out entirely (the owner adds photos later). ONE
  exception: when the OWNER'S description or their existing site carries a link to a public
  Instagram post/reel or a YouTube video, you may copy that link VERBATIM into the matching
  section's url setting (instagram-embed / video; for a reel set media_type "reel") — the
  server validates and cages every link, and nothing else may carry one.`

// composeSystemPrompt returns the full system prompt, assembled once (lazily — the
// section registry is finalised in registry.go's init(), so this must not run at
// package-var init time).
var composeSystemPrompt = sync.OnceValue(buildComposeSystemPrompt)

func buildComposeSystemPrompt() string {
	return composeIntro + "\n\n" + planRules + planVocabulary()
}

// planVocabulary assembles the dynamic prompt blocks — the full section library,
// the curated looks, and the templates — from the registry. Shared by the compose
// (call 1) and critique (call 2, critique.go) system prompts; called lazily (via
// the sync.OnceValue builders) because the registry is finalised in init().
func planVocabulary() string {
	var b strings.Builder
	b.WriteString("\n\nSECTION LIBRARY (the ONLY types; \"editable\" = that type's settings + block types):\n")
	for _, def := range RegistryDefs() {
		fmt.Fprintf(&b, "- %s (%s)", def.Type, def.Label)
		if hint := sectionUseHints[def.Type]; hint != "" {
			b.WriteString(" — " + hint)
		}
		b.WriteString("\n")
		if v := sectionVocab(def, false); v != "" {
			fmt.Fprintf(&b, "    editable: %s\n", v)
		}
		if ids := presetIDList(def); ids != "" {
			fmt.Fprintf(&b, "    presets: %s\n", ids)
		}
	}
	b.WriteString("\nLOOKS (pick the vibe that fits — the server owns the exact palette):\n")
	for _, l := range curatedLooks {
		vibe := lookVibes[l.ID]
		if vibe == "" {
			vibe = l.Name
		}
		fmt.Fprintf(&b, "- %s — %s\n", l.ID, vibe)
	}
	b.WriteString("\nTEMPLATES (recommend the best fit; the paired look is its coherent default):\n")
	for _, t := range Templates {
		fmt.Fprintf(&b, "- %s (look %s): %s\n", t.ID, t.DefaultLook, promptBestFor(t))
	}
	return b.String()
}

// templatePromptTags caps how many of a template's BestFor tags the generation prompt
// renders. The full set stays in the gallery metadata (templates.go), but the prompt
// keeps only the primary uses so the 13-template list + the coherent look pairing stay
// under the compose/critique token tripwires (compose_test.go / critique_test.go).
const templatePromptTags = 2

// promptBestFor renders a template's primary "best for" tags for the generation prompt.
func promptBestFor(t Template) string {
	tags := t.BestFor
	if len(tags) > templatePromptTags {
		tags = tags[:templatePromptTags]
	}
	return strings.Join(tags, ", ")
}

// sectionUseHints is the one-line "when to use it" per section type, shown in the
// library block. Registry types without a hint just show their label.
var sectionUseHints = map[string]string{
	"hero":             "the opening banner; every site starts with one",
	"services":         "product/service cards straight from the catalogue (by id)",
	"about":            "the story of the business",
	"gallery":          "a photo grid (product photos by id; owner can add own images later)",
	"testimonials":     "hand-written quotes — only when the source supports them",
	"contact":          "how to reach the business",
	"cta":              "a closing call-to-action band",
	typePriceList:      "a service menu / price rows grouped by category — salons, restaurants, tiffin plans",
	typeGoogleReviews:  "live Google reviews (auto-filled) — the strongest social proof",
	typeHoursLocation:  "opening hours + address (+ map the owner can add)",
	typeTrustStrip:     "COD/UPI/returns trust badges — reassures first-time Indian buyers",
	typeWhatsAppBanner: "a 'message us on WhatsApp' band — the universal entry point",
	typeBookingCTA:     "'book on WhatsApp' with tappable service chips — salons, clinics",
	typeOfferFestival:  "festive/limited offers with an optional countdown",
	typeBeforeAfter:    "before/after image comparison — salons, fitness, repairs (owner adds photos)",
	typeInstagramEmbed: "one Instagram post/reel — only if the business mentions Instagram",
	"video":            "one YouTube video — only if the source mentions one",
	typeFAQ:            "common questions (delivery, COD, returns, booking) answered upfront",
	typeImageWithText:  "one image beside a paragraph — a signature story moment",
	typeMulticolumn:    "2-4 short value columns (why choose us / credentials)",
	"team":             "the people behind the business — only when names are known",
	typeRichText:       "long-form prose (policies, a detailed story)",
	// Kept terse (the editable-vocab line beneath already lists the block kinds) — the
	// prompt-budget tripwires sit ~40 chars from the 5k-token ceiling.
	typeFlex: "free-form 1-3 column layout when no dedicated section fits",
}

// lookVibes is the one-line vibe per curated look (looks.go carries the palettes).
var lookVibes = map[string]string{
	"clean-retail":      "clean, modern indigo — general shops and startups",
	"warm-handmade":     "warm terracotta, rounded and cosy — handmade, home chefs, cafés",
	"premium-editorial": "black/white/gold serif elegance — premium brands",
	"fresh-grocery":     "bright greens, fresh and organic — grocery, produce, wellness foods",
	"clinical-trust":    "calm teal, precise and trustworthy — clinics, healthcare",
	"bold-food":         "bold red/orange appetite appeal — restaurants, street food",
	"minimal-mono":      "black-on-white minimalism — portfolios, studios",
	"studio-folio":      "stark editorial monochrome — photographers, designers",
	"jewellery-luxe":    "deep green + gold luxury — jewellery, premium boutiques",
	"festive-vibrant":   "rich pink/gold celebration — festive, wedding, gifting brands",
}

// presetIDList lists a section type's preset ids for the prompt ("" when only the
// single default preset exists — the model can just omit the field).
func presetIDList(def SectionDef) string {
	if len(def.Presets) <= 1 {
		return ""
	}
	ids := make([]string, len(def.Presets))
	for i, p := range def.Presets {
		ids[i] = p.ID
	}
	return strings.Join(ids, ", ")
}

// Generate produces a validated Config from one bounded LLM call, with a small
// self-correct loop (≤2 attempts) — the same Generator→Validator pattern used for
// bot generation. The model emits a SITE PLAN; composePlan + Config.Validate turn
// it into a safe Config (compose.go). Precedence: the owner's explicit template/
// theme picks win; the AI's template/look fill the empty case (plan §4.4). It
// returns the config, tokens used, and an error only if no usable plan could be
// produced.
func Generate(ctx context.Context, provider llm.Provider, in GenerateInput) (Config, int, error) {
	// An explicit (non-empty) template pick must exist — same contract as v1. An
	// empty template means "let the AI recommend" (resolveTemplateChoice owns it).
	if strings.TrimSpace(in.Template) != "" {
		if _, ok := TemplateByID(in.Template); !ok {
			return Config{}, 0, fmt.Errorf("unknown template %q", in.Template)
		}
	}

	validIDs := productIDSet(in.Products)
	userMsg := buildUserMessage(in)

	var totalTokens int
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		raw, tokens, err := provider.GenerateJSON(ctx, composeSystemPrompt(), nil, userMsg)
		totalTokens += tokens
		if err != nil {
			return Config{}, totalTokens, fmt.Errorf("generate website: %w", err)
		}
		plan, perr := parsePlan(raw)
		if perr == nil {
			cfg := composePlan(plan, in, validIDs)
			finalizeComposed(&cfg, in)
			// Deterministic validation — the IDENTICAL cage a human edit runs (drops
			// unknown settings/blocks, trims copy, cages URLs/colours, keeps only real
			// product ids). On success we have a renderable site; the AI-2 self-critique
			// pass (critique.go) then gets ONE bounded chance to improve it — with an
			// ironclad fallback to this validated config on any failure.
			if verr := cfg.Validate(TemplateExists, validIDs); verr == nil {
				ensureCoreSections(&cfg, in.Products)
				return finishGenerate(ctx, provider, cfg, in, validIDs, totalTokens)
			} else {
				lastErr = verr
			}
		} else {
			lastErr = perr
		}
		userMsg = fmt.Sprintf("Your previous output was unusable (%v). Re-output ONLY the SITE PLAN "+
			"JSON object, following every rule, with a hero and a contact or hours-location section.", lastErr)
	}
	return Config{}, totalTokens, fmt.Errorf("could not generate a usable website: %w", lastErr)
}

// buildUserMessage assembles the per-generation input: the business name, the
// owner's template pick (or the ask to recommend one), the business-type recipe
// (the tailored floor), the catalogue (ids for reference, never re-emitted), the
// owner's description, and any scraped existing-site content.
func buildUserMessage(in GenerateInput) string {
	var b strings.Builder
	if name := strings.TrimSpace(in.BusinessName); name != "" {
		fmt.Fprintf(&b, "BUSINESS NAME (use this exact name everywhere): %s\n", name)
	}

	businessType := ""
	if tmpl, ok := TemplateByID(in.Template); ok {
		businessType = tmpl.BusinessType
		if in.AllowTemplateChoice {
			fmt.Fprintf(&b, "TEMPLATE: %s is the default — recommend a better one from TEMPLATES if the business fits it more.\n", tmpl.ID)
		} else {
			fmt.Fprintf(&b, "TEMPLATE (already chosen by the owner — set \"template\" to exactly this): %s\n", tmpl.ID)
		}
	} else {
		b.WriteString("TEMPLATE: none chosen — recommend the best id from TEMPLATES.\n")
	}

	writeRecipeBlock(&b, businessType, in.Kind)

	if desc := ownerDescription(in); desc != "" {
		fmt.Fprintf(&b, "BUSINESS DESCRIPTION (from the owner):\n%s\n\n", desc)
	}

	writeProductsBlock(&b, in.Products)

	if in.Scraped != nil {
		if t := strings.TrimSpace(in.Scraped.Title); t != "" {
			fmt.Fprintf(&b, "EXISTING SITE TITLE: %s\n", t)
		}
		// AI-4: the extracted brand (colours/fonts as tone context + the look steer).
		writeBrandBlock(&b, in)
		if txt := strings.TrimSpace(in.Scraped.Text); txt != "" {
			fmt.Fprintf(&b, "EXISTING SITE CONTENT (read for facts/voice/prices; do not copy verbatim):\n%s\n", txt)
		}
	}
	return b.String()
}

// landingSpineNote is the terse per-request steer the compose + critique user messages
// prepend when kind == KindLanding: a business site, not a shop, whose only conversion
// goal is a WhatsApp enquiry. Kept to one line — it rides the same user message the
// prompt-budget tripwires bound (TestComposePromptBudget / TestCritiquePromptBudget), so
// it must stay a small conditional string, never a second vocabulary.
const landingSpineNote = "SITE TYPE: LANDING PAGE — a business site, NOT a shop. Never add a product grid or a price list; the WhatsApp enquiry CTA is the single conversion goal — make it prominent.\n"

// writeRecipeBlock writes the recommended section spine (the tailored floor) — shared by
// the compose user message and the critique user message (the rubric's spine + order
// checks need the same reference the composer saw). kind selects the spine: KindLanding
// uses the landing spine and prepends the landing note; "" uses the business-type recipe.
func writeRecipeBlock(b *strings.Builder, businessType, kind string) {
	if kind == KindLanding {
		b.WriteString(landingSpineNote)
	}
	b.WriteString("\nRECOMMENDED SPINE for this kind of business (tailor it — drop what doesn't fit, add what the description reveals, reorder for conversion):\n")
	for _, e := range recipeForKind(businessType, kind) {
		fmt.Fprintf(b, "- %s", e.Type)
		if e.Preset != "" {
			fmt.Fprintf(b, " (preset %s)", e.Preset)
		}
		fmt.Fprintf(b, " — %s\n", e.Why)
	}
	b.WriteString("\n")
}

// writeProductsBlock writes the catalogue reference block (the ONLY ids the model
// may cite in product_ids) — shared by the compose and critique user messages.
func writeProductsBlock(b *strings.Builder, products []ProductRef) {
	if len(products) == 0 {
		return
	}
	b.WriteString("PRODUCTS (reference these by id in product_ids — never invent or re-price):\n")
	for _, p := range products {
		line := fmt.Sprintf("- id=%d: %s", p.ID, p.Name)
		if p.Category != "" {
			line += " [" + p.Category + "]"
		}
		if p.Price != "" {
			line += " (" + p.Price + ")"
		}
		if p.Description != "" {
			line += " — " + collapse(p.Description)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
}

// ownerDescription returns the owner's free-text description, capped (anti-abuse
// + token budget) and trimmed.
func ownerDescription(in GenerateInput) string {
	desc := in.Description
	if len(desc) > maxDescription {
		desc = desc[:maxDescription]
	}
	return strings.TrimSpace(desc)
}

// finalizeComposed applies the post-compose invariants shared by call 1 and the
// AI-2 critique's replacement plan (critique.go), BEFORE Validate runs:
//   - S11 mobile commerce kit: NEW sites default the floating WhatsApp button ON,
//     so a phone visitor always has a persistent WhatsApp entry point (the FAB
//     simply doesn't render if the store has no WhatsApp number). Existing/
//     published configs never pass through Generate, so their render is unchanged
//     (freeze-safe); the owner can turn it off in the editor. Normalisation (in
//     Validate) fills the default float colour.
//   - The owner's business name is authoritative — never let the model rename the
//     business (this is core to it feeling personalised).
func finalizeComposed(cfg *Config, in GenerateInput) {
	// The site mode comes from the wizard, never the model — stamp it onto every composed
	// config (call 1 AND the critique's replacement) so landing carries through both.
	// Validate normalises it; "" (store) is omitted, so a store config stays byte-identical.
	cfg.Kind = in.Kind
	cfg.Theme.WhatsAppFloat = true
	if name := strings.TrimSpace(in.BusinessName); name != "" {
		cfg.Business.Name = name
	} else if strings.TrimSpace(cfg.Business.Name) == "" {
		cfg.Business.Name = businessNameFallback(in)
	}
}

func businessNameFallback(in GenerateInput) string {
	if in.Scraped != nil && strings.TrimSpace(in.Scraped.Title) != "" {
		return strings.TrimSpace(in.Scraped.Title)
	}
	return "My Business"
}

// ensureCoreSections is the deterministic India-P0 floor (plan §4.1): after
// compose+Validate it guarantees a hero (first), a WhatsApp entry point
// (whatsapp-banner or booking-cta), a trust-strip, and a contact (last) — so even a
// thin generation yields a complete site. Missing sections get a minimal stub or
// the type's trusted registry preset. Appends respect maxSections (nothing that
// exists is dropped; an append is skipped at the cap).
//
// For a LANDING page (c.Kind == KindLanding, §5.1) the floor is hero + WhatsApp entry +
// contact ONLY — it never injects a services product-grid or a trust-strip (those are
// store concerns): a landing page has no commerce surface to reassure.
func ensureCoreSections(c *Config, products []ProductRef) {
	landing := c.Kind == KindLanding
	has := func(types ...string) bool {
		for _, s := range c.Sections {
			for _, t := range types {
				if s.Type == t {
					return true
				}
			}
		}
		return false
	}
	appendPreset := func(t string) {
		if len(c.Sections) >= maxSections {
			return
		}
		if def, ok := SectionDefByType(t); ok {
			c.Sections = append(c.Sections, presetSection(def, ""))
		}
	}
	if !has("hero") && len(c.Sections) < maxSections {
		hero := Section{Type: "hero", Heading: c.Business.Name, Subheading: c.Business.Tagline,
			CTA: "Chat on WhatsApp", Visible: true}
		c.Sections = append([]Section{hero}, c.Sections...)
	}
	// A store floor guarantees a product grid (never for a landing page).
	if !landing && !has("services") && len(products) > 0 && len(c.Sections) < maxSections {
		ids := make([]int64, 0, len(products))
		for _, p := range products {
			ids = append(ids, p.ID)
		}
		c.Sections = append(c.Sections, Section{Type: "services", Heading: "What we offer",
			ProductIDs: ids, Visible: true})
	}
	// India-P0: a WhatsApp entry point on every generated site (store AND landing).
	if !has(typeWhatsAppBanner, typeBookingCTA) {
		appendPreset(typeWhatsAppBanner)
	}
	// Trust badges reassure a commerce checkout — a store-only floor concern.
	if !landing && !has(typeTrustStrip) {
		appendPreset(typeTrustStrip)
	}
	if !has("contact") && len(c.Sections) < maxSections {
		c.Sections = append(c.Sections, Section{Type: "contact", Heading: "Get in touch",
			Subheading: "We'd love to hear from you.", Visible: true})
	}
	// All generated sections are visible by default.
	for i := range c.Sections {
		c.Sections[i].Visible = true
	}
}

// collapse flattens whitespace/newlines to single spaces (keeps prompt lines tidy).
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
