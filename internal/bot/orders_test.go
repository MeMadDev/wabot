package bot

import "testing"

func TestPriceToPaise(t *testing.T) {
	cases := map[string]int64{
		"₹1,799":    179900,
		"₹500":      50000,
		"From ₹500": 50000,
		"1299":      129900,
		"₹99.50":    9950,
		"":          0,
		"call us":   0,
		"₹1,00,000": 10000000, // Indian grouping
	}
	for in, want := range cases {
		if got := PriceToPaise(in); got != want {
			t.Errorf("PriceToPaise(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestNormalizeKind(t *testing.T) {
	if NormalizeKind("service") != "service" {
		t.Error("service should pass through")
	}
	for _, k := range []string{"", "product", "garbage"} {
		if NormalizeKind(k) != "product" {
			t.Errorf("NormalizeKind(%q) should default to product", k)
		}
	}
}

func TestValidOrderStatus(t *testing.T) {
	if !ValidOrderStatus("shipped") {
		t.Error("shipped should be valid")
	}
	if ValidOrderStatus("teleported") {
		t.Error("teleported should be invalid")
	}
}
