package bot

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
)

func TestCustomerPriceLabel(t *testing.T) {
	cases := []struct {
		price, unit, want string
	}{
		{"28", "", "₹28"},
		{"1850", "/ 2kg", "₹1,850 / 2kg"},
		{"1,850", "per night", "₹1,850 per night"},
		{" 125000 ", "", "₹1,25,000"},
		{"249.5", "", "₹249.50"},
		{"499/-", "", "₹499"},
		{"₹1,799", "", "₹1,799"},
		{"₹28", "/ kg", "₹28 / kg"},
		{"Rs. 1,999", "", "Rs. 1,999"},
		{"Rs 450", "", "Rs 450"},
		{"INR 300", "", "INR 300"},
		{"on request", "", "on request"},
		{"Price on request", "per session", "Price on request per session"},
		{"100-200", "", "100-200"},
		{"2 for 300", "", "2 for 300"},
		{"Free", "", "Free"},
		// Reworded: one amount, value kept.
		{"25k", "", "₹25,000"},
		{"1.5 Lakh", "per month", "₹1,50,000 per month"},
		{"1 cr", "", "₹1,00,00,000"},
		{"499 only", "", "₹499"},
		{"499 /-", "per kg", "₹499 per kg"},
		// Deliberate pass-throughs, shown bare; follow-up ticket for both forms.
		{"28/kg", "", "28/kg"},         // embedded unit: the strict parser rejects it
		{"28 per pc", "", "28 per pc"}, // embedded unit: the strict parser rejects it
		{"28 each", "", "28 each"},     // embedded unit: the strict parser rejects it
		{"0", "", "0"},                 // zero: FormatINR returns "" for it
		{"", "per kg", ""},
	}
	for _, c := range cases {
		got := Product{Price: c.price, Unit: c.unit}.customerPriceLabel()
		if got != c.want {
			t.Errorf("customerPriceLabel(%q, %q) = %q, want %q", c.price, c.unit, got, c.want)
		}
	}
}

func catalogueRowDescriptions(t *testing.T, prods []Product) map[string]string {
	t.Helper()
	m, ok := buildCataloguePage(prods, "", 0, langdetect.English)
	if !ok {
		t.Fatal("expected a catalogue page")
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("page failed Validate: %v", err)
	}
	out := map[string]string{}
	for _, s := range m.Sections {
		for _, r := range s.Rows {
			out[r.Title] = r.Description
		}
	}
	return out
}

func TestBuildCataloguePage_RowShowsRupeePrice(t *testing.T) {
	longUnit := "per pack of " + strings.Repeat("assorted treats ", 6)
	prods := []Product{
		{ID: 1, Name: "Chew stick", Price: "28", Active: true},
		{ID: 2, Name: "Dog food", Price: "1850", Unit: "/ 2kg", Active: true},
		{ID: 3, Name: "Collar", Price: "Rs. 1,999", Active: true},
		{ID: 4, Name: "Grooming", Price: "on request", Active: true},
		{ID: 5, Name: "Treat box", Price: "125000", Unit: longUnit, Active: true},
	}
	rows := catalogueRowDescriptions(t, prods)
	want := map[string]string{
		"Chew stick": "₹28",
		"Dog food":   "₹1,850 / 2kg",
		"Collar":     "Rs. 1,999",
		"Grooming":   "on request",
	}
	for name, w := range want {
		if rows[name] != w {
			t.Errorf("row %q description = %q, want %q", name, rows[name], w)
		}
	}
	long := rows["Treat box"]
	if !strings.HasPrefix(long, "₹1,25,000 per pack") {
		t.Errorf("long row lost its ₹ price: %q", long)
	}
	if n := utf8.RuneCountInString(long); n > outbound.MaxRowDesc {
		t.Errorf("long row is %d characters, max %d", n, outbound.MaxRowDesc)
	}
}

func TestBuildProductCard_ShowsRupeePrice(t *testing.T) {
	text := buildProductCard(Product{Name: "Chew stick", Price: "28", Unit: "/ pc"}, langdetect.English)
	if text.Type != outbound.TypeText || !strings.HasPrefix(text.Body, "Chew stick — ₹28 / pc") {
		t.Errorf("text card = %q", text.Body)
	}
	img := buildProductCard(Product{Name: "Dog food", Price: "1850", ImageURL: "https://cdn/x.jpg"}, langdetect.English)
	if img.Type != outbound.TypeImage || img.ImageCaption != "Dog food — ₹1,850" {
		t.Errorf("image card caption = %q", img.ImageCaption)
	}
	same := buildProductCard(Product{Name: "Serum", Price: "₹1,799"}, langdetect.English)
	if same.Body != "Serum — ₹1,799" {
		t.Errorf("a ₹ price must not be doubled: %q", same.Body)
	}
}

// The AI prompt and the price guard read PriceWithUnit, which keeps the price as
// the owner typed it; only the customer-facing label gains the ₹.
func TestPriceWithUnit_StaysRawForPromptAndGuard(t *testing.T) {
	p := Product{Name: "Chew stick", Price: "28", Unit: "per pc", Active: true}
	if got := p.PriceWithUnit(); got != "28 per pc" {
		t.Errorf("PriceWithUnit = %q, want %q", got, "28 per pc")
	}
	if got := productInstructions([]Product{p}); !strings.Contains(got, "- Chew stick (28 per pc)\n") {
		t.Errorf("prompt line changed:\n%s", got)
	}
}
