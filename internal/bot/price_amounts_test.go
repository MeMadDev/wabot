package bot

import (
	"fmt"
	"testing"
)

// quantities is countQuantities on a raw text (its amounts blanked first).
func quantities(text string) []int64 {
	text = normaliseAmounts(text)
	return countQuantities(blankAmounts(text, quotedAmounts(text)))
}

// Shorthand reads as its real value, never as rupees (₹3.5k was ₹3.50).
func TestQuotedAmounts_Shorthand(t *testing.T) {
	for in, want := range map[string]int64{"₹2 cr": 2000000000, "Rs 5 thousand": 500000, "₹1.5 crore": 1500000000, "₹3.5k": 350000, "Rs 1.2 lakh": 12000000, "₹2 lacs": 20000000, "₹१२००": 120000, "₹500 kg": 50000} {
		got := quotedAmounts(in)
		if len(got) != 1 || got[0].paise != want {
			t.Errorf("quotedAmounts(%q) = %+v, want %d paise", in, got, want)
		}
	}
}

func TestQuantities(t *testing.T) {
	got := quantities("2 rooms for 3 nights, ₹4,500 each, call 9876543210, x4, 1.2kg, 2,000 msgs, 10% 20% 30% off")
	if want := "[2 3 4 6 8 9 12 16]"; fmt.Sprint(got) != want {
		t.Errorf("quantities = %v, want %s", got, want)
	}
	// a pack size in a named item's name is not a quantity; "so 5 kg" is
	items := []Product{{Name: "Royal Canin Mini Adult 2kg"}, {Name: "India Gate Basmati 5 kg"}}
	for in, want := range map[string]string{
		"Royal Canin Mini Adult 2kg ka rate?":         "[]",
		"Royal Canin 2kg, 3 packet":                   "[3 9]",
		"India Gate Basmati 5 kg is ₹120/kg, so 5 kg": "[5 25]",
		"Basmati 5 kg?":                               "[]",
	} {
		if got := fmt.Sprint(quantities(newPriceGuard(items, nil).nameNumbers(in, items))); got != want {
			t.Errorf("quantities(nameNumbers(%q)) = %s, want %s", in, got, want)
		}
	}
}
