package marketing

import "strings"

// stopKeywords is the curated set of WHOLE-message opt-out phrases (English +
// Hindi/Hinglish) that flip a contact to opted_out. It is matched against the
// trimmed, lower-cased, whitespace-normalised whole message — never a substring —
// so a message like "please don't stop the order" does NOT opt anyone out.
var stopKeywords = map[string]bool{
	// English
	"stop":        true,
	"unsubscribe": true,
	"cancel":      true,
	"opt out":     true,
	"optout":      true,
	"remove me":   true,
	// Hindi / Hinglish
	"band karo":         true,
	"band":              true,
	"hatao":             true,
	"mujhe hatao":       true,
	"rok do":            true,
	"mat bhejo":         true,
	"message mat bhejo": true,
	"unsubscribe karo":  true,
	"nahi chahiye":      true,
}

// IsStopKeyword reports whether the whole message is an opt-out request. The body
// is lower-cased, trimmed, and internal whitespace runs are collapsed to a single
// space before an EXACT (never substring) match against the curated set.
func IsStopKeyword(body string) bool {
	return stopKeywords[normalizeKeyword(body)]
}

// normalizeKeyword lower-cases and collapses all whitespace (leading, trailing,
// and internal runs) to single spaces, so "  STOP " and "band   karo" reduce to
// their canonical keyword form.
func normalizeKeyword(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// OptOutStore is the narrow persistence seam the inbound STOP handler needs: read
// a contact's current opt-in status and record an opt-out. It is a strict subset
// of the contact store (bot.PostgresStore implements it), kept separate so the
// Processor can take it nil-safe — file/dev mode has no store and simply skips
// opt-out handling. All methods are workspace-scoped; phone must be normalized by
// the caller (NormalizePhone).
type OptOutStore interface {
	// MarketingOptInStatus returns the contact's current opt-in status and whether
	// a row exists for (wsID, phone). A missing row is ("", false, nil), not an error.
	MarketingOptInStatus(wsID, phone string) (status string, exists bool, err error)
	// SetMarketingOptOut upserts the contact to opted_out (opt_in_source='whatsapp'),
	// creating the row when the number never opted in so a first-contact STOP still
	// suppresses future marketing.
	SetMarketingOptOut(wsID, phone, name string) error
}
