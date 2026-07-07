package website

// The S9 section library (WEBSITE_V4_S9_MULTIPAGE_SPEC §0.1): ONE new section type —
// rich-text — the only long-form prose block, added for policy/about pages (nothing else
// does long-form). Folded into sectionRegistry by registry.go's init() after the legacy
// 7, the S4 wave, and the S6 wave. Data-only (0-token render), freeze-safe: a legacy
// config never carries this type, so nothing here changes a legacy render. The body is
// validated as FLAT TEXT (KindRichText, capped maxRichBody) and rendered whitespace-
// pre-line as TEXT — there is NO HTML sink, so a policy paste can't inject markup.

// typeRichText is the stable id the frontend renderer keys off.
const typeRichText = "rich-text"

// s9SectionDefs is appended to sectionRegistry in registry.go init(). It ships a
// non-empty preset so "Add section" never yields a grey box (the add-section contract).
var s9SectionDefs = []SectionDef{
	richTextDef,
}

// rich-text — long-form prose for policy/about pages. narrow ⇒ max-w-3xl (~68ch reading
// measure), wide ⇒ max-w-5xl; body is plain text rendered whitespace-pre-line.
var richTextDef = SectionDef{
	Type: typeRichText, Label: "Rich text",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
		{ID: "body", Label: "Text", Kind: KindRichText, MaxLen: maxRichBody,
			Help: "Long-form text (policies, your story). Line breaks are preserved."},
		{ID: "width", Label: "Width", Kind: KindSelect, Default: "narrow", Options: opts("narrow", "wide")},
		{ID: "align", Label: "Alignment", Kind: KindSelect, Default: "left", Options: opts("left", "center")},
	},
	Presets: []Preset{{
		ID: "rich-text-default", Name: "Rich text",
		Settings: map[string]any{
			"heading": "Section title",
			"body":    "Write your text here. Use blank lines to separate paragraphs — they are preserved on the page.",
			"width":   "narrow",
			"align":   "left",
		},
	}},
}
