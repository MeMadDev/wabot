package website

// Curated "looks" + the theme-controls descriptor the editor reads from
// GET /api/website/registry. A Look is a full visual preset — a 7-role colour-scheme
// set + a font pairing + shape tokens — superseding the old primary/accent-only
// ThemePresets (which stay resolvable via ThemeByPreset for the wizard + legacy).
//
// curatedLooks below carries the product-designer's EXACT 10 palettes
// (WEBSITE_V4_EDITOR_SPEC §B5), each pair contrast-verified ≥4.5:1 and pinned by
// TestCuratedLooks_PassContrast. Ids are stable (the editor references a look by id).
// Per §B5 the looks vary colours + fonts + SHAPE (radius/border/shadow); type-scale,
// spacing and width stay at their defaults (100/100/64/1152) so a look is a colour +
// font + shape choice, orthogonal to the layout tokens.

// Look is a curated full visual preset. Applying a look = copying its schemes + fonts
// + shape tokens onto the workspace Theme (the frontend sets Theme.Look = l.ID and the
// matching fields). Every look ships with concrete shape values (no unset sentinels).
type Look struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Schemes        []Scheme `json:"schemes"`
	HeadingFont    string   `json:"heading_font"`
	BodyFont       string   `json:"body_font"`
	HeadingScale   int      `json:"heading_scale"`
	BodyScale      int      `json:"body_scale"`
	SectionSpacing int      `json:"section_spacing"`
	ContentWidth   int      `json:"content_width"`
	CornerRadius   int      `json:"corner_radius"`
	BorderWidth    int      `json:"border_width"`
	Shadow         string   `json:"shadow"`
}

// sc builds one Scheme from its 7 role hexes in role order (bg, heading, text, button,
// on_button, accent, border) — keeps the §B5 palette transcription below terse and
// aligned with the spec rows so it's auditable against the source.
func sc(id, label, bg, heading, text, button, onButton, accent, border string) Scheme {
	return Scheme{ID: id, Label: label, Background: bg, Heading: heading, Text: text,
		Button: button, OnButton: onButton, Accent: accent, Border: border}
}

// curatedLooks — the 10 curated looks, §B5 verbatim. Scheme labels: scheme-1 "Default"
// (light base S1), scheme-2 "Subtle" (alt band S2) or "Bold" when a look ships only two
// schemes (S1 + the S3 hero/CTA scheme), scheme-3 "Bold" (inverse/hero S3). Bold Food
// uses the spec's noted safe alternate #c81e1e (5.7:1) for the red button label margin.
var curatedLooks = []Look{
	{
		ID: "clean-retail", Name: "Clean Retail", HeadingFont: "Inter", BodyFont: "Inter",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 12, BorderWidth: 1, Shadow: "soft",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#0f172a", "#475569", "#4f46e5", "#ffffff", "#6366f1", "#e2e8f0"),
			sc("scheme-2", "Subtle", "#f8fafc", "#0f172a", "#475569", "#4f46e5", "#ffffff", "#6366f1", "#e2e8f0"),
			sc("scheme-3", "Bold", "#4338ca", "#ffffff", "#dbeafe", "#ffffff", "#4338ca", "#c7d2fe", "rgba(255,255,255,.22)"),
		},
	},
	{
		ID: "warm-handmade", Name: "Warm Handmade", HeadingFont: "Poppins", BodyFont: "Nunito",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 24, BorderWidth: 1, Shadow: "soft",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#fffaf5", "#43241a", "#6b4f3f", "#c2410c", "#ffffff", "#ea580c", "#f0e0d4"),
			sc("scheme-2", "Subtle", "#fbeee3", "#43241a", "#6b4f3f", "#c2410c", "#ffffff", "#ea580c", "#ecdccb"),
			sc("scheme-3", "Bold", "#9a3412", "#fff7ed", "#fde8d7", "#ffffff", "#9a3412", "#fdba74", "rgba(255,255,255,.22)"),
		},
	},
	{
		ID: "premium-editorial", Name: "Premium Editorial", HeadingFont: "Playfair Display", BodyFont: "Inter",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 0, BorderWidth: 1, Shadow: "none",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#1c1917", "#57534e", "#1c1917", "#ffffff", "#a16207", "#e7e5e4"),
			sc("scheme-2", "Subtle", "#faf9f6", "#1c1917", "#57534e", "#1c1917", "#ffffff", "#a16207", "#eceae6"),
			sc("scheme-3", "Bold", "#1c1917", "#ffffff", "#e7e5e4", "#eab308", "#1c1917", "#eab308", "rgba(255,255,255,.18)"),
		},
	},
	{
		ID: "fresh-grocery", Name: "Fresh Grocery", HeadingFont: "DM Sans", BodyFont: "DM Sans",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 16, BorderWidth: 1, Shadow: "soft",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#1a2e05", "#44554a", "#15803d", "#ffffff", "#4d7c0f", "#e3ebe0"),
			sc("scheme-2", "Subtle", "#f4f9f1", "#1a2e05", "#44554a", "#15803d", "#ffffff", "#4d7c0f", "#dfe8db"),
			sc("scheme-3", "Bold", "#166534", "#ffffff", "#dcfce7", "#ffffff", "#166534", "#86efac", "rgba(255,255,255,.22)"),
		},
	},
	{
		ID: "clinical-trust", Name: "Clinical Trust", HeadingFont: "Inter", BodyFont: "Inter",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 16, BorderWidth: 1, Shadow: "soft",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#0f2f3d", "#475569", "#0e7490", "#ffffff", "#0891b2", "#e2e8f0"),
			sc("scheme-2", "Subtle", "#f0f9fb", "#0f2f3d", "#475569", "#0e7490", "#ffffff", "#0891b2", "#dcecef"),
			sc("scheme-3", "Bold", "#155e75", "#ffffff", "#cffafe", "#ffffff", "#155e75", "#67e8f9", "rgba(255,255,255,.22)"),
		},
	},
	{
		ID: "bold-food", Name: "Bold Food", HeadingFont: "Poppins", BodyFont: "Nunito",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 18, BorderWidth: 1, Shadow: "medium",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#1c1917", "#57534e", "#c81e1e", "#ffffff", "#ea580c", "#ececeb"),
			sc("scheme-2", "Subtle", "#fff7ed", "#1c1917", "#57534e", "#c81e1e", "#ffffff", "#ea580c", "#f0e7db"),
			sc("scheme-3", "Bold", "#b91c1c", "#ffffff", "#fee2e2", "#ffffff", "#b91c1c", "#fca5a5", "rgba(255,255,255,.22)"),
		},
	},
	{
		ID: "minimal-mono", Name: "Minimal Mono", HeadingFont: "Inter", BodyFont: "Inter",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 20, BorderWidth: 1, Shadow: "none",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#171717", "#525252", "#171717", "#ffffff", "#171717", "#e5e5e5"),
			sc("scheme-2", "Subtle", "#fafafa", "#171717", "#525252", "#171717", "#ffffff", "#171717", "#e5e5e5"),
		},
	},
	{
		ID: "studio-folio", Name: "Studio Folio", HeadingFont: "Fraunces", BodyFont: "Inter",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 0, BorderWidth: 1, Shadow: "none",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#ffffff", "#111111", "#4b4b4b", "#111111", "#ffffff", "#111111", "#e6e6e6"),
			sc("scheme-2", "Bold", "#111111", "#ffffff", "#d4d4d4", "#ffffff", "#111111", "#ffffff", "rgba(255,255,255,.2)"),
		},
	},
	{
		ID: "jewellery-luxe", Name: "Jewellery Luxe", HeadingFont: "Cormorant Garamond", BodyFont: "Inter",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 0, BorderWidth: 1, Shadow: "soft",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#fffdf7", "#1b3a2f", "#57534e", "#14432f", "#fdf6e3", "#7a5f10", "#ece5d3"),
			sc("scheme-2", "Bold", "#14432f", "#f5efe0", "#e8e2d0", "#fdf6e3", "#14432f", "#caa53d", "rgba(245,239,224,.2)"),
		},
	},
	{
		ID: "festive-vibrant", Name: "Festive Vibrant", HeadingFont: "Poppins", BodyFont: "Nunito",
		HeadingScale: 100, BodyScale: 100, SectionSpacing: 64, ContentWidth: 1152, CornerRadius: 18, BorderWidth: 1, Shadow: "medium",
		Schemes: []Scheme{
			sc("scheme-1", "Default", "#fffbf5", "#500724", "#6b2145", "#be123c", "#ffffff", "#b45309", "#f3e6dd"),
			sc("scheme-2", "Bold", "#9d174d", "#ffffff", "#fce7f3", "#fbbf24", "#9d174d", "#fbbf24", "rgba(255,255,255,.2)"),
		},
	},
}

// LookByID returns the curated look with this id (used by the AI assistant's
// apply_look op — the model only names a look; the trusted palette comes from here).
func LookByID(id string) (Look, bool) {
	for _, l := range curatedLooks {
		if l.ID == id {
			return l, true
		}
	}
	return Look{}, false
}

// --- registry descriptor (the editor's "Theme settings" panel) ---

// SchemeRole names one editable colour role in a scheme. Contrast names the role this
// one is AA-enforced against (so the editor can warn live), empty when unenforced.
type SchemeRole struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Contrast string `json:"contrast,omitempty"`
}

// schemeRoles is the 7-role contract (order = the panel's field order).
var schemeRoles = []SchemeRole{
	{ID: "background", Label: "Background"},
	{ID: "heading", Label: "Heading"},
	{ID: "text", Label: "Body text", Contrast: "background"},
	{ID: "button", Label: "Button"},
	{ID: "on_button", Label: "Button label", Contrast: "button"},
	{ID: "accent", Label: "Accent"},
	{ID: "border", Label: "Border"},
}

// NumberControl describes a numeric token for the editor: slider bounds + the value the
// renderer uses when the token is left unset.
type NumberControl struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	Step    int    `json:"step"`
	Default int    `json:"default"`
	Unit    string `json:"unit,omitempty"`
}

// ThemeControls is the design-system half of the registry: everything the global
// "Theme settings" panel needs (distinct from per-section settings). Served inside
// RegistryView so one cached GET /api/website/registry describes the whole editor.
type ThemeControls struct {
	SchemeRoles []SchemeRole    `json:"scheme_roles"`
	MinSchemes  int             `json:"min_schemes"`
	MaxSchemes  int             `json:"max_schemes"`
	ContrastMin float64         `json:"contrast_min"`
	Fonts       []string        `json:"fonts"`
	Shadows     []string        `json:"shadows"`
	Tokens      []NumberControl `json:"tokens"`
	Looks       []Look          `json:"looks"`
}

// ThemeControlsView returns the theme-controls descriptor (pure, static, 0 tokens).
func ThemeControlsView() ThemeControls {
	return ThemeControls{
		SchemeRoles: schemeRoles,
		MinSchemes:  1,
		MaxSchemes:  maxSchemesPerSite,
		ContrastMin: contrastAA,
		Fonts:       append([]string(nil), allowedFonts...),
		Shadows:     append([]string(nil), shadowLevels...),
		Tokens: []NumberControl{
			{ID: "heading_scale", Label: "Heading size", Min: headingScaleMin, Max: headingScaleMax, Step: headingScaleStep, Default: headingScaleDefault, Unit: "%"},
			{ID: "body_scale", Label: "Body size", Min: bodyScaleMin, Max: bodyScaleMax, Step: bodyScaleStep, Default: bodyScaleDefault, Unit: "%"},
			{ID: "section_spacing", Label: "Section spacing", Min: sectionSpacingMin, Max: sectionSpacingMax, Step: sectionSpacingStep, Default: sectionSpacingDefault, Unit: "px"},
			{ID: "content_width", Label: "Content width", Min: contentWidthMin, Max: contentWidthMax, Step: contentWidthStep, Default: contentWidthDefault, Unit: "px"},
			{ID: "corner_radius", Label: "Corner radius", Min: cornerRadiusMin, Max: cornerRadiusMax, Step: cornerRadiusStep, Default: cornerRadiusDefault, Unit: "px"},
			{ID: "border_width", Label: "Border width", Min: borderWidthMin, Max: borderWidthMax, Step: borderWidthStep, Default: borderWidthDefault, Unit: "px"},
		},
		Looks: curatedLooks,
	}
}
