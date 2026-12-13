package bot

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/langdetect"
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

func TestHTTPSImageURL(t *testing.T) {
	cases := map[string]bool{
		"https://cdn.shop.com/saree.jpg":  true,
		"https://cdn.shop.com/saree.webp": true,  // kept as image so the test chat shows it
		"https://cdn.shop.com/image/123":  true,  // no extension still ok for the browser
		"http://cdn.shop.com/saree.jpg":   false, // not https (mixed content)
		"":                                false,
		"not a url":                       false,
	}
	for in, want := range cases {
		if got := httpsImageURL(in); got != want {
			t.Errorf("httpsImageURL(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestBuildProductCard_ImageForHTTPSElseText(t *testing.T) {
	// Any https image → image card (renders in the test chat; WhatsApp send
	// uploads it / falls back to text there).
	img := buildProductCard(Product{Name: "Gulaabo", ImageURL: "https://cdn/saree.webp"}, langdetect.English)
	if img.Type != outbound.TypeImage {
		t.Fatalf("https image should be an image card, got %s", img.Type)
	}
	// No usable image → text card carrying the details.
	card := buildProductCard(Product{Name: "Gulaabo", Price: "Rs. 1,999", Description: "Best seller", BuyURL: "https://shop/x"}, langdetect.English)
	if card.Type != outbound.TypeText {
		t.Fatalf("missing image should be a text card, got %s", card.Type)
	}
	if !strings.Contains(card.Body, "Gulaabo") || !strings.Contains(card.Body, "Rs. 1,999") {
		t.Errorf("text card missing details: %q", card.Body)
	}
}

// A description and seller note with ₹ across their byte caps reach the prompt
// as valid UTF-8, cut before the split character.
func TestProductInstructions_CapsOnCharacter(t *testing.T) {
	desc := strings.Repeat("d", 199) + "₹999 premium"
	notes := strings.Repeat("n", 299) + "₹50 off"
	got := productInstructions([]Product{{Name: "Kurta", Description: desc, AINotes: notes, Active: true}})
	if !utf8.ValidString(got) {
		t.Fatalf("prompt is not valid UTF-8:\n%q", got)
	}
	if !strings.Contains(got, ": "+strings.Repeat("d", 199)+" (SELLER NOTE: "+strings.Repeat("n", 299)+")") {
		t.Fatalf("caps not cut before ₹:\n%s", got)
	}
}
