package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
)

// optOutStore is a campaign store whose only behaviour is the mode opt-out read.
type optOutStore struct {
	marketing.CampaignStore
	out map[string]bool
}

func (o optOutStore) OptedOutOfMode(_ context.Context, _, _, phone string) (bool, error) {
	return o.out[phone], nil
}

var _ modeOptOutReader = optOutStore{}

func examplesFor(cs marketing.CampaignStore, camp marketing.Campaign, tpl marketing.Template, audience []marketing.Contact) []sendExample {
	fill := marketing.NewCampaignFill(tpl, marketing.SplitBindings(camp.Variables))
	return campaignSendExamples(context.Background(), cs, "ws", camp, tpl, fill, audience)
}

func exampleKinds(ex []sendExample) []string {
	var got []string
	for _, e := range ex {
		got = append(got, e.Kind+":"+e.Phone+":"+e.Body+e.SkipReason)
	}
	return got
}

func nameCampaign() marketing.Campaign {
	return marketing.Campaign{Variables: marketing.CampaignBindings{
		Body: []marketing.VariableBinding{{Kind: marketing.BindName, Fallback: "friend"}}}.Packed()}
}

// Examples follow send order and skip whoever the send would skip.
func TestCampaignSendExamplesSendOrder(t *testing.T) {
	tpl := marketing.Template{ID: "t1", Body: "Hi {{1}}"}
	audience := []marketing.Contact{{Phone: "1", Name: "Ravi"}, {Phone: "2", Name: "Asha\tRao"}, {Phone: "3"}, {Phone: "4"}}
	kinds := func(out map[string]bool) []string {
		return exampleKinds(examplesFor(optOutStore{out: out}, nameCampaign(), tpl, audience))
	}
	if got, want := kinds(map[string]bool{"1": true}), []string{"first:2:Hi Asha Rao", "no_name:3:Hi friend"}; !reflect.DeepEqual(got, want) {
		t.Errorf("examples = %v, want %v", got, want)
	}
	if got, want := kinds(map[string]bool{"1": true, "2": true, "3": true}), []string{"first:4:Hi friend"}; !reflect.DeepEqual(got, want) {
		t.Errorf("nameless first = %v, want %v", got, want)
	}
	if ex := examplesFor(optOutStore{}, nameCampaign(), tpl, audience[1:2]); ex[0].ContactName != "Asha Rao" {
		t.Errorf("contact_name = %q, want the collapsed name", ex[0].ContactName)
	}
	literal := marketing.Campaign{Variables: marketing.CampaignBindings{
		Body: []marketing.VariableBinding{{Kind: marketing.BindLiteral, Value: "all"}}}.Packed()}
	ex := examplesFor(optOutStore{}, literal, tpl, audience)
	if len(ex) != 1 || ex[0].Body != "Hi all" || ex[0].Header != nil || ex[0].Link != nil {
		t.Errorf("no name binding: examples = %+v, want only the first", ex)
	}
}

// When the first recipients would be refused, the examples still show the
// first real message, plus one refused recipient.
func TestCampaignSendExamplesSkippedFirst(t *testing.T) {
	linked := marketing.Template{ID: "t2", Body: "Hi", Buttons: []marketing.TemplateButton{
		{Type: marketing.ButtonURL, Text: "Track", URL: "https://shop.com/t/{{1}}", URLExample: "https://shop.com/t/x"}}}
	camp := marketing.Campaign{Variables: marketing.CampaignBindings{
		URL: []marketing.VariableBinding{{Kind: marketing.BindAttribute, Value: "ref"}}}.Packed()}
	audience := []marketing.Contact{
		{Phone: "1", Name: "A", Attributes: map[string]string{"ref": "@evil.com"}},
		{Phone: "2", Name: "B", Attributes: map[string]string{"ref": ".."}},
		{Phone: "3", Name: "C", Attributes: map[string]string{"ref": "ok"}},
	}
	const unsafe = `the link in the button can't be "." or ".." or contain @ or :`
	want := []string{"first:3:Hi", "skipped:1:" + unsafe}
	if got := exampleKinds(examplesFor(optOutStore{}, camp, linked, audience)); !reflect.DeepEqual(got, want) {
		t.Fatalf("examples = %v, want %v", got, want)
	}
	if got, want := exampleKinds(examplesFor(optOutStore{}, camp, linked, audience[:2])), []string{"skipped:1:" + unsafe}; !reflect.DeepEqual(got, want) {
		t.Fatalf("nobody sendable: examples = %v, want %v", got, want)
	}
	if ex := examplesFor(optOutStore{out: map[string]bool{"1": true}}, camp, linked, audience); ex[1].Phone != "2" {
		t.Fatalf("an opted-out recipient was the skipped example: %+v", ex)
	}
}

func detailJSON(t *testing.T, tpl marketing.Template, tplErr error, camp marketing.Campaign, audience []marketing.Contact) string {
	t.Helper()
	raw, err := json.Marshal(buildSendPreviewDetail(context.Background(), optOutStore{}, "ws", camp, tpl, tplErr, audience))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Six blanks, each missing for one contact: six reasons, five listed, the
// rest counted in skip_reasons_other.
func TestSendPreviewDetailSixReasons(t *testing.T) {
	tpl := marketing.Template{ID: "t1", MetaStatus: marketing.TemplateApproved, Body: "{{1}} {{2}} {{3}} {{4}} {{5}} {{6}}"}
	var b marketing.CampaignBindings
	full := map[string]string{}
	for i := 1; i <= 6; i++ {
		k := fmt.Sprintf("k%d", i)
		b.Body = append(b.Body, marketing.VariableBinding{Kind: marketing.BindAttribute, Value: k})
		full[k] = k
	}
	var audience []marketing.Contact
	for i := 1; i <= 6; i++ {
		for n := 0; n < 7-i; n++ { // reason i refuses 7-i contacts: 6,5,4,3,2,1
			attrs := map[string]string{}
			for k, v := range full {
				attrs[k] = v
			}
			delete(attrs, fmt.Sprintf("k%d", i))
			audience = append(audience, marketing.Contact{Phone: fmt.Sprintf("9%d%d", i, n), Name: "N", Attributes: attrs})
		}
	}
	audience = append(audience, marketing.Contact{Phone: "999", Name: "Ok", Attributes: full})
	got := detailJSON(t, tpl, nil, marketing.Campaign{Variables: b.Packed()}, audience)
	want := `{"examples":[{"kind":"first","contact_name":"Ok","phone":"999","header":null,"body":"k1 k2 k3 k4 k5 k6","link":null,"skipped":false,"skip_reason":""},` +
		`{"kind":"skipped","contact_name":"N","phone":"910","header":null,"body":"","link":null,"skipped":true,"skip_reason":"blank 1 in the message: this contact has no \"k1\" value"}],` +
		`"will_send":1,"will_skip":21,"skip_reasons":[` +
		`{"reason":"blank 1 in the message: this contact has no \"k1\" value","count":6},` +
		`{"reason":"blank 2 in the message: this contact has no \"k2\" value","count":5},` +
		`{"reason":"blank 3 in the message: this contact has no \"k3\" value","count":4},` +
		`{"reason":"blank 4 in the message: this contact has no \"k4\" value","count":3},` +
		`{"reason":"blank 5 in the message: this contact has no \"k5\" value","count":2}],` +
		`"skip_reasons_other":1}`
	if got != want {
		t.Fatalf("detail =\n%s\nwant\n%s", got, want)
	}
}

// A refused campaign gives every recipient the same words the send would:
// examples_refusal and the single skip reason match.
func TestSendPreviewDetailRefusedCampaign(t *testing.T) {
	audience := []marketing.Contact{{Phone: "1", Name: "A"}, {Phone: "2", Name: "B"}}
	tpl := marketing.Template{ID: "t1", MetaStatus: marketing.TemplateApproved,
		HeaderFormat: marketing.HeaderText, Header: "Hi {{1}}", Body: "Hello {{1}}"}
	oldDraft := marketing.Campaign{Variables: []marketing.VariableBinding{{Kind: marketing.BindName}}}
	const bindings = "This campaign has no value for the heading at the top, so it can't be sent. Create it again from this template and choose what fills each blank."
	if got, want := detailJSON(t, tpl, nil, oldDraft, audience),
		`{"examples":[],"examples_refusal":"`+bindings+`","will_send":0,"will_skip":2,"skip_reasons":[{"reason":"`+bindings+`","count":2}]}`; got != want {
		t.Fatalf("old draft =\n%s\nwant\n%s", got, want)
	}
	rejected := tpl
	rejected.MetaStatus = marketing.TemplateRejected
	full := marketing.Campaign{Variables: marketing.CampaignBindings{
		Header: []marketing.VariableBinding{{Kind: marketing.BindName}}, Body: []marketing.VariableBinding{{Kind: marketing.BindName}}}.Packed()}
	if got, want := detailJSON(t, rejected, nil, full, audience),
		`{"examples":[],"examples_refusal":"`+refusalTemplateRejected+`","will_send":0,"will_skip":2,"skip_reasons":[{"reason":"`+refusalTemplateRejected+`","count":2}]}`; got != want {
		t.Fatalf("rejected =\n%s\nwant\n%s", got, want)
	}
	if got := detailJSON(t, rejected, nil, full, nil); got != `{"examples":[],"examples_refusal":"`+refusalTemplateRejected+`","will_send":0,"will_skip":0,"skip_reasons":[]}` {
		t.Fatalf("empty audience = %s", got)
	}
}

func TestCampaignRefusalByTemplateState(t *testing.T) {
	camp := marketing.Campaign{Variables: nameCampaign().Variables}
	tpl := marketing.Template{Body: "Hi {{1}}"}
	for status, want := range map[string]string{
		marketing.TemplateApproved: "",
		marketing.TemplatePending:  refusalTemplatePending,
		marketing.TemplateDraft:    refusalTemplateDraft,
		marketing.TemplateRejected: refusalTemplateRejected,
	} {
		tpl.MetaStatus = status
		if got := campaignRefusal(tpl, nil, camp); got != want {
			t.Errorf("%s: %q, want %q", status, got, want)
		}
	}
	if got := campaignRefusal(marketing.Template{}, errors.New("template not found"), camp); got != refusalTemplateMissing {
		t.Errorf("missing: %q", got)
	}
}

// The forecast's skip reasons are grouped, most common first, and capped.
func TestGroupSkipReasons(t *testing.T) {
	got := groupSkipReasons(map[string]int{"a": 1, "b": 4, "c": 1, "d": 2, "e": 1, "f": 1, "g": 3})
	want := []skipReason{{"b", 4}, {"g", 3}, {"d", 2}, {"a", 1}, {"c", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("grouped = %+v", got)
	}
}
