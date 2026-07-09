package website

import (
	"encoding/json"
	"strings"
	"testing"
)

// These tests are the CONTRACT + FREEZE guard for the Slice-A section display-options
// (WEBSITE_SECTION_OPTIONS_SPEC): the Appearance flag keeps every display option OUT of the
// compose/critique generation vocab (the prompt-budget law), IN the Assist focused-section
// vocab (so chat can set them), and every default renders exactly today's output when unset.

// TestGenerationVocabOmitsAppearance is the prompt-budget proof (§1g): no Appearance option
// leaks into planVocabulary() — the shared compose+critique library block — so those prompts
// cannot grow as display options are added. The distinctive ids card_style / image_aspect are
// unique to the services appearance surface, so their absence pins the filter precisely.
func TestGenerationVocabOmitsAppearance(t *testing.T) {
	vocab := planVocabulary()
	for _, banned := range []string{"card_style", "image_aspect"} {
		if strings.Contains(vocab, banned) {
			t.Errorf("generation vocab leaked Appearance option %q — it must be invisible to compose/critique", banned)
		}
	}
	// The generation vocab must still carry the sections themselves (the filter is per-setting,
	// never per-section) and the reel-strip preset (the AI adds a sliding strip by preset id,
	// never by the Appearance layout setting — §1e).
	if !strings.Contains(vocab, "- services (") || !strings.Contains(vocab, "- flex (") {
		t.Error("generation vocab dropped a whole section — the Appearance filter is per-setting only")
	}
	if !strings.Contains(vocab, "flex-reel-carousel") {
		t.Error("generation vocab missing the flex-reel-carousel preset id — the AI can't seed a reel strip")
	}
	// The same filter must hold in the fully assembled system prompts (belt + suspenders).
	for name, sys := range map[string]string{"compose": composeSystemPrompt(), "critique": critiqueSystemPrompt()} {
		for _, banned := range []string{"card_style", "image_aspect"} {
			if strings.Contains(sys, banned) {
				t.Errorf("%s system prompt leaked Appearance option %q", name, banned)
			}
		}
	}
}

// TestAssistFocusedVocabIncludesAppearance is the flip side: the Assist FOCUSED-section line
// (forAssist=true) shows the FULL vocab, so a chat request can target a display option. Services
// (the flagship) must expose all four of its Slice-A options.
func TestAssistFocusedVocabIncludesAppearance(t *testing.T) {
	def, ok := SectionDefByType("services")
	if !ok {
		t.Fatal("registry missing services")
	}
	// Generation path: no display option, byte-identical to before (only the copy line).
	if gen := sectionVocab(def, false); strings.Contains(gen, "card_style") || strings.Contains(gen, "layout") {
		t.Errorf("services generation vocab must omit display options, got %q", gen)
	}
	// Assist path: the full display surface.
	assist := sectionVocab(def, true)
	for _, want := range []string{"layout:select(grid|carousel)", "columns:select(auto|2|3|4)",
		"card_style:select(auto|overlay|flat|bordered|elevated|editorial)",
		"image_aspect:select(auto|square|portrait|landscape)"} {
		if !strings.Contains(assist, want) {
			t.Errorf("assist services vocab missing %q\n  full: %s", want, assist)
		}
	}
	// The flex layout option must likewise be assist-visible but generation-invisible.
	fdef, _ := SectionDefByType("flex")
	if strings.Contains(sectionVocab(fdef, false), "layout:") {
		t.Error("flex generation vocab must omit the Appearance layout option")
	}
	if !strings.Contains(sectionVocab(fdef, true), "layout:select(grid|carousel)") {
		t.Error("flex assist vocab must expose layout:select(grid|carousel)")
	}
}

// TestAppearanceDefaultsFreezeSafe enforces the freeze law (§1g): every Appearance setting
// carries a Default, and for the closed selects that default is the FIRST option — the
// "auto"/"grid" value that renders exactly today's output when the owner sets nothing.
func TestAppearanceDefaultsFreezeSafe(t *testing.T) {
	seen := 0
	check := func(sectionType string, st Setting) {
		if !st.Appearance {
			return
		}
		seen++
		if st.Default == nil {
			t.Errorf("%s.%s: Appearance setting has no Default (freeze law: unset must render today)", sectionType, st.ID)
			return
		}
		if st.Kind == KindSelect {
			if len(st.Options) == 0 {
				t.Errorf("%s.%s: select with no options", sectionType, st.ID)
				return
			}
			d, ok := st.Default.(string)
			if !ok {
				t.Errorf("%s.%s: select Default is not a string: %T", sectionType, st.ID, st.Default)
				return
			}
			if d != st.Options[0].Value {
				t.Errorf("%s.%s: Default %q must be the first option %q (today's render)", sectionType, st.ID, d, st.Options[0].Value)
			}
			// The default must itself be a valid option (unset == default == renderable).
			if _, err := st.ValidateValue(d); err != nil {
				t.Errorf("%s.%s: Default %q fails its own validator: %v", sectionType, st.ID, d, err)
			}
		}
	}
	for _, def := range RegistryDefs() {
		for _, st := range def.Settings {
			check(def.Type, st)
		}
		for _, bd := range def.Blocks {
			for _, st := range bd.Settings {
				check(def.Type, st)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no Appearance settings found — Slice A did not register any")
	}
}

// TestServicesDisplayOptions_ByteIdentityWhenUnset is the §7/§9 freeze proof: a services section
// that sets none of the new display options is byte-identical after Validate (Settings stay nil).
func TestServicesDisplayOptions_ByteIdentityWhenUnset(t *testing.T) {
	before := Section{Type: "services", Heading: "Our sweets", ProductIDs: []int64{2, 3}, Visible: true}
	cfg := cfgWith(before)
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	got := cfg.Sections[0]
	if got.Settings != nil {
		t.Fatalf("services gained Settings on validate: %v", got.Settings)
	}
	want, _ := json.Marshal(before)
	have, _ := json.Marshal(got)
	if string(have) != string(want) {
		t.Errorf("services not byte-identical when no display option set:\n have %s\n want %s", have, want)
	}
}

// TestServicesDisplayOptions_KeepAndClamp proves valid display values survive Validate while an
// out-of-enum value is DROPPED (→ the renderer falls back to the option's default) and an unknown
// key is dropped — the existing ValidateValue/normalizeSettingsMap machinery, zero new code.
func TestServicesDisplayOptions_KeepAndClamp(t *testing.T) {
	cfg := cfgWith(Section{Type: "services", Heading: "Shop", Visible: true,
		Settings: map[string]any{
			"card_style":   "elevated", // valid → kept
			"image_aspect": "portrait", // valid → kept
			"columns":      "3",        // valid → kept
			"layout":       "spinny",   // NOT an option → dropped (renderer uses "grid")
			"bogus":        "x",        // unknown id → dropped
		},
	})
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatal(err)
	}
	s := cfg.Sections[0]
	if s.Settings["card_style"] != "elevated" || s.Settings["image_aspect"] != "portrait" || s.Settings["columns"] != "3" {
		t.Errorf("valid display values not kept: %+v", s.Settings)
	}
	if _, ok := s.Settings["layout"]; ok {
		t.Errorf("invalid layout value should be dropped to the default, got %v", s.Settings["layout"])
	}
	if _, ok := s.Settings["bogus"]; ok {
		t.Error("unknown setting id should be dropped")
	}
}

// TestFlexReelCarouselPreset pins the founder's "reel strip" recipe (§1e/§5): the flex section
// ships a second preset that seeds a carousel + 3 empty instagram blocks, and it validates.
func TestFlexReelCarouselPreset(t *testing.T) {
	def, ok := SectionDefByType(typeFlex)
	if !ok {
		t.Fatal("registry missing flex")
	}
	var p *Preset
	for i := range def.Presets {
		if def.Presets[i].ID == "flex-reel-carousel" {
			p = &def.Presets[i]
		}
	}
	if p == nil {
		t.Fatal("flex-reel-carousel preset not registered")
	}
	if p.Settings["layout"] != "carousel" || p.Settings["columns"] != "3" {
		t.Errorf("reel preset must set layout=carousel + columns=3, got %+v", p.Settings)
	}
	igBlocks := 0
	for _, b := range p.Blocks {
		if b.Type == "instagram" {
			igBlocks++
		}
	}
	if igBlocks != 3 {
		t.Errorf("reel preset should seed 3 instagram blocks, got %d", igBlocks)
	}
	// The whole registry (this preset included) must be internally consistent.
	if err := ValidateRegistry(); err != nil {
		t.Fatalf("registry invalid after adding the reel preset: %v", err)
	}
	// presetSection must materialise the seeded carousel (the add-section contract).
	sec := presetSection(def, "flex-reel-carousel")
	if sec.Settings["layout"] != "carousel" {
		t.Errorf("presetSection(flex-reel-carousel) did not seed layout=carousel: %+v", sec.Settings)
	}
}

// TestAssist_SetsServicesCarousel is the chat round-trip: "make the products a carousel" on the
// focused services section yields edit_section services.layout=carousel that survives Validate.
func TestAssist_SetsServicesCarousel(t *testing.T) {
	idx := 1 // baseConfig section 1 = services
	scope := &AssistScope{SectionIndex: &idx}
	res, _ := runAssist(t,
		`{"ops":[{"op":"edit_section","index":1,"settings":{"layout":"carousel"}}],"summary":["Made the products slide"]}`,
		"make the products a carousel", scope)
	cfg := mustApply(t, res)
	if got := cfg.Sections[1].Settings["layout"]; got != "carousel" {
		t.Errorf("services layout = %v, want carousel", got)
	}
	// And the focused vocab actually taught the model this option exists.
	user := buildAssistUser(AssistInput{Instruction: "x", Scope: scope, Current: baseConfig(), Products: testProducts()})
	if !strings.Contains(user, "layout:select(grid|carousel)") {
		t.Error("focused services vocab did not expose layout:select(grid|carousel)")
	}
}
