package website

import (
	"context"
	"strings"
	"testing"
)

// WEBSITE_TEMPLATE_REFRESH_SPEC slice 2: the 3 new templates (§4) + the template↔look↔
// recipe coherence map (§5). These pin the Go metadata + coherence + generation wiring
// the frontend's templateStyles.ts descriptors are keyed against.

// newTemplateIDs are the exact ids the frontend adds descriptors for — the shared contract.
var newTemplateIDs = []string{"bold-modern", "editorial-lux", "playful-pop"}

// TestNewTemplates_ExistAndValid: each new template is registry-known, has a name, a
// non-empty registry-valid Sections order, and a business type that yields a full recipe.
func TestNewTemplates_ExistAndValid(t *testing.T) {
	for _, id := range newTemplateIDs {
		if !TemplateExists(id) {
			t.Errorf("TemplateExists(%q) = false", id)
			continue
		}
		tm, _ := TemplateByID(id)
		if strings.TrimSpace(tm.Name) == "" {
			t.Errorf("%s: empty Name", id)
		}
		if strings.TrimSpace(tm.Description) == "" {
			t.Errorf("%s: empty Description (gallery caption)", id)
		}
		if len(tm.BestFor) == 0 {
			t.Errorf("%s: no BestFor tags", id)
		}
		if len(tm.Sections) == 0 {
			t.Errorf("%s: no default Sections", id)
		}
		for _, sec := range tm.Sections {
			if !HasSectionType(sec) {
				t.Errorf("%s: default section %q is not a registry type", id, sec)
			}
		}
		// The business type must resolve to a non-empty India-P0 recipe spine.
		if len(recipeFor(tm.BusinessType)) == 0 {
			t.Errorf("%s: business type %q yields an empty recipe", id, tm.BusinessType)
		}
	}
}

// TestNewTemplates_BusinessTypeRecipes pins the §5 recipe wiring for the new business
// types (DTC→retail, lifestyle→generic, playful→retail): a plausible spine, never generic
// by accident where the spec calls for retail.
func TestNewTemplates_BusinessTypeRecipes(t *testing.T) {
	// dtc + playful must map to the retail spine (a services/gallery/offer commerce flow),
	// lifestyle to the generic spine — assert via a spine marker unique enough to tell them
	// apart: the retail recipe leads hero → services → gallery.
	retailLead := []string{"hero", "services", "gallery"}
	for _, bt := range []string{"dtc", "playful"} {
		rec := recipeFor(bt)
		for i, want := range retailLead {
			if i >= len(rec) || rec[i].Type != want {
				t.Errorf("recipeFor(%q) is not the retail spine: %+v", bt, rec)
				break
			}
		}
	}
	// lifestyle → generic (the default): hero → services → about.
	gen := recipeFor("lifestyle")
	if len(gen) < 3 || gen[0].Type != "hero" || gen[1].Type != "services" || gen[2].Type != "about" {
		t.Errorf("recipeFor(\"lifestyle\") is not the generic spine: %+v", gen)
	}
}

// TestTemplateCoherenceMap_AllValid is the §5 gate: EVERY template (the 10 existing + the
// 3 new) pairs with a real curated look. This is what keeps generation from picking a
// clashing template+look — the fallback the compose path consults is always valid.
func TestTemplateCoherenceMap_AllValid(t *testing.T) {
	for _, tm := range Templates {
		if strings.TrimSpace(tm.DefaultLook) == "" {
			t.Errorf("%s: DefaultLook is empty", tm.ID)
		}
		look, ok := DefaultLookForTemplate(tm.ID)
		if !ok {
			t.Errorf("%s: DefaultLookForTemplate did not resolve (DefaultLook=%q)", tm.ID, tm.DefaultLook)
			continue
		}
		if look.ID != tm.DefaultLook {
			t.Errorf("%s: resolved look %q != DefaultLook %q", tm.ID, look.ID, tm.DefaultLook)
		}
		if _, ok := LookByID(tm.DefaultLook); !ok {
			t.Errorf("%s: DefaultLook %q is not a curated look id", tm.ID, tm.DefaultLook)
		}
	}
	// Spot-check the spec §5 pairings for the new templates.
	want := map[string]string{
		"bold-modern":   "clean-retail",
		"editorial-lux": "premium-editorial",
		"playful-pop":   "festive-vibrant",
	}
	for id, lookID := range want {
		if l, ok := DefaultLookForTemplate(id); !ok || l.ID != lookID {
			t.Errorf("%s: default look = %q, want %q (spec §5)", id, l.ID, lookID)
		}
	}
}

// TestDefaultLookForTemplate_UnknownTemplate fails closed for an unknown id so the
// compose fallback degrades to today's neutral synthesis rather than a bogus look.
func TestDefaultLookForTemplate_UnknownTemplate(t *testing.T) {
	if _, ok := DefaultLookForTemplate("no-such-template"); ok {
		t.Error("unknown template should not resolve a default look")
	}
	if _, ok := DefaultLookForTemplate(""); ok {
		t.Error("empty template id should not resolve a default look")
	}
}

// TestGeneration_KnowsNewTemplates: the compose prompt lists each new template with its
// coherent look pairing, so the AI can recommend it.
func TestGeneration_KnowsNewTemplates(t *testing.T) {
	system := composeSystemPrompt()
	pairs := map[string]string{
		"bold-modern":   "clean-retail",
		"editorial-lux": "premium-editorial",
		"playful-pop":   "festive-vibrant",
	}
	for id, look := range pairs {
		line := "- " + id + " (look " + look + ")"
		if !strings.Contains(system, line) {
			t.Errorf("compose prompt missing template line %q", line)
		}
	}
}

// TestGenerate_ComposesNewTemplatePlan proves generation can name a new template AND that
// an omitted look is filled by the coherence map (the palette stays OURS).
func TestGenerate_ComposesNewTemplatePlan(t *testing.T) {
	plan := `{
	  "look_id": "",
	  "template": "bold-modern",
	  "business": {"name":"Pulse Audio","tagline":"Sound that moves you"},
	  "sections": [
	    {"type":"hero","heading":"Bold audio, built to move","subheading":"Gear for every beat"},
	    {"type":"services","heading":"Shop the range","product_ids":[1,2]},
	    {"type":"trust-strip"},
	    {"type":"whatsapp-banner"},
	    {"type":"contact","heading":"Reach us"}
	  ],
	  "seo": {"title":"Pulse Audio","description":"D2C audio gear.","keywords":["audio"]}
	}`
	p := &scriptedProvider{responses: []string{plan}}
	cfg, _, err := Generate(context.Background(), p, GenerateInput{
		BusinessName: "Pulse Audio", Template: "", Products: testProducts(),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if cfg.Template != "bold-modern" {
		t.Errorf("template = %q, want the AI's new-template pick %q", cfg.Template, "bold-modern")
	}
	// The AI left look_id empty → the coherence map (§5) seeds bold-modern's default look.
	if cfg.Theme.Look != "clean-retail" {
		t.Errorf("look = %q, want the coherence default %q", cfg.Theme.Look, "clean-retail")
	}
	look, _ := LookByID("clean-retail")
	if len(cfg.Theme.Schemes) == 0 || cfg.Theme.Schemes[0].Background != look.Schemes[0].Background {
		t.Errorf("coherence look palette not copied from OUR table: %+v", cfg.Theme.Schemes)
	}
	// New generation is stamped with the current template version (slice 1 mechanism).
	if cfg.Theme.TemplateVersion != TemplateVersionCurrent {
		t.Errorf("template_version = %d, want %d", cfg.Theme.TemplateVersion, TemplateVersionCurrent)
	}
	if !hasSectionType(cfg, "hero") {
		t.Errorf("new-template plan lost its hero: %v", sectionTypes(cfg))
	}
}
