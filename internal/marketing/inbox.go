package marketing

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rules for sending an approved template from a chat (PET_TEMPLATES_PLAN S2):
// which templates qualify and which values may fill them.

// ErrTemplateParams: the variable values don't fit the template.
var ErrTemplateParams = errors.New("template values are invalid")

// TemplateParamsError says which value is wrong; errors.Is(err, ErrTemplateParams).
type TemplateParamsError struct{ Reason string }

func (e *TemplateParamsError) Error() string        { return ErrTemplateParams.Error() + ": " + e.Reason }
func (e *TemplateParamsError) Is(target error) bool { return target == ErrTemplateParams }

// maxParamSpaces: Meta rejects a template parameter with more than four
// consecutive spaces (error 132018), as it does a newline or a tab.
const maxParamSpaces = 4

// InboxTemplateShape reports whether t's shape can be sent from a chat, whatever
// its review state: an owner template (never a platform pack row, whose keys the
// scheduler owns), not authentication, filled by body values alone
// (ParameterFree), and with only link or call buttons (inboxButtonType). A
// quick-reply button is refused: the send sets no payload, so the tap could not
// be told apart from typed text.
func InboxTemplateShape(t Template) bool {
	if t.Source == SourcePetPack || IsPlatformName(t.Name) || IsPlatformName(t.MetaName()) {
		return false
	}
	if t.Category == CategoryAuthentication || !t.ParameterFree() {
		return false
	}
	for _, b := range t.Buttons {
		if !inboxButtonType(b.Type) {
			return false
		}
	}
	return true
}

// inboxButtonType is the allow-list of button types a chat send carries: a
// static link (ParameterFree refuses a dynamic one) or a call button. Anything
// else, including Meta's upper-case "QUICK_REPLY" or a type added later, is
// refused.
func inboxButtonType(typ string) bool {
	return typ == ButtonURL || typ == ButtonPhone
}

// InboxSendable reports whether t may be sent from a chat now: approved by Meta
// and of a sendable shape.
func InboxSendable(t Template) bool {
	return t.MetaStatus == TemplateApproved && InboxTemplateShape(t)
}

// invisibleRune reports the characters a value may not carry: control
// characters (NUL, tab, newline, next-line, DEL …), format characters (category
// Cf: zero-width marks, bidi controls, BOM, soft hyphen …) and the line and
// paragraph separators. They hide or reorder text in the customer's chat, or
// break the send.
func invisibleRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// checkParam returns why one trimmed value is refused ("" = fine).
func checkParam(p string, n int) string {
	if p == "" {
		return fmt.Sprintf("fill in value {{%d}}", n)
	}
	if strings.IndexFunc(p, invisibleRune) >= 0 {
		return fmt.Sprintf("value {{%d}} can't contain line breaks, tabs or hidden characters", n)
	}
	if templateVarRe.MatchString(p) {
		return fmt.Sprintf("value {{%d}} can't contain {{…}}", n)
	}
	run := 0
	for _, r := range p {
		if !unicode.IsSpace(r) {
			run = 0
			continue
		}
		if run++; run > maxParamSpaces {
			return fmt.Sprintf("value {{%d}} has too many spaces in a row", n)
		}
	}
	return ""
}

// CheckTemplateParams validates the owner's values for t's body variables and
// returns them trimmed: one value per variable, each passing checkParam, and the
// substituted body within MaxBodyText.
func CheckTemplateParams(t Template, params []string) ([]string, error) {
	want := TemplateVariableCount(t.Body)
	if len(params) != want {
		return nil, &TemplateParamsError{fmt.Sprintf("this template needs %d value(s), got %d", want, len(params))}
	}
	out := make([]string, len(params))
	for i, p := range params {
		out[i] = strings.TrimSpace(p)
		if reason := checkParam(out[i], i+1); reason != "" {
			return nil, &TemplateParamsError{reason}
		}
	}
	if utf8.RuneCountInString(fillVars(t.Body, out)) > MaxBodyText {
		return nil, &TemplateParamsError{fmt.Sprintf("the message is too long — keep it under %d characters", MaxBodyText)}
	}
	return out, nil
}
