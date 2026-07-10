package website

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// These tests pin landing-page mode (WEBSITE_DOMAINS_LANDING_PLAN §5): Config.Kind is a
// byte-identical additive flag ("" = store), generation swaps in the landing spine (no
// product grid / price list, a WhatsApp CTA as the single goal), and the deterministic
// floor still guarantees the landing India-P0 set (hero + WhatsApp + contact).

// landingMinConfig is a minimal valid config with Kind unset (store) — self-contained so
// the byte-identity check is independent of the shared fixtures.
func landingMinConfig() Config {
	return Config{
		Template: "classic-store",
		Business: Business{Name: "Test"},
		Sections: []Section{{Type: "hero", Heading: "Hi", Visible: true}},
	}
}

// TestConfigKind_OmitemptyByteIdentity proves a store config never emits a "kind" key
// (the omitempty that keeps every legacy row byte-identical — the golden tests are the
// broader tripwire), while a landing config carries it explicitly.
func TestConfigKind_OmitemptyByteIdentity(t *testing.T) {
	cfg := landingMinConfig()
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate store config: %v", err)
	}
	raw, _ := json.Marshal(cfg)
	if strings.Contains(string(raw), `"kind"`) {
		t.Errorf("store config emitted a kind key (breaks byte-identity): %s", raw)
	}

	cfg.Kind = KindLanding
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate landing config: %v", err)
	}
	raw, _ = json.Marshal(cfg)
	if !strings.Contains(string(raw), `"kind":"landing"`) {
		t.Errorf("landing config missing its kind key: %s", raw)
	}
}

// TestNormalizeKind pins the closed set: only KindLanding survives; everything else
// (empty, unknown, wrong case, padded) fails closed to store.
func TestNormalizeKind(t *testing.T) {
	cases := map[string]string{
		"":         KindStore,
		"landing":  KindLanding,
		"store":    KindStore,
		"garbage":  KindStore,
		"LANDING":  KindStore, // case-sensitive on purpose
		"landing ": KindStore, // no trimming — the API sends an exact token
	}
	for in, want := range cases {
		if got := NormalizeKind(in); got != want {
			t.Errorf("NormalizeKind(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestValidateNormalisesKind proves Validate coerces an unknown kind to store and lets a
// real landing value survive — the single cage a human edit and a generated config share.
func TestValidateNormalisesKind(t *testing.T) {
	cfg := landingMinConfig()
	cfg.Kind = "garbage"
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if cfg.Kind != KindStore {
		t.Errorf("garbage kind after Validate = %q, want store", cfg.Kind)
	}

	cfg.Kind = KindLanding
	if err := cfg.Validate(TemplateExists, nil); err != nil {
		t.Fatalf("validate landing: %v", err)
	}
	if cfg.Kind != KindLanding {
		t.Errorf("landing kind must survive Validate, got %q", cfg.Kind)
	}
}

// TestLandingGeneration_UsesLandingSpineInPrompt proves the compose user message swaps in
// the landing spine + note for kind=landing, and that a store generation is UNCHANGED.
func TestLandingGeneration_UsesLandingSpineInPrompt(t *testing.T) {
	landing := buildUserMessage(GenerateInput{
		BusinessName: "Serene Yoga", Kind: KindLanding,
		Description: "A calm yoga studio in Pune.", Products: testProducts(),
	})
	if !strings.Contains(landing, "LANDING PAGE") {
		t.Error("landing note missing from the compose user message")
	}
	if strings.Contains(landing, "\n- services ") {
		t.Errorf("landing spine must not recommend a product grid:\n%s", landing)
	}
	if strings.Contains(landing, "\n- price-list") {
		t.Errorf("landing spine must not recommend a price-list:\n%s", landing)
	}
	if !strings.Contains(landing, typeWhatsAppBanner) {
		t.Error("landing spine missing the WhatsApp CTA")
	}

	store := buildUserMessage(GenerateInput{
		BusinessName: "Serene Yoga",
		Description:  "A calm yoga studio in Pune.", Products: testProducts(),
	})
	if strings.Contains(store, "LANDING PAGE") {
		t.Error("store generation must not carry the landing note")
	}
	if !strings.Contains(store, "\n- services ") {
		t.Error("store spine should still recommend a services product grid")
	}
}

// TestLandingGeneration_FloorSkipsCommerce runs the full Generate loop on a thin plan and
// proves the landing floor: hero + WhatsApp + contact, Kind carried through, and NO
// services product-grid or trust-strip injected (store-only concerns).
func TestLandingGeneration_FloorSkipsCommerce(t *testing.T) {
	thin := `{"business":{"name":"Serene Yoga"},"sections":[{"type":"hero","heading":"Breathe"}]}`
	p := &scriptedProvider{responses: []string{thin}}
	cfg, _, err := Generate(context.Background(), p, GenerateInput{
		Template: "classic-store", Kind: KindLanding, Products: testProducts(),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if cfg.Kind != KindLanding {
		t.Errorf("kind = %q, want landing (must carry through compose + critique)", cfg.Kind)
	}
	if !hasSectionType(cfg, "hero") || !hasSectionType(cfg, "contact") {
		t.Errorf("landing floor incomplete: %v", sectionTypes(cfg))
	}
	if !hasSectionType(cfg, typeWhatsAppBanner) && !hasSectionType(cfg, typeBookingCTA) {
		t.Errorf("landing floor missing a WhatsApp entry: %v", sectionTypes(cfg))
	}
	if hasSectionType(cfg, "services") {
		t.Errorf("landing floor injected a product grid: %v", sectionTypes(cfg))
	}
	if hasSectionType(cfg, typeTrustStrip) {
		t.Errorf("landing floor injected a trust-strip: %v", sectionTypes(cfg))
	}
}

// TestStoreGeneration_FloorUnchanged is the freeze tripwire: the SAME thin plan with no
// kind still gets the store floor (services + trust-strip), proving store generation is
// untouched by the landing branch.
func TestStoreGeneration_FloorUnchanged(t *testing.T) {
	thin := `{"business":{"name":"Sweets"},"sections":[{"type":"hero","heading":"Hi"}]}`
	p := &scriptedProvider{responses: []string{thin}}
	cfg, _, err := Generate(context.Background(), p, GenerateInput{
		Template: "classic-store", Products: testProducts(),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if cfg.Kind != KindStore {
		t.Errorf("store kind = %q, want empty", cfg.Kind)
	}
	if !hasSectionType(cfg, "services") || !hasSectionType(cfg, typeTrustStrip) {
		t.Errorf("store floor lost a commerce section: %v", sectionTypes(cfg))
	}
}

// TestLandingRecipe_ValidRegistryAndFloor pins landingRecipe() registry-validity, that it
// carries no commerce section, and that the raw spine + the deterministic floor yield a
// valid landing India-P0 config (mirrors TestRecipes for the store recipes).
func TestLandingRecipe_ValidRegistryAndFloor(t *testing.T) {
	rec := landingRecipe()
	if len(rec) == 0 {
		t.Fatal("empty landing recipe")
	}
	plan := sitePlan{Business: Business{Name: "T"}}
	hasHero := false
	for _, e := range rec {
		if _, ok := SectionDefByType(e.Type); !ok {
			t.Errorf("landing recipe type %q not in the registry", e.Type)
		}
		if e.Type == "services" || e.Type == typePriceList {
			t.Errorf("landing recipe must never carry a commerce section: %q", e.Type)
		}
		if e.Why == "" {
			t.Errorf("landing recipe entry %q has no why-line", e.Type)
		}
		if e.Type == "hero" {
			hasHero = true
		}
		plan.Sections = append(plan.Sections, planSection{Type: e.Type, Preset: e.Preset})
	}
	if !hasHero {
		t.Error("landing recipe has no hero")
	}

	in := GenerateInput{Template: "classic-store", Kind: KindLanding}
	cfg := composePlan(plan, in, map[int64]bool{})
	finalizeComposed(&cfg, in) // stamps Kind like the real generation flow
	if err := cfg.Validate(TemplateExists, map[int64]bool{}); err != nil {
		t.Fatalf("landing spine fails Validate: %v", err)
	}
	ensureCoreSections(&cfg, testProducts())
	if !hasSectionType(cfg, "hero") || !hasSectionType(cfg, "contact") {
		t.Errorf("landing floor incomplete: %v", sectionTypes(cfg))
	}
	if !hasSectionType(cfg, typeWhatsAppBanner) && !hasSectionType(cfg, typeBookingCTA) {
		t.Errorf("landing floor missing WhatsApp entry: %v", sectionTypes(cfg))
	}
	if hasSectionType(cfg, "services") || hasSectionType(cfg, typeTrustStrip) {
		t.Errorf("landing floor added a commerce section: %v", sectionTypes(cfg))
	}
	if len(cfg.Sections) > maxSections {
		t.Errorf("%d sections over the cap", len(cfg.Sections))
	}
}

// TestLandingComposePromptBudget keeps the landing branch under the same AI-1 tripwire as
// TestComposePromptBudget — the landing note is a small conditional string, not a second
// vocabulary, so the prompt stays ≤ ~5k tokens.
func TestLandingComposePromptBudget(t *testing.T) {
	in := salonInput()
	in.Kind = KindLanding
	in.Description = strings.Repeat("A calm yoga studio in Pune since 2015. ", 15)
	for i := int64(3); i < 13; i++ {
		in.Products = append(in.Products, ProductRef{ID: i, Name: fmt.Sprintf("Class %d", i),
			Category: "Yoga", Price: "₹499", Description: "A popular class."})
	}
	system := composeSystemPrompt()
	user := buildUserMessage(in)
	estTokens := (len(system) + len(user)) / 4
	t.Logf("landing prompt budget: system=%d chars, user=%d chars, est %d tokens", len(system), len(user), estTokens)
	if estTokens > 5000 {
		t.Errorf("landing prompt too large: est %d tokens (target <=5000)", estTokens)
	}
	if !strings.Contains(user, "LANDING PAGE") {
		t.Error("landing note missing from the budgeted landing user message")
	}
}
