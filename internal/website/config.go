// Package website is the token-frugal website builder. The golden rule: the LLM
// writes CONTENT (a small JSON of copy), never CODE (HTML/CSS/layout). Templates
// are pre-built static components (in the web/ frontend); the renderer
// substitutes this content into the fixed template. Generation costs ~one
// bot-generation-sized call; every page view costs ZERO tokens.
//
// This package is a leaf: it imports llm + scrape but NEVER bot, so the storage
// layer (bot.PostgresStore) can implement website.Store without an import cycle.
package website

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Length caps keep generated copy tight (mobile-first) and bound per-generation
// output tokens. Over-length copy is trimmed during validation, never rejected.
const (
	maxHeading    = 80
	maxSubheading = 200
	maxBody       = 1500
	maxCTA        = 30
	maxTagline    = 120
	maxAbout      = 2000
	maxSEOTitle   = 70
	maxSEODesc    = 200
	maxKeywords   = 12
	maxSections   = 12
	maxItems      = 12 // testimonials / feature items per section
	maxItemBody   = 400
	maxProductIDs = 60
)

// Config is the entire website as data (never HTML). Products are referenced by
// id from the shared workspace catalogue (Phase F.5) — never duplicated, never
// re-emitted by the LLM. Images come from product images / uploads, never
// AI-generated URLs.
type Config struct {
	Template string    `json:"template"` // which static template (0 tokens — it's code)
	Theme    Theme     `json:"theme"`
	Business Business  `json:"business"`
	Sections []Section `json:"sections"`
	SEO      SEO       `json:"seo"`
	// Announcement is an optional store-wide banner shown at the very top of the
	// storefront (e.g. "Festive sale — 20% off!"). Empty = no bar.
	Announcement string `json:"announcement,omitempty"`
}

// Theme is a hand-designed colour/font preset (0 tokens — picked from swatches).
type Theme struct {
	Preset  string `json:"preset"`
	Primary string `json:"primary"`
	Accent  string `json:"accent"`
	Font    string `json:"font"`
}

// Business is the contact/identity block shown across the site.
type Business struct {
	Name     string `json:"name"`
	Tagline  string `json:"tagline,omitempty"`
	About    string `json:"about,omitempty"`
	Phone    string `json:"phone,omitempty"`
	WhatsApp string `json:"whatsapp,omitempty"`
	Email    string `json:"email,omitempty"`
	Address  string `json:"address,omitempty"`
	Hours    string `json:"hours,omitempty"`
}

// Section is one block of the page. Type drives which fields render (the static
// template knows how to render each known type). ProductIDs reference the shared
// catalogue. Unknown sections are dropped during validation.
type Section struct {
	Type       string        `json:"type"` // hero|services|gallery|about|testimonials|contact|cta
	Heading    string        `json:"heading,omitempty"`
	Subheading string        `json:"subheading,omitempty"`
	Body       string        `json:"body,omitempty"`
	CTA        string        `json:"cta,omitempty"`
	Image      string        `json:"image,omitempty"`       // optional uploaded image (hero background / about photo)
	ProductIDs []int64       `json:"product_ids,omitempty"` // refs the shared catalogue
	Items      []SectionItem `json:"items,omitempty"`       // testimonials / features
	Visible    bool          `json:"visible"`
}

// SectionItem is a repeated element inside a section (a testimonial, a feature).
type SectionItem struct {
	Title  string `json:"title,omitempty"`
	Body   string `json:"body,omitempty"`
	Author string `json:"author,omitempty"`
}

// SEO is the page metadata rendered server-side into real <title>/<meta> tags.
type SEO struct {
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
}

// knownSectionTypes is the closed set the renderer can draw. The validator drops
// anything else so a hallucinated section can never break a published site.
var knownSectionTypes = map[string]bool{
	"hero":         true,
	"services":     true,
	"gallery":      true,
	"about":        true,
	"testimonials": true,
	"contact":      true,
	"cta":          true,
}

// SectionTypeKnown reports whether the renderer can draw this section type.
func SectionTypeKnown(t string) bool { return knownSectionTypes[t] }

// Validate makes a generated/edited Config safe to store and render. It is
// deterministic Go (no LLM): it drops unknown sections, trims over-length copy,
// keeps only product ids that exist in the catalogue, and enforces a known
// template. validProductIDs is the set of ids in the workspace catalogue; pass
// nil to skip the product-existence check (e.g. when editing without the
// catalogue handy — the renderer also ignores missing ids defensively).
func (c *Config) Validate(validTemplate func(string) bool, validProductIDs map[int64]bool) error {
	if c.Template == "" {
		return fmt.Errorf("template is required")
	}
	if validTemplate != nil && !validTemplate(c.Template) {
		return fmt.Errorf("unknown template %q", c.Template)
	}
	if strings.TrimSpace(c.Business.Name) == "" {
		return fmt.Errorf("business name is required")
	}

	// Trim identity/SEO copy.
	c.Announcement = trim(c.Announcement, maxSubheading)
	c.Business.Tagline = trim(c.Business.Tagline, maxTagline)
	c.Business.About = trim(c.Business.About, maxAbout)
	c.SEO.Title = trim(c.SEO.Title, maxSEOTitle)
	c.SEO.Description = trim(c.SEO.Description, maxSEODesc)
	if len(c.SEO.Keywords) > maxKeywords {
		c.SEO.Keywords = c.SEO.Keywords[:maxKeywords]
	}

	// Sanitise sections: keep known types only, trim copy, filter product ids.
	if len(c.Sections) > maxSections {
		c.Sections = c.Sections[:maxSections]
	}
	clean := c.Sections[:0]
	for _, s := range c.Sections {
		if !knownSectionTypes[s.Type] {
			continue // drop unknown section types
		}
		s.Heading = trim(s.Heading, maxHeading)
		s.Subheading = trim(s.Subheading, maxSubheading)
		s.Body = trim(s.Body, maxBody)
		s.CTA = trim(s.CTA, maxCTA)
		s.Image = safeImageURL(s.Image) // only keep real http(s) image URLs (uploads/paste)
		if len(s.ProductIDs) > maxProductIDs {
			s.ProductIDs = s.ProductIDs[:maxProductIDs]
		}
		if validProductIDs != nil {
			kept := s.ProductIDs[:0]
			for _, id := range s.ProductIDs {
				if validProductIDs[id] {
					kept = append(kept, id)
				}
			}
			s.ProductIDs = kept
		}
		if len(s.Items) > maxItems {
			s.Items = s.Items[:maxItems]
		}
		for i := range s.Items {
			s.Items[i].Title = trim(s.Items[i].Title, maxHeading)
			s.Items[i].Body = trim(s.Items[i].Body, maxItemBody)
			s.Items[i].Author = trim(s.Items[i].Author, maxHeading)
		}
		clean = append(clean, s)
	}
	c.Sections = clean
	if len(c.Sections) == 0 {
		return fmt.Errorf("no renderable sections")
	}
	return nil
}

// safeImageURL keeps only real http(s) image URLs (from our uploads or a pasted
// link), dropping anything else so a section image field can't carry a
// javascript:/data: payload into the renderer.
func safeImageURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		return u
	}
	return ""
}

// trim caps a string to n runes (whole words where easy) without splitting a
// multibyte rune. Empty input stays empty.
func trim(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n]))
}
