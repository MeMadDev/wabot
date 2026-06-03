package bot

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestProductInstructions_IncludesDescriptionForRecommendations(t *testing.T) {
	prods := []Product{
		{Name: "Hydra Serum", Price: "₹1,799", Category: "Skincare", Description: "Lightweight\nhyaluronic serum for dry, dull skin.", Active: true},
		{Name: "Matte Sunscreen", Price: "₹899", Active: true},
		{Name: "Discontinued", Description: "should not appear", Active: false},
	}
	got := productInstructions(prods)

	if got == "" {
		t.Fatal("expected catalogue instructions, got empty")
	}
	// Description must reach the model (collapsed to one line) so it can recommend.
	if !strings.Contains(got, "Hydra Serum (₹1,799) [Skincare]: Lightweight hyaluronic serum for dry, dull skin.") {
		t.Errorf("description not included on one line:\n%s", got)
	}
	// Items without a description still render.
	if !strings.Contains(got, "- Matte Sunscreen (₹899)") {
		t.Errorf("plain item missing:\n%s", got)
	}
	// Inactive items are excluded.
	if strings.Contains(got, "Discontinued") {
		t.Errorf("inactive product should be excluded:\n%s", got)
	}
	// The prompt should steer the AI to use descriptions for recommendations.
	if !strings.Contains(got, "description to recommend") {
		t.Errorf("recommendation guidance missing:\n%s", got)
	}
}

func TestProductInstructions_EmptyWhenNoActive(t *testing.T) {
	if got := productInstructions([]Product{{Name: "x", Active: false}}); got != "" {
		t.Errorf("expected empty for no active products, got %q", got)
	}
}

func TestTruncate_DoesNotSplitRunes(t *testing.T) {
	// "₹" is 3 bytes; cutting at 2 bytes must not emit an invalid fragment.
	s := "₹999 premium"
	for max := 0; max <= len(s); max++ {
		got := truncate(s, max)
		if !utf8.ValidString(got) {
			t.Fatalf("truncate(%q, %d) = %q is not valid UTF-8", s, max, got)
		}
		if len(got) > max {
			t.Fatalf("truncate(%q, %d) = %q exceeds max bytes", s, max, got)
		}
	}
}
