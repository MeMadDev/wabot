package website

// The SECTION REGISTRY is the single source of truth for what a website section
// is: its editable settings, its repeatable blocks, and its presets. Go is the
// authority; the editor consumes it verbatim from GET /api/website/registry and
// hand-writes matching TS renderers, with a CI contract test both directions
// (WEBSITE_V4_PLAN §8.1). The settings vocabulary below is the API FOREVER — add
// kinds with care, never repurpose one.
//
// This ticket (S2) registers the EXISTING 7 legacy types describing their CURRENT
// fields, so they flow through one registry-driven validation. It deliberately
// adds NO new section types (that is S4) — but it proves the registry can carry
// richer types via ValidateValue (every setting kind), typed blocks with max
// counts, and preset validity (see registry_test.go).

// SettingKind enumerates the editor controls / server validators a setting can
// use. This closed set is the shared Go↔TS contract; ValidateValue below handles
// every member, and an unknown kind is rejected.
type SettingKind string

const (
	KindText        SettingKind = "text"         // single-line copy
	KindTextarea    SettingKind = "textarea"     // multi-line plain copy
	KindRichText    SettingKind = "richtext"     // multi-line (sanitized rich copy — flat string today)
	KindImage       SettingKind = "image"        // uploaded/hosted URL + optional focal point
	KindColorScheme SettingKind = "color_scheme" // references a global scheme id (schemes land in S3)
	KindRange       SettingKind = "range"        // numeric slider (Min/Max/Step/Unit)
	KindSelect      SettingKind = "select"       // one of Options
	KindCheckbox    SettingKind = "checkbox"     // bool toggle
	KindProductList SettingKind = "product_list" // ids from the shared catalogue
	KindURL         SettingKind = "url"          // http(s) outbound link (<a href>)
	KindDate        SettingKind = "date"         // ISO yyyy-mm-dd (offer end dates); "" or a parseable date
	KindEmbedURL    SettingKind = "embed_url"    // https <iframe src>, host-allow-listed (S4: Google Maps only)
)

// settingKinds is the ordered vocabulary served to the editor + used to validate
// registry definitions. Order is stable (the TS enum mirrors it) — new kinds are
// APPENDED, never inserted, so an existing frontend index never shifts.
var settingKinds = []SettingKind{
	KindText, KindTextarea, KindRichText, KindImage, KindColorScheme,
	KindRange, KindSelect, KindCheckbox, KindProductList, KindURL,
	KindDate, KindEmbedURL,
}

// SettingKinds returns a copy of the full setting-kind vocabulary (the TS enum).
func SettingKinds() []SettingKind { return append([]SettingKind(nil), settingKinds...) }

func validKind(k SettingKind) bool {
	for _, x := range settingKinds {
		if x == k {
			return true
		}
	}
	return false
}

// Option is one allowed value for a KindSelect setting.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Setting declares one editable field on a section (or a block). ID is the JSON
// key the value is stored under; Kind picks the control + validator. The bound
// fields apply per kind (MaxLen for text/url, MaxItems for product_list,
// Min/Max/Step/Unit for range, Options for select) — zero means unset.
type Setting struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Kind    SettingKind `json:"kind"`
	Help    string      `json:"help,omitempty"`
	Default any         `json:"default,omitempty"`

	// Appearance marks a pure-visual DISPLAY option (card style, carousel layout,
	// image aspect): the editor groups it under an "Appearance" header, and the
	// GENERATION vocab (compose/critique, generate.go) OMITS it — the AI designs
	// content + structure, owners tune appearance in the panel. Assist still sees
	// these in the FOCUSED section's vocab (assist_prompt.go passes forAssist=true),
	// so chat requests like "make my reviews slide" work. Every Appearance setting
	// MUST carry a Default that renders exactly today's output when unset (the
	// freeze law). The standing rule: any future Appearance:false addition ships
	// with an equal-or-greater vocab compaction — the 5,000-token tripwires are law.
	Appearance bool `json:"appearance,omitempty"`

	MaxLen   int      `json:"max_len,omitempty"`   // text/textarea/richtext/url/color_scheme rune cap
	MaxItems int      `json:"max_items,omitempty"` // product_list id cap
	Min      float64  `json:"min,omitempty"`       // range minimum
	Max      float64  `json:"max,omitempty"`       // range maximum
	Step     float64  `json:"step,omitempty"`      // range step
	Unit     string   `json:"unit,omitempty"`      // range display unit (px, %, …)
	Options  []Option `json:"options,omitempty"`   // select allowed values
	// AllowHosts is the KindEmbedURL host allow-list: the ONLY hostnames an
	// <iframe src> value may resolve to (https-only). Empty ⇒ every embed URL is
	// dropped to "". S4's sole embed is the Google-Maps iframe; security-auditor
	// owns the final cage (see safeEmbedURL / googleMapsEmbedHosts).
	AllowHosts []string `json:"allow_hosts,omitempty"`
	// Embed sub-types a KindEmbedURL setting so ValidateValue routes it to the right
	// cage (S6 §0.1): "" ⇒ safeEmbedURL — the Maps host-allow-list path, UNCHANGED;
	// "youtube" ⇒ safeYouTubeEmbed; "instagram" ⇒ safeInstagramEmbed. The YT/IG cages
	// EXTRACT a charset-constrained id and REBUILD a fixed-template src, so on those
	// settings AllowHosts is only defense-in-depth on the input host (embed.go).
	Embed string `json:"embed,omitempty"`
}

// BlockDef declares a repeatable typed sub-element of a section (Shopify's
// "blocks": a testimonial item, a gallery slide). Max bounds how many of this
// block type a section may contain.
type BlockDef struct {
	Type     string    `json:"type"`
	Label    string    `json:"label"`
	Max      int       `json:"max"`
	Settings []Setting `json:"settings"`
}

// Preset is a named, pre-filled starting point for a section — the "Add section"
// contract (§2 rule): adding a preset must never render an empty grey box.
// Settings holds default field values; Blocks holds starter blocks.
type Preset struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Settings map[string]any `json:"settings,omitempty"`
	Blocks   []PresetBlock  `json:"blocks,omitempty"`
}

// PresetBlock is one starter block inside a preset.
type PresetBlock struct {
	Type     string         `json:"type"`
	Settings map[string]any `json:"settings,omitempty"`
}

// SectionDef is the registry entry for one section type: its settings, the block
// types it accepts (with per-type max counts), and its presets.
type SectionDef struct {
	Type     string     `json:"type"`
	Label    string     `json:"label"`
	Legacy   bool       `json:"legacy"` // one of the original 7 shipped types
	Settings []Setting  `json:"settings"`
	Blocks   []BlockDef `json:"blocks,omitempty"`
	Presets  []Preset   `json:"presets"`
}

// setting/blockDef lookups keep validation readable.
func (d SectionDef) setting(id string) (Setting, bool) {
	for _, s := range d.Settings {
		if s.ID == id {
			return s, true
		}
	}
	return Setting{}, false
}

func (d SectionDef) blockDef(t string) (BlockDef, bool) {
	for _, b := range d.Blocks {
		if b.Type == t {
			return b, true
		}
	}
	return BlockDef{}, false
}

func (b BlockDef) setting(id string) (Setting, bool) {
	for _, s := range b.Settings {
		if s.ID == id {
			return s, true
		}
	}
	return Setting{}, false
}

// legacyItemBlock is the repeated element shared by legacy sections that carry
// Items (testimonials/features) — modeled once so the caps live in one place and
// match the historical Section.Items handling in Validate.
var legacyItemBlock = BlockDef{
	Type: "item", Label: "Item", Max: maxItems,
	Settings: []Setting{
		{ID: "title", Label: "Title", Kind: KindText, MaxLen: maxHeading},
		{ID: "body", Label: "Text", Kind: KindTextarea, MaxLen: maxItemBody},
		{ID: "author", Label: "Author", Kind: KindText, MaxLen: maxHeading},
	},
}

// sectionRegistry is the authoritative ordered list. Caps reference the package
// length constants so the registry and Validate share ONE source of truth for the
// numbers (byte-identical legacy trimming, provable and drift-proof).
var sectionRegistry = []SectionDef{
	{
		Type: "hero", Label: "Hero banner", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
			{ID: "cta", Label: "Button text", Kind: KindText, MaxLen: maxCTA},
			{ID: "image", Label: "Background image", Kind: KindImage},
			// S4 §8 hero extras — additive; every empty/"auto" value inherits today's
			// render, so an existing hero (nil Settings) stays byte-identical. Stored in
			// Section.Settings; the focal point rides the existing "image" KindImage value.
			{ID: "layout", Label: "Layout", Kind: KindSelect, Default: "auto",
				Options: opts("auto", "centered", "split", "banner", "editorial", "compact")},
			{ID: "overlay", Label: "Image overlay", Kind: KindRange, Min: 0, Max: 70, Step: 10, Unit: "%", Default: 45,
				Help: "Darkens a background image so overlaid text stays readable."},
			{ID: "content_align", Label: "Text alignment", Kind: KindSelect, Default: "auto",
				Options: opts("auto", "left", "center")},
		},
		Presets: []Preset{{
			ID: "hero-default", Name: "Hero banner",
			Settings: map[string]any{
				"heading":    "Welcome",
				"subheading": "Tell customers what you do — in one warm line.",
				"cta":        "Chat on WhatsApp",
			},
		}},
	},
	{
		Type: "services", Label: "Featured products", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
			{ID: "product_ids", Label: "Products", Kind: KindProductList, MaxItems: maxProductIDs},
			// Slice-A display options (WEBSITE_SECTION_OPTIONS_SPEC §4.1 — the product grid, the
			// #1 display gap). Every default is TODAY's exact render ("grid"/"auto"), so a services
			// section that sets none stays byte-identical (nil Settings — the S6 gallery guard);
			// the renderer diverges only when the owner picks a non-default value. All
			// Appearance:true ⇒ invisible to compose/critique, visible to the Assist focused vocab.
			{ID: "layout", Label: "Layout", Kind: KindSelect, Appearance: true, Default: "grid", Options: layoutOptions()},
			{ID: "columns", Label: "Columns", Kind: KindSelect, Appearance: true, Default: "auto", Options: opts("auto", "2", "3", "4")},
			{ID: "card_style", Label: "Card style", Kind: KindSelect, Appearance: true, Default: "auto", Options: cardStyleOptions()},
			{ID: "image_aspect", Label: "Image shape", Kind: KindSelect, Appearance: true, Default: "auto", Options: imageAspectOptions()},
		},
		Presets: []Preset{{
			ID: "services-default", Name: "Featured products",
			Settings: map[string]any{"heading": "What we offer"},
		}},
	},
	{
		Type: "gallery", Label: "Gallery", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
			{ID: "product_ids", Label: "Products to feature", Kind: KindProductList, MaxItems: maxProductIDs},
			// S6 §8 additive upgrade — focal + aspect lock + own-image blocks. Every
			// default is TODAY's exact output ("square" grid, "auto" 2/sm:3/lg:4), so a
			// gallery that sets none of these renders byte-identical: normalizeSettingsMap
			// / normalizeBlocks stay no-ops on the legacy section's nil Settings/Blocks
			// (proven by the golden test + TestValidate_GalleryUpgrade_ByteIdentityWhenEmpty).
			{ID: "aspect", Label: "Image shape", Kind: KindSelect, Default: "square",
				Options: opts("square", "portrait", "landscape", "wide")},
			{ID: "columns", Label: "Columns", Kind: KindSelect, Default: "auto",
				Options: opts("auto", "2", "3", "4"), Help: "Applies to the grid layout."},
			// Slice-B/C display options (WEBSITE_SECTION_OPTIONS_SPEC §4.4, §8). Defaults are
			// TODAY's render — "grid" layout and captions kept as alt-text only (show_captions
			// off) — so an unset gallery stays byte-identical (the S6 upgrade guard already keeps
			// nil Settings/Blocks a no-op). Appearance:true ⇒ omitted from compose/critique.
			{ID: "layout", Label: "Layout", Kind: KindSelect, Appearance: true, Default: "grid", Options: layoutOptions()},
			{ID: "show_captions", Label: "Show captions", Kind: KindCheckbox, Appearance: true, Default: false,
				Help: "Overlay each image's caption as a small pill (otherwise captions are alt-text only)."},
		},
		Blocks: []BlockDef{
			// Optional own images (render before product images at 0 tokens); focal per image.
			{Type: "image", Label: "Image", Max: maxGalleryImages, Settings: []Setting{
				{ID: "image", Label: "Image", Kind: KindImage},
				{ID: "caption", Label: "Caption", Kind: KindText, MaxLen: maxCaption},
			}},
		},
		Presets: []Preset{{
			ID: "gallery-default", Name: "Gallery",
			Settings: map[string]any{"heading": "Gallery"},
		}},
	},
	{
		Type: "about", Label: "About", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			{ID: "body", Label: "Text", Kind: KindRichText, MaxLen: maxBody},
			{ID: "image", Label: "Photo", Kind: KindImage},
			// Slice-B display options (WEBSITE_SECTION_OPTIONS_SPEC §4.5), mirroring image-with-text.
			// Defaults are TODAY's render — image on the left, 4:3 crop — so an unset about section
			// stays byte-identical (nil Settings; both ignored when the section has no image).
			// Appearance:true ⇒ invisible to compose/critique, visible to the Assist focused vocab.
			{ID: "image_side", Label: "Image side", Kind: KindSelect, Appearance: true, Default: "left", Options: opts("left", "right")},
			{ID: "ratio", Label: "Image ratio", Kind: KindSelect, Appearance: true, Default: "4-3", Options: ratioOptions()},
		},
		Presets: []Preset{{
			ID: "about-default", Name: "About us",
			Settings: map[string]any{
				"heading": "About us",
				"body":    "Share your story — who you are, what you make, and why customers love you.",
			},
		}},
	},
	{
		Type: "testimonials", Label: "Testimonials", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			// Slice-B display options (WEBSITE_SECTION_OPTIONS_SPEC §4.3). Both default to
			// TODAY's render ("grid", "auto" = sm:2/lg:3), so a testimonials section that sets
			// neither stays byte-identical (nil Settings — the S6 gallery guard); the renderer
			// diverges only on a non-default pick. Appearance:true ⇒ invisible to compose/
			// critique, visible to the Assist focused vocab ("make my reviews slide").
			{ID: "layout", Label: "Layout", Kind: KindSelect, Appearance: true, Default: "grid", Options: layoutOptions()},
			{ID: "columns", Label: "Columns", Kind: KindSelect, Appearance: true, Default: "auto", Options: opts("auto", "2", "3")},
		},
		Blocks: []BlockDef{legacyItemBlock},
		Presets: []Preset{{
			ID: "testimonials-default", Name: "Customer reviews",
			Settings: map[string]any{"heading": "What our customers say"},
			Blocks: []PresetBlock{
				{Type: "item", Settings: map[string]any{"body": "Absolutely lovely service — highly recommend!", "author": "Priya"}},
				{Type: "item", Settings: map[string]any{"body": "Great quality and so friendly.", "author": "Aarav"}},
			},
		}},
	},
	{
		Type: "contact", Label: "Contact", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
		},
		Presets: []Preset{{
			ID: "contact-default", Name: "Get in touch",
			Settings: map[string]any{"heading": "Get in touch", "subheading": "We'd love to hear from you."},
		}},
	},
	{
		Type: "cta", Label: "Call to action", Legacy: true,
		Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
			{ID: "body", Label: "Text", Kind: KindTextarea, MaxLen: maxBody},
			{ID: "cta", Label: "Button text", Kind: KindText, MaxLen: maxCTA},
			// Slice-B display option (WEBSITE_SECTION_OPTIONS_SPEC §4.6). Default "gradient" is
			// TODAY's btn→accent 135° band (byte-identical when unset); "solid" fills with the
			// scheme's button colour. Appearance:true ⇒ omitted from compose/critique.
			{ID: "style", Label: "Style", Kind: KindSelect, Appearance: true, Default: "gradient", Options: opts("gradient", "solid")},
		},
		Presets: []Preset{{
			ID: "cta-default", Name: "Call to action",
			Settings: map[string]any{"heading": "Ready to order?", "cta": "Chat on WhatsApp"},
		}},
	},
}

// schemeColorSetting is the per-section colour-scheme picker (Shopify's model: every
// section exposes a color_scheme dropdown). It references a Theme.Scheme id and maps to
// the flat Section.ColorScheme JSON key. Descriptive for the legacy types (they validate
// via flat Section fields + Config.Validate's scheme-ref check); S4's richer types will
// validate it through ValidateValue.
var schemeColorSetting = Setting{
	ID: "color_scheme", Label: "Color scheme", Kind: KindColorScheme,
	Help: "Which global colour scheme this section uses. Default = the site's first scheme.",
}

var sectionByType map[string]SectionDef

func init() {
	// Fold in the S4 section library (registry_sections.go) after the legacy 7, then the
	// S6 wave (registry_sections_s6.go), then the S9 wave (rich-text), then the S10 flex
	// composer (registry_sections_flex.go), so the ordered registry is
	// legacy-then-S4-then-S6-then-S9-then-flex and all flow through the same enrichment
	// below.
	sectionRegistry = append(sectionRegistry, s4SectionDefs...)
	sectionRegistry = append(sectionRegistry, s6SectionDefs...)
	sectionRegistry = append(sectionRegistry, s9SectionDefs...)
	sectionRegistry = append(sectionRegistry, flexSectionDefs...)
	// Every section supports the global colour-scheme picker. Append it once here (DRY)
	// so every section type inherits it automatically, then build the type index from
	// the enriched defs. This is descriptive only — legacy sections validate via their
	// flat Section.ColorScheme field and Config.Validate's scheme-ref check — so it can't
	// change a live render.
	for i := range sectionRegistry {
		sectionRegistry[i].Settings = append(sectionRegistry[i].Settings, schemeColorSetting)
	}
	sectionByType = make(map[string]SectionDef, len(sectionRegistry))
	for _, d := range sectionRegistry {
		sectionByType[d.Type] = d
	}
}

// RegistryDefs returns the ordered section definitions (read-only — callers must
// not mutate the shared slice).
func RegistryDefs() []SectionDef { return sectionRegistry }

// SectionDefByType returns the definition for a section type.
func SectionDefByType(t string) (SectionDef, bool) { d, ok := sectionByType[t]; return d, ok }

// HasSectionType reports whether the registry knows a section type — the closed
// set Validate uses to drop unknown/hallucinated sections (replaces the old
// hardcoded knownSectionTypes map).
func HasSectionType(t string) bool { _, ok := sectionByType[t]; return ok }

// ProductTemplateControls describes the product-page template panel for the editor
// (S9): the built-in defaults shown when a site has no custom template, plus the CLOSED
// trust-badge vocabulary the toggle set renders from — one source, no Go↔TS drift.
type ProductTemplateControls struct {
	Defaults    ProductTemplate `json:"defaults"`
	TrustBadges []string        `json:"trust_badges"`
}

// RegistryView is the JSON payload GET /api/website/registry returns.
type RegistryView struct {
	Sections     []SectionDef  `json:"sections"`
	SettingKinds []SettingKind `json:"setting_kinds"`
	// Theme is the design-system descriptor (scheme roles, token ranges, curated looks)
	// for the global "Theme settings" panel — Shopify's settings_schema.json vs section
	// {% schema %} split. See looks.go / ThemeControlsView.
	Theme ThemeControls `json:"theme"`
	// S9 multi-page: the "Add page" starter presets (About/Contact/policies) and the
	// product-page template panel descriptor. Additive — an editor that ignores them
	// behaves exactly as before.
	PagePresets     []PagePreset            `json:"page_presets"`
	ProductTemplate ProductTemplateControls `json:"product_template"`
}

// Registry returns the full registry view for the editor (authority for its
// settings panels, the add-section drawer, and the theme panel). Pure, 0 tokens.
func Registry() RegistryView {
	return RegistryView{
		Sections:     sectionRegistry,
		SettingKinds: SettingKinds(),
		Theme:        ThemeControlsView(),
		PagePresets:  PagePresets(),
		ProductTemplate: ProductTemplateControls{
			Defaults:    DefaultProductTemplate(),
			TrustBadges: ProductTrustBadgeIDs(),
		},
	}
}
