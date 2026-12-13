package website

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOwnerDescriptionCutsOnCharacter(t *testing.T) {
	pad := strings.Repeat("a", maxDescription-2)
	if got := ownerDescription(GenerateInput{Description: pad + "😀 shop"}); got != pad || !utf8.ValidString(got) {
		t.Fatalf("got %d bytes, want the %d-byte prefix before the emoji", len(got), len(pad))
	}
	ascii := strings.Repeat("d", maxDescription+9)
	if got := ownerDescription(GenerateInput{Description: ascii}); got != ascii[:maxDescription] {
		t.Fatalf("ASCII description changed: %d bytes", len(got))
	}
}
