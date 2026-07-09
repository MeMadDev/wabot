package website

// The DESIGN SYSTEM's colour model (WEBSITE_V4_PLAN S3 + the design spec locked
// 2026-07-05). A Scheme is a 7-role colour set; a Theme carries 1-6 of them and the
// type/shape tokens. Go is the authority (mirrors registry.go): the editor consumes
// these, the storefront renderer resolves scheme -> CSS vars in TS (render stays 0
// tokens). This file owns the Theme + Scheme types and their pure logic — contrast
// maths, legacy synthesis, and the validate/clamp normalisation Config.Validate runs.
// (Config and its other sub-structs stay in config.go; Theme lives here with its logic.)

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Theme is the site's colour/type/shape design system. The legacy anchors
// (preset/primary/accent/font) render a legacy site with today's literal neutrals; the
// v2 fields (schemes + tokens) are all OPTIONAL and default to "derive / feature-off",
// so a legacy theme (v2 fields absent) renders byte-identical.
// TemplateVersionCurrent is the template-design generation NEW sites are stamped with
// (Theme.TemplateVersion). Bump it when a template refresh ships; existing stores keep
// their stored version (absent = 1 = today's render) until the owner opts in.
const TemplateVersionCurrent = 2

type Theme struct {
	// Legacy anchors (v1) — kept as-is; NEVER mutated by the design-system upgrade.
	Preset  string `json:"preset"`
	Primary string `json:"primary"`
	Accent  string `json:"accent"`
	Font    string `json:"font"`

	// --- design system v2 (all optional; zero value = derive / feature-off) ---

	// TemplateVersion opts a site into the refreshed template designs (the
	// WEBSITE_TEMPLATE_REFRESH work). 0/absent = v1 = today's EXACT descriptor
	// (byte-identical — every existing published store), so the refresh NEVER repaints
	// a live store under the owner's feet. New generation sets TemplateVersionCurrent;
	// an owner opts an existing store in via "Refresh my design". The frontend
	// templateStyle(id, version) returns the improved variant only for version >= 2.
	TemplateVersion int `json:"template_version,omitempty"`
	// Look is the id of the curated look this theme was seeded from (informational).
	Look string `json:"look,omitempty"`
	// Schemes are the site's 1-6 global colour schemes (7 roles each). Schemes[0] is
	// always the Default (id "scheme-1"). Absent on legacy sites; synthesized on read so
	// the theme panel has one to show — but a legacy section keeps color_scheme=="" and
	// renders through today's literal path, so this never changes a live render.
	Schemes []Scheme `json:"schemes,omitempty"`

	// Type + shape tokens. Zero = unset ⇒ the renderer derives today's value, so a
	// legacy theme (all zero) renders byte-identical. Ranges enforced on save (normalize).
	HeadingFont    string `json:"heading_font,omitempty"`    // allow-listed; "" = derive from Font
	BodyFont       string `json:"body_font,omitempty"`       // allow-listed; "" = derive from Font
	HeadingScale   int    `json:"heading_scale,omitempty"`   // 90-140 %, step 5; 0 = 100
	BodyScale      int    `json:"body_scale,omitempty"`      // 90-125 %, step 5; 0 = 100 (min 16px mobile)
	SectionSpacing int    `json:"section_spacing,omitempty"` // 32-96 px, step 4; 0 = 64
	ContentWidth   int    `json:"content_width,omitempty"`   // 1040-1440 px, step 40; 0 = 1152
	// CornerRadius / BorderWidth are *int because 0 is a VALID authored value (sharp
	// corners / no border), so nil (unset ⇒ derive) must stay distinct from 0. This is
	// the "unset sentinel" the design spec called for, done idiomatically (TS: number|null).
	CornerRadius *int   `json:"corner_radius,omitempty"` // 0-32 px, step 2; nil = derive
	BorderWidth  *int   `json:"border_width,omitempty"`  // 0-2 px; nil = 1
	Shadow       string `json:"shadow,omitempty"`        // none|soft|medium; "" = soft

	// Floating WhatsApp button (S4 §5b) — GLOBAL, all default OFF ⇒ freeze-safe (a
	// legacy theme carries none of these, so it renders byte-identical). The renderer
	// draws a fixed WhatsApp FAB using Business.WhatsApp; it never renders without a
	// number even when enabled.
	WhatsAppFloat      bool   `json:"whatsapp_float,omitempty"`       // master on/off (default off)
	WhatsAppFloatText  string `json:"whatsapp_float_text,omitempty"`  // prefilled chat message
	WhatsAppFloatLabel string `json:"whatsapp_float_label,omitempty"` // optional hover pill label (≤30)
	WhatsAppFloatColor string `json:"whatsapp_float_color,omitempty"` // whatsapp|button; "" = whatsapp brand green
}

// Scheme is one global colour scheme: seven roles the renderer maps to CSS vars.
// button/on_button are a distinct pair from text/background because a gold or yellow
// button needs a DARK label (white-on-gold fails AA at ~1.7:1) — enforcing on_button
// against button (not text against background) is why the pair exists. Colours are
// hex; a border may be an rgba() string for translucent inverse borders (borders are
// not contrast-enforced, so an unparseable border is harmless).
type Scheme struct {
	ID         string `json:"id"`    // "scheme-N" (unique per site); Schemes[0] is always "scheme-1"
	Label      string `json:"label"` // human name shown in the picker ("Default", "Inverse", …)
	Background string `json:"background"`
	Heading    string `json:"heading"`
	Text       string `json:"text"`
	Button     string `json:"button"`
	OnButton   string `json:"on_button"`
	Accent     string `json:"accent"`
	Border     string `json:"border"`
}

const (
	// Default scheme ("scheme-1") synthesis literals — the EXACT values the design spec
	// fixed for legacy primary/accent -> Scheme[0]. They populate the theme panel only;
	// a legacy section (color_scheme=="") still renders through today's literal path, so
	// these NEVER change a published render (proven by the golden tests).
	synthBackground = "#ffffff"
	synthHeading    = "#111827"
	synthText       = "#4b5563"
	synthOnButton   = "#ffffff"
	synthBorder     = "#ececec"

	// Fallbacks when a legacy theme carries no primary/accent (mirrors SiteRenderer's
	// own defaults so a themeless site still yields a sensible Default scheme).
	defaultPrimary = "#b45309"
	defaultAccent  = "#7b42e5"

	// DefaultSchemeID is Scheme[0]'s stable id; an empty Section.ColorScheme resolves to
	// it. Ids match schemeIDPattern and are unique within a site.
	DefaultSchemeID    = "scheme-1"
	DefaultSchemeLabel = "Default"

	// contrastAA is the WCAG 2.x AA ratio for normal text; enforced on text/background
	// and on_button/button for every scheme.
	contrastAA = 4.5

	maxSchemesPerSite = 6
)

// Type/shape token ranges + defaults (design spec). "Default" is the value the
// renderer uses when the token is left unset; for the % / px scales unset == 0.
const (
	headingScaleMin, headingScaleMax, headingScaleStep, headingScaleDefault         = 90, 140, 5, 100
	bodyScaleMin, bodyScaleMax, bodyScaleStep, bodyScaleDefault                     = 90, 125, 5, 100
	sectionSpacingMin, sectionSpacingMax, sectionSpacingStep, sectionSpacingDefault = 32, 96, 4, 64
	contentWidthMin, contentWidthMax, contentWidthStep, contentWidthDefault         = 1040, 1440, 40, 1152
	cornerRadiusMin, cornerRadiusMax, cornerRadiusStep, cornerRadiusDefault         = 0, 32, 2, 16
	borderWidthMin, borderWidthMax, borderWidthStep, borderWidthDefault             = 0, 2, 1, 1
	shadowDefault                                                                   = "soft"
)

// allowedFonts is the design-system font allow-list (extends the legacy preset fonts).
// It doubles as an XSS guard: a font-family string is only accepted if it's a known
// name, so a malicious "family" can never reach the rendered CSS. The product-designer
// spec (§B5) will confirm the final pairings; add names here as looks need them.
var allowedFonts = []string{
	"Inter", "Poppins", "Nunito", "Playfair Display", "Montserrat",
	"Lora", "Merriweather", "Work Sans", "Rubik", "DM Sans", "Source Serif 4", "Fraunces",
	"Cormorant Garamond", // S4 §B5 — Jewellery Luxe heading font
}

// shadowLevels is the shape-token shadow enum ("" resolves to shadowDefault).
var shadowLevels = []string{"none", "soft", "medium"}

// whatsAppFloatColors is the floating-button colour enum (§5b): "whatsapp" = the brand
// green FAB, "button" = the site's scheme button colour. "" resolves to whatsapp.
var whatsAppFloatColors = []string{"whatsapp", "button"}

var schemeIDPattern = regexp.MustCompile(`^scheme-[0-9]+$`)

// --- contrast maths (pure; unit-tested in scheme_test.go) ---

// relLuminance returns the WCAG relative luminance (0..1) of an sRGB hex colour, and
// ok=false when the string isn't a parseable hex colour.
func relLuminance(hexColor string) (float64, bool) {
	r, g, b, ok := parseHexColor(hexColor)
	if !ok {
		return 0, false
	}
	lin := func(c uint8) float64 {
		cs := float64(c) / 255.0
		if cs <= 0.03928 {
			return cs / 12.92
		}
		return math.Pow((cs+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), true
}

// contrastRatio returns the WCAG contrast ratio (1..21) between two hex colours, or 0
// when either can't be parsed (callers treat 0 as "fails" so a clamp fires).
func contrastRatio(fg, bg string) float64 {
	lf, ok1 := relLuminance(fg)
	lb, ok2 := relLuminance(bg)
	if !ok1 || !ok2 {
		return 0
	}
	hi, lo := lf, lb
	if lo > hi {
		hi, lo = lo, hi
	}
	return (hi + 0.05) / (lo + 0.05)
}

// parseHexColor parses #rgb / #rrggbb (with or without '#'). rgba() and named colours
// return ok=false (schemes store hex; the border-may-be-rgba case is not contrast
// checked, so treating it as unparseable is fine).
func parseHexColor(s string) (r, g, b uint8, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	switch len(s) {
	case 3:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6:
	default:
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

// bestForeground returns whichever of near-black / white contrasts more with bg — the
// safe clamp target when an authored foreground fails AA (clampContrast).
func bestForeground(bg string) string {
	if contrastRatio(synthHeading, bg) >= contrastRatio(synthBackground, bg) {
		return synthHeading
	}
	return synthBackground
}

// --- legacy synthesis (the live-safety net) ---

// synthesizeDefaultScheme builds the "Default" Scheme[0] from a theme's legacy
// primary/accent using the design spec's fixed literals. It exists so the theme panel
// has a scheme to show/edit; because legacy sections keep color_scheme=="" they never
// render through it, so it can't change a published site.
func synthesizeDefaultScheme(t Theme) Scheme {
	return Scheme{
		ID: DefaultSchemeID, Label: DefaultSchemeLabel,
		Background: synthBackground,
		Heading:    synthHeading,
		Text:       synthText,
		Button:     firstNonEmpty(t.Primary, defaultPrimary),
		OnButton:   synthOnButton,
		Accent:     firstNonEmpty(t.Accent, defaultAccent),
		Border:     synthBorder,
	}
}

// synthesizeTheme fills the one design-system field a legacy theme must have for the
// editor to work — the Default scheme — deriving primary/accent from a preset first if
// only a preset id is set. It leaves every type/shape token at its zero (unset ->
// derive-today) value, so nothing about a legacy render changes. Idempotent: a theme
// that already carries schemes is returned unchanged. Never mutates primary/accent/font.
func synthesizeTheme(t Theme) Theme {
	if len(t.Schemes) == 0 {
		t.Schemes = []Scheme{synthesizeDefaultScheme(resolveTheme(t))}
	}
	return t
}

// --- validate + clamp (Config.Validate; NO-OP when the design-system fields are absent) ---

// normalize validates + clamps the design-system fields in place. It is a NO-OP when
// they're absent — a legacy config has no schemes and all-zero tokens — so a v1 site
// normalises byte-identical. When present (a design-system save) it bounds the scheme
// count, fixes ids to the scheme-N pattern, clamps every scheme to AA contrast, and
// snaps each token into its range.
func (t *Theme) normalize() {
	if len(t.Schemes) > 0 {
		t.Schemes = normalizeSchemes(t.Schemes)
	}
	// CSS-injection cage for the legacy anchors: primary/accent are concatenated raw
	// into a legacy section's CSS `background`, so a raw PUT could smuggle a url()/;
	// beacon here (the schemes path never sees them). Only sanitise a NON-EMPTY value
	// (empty = derive from preset), and a valid hex is returned unchanged, so a legit
	// legacy theme stays byte-identical (proven by the golden test).
	if t.Primary != "" {
		t.Primary = safeColor(t.Primary, defaultPrimary)
	}
	if t.Accent != "" {
		t.Accent = safeColor(t.Accent, defaultAccent)
	}
	t.Look = trim(t.Look, 40)
	// Allow-list the legacy Font + Preset too (defense-in-depth): the same guard as
	// HeadingFont/BodyFont. Font is concatenated into a legacy site's CSS font-family, and
	// Preset drives colour lookup — a raw PUT (or the AI assistant) could set either. Empty =
	// derive (unchanged); a valid font / known preset id is kept; anything else drops to the
	// safe default. Every shipped theme uses an allow-listed font + a real preset id, so this
	// is byte-identical for live sites (parity: it runs on human saves and the assist path).
	t.Font = allowedFontOrEmpty(t.Font)
	if t.Preset != "" {
		if _, ok := ThemeByPreset(t.Preset); !ok {
			t.Preset = ""
		}
	}
	t.HeadingFont = allowedFontOrEmpty(t.HeadingFont)
	t.BodyFont = allowedFontOrEmpty(t.BodyFont)
	t.HeadingScale = clampOptStep(t.HeadingScale, headingScaleMin, headingScaleMax, headingScaleStep)
	t.BodyScale = clampOptStep(t.BodyScale, bodyScaleMin, bodyScaleMax, bodyScaleStep)
	t.SectionSpacing = clampOptStep(t.SectionSpacing, sectionSpacingMin, sectionSpacingMax, sectionSpacingStep)
	t.ContentWidth = clampOptStep(t.ContentWidth, contentWidthMin, contentWidthMax, contentWidthStep)
	if t.CornerRadius != nil {
		v := clampStep(*t.CornerRadius, cornerRadiusMin, cornerRadiusMax, cornerRadiusStep)
		t.CornerRadius = &v
	}
	if t.BorderWidth != nil {
		v := clampStep(*t.BorderWidth, borderWidthMin, borderWidthMax, borderWidthStep)
		t.BorderWidth = &v
	}
	if t.Shadow != "" {
		t.Shadow = allowedShadowOr(t.Shadow, shadowDefault)
	}
	// Floating WhatsApp button (§5b): trim the copy and constrain the colour to the
	// enum. All-zero (a legacy theme) trims to all-zero ⇒ byte-identical.
	t.WhatsAppFloatText = trim(t.WhatsAppFloatText, maxPrefill)
	t.WhatsAppFloatLabel = trim(t.WhatsAppFloatLabel, maxBadgeLabel)
	if t.WhatsAppFloatColor != "" {
		t.WhatsAppFloatColor = allowedWhatsAppFloatColorOr(t.WhatsAppFloatColor, "whatsapp")
	}
}

// allowedWhatsAppFloatColorOr keeps a float-button colour only if it's in the enum,
// else falls back to def (the brand green).
func allowedWhatsAppFloatColorOr(c, def string) string {
	for _, x := range whatsAppFloatColors {
		if x == c {
			return c
		}
	}
	return def
}

// normalizeSchemes bounds the count to 1-6, guarantees unique scheme-N ids (Scheme[0]
// is always the Default), trims labels, and clamps every scheme to AA contrast. It
// PRESERVES already-valid ids so section color_scheme references stay stable.
func normalizeSchemes(in []Scheme) []Scheme {
	if len(in) > maxSchemesPerSite {
		in = in[:maxSchemesPerSite]
	}
	seen := map[string]bool{}
	out := make([]Scheme, 0, len(in))
	for i := range in {
		s := in[i]
		if i == 0 {
			s.ID, s.Label = DefaultSchemeID, firstNonEmpty(strings.TrimSpace(s.Label), DefaultSchemeLabel)
		}
		if !schemeIDPattern.MatchString(s.ID) || seen[s.ID] {
			s.ID = nextSchemeID(seen, i+1)
		}
		seen[s.ID] = true
		s.Label = trim(s.Label, maxHeading)
		s.sanitizeColors() // CSS-injection cage (all 7 roles) BEFORE contrast maths
		s.clampContrast()
		out = append(out, s)
	}
	return out
}

// clampContrast auto-corrects the two enforced foregrounds to a legible colour when
// they fail AA (mirrors Commerce.normalise's silent clamp). The brand colours
// (background, button) are preserved; only the foreground flips to black/white.
func (s *Scheme) clampContrast() {
	if contrastRatio(s.Text, s.Background) < contrastAA {
		s.Text = bestForeground(s.Background)
	}
	if contrastRatio(s.OnButton, s.Button) < contrastAA {
		s.OnButton = bestForeground(s.Button)
	}
}

// schemeIDSet is the set of valid scheme ids, for clearing stale section references.
func (t Theme) schemeIDSet() map[string]bool {
	ids := make(map[string]bool, len(t.Schemes))
	for _, s := range t.Schemes {
		ids[s.ID] = true
	}
	return ids
}

// ResolveScheme returns the scheme a section's color_scheme id selects, falling back to
// Scheme[0] (the Default) for an empty/unknown id — mirroring what the storefront
// renderer does in TS. Provided for server-side tests + any 0-token server use.
func (t Theme) ResolveScheme(id string) (Scheme, bool) {
	for _, s := range t.Schemes {
		if s.ID == id {
			return s, true
		}
	}
	if len(t.Schemes) > 0 {
		return t.Schemes[0], true
	}
	return Scheme{}, false
}

// --- small pure helpers ---

func nextSchemeID(seen map[string]bool, start int) string {
	for n := start; ; n++ {
		id := fmt.Sprintf("scheme-%d", n)
		if !seen[id] {
			return id
		}
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func isAllowedFont(f string) bool {
	for _, x := range allowedFonts {
		if x == f {
			return true
		}
	}
	return false
}

// allowedFontOrEmpty keeps a font only if it's allow-listed, else "" (unset -> derive).
func allowedFontOrEmpty(f string) string {
	if isAllowedFont(f) {
		return f
	}
	return ""
}

func allowedShadowOr(s, def string) string {
	for _, x := range shadowLevels {
		if x == s {
			return s
		}
	}
	return def
}

// clampOptStep clamps an OPTIONAL token: 0 means unset (the renderer derives the
// default) so it's returned as-is; any other value is clamped into [min,max] and
// snapped to step.
func clampOptStep(v, min, max, step int) int {
	if v == 0 {
		return 0
	}
	return clampStep(v, min, max, step)
}

// clampStep clamps v into [min,max] and snaps it to the nearest step boundary.
func clampStep(v, min, max, step int) int {
	if v < min {
		v = min
	}
	if v > max {
		v = max
	}
	if step > 1 {
		v = min + int(math.Round(float64(v-min)/float64(step)))*step
		if v > max {
			v = max
		}
		if v < min {
			v = min
		}
	}
	return v
}
