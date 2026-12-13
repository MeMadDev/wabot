package assistant

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

// A tool result in Hindi longer than MaxToolResult is cut on a character, so
// the model gets valid text; ASCII results are cut at the same byte as before.
func TestRunToolCutsOnCharacter(t *testing.T) {
	run := func(v any) string {
		return runTool(context.Background(), Tool{Name: "t", Run: func(context.Context) (any, error) { return v, nil }})
	}
	// JSON adds one opening quote, so a pad of MaxToolResult-2 puts "न" across the cap.
	got := run(strings.Repeat("a", MaxToolResult-2) + "नमस्ते")
	if !utf8.ValidString(got) || !strings.HasSuffix(got, `"`+strings.Repeat("a", MaxToolResult-2)+"…(truncated)") {
		t.Fatalf("Hindi result: valid=%v tail=%q", utf8.ValidString(got), got[len(got)-20:])
	}
	ascii := run(strings.Repeat("b", MaxToolResult+50))
	if want := `"` + strings.Repeat("b", MaxToolResult-1) + "…(truncated)"; ascii != want {
		t.Fatalf("ASCII result changed: %d bytes", len(ascii))
	}
}
