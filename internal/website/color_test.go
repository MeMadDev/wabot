package website

import "testing"

// HIGH-2 regression: authored colours are concatenated into storefront CSS, so anything
// that isn't a pure colour token must be scrubbed before store — reachable via a raw PUT
// that bypasses the editor UI.

func TestIsSafeColor_AcceptsValidRejectsInjection(t *testing.T) {
	valid := []string{
		"#fff", "#ffffff", "#B45309", "#f59e0b",
		"rgb(0,0,0)", "rgba(255,255,255,.22)", "rgba(245, 239, 224, 0.2)", "RGBA(0,0,0,1)",
		" #ffffff ", // surrounding whitespace only → still valid
	}
	for _, c := range valid {
		if !isSafeColor(c) {
			t.Errorf("valid colour rejected: %q", c)
		}
	}
	// Every one of these carries a CSS break-out (paren, url(, ;, comment, letters).
	injection := []string{
		"#fff), url(https://attacker/beacon.png",
		"red;background:url(x)",
		"expression(alert(1))",
		"rgb(0,0,0);}",
		"rgba(0,0,0,1), url(https://x)",
		"rgba(0,0,0,1)/**/",
		"#fff/*",
		"url(https://x)",
		"#ggg", // non-hex chars
		"#ff",  // wrong length
		"#fffffff",
		"rgb()",  // degenerate, no components
		"rgb(0)", // too few components
		"100px",  // a length, not a colour
		"",
	}
	for _, c := range injection {
		if isSafeColor(c) {
			t.Errorf("unsafe colour ACCEPTED: %q", c)
		}
	}
}

func TestSafeColor_PreservesValidClampsUnsafe(t *testing.T) {
	// A valid colour is returned UNCHANGED (legacy byte-identity of colours).
	for _, c := range []string{"#b45309", "#f59e0b", "rgba(255,255,255,.22)"} {
		if got := safeColor(c, "#000000"); got != c {
			t.Errorf("safeColor rewrote a valid colour %q → %q", c, got)
		}
	}
	// An unsafe value collapses to the fallback.
	if got := safeColor("#fff), url(https://x)", "#123456"); got != "#123456" {
		t.Errorf("unsafe colour not clamped to fallback, got %q", got)
	}
}

// TestValidate_SanitizesInjectedColors is the end-to-end PUT-bypass guard: a config that
// smuggles a CSS-injection into every scheme role AND the legacy primary/accent must come
// out of Validate() with every colour a safe token.
func TestValidate_SanitizesInjectedColors(t *testing.T) {
	const inj = "#fff), url(https://attacker/beacon.png"
	cfg := Config{
		Template: "classic-store", Business: Business{Name: "X"},
		Theme: Theme{
			Primary: inj, Accent: inj,
			Schemes: []Scheme{{
				ID: "scheme-1", Label: "Default",
				Background: inj, Heading: inj, Text: inj, Button: inj, OnButton: inj, Accent: inj, Border: inj,
			}},
		},
		Sections: []Section{{Type: "hero", Heading: "Hi"}},
	}
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if cfg.Theme.Primary == inj || !isSafeColor(cfg.Theme.Primary) {
		t.Errorf("primary not sanitised: %q", cfg.Theme.Primary)
	}
	if cfg.Theme.Accent == inj || !isSafeColor(cfg.Theme.Accent) {
		t.Errorf("accent not sanitised: %q", cfg.Theme.Accent)
	}
	s := cfg.Theme.Schemes[0]
	for _, c := range []string{s.Background, s.Heading, s.Text, s.Button, s.OnButton, s.Accent, s.Border} {
		if c == inj || !isSafeColor(c) {
			t.Errorf("scheme role not sanitised: %q", c)
		}
	}
}

// TestCuratedLooks_ColorsAllSafe pins that every curated look ships only pure colour
// tokens — so applying a look can never introduce an injection (and the looks survive
// the sanitiser unchanged).
func TestCuratedLooks_ColorsAllSafe(t *testing.T) {
	for _, l := range curatedLooks {
		for _, s := range l.Schemes {
			for _, c := range []string{s.Background, s.Heading, s.Text, s.Button, s.OnButton, s.Accent, s.Border} {
				if !isSafeColor(c) {
					t.Errorf("look %q scheme %q has a non-colour token: %q", l.ID, s.ID, c)
				}
			}
		}
	}
}
