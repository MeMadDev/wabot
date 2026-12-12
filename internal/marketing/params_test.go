package marketing

import (
	"net/url"
	"strings"
	"testing"
)

// Security review c8862268 M1: a link value must never move the link off the
// template's approved prefix.

func linkTpl(link string) Template {
	return Template{Body: "Hi", Buttons: []TemplateButton{
		{Type: ButtonURL, Text: "Open", URL: link, URLExample: "https://shop.com/x"}}}
}

func linkBindings() CampaignBindings {
	return CampaignBindings{URL: []VariableBinding{{Kind: BindAttribute, Value: "ref"}}}
}

func linkFor(t *testing.T, link, value string) (string, error) {
	t.Helper()
	p, err := resolve(linkTpl(link), linkBindings(), Contact{Attributes: map[string]string{"ref": value}})
	if err != nil {
		return "", err
	}
	_, _, _, filled := FilledText(linkTpl(link), p)
	return filled, nil
}

// The {{1}} must come right after "/", "=" or "?": at template save, and for a
// template saved before the rule, at campaign create and send.
func TestLinkVariableAnchor(t *testing.T) {
	for link, ok := range map[string]bool{
		"https://shop.com{{1}}":          false,
		"https://shop.com/p{{1}}":        false,
		"https://shop.com/{{1}}":         true,
		"https://shop.com/track/{{1}}":   true,
		"https://shop.com/p?ref={{1}}":   true,
		"https://shop.com/p?{{1}}":       true,
		"https://shop.com/a={{1}}":       false,
		"https://shop.com={{1}}":         false,
		"https://shop.com/p?a=1&{{1}}":   false,
		"https://shop.com/p?a=1&b={{1}}": true,
	} {
		err := validateButtons(linkTpl(link).Buttons)
		if ok != (err == nil) || (!ok && err.Error() != errLinkUnanchored) {
			t.Errorf("validate %q: err = %v, want ok=%v", link, err, ok)
		}
		cerr := CheckCampaignBindings(linkTpl(link), linkBindings())
		if ok != (cerr == nil) || (!ok && cerr.Error() != "the link in the button can't be filled for this template") {
			t.Errorf("campaign on %q: err = %v, want ok=%v", link, cerr, ok)
		}
	}
	for _, v := range []string{"@evil.com", ":8080@evil.com", ".evil.com"} {
		if _, err := linkFor(t, "https://shop.com{{1}}", v); err == nil {
			t.Errorf("unanchored link filled with %q", v)
		}
	}
}

func TestLinkValueRefusedInPath(t *testing.T) {
	const path = "https://shop.com/track/{{1}}"
	for v, reason := range map[string]string{
		"@evil.com":               `the link in the button can't be "." or ".." or contain @ or :`,
		":8080@evil.com":          `the link in the button can't be "." or ".." or contain @ or :`,
		"..":                      `the link in the button can't be "." or ".." or contain @ or :`,
		".":                       `the link in the button can't be "." or ".." or contain @ or :`,
		strings.Repeat("a", 201):  "the link in the button can be at most 200 characters",
		strings.Repeat("a", 5000): "the link in the button can be at most 200 characters",
	} {
		if _, err := linkFor(t, path, v); err == nil || err.Error() != reason {
			t.Errorf("%.20q: err = %v, want %q", v, err, reason)
		}
	}
	for v, want := range map[string]string{
		".evil.com":              "https://shop.com/track/.evil.com",
		"a/../../admin":          "https://shop.com/track/a%2F..%2F..%2Fadmin",
		"a b?c#d":                "https://shop.com/track/a%20b%3Fc%23d",
		strings.Repeat("a", 200): "https://shop.com/track/" + strings.Repeat("a", 200),
	} {
		got, err := linkFor(t, path, v)
		if err != nil || got != want {
			t.Errorf("%.20q: link = %q, %v; want %q", v, got, err, want)
		}
		if u, _ := url.Parse(got); u.Host != "shop.com" {
			t.Errorf("%.20q: host = %q", v, u.Host)
		}
	}
}

// A {{1}} after a "#" would put every value in the fragment: refused at save
// and for campaigns.
func TestLinkVariableAfterHashRefused(t *testing.T) {
	for _, link := range []string{"https://shop.com/#/{{1}}", "https://shop.com/p#a={{1}}", "https://shop.com/p?x=1#{{1}}"} {
		if err := validateButtons(linkTpl(link).Buttons); err == nil || err.Error() != errLinkFragment {
			t.Errorf("validate %q: err = %v", link, err)
		}
		if err := CheckCampaignBindings(linkTpl(link), linkBindings()); err == nil ||
			err.Error() != "the link in the button can't be filled for this template" {
			t.Errorf("campaign on %q: err = %v", link, err)
		}
	}
}

// Resolve runs the backstop: a link that passed every check before it but
// leaves the prefix once filled is refused for the recipient.
func TestLinkBackstopRunsAtResolve(t *testing.T) {
	f := NewCampaignFill(linkTpl("https://shop.com/t/{{1}}"), linkBindings())
	f.link.prefix = "https://other.com/t/" // as if the stored link had drifted from its prefix
	if _, err := f.Resolve(Contact{Attributes: map[string]string{"ref": "x"}}); err == nil ||
		err.Error() != "the link in the button would point somewhere else for this contact" {
		t.Fatalf("err = %v", err)
	}
}

func TestLinkValueEncodedInQuery(t *testing.T) {
	got, err := linkFor(t, "https://shop.com/p?ref={{1}}", "x&redirect=https://evil.com")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(got)
	if q := u.Query(); u.Host != "shop.com" || len(q) != 1 || q.Get("ref") != "x&redirect=https://evil.com" {
		t.Fatalf("link = %q: host %q query %v", got, u.Host, q)
	}
	if got, err := linkFor(t, "https://shop.com/p?ref={{1}}", "user@host:1"); err != nil || got != "https://shop.com/p?ref=user%40host%3A1" {
		t.Fatalf("@ and : in a query value: %q, %v", got, err)
	}
}

// A literal or fallback link value is checked when the campaign is created.
func TestLinkLiteralAndFallbackCheckedAtCreate(t *testing.T) {
	tpl := linkTpl("https://shop.com/track/{{1}}")
	for _, b := range []VariableBinding{
		{Kind: BindLiteral, Value: "@evil.com"},
		{Kind: BindLiteral, Value: strings.Repeat("a", 201)},
		{Kind: BindAttribute, Value: "ref", Fallback: ".."},
		{Kind: BindAttribute, Value: "ref", Fallback: strings.Repeat("a", 201)},
	} {
		if err := CheckCampaignBindings(tpl, CampaignBindings{URL: []VariableBinding{b}}); err == nil {
			t.Errorf("binding %+v accepted", b)
		}
	}
	// An unusable contact value takes a usable fallback.
	b := CampaignBindings{URL: []VariableBinding{{Kind: BindAttribute, Value: "ref", Fallback: "home"}}}
	p, err := resolve(tpl, b, Contact{Attributes: map[string]string{"ref": "@evil.com"}})
	if err != nil || p.URL[0] != "home" {
		t.Fatalf("fallback: %+v, %v", p, err)
	}
}

// The backstop refuses any filled link that leaves the prefix, whatever the
// encoding did.
func TestLinkStaysOnPrefix(t *testing.T) {
	cases := []struct {
		prefix, filled string
		slot           linkSlot
		ok             bool
	}{
		{"https://shop.com/track/", "https://shop.com/track/abc", linkPath, true},
		{"https://shop.com/track/", "https://shop.com/track/a%2Fb", linkPath, true},
		{"https://shop.com/", "https://shop.com@evil.com", linkPath, false},
		{"https://shop.com/", "https://shop.com:8080@evil.com", linkPath, false},
		{"https://shop.com", "https://shop.com.evil.com", linkPath, false},
		{"https://shop.com/track/", "https://shop.com/track/..", linkPath, false},
		{"https://shop.com/track/", "https://shop.com/track/.", linkPath, false},
		{"https://shop.com/track/", "https://shop.com/other", linkPath, false},
		{"https://shop.com/track/", "https://shop.com/track/x?redirect=1", linkPath, false},
		{"https://shop.com/track/", "https://shop.com/track/x#frag", linkPath, false},
		{"https://shop.com/track/", "http://shop.com/track/x", linkPath, false},
		{"https://shop.com/p?ref=", "https://shop.com/p?ref=a%26b", linkQuery, true},
		{"https://shop.com/p?ref=", "https://evil.com/p?ref=a", linkQuery, false},
		{"https://shop.com/p?ref=", "https://x@shop.com/p?ref=a", linkQuery, false},
	}
	for _, c := range cases {
		if got := linkStaysOnPrefix(c.prefix, c.filled, c.slot); got != c.ok {
			t.Errorf("%q on %q: %v, want %v", c.filled, c.prefix, got, c.ok)
		}
	}
}
