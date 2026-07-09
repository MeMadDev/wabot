package website

import (
	"context"
	"encoding/json"
	"strconv"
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
	// These ids are UNIQUE to an Appearance option (no non-appearance setting anywhere shares
	// the spelling), so their absence pins the filter precisely: card_style/image_aspect (Slice
	// A, services) + density/icon_style/map_side/show_captions (Slice B/C). Ids that collide with
	// a non-appearance setting elsewhere (layout, columns, style, width, ratio, align, image_side)
	// are proved per-section in TestGenerationVocabOmitsEveryAppearanceSetting instead.
	banned := []string{"card_style", "image_aspect", "density", "icon_style", "map_side", "show_captions"}
	for _, b := range banned {
		if strings.Contains(vocab, b) {
			t.Errorf("generation vocab leaked Appearance option %q — it must be invisible to compose/critique", b)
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
		for _, b := range banned {
			if strings.Contains(sys, b) {
				t.Errorf("%s system prompt leaked Appearance option %q", name, b)
			}
		}
	}
}

// TestGenerationVocabOmitsEveryAppearanceSetting is the exhaustive per-section proof for the
// whole Slice A+B+C surface (§1g): for EVERY registry section, its generation vocab
// (sectionVocab(def,false)) must OMIT every Appearance setting's rendered token, while the
// Assist vocab (forAssist=true) must INCLUDE it. Checking per-section sidesteps id collisions
// (about.image_side vs image-with-text.image_side, cta.style vs whatsapp-banner.style, …): an
// id is unique WITHIN a section, so the describeSetting token can only come from that setting.
func TestGenerationVocabOmitsEveryAppearanceSetting(t *testing.T) {
	seen := 0
	for _, def := range RegistryDefs() {
		gen := sectionVocab(def, false)
		assist := sectionVocab(def, true)
		for _, st := range def.Settings {
			if !st.Appearance {
				continue
			}
			seen++
			tok := describeSetting(st, false)
			if strings.Contains(gen, tok) {
				t.Errorf("%s: generation vocab leaked Appearance setting token %q", def.Type, tok)
			}
			if !strings.Contains(assist, describeSetting(st, true)) {
				t.Errorf("%s: assist vocab missing Appearance setting %q", def.Type, st.ID)
			}
		}
	}
	// Slice A (services 4, flex 1) + Slice B (testimonials 2, gallery 1, about 2, cta 1) +
	// Slice C (offer-festival 1, video 1, multicolumn 2, price-list 1, gallery show_captions 1,
	// hours-location 1) = 18 section-level Appearance settings across the whole surface.
	if seen != 18 {
		t.Errorf("expected 18 section-level Appearance settings across the registry, saw %d", seen)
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

// TestSliceBC_LegacyByteIdentityWhenUnset is the §7/§9 freeze proof for the Slice-B legacy
// sections (testimonials/about/cta): a section that sets none of the new display options is
// byte-identical after Validate — its Settings stay nil, exactly today's render.
func TestSliceBC_LegacyByteIdentityWhenUnset(t *testing.T) {
	cases := []Section{
		{Type: "testimonials", Heading: "What our customers say", Visible: true,
			Items: []SectionItem{{Body: "Lovely!", Author: "Priya"}}},
		{Type: "about", Heading: "About us", Body: "We started in 2015.", Visible: true},
		{Type: "cta", Heading: "Ready to order?", CTA: "Chat on WhatsApp", Visible: true},
	}
	for _, before := range cases {
		cfg := cfgWith(before)
		if err := cfg.Validate(TemplateExists, nil); err != nil {
			t.Fatalf("%s: %v", before.Type, err)
		}
		got := cfg.Sections[0]
		if got.Settings != nil {
			t.Fatalf("%s gained Settings on validate: %v", before.Type, got.Settings)
		}
		want, _ := json.Marshal(before)
		have, _ := json.Marshal(got)
		if string(have) != string(want) {
			t.Errorf("%s not byte-identical when no display option set:\n have %s\n want %s", before.Type, have, want)
		}
	}
}

// TestSliceBC_KeepAndClamp proves the Slice-B/C options ride the existing ValidateValue/
// normalizeSettingsMap machinery (zero new validator code): valid enum/checkbox values survive,
// an out-of-enum value is DROPPED (renderer falls back to the default), and an unknown id is
// dropped — across a representative section from each slice.
func TestSliceBC_KeepAndClamp(t *testing.T) {
	check := func(t *testing.T, secType string, in, wantKept map[string]any, wantGone []string) {
		cfg := cfgWith(Section{Type: secType, Heading: "H", Visible: true, Settings: in})
		if err := cfg.Validate(TemplateExists, nil); err != nil {
			t.Fatalf("%s: %v", secType, err)
		}
		s := cfg.Sections[0]
		for k, v := range wantKept {
			if s.Settings[k] != v {
				t.Errorf("%s.%s = %v, want %v (full: %+v)", secType, k, s.Settings[k], v, s.Settings)
			}
		}
		for _, k := range wantGone {
			if _, ok := s.Settings[k]; ok {
				t.Errorf("%s.%s should have been dropped, got %v", secType, k, s.Settings[k])
			}
		}
	}
	// testimonials: layout valid, columns invalid (dropped), unknown dropped.
	check(t, "testimonials",
		map[string]any{"layout": "carousel", "columns": "9", "bogus": "x"},
		map[string]any{"layout": "carousel"}, []string{"columns", "bogus"})
	// about: image_side + ratio valid.
	check(t, "about",
		map[string]any{"image_side": "right", "ratio": "1-1"},
		map[string]any{"image_side": "right", "ratio": "1-1"}, nil)
	// cta: style valid; a bogus style dropped.
	check(t, "cta", map[string]any{"style": "solid"}, map[string]any{"style": "solid"}, nil)
	check(t, "cta", map[string]any{"style": "neon"}, nil, []string{"style"})
	// gallery: layout valid + show_captions is a real bool (checkbox kept true).
	check(t, "gallery",
		map[string]any{"layout": "carousel", "show_captions": true},
		map[string]any{"layout": "carousel", "show_captions": true}, nil)
	// gallery: a non-bool show_captions is rejected by the checkbox validator.
	check(t, "gallery", map[string]any{"show_captions": "yes"}, nil, []string{"show_captions"})
	// multicolumn: align + icon_style valid.
	check(t, "multicolumn",
		map[string]any{"align": "left", "icon_style": "badge"},
		map[string]any{"align": "left", "icon_style": "badge"}, nil)
	// price-list density, hours-location map_side, offer-festival layout, video width.
	check(t, "price-list", map[string]any{"density": "compact"}, map[string]any{"density": "compact"}, nil)
	check(t, "hours-location", map[string]any{"map_side": "left"}, map[string]any{"map_side": "left"}, nil)
	check(t, "offer-festival", map[string]any{"layout": "carousel"}, map[string]any{"layout": "carousel"}, nil)
	check(t, "video", map[string]any{"width": "wide"}, map[string]any{"width": "wide"}, nil)
}

// TestAssist_SetsTestimonialsCarousel is the Slice-B chat round-trip (the founder's headline
// example): "make my testimonials a carousel" on the focused testimonials section yields
// edit_section testimonials.layout=carousel that survives Validate — and the focused vocab
// actually taught the model the option exists.
func TestAssist_SetsTestimonialsCarousel(t *testing.T) {
	cfg := baseConfig()
	cfg.Sections = append(cfg.Sections, Section{Type: "testimonials", Heading: "What our customers say",
		Visible: true, Items: []SectionItem{{Body: "Loved it!", Author: "Priya"}}})
	idx := len(cfg.Sections) - 1
	scope := &AssistScope{SectionIndex: &idx}

	p := &scriptedProvider{responses: []string{
		`{"ops":[{"op":"edit_section","index":` + strconv.Itoa(idx) + `,"settings":{"layout":"carousel"}}],"summary":["Made the reviews slide"]}`,
	}}
	res, _, err := Assist(context.Background(), p, AssistInput{
		Instruction: "make my testimonials a carousel", Scope: scope, Current: cfg, Products: testProducts(),
	})
	if err != nil {
		t.Fatalf("Assist error: %v", err)
	}
	out := mustApply(t, res)
	if got := out.Sections[idx].Settings["layout"]; got != "carousel" {
		t.Errorf("testimonials layout = %v, want carousel", got)
	}
	user := buildAssistUser(AssistInput{Instruction: "x", Scope: scope, Current: cfg, Products: testProducts()})
	for _, want := range []string{"layout:select(grid|carousel)", "columns:select(auto|2|3)"} {
		if !strings.Contains(user, want) {
			t.Errorf("focused testimonials vocab missing %q", want)
		}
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
