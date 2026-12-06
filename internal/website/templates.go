package website

import (
	"regexp"
	"strconv"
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
	BusinessType string   `json:"business_type"` // primary fit — GUIDANCE, not a lock (every style works for any business)
	BestFor      []string `json:"best_for"`      // short "great for…" tags shown in the picker so the owner can choose with clarity
	Description  string   `json:"description"`   // shown in the gallery + steers AI template choice
	Sections     []string `json:"sections"`      // default section order for generation
	// DefaultLook is the coherence map (WEBSITE_TEMPLATE_REFRESH_SPEC §5): the curated
	// look id (looks.go) that pairs best with this template's vibe. Generation seeds
	// this palette when the AI leaves the look empty (resolveThemeChoice), and the
	// compose prompt echoes the pairing so the AI's own pick trends coherent — a
	// template + look never clash. Every row sets a real curated-look id
	// (TestTemplateDefaultLooks pins that DefaultLookForTemplate resolves for all).
	DefaultLook string `json:"default_look"`
}

// Templates is the v1 set — presented as VISUAL STYLES (not business types), so
// the builder never feels locked to "salon/boutique". Every style is a full
// e-commerce storefront (header nav, product grid, quick-view modal, cart,
// checkout) and works for any business. The section lists are the generator's
// starting layout (the owner can reorder/add/remove later — all 0-token edits).
var Templates = []Template{
	{
		ID:           "classic-store",
		Name:         "Classic Store",
		BusinessType: "general",
		BestFor:      []string{"New or general stores", "Products & services together", "A safe first website"},
		Description:  "A clean, classic storefront — bold hero, product grid, story and contact. A safe, professional look for any business.",
		Sections:     []string{"hero", "services", "about", "testimonials", "contact"},
		DefaultLook:  "clean-retail",
	},
	{
		ID:           "modern-grid",
		Name:         "Modern Grid",
		BusinessType: "retail",
		BestFor:      []string{"Product-led shops", "Boutiques & retail", "Lots of photos"},
		Description:  "Image-forward and modern — puts your products front and centre in a tidy grid, with a gallery.",
		Sections:     []string{"hero", "services", "gallery", "about", "contact"},
		DefaultLook:  "clean-retail",
	},
	{
		ID:           "elegant",
		Name:         "Elegant",
		BusinessType: "services",
		BestFor:      []string{"Salons & spas", "Clinics & premium services", "A refined, editorial look"},
		Description:  "Refined and editorial, with generous spacing — great for premium brands and services.",
		Sections:     []string{"hero", "about", "services", "testimonials", "contact"},
		DefaultLook:  "warm-handmade",
	},
	{
		ID:           "minimal",
		Name:         "Minimal",
		BusinessType: "personal",
		BestFor:      []string{"Simple one-page sites", "Personal brands & freelancers", "Portfolios"},
		Description:  "A simple, fast one-page site — your story, what you offer, and how to reach you.",
		Sections:     []string{"hero", "services", "about", "contact"},
		DefaultLook:  "minimal-mono",
	},
	{
		ID:           "bold-shop",
		Name:         "Bold Shop",
		BusinessType: "food",
		BestFor:      []string{"Restaurants & cafés", "Food, bakery & sweets", "Bold, vibrant brands"},
		Description:  "Vibrant and appetising — a full-width banner hero, image-led tiles and a gallery. Built to make food and products look irresistible.",
		Sections:     []string{"hero", "services", "gallery", "about", "testimonials", "contact"},
		DefaultLook:  "bold-food",
	},
	{
		ID:           "warm-craft",
		Name:         "Warm Craft",
		BusinessType: "homemade",
		BestFor:      []string{"Home chefs & tiffin", "Handmade & artisan", "Cosy, personal brands"},
		Description:  "Warm and homely, with soft rounded cards and generous spacing — perfect for home chefs, handmade goods and small personal brands.",
		Sections:     []string{"hero", "about", "services", "testimonials", "contact"},
		DefaultLook:  "warm-handmade",
	},
	{
		ID:           "fresh-market",
		Name:         "Fresh Market",
		BusinessType: "grocery",
		BestFor:      []string{"Grocery & kirana", "Organic & produce", "Dairy & daily needs"},
		Description:  "Bright and fresh, with a dense category grid — built for groceries, organic stores and daily-needs shops where people scan lots of items fast.",
		Sections:     []string{"hero", "services", "gallery", "about", "contact"},
		DefaultLook:  "fresh-grocery",
	},
	{
		ID:           "studio-folio",
		Name:         "Studio Folio",
		BusinessType: "portfolio",
		BestFor:      []string{"Photographers & artists", "Portfolios & lookbooks", "Creators & designers"},
		Description:  "A gallery-first lookbook — large imagery, editorial type and lots of breathing room. Ideal for photographers, artists and visual portfolios.",
		Sections:     []string{"hero", "gallery", "services", "about", "contact"},
		DefaultLook:  "minimal-mono",
	},
	{
		ID:           "care-clinic",
		Name:         "Care Clinic",
		BusinessType: "clinic",
		BestFor:      []string{"Clinics & dental", "Wellness & physio", "Trust-first services"},
		Description:  "Calm and trustworthy — services, hours and credentials up front. Made for clinics, dentists, wellness and healthcare practices.",
		Sections:     []string{"hero", "services", "about", "testimonials", "contact"},
		DefaultLook:  "clinical-trust",
	},
	{
		ID:           "boutique-luxe",
		Name:         "Boutique Luxe",
		BusinessType: "luxe",
		BestFor:      []string{"Jewellery & premium", "Designer fashion", "Editorial brands"},
		Description:  "A premium editorial look — full-bleed imagery, refined uppercase type and sharp lines. For jewellery, designer fashion and luxury brands.",
		Sections:     []string{"hero", "gallery", "services", "testimonials", "contact"},
		DefaultLook:  "jewellery-luxe",
	},
	// --- new templates (WEBSITE_TEMPLATE_REFRESH_SPEC §4) — fill real vibe gaps the
	// existing 10 miss. New ids, so no freeze concern (no live store is on them). Each
	// pairs with a curated DefaultLook (§5) and a business type wired into recipeFor.
	{
		ID:           "bold-modern",
		Name:         "Bold Modern",
		BusinessType: "dtc",
		BestFor:      []string{"D2C & brand stores", "Electronics & gadgets", "Fitness & apparel"},
		Description:  "High-contrast and brand-led — big expressive type, generous whitespace and sharp lines. Made for D2C brands, electronics, gadgets and fitness or apparel labels.",
		Sections:     []string{"hero", "services", "gallery", "about", "contact"},
		DefaultLook:  "clean-retail",
	},
	{
		ID:           "editorial-lux",
		Name:         "Editorial Lux",
		BusinessType: "lifestyle",
		BestFor:      []string{"Skincare & wellness", "Premium home & décor", "Slow-fashion & ateliers"},
		Description:  "Magazine-style and refined — asymmetric image-and-text rhythm, a big serif display and wide margins. For skincare, wellness, premium décor and slow-fashion brands.",
		Sections:     []string{"hero", "about", "gallery", "services", "contact"},
		DefaultLook:  "premium-editorial",
	},
	{
		ID:           "playful-pop",
		Name:         "Playful Pop",
		BusinessType: "playful",
		BestFor:      []string{"Bakeries & desserts", "Kids, toys & gifting", "Cafés & home bakers"},
		Description:  "Fun, rounded and colourful — chunky display type, big soft cards and warm energy. Perfect for bakeries, dessert shops, kids and gifting brands and cafés.",
		Sections:     []string{"hero", "services", "gallery", "about", "contact"},
		DefaultLook:  "festive-vibrant",
	},
}

// DefaultLookForTemplate returns the curated look paired with a template in the
// coherence map (WEBSITE_TEMPLATE_REFRESH_SPEC §5). ok=false for an unknown template
// or (defensively) one whose DefaultLook is not a curated look id — the caller then
// falls back to today's neutral synthesis. This is the single, data-driven source the
// compose path (resolveThemeChoice) and the generation prompt both read.
func DefaultLookForTemplate(templateID string) (Look, bool) {
	t, ok := TemplateByID(templateID)
	if !ok {
		return Look{}, false
	}
	return LookByID(t.DefaultLook)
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
		// Vertical CRMs served by the web app (PETSHOP_PLAN §5b).
		"pets": true, "clinic": true,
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
// <slug>.smartseller.in, so reserved infra names are blocked (no path traversal,
// no clashing with app subdomains).
func ValidSlug(s string) bool {
	return slugValidRe.MatchString(s) && !reservedSlug[s]
}

// --- page handles (S9) ---

// pageSlugValidRe validates a STOREFRONT PAGE handle (a path segment under a store,
// e.g. /about, /policies/refund-policy) — a DIFFERENT namespace from ValidSlug's
// subdomain labels. Per WEBSITE_V4_S9 §6 (`^[a-z0-9-]{1,40}$`), but tightened to reject
// leading/trailing/all-hyphen forms so a derived or supplied handle can never become a
// broken URL. 1–40 chars; short handles (e.g. "us") are allowed (unlike the 3-char
// subdomain floor).
var pageSlugValidRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)

// reservedPageSlug blocks page handles that would collide with the storefront's own
// routes (WEBSITE_V4_S9 §6). Policy pages live UNDER /policies/, so "policies" itself is
// reserved; individual policy handles (refund-policy, …) are fine. "_next"/"" can't match
// the regex but are listed for documentation + defence in depth.
var reservedPageSlug = map[string]bool{
	"p": true, "cart": true, "account": true, "checkout": true,
	"storefront": true, "api": true, "_next": true, "policies": true, "": true,
}

// ValidPageSlug reports whether a page handle is well-formed and not a reserved
// storefront route.
func ValidPageSlug(s string) bool {
	return pageSlugValidRe.MatchString(s) && !reservedPageSlug[s]
}

// --- product handles (S9) ---

// ProductHandle is the storefront product-page path segment: slugify(name) + "-" + id.
// The trailing id makes it unique AND rename-safe — ParseProductHandle keys off the id
// and ignores the slug prefix, so renaming a product never 404s an indexed URL (the old
// link resolves; the server 301s to the new canonical handle). A name that slugifies to
// nothing yields the bare id.
func ProductHandle(name string, id int64) string {
	base := Slugify(name)
	if base == "" {
		return strconv.FormatInt(id, 10)
	}
	return base + "-" + strconv.FormatInt(id, 10)
}

// ParseProductHandle extracts the product id from a handle by splitting on the LAST '-'
// (the slug prefix is ignored — rename-safe). ok=false when there is no positive integer
// id suffix, so a malformed handle fails closed (→ 404 at the caller).
func ParseProductHandle(handle string) (int64, bool) {
	handle = strings.TrimSpace(handle)
	idStr := handle
	if i := strings.LastIndex(handle, "-"); i >= 0 {
		idStr = handle[i+1:]
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
