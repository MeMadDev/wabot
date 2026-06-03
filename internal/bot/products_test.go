package bot

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/outbound"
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

func TestSendableImageURL(t *testing.T) {
	cases := map[string]bool{
		"https://cdn.shop.com/saree.jpg":       true,
		"https://cdn.shop.com/saree.jpeg":      true,
		"https://cdn.shop.com/a/b/photo.PNG":   true,
		"https://cdn.shop.com/saree.jpg?w=800": true,  // query string ignored
		"https://cdn.shop.com/saree.webp":      false, // WhatsApp rejects webp
		"https://cdn.shop.com/saree.avif":      false,
		"https://cdn.shop.com/image/123":       false, // no extension → unsendable
		"http://cdn.shop.com/saree.jpg":        false, // not https
		"":                                     false,
	}
	for in, want := range cases {
		if got := sendableImageURL(in); got != want {
			t.Errorf("sendableImageURL(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestBuildProductCard_FallsBackToTextForUnsupportedImage(t *testing.T) {
	// webp image → text card (still carries name/price/desc/buy link)
	card := buildProductCard(Product{Name: "Gulaabo", Price: "Rs. 1,999", Description: "Best seller", BuyURL: "https://shop/x", ImageURL: "https://cdn/saree.webp"})
	if card.Type != outbound.TypeText {
		t.Fatalf("webp image should fall back to text, got %s", card.Type)
	}
	if !strings.Contains(card.Body, "Gulaabo") || !strings.Contains(card.Body, "Rs. 1,999") {
		t.Errorf("text card missing details: %q", card.Body)
	}
	// jpg image → image card
	img := buildProductCard(Product{Name: "Gulaabo", ImageURL: "https://cdn/saree.jpg"})
	if img.Type != outbound.TypeImage {
		t.Fatalf("jpg image should be an image card, got %s", img.Type)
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
