package website

// Brand carry-over (WEBSITE_AI_V2 AI-4, plan §4.3). When a switcher pastes their
// store URL, internal/scrape extracts their real colours/fonts (scrape.Brand);
// this file turns those into a design decision WITHOUT ever handing a raw colour
// to the renderer:
//
//	nearestLook  → snap the brand's primary colour(s) to the closest curated look
//	               (the palette is OURS — applyLookToTheme, identical to the AI/S8 path)
//	brandScheme  → when no look is near, synthesize ONE scheme around the brand
//	               colour and push it through the SAME normalizeSchemes cage every
//	               human save runs (sanitizeColors + clampContrast ⇒ AA guaranteed)
//	brandTheme   → the Theme carrying that scheme; the legacy Primary/Accent anchors
//	               carry the same caged hexes (generated sections keep
//	               color_scheme=="" and render the legacy literal path, so the
//	               anchors are what actually paints the brand — same channel as a
//	               wizard gallery pick; Theme.normalize re-cages them via safeColor)
//
// Precedence (resolveThemeChoice, compose.go): the owner's explicit pick always
// wins → the AI's valid look_id → nearestLook(brand) → brandTheme(brand) → the
// legacy fallback. All pure functions; unit-tested in brand_test.go.

import (
	"fmt"
	"math"
	"strings"
)

const (
	// lookSnapThreshold is the max RGB-euclidean distance at which a brand colour
	// "snaps" to a curated look's button/accent colour. The RGB diagonal is ~441;
	// ~130 means "clearly the same colour family" (terracotta→warm-handmade ≈ 0,
	// pink #e91e63→festive-vibrant ≈ 59, gold #caa53d→premium-editorial ≈ 95)
	// while a garish outlier (#ff00ff, nearest ≈ 187) stays unmatched.
	lookSnapThreshold = 130.0
	// maxBrandPrimaries: only the top brand colours vote — trailing extracted
	// colours are too noisy to steer the whole look.
	maxBrandPrimaries = 2

	// Defensive caps on data crossing from the scrape package (already capped
	// there; re-bounded here so this package's guarantees are self-contained).
	maxBrandColorsUsed = 5
	maxBrandFontsUsed  = 3
	maxBrandFontLen    = 40

	// Chromatic thresholds — mirror scrape's brand-vs-structure filter so a look's
	// own neutral roles (white/near-black buttons on bold schemes) never match.
	brandMinChroma    = 30
	brandMinLightness = 40
	brandMaxLightness = 240
)

// nearestLook returns the curated look whose brand-carrying colours (chromatic
// button/accent roles across its schemes) are closest to the brand's primary
// colour(s), when that distance is within lookSnapThreshold. Explainable by
// construction: plain RGB euclidean distance, closest wins.
func nearestLook(brand []string) (string, bool) {
	if len(brand) > maxBrandPrimaries {
		brand = brand[:maxBrandPrimaries]
	}
	bestID, bestDist := "", math.MaxFloat64
	for _, l := range curatedLooks {
		for _, lc := range lookBrandColors(l) {
			for _, bc := range brand {
				if d, ok := colorDist(bc, lc); ok && d < bestDist {
					bestDist, bestID = d, l.ID
				}
			}
		}
	}
	if bestID == "" || bestDist > lookSnapThreshold {
		return "", false
	}
	return bestID, true
}

// lookBrandColors returns a look's brand-carrying colours: the button + accent
// roles of each scheme, keeping only chromatic ones (a bold scheme's white button
// or a mono look's near-black button is structure — matching against it would snap
// desaturated brands onto the wrong look; the extractor filters those brands
// anyway, defense-in-depth).
func lookBrandColors(l Look) []string {
	var out []string
	for _, s := range l.Schemes {
		for _, c := range []string{s.Button, s.Accent} {
			if isChromaticHex(c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// colorDist is the euclidean distance between two hex colours in RGB space
// (0 ≈ identical … ~441 = black↔white). ok=false when either fails to parse.
func colorDist(a, b string) (float64, bool) {
	ar, ag, ab, ok1 := parseHexColor(a)
	br, bg, bb, ok2 := parseHexColor(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	dr, dg, db := float64(ar)-float64(br), float64(ag)-float64(bg), float64(ab)-float64(bb)
	return math.Sqrt(dr*dr + dg*dg + db*db), true
}

// isChromaticHex mirrors scrape's isBrandColor: parseable, not grey-ish, not
// near-black, not near-white.
func isChromaticHex(c string) bool {
	r, g, b, ok := parseHexColor(c)
	if !ok {
		return false
	}
	hi, lo := int(r), int(r)
	for _, v := range []int{int(g), int(b)} {
		if v > hi {
			hi = v
		}
		if v < lo {
			lo = v
		}
	}
	return hi-lo >= brandMinChroma && hi >= brandMinLightness && lo <= brandMaxLightness
}

// brandScheme synthesizes ONE scheme from the top brand colour(s): neutral
// background/heading/text (the same synth literals the legacy default scheme
// uses), button = the primary brand colour, accent = the secondary — then runs it
// through the SAME normalizeSchemes path the theme editor uses (sanitizeColors +
// clampContrast). Contrast is clamped exactly as for a human-authored scheme:
// the foreground flips to the best of the standard inks (near-black/white) — AA
// (≥4.5) for most colours; a borderline mid-tone button lands on the best
// available (≈4.35 for a saturated pink), identical parity with the editor,
// never worse. ok=false when there is no usable colour or the cage rejected it.
// (Follow-up noted: adding pure #000/#fff as clamp candidates would make AA
// reachable for mid-tones cage-wide — a deliberate S3-cage change, not made here.)
func brandScheme(brand []string) (Scheme, bool) {
	if len(brand) == 0 {
		return Scheme{}, false
	}
	button := strings.ToLower(strings.TrimSpace(brand[0]))
	if !isFullHex(button) {
		return Scheme{}, false
	}
	accent := button
	if len(brand) > 1 {
		if a := strings.ToLower(strings.TrimSpace(brand[1])); isFullHex(a) {
			accent = a
		}
	}
	s := Scheme{
		ID: DefaultSchemeID, Label: DefaultSchemeLabel,
		Background: synthBackground, Heading: synthHeading, Text: synthText,
		Button: button, OnButton: synthOnButton, Accent: accent, Border: synthBorder,
	}
	out := normalizeSchemes([]Scheme{s}) // THE cage: sanitizeColors + clampContrast
	if len(out) != 1 || !strings.EqualFold(out[0].Button, button) {
		// The cage replaced the brand colour itself → it was unusable; tell the
		// caller so generation falls back to today's default path.
		return Scheme{}, false
	}
	return out[0], true
}

// brandTheme wraps brandScheme into the Theme generation applies when no curated
// look is near. The caged scheme becomes Scheme[0] (what the theme panel edits),
// and the SAME caged hexes seed the legacy Primary/Accent anchors — generated
// sections carry color_scheme=="" and render the legacy literal path, so the
// anchors are what actually paints the storefront (exactly how a wizard gallery
// pick lands today). Theme.normalize re-runs safeColor over both on Validate.
func brandTheme(brand []string) (Theme, bool) {
	s, ok := brandScheme(brand)
	if !ok {
		return Theme{}, false
	}
	return Theme{Primary: s.Button, Accent: s.Accent, Schemes: []Scheme{s}}, true
}

// isFullHex accepts only a full 6-digit hex colour — the one shape the scrape
// extractor emits and the only one brand logic trusts.
func isFullHex(c string) bool {
	return len(c) == 7 && isHexColor(c)
}

// brandColorsFrom returns the scraped brand colours, re-validated (strict #rrggbb,
// lowercased) and capped — the package-local trust boundary for scrape data.
func brandColorsFrom(in GenerateInput) []string {
	if in.Scraped == nil {
		return nil
	}
	var out []string
	for _, c := range in.Scraped.Brand.Colors {
		c = strings.ToLower(strings.TrimSpace(c))
		if !isFullHex(c) {
			continue
		}
		out = append(out, c)
		if len(out) >= maxBrandColorsUsed {
			break
		}
	}
	return out
}

// brandFontsFrom returns the scraped font names, re-validated (plain name
// characters only) and capped. Prompt context ONLY — never applied to the theme
// (theme fonts stay allow-listed via allowedFonts).
func brandFontsFrom(in GenerateInput) []string {
	if in.Scraped == nil {
		return nil
	}
	var out []string
	for _, f := range in.Scraped.Brand.Fonts {
		f = strings.TrimSpace(f)
		if f == "" || len(f) > maxBrandFontLen || !isPlainFontName(f) {
			continue
		}
		out = append(out, f)
		if len(out) >= maxBrandFontsUsed {
			break
		}
	}
	return out
}

func isPlainFontName(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
			!(r >= '0' && r <= '9') && r != ' ' && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// writeBrandBlock writes the extracted-brand context into an LLM user message
// (shared by the compose call and the critique call): the colours/fonts as copy-
// tone context, plus — only when the owner made no explicit theme pick — the look
// steer: the nearest curated look when one is close, else the instruction to leave
// look_id empty so the server applies the caged brand scheme directly.
func writeBrandBlock(b *strings.Builder, in GenerateInput) {
	colors, fonts := brandColorsFrom(in), brandFontsFrom(in)
	if len(colors) == 0 && len(fonts) == 0 {
		return
	}
	b.WriteString("BRAND (extracted from the existing site — match the copy's tone to it):")
	if len(colors) > 0 {
		fmt.Fprintf(b, " colours %s;", strings.Join(colors, ", "))
	}
	if len(fonts) > 0 {
		fmt.Fprintf(b, " fonts %s", strings.Join(fonts, ", "))
	}
	b.WriteString("\n")
	if themeIsZero(in.Theme) && len(colors) > 0 {
		if id, ok := nearestLook(colors); ok {
			fmt.Fprintf(b, "The site's brand colours suggest the %q look — set look_id to it unless the description clearly contradicts it.\n", id)
		} else {
			fmt.Fprintf(b, "The site's brand colour %s matches no curated look — set look_id to \"\" and the server will apply the brand colour directly, unless the description clearly calls for a specific look.\n", colors[0])
		}
	}
	b.WriteString("\n")
}
