package marketing

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/memaddev/wabot/internal/outbound"
)

// Smart Send free-form mirroring. When a campaign recipient is inside the 24-hour
// WhatsApp customer-service window we may reach them with a normal (free-form)
// message instead of a paid template — Meta charges nothing for a free-form reply
// in-window. To stay compliant and honest we NEVER compose new copy: a free-form
// mirror is a pure, field-for-field substitution of the already-approved template.
// If any template feature has no faithful free-form equivalent, the whole template
// is ineligible and the paid template send is used unchanged.

// FreeformEligible reports whether a template's SHAPE can be mirrored as a single
// free-form outbound message with no loss of content. Computed once per campaign
// (it depends only on the template, not the recipient). Correctness over savings:
// any unmappable feature makes the WHOLE template ineligible.
//
//   - video / document header  → ineligible (no free-form message type carries one)
//   - image header + quick replies → ineligible (an image and interactive buttons
//     can't coexist in one free-form message)
//   - > outbound.MaxButtons quick replies → ineligible (would have to drop one)
//   - any quick-reply title > outbound.MaxButtonTitle runes → ineligible (would truncate)
//
// A URL / phone / copy-code button is always mirrorable (it renders as a text line),
// so it never makes a template ineligible.
func FreeformEligible(t Template) bool {
	switch t.HeaderFormat {
	case HeaderVideo, HeaderDocument:
		return false
	}
	quick := 0
	for _, b := range t.Buttons {
		if b.Type != ButtonQuickReply {
			continue
		}
		quick++
		if len([]rune(b.Text)) > outbound.MaxButtonTitle {
			return false
		}
	}
	if quick > outbound.MaxButtons {
		return false
	}
	if t.HeaderFormat == HeaderImage && quick > 0 {
		return false
	}
	return true
}

// FreeformMirror is FreeformMirrorParams with body values only: a template with
// a header or link variable is refused (ok=false), never filled from its samples.
func FreeformMirror(t Template, bodyParams []string) (outbound.Message, bool) {
	return FreeformMirrorParams(t, TemplateParams{Body: bodyParams})
}

// FreeformMirrorParams builds the free-form outbound message that mirrors t for
// one recipient, substituting the header, body and link variables with p (the
// same values the template path fills). It is pure substitution of stored,
// Meta-approved fields — it can never introduce content the template doesn't
// have. ok=false means the mirror can't be built faithfully (an ineligible shape,
// or any variable with no value) and the caller must fall back to the paid
// template. The caller ALSO runs msg.Validate() afterwards, which rejects any
// post-substitution overflow (e.g. a caption or button body over the WhatsApp
// limit) → template.
//
// Exactly one message is produced — one wamid, one send row; a mirror never splits.
// Message type: quick replies present → buttons; else image header → image; else text.
func FreeformMirrorParams(t Template, p TemplateParams) (outbound.Message, bool) {
	if !FreeformEligible(t) {
		return outbound.Message{}, false
	}
	body := fillVars(t.Body, p.Body)
	if templateVarRe.MatchString(body) {
		return outbound.Message{}, false // an unfilled {{n}} — no faithful mirror
	}

	// A text header becomes a bold prefix line; an image header is carried as the
	// image itself (no prefix); no header adds nothing.
	prefix := ""
	if t.HeaderFormat == HeaderText {
		header := fillVars(t.Header, p.Header)
		if templateVarRe.MatchString(header) {
			return outbound.Message{}, false
		}
		prefix = "*" + header + "*\n\n"
	}
	cta, ok := ctaLines(t.Buttons, p.URL)
	if !ok {
		return outbound.Message{}, false
	}

	var quick []outbound.Button
	for _, b := range t.Buttons {
		if b.Type == ButtonQuickReply {
			quick = append(quick, outbound.Button{ID: fmt.Sprintf("qr_%d", len(quick)), Title: b.Text})
		}
	}

	switch {
	case len(quick) > 0:
		return outbound.Message{
			Type:     outbound.TypeButtons,
			BodyText: assemble(prefix, body, t.Footer, cta),
			Buttons:  quick,
		}, true
	case t.HeaderFormat == HeaderImage:
		return outbound.Message{
			Type:         outbound.TypeImage,
			ImageLink:    t.HeaderMediaURL,
			ImageCaption: assemble("", body, t.Footer, cta),
		}, true
	default:
		return outbound.Message{Type: outbound.TypeText, Body: assemble(prefix, body, t.Footer, cta)}, true
	}
}

// assemble concatenates the mirror's text region: the (bold header) prefix, the
// substituted body, an italic footer, then one line per call-to-action button.
func assemble(prefix, body, footer string, cta []string) string {
	var sb strings.Builder
	sb.WriteString(prefix)
	sb.WriteString(body)
	if strings.TrimSpace(footer) != "" {
		sb.WriteString("\n\n_" + footer + "_")
	}
	for _, l := range cta {
		sb.WriteString("\n\n" + l)
	}
	return sb.String()
}

// ctaLines renders each non-quick-reply button as one appended text line, in the
// template's button order. Each dynamic URL button's {{1}} takes the next value
// of urlParams (the value the template path sends); ok=false when one is left
// unfilled. A copy-code button is mirrored verbatim so the
// recipient can long-press to copy (founder decision — not a reason for ineligibility).
func ctaLines(buttons []TemplateButton, urlParams []string) ([]string, bool) {
	var lines []string
	next := 0
	for _, b := range buttons {
		switch b.Type {
		case ButtonURL:
			url := b.URL
			if DynamicURLButton(b) {
				if next >= len(urlParams) {
					return nil, false
				}
				url = fillVars(b.URL, urlParams[next:next+1])
				next++
			}
			lines = append(lines, b.Text+": "+url)
		case ButtonPhone:
			lines = append(lines, b.Text+": "+b.PhoneNumber)
		case ButtonCopyCode:
			lines = append(lines, "Use code: "+b.Code)
		}
	}
	return lines, true
}

// fillVars replaces each {{n}} in text with params[n-1]. An index with no matching
// param is left in place so the caller can detect it as an unfilled variable.
func fillVars(text string, params []string) string {
	return templateVarRe.ReplaceAllStringFunc(text, func(m string) string {
		sub := templateVarRe.FindStringSubmatch(m)
		n, err := strconv.Atoi(sub[1])
		if err != nil || n < 1 || n > len(params) {
			return m
		}
		return params[n-1]
	})
}
