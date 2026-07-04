package website

import (
	"math"
	"testing"
)

func TestContrastRatio_KnownPairs(t *testing.T) {
	// Black on white = 21:1 (the maximum).
	if r := contrastRatio("#000000", "#ffffff"); math.Abs(r-21) > 0.05 {
		t.Errorf("black/white contrast = %.3f, want ~21", r)
	}
	// Identical colours = 1:1.
	if r := contrastRatio("#777777", "#777777"); math.Abs(r-1) > 0.001 {
		t.Errorf("same-colour contrast = %.3f, want 1", r)
	}
	// Symmetric in its arguments.
	if contrastRatio("#111827", "#ffffff") != contrastRatio("#ffffff", "#111827") {
		t.Error("contrast should be symmetric")
	}
	// Shorthand #rgb parses like #rrggbb.
	if r := contrastRatio("#000", "#fff"); math.Abs(r-21) > 0.05 {
		t.Errorf("shorthand black/white = %.3f, want ~21", r)
	}
	// The exact case the on_button role exists for: white on gold FAILS, dark PASSES.
	if r := contrastRatio("#ffffff", "#eab308"); r >= contrastAA {
		t.Errorf("white on gold should FAIL AA, got %.3f", r)
	}
	if r := contrastRatio("#111827", "#eab308"); r < contrastAA {
		t.Errorf("near-black on gold should PASS AA, got %.3f", r)
	}
	// Unparseable (rgba/named) → 0, which callers treat as "fails".
	if r := contrastRatio("rgba(0,0,0,0.1)", "#ffffff"); r != 0 {
		t.Errorf("unparseable colour should yield 0, got %.3f", r)
	}
}

func TestSynthesizeDefaultScheme_SpecValues(t *testing.T) {
	got := synthesizeDefaultScheme(Theme{Primary: "#b45309", Accent: "#f59e0b"})
	want := Scheme{ID: "scheme-1", Label: "Default", Background: "#ffffff", Heading: "#111827",
		Text: "#4b5563", Button: "#b45309", OnButton: "#ffffff", Accent: "#f59e0b", Border: "#ececec"}
	if got != want {
		t.Errorf("Default scheme = %+v, want %+v", got, want)
	}
	// Empty primary/accent fall back to the renderer defaults (never blank).
	if s := synthesizeDefaultScheme(Theme{}); s.Button != defaultPrimary || s.Accent != defaultAccent {
		t.Errorf("empty theme should use renderer defaults, got button=%s accent=%s", s.Button, s.Accent)
	}
}

func TestSynthesizeTheme_IdempotentAndPreset(t *testing.T) {
	// Preset-only theme: the scheme's button derives the preset's primary (resolveTheme).
	got := synthesizeTheme(Theme{Preset: "emerald-fresh"})
	base, _ := ThemeByPreset("emerald-fresh")
	if len(got.Schemes) != 1 || got.Schemes[0].Button != base.Primary {
		t.Errorf("preset-only synthesis wrong: %+v (want button %s)", got.Schemes, base.Primary)
	}
	// The legacy anchor fields are NOT mutated (primary stays empty on a preset-only theme).
	if got.Primary != "" {
		t.Errorf("synthesizeTheme must not mutate legacy primary, got %q", got.Primary)
	}
	// Idempotent: a theme that already has schemes is untouched.
	twice := synthesizeTheme(got)
	if len(twice.Schemes) != 1 {
		t.Errorf("synthesizeTheme not idempotent: %d schemes", len(twice.Schemes))
	}
}

func TestNormalizeSchemes_IDsAndContrastClamp(t *testing.T) {
	in := []Scheme{
		{Label: "", Background: "#ffffff", Text: "#000000", Button: "#000000", OnButton: "#ffffff"},   // → scheme-1 "Default"
		{ID: "bogus", Background: "#ffffff", Text: "#ffffff", Button: "#eab308", OnButton: "#ffffff"}, // bad id + failing contrasts
	}
	out := normalizeSchemes(in)
	if out[0].ID != "scheme-1" || out[0].Label != "Default" {
		t.Errorf("scheme[0] must be Default/scheme-1, got %s/%s", out[0].ID, out[0].Label)
	}
	if out[1].ID != "scheme-2" {
		t.Errorf("invalid id should be reassigned to scheme-2, got %s", out[1].ID)
	}
	if contrastRatio(out[1].Text, out[1].Background) < contrastAA {
		t.Errorf("text/background not clamped to AA: %.2f", contrastRatio(out[1].Text, out[1].Background))
	}
	if contrastRatio(out[1].OnButton, out[1].Button) < contrastAA {
		t.Errorf("on_button/button not clamped to AA: %.2f", contrastRatio(out[1].OnButton, out[1].Button))
	}
}

func TestNormalizeSchemes_CapsAtSix(t *testing.T) {
	in := make([]Scheme, 9)
	for i := range in {
		in[i] = Scheme{Background: "#ffffff", Text: "#000000", Button: "#000000", OnButton: "#ffffff"}
	}
	if out := normalizeSchemes(in); len(out) != maxSchemesPerSite {
		t.Errorf("want capped to %d schemes, got %d", maxSchemesPerSite, len(out))
	}
}

func TestThemeNormalize_TokenRangesAndUnset(t *testing.T) {
	four := 4
	tm := Theme{
		HeadingScale: 999, BodyScale: 10, SectionSpacing: 5, ContentWidth: 99999,
		CornerRadius: &four, Shadow: "glow", HeadingFont: "Comic Sans", BodyFont: "Inter",
	}
	tm.normalize()
	if tm.HeadingScale != headingScaleMax {
		t.Errorf("heading scale not clamped to max: %d", tm.HeadingScale)
	}
	if tm.BodyScale != bodyScaleMin {
		t.Errorf("body scale not clamped to min: %d", tm.BodyScale)
	}
	if tm.SectionSpacing != sectionSpacingMin {
		t.Errorf("section spacing not clamped to min: %d", tm.SectionSpacing)
	}
	if tm.ContentWidth != contentWidthMax {
		t.Errorf("content width not clamped to max: %d", tm.ContentWidth)
	}
	if tm.CornerRadius == nil || *tm.CornerRadius != 4 {
		t.Errorf("valid corner radius should be kept: %v", tm.CornerRadius)
	}
	if tm.Shadow != shadowDefault {
		t.Errorf("unknown shadow should fall back to default, got %s", tm.Shadow)
	}
	if tm.HeadingFont != "" {
		t.Errorf("non-allowed heading font should drop to unset, got %s", tm.HeadingFont)
	}
	if tm.BodyFont != "Inter" {
		t.Errorf("allowed body font should be kept, got %s", tm.BodyFont)
	}

	// Unset (zero) tokens stay unset — never forced to a default — so a legacy theme
	// normalises byte-identical.
	var z Theme
	z.normalize()
	if z.HeadingScale != 0 || z.SectionSpacing != 0 || z.ContentWidth != 0 || z.Shadow != "" ||
		z.CornerRadius != nil || z.BorderWidth != nil || z.HeadingFont != "" || len(z.Schemes) != 0 {
		t.Error("normalize must leave an unset theme untouched (legacy byte-identity)")
	}
}

func TestCuratedLooks_PassContrast(t *testing.T) {
	if len(curatedLooks) < 8 {
		t.Fatalf("want >=8 curated looks, got %d", len(curatedLooks))
	}
	seen := map[string]bool{}
	for _, l := range curatedLooks {
		if l.ID == "" || seen[l.ID] {
			t.Errorf("look has empty/duplicate id: %q", l.ID)
		}
		seen[l.ID] = true
		if len(l.Schemes) == 0 {
			t.Errorf("look %q has no schemes", l.ID)
		}
		if !isAllowedFont(l.HeadingFont) || !isAllowedFont(l.BodyFont) {
			t.Errorf("look %q uses a non-allowed font: %s / %s", l.ID, l.HeadingFont, l.BodyFont)
		}
		for _, s := range l.Schemes {
			if r := contrastRatio(s.Text, s.Background); r < contrastAA {
				t.Errorf("look %q scheme %q: text/background %.2f < AA", l.ID, s.ID, r)
			}
			if r := contrastRatio(s.OnButton, s.Button); r < contrastAA {
				t.Errorf("look %q scheme %q: on_button/button %.2f < AA", l.ID, s.ID, r)
			}
		}
	}
}

func TestValidate_ClearsUnknownSectionSchemeRef(t *testing.T) {
	cfg := Config{
		Template: "classic-store",
		Business: Business{Name: "X"},
		Theme: Theme{Schemes: []Scheme{{ID: "scheme-1", Label: "Default",
			Background: "#ffffff", Heading: "#111827", Text: "#4b5563", Button: "#111827", OnButton: "#ffffff"}}},
		Sections: []Section{
			{Type: "hero", ColorScheme: "scheme-1"},  // valid → kept
			{Type: "about", ColorScheme: "scheme-9"}, // unknown → cleared
		},
	}
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if cfg.Sections[0].ColorScheme != "scheme-1" {
		t.Errorf("valid scheme ref dropped: %q", cfg.Sections[0].ColorScheme)
	}
	if cfg.Sections[1].ColorScheme != "" {
		t.Errorf("unknown scheme ref should be cleared, got %q", cfg.Sections[1].ColorScheme)
	}
}

func TestResolveScheme_FallsBackToDefault(t *testing.T) {
	tm := synthesizeTheme(Theme{Primary: "#b45309", Accent: "#f59e0b"})
	if s, ok := tm.ResolveScheme("scheme-1"); !ok || s.ID != "scheme-1" {
		t.Errorf("resolve of scheme-1 failed: %+v ok=%v", s, ok)
	}
	// Unknown id falls back to Scheme[0] (the Default).
	if s, ok := tm.ResolveScheme("scheme-9"); !ok || s.ID != "scheme-1" {
		t.Errorf("unknown id should fall back to Default, got %+v ok=%v", s, ok)
	}
	// No schemes at all → not resolvable.
	if _, ok := (Theme{}).ResolveScheme("scheme-1"); ok {
		t.Error("empty theme should not resolve any scheme")
	}
}
