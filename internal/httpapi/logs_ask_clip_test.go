package httpapi

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The admin logs assistant's prompt context and question caps cut on a
// character: a Hindi question or answer must not send invalid UTF-8 to the LLM.
func TestLogsAskClipCutsOnCharacter(t *testing.T) {
	pad := strings.Repeat("q", 199)
	if got := clip(pad+"₹ kitna", 200); got != pad+"…" || !utf8.ValidString(got) {
		t.Fatalf("got %q", got[len(got)-6:])
	}
	if got := clip("  "+strings.Repeat("z", 210)+"  ", 200); got != strings.Repeat("z", 200)+"…" {
		t.Fatalf("ASCII clip changed: %d bytes", len(got))
	}
	if got := clip(" short ", 200); got != "short" {
		t.Fatalf("short = %q", got)
	}
}
