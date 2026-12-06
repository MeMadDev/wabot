package website

import (
	"strings"
	"testing"
)

func TestValidate_DropsUnknownSectionsAndBadProductIDs(t *testing.T) {
	cfg := Config{
		Template: "classic-store",
		Business: Business{Name: "Glow Salon"},
		Sections: []Section{
			{Type: "hero", Heading: "Welcome"},
			{Type: "bogus", Heading: "should be dropped"},
			{Type: "services", ProductIDs: []int64{1, 99}}, // 99 not in catalogue
		},
	}
	valid := map[int64]bool{1: true}
	if err := cfg.Validate(TemplateExists, valid); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if len(cfg.Sections) != 2 {
		t.Fatalf("expected unknown section dropped, got %d sections", len(cfg.Sections))
	}
	for _, s := range cfg.Sections {
		if s.Type == "bogus" {
			t.Error("unknown section type survived validation")
		}
		if s.Type == "services" {
			if len(s.ProductIDs) != 1 || s.ProductIDs[0] != 1 {
				t.Errorf("expected only valid product id kept, got %v", s.ProductIDs)
			}
		}
	}
}

func TestValidate_RejectsUnknownTemplateAndEmptyName(t *testing.T) {
	cfg := Config{Template: "nope", Business: Business{Name: "X"},
		Sections: []Section{{Type: "hero"}}}
	if err := cfg.Validate(TemplateExists, nil); err == nil {
		t.Error("expected error for unknown template")
	}
	cfg2 := Config{Template: "classic-store", Sections: []Section{{Type: "hero"}}}
	if err := cfg2.Validate(TemplateExists, nil); err == nil {
		t.Error("expected error for empty business name")
	}
}

func TestValidate_RejectsNoRenderableSections(t *testing.T) {
	cfg := Config{Template: "classic-store", Business: Business{Name: "X"},
		Sections: []Section{{Type: "unknown"}}}
	if err := cfg.Validate(TemplateExists, nil); err == nil {
		t.Error("expected error when all sections are unknown")
	}
}

func TestValidate_TrimsOverLengthCopy(t *testing.T) {
	long := strings.Repeat("a", maxHeading+50)
	cfg := Config{Template: "classic-store", Business: Business{Name: "X"},
		Sections: []Section{{Type: "hero", Heading: long}}}
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got := len([]rune(cfg.Sections[0].Heading)); got > maxHeading {
		t.Errorf("heading not trimmed: %d runes", got)
	}
}

func TestTemplatesAndThemesExist(t *testing.T) {
	if len(Templates) < 3 {
		t.Errorf("want >=3 templates (D7), got %d", len(Templates))
	}
	for _, tm := range Templates {
		if !TemplateExists(tm.ID) {
			t.Errorf("TemplateExists(%q) = false", tm.ID)
		}
		if len(tm.Sections) == 0 {
			t.Errorf("template %q has no default sections", tm.ID)
		}
	}
	if _, ok := ThemeByPreset("warm-rose"); !ok {
		t.Error("expected warm-rose preset to resolve")
	}
	if _, ok := ThemeByPreset("does-not-exist"); ok {
		t.Error("unknown preset should not resolve")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Glow Salon":            "glow-salon",
		"  Priya's Boutique!! ": "priya-s-boutique",
		"Café Déli":             "caf-d-li",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidSlug(t *testing.T) {
	cases := map[string]bool{
		"glow-salon": true,
		"abc":        true,
		"a":          false, // too short
		"ab":         false, // too short (needs >=3)
		"-lead":      false,
		"trail-":     false,
		"UPPER":      false,
		"admin":      false, // reserved
		"www":        false, // reserved
		"pets":       false, // reserved: pet shop CRM host
		"clinic":     false, // reserved: clinic CRM host
		"good123":    true,
	}
	for in, want := range cases {
		if got := ValidSlug(in); got != want {
			t.Errorf("ValidSlug(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestResolveThemeFillsFromPreset(t *testing.T) {
	got := resolveTheme(Theme{Preset: "emerald-fresh"})
	if got.Primary == "" || got.Accent == "" || got.Font == "" {
		t.Errorf("resolveTheme did not fill from preset: %+v", got)
	}
}

func TestParsePlan_StripsFences(t *testing.T) {
	raw := "```json\n{\"business\":{\"name\":\"Glow\"},\"sections\":[{\"type\":\"hero\"}]}\n```"
	plan, err := parsePlan(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if plan.Business.Name != "Glow" || len(plan.Sections) != 1 {
		t.Errorf("unexpected parse result: %+v", plan)
	}
	if _, err := parsePlan("{\"sections\":[]}"); err == nil {
		t.Error("expected an error for a plan with no sections")
	}
}
