package scrape

// Brand extraction (WEBSITE_AI_V2 AI-4). Best-effort visual identity pulled from
// the pages Site() ALREADY fetched: inline <style> blocks, style="" attributes and
// <meta name="theme-color"> in the fetched HTML. It adds ZERO network surface —
// external stylesheets are never fetched (Site never fetched assets, so neither do
// we), and the logo is a URL *candidate* only, never retrieved. Every input is
// attacker-controlled HTML, so everything is bounded: capped regex scans per page,
// capped accumulator maps, capped string lengths. Pure functions; unit-tested in
// brand_test.go.

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Brand is the extracted visual identity of a scraped site. Colors are strictly
// normalized #rrggbb tokens (anything else was dropped) — but they are DATA here,
// never CSS: they enter a website config only via internal/website's nearestLook
// (curated palette) or brandScheme (the normalize/clampContrast cage).
type Brand struct {
	// Colors are the top brand colours, most frequent first (≤ maxBrandColors).
	// Near-white/near-black/grey values are dropped — they're page structure, not
	// brand. An explicit <meta name="theme-color"> is weighted as the strongest signal.
	Colors []string
	// Fonts are the top font-family names (first family per declaration, quotes and
	// fallback stacks stripped, CSS generic families dropped), most frequent first
	// (≤ maxBrandFonts). Prompt context only — never applied to a theme.
	Fonts []string
	// LogoURL is the og:image (preferred) or <link rel*="icon"> absolute http(s)
	// URL from the main page — a candidate for a FUTURE slice. It is never fetched
	// and never emitted into a website config (no logo field exists there yet).
	LogoURL string
}

// Extraction bounds. The per-page scans are capped (a page with 10k inline colours
// costs one bounded regex pass), and the cross-page accumulators are capped so
// memory stays O(1) regardless of input.
const (
	maxBrandColors = 5
	maxBrandFonts  = 3

	maxMetaTagsPage     = 100
	maxLinkTagsPage     = 100
	maxStyleBlocksPage  = 40
	maxCSSBytesPerBlock = 64 << 10
	maxStyleAttrsPage   = 400
	maxColorTokensPage  = 500
	maxFontDeclsPage    = 100

	maxTrackedColors = 64
	maxTrackedFonts  = 16
	maxFontNameLen   = 40
	maxLogoURLLen    = 500

	// themeColorWeight boosts an explicit <meta name="theme-color"> — the author
	// declared it the brand colour, so it outranks incidental inline uses.
	themeColorWeight = 8

	// Brand-vs-structure thresholds: a colour is "structure, not brand" when it is
	// grey-ish (low chroma — covers white/black/greys), near-black, or near-white.
	minBrandChroma    = 30  // max(r,g,b)-min(r,g,b) below this ⇒ grey
	minBrandLightness = 40  // max(r,g,b) below this ⇒ near-black
	maxBrandLightness = 240 // min(r,g,b) above this ⇒ near-white
)

var (
	reMetaTag   = regexp.MustCompile(`(?i)<meta\b[^>]*>`)
	reLinkTag   = regexp.MustCompile(`(?i)<link\b[^>]*>`)
	reStyleBlk  = regexp.MustCompile(`(?is)<style[^>]*>(.*?)</style>`)
	reStyleAttr = regexp.MustCompile(`(?i)\bstyle\s*=\s*["']([^"']{1,512})["']`)
	reColorTok  = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|rgba?\([^)]{1,64}\)`)
	reFontDecl  = regexp.MustCompile(`(?i)font-family\s*:\s*([^;}{]{1,160})`)
	reFontName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]{0,39}$`)

	reAttrContent = regexp.MustCompile(`(?i)\bcontent\s*=\s*["']([^"']{1,600})["']`)
	reAttrName    = regexp.MustCompile(`(?i)\bname\s*=\s*["']([^"']{1,64})["']`)
	reAttrProp    = regexp.MustCompile(`(?i)\bproperty\s*=\s*["']([^"']{1,64})["']`)
	reAttrRel     = regexp.MustCompile(`(?i)\brel\s*=\s*["']([^"']{1,64})["']`)
	reAttrHref    = regexp.MustCompile(`(?i)\bhref\s*=\s*["']([^"']{1,600})["']`)
)

// genericFontFamilies are CSS generic/keyword families and system-stack leaders —
// structure, not a brand's typeface choice.
var genericFontFamilies = map[string]bool{
	"serif": true, "sans-serif": true, "monospace": true, "cursive": true,
	"fantasy": true, "system-ui": true, "ui-serif": true, "ui-sans-serif": true,
	"ui-monospace": true, "ui-rounded": true, "math": true, "emoji": true,
	"fangsong": true, "inherit": true, "initial": true, "unset": true,
	"revert": true, "revert-layer": true, "blinkmacsystemfont": true,
}

// brandAccum accumulates colour/font frequencies across the fetched pages plus the
// main page's logo candidate. Maps are capped (maxTrackedColors/maxTrackedFonts):
// once full, unseen values are ignored — frequent brand colours are seen early and
// often, so the cap costs nothing real while bounding hostile input.
type brandAccum struct {
	colorCount map[string]int
	colorRank  map[string]int // first-seen order — the deterministic tie-break
	fontCount  map[string]int
	fontRank   map[string]int
	fontName   map[string]string // lowercase key → display form
	logo       string
}

func newBrandAccum() *brandAccum {
	return &brandAccum{
		colorCount: map[string]int{}, colorRank: map[string]int{},
		fontCount: map[string]int{}, fontRank: map[string]int{}, fontName: map[string]string{},
	}
}

func (a *brandAccum) addColor(hex string, weight int) {
	if _, ok := a.colorCount[hex]; !ok {
		if len(a.colorCount) >= maxTrackedColors {
			return
		}
		a.colorRank[hex] = len(a.colorRank)
	}
	a.colorCount[hex] += weight
}

func (a *brandAccum) addFont(name string) {
	key := strings.ToLower(name)
	if _, ok := a.fontCount[key]; !ok {
		if len(a.fontCount) >= maxTrackedFonts {
			return
		}
		a.fontRank[key] = len(a.fontRank)
		a.fontName[key] = name
	}
	a.fontCount[key]++
}

// collect parses ONE already-fetched page's HTML for brand colours + fonts. It is
// called for every page Site() fetched; it never fetches anything itself.
func (a *brandAccum) collect(html string) {
	// 1. Explicit theme-color metas — the author's declared brand colour (weighted).
	for _, tag := range reMetaTag.FindAllString(html, maxMetaTagsPage) {
		if !strings.EqualFold(firstMatch(reAttrName, tag), "theme-color") {
			continue
		}
		if hex, ok := normalizeCSSColor(firstMatch(reAttrContent, tag)); ok && isBrandColor(hex) {
			a.addColor(hex, themeColorWeight)
		}
	}

	// 2. Inline CSS only: <style> blocks + style="" attributes. External .css files
	//    are NOT fetched (Site never fetches assets — no new network surface).
	var css strings.Builder
	for _, m := range reStyleBlk.FindAllStringSubmatch(html, maxStyleBlocksPage) {
		blk := m[1]
		if len(blk) > maxCSSBytesPerBlock {
			blk = blk[:maxCSSBytesPerBlock]
		}
		css.WriteString(blk)
		css.WriteByte('\n')
	}
	for _, m := range reStyleAttr.FindAllStringSubmatch(html, maxStyleAttrsPage) {
		css.WriteString(m[1])
		css.WriteByte('\n')
	}
	text := css.String()

	for _, tok := range reColorTok.FindAllString(text, maxColorTokensPage) {
		if hex, ok := normalizeCSSColor(tok); ok && isBrandColor(hex) {
			a.addColor(hex, 1)
		}
	}
	for _, m := range reFontDecl.FindAllStringSubmatch(text, maxFontDeclsPage) {
		if name, ok := firstFontFamily(m[1]); ok {
			a.addFont(name)
		}
	}
}

// collectLogo records the logo CANDIDATE from the main page: og:image preferred,
// else the first icon <link>. A URL string only — never fetched here.
func (a *brandAccum) collectLogo(base *url.URL, html string) {
	if a.logo != "" {
		return
	}
	for _, tag := range reMetaTag.FindAllString(html, maxMetaTagsPage) {
		key := firstMatch(reAttrProp, tag)
		if key == "" {
			key = firstMatch(reAttrName, tag)
		}
		if !strings.EqualFold(key, "og:image") {
			continue
		}
		if u := safeLogoURL(base, firstMatch(reAttrContent, tag)); u != "" {
			a.logo = u
			return
		}
	}
	for _, tag := range reLinkTag.FindAllString(html, maxLinkTagsPage) {
		if !strings.Contains(strings.ToLower(firstMatch(reAttrRel, tag)), "icon") {
			continue
		}
		if u := safeLogoURL(base, firstMatch(reAttrHref, tag)); u != "" {
			a.logo = u
			return
		}
	}
}

// brand finalizes the accumulator: top colours/fonts by frequency (first-seen order
// breaks ties deterministically), capped.
func (a *brandAccum) brand() Brand {
	b := Brand{LogoURL: a.logo}
	b.Colors = topKeys(a.colorCount, a.colorRank, maxBrandColors)
	for _, k := range topKeys(a.fontCount, a.fontRank, maxBrandFonts) {
		b.Fonts = append(b.Fonts, a.fontName[k])
	}
	return b
}

func topKeys(count, rank map[string]int, n int) []string {
	if len(count) == 0 {
		return nil
	}
	keys := make([]string, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if count[keys[i]] != count[keys[j]] {
			return count[keys[i]] > count[keys[j]]
		}
		return rank[keys[i]] < rank[keys[j]]
	})
	if len(keys) > n {
		keys = keys[:n]
	}
	return keys
}

// firstMatch returns the trimmed first capture group of re in s, or "".
func firstMatch(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// normalizeCSSColor normalizes a CSS colour token to lowercase #rrggbb. Accepted:
// #rgb, #rgba (alpha dropped), #rrggbb, #rrggbbaa (alpha dropped), rgb()/rgba()
// with comma-separated 0-255 components. EVERYTHING else (named colours, hsl(),
// var(), injection junk) returns ok=false — only strict #rrggbb ever leaves the
// extractor.
func normalizeCSSColor(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		switch len(h) {
		case 4: // #rgba → #rgb
			h = h[:3]
		case 8: // #rrggbbaa → #rrggbb
			h = h[:6]
		}
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) != 6 {
			return "", false
		}
		for _, r := range h {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
				return "", false
			}
		}
		return "#" + h, true
	}
	var inner string
	switch {
	case strings.HasPrefix(s, "rgba(") && strings.HasSuffix(s, ")"):
		inner = s[len("rgba(") : len(s)-1]
	case strings.HasPrefix(s, "rgb(") && strings.HasSuffix(s, ")"):
		inner = s[len("rgb(") : len(s)-1]
	default:
		return "", false
	}
	parts := strings.Split(inner, ",")
	if len(parts) < 3 {
		return "", false
	}
	var rgb [3]int
	for i := 0; i < 3; i++ {
		f, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || f < 0 || f > 255 {
			return "", false
		}
		rgb[i] = int(f + 0.5)
	}
	return fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2]), true
}

// hexRGB splits a normalized #rrggbb into components.
func hexRGB(hex string) (r, g, b int, ok bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16), int(v >> 8 & 0xff), int(v & 0xff), true
}

// isBrandColor reports whether a normalized #rrggbb is brand-ish: chromatic and
// neither near-black nor near-white (those are structure — text, backgrounds,
// borders — not identity).
func isBrandColor(hex string) bool {
	r, g, b, ok := hexRGB(hex)
	if !ok {
		return false
	}
	hi, lo := r, r
	for _, c := range []int{g, b} {
		if c > hi {
			hi = c
		}
		if c < lo {
			lo = c
		}
	}
	return hi-lo >= minBrandChroma && hi >= minBrandLightness && lo <= maxBrandLightness
}

// firstFontFamily extracts the FIRST family from a font-family declaration value,
// strips quotes/whitespace, and drops generic families and anything that isn't a
// plain font name (letters/digits/spaces/hyphens — junk and injection can't pass).
func firstFontFamily(decl string) (string, bool) {
	first := decl
	if i := strings.IndexByte(decl, ','); i >= 0 {
		first = decl[:i]
	}
	name := strings.TrimSpace(strings.Trim(strings.TrimSpace(first), `"'`))
	if name == "" || len(name) > maxFontNameLen || !reFontName.MatchString(name) {
		return "", false
	}
	if genericFontFamilies[strings.ToLower(name)] {
		return "", false
	}
	return name, true
}

// safeLogoURL resolves ref against base and keeps it only when it is a bounded
// absolute http(s) URL. It is stored as a string — NEVER fetched.
func safeLogoURL(base *url.URL, ref string) string {
	abs := absURL(base, ref)
	if abs == "" || len(abs) > maxLogoURLLen {
		return ""
	}
	u, err := url.Parse(abs)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return abs
}
