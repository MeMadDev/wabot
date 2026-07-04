package website

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The S4 block model is the new validation surface: settings-map + typed blocks, the
// two new setting kinds (date, embed_url), and the per-section integrity drops. These
// tests are the contract guard — a regression here ships a broken or unsafe section.

// cfgWith builds a minimal valid config carrying one section, for exercising the
// registry-driven normalisation of the S4 types.
func cfgWith(s Section) Config {
	return Config{Template: "classic-store", Business: Business{Name: "X"}, Sections: []Section{s}}
}

func TestValidateValue_EmbedURL_AllowList(t *testing.T) {
	st := Setting{ID: "map_embed", Kind: KindEmbedURL, AllowHosts: googleMapsEmbedHosts}
	cases := []struct{ in, want string }{
		{"https://www.google.com/maps/embed?pb=!1m18", "https://www.google.com/maps/embed?pb=!1m18"}, // host + /maps ✓
		{"https://maps.google.com/maps?q=jaipur", "https://maps.google.com/maps?q=jaipur"},           // host + canonical /maps ✓
		{"https://www.google.com/maps", "https://www.google.com/maps"},                               // bare canonical /maps ✓
		{"https://www.google.com/search?q=evil", ""},                                                 // Google host but NOT /maps → drop
		{"http://www.google.com/maps/embed", ""},                                                     // not https → drop
		{"https://evil.com/maps/embed", ""},                                                          // host not allow-listed → drop
		{"https://www.google.com.evil.com/maps", ""},                                                 // look-alike host → drop
		{"https://maps.google.com.evil.com/maps", ""},                                                // suffix-injection host → drop
		// HIGH-1 traversal / boundary bypasses — the browser renormalizes these INSIDE the
		// iframe to Google's /url open redirect (attacker content). All must drop.
		{"https://www.google.com/maps/../url?q=https://evil.com", ""}, // ".." collapses to /url → drop
		{"https://www.google.com/maps/..%2furl", ""},                  // %2f-encoded slash traversal → drop
		{"https://www.google.com/maps/%2e%2e/url", ""},                // %2e-encoded dot traversal → drop
		{`https://www.google.com/maps/..\url?q=https://evil.com`, ""}, // raw backslash → browser folds \→/ → drop
		{`https://www.google.com/maps/\../url`, ""},                   // leading backslash traversal → drop
		{"https://www.google.com/maps/..%5curl", ""},                  // %5c-encoded backslash traversal → drop
		{"https://www.google.com/maps/%09../url", ""},                 // tab (browser strips) → drop via char allowlist
		{"https://www.google.com/maps/%0a../url", ""},                 // newline (browser strips) → drop
		{"https://www.google.com/maps/embed%2f../url", ""},            // any %-encoding in the path → drop
		{"https://www.google.com/mapsevil", ""},                       // bare-prefix, not a boundary → drop
		{"https://www.google.com/notmaps", ""},                        // not a Maps path → drop
		{"javascript:alert(1)", ""},                                   // bad scheme/host → drop
		{"not a url", ""},                                             // unparseable / no host → drop
		{"", ""},                                                      // empty stays empty
	}
	for _, c := range cases {
		got, err := st.ValidateValue(c.in)
		if err != nil {
			t.Errorf("embed_url(%q) unexpected err: %v", c.in, err)
			continue
		}
		if got.(string) != c.want {
			t.Errorf("embed_url(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Non-string is rejected (a type error, not a silent drop).
	if _, err := st.ValidateValue(42); err == nil {
		t.Error("embed_url should reject a non-string value")
	}
	// No allow-list ⇒ everything is dropped (safe default — the cage is closed).
	bare := Setting{ID: "e", Kind: KindEmbedURL}
	if got, _ := bare.ValidateValue("https://www.google.com/maps/embed"); got.(string) != "" {
		t.Errorf("embed_url with no allow-list must drop everything, got %q", got)
	}
}

func TestValidateValue_Date(t *testing.T) {
	st := Setting{ID: "end_date", Kind: KindDate}
	want := map[string]string{
		"2026-12-31":     "2026-12-31",
		"  2026-01-05  ": "2026-01-05", // trimmed
		"":               "",
		"not-a-date":     "",
		"31-12-2026":     "", // wrong layout
		"2026-13-40":     "", // impossible month/day
	}
	for in, exp := range want {
		got, err := st.ValidateValue(in)
		if err != nil {
			t.Errorf("date(%q) unexpected err: %v", in, err)
			continue
		}
		if got.(string) != exp {
			t.Errorf("date(%q) = %q, want %q", in, got, exp)
		}
	}
	if _, err := st.ValidateValue(true); err == nil {
		t.Error("date should reject a non-string value")
	}
}

func TestValidate_NewSection_SettingsAndBlocks(t *testing.T) {
	cfg := cfgWith(Section{
		Type: typePriceList,
		Settings: map[string]any{
			"heading": "Menu",
			"layout":  "two-col",
			"nope":    "dropme", // unknown setting → dropped
			"bad_sel": "x",      // (unknown setting) → dropped
		},
		Blocks: []Block{
			{Type: "row", Settings: map[string]any{"name": "Haircut", "price": "₹499", "from": true}},
			{Type: "row", Settings: map[string]any{"price": "₹999"}}, // no name → dropped
			{Type: "row", Settings: map[string]any{"name": "   "}},   // whitespace name → dropped
			{Type: "ghost", Settings: map[string]any{"x": "y"}},      // unknown block type → dropped
		},
	})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate: %v", err)
	}
	s := cfg.Sections[0]
	if _, ok := s.Settings["nope"]; ok {
		t.Error("unknown setting should be dropped")
	}
	if s.Settings["layout"] != "two-col" || s.Settings["heading"] != "Menu" {
		t.Errorf("known settings not kept: %+v", s.Settings)
	}
	if len(s.Blocks) != 1 {
		t.Fatalf("want only the named row kept, got %d blocks: %+v", len(s.Blocks), s.Blocks)
	}
	if s.Blocks[0].Settings["name"] != "Haircut" || s.Blocks[0].Settings["from"] != true {
		t.Errorf("row settings wrong: %+v", s.Blocks[0].Settings)
	}
}

func TestValidate_NewSection_BlockCapTruncates(t *testing.T) {
	var badges []Block
	for i := 0; i < maxBadges+3; i++ {
		badges = append(badges, Block{Type: "badge", Settings: map[string]any{"kind": "upi"}})
	}
	cfg := cfgWith(Section{Type: typeTrustStrip, Blocks: badges})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if got := len(cfg.Sections[0].Blocks); got != maxBadges {
		t.Errorf("badge blocks not truncated to %d, got %d", maxBadges, got)
	}
}

func TestValidate_HoursLocation_DayUniqueness(t *testing.T) {
	cfg := cfgWith(Section{Type: typeHoursLocation, Blocks: []Block{
		{Type: "hours", Settings: map[string]any{"day": "mon", "hours": "10-8"}},
		{Type: "hours", Settings: map[string]any{"day": "mon", "hours": "9-5"}}, // dup day → dropped
		{Type: "hours", Settings: map[string]any{"day": "tue", "hours": "10-8"}},
		{Type: "hours", Settings: map[string]any{"day": "zzz", "hours": "x"}}, // invalid day → dropped (select)
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	got := cfg.Sections[0].Blocks
	if len(got) != 2 {
		t.Fatalf("want 2 rows (mon, tue), got %d: %+v", len(got), got)
	}
	if got[0].Settings["day"] != "mon" || got[0].Settings["hours"] != "10-8" {
		t.Errorf("first kept row should be the original mon: %+v", got[0].Settings)
	}
	if got[1].Settings["day"] != "tue" {
		t.Errorf("second kept row should be tue: %+v", got[1].Settings)
	}
}

func TestValidate_HoursLocation_MapEmbedCaged(t *testing.T) {
	cfg := cfgWith(Section{Type: typeHoursLocation, Settings: map[string]any{
		"map_embed": "https://evil.example/maps/embed", // not allow-listed → dropped to ""
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	// The invalid embed collapses to "", so cleanSettings drops the whole (now-empty) map.
	if s := cfg.Sections[0]; s.Settings["map_embed"] != nil && s.Settings["map_embed"] != "" {
		t.Errorf("unsafe map_embed must be caged, got %v", s.Settings["map_embed"])
	}
	// A real Google-Maps embed survives.
	ok := cfgWith(Section{Type: typeHoursLocation, Settings: map[string]any{
		"map_embed": "https://www.google.com/maps/embed?pb=xyz",
	}})
	if err := ok.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if ok.Sections[0].Settings["map_embed"] != "https://www.google.com/maps/embed?pb=xyz" {
		t.Errorf("valid map_embed dropped: %+v", ok.Sections[0].Settings)
	}
}

func TestValidate_HeroExtras_AdditiveAndClamped(t *testing.T) {
	cfg := cfgWith(Section{Type: "hero", Heading: "Hi", Image: "https://cdn.test/h.jpg", Settings: map[string]any{
		"layout":        "split",
		"overlay":       float64(200), // clamps to max 70
		"content_align": "left",
		"badlayout":     "not-an-option", // (unknown key) dropped
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	s := cfg.Sections[0]
	if s.Heading != "Hi" || s.Image != "https://cdn.test/h.jpg" {
		t.Errorf("legacy flat hero fields must survive: heading=%q image=%q", s.Heading, s.Image)
	}
	if s.Settings["layout"] != "split" || s.Settings["content_align"] != "left" {
		t.Errorf("hero extras not kept: %+v", s.Settings)
	}
	if s.Settings["overlay"].(float64) != 70 {
		t.Errorf("overlay not clamped to 70, got %v", s.Settings["overlay"])
	}
	if _, ok := s.Settings["badlayout"]; ok {
		t.Error("unknown hero setting should be dropped")
	}
	// An invalid select value is dropped (not stored).
	bad := cfgWith(Section{Type: "hero", Heading: "Hi", Settings: map[string]any{"layout": "bogus"}})
	_ = bad.Validate(TemplateExists, nil)
	if _, ok := bad.Sections[0].Settings["layout"]; ok {
		t.Error("invalid hero layout value should be dropped")
	}
}

func TestValidate_LegacySection_NoSettingsBlocksSideEffect(t *testing.T) {
	// A legacy section with nil Settings/Blocks stays nil after validate (byte-identity):
	// the S4 normalisers must be pure no-ops for legacy content.
	cfg := cfgWith(Section{Type: "about", Heading: "About", Body: "Story", Visible: true})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if s := cfg.Sections[0]; s.Settings != nil || s.Blocks != nil {
		t.Errorf("legacy section gained Settings/Blocks: settings=%v blocks=%v", s.Settings, s.Blocks)
	}
}

func TestThemeNormalize_WhatsAppFloat(t *testing.T) {
	tm := Theme{
		WhatsAppFloat:      true,
		WhatsAppFloatColor: "rainbow", // not in the enum → falls back to whatsapp
		WhatsAppFloatLabel: strings.Repeat("x", 50),
		WhatsAppFloatText:  "  Hi there  ",
	}
	tm.normalize()
	if tm.WhatsAppFloatColor != "whatsapp" {
		t.Errorf("bad float colour should fall back to whatsapp, got %q", tm.WhatsAppFloatColor)
	}
	if utf8.RuneCountInString(tm.WhatsAppFloatLabel) != maxBadgeLabel {
		t.Errorf("float label not clamped to %d, got %d", maxBadgeLabel, utf8.RuneCountInString(tm.WhatsAppFloatLabel))
	}
	if tm.WhatsAppFloatText != "Hi there" {
		t.Errorf("float text not trimmed, got %q", tm.WhatsAppFloatText)
	}
	// A legacy theme (all float fields off) stays entirely off after normalise.
	var z Theme
	z.normalize()
	if z.WhatsAppFloat || z.WhatsAppFloatColor != "" || z.WhatsAppFloatText != "" || z.WhatsAppFloatLabel != "" {
		t.Error("legacy theme float fields must stay off (freeze-safe)")
	}
}

func TestS4Registry_TypesRegistered(t *testing.T) {
	newTypes := []string{typePriceList, typeGoogleReviews, typeHoursLocation, typeTrustStrip, typeWhatsAppBanner, typeBookingCTA, typeOfferFestival}
	for _, typ := range newTypes {
		d, ok := SectionDefByType(typ)
		if !ok {
			t.Errorf("S4 type %q not registered", typ)
			continue
		}
		if d.Legacy {
			t.Errorf("S4 type %q must NOT be flagged Legacy", typ)
		}
		if len(d.Presets) == 0 {
			t.Errorf("S4 type %q needs a preset (add-section contract)", typ)
		}
		// Every section (S4 included) inherits the color_scheme picker (init append).
		if _, ok := d.setting("color_scheme"); !ok {
			t.Errorf("S4 type %q missing the inherited color_scheme setting", typ)
		}
	}
}

func TestLabelize(t *testing.T) {
	for in, want := range map[string]string{
		"two-col":         "Two col",
		"show_ended":      "Show ended",
		"secure_checkout": "Secure checkout",
		"mon":             "Mon",
		"":                "",
	} {
		if got := labelize(in); got != want {
			t.Errorf("labelize(%q) = %q, want %q", in, got, want)
		}
	}
}
