package website

// S9 multi-page model (WEBSITE_V4_S9_MULTIPAGE_SPEC). A site is Home (Config.Sections,
// the freeze anchor) PLUS optional standalone Pages and ONE shared ProductTemplate for
// every /product/<handle>. All of it is additive data inside website_config JSONB — no
// table, no migration. Empty Pages + nil ProductTemplate = today's single-page site,
// byte-identical stored bytes (proven by the golden tests). This file owns the types +
// validation + the product-template defaults; page_presets.go owns the seed content;
// templates.go owns the handle/slug helpers.

import "strings"

// Page kinds. "page" is a general composed page (About/Contact); "policy" is a legal
// page shown under /policies/<handle> (Shopify convention). Any other value normalises
// to "page".
const (
	PageKindPage   = "page"
	PageKindPolicy = "policy"
)

// Page is one standalone storefront page, addressed at /<handle> (or /policies/<handle>
// for a policy page). It reuses the EXACT Section + SEO shapes so every renderer, the
// registry validation, and the editor work unchanged. Handle is url-safe + unique per
// site (validated/deduped in sanitizePages).
type Page struct {
	Handle   string    `json:"handle"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind,omitempty"` // "page" | "policy"; default "page"
	Nav      PageNav   `json:"nav,omitempty"`
	SEO      SEO       `json:"seo,omitempty"`
	Sections []Section `json:"sections,omitempty"`
}

// PageNav is where a page appears in the store chrome. All-false/0 = not linked (still
// reachable by URL). Order sorts links within a nav region (ascending).
type PageNav struct {
	InHeader bool `json:"in_header,omitempty"`
	InFooter bool `json:"in_footer,omitempty"`
	Order    int  `json:"order,omitempty"`
}

// ProductTemplate is the ONE shared layout for every product detail page (the founder
// locked one template — no per-product bespoke layouts). It is stored as a POINTER on
// Config (see the Config.ProductTemplate comment): nil = the built-in defaults
// (ResolvedProductTemplate), a non-nil value = the owner's explicit settings, so an
// owner who turns ShowRelated/ShowReviews OFF is honoured (a value struct + omitempty
// could not distinguish "off" from "unset"). Sections are appended BELOW the product
// core (extra marketing rows) and validate like any section list.
type ProductTemplate struct {
	ShowRelated     bool      `json:"show_related,omitempty"`
	RelatedHeading  string    `json:"related_heading,omitempty"`
	ShowReviews     bool      `json:"show_reviews,omitempty"`
	Trust           []string  `json:"trust,omitempty"` // trust-row badge ids (filtered to the known set)
	Sections        []Section `json:"sections,omitempty"`
	SEOTitlePattern string    `json:"seo_title_pattern,omitempty"` // only {product}/{store} substituted
}

// defaultRelatedHeading is the "you may also like" heading used when the owner set none.
const defaultRelatedHeading = "You may also like"

// productTrustBadges is the CLOSED vocabulary of product-page trust-row badge ids
// (distinct from the trust-strip SECTION's badge kinds). The frontend maps each id to a
// labelled badge; an unknown id is dropped on validate so a bad value never reaches the
// page. Append new ids with care — this is the Go↔TS contract.
var productTrustBadges = map[string]bool{
	"secure":   true, // secure checkout
	"whatsapp": true, // chat / order on WhatsApp
	"delivery": true, // ships across India
	"returns":  true, // easy returns
	"cod":      true, // cash on delivery
}

// defaultProductTrust is the trust row shown when a site has no custom ProductTemplate.
var defaultProductTrust = []string{"secure", "whatsapp", "delivery"}

// ProductTrustBadgeIDs returns the known product-page trust-badge vocabulary (sorted-ish
// stable order) so the editor can render the toggle set from ONE source.
func ProductTrustBadgeIDs() []string {
	return []string{"secure", "whatsapp", "delivery", "returns", "cod"}
}

// DefaultProductTemplate is the built-in product-page template used when a site has no
// custom one (nil pointer): related + reviews ON, the default trust row + heading.
func DefaultProductTemplate() ProductTemplate {
	return ProductTemplate{
		ShowRelated:    true,
		RelatedHeading: defaultRelatedHeading,
		ShowReviews:    true,
		Trust:          append([]string(nil), defaultProductTrust...),
	}
}

// ResolvedProductTemplate returns the EFFECTIVE product template the storefront renders:
// the defaults when the owner set none (nil), else their stored template with a blank
// related-heading filled from the default (a blank heading would render broken). The
// stored ShowRelated/ShowReviews/Trust are taken as-is (an explicit OFF is honoured).
func (c Config) ResolvedProductTemplate() ProductTemplate {
	if c.ProductTemplate == nil {
		return DefaultProductTemplate()
	}
	pt := *c.ProductTemplate
	pt.Trust = append([]string(nil), pt.Trust...) // defensive copy — never alias the stored slice
	if pt.RelatedHeading == "" {
		pt.RelatedHeading = defaultRelatedHeading
	}
	return pt
}

// normalize sanitises a non-nil ProductTemplate in place during Validate: trim the
// heading + SEO pattern, filter trust badges to the known set, and run the appended
// sections through the shared section pipeline. ShowRelated/ShowReviews are left
// untouched (they are the owner's explicit choice).
func (pt *ProductTemplate) normalize(validProductIDs map[int64]bool, validSchemes map[string]bool) {
	pt.RelatedHeading = trim(pt.RelatedHeading, maxHeading)
	pt.SEOTitlePattern = trim(pt.SEOTitlePattern, maxSEOTitle)
	pt.Trust = filterTrustBadges(pt.Trust)
	pt.Sections = sanitizeSections(pt.Sections, validProductIDs, validSchemes)
}

// filterTrustBadges keeps only known, de-duplicated trust-badge ids (lower-cased,
// trimmed), preserving order. nil in → nil out (stays omitted).
func filterTrustBadges(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := in[:0]
	for _, b := range in {
		b = strings.ToLower(strings.TrimSpace(b))
		if productTrustBadges[b] && !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SubstituteProductTitle expands a ProductTemplate SEOTitlePattern: ONLY the {product}
// and {store} tokens are substituted (no arbitrary templating). An empty pattern yields
// "" so the caller can fall back to the product's own SEO title / name.
func SubstituteProductTitle(pattern, product, store string) string {
	if strings.TrimSpace(pattern) == "" {
		return ""
	}
	r := strings.NewReplacer("{product}", product, "{store}", store)
	return trim(r.Replace(pattern), maxSEOTitle)
}

// sanitizePages validates the S9 Pages during Validate: cap the count; per page
// normalise/derive the handle, drop it when the handle is invalid/reserved/duplicate,
// trim the title + per-page SEO, run the sections through the SAME pipeline as Home, and
// drop a page left with zero renderable sections. Preserves a nil input as nil so a
// legacy config stays byte-identical. Reslices in place (the caller owns the slice).
func sanitizePages(pages []Page, validProductIDs map[int64]bool, validSchemes map[string]bool) []Page {
	if len(pages) == 0 {
		return pages
	}
	if len(pages) > maxPages {
		pages = pages[:maxPages]
	}
	seen := make(map[string]bool, len(pages))
	kept := pages[:0]
	for _, p := range pages {
		p.Title = trim(p.Title, maxHeading)
		// Normalise the handle: Slugify cleans a messy value (idempotent for a valid
		// handle), falling back to the title when the handle is empty. Only a handle that
		// still fails validation (or duplicates one already kept) drops the page.
		handle := Slugify(p.Handle)
		if handle == "" {
			handle = Slugify(p.Title)
		}
		if !ValidPageSlug(handle) || seen[handle] {
			continue // invalid / reserved / duplicate → drop the page
		}
		p.Handle = handle
		if p.Kind != PageKindPolicy {
			p.Kind = PageKindPage
		}
		p.SEO.Title = trim(p.SEO.Title, maxSEOTitle)
		p.SEO.Description = trim(p.SEO.Description, maxSEODesc)
		if len(p.SEO.Keywords) > maxKeywords {
			p.SEO.Keywords = p.SEO.Keywords[:maxKeywords]
		}
		p.Sections = sanitizeSections(p.Sections, validProductIDs, validSchemes)
		if len(p.Sections) == 0 {
			continue // a page with no renderable section is dropped (never an empty page)
		}
		seen[handle] = true
		kept = append(kept, p)
	}
	return kept
}
