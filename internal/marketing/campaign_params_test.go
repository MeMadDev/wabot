package marketing

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// greetTpl has a variable in every slot, and samples that must never be sent.
func greetTpl() Template {
	return Template{
		HeaderFormat: HeaderText, Header: "नमस्ते {{1}}", HeaderSample: "Priya",
		Body: "Hi {{1}}, your code is {{2}}", VariableSamples: []string{"Priya", "X1"},
		Buttons: []TemplateButton{
			{Type: ButtonURL, Text: "Track", URL: "https://t.example/{{1}}", URLExample: "https://t.example/SAMPLE"},
			{Type: ButtonPhone, Text: "Call", PhoneNumber: "+919800000000"},
		},
	}
}

func fullBindings() CampaignBindings {
	return CampaignBindings{
		Header: []VariableBinding{{Kind: BindName, Fallback: "दोस्त"}},
		Body:   []VariableBinding{{Kind: BindName, Fallback: "friend"}, {Kind: BindAttribute, Value: "code"}},
		URL:    []VariableBinding{{Kind: BindAttribute, Value: "code"}},
	}
}

func TestNeedsOf(t *testing.T) {
	if got := NeedsOf(greetTpl()); got != (TemplateNeeds{Header: 1, Body: 2, URL: 1}) {
		t.Fatalf("NeedsOf = %+v", got)
	}
	img := Template{HeaderFormat: HeaderImage, Header: "{{1}}", Body: "x",
		Buttons: []TemplateButton{{Type: ButtonURL, URL: "https://static"}}}
	if got := NeedsOf(img); got != (TemplateNeeds{}) {
		t.Fatalf("media header / static link counted: %+v", got)
	}
}

func TestCampaignFillPerRecipient(t *testing.T) {
	b := fullBindings()
	cases := []struct {
		c    Contact
		want TemplateParams
	}{
		{Contact{Name: "Asha", Attributes: map[string]string{"code": "A1"}},
			TemplateParams{Header: []string{"Asha"}, Body: []string{"Asha", "A1"}, URL: []string{"A1"}}},
		{Contact{Name: "  ", Attributes: map[string]string{"code": "B2"}},
			TemplateParams{Header: []string{"दोस्त"}, Body: []string{"friend", "B2"}, URL: []string{"B2"}}},
	}
	for _, c := range cases {
		got, err := resolve(greetTpl(), b, c.c)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %+v, want %+v", c.c.Name, got, c.want)
		}
		for _, v := range append(append(got.Header, got.Body...), got.URL...) {
			if v == "Priya" || strings.Contains(v, "SAMPLE") {
				t.Fatalf("a sample value was sent: %+v", got)
			}
		}
	}
}

func resolve(t Template, b CampaignBindings, c Contact) (TemplateParams, error) {
	return NewCampaignFill(t, b).Resolve(c)
}

func TestCampaignFillRefusesRecipient(t *testing.T) {
	noFallback := CampaignBindings{
		Header: []VariableBinding{{Kind: BindName}},
		Body:   []VariableBinding{{Kind: BindLiteral, Value: "x"}, {Kind: BindLiteral, Value: "y"}},
		URL:    []VariableBinding{{Kind: BindLiteral, Value: "z"}},
	}
	if _, err := resolve(greetTpl(), noFallback, Contact{Phone: "91"}); err == nil || err.Error() != "the heading at the top: this contact has no name" {
		t.Fatalf("nameless contact without fallback: err = %v", err)
	}
	if _, err := resolve(greetTpl(), fullBindings(), Contact{Name: "A"}); err == nil || err.Error() != `blank 2 in the message: this contact has no "code" value` {
		t.Fatalf("missing attribute: err = %v", err)
	}
	if _, err := resolve(greetTpl(), noFallback, Contact{Name: "A\u200bB"}); err == nil ||
		err.Error() != "the heading at the top can't contain line breaks, tabs or hidden characters" {
		t.Fatalf("a name with a zero-width space and no fallback: err = %v", err)
	}
	long := fullBindings()
	if _, err := resolve(greetTpl(), long, Contact{Name: strings.Repeat("n", 60), Attributes: map[string]string{"code": "1"}}); err == nil {
		t.Fatal("a header over 60 characters must refuse the recipient")
	}
	// The backstop: an old campaign (body bindings only) never resolves.
	old := CampaignBindings{Body: fullBindings().Body}
	if _, err := resolve(greetTpl(), old, Contact{Name: "A", Attributes: map[string]string{"code": "1"}}); err == nil {
		t.Fatal("bindings without header and link resolved")
	}
}

// A contact value that is present but unusable takes the owner's fallback; the
// recipient is refused only when there is no usable fallback.
func TestCampaignFillUnusableValueTakesFallback(t *testing.T) {
	c := Contact{Name: "A\u200bB", Attributes: map[string]string{"code": "C1"}}
	got, err := resolve(greetTpl(), fullBindings(), c)
	if err != nil {
		t.Fatal(err)
	}
	if want := (TemplateParams{Header: []string{"दोस्त"}, Body: []string{"friend", "C1"}, URL: []string{"C1"}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	spaced := Contact{Name: "Asha", Attributes: map[string]string{"code": "a {{1}} b"}}
	if _, err := resolve(greetTpl(), fullBindings(), spaced); err == nil ||
		err.Error() != "blank 2 in the message can't contain {{…}}" {
		t.Fatalf("unusable value, no fallback: err = %v", err)
	}
	withFallback := fullBindings()
	withFallback.Body[1].Fallback = "none"
	withFallback.URL[0].Fallback = "none"
	got, err = resolve(greetTpl(), withFallback, spaced)
	if err != nil {
		t.Fatal(err)
	}
	if got.Body[1] != "none" || got.URL[0] != "none" {
		t.Fatalf("{{…}} in a value: got %+v, want the fallback", got)
	}
}

// A contact's own value has its whitespace collapsed before the checks, on
// every slot; a fixed value is not touched (create already checked it).
func TestCampaignFillCollapsesContactWhitespace(t *testing.T) {
	b := CampaignBindings{
		Header: []VariableBinding{{Kind: BindName, Fallback: "दोस्त"}},
		Body:   []VariableBinding{{Kind: BindName, Fallback: "friend"}, {Kind: BindAttribute, Value: "code"}},
		URL:    []VariableBinding{{Kind: BindName}},
	}
	c := Contact{Name: " Amit\tKumar\n", Attributes: map[string]string{"code": "A1     \r\n  B2"}}
	got, err := resolve(greetTpl(), b, c)
	if err != nil {
		t.Fatal(err)
	}
	want := TemplateParams{Header: []string{"Amit Kumar"}, Body: []string{"Amit Kumar", "A1 B2"}, URL: []string{"Amit%20Kumar"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	literal := CampaignBindings{Header: b.Header, Body: []VariableBinding{{Kind: BindLiteral, Value: "a     b"}, b.Body[1]}, URL: b.URL}
	if err := CheckCampaignBindings(greetTpl(), literal); err == nil {
		t.Fatal("a fixed value with five spaces in a row was accepted")
	}
	literal.Body[0].Value = "a  b"
	if got, err := resolve(greetTpl(), literal, c); err != nil || got.Body[0] != "a  b" {
		t.Fatalf("fixed value = %q, %v; want it as typed", got.Body, err)
	}
}

// The link value is percent-encoded once, so the template's button parameter and
// the free-form mirror's link are the same URL.
func TestCampaignFillEncodesLinkValue(t *testing.T) {
	b := fullBindings()
	b.URL = []VariableBinding{{Kind: BindName}}
	for name, want := range map[string]string{
		"Asha Rao": "Asha%20Rao",
		"दोस्त":    "%E0%A4%A6%E0%A5%8B%E0%A4%B8%E0%A5%8D%E0%A4%A4",
		"a/b?c#d":  "a%2Fb%3Fc%23d",
	} {
		p, err := resolve(greetTpl(), b, Contact{Name: name, Attributes: map[string]string{"code": "1"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.URL) != 1 || p.URL[0] != want {
			t.Errorf("%q: URL = %q, want %q", name, p.URL, want)
		}
		if p.Header[0] != name || p.Body[0] != name {
			t.Errorf("%q: header/body were encoded: %+v", name, p)
		}
		mirror, ok := FreeformMirrorParams(greetTpl(), p)
		if !ok || !strings.Contains(mirror.Body, "Track: https://t.example/"+want) {
			t.Errorf("%q: mirror = %q", name, mirror.Body)
		}
	}
}

func TestCheckCampaignBindings(t *testing.T) {
	tpl := greetTpl()
	err := CheckCampaignBindings(tpl, CampaignBindings{Body: fullBindings().Body})
	var be *BindingsError
	if !errors.As(err, &be) {
		t.Fatalf("err = %v, want a BindingsError", err)
	}
	if want := "Choose a value for the heading at the top and the link in the button."; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
	if be.SendMessage() != "This campaign has no value for the heading at the top and the link in the button, so it can't be sent. Create it again from this template and choose what fills each blank." {
		t.Errorf("send message = %q", be.SendMessage())
	}
	if err := CheckCampaignBindings(tpl, CampaignBindings{}); err == nil ||
		err.Error() != "Choose a value for the heading at the top, blank 1 in the message, blank 2 in the message and the link in the button." {
		t.Errorf("nothing bound: %v", err)
	}
	if err := CheckCampaignBindings(tpl, fullBindings()); err != nil {
		t.Fatalf("full bindings refused: %v", err)
	}
	one := Template{HeaderFormat: HeaderText, Header: "नमस्ते {{1}}", Body: "Hi {{1}}"}
	if err := CheckCampaignBindings(one, CampaignBindings{}); err == nil ||
		err.Error() != "Choose a value for the heading at the top and the blank in the message." {
		t.Errorf("one body variable: %v", err)
	}
	err = CheckCampaignBindings(one, CampaignBindings{Body: []VariableBinding{{Kind: BindName}}})
	if !errors.As(err, &be) || be.SendMessage() != "This campaign has no value for the heading at the top, so it can't be sent. Create it again from this template and choose what fills each blank." {
		t.Errorf("old draft without a header binding: %v", err)
	}
	bad := []CampaignBindings{
		{Header: []VariableBinding{{Kind: BindLiteral, Value: " "}}, Body: fullBindings().Body, URL: fullBindings().URL},
		{Header: []VariableBinding{{Kind: "nope"}}, Body: fullBindings().Body, URL: fullBindings().URL},
		{Header: fullBindings().Header, Body: fullBindings().Body, URL: []VariableBinding{{Kind: BindAttribute}}},
		{Header: []VariableBinding{{Kind: BindName, Fallback: "a\nb"}}, Body: fullBindings().Body, URL: fullBindings().URL},
		{Header: fullBindings().Header, Body: append(fullBindings().Body, VariableBinding{Kind: BindName}), URL: fullBindings().URL},
	}
	for i, b := range bad {
		if err := CheckCampaignBindings(tpl, b); err == nil {
			t.Errorf("bad bindings %d accepted", i)
		}
	}
	second := tpl
	second.Buttons = []TemplateButton{tpl.Buttons[1], tpl.Buttons[0]}
	if err := CheckCampaignBindings(second, fullBindings()); err != nil {
		t.Errorf("dynamic link at index 1 refused: %v", err)
	}
	two := tpl
	two.Buttons = []TemplateButton{tpl.Buttons[0], tpl.Buttons[0]}
	if err := CheckCampaignBindings(two, fullBindings()); !errors.Is(err, ErrTwoLinkVariables) {
		t.Errorf("two dynamic links: err = %v", err)
	}
}

func TestCampaignJSONSplitsSlots(t *testing.T) {
	c := Campaign{ID: "c1", Variables: fullBindings().Packed()}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, want := range []string{
		`"variables":[{"kind":"name","fallback":"friend"},{"kind":"attribute","value":"code"}]`,
		`"header_variables":[{"kind":"name","fallback":"दोस्त"}]`,
		`"url_variables":[{"kind":"attribute","value":"code"}]`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON %s\nmissing %s", s, want)
		}
	}
	if strings.Contains(s, `"slot"`) {
		t.Errorf("slot leaked to the wire: %s", s)
	}
	var back Campaign
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Variables, c.Variables) {
		t.Errorf("round trip = %+v, want %+v", back.Variables, c.Variables)
	}
	// A body-only campaign encodes exactly as before slots existed.
	plain, _ := json.Marshal(Campaign{Variables: []VariableBinding{{Kind: BindName}}})
	if strings.Contains(string(plain), "header_variables") || strings.Contains(string(plain), "url_variables") {
		t.Errorf("body-only campaign gained keys: %s", plain)
	}
}
