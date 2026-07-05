package website

// The S4 section-library block model (WEBSITE_V4_S4_SECTIONS_SPEC §0.1/§0.4/§10).
// New-type sections store their editable copy in a flat Settings map and their
// repeating rows in typed Blocks, validated against the registry (registry.go +
// registry_sections.go). This file owns the block/settings NORMALISERS; the type
// defs live in registry_sections.go. Everything here is a NO-OP for the legacy 7
// types (they carry nil Settings/Blocks), so legacy configs stay byte-identical.

import "strings"

// Block is one repeating row inside a new-type section (a price row, an hours line,
// a badge, a booking service, an offer card). Type names a registry BlockDef;
// Settings holds that row's values, validated against the block's settings. Mirrors
// PresetBlock so a registry preset drops straight into a live section.
type Block struct {
	Type     string         `json:"type"`
	Settings map[string]any `json:"settings,omitempty"`
}

// S4 section-library length caps (WEBSITE_V4_S4_SECTIONS_SPEC §0.4). Distinct names
// per field even where a value coincides with an existing cap — the semantics differ,
// and a future tweak to one must not silently move another.
const (
	maxRowName     = 60  // price-list row name
	maxRowDesc     = 120 // price-list row description
	maxPrice       = 24  // price label ("₹1,499" / "From ₹499")
	maxTerms       = 200 // trust-strip / offer terms line
	maxPrefill     = 300 // WhatsApp prefill message
	maxBadgeLabel  = 30  // custom trust badge / service / button label
	maxHoursText   = 40  // hours line ("10 AM-2 PM, 4-8 PM")
	maxServiceName = 40  // booking service chip name
	maxOfferTitle  = 60  // offer card title / price-list category title
	maxCode        = 24  // coupon/offer code
)

// S4 block max-counts (WEBSITE_V4_S4_SECTIONS_SPEC §0.4). Over-count blocks are
// truncated (never a rejected config). Rows are FLAT with an optional category_id
// (Shopify's flat block model), so the cap is total rows, not rows-per-category.
const (
	maxPriceCategories = 8
	maxPriceRows       = 96
	maxHoursRows       = 7
	maxBadges          = 6
	maxBookingServices = 12
	maxOfferCards      = 4
	minReviewCount     = 3
	maxReviewCount     = 12
)

// S6 section-library length caps (WEBSITE_V4_S6_SECTIONS_SPEC §0.2). Distinct names per
// field even where a value coincides with an existing cap — the semantics differ.
const (
	maxFAQQuestion  = 160 // faq item question
	maxFAQAnswer    = 600 // faq item answer
	maxColTitle     = 60  // multicolumn column title
	maxColText      = 200 // multicolumn column text
	maxTeamName     = 60  // team member name
	maxTeamRole     = 60  // team member role
	maxTeamBio      = 200 // team member bio
	maxCaption      = 200 // instagram / video / gallery-image caption
	maxCompareLabel = 24  // before-after before/after label pill
	maxIWTBody      = 600 // image-with-text body
)

// S6 block max-counts (WEBSITE_V4_S6_SECTIONS_SPEC §0.3). Over-count blocks are truncated,
// never rejected. maxColumns is the multicolumn cap; its min-2 floor is enforced by the
// `columns` select enum (offers 2|3|4) + the render-time clamp-to-block-count.
const (
	maxFAQItems      = 12
	maxColumns       = 4
	maxTeamMembers   = 12
	maxGalleryImages = 24
)

// normalizeSettingsMap validates each entry of a section's Settings map against the
// registry def, dropping unknown keys and coercing/clamping values (never rejecting
// the whole config — mirrors Commerce.normalise). Empty/nil is a no-op and the map
// is normalised back to nil so it stays omitted (legacy byte-identity).
func normalizeSettingsMap(s *Section, def SectionDef) {
	s.Settings = cleanSettings(def.setting, s.Settings)
}

// normalizeBlocks validates a section's Blocks against the registry: it drops
// unknown block types, truncates each type to its Max, validates every block's
// settings, and applies the per-section integrity drops (a price row must have a
// name; one hours row per day). Empty/nil is a no-op (legacy byte-identity).
func normalizeBlocks(s *Section, def SectionDef) {
	if len(s.Blocks) == 0 {
		s.Blocks = nil
		return
	}
	counts := map[string]int{}
	seenDay := map[string]bool{}
	clean := s.Blocks[:0]
	for _, b := range s.Blocks {
		bd, ok := def.blockDef(b.Type)
		if !ok {
			continue // unknown block type → drop
		}
		if bd.Max > 0 && counts[b.Type] >= bd.Max {
			continue // over the per-type cap → drop the overflow
		}
		set := cleanSettings(bd.setting, b.Settings)
		if !keepBlock(s.Type, b.Type, set, seenDay) {
			continue
		}
		counts[b.Type]++
		clean = append(clean, Block{Type: b.Type, Settings: set})
	}
	if len(clean) == 0 {
		s.Blocks = nil
		return
	}
	s.Blocks = clean
}

// cleanSettings validates a settings map against a lookup (a section's or a block's
// setting-by-id), keeping only known ids whose value passes ValidateValue. Returns
// nil for an empty result so the field stays omitted.
func cleanSettings(lookup func(string) (Setting, bool), in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	clean := make(map[string]any, len(in))
	for id, v := range in {
		st, ok := lookup(id)
		if !ok {
			continue // unknown setting → drop
		}
		cv, err := st.ValidateValue(v)
		if err != nil {
			continue // value failed its kind → drop (degrade gracefully)
		}
		clean[id] = cv
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

// keepBlock applies the per-section integrity rules the generic pass can't express:
// a price row with no name is dropped, and a hours-location row repeating a day is
// dropped (seenDay tracks days already kept). Returns true to keep the block.
func keepBlock(sectionType, blockType string, set map[string]any, seenDay map[string]bool) bool {
	switch {
	case sectionType == typePriceList && blockType == "row":
		return !emptyStr(set["name"]) // a price row must name what it prices
	case sectionType == typeHoursLocation && blockType == "hours":
		day, _ := set["day"].(string)
		if day == "" || seenDay[day] {
			return false // a hours row needs a valid day, and one row per day
		}
		seenDay[day] = true
	case sectionType == typeFAQ && blockType == "item":
		return !emptyStr(set["question"]) // a FAQ item must ask something (S6 §9)
	case sectionType == typeTeam && blockType == "member":
		return !emptyStr(set["name"]) // a team member must be named (S6 §9)
	}
	return true
}

// emptyStr reports whether v is absent or a blank string (values are pre-trimmed by
// ValidateValue, so a whitespace-only name has already collapsed to "").
func emptyStr(v any) bool {
	s, _ := v.(string)
	return strings.TrimSpace(s) == ""
}
