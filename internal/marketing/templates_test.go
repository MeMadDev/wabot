package marketing

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeTemplateName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Diwali Offer 2026!", "diwali_offer_2026"},
		{"  Hello   World  ", "hello_world"},
		{"already_good", "already_good"},
		{"--Mixed__Case--", "mixed_case"},
		{"₹ Special!!! Deal", "special_deal"},
	}
	for _, c := range cases {
		if got := NormalizeTemplateName(c.in); got != c.want {
			t.Errorf("NormalizeTemplateName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTemplateVariableCount(t *testing.T) {
	cases := []struct {
		body string
		want int
	}{
		{"No variables here", 0},
		{"Hi {{1}}, your order {{2}} is ready", 2},
		{"Repeated {{1}} and {{1}} again", 1},
		{"Spaced {{ 1 }} works", 1},
	}
	for _, c := range cases {
		if got := TemplateVariableCount(c.body); got != c.want {
			t.Errorf("TemplateVariableCount(%q) = %d, want %d", c.body, got, c.want)
		}
	}
}

func TestValidateTemplate(t *testing.T) {
	base := Template{Name: "promo", Category: CategoryMarketing, Language: "en"}

	t.Run("ok with matching samples", func(t *testing.T) {
		tpl := base
		tpl.Body = "Hi {{1}}, get {{2}} off today!"
		tpl.VariableSamples = []string{"Priya", "20%"}
		if err := ValidateTemplate(tpl); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("missing body", func(t *testing.T) {
		if err := ValidateTemplate(base); err == nil {
			t.Error("expected error for empty body")
		}
	})

	t.Run("non-sequential variables", func(t *testing.T) {
		tpl := base
		tpl.Body = "Hi {{1}}, code {{3}}"
		tpl.VariableSamples = []string{"a", "b"}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error for gap in variable numbering")
		}
	})

	t.Run("sample count mismatch", func(t *testing.T) {
		tpl := base
		tpl.Body = "Hi {{1}} and {{2}}"
		tpl.VariableSamples = []string{"only-one"}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error when samples != variable count")
		}
	})

	t.Run("invalid category", func(t *testing.T) {
		tpl := base
		tpl.Category = "spam"
		tpl.Body = "hello"
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error for invalid category")
		}
	})

	t.Run("cannot start with a variable", func(t *testing.T) {
		tpl := base
		tpl.Body = "{{1}} welcome!"
		tpl.VariableSamples = []string{"Priya"}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: body starts with a variable")
		}
	})

	t.Run("cannot end with a variable", func(t *testing.T) {
		tpl := base
		tpl.Body = "Your code is {{1}}"
		tpl.VariableSamples = []string{"1234"}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: body ends with a variable")
		}
	})

	t.Run("adjacent variables rejected", func(t *testing.T) {
		tpl := base
		tpl.Body = "Hi {{1}} {{2}} there"
		tpl.VariableSamples = []string{"a", "b"}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: two adjacent variables")
		}
	})
}

func TestValidateTemplate_Header(t *testing.T) {
	ok := Template{Name: "p", Category: CategoryMarketing, Language: "en", Body: "Hello there"}

	t.Run("text header too long", func(t *testing.T) {
		tpl := ok
		tpl.HeaderFormat = HeaderText
		tpl.Header = strings.Repeat("a", 61)
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: header over 60 chars")
		}
	})
	t.Run("media header needs a sample", func(t *testing.T) {
		tpl := ok
		tpl.HeaderFormat = HeaderImage
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: media header without a media URL")
		}
		tpl.HeaderMediaURL = "https://x/y.jpg"
		if err := ValidateTemplate(tpl); err != nil {
			t.Errorf("media header with a URL should pass: %v", err)
		}
	})
}

func TestValidateButtons(t *testing.T) {
	ok := Template{Name: "p", Category: CategoryMarketing, Language: "en", Body: "Hello there"}

	t.Run("too many URL buttons", func(t *testing.T) {
		tpl := ok
		tpl.Buttons = []TemplateButton{
			{Type: ButtonURL, Text: "A", URL: "https://a.com"},
			{Type: ButtonURL, Text: "B", URL: "https://b.com"},
			{Type: ButtonURL, Text: "C", URL: "https://c.com"},
		}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: more than 2 URL buttons")
		}
	})
	t.Run("phone needs a number", func(t *testing.T) {
		tpl := ok
		tpl.Buttons = []TemplateButton{{Type: ButtonPhone, Text: "Call"}}
		if err := ValidateTemplate(tpl); err == nil {
			t.Error("expected error: phone button without a number")
		}
	})
	t.Run("valid mix passes", func(t *testing.T) {
		tpl := ok
		tpl.Buttons = []TemplateButton{
			{Type: ButtonURL, Text: "Shop", URL: "https://shop.com"},
			{Type: ButtonPhone, Text: "Call", PhoneNumber: "+919876543210"},
			{Type: ButtonQuickReply, Text: "Stop"},
		}
		if err := ValidateTemplate(tpl); err != nil {
			t.Errorf("valid button mix should pass: %v", err)
		}
	})
}

func TestValidateOwnerTemplateReservesPlatformPrefix(t *testing.T) {
	ok := Template{Name: "Diwali offer", Category: CategoryMarketing, Language: "en", Body: "Hi {{1}}, our sale is on.", VariableSamples: []string{"Asha"}}
	if err := ValidateOwnerTemplate(ok); err != nil {
		t.Fatalf("owner template rejected: %v", err)
	}
	for _, name := range []string{"ss_pet_receipt", "SS Pet Receipt", " ss_anything"} {
		bad := ok
		bad.Name = name
		if err := ValidateOwnerTemplate(bad); !errors.Is(err, ErrReservedName) {
			t.Errorf("%q: err = %v, want ErrReservedName", name, err)
		}
	}
	if IsPlatformName("boss_sale") || !IsPlatformName("ss_x") {
		t.Fatal("IsPlatformName prefix match")
	}
}

// Meta echoes a quick-reply button's text as its payload when none is set, so an
// owner template can't use text in a reserved payload namespace (pet:…).
func TestOwnerTemplateReservedQuickReplyText(t *testing.T) {
	base := Template{Name: "visit_us", Category: CategoryUtility, Language: "en", Body: "See you soon!"}
	for text, reserved := range map[string]bool{"pet:remind:yes": true, " PET:remind:stop": true, "Pet food": false} {
		tpl := base
		tpl.Buttons = []TemplateButton{{Type: ButtonQuickReply, Text: text}}
		err := ValidateOwnerTemplate(tpl)
		if reserved != errors.Is(err, ErrReservedButton) {
			t.Errorf("%q: err = %v", text, err)
		}
	}
}
