package importer

import (
	"fmt"
	"strings"
)

// Money handling is DETERMINISTIC code, never AI (research §5: "anything numeric
// is code"). Source prices arrive as strings — "135.00", "5,499.00", "₹249",
// "Rs. 1,299" — and are parsed to integer paise. Display text (products.price is
// a display string, e.g. "₹1,799") is formatted from paise ONLY at write time.

// maxRupees bounds a parsed price (₹10 crore) — anything above is a parse error,
// not a real SMB price. Guards int64 math and absurd source data.
const maxRupees = 100_000_000

// ParseMoney converts a source price string to integer paise.
// Rules: the first digit starts the number; commas are thousands separators and
// are dropped; one '.' starts the decimal part (max 2 digits); parsing stops at
// the first character after the number that isn't a digit/comma. Currency
// symbols/words before the digits (₹, $, Rs., INR …) are ignored — the CURRENCY
// itself is detected separately and non-INR blocks the import (research §7 risk 2).
// Negatives, empty strings, and >2 decimals are errors.
func ParseMoney(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty price")
	}
	// Find the first digit; a '-' immediately before it means a negative price.
	start := -1
	for i, r := range s {
		if r >= '0' && r <= '9' {
			start = i
			break
		}
	}
	if start == -1 {
		return 0, fmt.Errorf("no digits in price %q", s)
	}
	if start > 0 && s[start-1] == '-' {
		return 0, fmt.Errorf("negative price %q", s)
	}

	var rupees, paise int64
	decimals := -1 // -1 = before the decimal point
	for _, r := range s[start:] {
		switch {
		case r >= '0' && r <= '9':
			d := int64(r - '0')
			if decimals == -1 {
				rupees = rupees*10 + d
				if rupees > maxRupees {
					return 0, fmt.Errorf("price %q out of range", s)
				}
			} else {
				if decimals >= 2 {
					return 0, fmt.Errorf("price %q has more than 2 decimal places", s)
				}
				paise = paise*10 + d
				decimals++
			}
		case r == ',' && decimals == -1:
			// thousands separator — dropped ("5,499.00")
		case r == '.' && decimals == -1:
			decimals = 0
		default:
			// End of the numeric token ("249 onwards", trailing spaces, "/-").
			return finishMoney(rupees, paise, decimals)
		}
	}
	return finishMoney(rupees, paise, decimals)
}

func finishMoney(rupees, paise int64, decimals int) (int64, error) {
	// "135.5" means 50 paise, not 5.
	if decimals == 1 {
		paise *= 10
	}
	return rupees*100 + paise, nil
}

// FormatINR renders paise as the catalogue's display convention: Indian digit
// grouping, paise shown only when non-zero (179900 → "₹1,799"; 24950 → "₹249.50").
// Zero/negative → "" (products.price allows empty = "price on request").
// This is the ONE paise→display formatter for imports; the store calls it at
// product-write time (migration 0016 money convention).
func FormatINR(paise int64) string {
	if paise <= 0 {
		return ""
	}
	rupees := paise / 100
	rem := paise % 100
	s := groupIndian(rupees)
	if rem != 0 {
		return fmt.Sprintf("₹%s.%02d", s, rem)
	}
	return "₹" + s
}

// groupIndian applies Indian digit grouping (12,34,567): last 3 digits, then 2s.
func groupIndian(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var groups []string
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	groups = append([]string{head}, groups...)
	return strings.Join(groups, ",") + "," + tail
}
