package website

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// These tests pin the AI-2 self-critique SAFETY PROPERTY (WEBSITE_AI_V2 plan §4.2 +
// §6 AI-2): the critique can only ever improve or no-op. Every failure path — a
// provider error, garbage output, a plan that fails Validate, a degraded rewrite —
// returns call 1's validated config BYTE-IDENTICAL. Provably never worse than
// one-shot. All offline: the llm.Provider is scripted (the compose/assist pattern).

// improvedSalonPlan is a plausible critique replacement for salonPlan's draft: more
// sections (hours-location + faq added), more specific copy, and two adversarial
// values (a javascript: image + an unknown setting) proving the improvement runs
// through the SAME compose + Validate cage as call 1.
const improvedSalonPlan = `{
  "look_id": "premium-editorial",
  "template": "elegant",
  "business": {"name":"should be re-pinned","tagline":"Indiranagar's family salon since 2015",
               "about":"Since 2015, Glow Family Salon has styled Indiranagar — walk in, glow out.",
               "whatsapp":"+91 98450 12345"},
  "sections": [
    {"type":"hero","heading":"Glow like family, since 2015","subheading":"Indiranagar's neighbourhood salon.","cta":"Book on WhatsApp",
     "settings":{"image":"javascript:alert(1)","hack":"x"}},
    {"type":"booking-cta","heading":"Book your visit",
     "blocks":[{"type":"service","settings":{"name":"Haircut"}},{"type":"service","settings":{"name":"Gold facial"}}]},
    {"type":"price-list","preset":"price-list-salon","heading":"Honest prices, no surprises",
     "blocks":[
       {"type":"category","settings":{"title":"Hair"}},
       {"type":"row","settings":{"name":"Haircut & style","price":"From ₹499","from":true,"category_id":"Hair"}}
     ]},
    {"type":"before-after","heading":"See the transformation"},
    {"type":"google-reviews","heading":"Loved across Bengaluru"},
    {"type":"hours-location","heading":"Visit us in Indiranagar"},
    {"type":"faq","heading":"Good to know"},
    {"type":"trust-strip"},
    {"type":"whatsapp-banner"},
    {"type":"contact","heading":"Find us in Indiranagar"}
  ],
  "seo": {"title":"Glow Family Salon Indiranagar","description":"Family salon in Indiranagar since 2015.","keywords":["salon","indiranagar"]}
}`

// setCritique flips the kill switch for the duration of a test.
func setCritique(t *testing.T, on bool) {
	t.Helper()
	prev := CritiqueEnabled
	CritiqueEnabled = on
	t.Cleanup(func() { CritiqueEnabled = prev })
}

// call1Salon produces call 1's validated config (the critique's base) by running
// Generate with the critique disabled — the exact object applyCritique receives.
func call1Salon(t *testing.T) Config {
	t.Helper()
	prev := CritiqueEnabled
	CritiqueEnabled = false
	defer func() { CritiqueEnabled = prev }()
	p := &scriptedProvider{responses: []string{salonPlan}}
	cfg, _, err := Generate(context.Background(), p, salonInput())
	if err != nil {
		t.Fatalf("call-1 generate: %v", err)
	}
	return cfg
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func TestApplyCritique_VerdictGoodKeepsCall1(t *testing.T) {
	base := call1Salon(t)
	in := salonInput()
	validIDs := productIDSet(in.Products)
	baseJSON := mustJSON(t, base)

	for _, raw := range []string{
		`{"verdict":"good"}`,
		"```json\n{\"verdict\":\"GOOD\"}\n```",           // fenced + case-insensitive
		`{"verdict":"good","sections":[{"type":"hero"}]}`, // verdict wins over a stray plan
	} {
		got, verdict := applyCritique(base, raw, in, validIDs)
		if verdict != critiqueVerdictGood {
			t.Errorf("%q: verdict = %q, want %q", raw, verdict, critiqueVerdictGood)
		}
		if mustJSON(t, got) != baseJSON {
			t.Errorf("%q: config changed on a good verdict — must be byte-identical", raw)
		}
	}
}

func TestApplyCritique_ImprovementLands(t *testing.T) {
	base := call1Salon(t)
	in := salonInput()
	got, verdict := applyCritique(base, improvedSalonPlan, in, productIDSet(in.Products))
	if verdict != critiqueVerdictImproved {
		t.Fatalf("verdict = %q, want %q", verdict, critiqueVerdictImproved)
	}
	if len(got.Sections) <= len(base.Sections) {
		t.Errorf("improvement has %d sections, base %d — expected MORE", len(got.Sections), len(base.Sections))
	}
	hero := got.Sections[0]
	if hero.Heading != "Glow like family, since 2015" {
		t.Errorf("improved hero heading = %q", hero.Heading)
	}
	// Validate + compose cage ran on the improvement (the same cage call 1 runs).
	if hero.Image != "" {
		t.Errorf("javascript: image survived the improvement: %q", hero.Image)
	}
	if _, ok := hero.Settings["hack"]; ok {
		t.Error("unknown setting key survived the improvement")
	}
	// The post-compose invariants ran: owner's name re-pinned, WhatsApp float on.
	if got.Business.Name != "Glow Family Salon" {
		t.Errorf("business name = %q — the owner's name must be re-pinned", got.Business.Name)
	}
	if !got.Theme.WhatsAppFloat {
		t.Error("WhatsApp float default lost on the improved config")
	}
	// The look came from OUR curated table, not the model.
	look, _ := LookByID("premium-editorial")
	if got.Theme.Look != "premium-editorial" || len(got.Theme.Schemes) == 0 ||
		got.Theme.Schemes[0].Background != look.Schemes[0].Background {
		t.Errorf("improved look not applied from curatedLooks: %+v", got.Theme.Look)
	}
	// The India-P0 floor held.
	for _, want := range []string{"hero", "trust-strip", "whatsapp-banner", "contact"} {
		if !hasSectionType(got, want) {
			t.Errorf("floor missing %q: %v", want, sectionTypes(got))
		}
	}
}

// TestApplyCritique_FallbackPaths is the adversarial proof: every failure mode
// returns call 1's config byte-identical (never worse than one-shot).
func TestApplyCritique_FallbackPaths(t *testing.T) {
	base := call1Salon(t)
	in := salonInput()
	validIDs := productIDSet(in.Products)
	baseJSON := mustJSON(t, base)

	// A VALID but smaller plan: after compose + the India-P0 floor it yields fewer
	// sections than base (salonPlan's 8) → a degraded rewrite → fallback.
	fewer := `{"sections":[{"type":"hero","heading":"Small"},{"type":"about","body":"tiny"}]}`

	cases := []struct {
		name, raw, wantVerdict string
	}{
		{"garbage prose", "sorry, here are my thoughts on the draft…", critiqueFallbackUnparseable},
		{"empty object", "{}", critiqueFallbackUnparseable},
		{"verdict without a plan", `{"verdict":"needs-work"}`, critiqueFallbackUnparseable},
		{"empty sections", `{"sections":[]}`, critiqueFallbackUnparseable},
		{"plan fails Validate (all unknown types)", `{"sections":[{"type":"mega-carousel"},{"type":"bogus"}]}`, critiqueFallbackInvalid},
		{"degraded rewrite (fewer sections)", fewer, critiqueFallbackDegraded},
	}
	for _, tc := range cases {
		got, verdict := applyCritique(base, tc.raw, in, validIDs)
		if verdict != tc.wantVerdict {
			t.Errorf("%s: verdict = %q, want %q", tc.name, verdict, tc.wantVerdict)
		}
		if mustJSON(t, got) != baseJSON {
			t.Errorf("%s: fallback config differs from call 1's — must be byte-identical", tc.name)
		}
	}
}

// TestGenerate_CritiqueTokensSummed pins the wiring: Generate makes exactly 2 calls
// on the happy path (the 2-call ceiling), sums the tokens of BOTH, and a "good"
// verdict returns call 1's config unchanged.
func TestGenerate_CritiqueTokensSummed(t *testing.T) {
	base := call1Salon(t)
	setCritique(t, true)
	p := &scriptedProvider{responses: []string{salonPlan, `{"verdict":"good"}`}}
	cfg, tokens, err := Generate(context.Background(), p, salonInput())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if p.calls != 2 {
		t.Errorf("provider calls = %d, want exactly 2 (compose + critique)", p.calls)
	}
	if tokens != 2 {
		t.Errorf("tokens = %d, want 2 (1 per scripted call, both calls summed)", tokens)
	}
	if mustJSON(t, cfg) != mustJSON(t, base) {
		t.Error("good verdict must return call 1's config byte-identical")
	}
}

func TestGenerate_CritiqueImprovementLands(t *testing.T) {
	setCritique(t, true)
	p := &scriptedProvider{responses: []string{salonPlan, improvedSalonPlan}}
	cfg, tokens, err := Generate(context.Background(), p, salonInput())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if p.calls != 2 || tokens != 2 {
		t.Errorf("calls = %d tokens = %d, want 2/2", p.calls, tokens)
	}
	if cfg.Sections[0].Heading != "Glow like family, since 2015" {
		t.Errorf("improved copy did not land: hero = %q", cfg.Sections[0].Heading)
	}
	if !hasSectionType(cfg, "hours-location") || !hasSectionType(cfg, "faq") {
		t.Errorf("improved sections missing: %v", sectionTypes(cfg))
	}
}

// critiqueErrProvider succeeds on call 1 (the compose) then errors — the critique
// call failing mid-flight. Tokens burned by the failed call must still be counted.
type critiqueErrProvider struct {
	first string
	calls int
}

func (p *critiqueErrProvider) Generate(ctx context.Context, s string, h []llm.Message, u string) (string, int, error) {
	return p.GenerateJSON(ctx, s, h, u)
}

func (p *critiqueErrProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	p.calls++
	if p.calls == 1 {
		return salonPlan, 1, nil
	}
	return "", 3, errors.New("provider timeout")
}

func TestGenerate_CritiqueProviderErrorFallsBack(t *testing.T) {
	base := call1Salon(t)
	setCritique(t, true)
	p := &critiqueErrProvider{}
	cfg, tokens, err := Generate(context.Background(), p, salonInput())
	if err != nil {
		t.Fatalf("a critique failure must never fail the generation: %v", err)
	}
	if p.calls != 2 {
		t.Errorf("provider calls = %d, want 2 (no critique retry)", p.calls)
	}
	if tokens != 4 {
		t.Errorf("tokens = %d, want 4 (1 + 3 — the failed call's tokens still count)", tokens)
	}
	if mustJSON(t, cfg) != mustJSON(t, base) {
		t.Error("provider error must fall back to call 1's config byte-identical")
	}
}

func TestGenerate_CritiqueKillSwitch(t *testing.T) {
	setCritique(t, false)
	p := &scriptedProvider{responses: []string{salonPlan, `{"verdict":"good"}`}}
	cfg, tokens, err := Generate(context.Background(), p, salonInput())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if p.calls != 1 {
		t.Errorf("critique ran with the kill switch off: %d provider calls", p.calls)
	}
	if tokens != 1 {
		t.Errorf("tokens = %d, want 1 (compose only)", tokens)
	}
	if !hasSectionType(cfg, "hero") {
		t.Errorf("one-shot config broken: %v", sectionTypes(cfg))
	}
}

// TestCritiquePromptBudget extends the AI-1 tripwire (TestComposePromptBudget) to
// call 2: the critique INPUT (system + a typical salon draft context) must stay
// ≤ ~5k tokens ≈ 20k chars at ~4 chars/token, keeping the plan §7 total (~8-12k
// tokens/site across both calls) honest.
func TestCritiquePromptBudget(t *testing.T) {
	in := salonInput()
	in.Description = strings.Repeat("Family salon in Indiranagar since 2015. ", 15) // ~600 chars
	for i := int64(3); i < 13; i++ {
		in.Products = append(in.Products, ProductRef{ID: i, Name: fmt.Sprintf("Service %d", i),
			Category: "Hair", Price: "₹499", Description: "A popular salon service."})
	}
	base := call1Salon(t) // a typical composed draft (real blocks, 8 sections)

	system := critiqueSystemPrompt()
	user := buildCritiqueUser(base, in)
	estTokens := (len(system) + len(user)) / 4
	t.Logf("critique prompt budget: system=%d chars, user=%d chars, est %d tokens", len(system), len(user), estTokens)
	if estTokens > 5000 {
		t.Errorf("critique prompt too large: est %d tokens (target <=5000)", estTokens)
	}
	// A replacement plan needs the full vocabulary — the critique system prompt must
	// carry every registry type, every look, and the plan schema (the shared blocks).
	for _, def := range RegistryDefs() {
		if !strings.Contains(system, "- "+def.Type+" (") {
			t.Errorf("critique system prompt missing section type %q", def.Type)
		}
	}
	for _, l := range curatedLooks {
		if !strings.Contains(system, l.ID) {
			t.Errorf("critique system prompt missing look %q", l.ID)
		}
	}
	if !strings.Contains(system, `"verdict":"good"`) {
		t.Error("critique system prompt missing the good-verdict contract")
	}
	// The user message quotes the key copy + the draft (the rubric's raw material).
	for _, want := range []string{"KEY COPY TO JUDGE", "CURRENT DRAFT", "RECOMMENDED SPINE"} {
		if !strings.Contains(user, want) {
			t.Errorf("critique user message missing the %q block", want)
		}
	}
}
