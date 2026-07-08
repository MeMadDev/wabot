package website

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
	Template     string
	Theme        Theme
	Description  string         // the owner's description (typed or spoken)
	Products     []ProductRef   // the shared catalogue (referenced by id)
	Scraped      *scrape.Result // optional: an existing site to read (reuses internal/scrape)
}

// maxDescription bounds the free-text the owner provides (anti-abuse + token
// budget); the handler should also cap it.
const maxDescription = 4000

// metaPrompt teaches the LLM to emit CONTENT JSON only — never HTML/CSS/layout.
// It mirrors the proven bot-generation pattern: structured JSON out, code
// validates. Products are referenced by id from a provided list (never invented,
// never priced by the model).
const metaPrompt = `You are an expert copywriter building a small business website. You write the website's
TEXT CONTENT only — never HTML, CSS, code, layout, colours, or image URLs. A fixed visual template
renders your content. Output ONLY a JSON object (no prose, no code fences):

{
  "business": {
    "name": "<business name>",
    "tagline": "<short punchy tagline, <=12 words>",
    "about": "<2-3 short warm paragraphs about the business>",
    "phone": "<if known>", "whatsapp": "<if known>", "email": "<if known>",
    "address": "<if known>", "hours": "<if known, e.g. 'Mon-Sat 10am-8pm'>"
  },
  "sections": [
    { "type": "hero",     "heading": "<big headline>", "subheading": "<one supporting line>", "cta": "<button text, e.g. 'Book on WhatsApp'>" },
    { "type": "services", "heading": "<e.g. Our Services / Menu / Shop>", "subheading": "<optional>", "product_ids": [<ids from the PRODUCTS list below that fit here>] },
    { "type": "about",    "heading": "<e.g. About Us>", "body": "<a few sentences>" },
    { "type": "gallery",  "heading": "<e.g. Gallery>", "product_ids": [<ids to feature visually>] },
    { "type": "testimonials", "heading": "<e.g. What our customers say>", "items": [ {"body":"<short review>","author":"<first name>"} ] },
    { "type": "contact",  "heading": "<e.g. Visit us / Get in touch>", "subheading": "<one line>" },
    { "type": "cta",      "heading": "<closing call to action>", "cta": "<button text>" }
  ],
  "seo": { "title": "<60-char page title>", "description": "<150-char meta description>", "keywords": ["...","..."] }
}

MAKE IT FEEL PERSONAL (most important):
- This must read like a website made FOR THIS SPECIFIC BUSINESS — not a generic template. Mine the
  owner's description for concrete details (their name, city/location, years in business, speciality,
  who they serve, their personality/tone) and weave those specifics into the hero, about, and section
  copy. Echo their own words and vibe.
- Use the EXACT business name given below everywhere it belongs. Open the "about" with something only
  this business could say (a real detail from the description), not a generic line.
- Match their tone: a family salon sounds warm and personal; a premium boutique sounds refined; a
  home chef sounds homely. Infer the tone from the description.
- If the description is short, still personalise hard around whatever specifics you have (name,
  category, location) — never fall back to filler like "Welcome to our business".

RULES (follow exactly):
- Use ONLY the section types shown above. Produce the sections that fit this business, in a sensible
  order. ALWAYS include a "hero" and a "contact" section.
- "product_ids" MUST be ids from the PRODUCTS list provided below. NEVER invent products, prices, or
  ids. NEVER write prices or product names into headings/body — the template fills product cards from
  the catalogue. If there are no products, omit product_ids (use an empty list).
- NEVER output image URLs, links, colours, fonts, HTML, or markdown. Plain text only.
- Keep copy tight and mobile-friendly: hero heading <=10 words, taglines short, paragraphs 2-3
  sentences. Warm, human, specific to THIS business. No lorem ipsum, no placeholders.
- For "testimonials", write 2-3 short, believable reviews ONLY if the source content supports them;
  otherwise omit the testimonials section entirely (do not fabricate named people from nothing).
- Write everything in the same language/voice as the business.`

// Generate produces a validated Config from one bounded LLM call, with a small
// self-correct loop (≤2 attempts) — the same Generator→Validator pattern used for
// bot generation. Thinking off / temp ~0.4 is configured on the provider. It
// returns the config, tokens used, and an error only if no usable JSON could be
// produced. The caller supplies the template + theme (chosen from the gallery,
// 0 tokens); the LLM only fills content.
func Generate(ctx context.Context, provider llm.Provider, in GenerateInput) (Config, int, error) {
	tmpl, ok := TemplateByID(in.Template)
	if !ok {
		return Config{}, 0, fmt.Errorf("unknown template %q", in.Template)
	}

	validIDs := make(map[int64]bool, len(in.Products))
	for _, p := range in.Products {
		validIDs[p.ID] = true
	}

	userMsg := buildUserMessage(tmpl, in)

	var totalTokens int
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		raw, tokens, err := provider.GenerateJSON(ctx, metaPrompt, nil, userMsg)
		totalTokens += tokens
		if err != nil {
			return Config{}, totalTokens, fmt.Errorf("generate website: %w", err)
		}
		cfg, perr := parseGenerated(raw)
		if perr == nil {
			cfg.Template = in.Template
			cfg.Theme = resolveTheme(in.Theme)
			// S11 mobile commerce kit: NEW sites default the floating WhatsApp button ON, so a
			// phone visitor always has a persistent WhatsApp entry point (the FAB simply doesn't
			// render if the store has no WhatsApp number). Existing/published configs never pass
			// through Generate, so their render is unchanged (freeze-safe); the owner can turn it
			// off in the editor. Normalisation (in Validate below) fills the default float colour.
			cfg.Theme.WhatsAppFloat = true
			// The owner's business name is authoritative — never let the model
			// rename the business (this is core to it feeling personalised).
			if strings.TrimSpace(in.BusinessName) != "" {
				cfg.Business.Name = strings.TrimSpace(in.BusinessName)
			} else if strings.TrimSpace(cfg.Business.Name) == "" {
				cfg.Business.Name = businessNameFallback(in)
			}
			// Deterministic validation (drops unknown sections, trims copy, keeps
			// only real product ids). On success we have a renderable site.
			if verr := cfg.Validate(TemplateExists, validIDs); verr == nil {
				ensureCoreSections(&cfg, tmpl, in.Products)
				return cfg, totalTokens, nil
			} else {
				lastErr = verr
			}
		} else {
			lastErr = perr
		}
		userMsg = fmt.Sprintf("Your previous output was unusable (%v). Re-output ONLY the JSON object, "+
			"following every rule, with a hero and contact section.", lastErr)
	}
	return Config{}, totalTokens, fmt.Errorf("could not generate a usable website: %w", lastErr)
}

// buildUserMessage assembles the generation prompt input: the chosen template's
// intent, the catalogue (id + name + category + price for reference, NOT to be
// re-emitted), the owner's description, and any scraped existing-site content.
func buildUserMessage(tmpl Template, in GenerateInput) string {
	var b strings.Builder
	if name := strings.TrimSpace(in.BusinessName); name != "" {
		fmt.Fprintf(&b, "BUSINESS NAME (use this exact name everywhere): %s\n", name)
	}
	fmt.Fprintf(&b, "TEMPLATE: %s — %s\n", tmpl.Name, tmpl.Description)
	fmt.Fprintf(&b, "SUGGESTED SECTION ORDER: %s\n\n", strings.Join(tmpl.Sections, ", "))

	desc := in.Description
	if len(desc) > maxDescription {
		desc = desc[:maxDescription]
	}
	if strings.TrimSpace(desc) != "" {
		fmt.Fprintf(&b, "BUSINESS DESCRIPTION (from the owner):\n%s\n\n", strings.TrimSpace(desc))
	}

	if len(in.Products) > 0 {
		b.WriteString("PRODUCTS (reference these by id in product_ids — never invent or re-price):\n")
		for _, p := range in.Products {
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

	if in.Scraped != nil {
		if t := strings.TrimSpace(in.Scraped.Title); t != "" {
			fmt.Fprintf(&b, "EXISTING SITE TITLE: %s\n", t)
		}
		if txt := strings.TrimSpace(in.Scraped.Text); txt != "" {
			fmt.Fprintf(&b, "EXISTING SITE CONTENT (read for facts/voice; do not copy verbatim):\n%s\n", txt)
		}
	}
	return b.String()
}

func businessNameFallback(in GenerateInput) string {
	if in.Scraped != nil && strings.TrimSpace(in.Scraped.Title) != "" {
		return strings.TrimSpace(in.Scraped.Title)
	}
	return "My Business"
}

// ensureCoreSections guarantees a hero (first) and contact (last) exist, so a
// thin generation still yields a usable site. Missing sections get a minimal
// stub the owner can edit. A services section is added (with the catalogue's
// product ids) when the business has products but the model omitted it.
func ensureCoreSections(c *Config, tmpl Template, products []ProductRef) {
	has := func(t string) bool {
		for _, s := range c.Sections {
			if s.Type == t {
				return true
			}
		}
		return false
	}
	if !has("hero") {
		hero := Section{Type: "hero", Heading: c.Business.Name, Subheading: c.Business.Tagline,
			CTA: "Chat on WhatsApp", Visible: true}
		c.Sections = append([]Section{hero}, c.Sections...)
	}
	if !has("services") && len(products) > 0 {
		ids := make([]int64, 0, len(products))
		for _, p := range products {
			ids = append(ids, p.ID)
		}
		c.Sections = append(c.Sections, Section{Type: "services", Heading: "What we offer",
			ProductIDs: ids, Visible: true})
	}
	if !has("contact") {
		c.Sections = append(c.Sections, Section{Type: "contact", Heading: "Get in touch",
			Subheading: "We'd love to hear from you.", Visible: true})
	}
	// All generated sections are visible by default.
	for i := range c.Sections {
		c.Sections[i].Visible = true
	}
}

type generated struct {
	Business Business  `json:"business"`
	Sections []Section `json:"sections"`
	SEO      SEO       `json:"seo"`
}

func parseGenerated(raw string) (Config, error) {
	var g generated
	if err := json.Unmarshal([]byte(stripJSONFence(raw)), &g); err != nil {
		return Config{}, err
	}
	return Config{Business: g.Business, Sections: g.Sections, SEO: g.SEO}, nil
}

// collapse flattens whitespace/newlines to single spaces (keeps prompt lines tidy).
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
