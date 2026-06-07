package website

import (
	"regexp"
	"strings"
)

// Template is a hand-built static design (the React component lives in the web/
// frontend). The registry here is the SOURCE OF TRUTH the generator and the API
// share: it names the templates, the business types they suit, and the default
// section order the generator should produce. Adding a template = add a row here
// + the matching React component (D7: 3–4 polished templates, 0 tokens forever).
type Template struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	BusinessType string   `json:"business_type"` // salon | boutique | food | generic
	Description  string   `json:"description"`   // shown in the gallery + steers AI template choice
	Sections     []string `json:"sections"`      // default section order for generation
}

// Templates is the v1 set. Each covers a business archetype; "generic" is the
// catch-all. The section lists are the generator's starting layout (the owner
// can reorder/add/remove later — all 0-token edits).
var Templates = []Template{
	{
		ID:           "salon-elegant",
		Name:         "Salon Elegant",
		BusinessType: "salon",
		Description:  "Warm, refined layout for salons, spas, barbers and clinics — services with prices and an easy way to book on WhatsApp.",
		Sections:     []string{"hero", "services", "about", "testimonials", "contact"},
	},
	{
		ID:           "boutique-grid",
		Name:         "Boutique Grid",
		BusinessType: "boutique",
		Description:  "Product-forward grid for boutiques, brands and retail — a clean catalogue with photos and prices.",
		Sections:     []string{"hero", "services", "gallery", "about", "contact"},
	},
	{
		ID:           "food-menu",
		Name:         "Food Menu",
		BusinessType: "food",
		Description:  "Appetising layout for restaurants, cafés, cloud kitchens and home chefs — a menu with prices and quick ordering.",
		Sections:     []string{"hero", "services", "gallery", "testimonials", "contact"},
	},
	{
		ID:           "simple-one-page",
		Name:         "Simple One-Page",
		BusinessType: "generic",
		Description:  "A flexible single-page site for any business — tell your story, show what you offer, and let customers reach you.",
		Sections:     []string{"hero", "about", "services", "contact"},
	},
}

// TemplateByID returns the template and whether it exists.
func TemplateByID(id string) (Template, bool) {
	for _, t := range Templates {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// TemplateExists reports whether id names a known template (used by Validate).
func TemplateExists(id string) bool {
	_, ok := TemplateByID(id)
	return ok
}

// ThemePreset is a hand-designed colour + font combination (0 tokens — the owner
// picks a swatch). Generation never invents colours; it picks a preset name and
// the server fills in the exact values.
type ThemePreset struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Primary string `json:"primary"`
	Accent  string `json:"accent"`
	Font    string `json:"font"`
}

// ThemePresets is the v1 swatch set.
var ThemePresets = []ThemePreset{
	{ID: "warm-rose", Name: "Warm Rose", Primary: "#b45309", Accent: "#f59e0b", Font: "Poppins"},
	{ID: "emerald-fresh", Name: "Emerald Fresh", Primary: "#047857", Accent: "#10b981", Font: "Inter"},
	{ID: "royal-indigo", Name: "Royal Indigo", Primary: "#4338ca", Accent: "#818cf8", Font: "Poppins"},
	{ID: "midnight-gold", Name: "Midnight Gold", Primary: "#1e293b", Accent: "#eab308", Font: "Playfair Display"},
	{ID: "coral-blush", Name: "Coral Blush", Primary: "#e11d48", Accent: "#fb7185", Font: "Nunito"},
	{ID: "ocean-blue", Name: "Ocean Blue", Primary: "#0369a1", Accent: "#38bdf8", Font: "Inter"},
}

// ThemeByPreset returns the full theme for a preset id, or false if unknown.
func ThemeByPreset(id string) (Theme, bool) {
	for _, p := range ThemePresets {
		if p.ID == id {
			return Theme{Preset: p.ID, Primary: p.Primary, Accent: p.Accent, Font: p.Font}, true
		}
	}
	return Theme{}, false
}

// resolveTheme fills missing colour/font from the preset, so the stored theme is
// always complete even if the client only sent a preset id.
func resolveTheme(t Theme) Theme {
	if base, ok := ThemeByPreset(t.Preset); ok {
		if t.Primary == "" {
			t.Primary = base.Primary
		}
		if t.Accent == "" {
			t.Accent = base.Accent
		}
		if t.Font == "" {
			t.Font = base.Font
		}
	}
	return t
}

// --- slugs ---

var (
	slugStrip    = regexp.MustCompile(`[^a-z0-9]+`)
	slugValidRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)
	reservedSlug = map[string]bool{
		"www": true, "app": true, "api": true, "admin": true, "chat": true,
		"public": true, "storefront": true, "login": true, "signup": true,
		"dashboard": true, "settings": true, "help": true, "static": true,
		"assets": true, "mail": true, "blog": true, "shop": true, "support": true,
	}
)

// Slugify turns a business name into a URL-safe subdomain label.
func Slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugStrip.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

// ValidSlug reports whether a slug is well-formed and not reserved. Slugs map to
// <slug>.onlinedukan.in, so reserved infra names are blocked (no path traversal,
// no clashing with app subdomains).
func ValidSlug(s string) bool {
	return slugValidRe.MatchString(s) && !reservedSlug[s]
}
