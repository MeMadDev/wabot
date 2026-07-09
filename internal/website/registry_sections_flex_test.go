package website

import (
	"context"
	"strings"
	"testing"
)

// The "flex" section contract tests: registration + preset seeding, the full round-trip
// of all six block kinds through Config.Validate (caps, image cage, the S6 embed cages,
// the closed button-link enum, the block cap), the assist path (add_section +
// edit_block), and the compose path (a plan naming type flex composes). Everything is
// enforced by the EXISTING machinery — no flex-specific validator code exists, and
// these tests prove the def alone is sufficient.

func TestFlexRegistry_Registered(t *testing.T) {
	d, ok := SectionDefByType(typeFlex)
	if !ok {
		t.Fatal("flex type not registered")
	}
	if d.Legacy {
		t.Error("flex must NOT be flagged Legacy")
	}
	if d.Label != "Custom layout" {
		t.Errorf("flex label = %q, want %q", d.Label, "Custom layout")
	}
	if _, ok := d.setting("color_scheme"); !ok {
		t.Error("flex missing the inherited color_scheme setting")
	}
	// The whole registry (with flex folded in) still validates.
	if err := ValidateRegistry(); err != nil {
		t.Fatalf("ValidateRegistry with flex: %v", err)
	}
	// The exact six block kinds, each capped at maxFlexBlocks.
	for _, bt := range []string{"text", "image", "button", "video", "instagram", "spacer"} {
		bd, ok := d.blockDef(bt)
		if !ok {
			t.Errorf("flex block kind %q not registered", bt)
			continue
		}
		if bd.Max != maxFlexBlocks {
			t.Errorf("flex block %q Max = %d, want %d", bt, bd.Max, maxFlexBlocks)
		}
	}
	// The embeds must route to the S6 cages (ValidateValue's Embed switch).
	if bd, _ := d.blockDef("video"); true {
		if st, _ := bd.setting("url"); st.Embed != embedYouTube {
			t.Errorf("flex video url Embed = %q, want %q", st.Embed, embedYouTube)
		}
	}
	if bd, _ := d.blockDef("instagram"); true {
		if st, _ := bd.setting("url"); st.Embed != embedInstagram {
			t.Errorf("flex instagram url Embed = %q, want %q", st.Embed, embedInstagram)
		}
	}
	// The button destination is a CLOSED enum — never a free URL kind.
	bd, _ := d.blockDef("button")
	st, ok := bd.setting("link")
	if !ok || st.Kind != KindSelect {
		t.Fatalf("flex button link must be a closed KindSelect enum, got kind %q", st.Kind)
	}
	for _, o := range st.Options {
		switch o.Value {
		case "whatsapp", "shop", "contact":
		default:
			t.Errorf("flex button link enum carries unexpected value %q", o.Value)
		}
	}
}

func TestFlexPreset_SeedsNonEmpty(t *testing.T) {
	d, _ := SectionDefByType(typeFlex)
	s := presetSection(d, "flex-image-story")
	if got, _ := s.Settings["columns"].(string); got != "2" {
		t.Errorf("preset columns = %v, want \"2\"", s.Settings["columns"])
	}
	if len(s.Blocks) != 3 {
		t.Fatalf("preset blocks = %d, want 3 (image + text + button)", len(s.Blocks))
	}
	if s.Blocks[0].Type != "image" {
		t.Errorf("preset block 0 = %q, want image (empty → editor placeholder)", s.Blocks[0].Type)
	}
	if body, _ := s.Blocks[1].Settings["body"].(string); s.Blocks[1].Type != "text" || body == "" {
		t.Errorf("preset text block has no starter copy: %+v", s.Blocks[1])
	}
	if label, _ := s.Blocks[2].Settings["label"].(string); s.Blocks[2].Type != "button" || label == "" {
		t.Errorf("preset button block has no label: %+v", s.Blocks[2])
	}
	if link, _ := s.Blocks[2].Settings["link"].(string); link != "whatsapp" {
		t.Errorf("preset button link = %q, want whatsapp", link)
	}
	// The seeded preset must survive Validate intact (incl. the empty image block —
	// keepBlock has no flex rule, so the editor placeholder block is kept).
	cfg := cfgWith(s)
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sections[0].Blocks) != 3 {
		t.Errorf("preset blocks lost in Validate: %+v", cfg.Sections[0].Blocks)
	}
}

// TestValidate_Flex_AllBlockKindsRoundTrip proves one flex section carrying all six
// block kinds round-trips Config.Validate with every cage applied by the EXISTING
// machinery: text caps trimmed, a javascript: image dropped, foreign-host embed URLs
// collapsed to "", an out-of-enum button link dropped (the renderer then falls back to
// the registry default "whatsapp"), and valid enum values kept.
func TestValidate_Flex_AllBlockKindsRoundTrip(t *testing.T) {
	cfg := cfgWith(Section{Type: typeFlex,
		Settings: map[string]any{"heading": "Our space", "columns": "3", "align": "center"},
		Blocks: []Block{
			{Type: "text", Settings: map[string]any{
				"heading": strings.Repeat("h", maxFlexTextHeading+20),
				"body":    strings.Repeat("b", maxFlexTextBody+50),
				"align":   "center",
			}},
			{Type: "image", Settings: map[string]any{
				"image": "javascript:alert(1)", "ratio": "16-9",
				"caption": strings.Repeat("c", maxFlexCaption+30),
			}},
			{Type: "button", Settings: map[string]any{
				"label": "Chat now", "style": "outline", "link": "https://evil.example/phish",
			}},
			{Type: "video", Settings: map[string]any{
				"url": "https://evil.example/watch?v=" + ytID, "caption": "Watch",
			}},
			{Type: "instagram", Settings: map[string]any{
				"url": "https://evil.example/p/Abc123/", "caption": "IG",
			}},
			{Type: "spacer", Settings: map[string]any{"size": "l"}},
		}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	s := cfg.Sections[0]
	if s.Settings["columns"] != "3" || s.Settings["align"] != "center" || s.Settings["heading"] != "Our space" {
		t.Errorf("flex section settings not kept: %+v", s.Settings)
	}
	if len(s.Blocks) != 6 {
		t.Fatalf("want all 6 block kinds kept, got %d: %+v", len(s.Blocks), s.Blocks)
	}
	// text: caps enforced, valid enum kept.
	txt := s.Blocks[0].Settings
	if h, _ := txt["heading"].(string); len([]rune(h)) != maxFlexTextHeading {
		t.Errorf("text heading not trimmed to %d, got %d runes", maxFlexTextHeading, len([]rune(h)))
	}
	if b, _ := txt["body"].(string); len([]rune(b)) != maxFlexTextBody {
		t.Errorf("text body not trimmed to %d, got %d runes", maxFlexTextBody, len([]rune(b)))
	}
	if txt["align"] != "center" {
		t.Errorf("text align not kept: %v", txt["align"])
	}
	// image: javascript: dropped to "", ratio kept, caption trimmed.
	img := s.Blocks[1].Settings
	if iv, ok := img["image"].(ImageValue); !ok || iv.URL != "" {
		t.Errorf("javascript: image must be caged to \"\", got %+v", img["image"])
	}
	if img["ratio"] != "16-9" {
		t.Errorf("image ratio not kept: %v", img["ratio"])
	}
	if c, _ := img["caption"].(string); len([]rune(c)) != maxFlexCaption {
		t.Errorf("image caption not trimmed to %d, got %d runes", maxFlexCaption, len([]rune(c)))
	}
	// button: a free URL is OUTSIDE the closed enum → the key is dropped entirely
	// (KindSelect rejects it; cleanSettings drops), so the renderer's registry default
	// ("whatsapp") applies — no attacker byte can reach an href.
	btn := s.Blocks[2].Settings
	if _, ok := btn["link"]; ok {
		t.Errorf("out-of-enum button link must be dropped, got %v", btn["link"])
	}
	if btn["label"] != "Chat now" || btn["style"] != "outline" {
		t.Errorf("valid button settings lost: %+v", btn)
	}
	// video / instagram: foreign hosts collapse to "" (no iframe renders).
	if got, _ := s.Blocks[3].Settings["url"].(string); got != "" {
		t.Errorf("non-YouTube video url must cage to \"\", got %q", got)
	}
	if got, _ := s.Blocks[4].Settings["url"].(string); got != "" {
		t.Errorf("non-Instagram url must cage to \"\", got %q", got)
	}
	// spacer: valid enum kept.
	if s.Blocks[5].Settings["size"] != "l" {
		t.Errorf("spacer size not kept: %v", s.Blocks[5].Settings["size"])
	}
}

// TestValidate_Flex_EmbedsNormalizeToCagedSrc proves valid owner links normalize through
// Validate to the RECONSTRUCTED fixed-template srcs (the S6 cages, reused verbatim).
func TestValidate_Flex_EmbedsNormalizeToCagedSrc(t *testing.T) {
	cfg := cfgWith(Section{Type: typeFlex, Blocks: []Block{
		{Type: "video", Settings: map[string]any{"url": "https://youtu.be/" + ytID}},
		{Type: "instagram", Settings: map[string]any{"url": "https://www.instagram.com/reel/Xyz123_ABC/"}},
	}})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Sections[0].Blocks[0].Settings["url"]; got != "https://www.youtube-nocookie.com/embed/"+ytID {
		t.Errorf("flex video url not normalized: %v", got)
	}
	if got := cfg.Sections[0].Blocks[1].Settings["url"]; got != "https://www.instagram.com/reel/Xyz123_ABC/embed" {
		t.Errorf("flex instagram url not normalized: %v", got)
	}
}

func TestValidate_Flex_BlockCapClamps(t *testing.T) {
	var blocks []Block
	for i := 0; i < maxFlexBlocks+4; i++ {
		blocks = append(blocks, Block{Type: "text", Settings: map[string]any{"body": "copy"}})
	}
	cfg := cfgWith(Section{Type: typeFlex, Blocks: blocks})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	if got := len(cfg.Sections[0].Blocks); got != maxFlexBlocks {
		t.Errorf("flex blocks not clamped to %d, got %d", maxFlexBlocks, got)
	}
}

// TestAssist_FlexAddSectionAndEditBlock proves the assistant paths work unchanged: an
// add_section seeds the trusted preset, and an edit_block on the seeded text block
// applies through the existing op machinery + the ONE Config.Validate.
func TestAssist_FlexAddSectionAndEditBlock(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[
	  {"op":"add_section","type":"flex","preset":"flex-image-story"},
	  {"op":"edit_block","section_index":3,"block_index":1,"settings":{"heading":"Handmade in Jaipur","body":"Every piece is block-printed by hand."}}
	],"summary":["Added a custom layout"]}`, "add a custom layout about our story", nil)
	cfg := mustApply(t, res)
	last := cfg.Sections[len(cfg.Sections)-1]
	if last.Type != typeFlex {
		t.Fatalf("last section = %q, want flex", last.Type)
	}
	if len(last.Blocks) != 3 {
		t.Fatalf("flex preset blocks = %d, want 3", len(last.Blocks))
	}
	txt := last.Blocks[1]
	if txt.Type != "text" || txt.Settings["heading"] != "Handmade in Jaipur" {
		t.Errorf("edit_block did not update the text block: %+v", txt)
	}
	if body, _ := txt.Settings["body"].(string); !strings.Contains(body, "block-printed") {
		t.Errorf("edit_block body not applied: %q", body)
	}
	// The preset's button block survived with the closed whatsapp destination.
	if last.Blocks[2].Settings["link"] != "whatsapp" {
		t.Errorf("preset button link = %v, want whatsapp", last.Blocks[2].Settings["link"])
	}
}

// TestGenerate_ComposesFlexPlan proves the compose path seeds a flex section from a
// plan: the AI's blocks replace the preset starters (unknown kinds dropped), the flat
// heading routes into the settings map (flex is non-legacy), and enum settings ride
// along — all through the existing composeSection/applySectionSettings/Validate path.
func TestGenerate_ComposesFlexPlan(t *testing.T) {
	plan := `{"business":{"name":"Kala Studio"},"sections":[
	  {"type":"hero","heading":"Kala Studio"},
	  {"type":"flex","heading":"Inside the studio","settings":{"columns":"3","align":"center"},
	   "blocks":[
	     {"type":"text","settings":{"heading":"Where it happens","body":"Every piece is painted by hand."}},
	     {"type":"button","settings":{"label":"Say hello","link":"whatsapp"}},
	     {"type":"marquee","settings":{"x":"y"}}
	   ]}
	]}`
	p := &scriptedProvider{responses: []string{plan}}
	cfg, _, err := Generate(context.Background(), p, GenerateInput{BusinessName: "Kala Studio", Template: "classic-store"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var flex *Section
	for i := range cfg.Sections {
		if cfg.Sections[i].Type == typeFlex {
			flex = &cfg.Sections[i]
		}
	}
	if flex == nil {
		t.Fatalf("flex section not composed: %v", sectionTypes(cfg))
	}
	if flex.Settings["columns"] != "3" || flex.Settings["align"] != "center" {
		t.Errorf("flex plan settings not applied: %+v", flex.Settings)
	}
	if flex.Settings["heading"] != "Inside the studio" {
		t.Errorf("flex flat heading not routed to settings: %v", flex.Settings["heading"])
	}
	// The AI's 2 valid blocks replaced the preset's 3 starters; the unknown kind dropped.
	if len(flex.Blocks) != 2 {
		t.Fatalf("flex blocks = %d, want the plan's 2 (preset starters replaced, unknown dropped): %+v",
			len(flex.Blocks), flex.Blocks)
	}
	if flex.Blocks[0].Type != "text" || flex.Blocks[0].Settings["heading"] != "Where it happens" {
		t.Errorf("flex text block not composed: %+v", flex.Blocks[0])
	}
	if flex.Blocks[1].Type != "button" || flex.Blocks[1].Settings["link"] != "whatsapp" {
		t.Errorf("flex button block not composed: %+v", flex.Blocks[1])
	}
}
