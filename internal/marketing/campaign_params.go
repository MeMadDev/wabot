package marketing

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// A template has variables in up to three places: the text header, the body and
// a dynamic link button. Each one is filled per recipient from a binding the
// owner chose. Meta's sample values (HeaderSample, URLExample, VariableSamples)
// exist only for template review and are never sent.

// Binding slots. A campaign stores all its bindings in one list (the `variables`
// column); Slot says which part of the template a binding fills.
const (
	SlotBody   = ""       // body {{1}}..{{n}} in order (every binding saved before slots existed)
	SlotHeader = "header" // the text header's {{1}}
	SlotURL    = "url"    // a dynamic link button's {{1}}
)

// CampaignBindings are a campaign's bindings per slot, each in variable order.
type CampaignBindings struct {
	Header []VariableBinding
	Body   []VariableBinding
	URL    []VariableBinding
}

// SplitBindings sorts a stored binding list into its slots. A binding with an
// unknown slot is dropped, so the slot's count check refuses the campaign.
func SplitBindings(vs []VariableBinding) CampaignBindings {
	var b CampaignBindings
	for _, v := range vs {
		switch v.Slot {
		case SlotBody:
			b.Body = append(b.Body, v)
		case SlotHeader:
			b.Header = append(b.Header, v)
		case SlotURL:
			b.URL = append(b.URL, v)
		}
	}
	return b
}

// Packed is the stored form: body, then header, then link bindings, each
// stamped with its slot.
func (b CampaignBindings) Packed() []VariableBinding {
	out := make([]VariableBinding, 0, len(b.Body)+len(b.Header)+len(b.URL))
	for _, part := range []struct {
		slot string
		vs   []VariableBinding
	}{{SlotBody, b.Body}, {SlotHeader, b.Header}, {SlotURL, b.URL}} {
		for _, v := range part.vs {
			v.Slot = part.slot
			out = append(out, v)
		}
	}
	return out
}

// TemplateNeeds is how many variables each slot of a template has.
type TemplateNeeds struct {
	Header, Body, URL int
}

// NeedsOf counts t's variables per slot.
func NeedsOf(t Template) TemplateNeeds {
	n := TemplateNeeds{Body: TemplateVariableCount(t.Body)}
	if t.HeaderFormat == HeaderText {
		n.Header = TemplateVariableCount(t.Header)
	}
	for _, b := range t.Buttons {
		if DynamicURLButton(b) {
			n.URL++
		}
	}
	return n
}

// DynamicURLButton reports whether b is a link button with a {{1}} to fill.
func DynamicURLButton(b TemplateButton) bool {
	return b.Type == ButtonURL && TemplateVariableCount(b.URL) > 0
}

// HasHeaderOrLinkVariable reports whether t has a text-header or link-button
// variable. Order updates fill body variables only, so such a template can be
// neither saved on an automation nor sent by one.
func HasHeaderOrLinkVariable(t Template) bool {
	n := NeedsOf(t)
	return n.Header > 0 || n.URL > 0
}

// ErrTwoLinkVariables: a broadcast fills one personalised link
// (whatsapp.TemplateMessage.URLButtonParam), so a template with two dynamic
// link buttons cannot be broadcast.
var ErrTwoLinkVariables = errors.New("this template has two links with a blank, and a broadcast can fill only one")

// BindingsError says which template variables have no usable binding.
type BindingsError struct {
	Missing []string // e.g. "the heading at the top", "blank 2 in the message"
	Reason  string   // set instead of Missing for an invalid binding
}

func (e *BindingsError) Error() string {
	if len(e.Missing) == 0 {
		return e.Reason
	}
	return "Choose a value for " + joinAnd(e.Missing) + "."
}

// SendMessage is the refusal for a stored campaign that cannot be sent as is.
func (e *BindingsError) SendMessage() string {
	if len(e.Missing) == 0 {
		return "This campaign can't be sent: " + e.Reason + ". Create it again from this template."
	}
	return "This campaign has no value for " + joinAnd(e.Missing) +
		", so it can't be sent. Create it again from this template and choose what fills each blank."
}

func joinAnd(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// slotLabel names a slot in owner-facing copy, in the CRM form's words.
func slotLabel(slot string) string {
	switch slot {
	case SlotHeader:
		return "the heading at the top"
	case SlotURL:
		return "the link in the button"
	default:
		return "the message"
	}
}

// varLabel names variable n of a slot that has total variables, in the CRM
// form's words. A header or link has one variable at most (CheckCampaignBindings).
func varLabel(slot string, n, total int) string {
	switch {
	case slot != SlotBody:
		return slotLabel(slot)
	case total == 1:
		return "the blank in the message"
	default:
		return fmt.Sprintf("blank %d in the message", n)
	}
}

// CheckCampaignBindings reports whether b fills every variable of t exactly once
// with a usable binding. nil = the campaign can be created and sent.
func CheckCampaignBindings(t Template, b CampaignBindings) error {
	need := NeedsOf(t)
	if need.URL > 1 {
		return ErrTwoLinkVariables
	}
	link := linkOf(t)
	if need.URL == 1 && !link.slot.fillable() {
		return &BindingsError{Reason: varLabel(SlotURL, 1, 1) + " can't be filled for this template"}
	}
	var missing []string
	for _, s := range []struct {
		slot string
		need int
		have []VariableBinding
	}{{SlotHeader, need.Header, b.Header}, {SlotBody, need.Body, b.Body}, {SlotURL, need.URL, b.URL}} {
		if len(s.have) > s.need {
			return &BindingsError{Reason: fmt.Sprintf("%s has %d variable(s), but %d value(s) were given", slotLabel(s.slot), s.need, len(s.have))}
		}
		for i := 0; i < s.need; i++ {
			label := varLabel(s.slot, i+1, s.need)
			if i >= len(s.have) {
				missing = append(missing, label)
				continue
			}
			if reason := checkBinding(s.have[i], label, link.checker(s.slot)); reason != "" {
				return &BindingsError{Reason: reason}
			}
		}
	}
	if len(missing) > 0 {
		return &BindingsError{Missing: missing}
	}
	return nil
}

// checkBinding returns why one binding is unusable ("" = fine).
func checkBinding(v VariableBinding, label string, check func(v, label string) string) string {
	switch v.Kind {
	case BindName, BindPhone:
	case BindAttribute:
		if strings.TrimSpace(v.Value) == "" {
			return "name the contact field for " + label
		}
	case BindLiteral:
		if reason := check(strings.TrimSpace(v.Value), label); reason != "" {
			return reason
		}
	default:
		return "choose what fills " + label
	}
	if fb := strings.TrimSpace(v.Fallback); fb != "" {
		if reason := check(fb, "the fallback for "+label); reason != "" {
			return reason
		}
	}
	return ""
}

// TemplateParams are one recipient's resolved values per slot. A URL value is
// already percent-encoded for its place in the link.
type TemplateParams struct {
	Header, Body, URL []string
}

// CampaignFill is a campaign's bindings checked once against its template,
// then resolved per recipient.
type CampaignFill struct {
	t    Template
	b    CampaignBindings
	need TemplateNeeds
	link templateLink
	err  error
}

// NewCampaignFill checks b against t (CheckCampaignBindings). When the check
// fails, every Resolve returns its error, so each recipient is refused with it.
func NewCampaignFill(t Template, b CampaignBindings) CampaignFill {
	return CampaignFill{t: t, b: b, need: NeedsOf(t), link: linkOf(t), err: CheckCampaignBindings(t, b)}
}

// Resolve fills the template's variables for one contact. A name or field
// value that is blank or unusable for this contact takes the binding's
// Fallback; with no usable fallback the recipient is refused (the error is the
// reason recorded on the send row). The link value is encoded once for its
// place (path or query), so the template send and the free-form mirror carry
// the same link, and a value that would move the link off the template's
// prefix refuses the recipient. Nothing is ever filled from the template's
// sample values.
func (f CampaignFill) Resolve(c Contact) (TemplateParams, error) {
	if f.err != nil {
		return TemplateParams{}, f.err
	}
	var p TemplateParams
	var err error
	if p.Header, err = resolveSlot(SlotHeader, f.b.Header[:f.need.Header], c, checkParam); err != nil {
		return TemplateParams{}, err
	}
	if p.Body, err = resolveSlot(SlotBody, f.b.Body[:f.need.Body], c, checkParam); err != nil {
		return TemplateParams{}, err
	}
	if p.URL, err = resolveSlot(SlotURL, f.b.URL[:f.need.URL], c, f.link.checker(SlotURL)); err != nil {
		return TemplateParams{}, err
	}
	for i, v := range p.URL {
		enc, ok := f.link.fill(v)
		if !ok {
			return TemplateParams{}, errors.New(varLabel(SlotURL, i+1, len(p.URL)) + " would point somewhere else for this contact")
		}
		p.URL[i] = enc
	}
	if f.need.Header > 0 && utf8.RuneCountInString(fillVars(f.t.Header, p.Header)) > MaxHeaderText {
		return TemplateParams{}, fmt.Errorf("the heading at the top would be over %d characters for this contact", MaxHeaderText)
	}
	if utf8.RuneCountInString(fillVars(f.t.Body, p.Body)) > MaxBodyText {
		return TemplateParams{}, fmt.Errorf("the message would be over %d characters for this contact", MaxBodyText)
	}
	return p, nil
}

// FilledText is what one recipient reads: t's text header (hasHeader=false when
// t has none), body and dynamic link with p's values in place.
func FilledText(t Template, p TemplateParams) (header string, hasHeader bool, body, link string) {
	if t.HeaderFormat == HeaderText {
		header, hasHeader = fillVars(t.Header, p.Header), true
	}
	for _, b := range t.Buttons {
		if DynamicURLButton(b) {
			link = fillVars(b.URL, p.URL)
			break
		}
	}
	return header, hasHeader, fillVars(t.Body, p.Body), link
}

// HasNameBinding reports whether any binding fills a variable with the
// contact's name.
func (b CampaignBindings) HasNameBinding() bool {
	for _, vs := range [][]VariableBinding{b.Header, b.Body, b.URL} {
		for _, v := range vs {
			if v.Kind == BindName {
				return true
			}
		}
	}
	return false
}

// Err is the bindings check NewCampaignFill ran (nil = every variable bound).
func (f CampaignFill) Err() error { return f.err }

// resolveSlot resolves one slot's bindings for c: the contact's value when it
// is usable, else the fallback when that is usable, else a refusal naming the
// variable.
func resolveSlot(slot string, bindings []VariableBinding, c Contact, check func(v, label string) string) ([]string, error) {
	if len(bindings) == 0 {
		return nil, nil
	}
	out := make([]string, len(bindings))
	for i, v := range bindings {
		label := varLabel(slot, i+1, len(bindings))
		val, missing := contactValue(v, c)
		reason := label + ": " + missing
		if val != "" {
			if reason = check(val, label); reason == "" {
				out[i] = val
				continue
			}
		}
		if fb := strings.TrimSpace(v.Fallback); fb != "" && check(fb, label) == "" {
			out[i] = fb
			continue
		}
		return nil, errors.New(reason)
	}
	return out, nil
}

// contactValue is a binding's value for c, and the reason to give when it is
// blank. A contact's own value has its whitespace collapsed (CollapseSpace); a
// fixed value is only trimmed, as the owner typed and create checked it.
func contactValue(v VariableBinding, c Contact) (val, missing string) {
	switch v.Kind {
	case BindName:
		return CollapseSpace(c.Name), "this contact has no name"
	case BindPhone:
		return CollapseSpace(c.Phone), "this contact has no phone"
	case BindAttribute:
		return CollapseSpace(c.Attributes[v.Value]), fmt.Sprintf("this contact has no %q value", v.Value)
	default:
		return strings.TrimSpace(v.Value), "a fixed value is empty"
	}
}

// CollapseSpace turns every run of whitespace (tabs, newlines, repeated spaces)
// into one space and trims the ends: "Amit\tKumar" sends as "Amit Kumar".
func CollapseSpace(v string) string {
	return strings.Join(strings.Fields(v), " ")
}

// campaignJSON is Campaign without its methods. Its `variables` keeps the body
// bindings in their old place; header and link bindings follow the last field,
// so a campaign without them encodes exactly as before.
type campaignJSON Campaign

type campaignWire struct {
	campaignJSON
	HeaderVariables []VariableBinding `json:"header_variables,omitempty"`
	URLVariables    []VariableBinding `json:"url_variables,omitempty"`
}

// MarshalJSON splits the stored binding list into variables (body),
// header_variables and url_variables.
func (c Campaign) MarshalJSON() ([]byte, error) {
	w := campaignWire{campaignJSON: campaignJSON(c)}
	if c.Variables != nil {
		b := SplitBindings(c.Variables)
		w.Variables = append([]VariableBinding{}, b.Body...)
		w.HeaderVariables = unslotted(b.Header)
		w.URLVariables = unslotted(b.URL)
	}
	return json.Marshal(w)
}

// UnmarshalJSON is MarshalJSON's inverse.
func (c *Campaign) UnmarshalJSON(data []byte) error {
	var w campaignWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	*c = Campaign(w.campaignJSON)
	if c.Variables != nil || w.HeaderVariables != nil || w.URLVariables != nil {
		c.Variables = CampaignBindings{Body: c.Variables, Header: w.HeaderVariables, URL: w.URLVariables}.Packed()
	}
	return nil
}

func unslotted(vs []VariableBinding) []VariableBinding {
	out := make([]VariableBinding, len(vs))
	for i, v := range vs {
		v.Slot = ""
		out[i] = v
	}
	return out
}
