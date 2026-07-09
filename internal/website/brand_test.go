package website

import (
	"testing"

	"github.com/memaddev/wabot/internal/scrape"
)

// AI-4 brand-steering tests (WEBSITE_AI_V2 §4.3): the pure look-snap + caged
// brand-scheme functions, and the resolveThemeChoice precedence chain
// (owner → AI look → nearestLook(brand) → brandTheme(brand) → legacy default).

// TestNearestLook pins the snap behavior: a brand pink snaps to festive-vibrant, a
// jewellery gold to jewellery-luxe (the closest — and the RIGHT — look for gold),
// and a garish outlier stays unmatched (falls through to brandTheme).
func TestNearestLook(t *testing.T) {
	if id, ok := nearestLook([]string{"#e91e63"}); !ok || id != "festive-vibrant" {
		t.Errorf("pink should snap to festive-vibrant, got %q %v", id, ok)
	}
	if id, ok := nearestLook([]string{"#caa53d"}); !ok || id != "jewellery-luxe" {
		t.Errorf("gold should snap to jewellery-luxe, got %q %v", id, ok)
	}
	if id, ok := nearestLook([]string{"#ff00ff"}); ok {
		t.Errorf("garish magenta should NOT snap (nearest ≈187 > threshold), got %q", id)
	}
	if _, ok := nearestLook(nil); ok {
		t.Error("no brand colours → no snap")
	}
}

// TestBrandScheme_Caged: the synthesized scheme keeps the brand button colour and
// comes out of the SAME normalizeSchemes cage a human save runs. A dark brand
// colour reaches full AA; a borderline mid-tone lands on the BEST available
// standard ink (editor parity — never worse than a human-authored scheme).
func TestBrandScheme_Caged(t *testing.T) {
	// Dark brand colour → white ink, clean AA.
	s, ok := brandScheme([]string{"#7b1fa2", "#caa53d"})
	if !ok {
		t.Fatal("a strong brand colour should synthesize a scheme")
	}
	if s.Button != "#7b1fa2" || s.Accent != "#caa53d" {
		t.Errorf("brand colours should land as button/accent, got %s/%s", s.Button, s.Accent)
	}
	if r := contrastRatio(s.OnButton, s.Button); r < 4.5 {
		t.Errorf("on_button/button contrast %.2f < 4.5 for a dark button", r)
	}
	if r := contrastRatio(s.Text, s.Background); r < 4.5 {
		t.Errorf("text/background contrast %.2f < 4.5", r)
	}

	// Borderline mid-tone (#e91e63): AA is unreachable with the standard inks; the
	// clamp must still pick the BEST of them (white ≈4.35 beats near-black ≈4.09).
	mid, ok := brandScheme([]string{"#e91e63"})
	if !ok {
		t.Fatal("mid-tone brand colour should still synthesize")
	}
	got := contrastRatio(mid.OnButton, mid.Button)
	if alt := contrastRatio("#111827", mid.Button); got < alt {
		t.Errorf("clamp must pick the best ink: got %.2f, the alternative gives %.2f", got, alt)
	}
	if got < 4.3 {
		t.Errorf("mid-tone best-available contrast should be ≈4.35, got %.2f", got)
	}

	// Failure paths: nothing usable → ok=false (generation falls back to today).
	if _, ok := brandScheme(nil); ok {
		t.Error("empty brand → no scheme")
	}
	if _, ok := brandScheme([]string{"notacolor"}); ok {
		t.Error("junk brand colour → no scheme")
	}
}

// TestBrandTheme wraps the scheme into the Theme generation applies: the caged
// hexes seed both Scheme[0] and the legacy Primary/Accent anchors.
func TestBrandTheme(t *testing.T) {
	th, ok := brandTheme([]string{"#e91e63"})
	if !ok || len(th.Schemes) != 1 {
		t.Fatalf("brandTheme should yield one caged scheme, got %+v %v", th, ok)
	}
	if th.Primary != th.Schemes[0].Button || th.Accent != th.Schemes[0].Accent {
		t.Error("legacy Primary/Accent anchors must mirror the caged scheme")
	}
}

// TestResolveThemeChoice_BrandPrecedence pins the AI-4 chain end-to-end.
func TestResolveThemeChoice_BrandPrecedence(t *testing.T) {
	brandIn := GenerateInput{Scraped: &scrape.Result{Brand: scrape.Brand{Colors: []string{"#e91e63"}}}}

	// 1. Owner's explicit theme wins over everything (brand + AI look ignored).
	owner := brandIn
	owner.Theme = Theme{Primary: "#123456"}
	if th := resolveThemeChoice(owner, "premium-editorial", ""); th.Primary != "#123456" {
		t.Errorf("owner's explicit theme must win, got %+v", th)
	}

	// 2. No owner pick + a valid AI look → the look wins over the brand.
	if th := resolveThemeChoice(brandIn, "minimal-mono", ""); th.Look != "minimal-mono" {
		t.Errorf("the AI's valid look should win over the brand, got look %q", th.Look)
	}

	// 3. No owner pick + no AI look + a snappable brand → the nearest curated look
	//    (the brand chain runs BEFORE the template coherence fallback).
	if th := resolveThemeChoice(brandIn, "", ""); th.Look != "festive-vibrant" {
		t.Errorf("brand pink should snap to festive-vibrant, got look %q", th.Look)
	}

	// 4. An unsnappable brand → the caged brand scheme (button = the brand colour).
	garish := GenerateInput{Scraped: &scrape.Result{Brand: scrape.Brand{Colors: []string{"#ff00ff"}}}}
	th := resolveThemeChoice(garish, "", "")
	if len(th.Schemes) != 1 || th.Schemes[0].Button != "#ff00ff" {
		t.Errorf("unsnappable brand should yield the caged brand scheme, got %+v", th)
	}
	if r := contrastRatio(th.Schemes[0].OnButton, th.Schemes[0].Button); r < 4.5 {
		t.Errorf("caged brand scheme must hold contrast, got %.2f", r)
	}

	// 5. No signal AND no (known) template → today's legacy default path (no schemes,
	//    no look). In real generation a template is always resolved, so the coherence
	//    fallback covers the no-look case; the empty-template case stays legacy.
	if th := resolveThemeChoice(GenerateInput{}, "", ""); th.Look != "" || len(th.Schemes) != 0 {
		t.Errorf("no signal + no template should fall back to the legacy default, got %+v", th)
	}
}
