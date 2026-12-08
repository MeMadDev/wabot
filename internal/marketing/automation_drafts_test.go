package marketing

import (
	"errors"
	"strings"
	"testing"
)

// TestLifecycleLibraryValidates is the contract for the curated library: every draft,
// for every lifecycle event, must convert to a Meta-legal UTILITY template that passes
// ValidateTemplate — so an owner can one-tap submit any of them.
func TestLifecycleLibraryValidates(t *testing.T) {
	lib := LifecycleDrafts()
	for _, ev := range AutomationEvents {
		drafts := lib[ev]
		if len(drafts) < 2 {
			t.Errorf("event %q has %d drafts, want at least 2", ev, len(drafts))
		}
		for _, d := range drafts {
			tpl, bindings, err := DraftToTemplate(d, "Meera's Store")
			if err != nil {
				t.Errorf("%s/%s: DraftToTemplate error: %v", ev, d.Name, err)
				continue
			}
			if err := ValidateTemplate(tpl); err != nil {
				t.Errorf("%s/%s: ValidateTemplate error: %v (body %q)", ev, d.Name, err, tpl.Body)
			}
			if tpl.Category != CategoryUtility {
				t.Errorf("%s/%s: category = %q, want utility", ev, d.Name, tpl.Category)
			}
			if tpl.Source != "curated" {
				t.Errorf("%s/%s: source = %q, want curated", ev, d.Name, tpl.Source)
			}
			// A sample per distinct variable, one binding per variable, in the same order.
			if got, want := len(tpl.VariableSamples), TemplateVariableCount(tpl.Body); got != want {
				t.Errorf("%s/%s: %d samples for %d variables", ev, d.Name, got, want)
			}
			if len(bindings) != len(tpl.VariableSamples) {
				t.Errorf("%s/%s: %d bindings, %d samples", ev, d.Name, len(bindings), len(tpl.VariableSamples))
			}
		}
	}
}

// TestConvertBodyOrdering proves named tokens map to {{n}} in first-appearance order,
// with one sample + one correctly-kinded binding per distinct token and store_name
// bound to the literal store name.
func TestConvertBodyOrdering(t *testing.T) {
	body := "Hi {customer_name}, order {order_number} from {store_name} totals {amount}. Thanks {customer_name}!"
	tpl, bindings, err := ConvertBody("order_confirmed_mix", body, "Glow Salon")
	if err != nil {
		t.Fatalf("ConvertBody error: %v", err)
	}

	wantBody := "Hi {{1}}, order {{2}} from {{3}} totals {{4}}. Thanks {{1}}!"
	if tpl.Body != wantBody {
		t.Errorf("body = %q, want %q", tpl.Body, wantBody)
	}
	// 4 distinct tokens → 4 samples + 4 bindings (the repeated customer_name reuses {{1}}).
	if len(tpl.VariableSamples) != 4 || len(bindings) != 4 {
		t.Fatalf("got %d samples / %d bindings, want 4 / 4", len(tpl.VariableSamples), len(bindings))
	}
	wantKinds := []string{BindCustomerName, BindOrderNumber, BindLiteral, BindAmount}
	for i, want := range wantKinds {
		if bindings[i].Kind != want {
			t.Errorf("binding[%d].Kind = %q, want %q", i, bindings[i].Kind, want)
		}
	}
	// store_name (position 3) binds to and samples the literal store name.
	if bindings[2].Value != "Glow Salon" {
		t.Errorf("store_name binding value = %q, want %q", bindings[2].Value, "Glow Salon")
	}
	if tpl.VariableSamples[2] != "Glow Salon" {
		t.Errorf("store_name sample = %q, want %q", tpl.VariableSamples[2], "Glow Salon")
	}
	if err := ValidateTemplate(tpl); err != nil {
		t.Errorf("edited body should validate: %v", err)
	}
}

func TestConvertBodyRejectsUnknownToken(t *testing.T) {
	if _, _, err := ConvertBody("x", "Hi {customer_name}, track at {tracking_link} now", "S"); err == nil {
		t.Error("expected an error for a non-order-bindable token {tracking_link}")
	}
	if _, _, err := ConvertBody("x", "Hello {nonsense} world", "S"); err == nil {
		t.Error("expected an error for an unknown token")
	}
}

// TestConvertBodyRejectsMalformedToken guards D1: a hand-typed token that doesn't match
// the exact {lower_snake} shape (uppercase, spaced, or unclosed) must be rejected, never
// shipped to Meta as literal {...} text a customer would see.
func TestConvertBodyRejectsMalformedToken(t *testing.T) {
	bad := []string{
		"Hi {Customer_Name}, your order is ready.",   // uppercase
		"Hi { customer_name }, your order is ready.", // surrounding spaces
		"Hi {customer_name, your order is ready.",    // unclosed
		"Hi {order number}, your order is ready.",    // internal space
		"Hi there, order status } weird.",            // lone closing brace
	}
	for _, b := range bad {
		if _, _, err := ConvertBody("x", b, "S"); err == nil {
			t.Errorf("expected a rejection for malformed body %q", b)
		}
	}
}

// TestConvertBodyBlankStoreName falls back to a non-empty sample so ValidateTemplate
// (which rejects empty samples) still passes and the literal is never empty.
// An owner-named lifecycle draft can't take a SmartSeller-reserved ss_ name.
func TestConvertBodyRejectsReservedName(t *testing.T) {
	if _, _, err := ConvertBody("ss_pet_receipt_en", "Hi {customer_name}, order {order_number} is ready.", "S"); !errors.Is(err, ErrReservedName) {
		t.Fatalf("reserved name = %v, want ErrReservedName", err)
	}
}

func TestConvertBodyBlankStoreName(t *testing.T) {
	tpl, bindings, err := ConvertBody("x", "Hi {customer_name}, thanks from {store_name} for order {order_number}.", "")
	if err != nil {
		t.Fatalf("ConvertBody error: %v", err)
	}
	if bindings[1].Value == "" || tpl.VariableSamples[1] == "" {
		t.Error("blank store name must fall back to a non-empty literal + sample")
	}
	if err := ValidateTemplate(tpl); err != nil {
		t.Errorf("ValidateTemplate error: %v", err)
	}
}

func TestConvertBodyNoTokens(t *testing.T) {
	tpl, bindings, err := ConvertBody("x", "Your order has been updated.", "S")
	if err != nil {
		t.Fatalf("ConvertBody error: %v", err)
	}
	if len(bindings) != 0 || len(tpl.VariableSamples) != 0 {
		t.Errorf("a token-free body must have no bindings/samples, got %d/%d", len(bindings), len(tpl.VariableSamples))
	}
}

func TestDefaultDraftTemplateName(t *testing.T) {
	name := DefaultDraftTemplateName(EventOrderConfirmed, "Thank you + confirmed", "ab12")
	if name != "order_confirmed_thank_you_confirmed_ab12" {
		t.Errorf("name = %q", name)
	}
	if !isSnakeLower(name) {
		t.Errorf("name %q is not ^[a-z0-9_]+$", name)
	}

	// Long labels are capped to 60 chars while keeping the suffix.
	long := DefaultDraftTemplateName(EventOrderOutForDelivery, strings.Repeat("very long label ", 8), "cd34")
	if len(long) > 60 {
		t.Errorf("name %q length %d exceeds 60", long, len(long))
	}
	if !strings.HasSuffix(long, "_cd34") {
		t.Errorf("capped name %q lost its uniqueness suffix", long)
	}
	if !isSnakeLower(long) {
		t.Errorf("capped name %q is not ^[a-z0-9_]+$", long)
	}
}

func isSnakeLower(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

func TestFindLifecycleDraft(t *testing.T) {
	if _, ok := FindLifecycleDraft(EventOrderConfirmed, "order_confirmed_thanks"); !ok {
		t.Error("expected to find a known confirmed draft by name")
	}
	if _, ok := FindLifecycleDraft(EventOrderConfirmed, "nope"); ok {
		t.Error("expected miss for an unknown draft name")
	}
}
