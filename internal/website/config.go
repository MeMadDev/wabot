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
	"encoding/json"
	"fmt"
	"math"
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
	maxPages      = 12   // S9: standalone pages per site (Home is separate, not counted)
	maxRichBody   = 5000 // S9: rich-text section body cap (policy/about long-form prose)
	// maxConfigBytes caps the total stored config JSON (§7.6): a pathological draft
	// can't bloat the row or the render payload. Deliberately a Go check (not a DB
	// constraint) so a cap change is a deploy, not a migration. Existing sites are
	// orders of magnitude smaller. Pages (S9) stay INSIDE the config under this cap.
	maxConfigBytes = 256 * 1024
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
	// Commerce holds optional store-level commerce settings (delivery, GST,
	// coupons, min order). All-zero = every feature off (unchanged behaviour).
	Commerce Commerce `json:"commerce,omitempty"`
	// Pages + ProductTemplate are the S9 multi-page additions. They are the LAST
	// Config fields (byte-identical field order) and both omit when empty: a nil
	// Pages slice AND a nil *ProductTemplate marshal to NOTHING, so a legacy
	// single-page config's stored bytes are unchanged (proven by the golden tests).
	// Types + validation + presets live in pages.go. See WEBSITE_V4_S9_MULTIPAGE_SPEC.
	Pages []Page `json:"pages,omitempty"`
	// ProductTemplate is a POINTER (not a value) on purpose: a value struct with
	// `omitempty` still marshals as "product_template":{} (Go never omits an empty
	// struct), which would break legacy byte-identity. nil = the built-in defaults
	// (see ResolvedProductTemplate); the pointer also gives a clean tri-state so an
	// owner who turns ShowRelated/ShowReviews OFF is respected (not read as default).
	ProductTemplate *ProductTemplate `json:"product_template,omitempty"`
	// CustomCSSSource is the S10 escape hatch's RAW input — EXACTLY as the owner typed it
	// (the editor textarea binds to this → a lossless round-trip; QA D3). It is NEVER
	// rendered anywhere and is STRIPPED from PublicView; it only echoes back into the editor
	// box (a textarea value is not an HTML/CSS sink). Validate derives CustomCSS from it.
	CustomCSSSource string `json:"custom_css_source,omitempty"`
	// CustomCSS is the S10 escape hatch's RENDERED output: sanitized, already-scoped CSS
	// (never the raw input — Validate sets it to SanitizeCSS(CustomCSSSource)). It is the
	// ONLY thing rendered (storefront + editor preview) as a single scoped <style>
	// (customcss.go). Both S10 fields are LAST + omitempty, so a config that sets neither
	// marshals BYTE-IDENTICALLY to pre-S10 (proven by the golden tests).
	CustomCSS string `json:"custom_css,omitempty"`
}

// Commerce is the store-level checkout configuration. Money is in paise to match
// the order pipeline (the CRM editor converts ₹↔paise). Every field defaulting to
// zero/empty means the feature is off, so existing stores are unaffected.
type Commerce struct {
	DeliveryFee      int64    `json:"delivery_fee,omitempty"`       // flat delivery charge on physical orders
	FreeDeliveryOver int64    `json:"free_delivery_over,omitempty"` // subtotal-after-discount ≥ this ⇒ free delivery
	MinOrder         int64    `json:"min_order,omitempty"`          // block checkout below this subtotal
	TaxPercent       float64  `json:"tax_percent,omitempty"`        // GST/tax % applied to (subtotal − discount)
	TaxLabel         string   `json:"tax_label,omitempty"`          // e.g. "GST" (display only)
	Coupons          []Coupon `json:"coupons,omitempty"`            // discount codes (never exposed publicly — see PublicView)
}

// Coupon is one discount code. Percent and Amount can combine; the result is
// clamped to the subtotal. Inactive coupons are ignored.
type Coupon struct {
	Code     string  `json:"code"`
	Percent  float64 `json:"percent,omitempty"`   // % off subtotal
	Amount   int64   `json:"amount,omitempty"`    // flat paise off
	MinOrder int64   `json:"min_order,omitempty"` // min subtotal for the code to apply
	Active   bool    `json:"active"`
}

// Breakdown is a server-computed order total: the single source of truth for what
// the customer pays. The storefront only displays it (quote endpoint); placing an
// order recomputes it server-side, never trusting the client.
type Breakdown struct {
	Subtotal    int64  `json:"subtotal"`
	Discount    int64  `json:"discount"`
	DeliveryFee int64  `json:"delivery_fee"`
	Tax         int64  `json:"tax"`
	TaxLabel    string `json:"tax_label,omitempty"`
	Total       int64  `json:"total"`
	CouponCode  string `json:"coupon_code,omitempty"`  // the code that applied (normalised)
	CouponError string `json:"coupon_error,omitempty"` // why a supplied code didn't apply
	BelowMin    bool   `json:"below_min"`              // subtotal under MinOrder ⇒ checkout blocked
	MinOrder    int64  `json:"min_order,omitempty"`
}

const maxCoupons = 50

// Quote computes the order breakdown for a subtotal. kind is "order" (physical →
// delivery may apply) or "booking" (services → no delivery). coupon is the raw
// code the customer entered (may be empty). Pure + deterministic (unit-tested).
func (cm Commerce) Quote(subtotal int64, kind, coupon string) Breakdown {
	b := Breakdown{Subtotal: subtotal, TaxLabel: cm.TaxLabel, MinOrder: cm.MinOrder}
	if code := strings.ToUpper(strings.TrimSpace(coupon)); code != "" {
		c, ok := cm.findCoupon(code)
		switch {
		case !ok:
			b.CouponError = "Invalid coupon code"
		case subtotal < c.MinOrder:
			b.CouponError = fmt.Sprintf("Add ₹%d more to use this code", (c.MinOrder-subtotal)/100)
		default:
			disc := c.Amount
			if c.Percent > 0 {
				disc += int64(math.Round(float64(subtotal) * c.Percent / 100))
			}
			if disc > subtotal {
				disc = subtotal
			}
			b.Discount = disc
			b.CouponCode = c.Code
		}
	}
	taxedBase := subtotal - b.Discount
	if cm.TaxPercent > 0 {
		b.Tax = int64(math.Round(float64(taxedBase) * cm.TaxPercent / 100))
	}
	if kind == "order" && cm.DeliveryFee > 0 {
		if !(cm.FreeDeliveryOver > 0 && taxedBase >= cm.FreeDeliveryOver) {
			b.DeliveryFee = cm.DeliveryFee
		}
	}
	b.BelowMin = cm.MinOrder > 0 && subtotal < cm.MinOrder
	b.Total = taxedBase + b.Tax + b.DeliveryFee
	return b
}

// findCoupon returns the active coupon matching an already-uppercased code.
func (cm Commerce) findCoupon(code string) (Coupon, bool) {
	for _, c := range cm.Coupons {
		if c.Active && strings.ToUpper(c.Code) == code {
			return c, true
		}
	}
	return Coupon{}, false
}

// PublicView returns a copy of the config safe to send to anonymous storefront
// visitors: coupon definitions (codes + discounts) are stripped so they can't be
// scraped — a customer applies a code by name and the server validates it.
func (c Config) PublicView() Config {
	c.Commerce.Coupons = nil
	// The RAW custom-CSS source is editor-only (the box's lossless input); the public
	// storefront needs only the sanitized, rendered CustomCSS. Strip the raw so it never
	// leaves the CRM (leaner payload; the render field is the only one that's a sink).
	c.CustomCSSSource = ""
	return c
}

// normalise cleans the commerce config during Validate: clamps percents, drops
// blank/duplicate coupon codes, uppercases codes, and bounds the coupon count.
func (cm *Commerce) normalise() {
	if cm.DeliveryFee < 0 {
		cm.DeliveryFee = 0
	}
	if cm.FreeDeliveryOver < 0 {
		cm.FreeDeliveryOver = 0
	}
	if cm.MinOrder < 0 {
		cm.MinOrder = 0
	}
	if cm.TaxPercent < 0 {
		cm.TaxPercent = 0
	}
	if cm.TaxPercent > 100 {
		cm.TaxPercent = 100
	}
	cm.TaxLabel = trim(cm.TaxLabel, maxCTA)
	seen := map[string]bool{}
	kept := cm.Coupons[:0]
	for _, c := range cm.Coupons {
		c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
		if c.Code == "" || seen[c.Code] {
			continue
		}
		if c.Percent < 0 {
			c.Percent = 0
		}
		if c.Percent > 100 {
			c.Percent = 100
		}
		if c.Amount < 0 {
			c.Amount = 0
		}
		if c.MinOrder < 0 {
			c.MinOrder = 0
		}
		seen[c.Code] = true
		kept = append(kept, c)
		if len(kept) >= maxCoupons {
			break
		}
	}
	cm.Coupons = kept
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
	// ColorScheme names the Theme.Schemes entry (by id) this section renders with;
	// "" = the legacy literal colour path (today's exact render). Unknown ids are
	// cleared on validation, so a live section can never reference a deleted scheme.
	ColorScheme string `json:"color_scheme,omitempty"`
	Visible     bool   `json:"visible"`
	// Settings/Blocks carry the S4 section-library data (the new-type sections in
	// blocks.go/registry_sections.go + the additive hero extras). Legacy sections
	// leave BOTH nil → omitted → byte-identical stored bytes. New-type sections
	// validate their Settings via the registry (Setting.ValidateValue) and their
	// Blocks against the section's typed, max-counted block defs — see
	// normalizeSettingsMap / normalizeBlocks (blocks.go).
	Settings map[string]any `json:"settings,omitempty"`
	Blocks   []Block        `json:"blocks,omitempty"`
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

// SectionTypeKnown reports whether the renderer can draw this section type. The
// closed set is now the section registry (registry.go) — the single source of
// truth — so the validator drops anything else and a hallucinated section can
// never break a published site.
func SectionTypeKnown(t string) bool { return HasSectionType(t) }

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

	// Trim identity/SEO copy + normalise commerce + the design-system theme. Theme
	// normalise is a NO-OP when the v2 fields are absent (legacy configs), so a v1 site
	// stays byte-identical; when present it validates schemes/tokens + clamps contrast.
	c.Announcement = trim(c.Announcement, maxSubheading)
	c.Commerce.normalise()
	c.Theme.normalize()
	c.Business.Tagline = trim(c.Business.Tagline, maxTagline)
	c.Business.About = trim(c.Business.About, maxAbout)
	c.SEO.Title = trim(c.SEO.Title, maxSEOTitle)
	c.SEO.Description = trim(c.SEO.Description, maxSEODesc)
	if len(c.SEO.Keywords) > maxKeywords {
		c.SEO.Keywords = c.SEO.Keywords[:maxKeywords]
	}

	// validSchemes is computed once from the normalised theme and shared by EVERY
	// section list — Home, the S9 Pages, and the ProductTemplate — so a colour-scheme
	// ref can never point at a deleted scheme. NO-OP for legacy configs (no schemes ⇒
	// every color_scheme stays "").
	validSchemes := c.Theme.schemeIDSet()

	// Sanitise the Home sections. sanitizeSections is the ONE closed-set gate (registry)
	// + byte-identical field trimming + scheme-ref clearing shared by every section list
	// (proven by golden tests in upgrade_test.go). Home must keep ≥1 renderable section.
	c.Sections = sanitizeSections(c.Sections, validProductIDs, validSchemes)
	if len(c.Sections) == 0 {
		return fmt.Errorf("no renderable sections")
	}

	// S9 multi-page (additive): the shared product-page template + the standalone Pages.
	// A nil ProductTemplate and an empty Pages slice leave the config byte-identical, so
	// a legacy single-page site is untouched. Both reuse sanitizeSections for their
	// section lists — identical validation everywhere, no divergence.
	if c.ProductTemplate != nil {
		c.ProductTemplate.normalize(validProductIDs, validSchemes)
	}
	c.Pages = sanitizePages(c.Pages, validProductIDs, validSchemes)

	// S10 custom CSS: derive the RENDERED field from the RAW source — tokenize→scope→
	// re-serialize the merchant's input into a breakout-free, #ss-store-scoped stylesheet
	// (0 tokens, deterministic). CustomCSSSource (what the owner typed) is the source of
	// truth; CustomCSS is always its sanitized output, so the rendered field can NEVER hold
	// unsanitized bytes regardless of what a client sends. This is the SINGLE hook — it runs
	// on manual save, autosave, AI-assist, publish re-validate, and version restore, exactly
	// like safeColor/safeImageURL. Notes are discarded here (Validate stays silent +
	// idempotent); the editor surfaces them via POST /api/website/css/preview. A hard reject
	// (over the 50KB/rule/nesting caps) returns a friendly error, like the size-cap message.
	safe, _, err := SanitizeCSS(c.CustomCSSSource)
	if err != nil {
		return err
	}
	c.CustomCSS = safe

	// Size cap (§7.6): bound the stored JSON so a pathological draft can't bloat the
	// row or the render payload. Runs last, after normalisation.
	if raw, err := json.Marshal(c); err == nil && len(raw) > maxConfigBytes {
		return fmt.Errorf("website content is too large (%dKB, max %dKB) — please shorten it",
			len(raw)/1024, maxConfigBytes/1024)
	}
	return nil
}

// sanitizeSections is the single closed-set section pipeline shared by the Home
// sections, every S9 Page, and the ProductTemplate's appended sections: cap to
// maxSections, drop unknown/hallucinated types (registry gate), trim each to the
// historical caps + filter product ids (normalizeSection), then clear any
// color-scheme ref that doesn't name a real scheme. Because it wraps the exact same
// operations the pre-S9 Home path ran, legacy Home normalisation stays byte-identical
// (the golden tests are the tripwire). It reslices in place (the input backing array
// may be reused) — callers pass a slice they own.
func sanitizeSections(sections []Section, validProductIDs map[int64]bool, validSchemes map[string]bool) []Section {
	if len(sections) > maxSections {
		sections = sections[:maxSections]
	}
	clean := sections[:0]
	for _, s := range sections {
		if !normalizeSection(&s, validProductIDs) {
			continue // unknown section type → drop
		}
		clean = append(clean, s)
	}
	sections = clean
	for i := range sections {
		if sections[i].ColorScheme != "" && !validSchemes[sections[i].ColorScheme] {
			sections[i].ColorScheme = ""
		}
	}
	return sections
}

// normalizeSection trims a section's fields to the historical caps and filters its
// product ids, returning false when the type is unknown to the registry (the
// caller drops it). The trimming is byte-identical to the pre-registry validator —
// same operations, same constants — so legacy configs normalise unchanged; the
// registry supplies ONLY the closed known-type set. validProductIDs=nil skips the
// catalogue-existence filter (editing without the catalogue handy).
func normalizeSection(s *Section, validProductIDs map[int64]bool) bool {
	def, ok := SectionDefByType(s.Type)
	if !ok {
		return false // unknown section type → drop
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
	// v2 settings-map + typed blocks (S4 section library + hero extras). Both are
	// NO-OPs when absent — a legacy section has nil Settings/Blocks — so legacy
	// normalisation stays byte-identical (proven by the golden test).
	normalizeSettingsMap(s, def)
	normalizeBlocks(s, def)
	return true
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
