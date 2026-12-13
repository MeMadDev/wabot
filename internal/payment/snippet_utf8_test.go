package payment

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A Razorpay error body with ₹ across the snippet cap stays valid UTF-8 (it
// ends up in our logs, which Postgres stores); ASCII bodies cut as before.
func TestSnippetCutsOnCharacter(t *testing.T) {
	pad := strings.Repeat("a", maxErrSnippetBytes-1)
	if got := snippet([]byte(pad + "₹500 failed")); got != pad || !utf8.ValidString(got) {
		t.Fatalf("got %d bytes %q, want the prefix before ₹", len(got), got[len(got)-3:])
	}
	ascii := strings.Repeat("e", maxErrSnippetBytes+5)
	if got := snippet([]byte(ascii)); got != ascii[:maxErrSnippetBytes] {
		t.Fatalf("ASCII snippet changed: %d bytes", len(got))
	}
	if got := snippet([]byte("short")); got != "short" {
		t.Fatalf("short body changed: %q", got)
	}
}
