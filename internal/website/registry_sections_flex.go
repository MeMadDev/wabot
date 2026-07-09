package website

// The "flex" section (S10, founder-approved 2026-07-09): a typed LAYOUT COMPOSER — the
// safe alternative to AI-generated HTML. The AI (or the owner) arranges a small CLOSED
// set of block kinds (text / image / button / video / instagram / spacer) in 1-3
// columns, giving near-arbitrary layouts with ZERO new security surface:
//
//   - every value flows through the SAME registry machinery the S4/S6 waves proved
//     (ValidateValue + normalizeSettingsMap/normalizeBlocks — no new validator code);
//   - the two embeds reuse the S6 YouTube/Instagram cages VERBATIM (embed.go extracts
//     a charset-caged id and rebuilds a fixed-template src — a foreign URL → "");
//   - the button destination is a CLOSED enum (whatsapp = the store's WhatsApp deep
//     link, shop/contact = the home-page anchors) — NEVER a free URL, so no
//     attacker-influenced byte can reach an href through this section.
//
// Folded into sectionRegistry by registry.go's init() after the S9 wave. Data-only
// (0-token render), freeze-safe: a legacy config never carries this type, so nothing
// here changes a legacy render. The TSX renderer (parallel ticket) keys off the EXACT
// type/block/setting ids below.

// typeFlex is the stable id the frontend renderer keys off.
const typeFlex = "flex"

// Flex length caps + the per-kind block cap. Distinct names per the package convention
// even where a value coincides with an existing cap — the semantics differ, and a
// future tweak to one must not silently move another.
const (
	maxFlexTextHeading = 80  // text block heading
	maxFlexTextBody    = 600 // text block body
	maxFlexCaption     = 120 // image / video / instagram block caption
	maxFlexButtonLabel = 30  // button block label
	// maxFlexBlocks bounds the blocks a flex section carries. The registry machinery
	// enforces Max PER BLOCK TYPE (normalizeBlocks), so this is the per-kind cap; the
	// renderer additionally renders at most this many blocks in total (the "≤8 blocks"
	// section contract) — see the hand-back note.
	maxFlexBlocks = 8
)

// flexSectionDefs is appended to sectionRegistry in registry.go init(). It ships a
// non-empty preset so "Add section" never yields a grey box (the add-section contract;
// the preset's empty image block shows the editor's designed placeholder, which is
// intentional, not empty).
var flexSectionDefs = []SectionDef{
	flexDef,
}

// flex — the custom layout composer. Section settings pick the grid (1-3 columns) and
// vertical alignment; the blocks are the content. color_scheme rides in via the global
// enrichment in registry.go init(), like every other section.
var flexDef = SectionDef{
	Type: typeFlex, Label: "Custom layout",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading,
			Help: "Optional — shown above the layout."},
		{ID: "columns", Label: "Columns", Kind: KindSelect, Default: "2", Options: opts("1", "2", "3")},
		{ID: "align", Label: "Vertical alignment", Kind: KindSelect, Default: "top", Options: opts("top", "center")},
		// Slice-A display option (WEBSITE_SECTION_OPTIONS_SPEC §5 — the founder's "6 reels
		// sliding one by one"). "grid" (default) = today's exact 1/2/3-col grid; "carousel"
		// turns each block into a slide (slides-in-view follow the existing columns setting).
		// Appearance:true ⇒ invisible to compose/critique; the AI adds a reel strip via the
		// flex-reel-carousel preset (paid for by the KindImage vocab compaction), while Assist
		// can flip layout directly on the focused flex section ("make my reels slide").
		{ID: "layout", Label: "Layout", Kind: KindSelect, Appearance: true, Default: "grid", Options: layoutOptions()},
	},
	Blocks: []BlockDef{
		{Type: "text", Label: "Text", Max: maxFlexBlocks, Settings: []Setting{
			{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxFlexTextHeading},
			{ID: "body", Label: "Text", Kind: KindTextarea, MaxLen: maxFlexTextBody},
			{ID: "align", Label: "Alignment", Kind: KindSelect, Default: "left", Options: opts("left", "center")},
		}},
		{Type: "image", Label: "Image", Max: maxFlexBlocks, Settings: []Setting{
			{ID: "image", Label: "Image", Kind: KindImage},
			{ID: "ratio", Label: "Image ratio", Kind: KindSelect, Default: "4-3",
				Options: opts("1-1", "4-3", "16-9", "3-4")},
			{ID: "caption", Label: "Caption", Kind: KindText, MaxLen: maxFlexCaption},
		}},
		{Type: "button", Label: "Button", Max: maxFlexBlocks, Settings: []Setting{
			{ID: "label", Label: "Label", Kind: KindText, MaxLen: maxFlexButtonLabel},
			{ID: "style", Label: "Style", Kind: KindSelect, Default: "solid", Options: opts("solid", "outline")},
			// CLOSED destination enum — never a free URL (the security contract of this
			// section). The renderer maps the id to the href: whatsapp = the store's
			// WhatsApp deep link; shop / contact = the home-page anchors.
			{ID: "link", Label: "Links to", Kind: KindSelect, Default: "whatsapp",
				Options: opts("whatsapp", "shop", "contact")},
		}},
		{Type: "video", Label: "Video", Max: maxFlexBlocks, Settings: []Setting{
			{ID: "url", Label: "YouTube link", Kind: KindEmbedURL, Embed: embedYouTube, AllowHosts: youTubeEmbedHosts,
				Help: "Paste any YouTube link (watch, youtu.be, shorts, or embed)."},
			{ID: "caption", Label: "Caption", Kind: KindText, MaxLen: maxFlexCaption},
		}},
		{Type: "instagram", Label: "Instagram post", Max: maxFlexBlocks, Settings: []Setting{
			{ID: "url", Label: "Instagram post / reel link", Kind: KindEmbedURL, Embed: embedInstagram, AllowHosts: instagramEmbedHosts,
				Help: "Paste the link to a public Instagram post or reel."},
			{ID: "caption", Label: "Caption", Kind: KindText, MaxLen: maxFlexCaption},
		}},
		{Type: "spacer", Label: "Spacer", Max: maxFlexBlocks, Settings: []Setting{
			{ID: "size", Label: "Size", Kind: KindSelect, Default: "m", Options: opts("s", "m", "l")},
		}},
	},
	Presets: []Preset{
		{
			ID: "flex-image-story", Name: "Image + story",
			Settings: map[string]any{"columns": "2"},
			Blocks: []PresetBlock{
				// Empty image → the editor's designed upload placeholder, never a grey box.
				{Type: "image"},
				{Type: "text", Settings: map[string]any{
					"heading": "The story behind what we make",
					"body":    "Share the moment this began — what you make, who it's for, and why customers keep coming back. Add a photo alongside to bring it to life.",
				}},
				{Type: "button", Settings: map[string]any{
					"label": "Chat on WhatsApp", "style": "solid", "link": "whatsapp",
				}},
			},
		},
		{
			// The founder's "reel strip" recipe (WEBSITE_SECTION_OPTIONS_SPEC §1e/§5): a
			// carousel flex section seeded with 3 EMPTY instagram blocks — empty embeds show
			// the editor's designed placeholder (the S6 add-section contract), so the owner
			// just pastes 3-6 reel links and the strip slides. layout=carousel + columns=3 =
			// the standard 1/2/3-in-view geometry. This preset id rides the generation vocab,
			// so compose/assist can add a sliding reel strip WITHOUT the Appearance layout
			// setting ever entering the compose/critique prompt.
			ID: "flex-reel-carousel", Name: "Instagram reel strip",
			Settings: map[string]any{"columns": "3", "layout": "carousel"},
			Blocks: []PresetBlock{
				{Type: "instagram"},
				{Type: "instagram"},
				{Type: "instagram"},
			},
		},
	},
}
