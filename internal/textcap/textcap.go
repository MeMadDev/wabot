// Package textcap cuts text to a byte budget without splitting a UTF-8
// character, so a capped Hindi, ₹ or emoji string stays valid UTF-8 and
// Postgres (or an LLM API) accepts it. It is a leaf package (stdlib only).
//
// It caps BYTES, for storage and prompt budgets. Customer-visible labels that
// WhatsApp counts in characters use outbound.Clip instead.
package textcap

import "unicode/utf8"

// Bytes returns s cut to at most max bytes, never inside a UTF-8 character.
// A string within the budget is returned unchanged.
func Bytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 0 {
		return ""
	}
	return string(TrimPartial([]byte(s[:max])))
}

// TrimPartial drops a UTF-8 character cut short at the end of b. Bytes that
// were already invalid before the cut are left for the caller's cleaning.
func TrimPartial(b []byte) []byte {
	for i := len(b) - 1; i >= 0 && i > len(b)-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			break
		}
	}
	return b
}
