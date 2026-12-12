package marketing

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rules for one value that fills a template variable, wherever it comes from:
// typed in a chat, bound in a campaign, or read from a contact.

// maxParamSpaces: Meta rejects a template parameter with more than four
// consecutive spaces (error 132018), as it does a newline or a tab.
const maxParamSpaces = 4

// invisibleRune reports the characters a value may not carry: control
// characters (NUL, tab, newline, next-line, DEL …), format characters (category
// Cf: zero-width marks, bidi controls, BOM, soft hyphen …) and the line and
// paragraph separators. They hide or reorder text in the customer's chat, or
// break the send.
func invisibleRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// valueLabel names the n-th value in a refusal ("value {{2}}").
func valueLabel(n int) string {
	return fmt.Sprintf("value {{%d}}", n)
}

// checkParam returns why one trimmed value is refused ("" = fine). label names
// the variable in the reason ("value {{1}}", "the heading at the top").
func checkParam(p, label string) string {
	if p == "" {
		return "fill in " + label
	}
	if strings.IndexFunc(p, invisibleRune) >= 0 {
		return label + " can't contain line breaks, tabs or hidden characters"
	}
	if templateVarRe.MatchString(p) {
		return label + " can't contain {{…}}"
	}
	run := 0
	for _, r := range p {
		if !unicode.IsSpace(r) {
			run = 0
			continue
		}
		if run++; run > maxParamSpaces {
			return label + " has too many spaces in a row"
		}
	}
	return ""
}

// A link button's {{1}} is filled per recipient, so the value must never move
// the link off the approved prefix: the variable sits right after "/", "=" or
// "?", the value is encoded for where it sits, and the filled link is checked
// against the prefix before it is sent.

// MaxLinkParam caps a link value (runes, after trim).
const MaxLinkParam = 200

// linkSlot is where a link's {{1}} sits.
type linkSlot int

const (
	linkUnanchored linkSlot = iota // not right after "/", "=" or "?": never filled
	linkPath                       // in the path
	linkQuery                      // in the query, right after "?" or "="
	linkFragment                   // after a "#": never filled
)

// errLinkUnanchored is the template-save refusal for a link whose {{1}} could
// extend the host or a path segment.
const errLinkUnanchored = "in a link button, put {{1}} right after a / in the path, or right after ? or = in the query"

// errLinkFragment is the template-save refusal for a link whose {{1}} sits in
// the fragment, where the backstop would refuse every recipient.
const errLinkFragment = "in a link button, {{1}} can't come after a #"

// fillable reports whether a link's {{1}} may be filled.
func (s linkSlot) fillable() bool { return s == linkPath || s == linkQuery }

// linkPosition returns where u's variable sits and the approved prefix before
// it: in the query right after "?" or a "=" of the query, or in the path right
// after a "/" that ends the parsed path. Anything else is unanchored. u is a link with one variable at its end (validateButtons).
func linkPosition(u string) (linkSlot, string) {
	u = strings.TrimSpace(u)
	loc := templateVarRe.FindStringIndex(u)
	if loc == nil || loc[0] == 0 {
		return linkUnanchored, ""
	}
	prefix := u[:loc[0]]
	if strings.Contains(prefix, "#") {
		return linkFragment, prefix
	}
	last := prefix[len(prefix)-1]
	if strings.Contains(prefix, "?") {
		if last == '?' || last == '=' {
			return linkQuery, prefix
		}
		return linkUnanchored, prefix
	}
	if p, err := url.Parse(prefix); err == nil && last == '/' && strings.HasSuffix(p.Path, "/") {
		return linkPath, prefix
	}
	return linkUnanchored, prefix
}

// checkLinkValue returns why a trimmed link value is refused ("" = fine), on
// top of checkParam.
func checkLinkValue(v, label string, slot linkSlot) string {
	if utf8.RuneCountInString(v) > MaxLinkParam {
		return fmt.Sprintf("%s can be at most %d characters", label, MaxLinkParam)
	}
	if slot == linkPath && (v == "." || v == ".." || strings.ContainsAny(v, "@:")) {
		return label + ` can't be "." or ".." or contain @ or :`
	}
	return ""
}

// encodeLinkValue encodes v for its place in the link.
func encodeLinkValue(v string, slot linkSlot) string {
	if slot == linkQuery {
		return url.QueryEscape(v)
	}
	return url.PathEscape(v)
}

// linkStaysOnPrefix is the backstop: the filled link keeps the prefix's scheme
// and host, its path starts with the prefix's path, and a path value leaves
// the query and fragment as the prefix has them and is no dot segment.
func linkStaysOnPrefix(prefix, filled string, slot linkSlot) bool {
	p, err := url.Parse(prefix)
	if err != nil {
		return false
	}
	f, err := url.Parse(filled)
	if err != nil {
		return false
	}
	if f.Scheme != p.Scheme || f.Host != p.Host || f.User != nil || !strings.HasPrefix(f.EscapedPath(), p.EscapedPath()) {
		return false
	}
	if slot == linkPath {
		seg := strings.TrimPrefix(f.EscapedPath(), p.EscapedPath())
		if seg == "." || seg == ".." || f.RawQuery != p.RawQuery || f.Fragment != p.Fragment {
			return false
		}
	}
	return true
}

// templateLink is a template's dynamic link: where its variable sits, the
// approved prefix before it, and the whole link.
type templateLink struct {
	slot        linkSlot
	prefix, url string
}

func linkOf(t Template) templateLink {
	for _, b := range t.Buttons {
		if DynamicURLButton(b) {
			slot, prefix := linkPosition(b.URL)
			return templateLink{slot: slot, prefix: prefix, url: b.URL}
		}
	}
	return templateLink{}
}

// checker returns the value check for a binding slot: checkParam, plus the
// link rules for the link slot.
func (l templateLink) checker(slot string) func(v, label string) string {
	if slot != SlotURL {
		return checkParam
	}
	return func(v, label string) string {
		if reason := checkParam(v, label); reason != "" {
			return reason
		}
		return checkLinkValue(v, label, l.slot)
	}
}

// fill encodes one resolved link value for its place and runs the backstop: ok
// is false when the filled link would leave the approved prefix.
func (l templateLink) fill(v string) (string, bool) {
	enc := encodeLinkValue(v, l.slot)
	return enc, linkStaysOnPrefix(l.prefix, fillVars(strings.TrimSpace(l.url), []string{enc}), l.slot)
}
