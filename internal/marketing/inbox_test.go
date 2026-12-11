package marketing

import (
	"errors"
	"strings"
	"testing"
)

func inboxTpl() Template {
	return Template{ID: "t1", Name: "pet_order_ready", Category: CategoryUtility, Language: "en",
		Body: "Hi {{1}}, your order is ready at {{2}}.", VariableSamples: []string{"Asha", "Happy Paws"},
		MetaStatus: TemplateApproved}
}

func TestInboxTemplateShape(t *testing.T) {
	mk := func(f func(*Template)) Template { tpl := inboxTpl(); f(&tpl); return tpl }
	if !InboxSendable(inboxTpl()) {
		t.Fatal("plain approved template refused")
	}
	for name, tpl := range map[string]Template{
		"pack source":      mk(func(t *Template) { t.Source = SourcePetPack }),
		"platform name":    mk(func(t *Template) { t.Name = "ss_pet_receipt" }),
		"platform meta":    mk(func(t *Template) { t.MetaTemplateName = "ss_pet_receipt" }),
		"authentication":   mk(func(t *Template) { t.Category = CategoryAuthentication }),
		"media header":     mk(func(t *Template) { t.HeaderFormat, t.HeaderMediaURL = HeaderImage, "https://x/a.jpg" }),
		"quick reply":      mk(func(t *Template) { t.Buttons = []TemplateButton{{Type: ButtonQuickReply, Text: "Yes"}} }),
		"meta quick reply": mk(func(t *Template) { t.Buttons = []TemplateButton{{Type: "QUICK_REPLY", Text: "Yes"}} }),
		"url then quick reply": mk(func(t *Template) {
			t.Buttons = []TemplateButton{{Type: ButtonURL, Text: "Open", URL: "https://x/a"}, {Type: ButtonQuickReply, Text: "Yes"}}
		}),
		"unknown button": mk(func(t *Template) { t.Buttons = []TemplateButton{{Type: "flow", Text: "Book"}} }),
		"dynamic url": mk(func(t *Template) {
			t.Buttons = []TemplateButton{{Type: ButtonURL, Text: "Open", URL: "https://x/{{1}}", URLExample: "a"}}
		}),
		"rejected": mk(func(t *Template) { t.MetaStatus = TemplateRejected }),
		"pending":  mk(func(t *Template) { t.MetaStatus = TemplatePending }),
	} {
		if InboxSendable(tpl) {
			t.Errorf("%s: sendable, want refused", name)
		}
	}
	staticURL := mk(func(t *Template) { t.Buttons = []TemplateButton{{Type: ButtonURL, Text: "Open", URL: "https://x/a"}} })
	if !InboxSendable(staticURL) {
		t.Error("a static URL button must stay sendable")
	}
	call := mk(func(t *Template) {
		t.Buttons = []TemplateButton{{Type: ButtonPhone, Text: "Call", PhoneNumber: "+919800000000"}}
	})
	if !InboxSendable(call) {
		t.Error("a call button must stay sendable")
	}
}

func TestCheckTemplateParams(t *testing.T) {
	tpl := inboxTpl()
	if got, err := CheckTemplateParams(tpl, []string{" a ", "b"}); err != nil || got[0] != "a" {
		t.Fatalf("valid = %v %v", got, err)
	}
	for _, ok := range [][]string{{"a    b", "c"}, {"a  b", "c"}, {"Bruno's {food}", "Happy Paws"}} {
		if _, err := CheckTemplateParams(tpl, ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for name, params := range map[string][]string{
		"too few":          {"a"},
		"too many":         {"a", "b", "c"},
		"blank":            {"a", "  "},
		"newline":          {"a\nb", "c"},
		"tab":              {"a", "b\tc"},
		"5 spaces":         {"a     b", "c"},
		"5 nbsp":           {"a     b", "c"},
		"mixed 5 spaces":   {"a     b", "c"},
		"line separator":   {"a b", "c"},
		"para separator":   {"a b", "c"},
		"next line":        {"a\u0085b", "c"},
		"zero width space": {"a​b", "c"},
		"rtl mark":         {"a‏b", "c"},
		"bidi override":    {"a‮b", "c"},
		"bidi isolate":     {"a⁦b", "c"},
		"nul":              {"a\x00b", "c"},
		"del":              {"a\x7fb", "c"},
		"bom":              {"a\ufeffb", "c"},
		"word joiner":      {"a\u2060b", "c"},
		"arabic mark":      {"a\u061cb", "c"},
		"soft hyphen":      {"a\u00adb", "c"},
		"mongolian vs":     {"a\u180eb", "c"},
		"variable":         {"{{2}}", "c"},
		"spaced variable":  {"x {{ 1 }} y", "c"},
		"too long":         {strings.Repeat("x", MaxBodyText), "c"},
	} {
		if _, err := CheckTemplateParams(tpl, params); !errors.Is(err, ErrTemplateParams) {
			t.Errorf("%s: err = %v, want ErrTemplateParams", name, err)
		}
	}
	// The limit is on the substituted body, not body + values.
	room := MaxBodyText - len("Hi , your order is ready at .") - 1
	if _, err := CheckTemplateParams(tpl, []string{strings.Repeat("x", room), "y"}); err != nil {
		t.Errorf("a body exactly at the limit refused: %v", err)
	}
	if _, err := CheckTemplateParams(tpl, []string{strings.Repeat("x", room+1), "y"}); err == nil {
		t.Error("a body one over the limit accepted")
	}
}
