package obs

import "testing"

// One masker, three formats: logs, owner-facing text, and in-place redaction.
func TestMaskPhone(t *testing.T) {
	for _, c := range []struct {
		in    string
		style PhoneStyle
		want  string
	}{
		{"+91 98765 43210", PhoneLog, "…3210"},
		{"919876543210", PhoneLog, "…3210"},
		{"12", PhoneLog, "…"},
		{"", PhoneLog, "…"},
		{"+91 98765 43210", PhoneOwner, "•••• 3210"},
		{"web:abc", PhoneOwner, "customer"},
		{"+91 98765 43210", PhoneInPlace, "+** ***** *3210"},
		{"9876543210", PhoneInPlace, "******3210"},
	} {
		if got := MaskPhone(c.in, c.style); got != c.want {
			t.Errorf("MaskPhone(%q, %d) = %q, want %q", c.in, c.style, got, c.want)
		}
	}
}
