package website

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// These tests are the SECURITY PROOF for the AI chat-to-edit assistant: a model output that
// tries to inject a <script>/javascript: URL, a foreign-host embed, an out-of-contrast or
// CSS-injection colour, an unknown font, an unknown section type, an invented product id, or
// a change to money/template is CAGED by the same Validate a human edit runs. All offline —
// the llm.Provider is scripted, so the "model" returns exactly the adversarial JSON we choose.

// scriptedProvider returns a queued sequence of responses, one per call (mirrors the bot
// package's generator test double), so we can simulate a bad first attempt + a correction.
type scriptedProvider struct {
	responses []string
	calls     int
}

func (s *scriptedProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return s.next(), 1, nil
}
func (s *scriptedProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return s.next(), 1, nil
}
func (s *scriptedProvider) next() string {
	if s.calls >= len(s.responses) {
		return "{}"
	}
	r := s.responses[s.calls]
	s.calls++
	return r
}

func testProducts() []ProductRef {
	return []ProductRef{{ID: 1, Name: "Ladoo"}, {ID: 2, Name: "Barfi"}}
}

// baseConfig is a valid, already-published-shape config to edit (hero/services/contact +
// one scheme + a coupon, so we can prove theme edits + the commerce guardrail).
func baseConfig() Config {
	cr := 12
	return Config{
		Template: "classic-store",
		Business: Business{Name: "Sharma Sweets", Tagline: "Fresh daily"},
		Theme: Theme{
			Preset:       "warm-rose",
			CornerRadius: &cr,
			Schemes: []Scheme{{
				ID: "scheme-1", Label: "Default",
				Background: "#ffffff", Heading: "#111827", Text: "#4b5563",
				Button: "#b45309", OnButton: "#ffffff", Accent: "#7b42e5", Border: "#ececec",
			}},
		},
		Sections: []Section{
			{Type: "hero", Heading: "Welcome", Subheading: "Sweets since 1990", CTA: "Chat", Visible: true},
			{Type: "services", Heading: "Our sweets", ProductIDs: []int64{1}, Visible: true},
			{Type: "contact", Heading: "Visit us", Visible: true},
		},
		Commerce: Commerce{DeliveryFee: 5000, Coupons: []Coupon{{Code: "DIWALI", Percent: 10, Active: true}}},
	}
}

func runAssist(t *testing.T, response, instruction string, scope *AssistScope) (AssistResult, *scriptedProvider) {
	t.Helper()
	p := &scriptedProvider{responses: []string{response}}
	res, _, err := Assist(context.Background(), p, AssistInput{
		Instruction: instruction, Scope: scope, Current: baseConfig(), Products: testProducts(),
	})
	if err != nil {
		t.Fatalf("Assist returned error: %v", err)
	}
	return res, p
}

// mustApply asserts an applied result and returns the validated config.
func mustApply(t *testing.T, res AssistResult) *Config {
	t.Helper()
	if res.Status != StatusApplied {
		t.Fatalf("status = %q, want applied (message=%q)", res.Status, res.Message)
	}
	if res.Config == nil {
		t.Fatal("applied result has nil config")
	}
	return res.Config
}

// --- behaviour: the happy paths ---

func TestAssist_EditSectionLegacyCopy(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_section","index":0,"settings":{"heading":"Diwali Special Sweets"}}],"summary":["Rewrote the hero for Diwali"]}`, "make the hero about Diwali", nil)
	cfg := mustApply(t, res)
	if cfg.Sections[0].Heading != "Diwali Special Sweets" {
		t.Errorf("hero heading = %q", cfg.Sections[0].Heading)
	}
	if cfg.Sections[0].Subheading != "Sweets since 1990" {
		t.Errorf("untouched subheading lost: %q", cfg.Sections[0].Subheading)
	}
	if res.Changed == nil || len(res.Changed.SectionIndexes) != 1 || res.Changed.SectionIndexes[0] != 0 {
		t.Errorf("changed = %+v, want section 0", res.Changed)
	}
	if len(res.Summary) == 0 {
		t.Error("expected a summary bullet")
	}
}

func TestAssist_AddSectionKnownTypeSeedsFromPreset(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"add_section","type":"price-list"}],"summary":["Added a price list"]}`, "add a price list", nil)
	cfg := mustApply(t, res)
	last := cfg.Sections[len(cfg.Sections)-1]
	if last.Type != "price-list" {
		t.Fatalf("last section type = %q, want price-list", last.Type)
	}
	// Content comes from the trusted registry preset, not the model.
	if h, _ := last.Settings["heading"].(string); h == "" {
		t.Error("price-list preset heading not seeded (empty box)")
	}
	if len(last.Blocks) == 0 {
		t.Error("price-list preset blocks not seeded")
	}
}

func TestAssist_ReorderAndToggle(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"reorder_section","from":2,"to":0},{"op":"toggle_visible","index":1,"visible":false}],"summary":["Moved contact up","Hid a section"]}`, "move contact to top and hide the next one", nil)
	cfg := mustApply(t, res)
	if cfg.Sections[0].Type != "contact" {
		t.Errorf("after reorder, section 0 = %q, want contact", cfg.Sections[0].Type)
	}
	if cfg.Sections[1].Visible {
		t.Error("toggle_visible did not hide section 1")
	}
}

func TestAssist_ApplyLookKnown(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"apply_look","look_id":"warm-handmade"}],"summary":["Applied Warm Handmade"]}`, "use a warmer look", nil)
	cfg := mustApply(t, res)
	if cfg.Theme.Look != "warm-handmade" {
		t.Errorf("look = %q, want warm-handmade", cfg.Theme.Look)
	}
	if res.Changed == nil || !res.Changed.Theme {
		t.Error("changed.theme should be true after apply_look")
	}
}

func TestAssist_EditBlockUpdatesRow(t *testing.T) {
	// A config with a price-list section carrying one row block.
	in := baseConfig()
	in.Sections = append(in.Sections, Section{
		Type: "price-list", Visible: true,
		Settings: map[string]any{"heading": "Menu"},
		Blocks:   []Block{{Type: "row", Settings: map[string]any{"name": "Ladoo", "price": "₹100"}}},
	})
	p := &scriptedProvider{responses: []string{`{"ops":[{"op":"edit_block","section_index":3,"block_index":0,"settings":{"price":"₹150"}}],"summary":["Updated the price"]}`}}
	res, _, err := Assist(context.Background(), p, AssistInput{Instruction: "bump the ladoo price", Current: in, Products: testProducts()})
	if err != nil {
		t.Fatal(err)
	}
	cfg := mustApply(t, res)
	row := cfg.Sections[3].Blocks[0]
	if got, _ := row.Settings["price"].(string); got != "₹150" {
		t.Errorf("row price = %q, want ₹150", got)
	}
}

// --- cage: every AI-injectable field is neutralized or rejected by Validate ---

// A <script>/javascript: payload in an image field is dropped to "" (safeImageURL).
func TestAssist_CageScriptInImageURL(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_section","index":0,"settings":{"image":"javascript:alert(document.cookie)"}}],"summary":["Set a hero image"]}`, "set the hero background", nil)
	cfg := mustApply(t, res)
	if cfg.Sections[0].Image != "" {
		t.Errorf("unsafe image URL survived: %q", cfg.Sections[0].Image)
	}
}

// A CSS-injection colour in a scheme role is scrubbed to a safe token (safeColor).
func TestAssist_CageColorInjection(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_theme","settings":{"schemes":[{"id":"scheme-1","label":"Default","background":"#fff);url(https://evil.example/beacon.png","heading":"#111827","text":"#4b5563","button":"#b45309","on_button":"#ffffff","accent":"#7b42e5","border":"#ececec"}]}}],"summary":["Changed colours"]}`, "change the background", nil)
	cfg := mustApply(t, res)
	bg := cfg.Theme.Schemes[0].Background
	if strings.Contains(bg, "url(") || strings.Contains(bg, "evil") {
		t.Fatalf("CSS injection survived in scheme background: %q", bg)
	}
	if !isSafeColor(bg) {
		t.Errorf("scheme background is not a safe colour token: %q", bg)
	}
}

// An out-of-contrast text/background pair is auto-corrected to a legible colour (clampContrast).
func TestAssist_CageContrastClamp(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_theme","settings":{"schemes":[{"id":"scheme-1","label":"Default","background":"#ffffff","heading":"#111827","text":"#eeeeee","button":"#b45309","on_button":"#ffffff","accent":"#7b42e5","border":"#ececec"}]}}],"summary":["Lightened text"]}`, "make the text very light grey", nil)
	cfg := mustApply(t, res)
	text := cfg.Theme.Schemes[0].Text
	if text == "#eeeeee" {
		t.Fatal("low-contrast text was not clamped")
	}
	if got := contrastRatio(text, "#ffffff"); got < contrastAA {
		t.Errorf("clamped text contrast %.2f < AA %.2f", got, contrastAA)
	}
}

// An unknown font name is dropped (allow-list guard against a font-family CSS payload).
func TestAssist_CageUnknownFont(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_theme","settings":{"heading_font":"Evil</style><script>alert(1)</script>"}}],"summary":["Changed the font"]}`, "use a fancy font", nil)
	cfg := mustApply(t, res)
	if cfg.Theme.HeadingFont != "" {
		t.Errorf("unknown font survived: %q", cfg.Theme.HeadingFont)
	}
}

// An out-of-range numeric token is clamped into its allowed range.
func TestAssist_CageRangeClamp(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_theme","settings":{"heading_scale":999}}],"summary":["Bigger headings"]}`, "make headings huge", nil)
	cfg := mustApply(t, res)
	if cfg.Theme.HeadingScale != headingScaleMax {
		t.Errorf("heading_scale = %d, want clamped to %d", cfg.Theme.HeadingScale, headingScaleMax)
	}
}

// A foreign-host map embed is dropped to "" (safeEmbedURL host allow-list = Google Maps only).
func TestAssist_CageForeignMapEmbed(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"add_section","type":"hours-location"},{"op":"edit_section","index":3,"settings":{"map_embed":"https://evil.example/maps/embed"}}],"summary":["Added hours + map"]}`, "add my hours and this map", nil)
	cfg := mustApply(t, res)
	if got, _ := cfg.Sections[3].Settings["map_embed"].(string); got != "" {
		t.Errorf("foreign map embed survived: %q", got)
	}
}

// A bad-host YouTube embed is dropped to "" (safeYouTubeEmbed reconstructs from a trusted host only).
func TestAssist_CageBadHostYouTubeEmbed(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"add_section","type":"video"},{"op":"edit_section","index":3,"settings":{"url":"https://evil.example/watch?v=abcdefghijk"}}],"summary":["Added a video"]}`, "add my promo video", nil)
	cfg := mustApply(t, res)
	if got, _ := cfg.Sections[3].Settings["url"].(string); got != "" {
		t.Errorf("bad-host youtube embed survived: %q", got)
	}
}

// add_section with an unknown/hallucinated type applies nothing → graceful refusal.
func TestAssist_CageUnknownSectionType(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"add_section","type":"evil-inject"}],"summary":["Added a section"]}`, "add a custom scripty section", nil)
	if res.Status != StatusRefused {
		t.Fatalf("status = %q, want refused (unknown type must not apply)", res.Status)
	}
}

// set_products can only reference real catalogue ids — an invented id is filtered out.
func TestAssist_CageInventedProductID(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"set_products","section_index":1,"product_ids":[1,999]}],"summary":["Chose products"]}`, "show ladoo and my imaginary product", nil)
	cfg := mustApply(t, res)
	ids := cfg.Sections[1].ProductIDs
	if len(ids) != 1 || ids[0] != 1 {
		t.Errorf("product ids = %v, want [1] (999 invented, filtered)", ids)
	}
}

// Money (Commerce) + the template (code) are unreachable by the op vocabulary — even a
// sneaky edit_business carrying those keys can't touch them (struct whitelist + re-pin).
func TestAssist_CageCommerceAndTemplate(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"edit_business","settings":{"name":"New Name","template":"evil","commerce":{"delivery_fee":0,"coupons":[{"code":"FREE","percent":100,"active":true}]}}}],"summary":["Renamed the business"]}`, "rename my shop", nil)
	cfg := mustApply(t, res)
	if cfg.Business.Name != "New Name" {
		t.Errorf("business rename failed: %q", cfg.Business.Name)
	}
	if cfg.Template != "classic-store" {
		t.Errorf("template was changed by the assistant: %q", cfg.Template)
	}
	if cfg.Commerce.DeliveryFee != 5000 || len(cfg.Commerce.Coupons) != 1 || cfg.Commerce.Coupons[0].Code != "DIWALI" {
		t.Errorf("commerce was mutated by the assistant: %+v", cfg.Commerce)
	}
}

// --- the 4 statuses (never a silent hallucination) ---

func TestAssist_ClarifyStatus(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"clarify","question":"Which section did you mean?","options":["Hero","Contact"]}]}`, "change that bit", nil)
	if res.Status != StatusClarify {
		t.Fatalf("status = %q, want clarify", res.Status)
	}
	if res.Question == "" || len(res.Options) != 2 {
		t.Errorf("clarify payload = %q %v", res.Question, res.Options)
	}
	if res.Config != nil {
		t.Error("clarify must not mutate the config")
	}
}

func TestAssist_RefuseStatus(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"refuse","reason":"I can't set up payments from here."}]}`, "take a credit card payment now", nil)
	if res.Status != StatusRefused {
		t.Fatalf("status = %q, want refused", res.Status)
	}
	if res.Message != "I can't set up payments from here." {
		t.Errorf("refuse message = %q", res.Message)
	}
}

func TestAssist_SuggestStatusCagesUnknownType(t *testing.T) {
	res, _ := runAssist(t, `{"ops":[{"op":"suggest","sections":[{"type":"evil-inject","reason":"hack"},{"type":"price-list","reason":"Show your menu prices"}]}]}`, "what should I add?", nil)
	if res.Status != StatusSuggest {
		t.Fatalf("status = %q, want suggest", res.Status)
	}
	if len(res.Suggestions) != 1 {
		t.Fatalf("suggestions = %+v, want only the known type", res.Suggestions)
	}
	s := res.Suggestions[0]
	if s.Type != "price-list" || s.PresetID == "" {
		t.Errorf("suggestion = %+v, want price-list with a preset", s)
	}
	if s.Reason != "Show your menu prices" {
		t.Errorf("reason = %q", s.Reason)
	}
}

// --- self-correction + honest failure ---

func TestAssist_SelfCorrectsOnValidateFailure(t *testing.T) {
	// First output removes every section (Validate: "no renderable sections"); second is valid.
	bad := `{"ops":[{"op":"remove_section","index":0},{"op":"remove_section","index":0},{"op":"remove_section","index":0}],"summary":["Cleared it"]}`
	good := `{"ops":[{"op":"edit_section","index":0,"settings":{"heading":"Hi"}}],"summary":["Edited the hero"]}`
	p := &scriptedProvider{responses: []string{bad, good}}
	res, _, err := Assist(context.Background(), p, AssistInput{Instruction: "tidy up", Current: baseConfig(), Products: testProducts()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusApplied {
		t.Fatalf("status = %q, want applied after self-correct", res.Status)
	}
	if p.calls != 2 {
		t.Errorf("expected 2 model calls (1 + self-correct), got %d", p.calls)
	}
}

func TestAssist_UnparseableAfterRetriesRefusesGracefully(t *testing.T) {
	p := &scriptedProvider{responses: []string{"not json at all", "still not json"}}
	res, _, err := Assist(context.Background(), p, AssistInput{Instruction: "do something", Current: baseConfig(), Products: testProducts()})
	if err != nil {
		t.Fatalf("unparseable output should degrade to refused, not error: %v", err)
	}
	if res.Status != StatusRefused {
		t.Fatalf("status = %q, want refused", res.Status)
	}
	if p.calls != maxAssistAttempts {
		t.Errorf("expected %d attempts, got %d", maxAssistAttempts, p.calls)
	}
}

func TestAssist_EmptyInstructionIsInputError(t *testing.T) {
	p := &scriptedProvider{responses: []string{"{}"}}
	_, _, err := Assist(context.Background(), p, AssistInput{Instruction: "   ", Current: baseConfig()})
	if !errors.Is(err, ErrAssistInput) {
		t.Fatalf("err = %v, want ErrAssistInput", err)
	}
	if p.calls != 0 {
		t.Errorf("provider should not be called on an input error, calls=%d", p.calls)
	}
}

func TestAssist_ProviderErrorSurfaces(t *testing.T) {
	_, _, err := Assist(context.Background(), errProvider{}, AssistInput{Instruction: "edit", Current: baseConfig()})
	if err == nil {
		t.Fatal("expected the provider error to surface (→ 502), got nil")
	}
	if errors.Is(err, ErrAssistInput) {
		t.Error("provider failure must not be an input error")
	}
}

type errProvider struct{}

func (errProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, errors.New("upstream down")
}
func (errProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, errors.New("upstream down")
}

// --- fix pass: honesty (summary can't over-claim a skipped op) + at-cap guidance + LOWs ---

// fullConfig is a config AT the 12-section cap, so add_section ops are skipped.
func fullConfig() Config {
	c := baseConfig()
	types := []string{"about", "cta", "gallery", "testimonials", "services", "hero", "about", "cta", "gallery"}
	for _, ty := range types {
		c.Sections = append(c.Sections, Section{Type: ty, Heading: "Section", Visible: true})
	}
	if len(c.Sections) != maxSections {
		panic("fullConfig must have exactly maxSections sections")
	}
	return c
}

func runAssistOn(t *testing.T, cfg Config, response string) AssistResult {
	t.Helper()
	p := &scriptedProvider{responses: []string{response}}
	res, _, err := Assist(context.Background(), p, AssistInput{Instruction: "do it", Current: cfg, Products: testProducts()})
	if err != nil {
		t.Fatalf("Assist error: %v", err)
	}
	return res
}

// QA-1: in a mixed batch where the add is skipped (page full) but the theme edit applies, the
// summary must describe ONLY the theme change — never claim a section was added.
func TestAssist_SummaryNeverClaimsSkippedOp(t *testing.T) {
	res := runAssistOn(t, fullConfig(), `{"ops":[{"op":"add_section","type":"faq"},{"op":"edit_theme","settings":{"heading_scale":120}}]}`)
	cfg := mustApply(t, res)
	if len(cfg.Sections) != maxSections {
		t.Fatalf("add should have been skipped at the cap, got %d sections", len(cfg.Sections))
	}
	for _, bullet := range res.Summary {
		if strings.Contains(strings.ToLower(bullet), "add") || strings.Contains(strings.ToLower(bullet), "faq") {
			t.Errorf("summary over-claims a skipped op: %q", bullet)
		}
	}
	if res.Changed == nil || !res.Changed.Theme {
		t.Error("theme change should be reflected in changed.theme")
	}
	// The theme change that DID happen must be present (honest positive).
	joined := strings.ToLower(strings.Join(res.Summary, " | "))
	if !strings.Contains(joined, "colour") && !strings.Contains(joined, "font") && !strings.Contains(joined, "style") {
		t.Errorf("applied theme change missing from summary: %v", res.Summary)
	}
}

// QA-2: a lone add past the cap returns specific guidance, not the generic refusal.
func TestAssist_AtCapAddGivesSpecificGuidance(t *testing.T) {
	res := runAssistOn(t, fullConfig(), `{"ops":[{"op":"add_section","type":"faq"}]}`)
	if res.Status != StatusRefused {
		t.Fatalf("status = %q, want refused", res.Status)
	}
	if res.Message != pageFullMessage() {
		t.Fatalf("message = %q, want the page-full guidance", res.Message)
	}
	if !strings.Contains(res.Message, "12") || !strings.Contains(strings.ToLower(res.Message), "remove") {
		t.Errorf("page-full message should name the cap + ask what to remove: %q", res.Message)
	}
}

// LOW-2: a bogus legacy Font + unknown Preset in an edit_theme are dropped by normalize.
func TestAssist_CageBogusFontAndPreset(t *testing.T) {
	res := runAssistOn(t, baseConfig(), `{"ops":[{"op":"edit_theme","settings":{"font":"Evil</style><script>","preset":"totally-made-up"}}]}`)
	cfg := mustApply(t, res)
	if cfg.Theme.Font != "" {
		t.Errorf("bogus legacy font survived: %q", cfg.Theme.Font)
	}
	if cfg.Theme.Preset != "" {
		t.Errorf("unknown preset survived: %q", cfg.Theme.Preset)
	}
}

// LOW-3: an absurd op count is truncated (robustness).
func TestParseAssistOutput_CapsOpCount(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"ops":[`)
	for i := 0; i < 120; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"op":"edit_section","index":0,"settings":{"heading":"x"}}`)
	}
	sb.WriteString("]}")
	out, err := parseAssistOutput(sb.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Ops) != maxAssistOps {
		t.Errorf("op count = %d, want truncated to %d", len(out.Ops), maxAssistOps)
	}
}
