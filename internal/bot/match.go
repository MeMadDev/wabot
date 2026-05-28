package bot

import (
	"regexp"
	"strings"
)

// MatchTemplate returns the best-matching template for an inbound message, or
// (nil, false) if none match. When several templates match, the one with the
// highest Priority wins (ties resolved by declaration order).
func (b *Bot) MatchTemplate(message string) (*Template, bool) {
	norm := strings.TrimSpace(strings.ToLower(message))

	var best *Template
	for i := range b.Templates {
		t := &b.Templates[i]
		if !templateMatches(t, message, norm) {
			continue
		}
		if best == nil || t.Priority > best.Priority {
			best = t
		}
	}
	if best == nil {
		return nil, false
	}
	return best, true
}

func templateMatches(t *Template, raw, norm string) bool {
	switch t.Trigger {
	case TriggerExact:
		return norm == strings.TrimSpace(strings.ToLower(t.Pattern))
	case TriggerKeyword:
		return containsWord(norm, strings.ToLower(t.Pattern))
	case TriggerRegex:
		re, err := regexp.Compile(t.Pattern)
		if err != nil {
			return false // invalid pattern never matches
		}
		return re.MatchString(raw)
	default:
		return false
	}
}

// containsWord reports whether keyword appears in text as a whole word, so
// "hi" doesn't match "this".
func containsWord(text, keyword string) bool {
	if keyword == "" {
		return false
	}
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	for _, f := range fields {
		if f == keyword {
			return true
		}
	}
	return false
}
