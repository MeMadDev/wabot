// Package ids validates identifiers before they reach the database. Leaf package.
package ids

// ValidUUID reports whether s is a canonical 8-4-4-4-12 hex UUID (the form Postgres
// prints). It lets callers reject a malformed id *before* hitting the DB, so a bad
// param yields a clean answer instead of a Postgres 22P02 surfacing as a 500. We hand-roll it (no google/uuid dependency in this codebase).
func ValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			isHex := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}
