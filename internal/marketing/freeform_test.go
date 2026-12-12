package marketing

import (
	"reflect"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// qr/url/phone/copy build one TemplateButton of each kind for the tables.
func qr(text string) TemplateButton { return TemplateButton{Type: ButtonQuickReply, Text: text} }
func urlBtn(text, url, ex string) TemplateButton {
	return TemplateButton{Type: ButtonURL, Text: text, URL: url, URLExample: ex}
}
func phoneBtn(text, num string) TemplateButton {
	return TemplateButton{Type: ButtonPhone, Text: text, PhoneNumber: num}
}
func copyBtn(code string) TemplateButton { return TemplateButton{Type: ButtonCopyCode, Code: code} }

func TestFreeformEligible(t *testing.T) {
	cases := []struct {
		name string
		tpl  Template
		want bool
	}{
		{"no header, no buttons", Template{Body: "hi"}, true},
		{"text header", Template{HeaderFormat: HeaderText, Header: "Welcome", Body: "hi"}, true},
		{"image header, no buttons", Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://c/x.jpg", Body: "hi"}, true},
		{"image header + quick reply", Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://c/x.jpg", Body: "hi", Buttons: []TemplateButton{qr("Yes")}}, false},
		{"image header + url button (no quick)", Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://c/x.jpg", Body: "hi", Buttons: []TemplateButton{urlBtn("Shop", "https://shop", "")}}, true},
		{"video header", Template{HeaderFormat: HeaderVideo, HeaderMediaURL: "https://c/x.mp4", Body: "hi"}, false},
		{"document header", Template{HeaderFormat: HeaderDocument, HeaderMediaURL: "https://c/x.pdf", Body: "hi"}, false},
		{"3 quick replies", Template{Body: "hi", Buttons: []TemplateButton{qr("A"), qr("B"), qr("C")}}, true},
		{"4 quick replies", Template{Body: "hi", Buttons: []TemplateButton{qr("A"), qr("B"), qr("C"), qr("D")}}, false},
		{"quick reply title 20 runes", Template{Body: "hi", Buttons: []TemplateButton{qr(strings.Repeat("x", 20))}}, true},
		{"quick reply title 21 runes", Template{Body: "hi", Buttons: []TemplateButton{qr(strings.Repeat("x", 21))}}, false},
		{"copy-code button is mirrorable", Template{Body: "hi", Buttons: []TemplateButton{copyBtn("SAVE20")}}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FreeformEligible(c.tpl); got != c.want {
				t.Errorf("FreeformEligible = %v, want %v", got, c.want)
			}
		})
	}
}

func TestFreeformMirror(t *testing.T) {
	cases := []struct {
		name        string
		tpl         Template
		params      []string
		header      []string // header {{1}} value
		urls        []string // dynamic link values
		wantOK      bool
		want        outbound.Message
		wantInvalid bool // caller's msg.Validate() must reject it (→ template)
	}{
		{
			name:   "no header → plain text",
			tpl:    Template{Body: "Hi there"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Hi there"},
		},
		{
			name:   "text header → bold prefix",
			tpl:    Template{HeaderFormat: HeaderText, Header: "Welcome", Body: "Order ready"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "*Welcome*\n\nOrder ready"},
		},
		{
			name:   "text header {{1}} filled with the recipient's value, never HeaderSample",
			tpl:    Template{HeaderFormat: HeaderText, Header: "Hi {{1}}", HeaderSample: "Priya", Body: "Body"},
			header: []string{"Asha"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "*Hi Asha*\n\nBody"},
		},
		{
			name:   "text header {{1}} with no value → not mirrorable (no sample fallback)",
			tpl:    Template{HeaderFormat: HeaderText, Header: "Hi {{1}}", HeaderSample: "Priya", Body: "Body"},
			wantOK: false,
		},
		{
			name:   "body variables substituted",
			tpl:    Template{Body: "Your order {{1}} is {{2}}"},
			params: []string{"#42", "ready"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Your order #42 is ready"},
		},
		{
			name:   "leftover {{n}} → not mirrorable",
			tpl:    Template{Body: "Your order {{1}} is {{2}}"},
			params: []string{"#42"}, // {{2}} unfilled
			wantOK: false,
		},
		{
			name:   "footer appended italic",
			tpl:    Template{Body: "Body", Footer: "Reply STOP to opt out"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Body\n\n_Reply STOP to opt out_"},
		},
		{
			name:   "image header, no buttons → image with caption",
			tpl:    Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://cdn/x.jpg", Body: "Check this out"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeImage, ImageLink: "https://cdn/x.jpg", ImageCaption: "Check this out"},
		},
		{
			name:   "image header + footer → caption carries footer",
			tpl:    Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://cdn/x.jpg", Body: "Body", Footer: "Terms apply"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeImage, ImageLink: "https://cdn/x.jpg", ImageCaption: "Body\n\n_Terms apply_"},
		},
		{
			name:   "image header + static url button → url line in caption",
			tpl:    Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://cdn/x.jpg", Body: "Body", Buttons: []TemplateButton{urlBtn("Shop", "https://shop.com", "")}},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeImage, ImageLink: "https://cdn/x.jpg", ImageCaption: "Body\n\nShop: https://shop.com"},
		},
		{
			name:   "image header + quick reply → ineligible",
			tpl:    Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://cdn/x.jpg", Body: "Body", Buttons: []TemplateButton{qr("Yes")}},
			wantOK: false,
		},
		{
			name:   "video header → ineligible",
			tpl:    Template{HeaderFormat: HeaderVideo, HeaderMediaURL: "https://cdn/x.mp4", Body: "Body"},
			wantOK: false,
		},
		{
			name:   "document header → ineligible",
			tpl:    Template{HeaderFormat: HeaderDocument, HeaderMediaURL: "https://cdn/x.pdf", Body: "Body"},
			wantOK: false,
		},
		{
			name:   "quick replies (≤3) → buttons, verbatim titles + qr_ ids",
			tpl:    Template{Body: "Pick one", Buttons: []TemplateButton{qr("Yes"), qr("No")}},
			wantOK: true,
			want: outbound.Message{Type: outbound.TypeButtons, BodyText: "Pick one",
				Buttons: []outbound.Button{{ID: "qr_0", Title: "Yes"}, {ID: "qr_1", Title: "No"}}},
		},
		{
			name:   "quick reply count > 3 → ineligible",
			tpl:    Template{Body: "x", Buttons: []TemplateButton{qr("A"), qr("B"), qr("C"), qr("D")}},
			wantOK: false,
		},
		{
			name:   "quick reply title > 20 runes → ineligible",
			tpl:    Template{Body: "x", Buttons: []TemplateButton{qr(strings.Repeat("z", 21))}},
			wantOK: false,
		},
		{
			name:   "static url button → appended text line",
			tpl:    Template{Body: "Body", Buttons: []TemplateButton{urlBtn("Shop", "https://shop.com", "")}},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Body\n\nShop: https://shop.com"},
		},
		{
			name:   "dynamic url button → the recipient's value, never URLExample",
			tpl:    Template{Body: "Body", Buttons: []TemplateButton{urlBtn("Track", "https://t.co/{{1}}", "abc123")}},
			urls:   []string{"ord42"},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Body\n\nTrack: https://t.co/ord42"},
		},
		{
			name:   "dynamic url button with no value → not mirrorable",
			tpl:    Template{Body: "Body", Buttons: []TemplateButton{urlBtn("Track", "https://t.co/{{1}}", "abc123")}},
			wantOK: false,
		},
		{
			name:   "phone button → appended line",
			tpl:    Template{Body: "Body", Buttons: []TemplateButton{phoneBtn("Call us", "+919876543210")}},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Body\n\nCall us: +919876543210"},
		},
		{
			name:   "copy-code button → mirrored as a text line (founder decision)",
			tpl:    Template{Body: "Body", Buttons: []TemplateButton{copyBtn("SAVE20")}},
			wantOK: true,
			want:   outbound.Message{Type: outbound.TypeText, Body: "Body\n\nUse code: SAVE20"},
		},
		{
			name:   "quick reply + cta button → buttons with cta line appended",
			tpl:    Template{Body: "Body", Buttons: []TemplateButton{qr("Yes"), urlBtn("Shop", "https://shop.com", "")}},
			wantOK: true,
			want: outbound.Message{Type: outbound.TypeButtons, BodyText: "Body\n\nShop: https://shop.com",
				Buttons: []outbound.Button{{ID: "qr_0", Title: "Yes"}}},
		},
		{
			name:        "buttons body > 1024 post-substitution → Validate rejects (caller uses template)",
			tpl:         Template{Body: strings.Repeat("a", 1100), Buttons: []TemplateButton{qr("Yes")}},
			wantOK:      true,
			wantInvalid: true,
		},
		{
			name:        "image caption > 1024 post-substitution → Validate rejects (caller uses template)",
			tpl:         Template{HeaderFormat: HeaderImage, HeaderMediaURL: "https://cdn/x.jpg", Body: strings.Repeat("a", 1100)},
			wantOK:      true,
			wantInvalid: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := FreeformMirrorParams(c.tpl, TemplateParams{Header: c.header, Body: c.params, URL: c.urls})
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v (msg %+v)", ok, c.wantOK, got)
			}
			if !ok {
				return
			}
			if c.wantInvalid {
				if err := got.Validate(); err == nil {
					t.Fatalf("Validate() = nil, want an error so the caller falls back to the template (msg type %s len %d)", got.Type, len(got.BodyText)+len(got.ImageCaption))
				}
				return
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("a valid mirror unexpectedly failed Validate(): %v", err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("mirror =\n  %+v\nwant\n  %+v", got, c.want)
			}
		})
	}
}

// FreeformMirror (the inbox path) has body values only, so a header or link
// variable makes the template unmirrorable rather than filled with its sample.
func TestFreeformMirrorBodyOnlyRefusesSamples(t *testing.T) {
	for _, tpl := range []Template{
		{HeaderFormat: HeaderText, Header: "Hi {{1}}", HeaderSample: "Priya", Body: "x"},
		{Body: "x", Buttons: []TemplateButton{urlBtn("Go", "https://a/{{1}}", "https://a/s")}},
	} {
		if m, ok := FreeformMirror(tpl, nil); ok {
			t.Errorf("mirrored %+v", m)
		}
	}
}
