package marketing

import (
	"context"
	"strings"
)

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

// startKeywords is the curated set of WHOLE-message re-subscribe phrases: the
// customer's own way back after a STOP. Matched exactly like stopKeywords. It
// only acts when that number's mode holds a STOP for the sender, so a first
// "start" from a new customer is answered normally.
var startKeywords = map[string]bool{
	// English
	"start":     true,
	"subscribe": true,
	"unstop":    true,
	"opt in":    true,
	"optin":     true,
	// Hindi / Hinglish
	"shuru karo": true,
	"chalu karo": true,
}

// IsStartKeyword reports whether the whole message is a re-subscribe request
// (same normalisation as IsStopKeyword).
func IsStartKeyword(body string) bool {
	return startKeywords[normalizeKeyword(body)]
}

// Per-mode opt-out sources (contact_opt_outs.source).
const (
	OptOutSourceStopKeyword  = "stop_keyword"  // the customer typed STOP to that mode's number
	OptOutSourceLegacySplit  = "legacy_split"  // staff re-subscribed one mode of an all-mode opt-out
	OptOutSourceStartKeyword = "start_keyword" // the customer texted START to that mode's number (audit only)
)

// OptOutStore is the narrow persistence seam the inbound STOP / START handler
// needs (bot.PostgresStore implements it). A WhatsApp opt-out is per mode
// (vertical: "" = Products, "pet_shop" = Pets): a STOP to one mode's number
// stops only that mode. The legacy all-mode flag (marketing_contacts opted_out,
// written before migration 0062) still blocks every mode and is never cleared
// here. Kept separate so the Processor can take it nil-safe (file mode skips
// opt-out handling). Phone must be normalized by the caller (NormalizePhone).
type OptOutStore interface {
	// OptedOutOfMode reports whether the phone is opted out of the mode: the
	// legacy all-mode flag, or a STOP on record for that mode.
	OptedOutOfMode(ctx context.Context, wsID, vertical, phone string) (bool, error)
	// RecordModeOptOut stores a STOP for (workspace, mode, phone); botID is the
	// number that received it ("" = none). inserted=false when already on record.
	RecordModeOptOut(ctx context.Context, wsID, vertical, phone, botID string) (inserted bool, err error)
	// ClearModeOptOut removes the mode's STOP for the phone (the customer's own
	// START). removed=false when there was none. Never touches the legacy flag.
	ClearModeOptOut(ctx context.Context, wsID, vertical, phone, botID string) (removed bool, err error)
}
