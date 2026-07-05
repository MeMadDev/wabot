package website

import (
	"encoding/json"
	"testing"
)

// S6 section-library contract tests: registration, the two new keepBlock integrity rules
// (faq→question, team→name), the enum/range validators, and — the freeze-safety proof —
// gallery byte-identity when none of the §8 additive fields are set.

func TestS6Registry_TypesRegistered(t *testing.T) {
	newTypes := []string{typeBeforeAfter, typeInstagramEmbed, typeVideo, typeFAQ, typeImageWithText, typeMulticolumn, typeTeam}
	for _, typ := range newTypes {
		d, ok := SectionDefByType(typ)
		if !ok {
			t.Errorf("S6 type %q not registered", typ)
			continue
		}
		if d.Legacy {
			t.Errorf("S6 type %q must NOT be flagged Legacy", typ)
		}
		if len(d.Presets) == 0 {
			t.Errorf("S6 type %q needs a preset (add-section contract)", typ)
		}
		if _, ok := d.setting("color_scheme"); !ok {
			t.Errorf("S6 type %q missing the inherited color_scheme setting", typ)
		}
	}
	// The embed settings must carry the correct Embed sub-type so ValidateValue routes them.
	if st, _ := videoDef.setting("url"); st.Embed != embedYouTube {
		t.Errorf("video url Embed = %q, want %q", st.Embed, embedYouTube)
	}
	if st, _ := instagramEmbedDef.setting("url"); st.Embed != embedInstagram {
		t.Errorf("instagram-embed url Embed = %q, want %q", st.Embed, embedInstagram)
	}
}

func TestValidate_FAQ_DropsEmptyQuestion(t *testing.T) {
	cfg := cfgWith(Section{Type: typeFAQ, Settings: map[string]any{"heading": "FAQ", "first_open": true}, Blocks: []Block{
		{Type: "item", Settings: map[string]any{"question": "Q1", "answer": "A1"}},
		{Type: "item", Settings: map[string]any{"answer": "orphan answer"}}, // no question → dropped
		{Type: "item", Settings: map[string]any{"question": "   "}},         // whitespace question → dropped
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	got := cfg.Sections[0].Blocks
	if len(got) != 1 || got[0].Settings["question"] != "Q1" {
		t.Fatalf("want only the Q1 item kept, got %+v", got)
	}
}

func TestValidate_Team_DropsUnnamedMember(t *testing.T) {
	cfg := cfgWith(Section{Type: typeTeam, Blocks: []Block{
		{Type: "member", Settings: map[string]any{"name": "Priya", "role": "Founder"}},
		{Type: "member", Settings: map[string]any{"role": "no name"}}, // no name → dropped
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	got := cfg.Sections[0].Blocks
	if len(got) != 1 || got[0].Settings["name"] != "Priya" {
		t.Fatalf("want only the named member kept, got %+v", got)
	}
}

func TestValidate_Team_MemberCapTruncates(t *testing.T) {
	var members []Block
	for i := 0; i < maxTeamMembers+4; i++ {
		members = append(members, Block{Type: "member", Settings: map[string]any{"name": "Person"}})
	}
	cfg := cfgWith(Section{Type: typeTeam, Blocks: members})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if got := len(cfg.Sections[0].Blocks); got != maxTeamMembers {
		t.Errorf("member blocks not truncated to %d, got %d", maxTeamMembers, got)
	}
}

func TestValidate_BeforeAfter_StartClampedRatioDropped(t *testing.T) {
	cfg := cfgWith(Section{Type: typeBeforeAfter, Settings: map[string]any{
		"start": float64(250), "ratio": "16-9", "mobile_layout": "stack",
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	s := cfg.Sections[0]
	if s.Settings["start"].(float64) != 100 {
		t.Errorf("start not clamped to 100, got %v", s.Settings["start"])
	}
	if s.Settings["ratio"] != "16-9" || s.Settings["mobile_layout"] != "stack" {
		t.Errorf("valid enums not kept: %+v", s.Settings)
	}
	// An invalid ratio value is dropped (degrade, never reject the config).
	bad := cfgWith(Section{Type: typeBeforeAfter, Settings: map[string]any{"ratio": "9-1"}})
	if err := bad.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := bad.Sections[0].Settings["ratio"]; ok {
		t.Error("invalid before-after ratio should be dropped")
	}
}

func TestValidate_ImageWithText_ButtonLinkCaged(t *testing.T) {
	cfg := cfgWith(Section{Type: typeImageWithText, Settings: map[string]any{
		"heading": "Hi", "body": "Text", "button_label": "Learn more",
		"button_link": "javascript:alert(1)", // unsafe scheme → dropped to ""
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if link := cfg.Sections[0].Settings["button_link"]; link != "" {
		t.Errorf("unsafe button_link must be caged to \"\", got %v", link)
	}
	ok := cfgWith(Section{Type: typeImageWithText, Settings: map[string]any{"button_link": "https://x.test/a"}})
	if err := ok.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if ok.Sections[0].Settings["button_link"] != "https://x.test/a" {
		t.Errorf("valid https button_link dropped: %+v", ok.Sections[0].Settings)
	}
}

// TestValidate_Video_And_Instagram_UrlRoutedThroughValidate proves the Embed routing works
// end-to-end through Config.Validate (not just the setting in isolation): a friendly URL
// normalizes to the reconstructed src, an unsafe one collapses out.
func TestValidate_Video_And_Instagram_UrlRoutedThroughValidate(t *testing.T) {
	v := cfgWith(Section{Type: typeVideo, Settings: map[string]any{"url": "https://youtu.be/" + ytID}})
	if err := v.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if v.Sections[0].Settings["url"] != "https://www.youtube-nocookie.com/embed/"+ytID {
		t.Errorf("video url not normalized through Validate: %+v", v.Sections[0].Settings)
	}
	ig := cfgWith(Section{Type: typeInstagramEmbed, Settings: map[string]any{"url": "https://www.instagram.com/reel/Xyz123_ABC/"}})
	if err := ig.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if ig.Sections[0].Settings["url"] != "https://www.instagram.com/reel/Xyz123_ABC/embed" {
		t.Errorf("instagram url not normalized through Validate: %+v", ig.Sections[0].Settings)
	}
}

// TestValidate_GalleryUpgrade_ByteIdentityWhenEmpty is the §8 freeze-safety proof: a gallery
// that sets none of the additive aspect/columns/image-block fields is byte-identical after
// validate (nil Settings/Blocks stay nil) — the normalisers never enter the legacy path.
func TestValidate_GalleryUpgrade_ByteIdentityWhenEmpty(t *testing.T) {
	before := Section{Type: "gallery", Heading: "Our Work", ProductIDs: []int64{2, 3}, Visible: true}
	cfg := cfgWith(before)
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	got := cfg.Sections[0]
	if got.Settings != nil || got.Blocks != nil {
		t.Fatalf("gallery gained Settings/Blocks on validate: settings=%v blocks=%v", got.Settings, got.Blocks)
	}
	wantJSON, _ := json.Marshal(before)
	gotJSON, _ := json.Marshal(got)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("gallery not byte-identical when no S6 fields set:\n got %s\nwant %s", gotJSON, wantJSON)
	}
}

// TestValidate_GalleryUpgrade_KeepsSetFields proves the additive fields ARE honoured when
// authored: valid aspect/columns kept, unknown setting dropped, own-image block kept, an
// unknown block type dropped.
func TestValidate_GalleryUpgrade_KeepsSetFields(t *testing.T) {
	cfg := cfgWith(Section{Type: "gallery", Heading: "Work", Visible: true,
		Settings: map[string]any{"aspect": "portrait", "columns": "3", "bogus": "x"},
		Blocks: []Block{
			{Type: "image", Settings: map[string]any{"image": "https://cdn.test/a.jpg", "caption": "One"}},
			{Type: "ghost", Settings: map[string]any{"x": "y"}}, // unknown block → dropped
		},
	})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	s := cfg.Sections[0]
	if s.Settings["aspect"] != "portrait" || s.Settings["columns"] != "3" {
		t.Errorf("gallery aspect/columns not kept: %+v", s.Settings)
	}
	if _, ok := s.Settings["bogus"]; ok {
		t.Error("unknown gallery setting should be dropped")
	}
	if len(s.Blocks) != 1 {
		t.Fatalf("want 1 image block kept, got %d: %+v", len(s.Blocks), s.Blocks)
	}
	iv, ok := s.Blocks[0].Settings["image"].(ImageValue)
	if !ok || iv.URL != "https://cdn.test/a.jpg" {
		t.Errorf("gallery image block value not kept: %+v", s.Blocks[0].Settings)
	}
}
