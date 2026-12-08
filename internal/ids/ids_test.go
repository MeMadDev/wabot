package ids

import "testing"

func TestValidUUID(t *testing.T) {
	good := []string{
		"00000000-0000-0000-0000-000000000000",
		"9a1345fa-1234-4abc-89ef-0123456789ab",
		"9A1345FA-1234-4ABC-89EF-0123456789AB", // uppercase hex accepted
	}
	for _, s := range good {
		if !ValidUUID(s) {
			t.Errorf("ValidUUID(%q) = false, want true", s)
		}
	}
	bad := []string{
		"",
		"not-a-uuid",
		"9a1345fa",                              // too short
		"9a1345fa-1234-4abc-89ef-0123456789ab1", // too long
		"9a1345fa01234X4abcX89efX0123456789ab",  // wrong separators
		"9a1345fa-1234-4abc-89ef-0123456789ag",  // non-hex char 'g'
		"DROP TABLE developments; --",           // injection-shaped garbage
	}
	for _, s := range bad {
		if ValidUUID(s) {
			t.Errorf("ValidUUID(%q) = true, want false", s)
		}
	}
}
