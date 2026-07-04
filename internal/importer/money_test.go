package importer

import "testing"

// Money parsing is the corruption-risk path (research §7 risk 2): a silent
// misparse poisons a whole catalogue. Cases mirror the empirically observed
// formats: Shopify "135.00", boAt OG "5,499.00", Dukaan "249", plus ₹/Rs noise.
func TestParseMoney(t *testing.T) {
	cases := []struct {
		in    string
		want  int64
		valid bool
	}{
		{"135.00", 13500, true},
		{"5,499.00", 549900, true},
		{"₹249", 24900, true},
		{"249", 24900, true},
		{"Rs. 1,299", 129900, true},         // the "Rs." dot must not read as a decimal point
		{"INR 1,79,900.50", 17990050, true}, // Indian grouping + paise
		{"249.5", 24950, true},              // one decimal = 50 paise, not 5
		{"1299/-", 129900, true},            // trailing noise ends the number
		{"$5.99", 599, true},                // symbol stripped; CURRENCY is gated separately
		{"0.00", 0, true},
		{"", 0, false},
		{"free", 0, false},
		{"-135", 0, false},        // negative prices rejected
		{"₹-135", 0, false},       // negative after symbol rejected
		{"135.001", 0, false},     // >2 decimals rejected
		{"99999999999", 0, false}, // out of range (> ₹10 crore)
	}
	for _, c := range cases {
		got, err := ParseMoney(c.in)
		if c.valid && err != nil {
			t.Errorf("ParseMoney(%q) unexpected error: %v", c.in, err)
			continue
		}
		if !c.valid {
			if err == nil {
				t.Errorf("ParseMoney(%q) = %d, want error", c.in, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("ParseMoney(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// The second-dot case is load-bearing enough to pin exactly: "1.2.3" parses the
// leading "1.2" (stop-at-first-non-numeric rule), it does NOT error.
func TestParseMoneyStopsAtSecondDot(t *testing.T) {
	got, err := ParseMoney("1.2.3")
	if err != nil {
		t.Fatalf("ParseMoney(1.2.3): %v", err)
	}
	if got != 120 {
		t.Fatalf("ParseMoney(1.2.3) = %d, want 120 (₹1.20)", got)
	}
}

// FormatINR must match the existing catalogue display convention ("₹1,799",
// Indian grouping) and keep paise only when non-zero.
func TestFormatINR(t *testing.T) {
	cases := []struct {
		paise int64
		want  string
	}{
		{179900, "₹1,799"},
		{13500, "₹135"},
		{24950, "₹249.50"},
		{549900, "₹5,499"},
		{123456789, "₹12,34,567.89"}, // Indian grouping: 3 then 2s
		{100, "₹1"},
		{99, "₹0.99"},
		{0, ""},
		{-500, ""},
	}
	for _, c := range cases {
		if got := FormatINR(c.paise); got != c.want {
			t.Errorf("FormatINR(%d) = %q, want %q", c.paise, got, c.want)
		}
	}
}

// Round-trip: what the importer parses and the store formats must re-parse to
// the same paise (no drift between the two halves of the money convention).
func TestMoneyRoundTrip(t *testing.T) {
	for _, paise := range []int64{100, 13500, 24950, 179900, 549900, 17990050} {
		s := FormatINR(paise)
		got, err := ParseMoney(s)
		if err != nil {
			t.Fatalf("ParseMoney(FormatINR(%d)=%q): %v", paise, s, err)
		}
		if got != paise {
			t.Errorf("round trip %d → %q → %d", paise, s, got)
		}
	}
}
