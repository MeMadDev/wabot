package marketing

import "testing"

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
}
