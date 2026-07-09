package scrape

import (
	"net/url"
	"strings"
	"testing"
)

// The AI-4 brand-extraction tests (WEBSITE_AI_V2 §4.3): everything here feeds
// attacker-controllable HTML through the PURE accumulator functions — no network.

// TestBrandExtraction_Fixture runs a realistic page through collect/collectLogo and
// checks: theme-color outranks incidental colours, greys/near-white/near-black are
// filtered as structure, fonts come from inline CSS with generics dropped, and the
// logo candidate is the og:image resolved absolute.
func TestBrandExtraction_Fixture(t *testing.T) {
	html := `<!doctype html><html><head>
	  <meta name="theme-color" content="#e91e63">
	  <meta property="og:image" content="/img/logo.png">
	  <link rel="icon" href="/favicon.ico">
	  <style>
	    body { color:#111111; background:#ffffff; font-family:"Playfair Display", serif; }
	    .btn { background:#e91e63; color:#fff; }
	    .accent { border-color: rgb(202,165,61); font-family: Inter, sans-serif; }
	    .muted { color:#888888; }
	  </style>
	</head><body>
	  <div style="color:#e91e63">hi</div>
	  <div style="font-family: sans-serif">generic only</div>
	</body></html>`

	a := newBrandAccum()
	a.collect(html)
	base, _ := url.Parse("https://boutique.example.com/")
	a.collectLogo(base, html)
	b := a.brand()

	if len(b.Colors) == 0 || b.Colors[0] != "#e91e63" {
		t.Fatalf("theme-color + repeats should rank #e91e63 first, got %v", b.Colors)
	}
	for _, c := range b.Colors {
		switch c {
		case "#111111", "#ffffff", "#888888":
			t.Errorf("structure colour %s must be filtered (grey/near-white/near-black)", c)
		}
	}
	// The gold accent (rgb(202,165,61) → #caa53d) is chromatic → kept.
	found := false
	for _, c := range b.Colors {
		if c == "#caa53d" {
			found = true
		}
	}
	if !found {
		t.Errorf("rgb() gold accent should normalize + survive, got %v", b.Colors)
	}
	// Fonts: real families kept, CSS generics dropped.
	joined := strings.Join(b.Fonts, ",")
	if !strings.Contains(joined, "Playfair Display") || !strings.Contains(joined, "Inter") {
		t.Errorf("want Playfair Display + Inter, got %v", b.Fonts)
	}
	if strings.Contains(strings.ToLower(joined), "serif") {
		t.Errorf("generic families must be dropped, got %v", b.Fonts)
	}
	if b.LogoURL != "https://boutique.example.com/img/logo.png" {
		t.Errorf("logo should be the resolved og:image, got %q", b.LogoURL)
	}
}

// TestNormalizeCSSColor pins the strict-normalization contract: only #rrggbb ever
// leaves the extractor; alpha dropped; named colours / hsl() / junk rejected.
func TestNormalizeCSSColor(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"#E91E63", "#e91e63", true},
		{"#f0c", "#ff00cc", true},      // #rgb expands
		{"#e91e63cc", "#e91e63", true}, // #rrggbbaa alpha dropped
		{"#f0ca", "#ff00cc", true},     // #rgba alpha dropped
		{"rgb(202, 165, 61)", "#caa53d", true},
		{"rgba(233,30,99,0.5)", "#e91e63", true},
		{"tomato", "", false},           // named → rejected
		{"hsl(340,82%,52%)", "", false}, // hsl → rejected
		{"var(--brand)", "", false},
		{"#12345", "", false},
		{"rgb(300,0,0)", "", false}, // out of range
		{`#e91e63"><script>`, "", false},
	}
	for _, c := range cases {
		got, ok := normalizeCSSColor(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("normalizeCSSColor(%q) = %q,%v want %q,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

// TestIsBrandColor pins the brand-vs-structure filter.
func TestIsBrandColor(t *testing.T) {
	for _, c := range []string{"#ffffff", "#000000", "#888888", "#f5f5f5", "#1a1a1a"} {
		if isBrandColor(c) {
			t.Errorf("%s is structure, not brand", c)
		}
	}
	for _, c := range []string{"#e91e63", "#caa53d", "#2563eb", "#16a34a"} {
		if !isBrandColor(c) {
			t.Errorf("%s should be brand-ish", c)
		}
	}
}

// TestBrandCapsHostileInput: a page with thousands of distinct inline colours must
// stay bounded — ≤ maxBrandColors returned, accumulator maps capped, no blowup.
func TestBrandCapsHostileInput(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<style>")
	for i := 0; i < 5000; i++ {
		// Distinct chromatic colours (vary the red/green channels away from grey).
		sb.WriteString("a{color:rgb(")
		sb.WriteString(strings.TrimSpace(string(rune('0' + i%10))))
		sb.WriteString("0, 200, 60);}")
	}
	sb.WriteString("</style>")
	a := newBrandAccum()
	a.collect(sb.String())
	b := a.brand()
	if len(b.Colors) > maxBrandColors {
		t.Errorf("colours must cap at %d, got %d", maxBrandColors, len(b.Colors))
	}
	if len(a.colorCount) > maxTrackedColors {
		t.Errorf("accumulator must cap at %d, got %d", maxTrackedColors, len(a.colorCount))
	}
}

// TestSafeLogoURL: bad schemes and unresolvable refs are dropped; the URL is a
// string candidate only.
func TestSafeLogoURL(t *testing.T) {
	base, _ := url.Parse("https://shop.example.com/page")
	if got := safeLogoURL(base, "javascript:alert(1)"); got != "" {
		t.Errorf("javascript: logo must be dropped, got %q", got)
	}
	if got := safeLogoURL(base, "/logo.png"); got != "https://shop.example.com/logo.png" {
		t.Errorf("relative logo should resolve, got %q", got)
	}
	if got := safeLogoURL(base, "https://cdn.example.com/"+strings.Repeat("a", 600)); got != "" {
		t.Errorf("over-long logo URL must be dropped")
	}
}

// TestFirstFontFamily pins quoting/generics/junk handling.
func TestFirstFontFamily(t *testing.T) {
	if name, ok := firstFontFamily(`"Playfair Display", serif`); !ok || name != "Playfair Display" {
		t.Errorf("want Playfair Display, got %q %v", name, ok)
	}
	if _, ok := firstFontFamily(`sans-serif`); ok {
		t.Error("generic family must be dropped")
	}
	if _, ok := firstFontFamily(`</style><script>`); ok {
		t.Error("junk must be rejected")
	}
}
