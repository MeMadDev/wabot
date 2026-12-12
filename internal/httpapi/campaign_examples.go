package httpapi

import (
	"context"
	"errors"
	"sort"

	"github.com/memaddev/wabot/internal/marketing"
)

// Example kinds on the send preview.
const (
	exampleFirst   = "first"   // the first recipient in send order who would get the message
	exampleNoName  = "no_name" // the first such recipient with no name, when a name is bound
	exampleSkipped = "skipped" // the first recipient in send order the send would refuse
)

// exampleScanLimit caps how far into the audience the preview looks for examples.
const exampleScanLimit = 500

// maxSkipReasons caps the grouped reasons on the send preview.
const maxSkipReasons = 5

// Refusals of a whole campaign at send, by template state.
const (
	refusalTemplateMissing  = "This campaign's template no longer exists. Pick another template and create the campaign again."
	refusalTemplatePending  = "This campaign's template is still waiting for WhatsApp approval."
	refusalTemplateDraft    = "This campaign's template hasn't been sent to WhatsApp for approval yet. Submit it from Templates first."
	refusalTemplateRejected = "WhatsApp rejected this campaign's template. Edit the template and submit it again, or pick another template."
)

// campaignRefusal is why the send refuses the whole campaign ("" = it can go):
// its template is missing or not approved, or its bindings don't fill the
// template. The send gate (campaignTemplateReady) and the preview both use it.
func campaignRefusal(tpl marketing.Template, tplErr error, camp marketing.Campaign) string {
	switch {
	case tplErr != nil:
		return refusalTemplateMissing
	case tpl.MetaStatus == marketing.TemplateApproved:
	case tpl.MetaStatus == marketing.TemplateRejected:
		return refusalTemplateRejected
	case tpl.MetaStatus == marketing.TemplateDraft:
		return refusalTemplateDraft
	default:
		return refusalTemplatePending
	}
	if err := marketing.CheckCampaignBindings(tpl, marketing.SplitBindings(camp.Variables)); err != nil {
		var be *marketing.BindingsError
		if errors.As(err, &be) {
			return be.SendMessage()
		}
		return err.Error()
	}
	return ""
}

// sendPreviewDetail is the send preview's ?examples=1 part. WillSend + WillSkip
// = the audience count; SkipReasonsOther is how many skipped recipients the
// capped SkipReasons leave out. A refused campaign has no examples, Refusal set,
// and every recipient skipped with that same reason.
type sendPreviewDetail struct {
	Examples         []sendExample `json:"examples"`
	Refusal          string        `json:"examples_refusal,omitempty"`
	WillSend         int           `json:"will_send"`
	WillSkip         int           `json:"will_skip"`
	SkipReasons      []skipReason  `json:"skip_reasons"`
	SkipReasonsOther int           `json:"skip_reasons_other,omitempty"`
}

// sendExample is one recipient's message exactly as the send would build it.
// Header is null when the template has no text header, Link when it has no
// link with a blank. A refused recipient has Skipped and SkipReason set and no
// text.
type sendExample struct {
	Kind        string  `json:"kind"`
	ContactName string  `json:"contact_name"`
	Phone       string  `json:"phone"`
	Header      *string `json:"header"`
	Body        string  `json:"body"`
	Link        *string `json:"link"`
	Skipped     bool    `json:"skipped"`
	SkipReason  string  `json:"skip_reason"`
}

// skipReason is one refusal reason and how many recipients it refuses.
type skipReason struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

func buildSendPreviewDetail(ctx context.Context, cs marketing.CampaignStore, wsID string, camp marketing.Campaign,
	tpl marketing.Template, tplErr error, audience []marketing.Contact) *sendPreviewDetail {
	if reason := campaignRefusal(tpl, tplErr, camp); reason != "" {
		d := &sendPreviewDetail{Examples: []sendExample{}, Refusal: reason, WillSkip: len(audience), SkipReasons: []skipReason{}}
		if len(audience) > 0 {
			d.SkipReasons = []skipReason{{Reason: reason, Count: len(audience)}}
		}
		return d
	}
	fill := marketing.NewCampaignFill(tpl, marketing.SplitBindings(camp.Variables))
	d := &sendPreviewDetail{Examples: campaignSendExamples(ctx, cs, wsID, camp, tpl, fill, audience)}
	d.WillSend, d.WillSkip, d.SkipReasons, d.SkipReasonsOther = campaignSendForecast(fill, audience)
	return d
}

// campaignSendExamples resolves the preview's examples through the send's own
// resolver (fill), over the audience in send order, skipping recipients the
// send would skip for a mode opt-out. Pass 1 finds the first recipient who
// would get the message and the first who would be refused; pass 2, when a name
// is bound, the first nameless recipient who would get it. Order: first,
// no_name, skipped.
func campaignSendExamples(ctx context.Context, cs marketing.CampaignStore, wsID string, camp marketing.Campaign,
	tpl marketing.Template, fill marketing.CampaignFill, audience []marketing.Contact) []sendExample {
	optOuts, _ := cs.(modeOptOutReader)
	sendable := func(c marketing.Contact) bool {
		if optOuts == nil {
			return true
		}
		out, err := optOuts.OptedOutOfMode(ctx, wsID, camp.Vertical, c.Phone)
		return err == nil && !out
	}
	if len(audience) > exampleScanLimit {
		audience = audience[:exampleScanLimit]
	}

	var first, skipped *sendExample
	for _, c := range audience {
		ex := exampleFor(fill, tpl, c)
		if (ex.Skipped && skipped != nil) || (!ex.Skipped && first != nil) || !sendable(c) {
			continue
		}
		if ex.Skipped {
			ex.Kind, skipped = exampleSkipped, &ex
		} else {
			ex.Kind, first = exampleFirst, &ex
		}
		if first != nil && skipped != nil {
			break
		}
	}

	var noName *sendExample
	if first != nil && first.ContactName != "" && marketing.SplitBindings(camp.Variables).HasNameBinding() {
		for _, c := range audience {
			if marketing.CollapseSpace(c.Name) != "" {
				continue
			}
			if ex := exampleFor(fill, tpl, c); !ex.Skipped && sendable(c) {
				ex.Kind, noName = exampleNoName, &ex
				break
			}
		}
	}

	out := []sendExample{}
	for _, ex := range []*sendExample{first, noName, skipped} {
		if ex != nil {
			out = append(out, *ex)
		}
	}
	return out
}

func exampleFor(fill marketing.CampaignFill, tpl marketing.Template, c marketing.Contact) sendExample {
	ex := sendExample{ContactName: marketing.CollapseSpace(c.Name), Phone: c.Phone}
	p, err := fill.Resolve(c)
	if err != nil {
		ex.Skipped, ex.SkipReason = true, err.Error()
		return ex
	}
	header, hasHeader, body, link := marketing.FilledText(tpl, p)
	ex.Body = body
	if hasHeader {
		ex.Header = &header
	}
	if marketing.NeedsOf(tpl).URL > 0 {
		ex.Link = &link
	}
	return ex
}

// campaignSendForecast runs the send's resolver over the whole audience (in
// memory, no store call) and counts who would get the message and who would
// be refused, with the refusal reasons grouped, most common first, capped at
// maxSkipReasons; other is the skipped count the cap leaves out.
//
// will_send is counted before the send's per-recipient OptedOutOfMode re-check:
// the audience already leaves out a STOP to this mode, but not the legacy
// all-mode flag, a revoked WhatsApp consent, or a STOP that arrives after the
// preview. Checking those here would cost a query per recipient.
func campaignSendForecast(fill marketing.CampaignFill, audience []marketing.Contact) (willSend, willSkip int, reasons []skipReason, other int) {
	byReason := map[string]int{}
	for _, c := range audience {
		if _, err := fill.Resolve(c); err != nil {
			byReason[err.Error()]++
			continue
		}
		willSend++
	}
	willSkip = len(audience) - willSend
	reasons = groupSkipReasons(byReason)
	other = willSkip
	for _, r := range reasons {
		other -= r.Count
	}
	return willSend, willSkip, reasons, other
}

func groupSkipReasons(byReason map[string]int) []skipReason {
	out := make([]skipReason, 0, len(byReason))
	for r, n := range byReason {
		out = append(out, skipReason{Reason: r, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Reason < out[j].Reason
	})
	if len(out) > maxSkipReasons {
		out = out[:maxSkipReasons]
	}
	return out
}
