package website

// The S6 section library (WEBSITE_V4_S6_SECTIONS_SPEC §1-8): seven new section types —
// personality + proof — folded into sectionRegistry by registry.go's init() after the
// legacy 7 and the S4 wave. Each is data-only (0-token render), mobile-first, and
// freeze-safe: a legacy config never carries these types, so nothing here changes a
// legacy render. The block/settings VALIDATORS live in blocks.go + registry_validate.go
// (embed.go owns the YouTube/Instagram cages); this file is the DEFINITIONS.
//
// The gallery §8 upgrade is additive-and-empty-inherits and edits the EXISTING gallery
// SectionDef in registry.go (not here) — the one legacy type S6 extends.

// Section type ids (stable — the frontend renderer keys off these EXACT strings). Kept as
// consts so the defs, blocks.go's keepBlock rules, and any switch share one spelling.
const (
	typeBeforeAfter    = "before-after"
	typeInstagramEmbed = "instagram-embed"
	typeVideo          = "video"
	typeFAQ            = "faq"
	typeImageWithText  = "image-with-text"
	typeMulticolumn    = "multicolumn"
	typeTeam           = "team"
)

// ratioOptions is the shared aspect-ratio enum used by before-after + image-with-text.
func ratioOptions() []Option { return opts("4-3", "1-1", "16-9", "3-4") }

// s6SectionDefs is appended to sectionRegistry in registry.go init(). Every entry ships a
// non-empty preset so "Add section" never yields a grey box (the add-section contract,
// enforced by ValidateRegistry — presets with an empty embed url show a designed
// placeholder in the editor per §0.5, which is intentional, not empty).
var s6SectionDefs = []SectionDef{
	beforeAfterDef,
	instagramEmbedDef,
	videoDef,
	faqDef,
	imageWithTextDef,
	multicolumnDef,
	teamDef,
}

// 1 · before-after — paired-image comparison driven by a native range input. No blocks.
var beforeAfterDef = SectionDef{
	Type: typeBeforeAfter, Label: "Before & after",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "See the transformation"},
		{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
		{ID: "before_image", Label: "Before image", Kind: KindImage},
		{ID: "after_image", Label: "After image", Kind: KindImage},
		{ID: "before_label", Label: "Before label", Kind: KindText, MaxLen: maxCompareLabel, Default: "Before"},
		{ID: "after_label", Label: "After label", Kind: KindText, MaxLen: maxCompareLabel, Default: "After"},
		{ID: "ratio", Label: "Aspect ratio", Kind: KindSelect, Default: "4-3", Options: ratioOptions()},
		{ID: "start", Label: "Start position", Kind: KindRange, Min: 0, Max: 100, Step: 5, Unit: "%", Default: 50},
		{ID: "mobile_layout", Label: "On mobile", Kind: KindSelect, Default: "slider", Options: opts("slider", "stack")},
	},
	Presets: []Preset{{
		ID: "before-after-default", Name: "Before & after",
		Settings: map[string]any{
			"heading": "See the transformation", "subheading": "Drag the slider to compare.",
			"before_label": "Before", "after_label": "After", "ratio": "4-3", "start": 50, "mobile_layout": "slider",
		},
	}},
}

// 2 · instagram-embed — one post/reel; heading/caption OUTSIDE the frame. url routes to
// safeInstagramEmbed via Embed:"instagram" (AllowHosts = input-host defense-in-depth).
var instagramEmbedDef = SectionDef{
	Type: typeInstagramEmbed, Label: "Instagram post",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "From our Instagram"},
		{ID: "url", Label: "Instagram post / reel link", Kind: KindEmbedURL, Embed: embedInstagram, AllowHosts: instagramEmbedHosts,
			Help: "Paste the link to a public Instagram post or reel."},
		{ID: "caption", Label: "Caption", Kind: KindTextarea, MaxLen: maxCaption},
		{ID: "media_type", Label: "Media type", Kind: KindSelect, Default: "post", Options: opts("post", "reel")},
		{ID: "handle", Label: "Handle", Kind: KindText, MaxLen: 30, Help: "Optional — e.g. @yourbusiness."},
	},
	Presets: []Preset{{
		ID: "instagram-embed-default", Name: "Instagram post",
		Settings: map[string]any{
			"heading": "From our Instagram", "media_type": "post",
			"caption": "A recent moment from our feed.",
		},
	}},
}

// 3 · video — YouTube (youtube-nocookie), facade-first. url routes to safeYouTubeEmbed via
// Embed:"youtube"; accept the friendly URL — the normalizer derives the nocookie src.
var videoDef = SectionDef{
	Type: typeVideo, Label: "Video",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Watch how it works"},
		{ID: "url", Label: "YouTube link", Kind: KindEmbedURL, Embed: embedYouTube, AllowHosts: youTubeEmbedHosts,
			Help: "Paste any YouTube link (watch, youtu.be, shorts, or embed)."},
		{ID: "caption", Label: "Caption", Kind: KindTextarea, MaxLen: maxCaption},
		// Slice-C display option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 17) — reuses rich-text's
		// width enum. "narrow" (default) = today's max-w-3xl; "wide" = max-w-5xl. Appearance:true
		// ⇒ omitted from compose/critique, shown in the Assist focused vocab.
		{ID: "width", Label: "Width", Kind: KindSelect, Appearance: true, Default: "narrow", Options: opts("narrow", "wide")},
	},
	Presets: []Preset{{
		ID: "video-default", Name: "Video",
		Settings: map[string]any{
			"heading": "Watch how it works", "caption": "A quick look at what we do.",
		},
	}},
}

// 4 · faq — accordion (native <details>). item requires question (keepBlock drops empty).
var faqDef = SectionDef{
	Type: typeFAQ, Label: "FAQ",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Frequently asked questions"},
		{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
		{ID: "first_open", Label: "Open the first answer", Kind: KindCheckbox, Default: true},
		{ID: "layout", Label: "Layout", Kind: KindSelect, Default: "list", Options: opts("list", "two-col")},
	},
	Blocks: []BlockDef{
		{Type: "item", Label: "Question", Max: maxFAQItems, Settings: []Setting{
			{ID: "question", Label: "Question", Kind: KindText, MaxLen: maxFAQQuestion},
			{ID: "answer", Label: "Answer", Kind: KindTextarea, MaxLen: maxFAQAnswer},
		}},
	},
	Presets: []Preset{{
		ID: "faq-default", Name: "FAQ",
		Settings: map[string]any{"heading": "Frequently asked questions", "first_open": true, "layout": "list"},
		Blocks: []PresetBlock{
			{Type: "item", Settings: map[string]any{"question": "Do you offer Cash on Delivery?", "answer": "Yes — COD is available across most pin codes, right at checkout."}},
			{Type: "item", Settings: map[string]any{"question": "How long does delivery take?", "answer": "Most orders arrive within 3–5 working days."}},
			{Type: "item", Settings: map[string]any{"question": "What is your return policy?", "answer": "Unused items can be returned within 7 days of delivery."}},
		},
	}},
}

// 5 · image-with-text — flexible layout primitive. button shows only when button_label is
// set; button_link is KindURL (https-only, unsafe schemes dropped). No blocks.
var imageWithTextDef = SectionDef{
	Type: typeImageWithText, Label: "Image with text",
	Settings: []Setting{
		{ID: "image", Label: "Image", Kind: KindImage},
		{ID: "image_side", Label: "Image side", Kind: KindSelect, Default: "left", Options: opts("left", "right")},
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Crafted with care"},
		{ID: "body", Label: "Text", Kind: KindTextarea, MaxLen: maxIWTBody},
		{ID: "button_label", Label: "Button label", Kind: KindText, MaxLen: maxBadgeLabel, Help: "Leave empty for no button."},
		{ID: "button_link", Label: "Button link", Kind: KindURL, MaxLen: maxSubheading},
		{ID: "ratio", Label: "Image ratio", Kind: KindSelect, Default: "4-3", Options: ratioOptions()},
	},
	Presets: []Preset{{
		ID: "image-with-text-default", Name: "Image with text",
		Settings: map[string]any{
			"heading":    "Crafted with care",
			"body":       "Every piece is made by hand in small batches, so you get something genuinely special.",
			"image_side": "left", "ratio": "4-3",
		},
	}},
}

// 6 · multicolumn — 2-4 value-prop columns. columns clamps to block count (min 2) at
// render; icons extend the trust-strip BadgeIcon map (frontend).
var multicolumnDef = SectionDef{
	Type: typeMulticolumn, Label: "Value columns",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Why shop with us"},
		{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
		{ID: "columns", Label: "Columns", Kind: KindSelect, Default: "3", Options: opts("2", "3", "4")},
		// Slice-C display options (WEBSITE_SECTION_OPTIONS_SPEC §3 row 20). Defaults are TODAY's
		// render — centred columns, plain icons — so an unset section is byte-identical. "left"
		// left-aligns each column; "badge" wraps the icon in a 48px accent-tinted chip.
		// Appearance:true ⇒ omitted from compose/critique, shown in the Assist focused vocab.
		{ID: "align", Label: "Alignment", Kind: KindSelect, Appearance: true, Default: "center", Options: opts("center", "left")},
		{ID: "icon_style", Label: "Icon style", Kind: KindSelect, Appearance: true, Default: "plain", Options: opts("plain", "badge")},
	},
	Blocks: []BlockDef{
		{Type: "column", Label: "Column", Max: maxColumns, Settings: []Setting{
			{ID: "icon", Label: "Icon", Kind: KindSelect, Default: "star",
				Options: opts("none", "star", "truck", "shield", "heart", "leaf", "clock", "sparkle", "gift", "check", "phone", "pin")},
			{ID: "title", Label: "Title", Kind: KindText, MaxLen: maxColTitle},
			{ID: "text", Label: "Text", Kind: KindTextarea, MaxLen: maxColText},
		}},
	},
	Presets: []Preset{{
		ID: "multicolumn-default", Name: "Value columns",
		Settings: map[string]any{"heading": "Why shop with us", "columns": "3"},
		Blocks: []PresetBlock{
			{Type: "column", Settings: map[string]any{"icon": "truck", "title": "Fast delivery", "text": "Quick, reliable dispatch across India."}},
			{Type: "column", Settings: map[string]any{"icon": "leaf", "title": "Made with care", "text": "Thoughtfully sourced and honestly made."}},
			{Type: "column", Settings: map[string]any{"icon": "shield", "title": "Shop with confidence", "text": "Secure checkout and easy returns."}},
		},
	}},
}

// 7 · team — a NEW section (deliberately NOT grafted onto legacy `about` — freeze risk).
// member requires name (keepBlock drops empty); a no-photo member becomes an initials
// monogram at render, never a grey box.
var teamDef = SectionDef{
	Type: typeTeam, Label: "Team",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Meet the team"},
		{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxSubheading},
		{ID: "layout", Label: "Layout", Kind: KindSelect, Default: "grid", Options: opts("grid", "row")},
		{ID: "shape", Label: "Photo shape", Kind: KindSelect, Default: "circle", Options: opts("circle", "rounded")},
	},
	Blocks: []BlockDef{
		{Type: "member", Label: "Member", Max: maxTeamMembers, Settings: []Setting{
			{ID: "photo", Label: "Photo", Kind: KindImage},
			{ID: "name", Label: "Name", Kind: KindText, MaxLen: maxTeamName},
			{ID: "role", Label: "Role", Kind: KindText, MaxLen: maxTeamRole},
			{ID: "bio", Label: "Bio", Kind: KindTextarea, MaxLen: maxTeamBio},
		}},
	},
	Presets: []Preset{{
		ID: "team-default", Name: "Team",
		Settings: map[string]any{"heading": "Meet the team", "layout": "grid", "shape": "circle"},
		Blocks: []PresetBlock{
			{Type: "member", Settings: map[string]any{"name": "Priya Sharma", "role": "Founder"}},
			{Type: "member", Settings: map[string]any{"name": "Aarav Mehta", "role": "Colourist"}},
			{Type: "member", Settings: map[string]any{"name": "Neha Rao", "role": "Skin Therapist"}},
		},
	}},
}
