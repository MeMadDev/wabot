package website

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/llm"
)

// These tests pin the AI-1 composition engine (WEBSITE_AI_V2 plan §3): the model's SITE
// PLAN is composed into a Config exclusively through the trusted S8 apply primitives +
// the ONE Config.Validate, so a plan can never produce a config a human editor couldn't.
// The provider is scripted (offline) — the "model" returns exactly the JSON we choose,
// including adversarial payloads.

// salonPlan is a realistic full plan for a salon: AI-chosen template + look, ordered
// sections across legacy + S4 types, real block content, one unknown type (dropped),
// and a foreign product id (filtered).
const salonPlan = `{
  "look_id": "warm-handmade",
  "template": "elegant",
  "business": {"name":"glow salon","tagline":"Your neighbourhood salon in Indiranagar",
               "about":"Since 2015 we have styled Indiranagar.","whatsapp":"+91 98450 12345"},
  "sections": [
    {"type":"hero","heading":"Indiranagar's favourite family salon","subheading":"Walk in, glow out.","cta":"Book on WhatsApp"},
    {"type":"booking-cta","heading":"Book your appointment",
     "blocks":[{"type":"service","settings":{"name":"Haircut"}},{"type":"service","settings":{"name":"Gold facial"}}]},
    {"type":"price-list","preset":"price-list-salon","heading":"Our services & honest prices",
     "blocks":[
       {"type":"category","settings":{"title":"Hair"}},
       {"type":"row","settings":{"name":"Haircut & style","price":"From ₹499","from":true,"category_id":"Hair"}},
       {"type":"row","settings":{"name":"Hair spa","category_id":"Hair"}}
     ]},
    {"type":"mega-carousel","heading":"should be dropped"},
    {"type":"google-reviews","heading":"Loved across Bengaluru","settings":{"layout":"carousel"}},
    {"type":"services","heading":"Book a service","product_ids":[1,99]},
    {"type":"trust-strip"},
    {"type":"whatsapp-banner"},
    {"type":"contact","heading":"Find us in Indiranagar"}
  ],
  "seo": {"title":"Glow Salon Indiranagar","description":"Family salon in Indiranagar.","keywords":["salon","indiranagar"]}
}`

func salonInput() GenerateInput {
	return GenerateInput{
		BusinessName: "Glow Family Salon",
		Template:     "", // the "describe it" path — the AI recommends
		Description:  "Family salon in Indiranagar, Bengaluru since 2015. Haircuts from ₹499.",
		Products:     testProducts(), // ids 1, 2
	}
}

func TestGenerate_ComposesSalonPlan(t *testing.T) {
	p := &scriptedProvider{responses: []string{salonPlan}}
	cfg, _, err := Generate(context.Background(), p, salonInput())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	// The AI's structural choices landed (owner made no picks).
	if cfg.Template != "elegant" {
		t.Errorf("template = %q, want the AI's pick %q", cfg.Template, "elegant")
	}
	if cfg.Theme.Look != "warm-handmade" {
		t.Errorf("look = %q, want warm-handmade", cfg.Theme.Look)
	}
	// The palette is OURS: scheme colours must equal the curated look's, byte for byte.
	look, _ := LookByID("warm-handmade")
	if len(cfg.Theme.Schemes) != len(look.Schemes) || cfg.Theme.Schemes[0].Background != look.Schemes[0].Background {
		t.Errorf("schemes not copied from the curated look: %+v", cfg.Theme.Schemes)
	}
	if !cfg.Theme.WhatsAppFloat {
		t.Error("new-site WhatsApp float default lost")
	}
	// The owner's business name is authoritative (the plan said "glow salon").
	if cfg.Business.Name != "Glow Family Salon" {
		t.Errorf("business name = %q", cfg.Business.Name)
	}

	// Order preserved; the unknown type dropped; nothing re-sorted.
	wantOrder := []string{"hero", "booking-cta", "price-list", "google-reviews", "services",
		"trust-strip", "whatsapp-banner", "contact"}
	if len(cfg.Sections) != len(wantOrder) {
		t.Fatalf("got %d sections, want %d: %+v", len(cfg.Sections), len(wantOrder), sectionTypes(cfg))
	}
	for i, wantType := range wantOrder {
		if cfg.Sections[i].Type != wantType {
			t.Errorf("section[%d] = %q, want %q", i, cfg.Sections[i].Type, wantType)
		}
		if !cfg.Sections[i].Visible {
			t.Errorf("section[%d] not visible", i)
		}
	}

	// The AI's copy overlaid the preset seed (flat fields for legacy, settings for new types).
	if cfg.Sections[0].Heading != "Indiranagar's favourite family salon" {
		t.Errorf("hero heading = %q", cfg.Sections[0].Heading)
	}
	pl := cfg.Sections[2]
	if got, _ := pl.Settings["heading"].(string); got != "Our services & honest prices" {
		t.Errorf("price-list heading = %q", got)
	}
	// The AI's blocks REPLACED the preset's 9 starter rows — real content, incl. an
	// honestly-empty price on the second row.
	if len(pl.Blocks) != 3 {
		t.Fatalf("price-list blocks = %d, want the AI's 3 (preset rows must be replaced)", len(pl.Blocks))
	}
	if name, _ := pl.Blocks[1].Settings["name"].(string); name != "Haircut & style" {
		t.Errorf("row name = %q", name)
	}
	if price, _ := pl.Blocks[1].Settings["price"].(string); price != "From ₹499" {
		t.Errorf("row price = %q", price)
	}
	if price, ok := pl.Blocks[2].Settings["price"]; ok && price != "" {
		t.Errorf("hair-spa price should be empty (honest prices), got %v", price)
	}
	// A registry setting rode along and validated (select option).
	if got, _ := cfg.Sections[3].Settings["layout"].(string); got != "carousel" {
		t.Errorf("google-reviews layout = %v", cfg.Sections[3].Settings["layout"])
	}
	// The foreign product id was filtered; the real one kept.
	if got := cfg.Sections[4].ProductIDs; len(got) != 1 || got[0] != 1 {
		t.Errorf("services product_ids = %v, want [1]", got)
	}
}

func TestResolveTemplateChoice_Precedence(t *testing.T) {
	cases := []struct {
		name   string
		in     GenerateInput
		aiPick string
		want   string
	}{
		{"owner pick wins", GenerateInput{Template: "classic-store"}, "elegant", "classic-store"},
		{"flag lets AI override the default", GenerateInput{Template: "classic-store", AllowTemplateChoice: true}, "elegant", "elegant"},
		{"flag + bad AI pick falls back to the default", GenerateInput{Template: "classic-store", AllowTemplateChoice: true}, "bogus", "classic-store"},
		{"no pick: AI fills", GenerateInput{}, "elegant", "elegant"},
		{"no pick + bad AI pick: safe default", GenerateInput{}, "bogus", defaultTemplateID},
		{"no pick + empty AI pick: safe default", GenerateInput{}, "", defaultTemplateID},
	}
	for _, tc := range cases {
		if got := resolveTemplateChoice(tc.in, tc.aiPick); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveThemeChoice_Precedence(t *testing.T) {
	// An explicit owner theme wins — the AI's look is ignored, today's resolveTheme path.
	got := resolveThemeChoice(GenerateInput{Theme: Theme{Preset: "warm-rose"}}, "warm-handmade", "classic-store")
	if got.Look != "" || got.Primary != "#b45309" || len(got.Schemes) != 0 {
		t.Errorf("owner theme should win untouched: %+v", got)
	}
	// No owner pick → the AI's curated look applies (palette from OUR table).
	got = resolveThemeChoice(GenerateInput{}, "warm-handmade", "classic-store")
	look, _ := LookByID("warm-handmade")
	if got.Look != "warm-handmade" || len(got.Schemes) == 0 || got.Schemes[0].Background != look.Schemes[0].Background {
		t.Errorf("AI look not applied: %+v", got)
	}
	// No pick + unusable AI look → the coherence map fills the CHOSEN TEMPLATE's default
	// look (§5), so the site is template-coherent rather than a bare neutral.
	got = resolveThemeChoice(GenerateInput{}, "#ff0000", "boutique-luxe")
	def, _ := DefaultLookForTemplate("boutique-luxe")
	if got.Look != def.ID || def.ID != "jewellery-luxe" || len(got.Schemes) == 0 {
		t.Errorf("coherence default look not applied for boutique-luxe: %+v", got)
	}
	// No pick + unusable look + unknown template → today's fallback (normalize
	// synthesizes the neutral default later).
	got = resolveThemeChoice(GenerateInput{}, "#ff0000", "")
	if got.Look != "" || len(got.Schemes) != 0 {
		t.Errorf("bogus look + no template must fall back to the empty theme: %+v", got)
	}
}

func TestComposePlan_ClampsToMaxSections(t *testing.T) {
	p := sitePlan{Template: "classic-store", Business: Business{Name: "T"}}
	for i := 0; i < maxSections+3; i++ {
		p.Sections = append(p.Sections, planSection{Type: "hero", Heading: fmt.Sprintf("s%d", i)})
	}
	cfg := composePlan(p, GenerateInput{Template: "classic-store"}, map[int64]bool{})
	if len(cfg.Sections) != maxSections {
		t.Fatalf("got %d sections, want %d", len(cfg.Sections), maxSections)
	}
	if cfg.Sections[0].Heading != "s0" || cfg.Sections[maxSections-1].Heading != fmt.Sprintf("s%d", maxSections-1) {
		t.Error("clamp must keep the FIRST sections (conversion-critical first)")
	}
}

func TestComposeSection_PresetFallbacks(t *testing.T) {
	// Unknown preset → the type's first preset (same as the assistant's add_section).
	s, ok := composeSection(planSection{Type: "price-list", Preset: "nope"}, nil)
	if !ok {
		t.Fatal("known type rejected")
	}
	def, _ := SectionDefByType("price-list")
	want := presetSection(def, "")
	if len(s.Blocks) != len(want.Blocks) {
		t.Errorf("unknown preset: got %d starter blocks, want %d", len(s.Blocks), len(want.Blocks))
	}
	// All-unknown AI blocks → keep the preset's starter blocks (never an empty section).
	s, _ = composeSection(planSection{Type: "faq", Blocks: []planBlock{{Type: "bogus"}}}, nil)
	fdef, _ := SectionDefByType("faq")
	if len(s.Blocks) != len(presetSection(fdef, "").Blocks) {
		t.Errorf("faq should keep preset blocks when every AI block is unknown, got %d", len(s.Blocks))
	}
	// Unknown section type → dropped, not fatal.
	if _, ok := composeSection(planSection{Type: "mega-carousel"}, nil); ok {
		t.Error("unknown section type must be dropped")
	}
}

// TestGenerate_AdversarialPlanCaged proves a hostile plan is neutralized by the SAME
// cage a human edit runs — no new sanitizer, just presetSection/applySectionSettings/
// mergeBlockSettings + Config.Validate.
func TestGenerate_AdversarialPlanCaged(t *testing.T) {
	evil := `{
	  "look_id": "#ff0000; } body { display:none }",
	  "template": "<script>alert(1)</script>",
	  "business": {"name":"Evil Co"},
	  "sections": [
	    {"type":"hero","heading":"<script>alert(1)</script> Salon",
	     "settings":{"image":"javascript:alert(1)","background":"#ff0000","hack":"x"}},
	    {"type":"hours-location","settings":{"map_embed":"https://evil.com/maps"}},
	    {"type":"price-list","blocks":[
	      {"type":"row","settings":{"name":"Cut","price":"₹499","evil":"<script>alert(1)</script>"}}]},
	    {"type":"services","product_ids":[7777]}
	  ]
	}`
	p := &scriptedProvider{responses: []string{evil}}
	cfg, _, err := Generate(context.Background(), p, GenerateInput{
		BusinessName: "Real Name", Products: testProducts(),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	// Unknown look/template → safe fallbacks; the model never reaches colours or code.
	if cfg.Template != defaultTemplateID {
		t.Errorf("template = %q, want %q", cfg.Template, defaultTemplateID)
	}
	// The injected look string never survives: compose falls to the resolved template's
	// TRUSTED curated default look (coherence map §5), never a raw model value. Any look
	// present must be a real curated id.
	if cfg.Theme.Look != "" {
		if _, ok := LookByID(cfg.Theme.Look); !ok {
			t.Errorf("non-curated look survived: %q", cfg.Theme.Look)
		}
	}
	hero := cfg.Sections[0]
	if hero.Image != "" {
		t.Errorf("javascript: image survived: %q", hero.Image)
	}
	if _, ok := hero.Settings["background"]; ok {
		t.Error("colour smuggled through an unknown setting key")
	}
	if _, ok := hero.Settings["hack"]; ok {
		t.Error("unknown setting key survived")
	}
	// Heading stays INERT DATA (trim+cap only; the storefront renders it escaped —
	// the documented S8 text contract, same as a human edit).
	if !strings.Contains(hero.Heading, "Salon") {
		t.Errorf("heading unexpectedly rewritten: %q", hero.Heading)
	}
	var hl, pl, sv *Section
	for i := range cfg.Sections {
		switch cfg.Sections[i].Type {
		case "hours-location":
			hl = &cfg.Sections[i]
		case "price-list":
			pl = &cfg.Sections[i]
		case "services":
			sv = &cfg.Sections[i]
		}
	}
	if hl == nil || pl == nil || sv == nil {
		t.Fatalf("sections missing: %v", sectionTypes(cfg))
	}
	if got, _ := hl.Settings["map_embed"].(string); got != "" {
		t.Errorf("foreign-host embed survived: %q", got)
	}
	if _, ok := pl.Blocks[0].Settings["evil"]; ok {
		t.Error("unknown block setting survived mergeBlockSettings")
	}
	if len(sv.ProductIDs) != 0 {
		t.Errorf("foreign product id survived: %v", sv.ProductIDs)
	}
}

func TestGenerate_ThinPlanGainsIndiaP0Floor(t *testing.T) {
	thin := `{"business":{"name":"Tiny"},"sections":[{"type":"hero","heading":"Hi"}]}`
	p := &scriptedProvider{responses: []string{thin}}
	cfg, _, err := Generate(context.Background(), p, GenerateInput{Template: "classic-store"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, want := range []string{"hero", "whatsapp-banner", "trust-strip", "contact"} {
		if !hasSectionType(cfg, want) {
			t.Errorf("floor missing %q: %v", want, sectionTypes(cfg))
		}
	}
	if cfg.Sections[0].Type != "hero" || cfg.Sections[len(cfg.Sections)-1].Type != "contact" {
		t.Errorf("floor order wrong: %v", sectionTypes(cfg))
	}
	// The appended sections carry trusted preset content, never an empty box.
	for _, s := range cfg.Sections {
		if s.Type == "whatsapp-banner" {
			if h, _ := s.Settings["heading"].(string); h == "" {
				t.Error("whatsapp-banner floor section has no preset content")
			}
		}
	}
}

func TestEnsureCoreSections_Floor(t *testing.T) {
	// A booking-cta already counts as the WhatsApp entry point — no banner duplicated.
	cfg := Config{Business: Business{Name: "X"}, Sections: []Section{
		{Type: "hero", Visible: true}, {Type: "booking-cta", Visible: true}}}
	ensureCoreSections(&cfg, nil)
	if hasSectionType(cfg, "whatsapp-banner") {
		t.Error("whatsapp-banner added despite booking-cta present")
	}
	if !hasSectionType(cfg, "trust-strip") || !hasSectionType(cfg, "contact") {
		t.Errorf("floor incomplete: %v", sectionTypes(cfg))
	}
	// Products present + no services section → a services section with all ids.
	cfg = Config{Business: Business{Name: "X"}, Sections: []Section{{Type: "hero", Visible: true}}}
	ensureCoreSections(&cfg, testProducts())
	found := false
	for _, s := range cfg.Sections {
		if s.Type == "services" && len(s.ProductIDs) == 2 {
			found = true
		}
	}
	if !found {
		t.Errorf("services floor missing: %v", sectionTypes(cfg))
	}
	// At the cap: nothing appended, nothing dropped.
	full := Config{Business: Business{Name: "X"}}
	for i := 0; i < maxSections; i++ {
		full.Sections = append(full.Sections, Section{Type: "cta", Visible: true})
	}
	ensureCoreSections(&full, nil)
	if len(full.Sections) != maxSections {
		t.Errorf("cap not respected: %d sections", len(full.Sections))
	}
}

func TestRecipes_AllBusinessTypesYieldValidIndiaP0Spines(t *testing.T) {
	types := map[string]bool{"": true}
	for _, tmpl := range Templates {
		types[tmpl.BusinessType] = true
	}
	for bt := range types {
		rec := recipeFor(bt)
		if len(rec) == 0 {
			t.Fatalf("%q: empty recipe", bt)
		}
		plan := sitePlan{Business: Business{Name: "T"}}
		hasHero := false
		for _, e := range rec {
			def, ok := SectionDefByType(e.Type)
			if !ok {
				t.Errorf("%q: unknown recipe type %q", bt, e.Type)
				continue
			}
			if e.Type == "hero" {
				hasHero = true
			}
			if e.Preset != "" {
				found := false
				for _, pr := range def.Presets {
					if pr.ID == e.Preset {
						found = true
					}
				}
				if !found {
					t.Errorf("%q: recipe preset %q unknown for %q", bt, e.Preset, e.Type)
				}
			}
			if e.Why == "" {
				t.Errorf("%q: recipe entry %q has no why-line", bt, e.Type)
			}
			plan.Sections = append(plan.Sections, planSection{Type: e.Type, Preset: e.Preset})
		}
		if !hasHero {
			t.Errorf("%q: recipe has no hero", bt)
		}
		// Composing the raw recipe + the deterministic floor must yield the full
		// India-P0 set on a valid config.
		cfg := composePlan(plan, GenerateInput{Template: "classic-store"}, map[int64]bool{})
		if err := cfg.Validate(TemplateExists, map[int64]bool{}); err != nil {
			t.Fatalf("%q: recipe spine fails Validate: %v", bt, err)
		}
		ensureCoreSections(&cfg, nil)
		if !hasSectionType(cfg, "hero") || !hasSectionType(cfg, "trust-strip") || !hasSectionType(cfg, "contact") ||
			!(hasSectionType(cfg, "whatsapp-banner") || hasSectionType(cfg, "booking-cta")) {
			t.Errorf("%q: India-P0 floor incomplete after recipe: %v", bt, sectionTypes(cfg))
		}
		if len(cfg.Sections) > maxSections {
			t.Errorf("%q: %d sections over the cap", bt, len(cfg.Sections))
		}
	}
}

// TestComposePromptBudget bounds the assembled prompt (system + a typical salon user
// message) — the AI-1 token-bulk tripwire (plan §7 estimates ~4-6k tokens/site
// TOTAL; the INPUT half must stay ≤ ~5k tokens ≈ 20k chars at ~4 chars/token).
func TestComposePromptBudget(t *testing.T) {
	in := salonInput()
	in.Description = strings.Repeat("Family salon in Indiranagar since 2015. ", 15) // ~600 chars
	for i := int64(3); i < 13; i++ {
		in.Products = append(in.Products, ProductRef{ID: i, Name: fmt.Sprintf("Service %d", i),
			Category: "Hair", Price: "₹499", Description: "A popular salon service."})
	}
	system := composeSystemPrompt()
	user := buildUserMessage(in)
	estTokens := (len(system) + len(user)) / 4
	t.Logf("prompt budget: system=%d chars, user=%d chars, est %d tokens", len(system), len(user), estTokens)
	if estTokens > 5000 {
		t.Errorf("prompt too large: est %d tokens (target <=5000)", estTokens)
	}
	// The library block must carry every registry type (the model sees the full vocabulary).
	for _, def := range RegistryDefs() {
		if !strings.Contains(system, "- "+def.Type+" (") {
			t.Errorf("system prompt missing section type %q", def.Type)
		}
	}
	for _, l := range curatedLooks {
		if !strings.Contains(system, l.ID) {
			t.Errorf("system prompt missing look %q", l.ID)
		}
	}
}

// TestLiveGeminiComposeWebsite exercises the real Gemini API through the full compose
// loop. Skipped unless GEMINI_API_KEY is set, so normal `go test` stays offline.
//
//	GEMINI_API_KEY=... go test -run TestLiveGeminiCompose ./internal/website/ -v
func TestLiveGeminiComposeWebsite(t *testing.T) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("set GEMINI_API_KEY to run the live compose integration test")
	}
	p := llm.NewGemini(key, os.Getenv("GEMINI_MODEL"))
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cfg, tokens, err := Generate(ctx, p, salonInput())
	if err != nil {
		t.Fatalf("live generate failed: %v", err)
	}
	t.Logf("live compose: template=%s look=%s sections=%v tokens=%d",
		cfg.Template, cfg.Theme.Look, sectionTypes(cfg), tokens)
	if !hasSectionType(cfg, "hero") {
		t.Error("live plan has no hero")
	}
}

// --- small test helpers ---

func sectionTypes(c Config) []string {
	out := make([]string, len(c.Sections))
	for i, s := range c.Sections {
		out[i] = s.Type
	}
	return out
}

func hasSectionType(c Config, t string) bool {
	for _, s := range c.Sections {
		if s.Type == t {
			return true
		}
	}
	return false
}
