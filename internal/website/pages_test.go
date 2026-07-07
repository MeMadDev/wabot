package website

import (
	"encoding/json"
	"strings"
	"testing"
)

// --- product handles ---

func TestProductHandle_RoundTripAndRenameSafe(t *testing.T) {
	cases := []struct {
		name string
		id   int64
		want string
	}{
		{"Blue Cotton Shirt", 42, "blue-cotton-shirt-42"},
		{"Café Latté", 7, "caf-latt-7"},   // Slugify strips (does not transliterate) accents
		{"Widget 2", 100, "widget-2-100"}, // a name ending in a number keeps it in the prefix
		{"!!!", 9, "9"},                   // slugifies to nothing → bare id
		{"2", 5, "2-5"},
	}
	for _, c := range cases {
		got := ProductHandle(c.name, c.id)
		if got != c.want {
			t.Errorf("ProductHandle(%q,%d) = %q, want %q", c.name, c.id, got, c.want)
		}
		id, ok := ParseProductHandle(got)
		if !ok || id != c.id {
			t.Errorf("ParseProductHandle(%q) = (%d,%v), want (%d,true)", got, id, ok, c.id)
		}
	}
	// Rename-safe: a DIFFERENT slug prefix with the same trailing id resolves the same
	// product — so an old indexed URL never 404s after a rename.
	if id, ok := ParseProductHandle("red-linen-shirt-42"); !ok || id != 42 {
		t.Errorf("rename-safe resolve = (%d,%v), want (42,true)", id, ok)
	}
}

func TestParseProductHandle_BadHandles(t *testing.T) {
	for _, h := range []string{"", "no-id-here", "blue-shirt-", "blue-shirt-0", "shirt-abc", "-"} {
		if id, ok := ParseProductHandle(h); ok {
			t.Errorf("ParseProductHandle(%q) = (%d,true), want not-found", h, id)
		}
	}
	// Surrounding whitespace is trimmed, then a valid handle resolves.
	if id, ok := ParseProductHandle("  gift-box-3  "); !ok || id != 3 {
		t.Errorf("ParseProductHandle(trimmed) = (%d,%v), want (3,true)", id, ok)
	}
}

// --- page slugs ---

func TestValidPageSlug(t *testing.T) {
	valid := []string{"about", "contact", "refund-policy", "us", "a", "shipping-2026", "faq"}
	for _, s := range valid {
		if !ValidPageSlug(s) {
			t.Errorf("ValidPageSlug(%q) = false, want true", s)
		}
	}
	invalid := []string{
		"p", "cart", "account", "checkout", "storefront", "api", "policies", "", // reserved / empty
		"-abc", "abc-", "--", "a b", "Ab", "a_b", // malformed
		strings.Repeat("x", 41), // over 40 chars
	}
	for _, s := range invalid {
		if ValidPageSlug(s) {
			t.Errorf("ValidPageSlug(%q) = true, want false", s)
		}
	}
}

// --- sanitizePages ---

func TestSanitizePages(t *testing.T) {
	validIDs := map[int64]bool{1: true, 2: true}
	about := Section{Type: "about", Heading: "Hi", Body: "hello", Visible: true}
	pages := []Page{
		{Title: "About Us", Sections: []Section{about}},        // derived handle → "about-us"
		{Handle: "cart", Sections: []Section{about}},           // reserved → drop
		{Handle: "about-us", Sections: []Section{about}},       // duplicate of the derived handle → drop
		{Handle: "gone", Sections: []Section{{Type: "bogus"}}}, // unknown section → 0 renderable → drop
		{Handle: "Messy Handle!", Sections: []Section{about}},  // salvaged via Slugify → "messy-handle"
		{Handle: "policy", Kind: "policy", Sections: []Section{about}},
	}
	got := sanitizePages(pages, validIDs, map[string]bool{})
	var handles []string
	for _, p := range got {
		handles = append(handles, p.Handle)
	}
	want := []string{"about-us", "messy-handle", "policy"}
	if strings.Join(handles, ",") != strings.Join(want, ",") {
		t.Fatalf("handles = %v, want %v", handles, want)
	}
	// Kind normalises: default "page", explicit "policy" preserved.
	if got[0].Kind != PageKindPage {
		t.Errorf("default kind = %q, want %q", got[0].Kind, PageKindPage)
	}
	if got[2].Kind != PageKindPolicy {
		t.Errorf("policy kind = %q, want %q", got[2].Kind, PageKindPolicy)
	}
	// nil in → nil out (byte-identity for a legacy config).
	if sanitizePages(nil, validIDs, nil) != nil {
		t.Error("sanitizePages(nil) must return nil")
	}
}

func TestSanitizePages_CapsCountAndSEO(t *testing.T) {
	about := Section{Type: "about", Heading: "Hi", Visible: true}
	var pages []Page
	for i := 0; i < maxPages+5; i++ {
		pages = append(pages, Page{Handle: "page-" + string(rune('a'+i)), Sections: []Section{about}})
	}
	got := sanitizePages(pages, nil, nil)
	if len(got) != maxPages {
		t.Fatalf("len = %d, want maxPages=%d", len(got), maxPages)
	}
	// Per-page SEO is trimmed to the shared caps.
	long := strings.Repeat("x", maxSEOTitle+50)
	one := sanitizePages([]Page{{Handle: "seo", Sections: []Section{about}, SEO: SEO{Title: long}}}, nil, nil)
	if len(one) != 1 || len([]rune(one[0].SEO.Title)) != maxSEOTitle {
		t.Fatalf("page SEO title not trimmed to %d", maxSEOTitle)
	}
}

// --- ProductTemplate ---

func TestProductTemplate_ResolvedDefaults(t *testing.T) {
	// nil pointer → the built-in defaults (related + reviews ON).
	def := Config{}.ResolvedProductTemplate()
	if !def.ShowRelated || !def.ShowReviews {
		t.Error("nil template must resolve to related+reviews ON")
	}
	if def.RelatedHeading != defaultRelatedHeading {
		t.Errorf("default heading = %q", def.RelatedHeading)
	}
	if strings.Join(def.Trust, ",") != strings.Join(defaultProductTrust, ",") {
		t.Errorf("default trust = %v", def.Trust)
	}
	// An explicit OFF is honoured (the whole reason for the pointer tri-state).
	off := Config{ProductTemplate: &ProductTemplate{ShowRelated: false, ShowReviews: false}}
	if got := off.ResolvedProductTemplate(); got.ShowRelated || got.ShowReviews {
		t.Error("explicit OFF must be preserved, not read as default")
	}
}

func TestProductTemplate_Normalize(t *testing.T) {
	pt := &ProductTemplate{
		RelatedHeading:  strings.Repeat("h", maxHeading+20),
		SEOTitlePattern: strings.Repeat("t", maxSEOTitle+20),
		Trust:           []string{"secure", "WHATSAPP", "bogus", "secure"}, // dupe + unknown + case
		Sections: []Section{
			{Type: "services", Heading: "More", ProductIDs: []int64{1, 999}, Visible: true},
			{Type: "totally-unknown"}, // dropped
		},
	}
	pt.normalize(map[int64]bool{1: true}, map[string]bool{})
	if len([]rune(pt.RelatedHeading)) != maxHeading {
		t.Errorf("heading not capped: %d", len([]rune(pt.RelatedHeading)))
	}
	if len([]rune(pt.SEOTitlePattern)) != maxSEOTitle {
		t.Errorf("pattern not capped: %d", len([]rune(pt.SEOTitlePattern)))
	}
	if strings.Join(pt.Trust, ",") != "secure,whatsapp" {
		t.Errorf("trust filter = %v, want [secure whatsapp]", pt.Trust)
	}
	if len(pt.Sections) != 1 || pt.Sections[0].Type != "services" {
		t.Fatalf("appended sections not sanitized: %+v", pt.Sections)
	}
	if len(pt.Sections[0].ProductIDs) != 1 || pt.Sections[0].ProductIDs[0] != 1 {
		t.Errorf("appended section product ids not filtered: %v", pt.Sections[0].ProductIDs)
	}
}

func TestSubstituteProductTitle(t *testing.T) {
	if got := SubstituteProductTitle("{product} — {store}", "Silk Scarf", "Glow"); got != "Silk Scarf — Glow" {
		t.Errorf("substitution = %q", got)
	}
	if got := SubstituteProductTitle("", "P", "S"); got != "" {
		t.Errorf("empty pattern must yield empty, got %q", got)
	}
	// Only the two known tokens are substituted — nothing else is templated.
	if got := SubstituteProductTitle("{product} {unknown}", "P", "S"); got != "P {unknown}" {
		t.Errorf("unexpected token handling: %q", got)
	}
}

// --- rich-text section ---

func TestRichTextSection_ValidatesAndCapsBody(t *testing.T) {
	if !HasSectionType(typeRichText) {
		t.Fatal("rich-text not registered")
	}
	long := strings.Repeat("a", maxRichBody+500)
	s := Section{Type: typeRichText, Visible: true, Settings: map[string]any{
		"heading": "Refund Policy", "body": long, "width": "wide", "align": "center",
	}}
	if !normalizeSection(&s, nil) {
		t.Fatal("rich-text section dropped")
	}
	body, _ := s.Settings["body"].(string)
	if len([]rune(body)) != maxRichBody {
		t.Errorf("rich-text body not capped to %d, got %d", maxRichBody, len([]rune(body)))
	}
	if s.Settings["width"] != "wide" || s.Settings["align"] != "center" {
		t.Errorf("rich-text width/align lost: %+v", s.Settings)
	}
}

// --- page presets ---

func TestPagePresets_AllValidAndSurvive(t *testing.T) {
	presets := PagePresets()
	if len(presets) != 6 {
		t.Fatalf("want 6 page presets, got %d", len(presets))
	}
	for _, pp := range presets {
		if !ValidPageSlug(pp.Handle) {
			t.Errorf("preset %q has invalid handle %q", pp.ID, pp.Handle)
		}
		// Every preset page must survive Validate with at least one renderable section
		// (never seed an empty page).
		kept := sanitizePages([]Page{{
			Handle: pp.Handle, Title: pp.Title, Kind: pp.Kind, Nav: pp.Nav, Sections: pp.Sections,
		}}, nil, map[string]bool{})
		if len(kept) != 1 {
			t.Errorf("preset %q dropped by sanitizePages", pp.ID)
			continue
		}
		if len(kept[0].Sections) == 0 {
			t.Errorf("preset %q has no renderable sections", pp.ID)
		}
	}
	// The four policy presets are kind=policy, single rich-text.
	policies := 0
	for _, pp := range presets {
		if pp.Kind == PageKindPolicy {
			policies++
			if len(pp.Sections) != 1 || pp.Sections[0].Type != typeRichText {
				t.Errorf("policy preset %q is not a single rich-text section", pp.ID)
			}
		}
	}
	if policies != 4 {
		t.Errorf("want 4 policy presets, got %d", policies)
	}
}

// --- Config round-trip with pages ---

// pagesFixture is v1Fixture + S9 pages + a product template, for the round-trip test.
func pagesFixture() Config {
	c := v1Fixture()
	c.Pages = []Page{
		{Title: "About Us", Kind: "page", Nav: PageNav{InHeader: true, Order: 1},
			Sections: []Section{{Type: "about", Heading: "Our story", Body: "We started small.", Visible: true}},
			SEO:      SEO{Title: "About — Glow", Description: "Who we are."}},
		{Handle: "refund-policy", Title: "Returns & Refunds", Kind: "policy", Nav: PageNav{InFooter: true},
			Sections: []Section{{Type: typeRichText, Visible: true, Settings: map[string]any{
				"heading": "Returns & Refunds", "body": "7-day returns.", "width": "narrow", "align": "left"}}}},
	}
	c.ProductTemplate = &ProductTemplate{
		ShowRelated: true, RelatedHeading: "You may also like", ShowReviews: true,
		Trust:           []string{"secure", "whatsapp", "delivery"},
		SEOTitlePattern: "{product} — Glow",
		Sections:        []Section{{Type: "services", Heading: "More", ProductIDs: []int64{1, 2}, Visible: true}},
	}
	return c
}

func TestValidate_WithPages_RoundTripStable(t *testing.T) {
	cfg := pagesFixture()
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatalf("pages fixture failed validation: %v", err)
	}
	if len(cfg.Pages) != 2 {
		t.Fatalf("want 2 pages after validate, got %d", len(cfg.Pages))
	}
	if cfg.Pages[0].Handle != "about-us" {
		t.Errorf("derived handle = %q, want about-us", cfg.Pages[0].Handle)
	}
	// Marshal → unmarshal → re-validate → marshal must be byte-stable (idempotent shape).
	m1, _ := json.Marshal(cfg)
	var back Config
	if err := json.Unmarshal(m1, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatalf("re-validate failed: %v", err)
	}
	m2, _ := json.Marshal(back)
	if string(m1) != string(m2) {
		t.Errorf("config with pages is not round-trip stable:\n m1=%s\n m2=%s", m1, m2)
	}
}

// TestValidate_LegacyNoPages_ByteIdentity is a direct tripwire (complementing the golden):
// a legacy config carries NO "pages" and NO "product_template" keys after validate, so the
// two new fields never touch a single-page site's stored bytes.
func TestValidate_LegacyNoPages_ByteIdentity(t *testing.T) {
	cfg := v1Fixture()
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(cfg)
	for _, key := range []string{`"pages"`, `"product_template"`} {
		if strings.Contains(string(raw), key) {
			t.Errorf("legacy config must not emit %s (byte-identity broken): %s", key, raw)
		}
	}
}
