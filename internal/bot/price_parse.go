package bot

import (
	"regexp"
	"strconv"
	"strings"
)

// Display price → paise. Two readers, on purpose:
//   - ParsePricePaise (strict): the counter bill and /api/products price_paise.
//     It accepts one unambiguous amount or nothing, so "₹25k" is never ₹25.
//   - LenientPriceToPaise: the storefront checkout's historic reader (first
//     number wins: "From ₹500" → ₹500). Kept as-is so live stores price the same.

// maxParsedPaise bounds a strict parse (₹1,000 crore) so a suffix can't overflow.
const maxParsedPaise = 1_000_000_000_000

var (
	priceDigits = regexp.MustCompile(`[0-9]+(?:\.[0-9]{1,2})?`)

	// strictPrice: optional ₹ / Rs / Rs. / INR, ONE amount (plain, Western 1,234,567
	// or Indian 12,34,567 grouping; up to 2 decimals), an optional k / lakh / cr
	// multiplier (never a bare "L": at a pet shop "5 L" is litres), an optional trailing "/-" or "only". Matched lower-cased.
	strictPrice = regexp.MustCompile(`^(?:₹|rs\.?|inr)?\s*` +
		`([0-9]{1,3}(?:,[0-9]{3})+|[0-9]{1,2}(?:,[0-9]{2})+,[0-9]{3}|[0-9]+)(?:\.([0-9]{1,2}))?` +
		`\s*(k|thousand|lakhs?|lacs?|cr|crores?)?\s*(?:/-|only)?$`)

	priceMultipliers = map[string]int64{"": 1, "k": 1_000, "thousand": 1_000,
		"lakh": 100_000, "lakhs": 100_000, "lac": 100_000, "lacs": 100_000,
		"cr": 10_000_000, "crore": 10_000_000, "crores": 10_000_000}
)

// ParsePricePaise reads a catalogue display price as paise. ok=false means no
// usable price: blank, words, several amounts ("2 for ₹300", "MRP ₹999, now
// ₹799"), a range ("₹100-200"), a 3-digit decimal ("₹1.299") or an absurd value.
// "Free" is a price of 0. "₹1,799" → 179900; "₹25k" → 2500000; "₹1.5 lakh" → 15000000.
func ParsePricePaise(display string) (paise int64, ok bool) {
	s := strings.ToLower(strings.Join(strings.Fields(display), " "))
	if s == "free" {
		return 0, true
	}
	m := strictPrice.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	mult, ok := priceMultipliers[m[3]]
	if !ok {
		return 0, false
	}
	return toPaise(m[1], m[2], mult)
}

// toPaise reads whole rupees (commas are grouping only) and up to two
// fraction digits, times mult; ok=false past maxParsedPaise.
func toPaise(whole, frac string, mult int64) (int64, bool) {
	w, err := strconv.ParseInt(strings.ReplaceAll(whole, ",", ""), 10, 64)
	if err != nil || w > maxParsedPaise/100 || mult <= 0 {
		return 0, false
	}
	f := int64(0)
	if frac != "" {
		f, _ = strconv.ParseInt((frac + "0")[:2], 10, 64)
	}
	base := w*100 + f
	if base > maxParsedPaise/mult {
		return 0, false
	}
	return base * mult, true
}

// LenientPriceToPaise extracts the FIRST number from a display price and returns
// it in paise ("₹1,799" → 179900; "From ₹500" → 50000; "" → 0). Storefront
// checkout only — it misreads "₹25k" as ₹25; new money paths use ParsePricePaise.
func LenientPriceToPaise(display string) int64 {
	m := priceDigits.FindString(strings.ReplaceAll(display, ",", ""))
	if m == "" {
		return 0
	}
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0
	}
	return int64(f*100 + 0.5)
}
