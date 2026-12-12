package bot

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Reading rupee amounts and quantities out of free text, for the price guard
// (price_guard.go). Pure code, zero tokens.

const (
	// maxQuantity bounds a quantity read from the conversation ("24 pouches",
	// "2 rooms × 3 nights"), so a pin code or phone number is never a multiplier.
	maxQuantity = 1000
	// maxBaseQuantities caps the numbers read from a conversation (the first
	// ones, in order) before their pairwise products, so a message full of
	// numbers cannot blow up the guard's work.
	maxBaseQuantities = 10
	// approxShare is how far a shorthand amount ("about ₹3.5k") may sit from an
	// allowed one, in percent.
	approxShare = 3
	// roundingPaise is the rounding slack for a share or a per-unit split (₹1).
	roundingPaise = 100
)

const amountNum = `[0-9][0-9,]*(?:\.[0-9]{1,2})?`

var (
	// rupeeAmountRE finds a currency-tagged amount: "₹1,850", "₨999", "Rs. 999",
	// "INR 430", "₹3.5k", "₹1.2 lakh", "₹2 cr" (groups 1-2, the units ParsePricePaise reads) or "1850/-", "500 rupees",
	// "999 INR", "500 रुपये" (group 3). Untagged numbers (4kg, 9876543210, 10 am,
	// 2 packs) are never read as amounts. Matched on normaliseAmounts output.
	rupeeAmountRE = regexp.MustCompile(`(?i)(?:₹|₨|\brs\.?|\binr)\s*(` + amountNum + `)(?:\s*(k|thousand|lakhs?|lacs?|cr|crores?)\b)?` +
		`|\b(` + amountNum + `)\s*(?:/-|(?:rupees?|rupaye|rupay|rs|inr)\b|रुपये|रुपए)`)
	// bareNumberRE finds any number ("Deluxe room 3500", "24 pouches").
	bareNumberRE = regexp.MustCompile(amountNum)
	// percentRE finds a whole percentage the text states ("30%", "50 %").
	percentRE = regexp.MustCompile(`\b([0-9]{1,2})\s*%`)
	// perUnitRE: what follows an amount that is a per-unit split ("₹862.50 per
	// kg"), never a split over time ("₹500/month": an EMI the shop never offered).
	perUnitRE   = regexp.MustCompile(`(?i)^\s*(?:/|per\b|each\b|प्रति)`)
	perPeriodRE = regexp.MustCompile(`(?i)^\s*(?:/|per\b|प्रति)\s*(?:months?|mo\b|mahin[ae]|year|yr|week|day|din|emi|installment)`)

	// amountSpaces folds Devanagari digits to ASCII and no-break / thin spaces to
	// a plain space, so "₹१,८५०" and "₹ 999" read like "₹1,850" and "₹ 999".
	amountSpaces = strings.NewReplacer(
		"०", "0", "१", "1", "२", "2", "३", "3", "४", "4", "५", "5", "६", "6", "७", "7", "८", "8", "९", "9",
		"\u00a0", " ", "\u202f", " ", "\u2009", " ")
)

func normaliseAmounts(s string) string { return amountSpaces.Replace(s) }

// amountPaise reads "1,850" / "999.50" as paise; commas are grouping only.
func amountPaise(s string) (int64, bool) { return amountTimes(s, 1) }

// amountTimes reads a matched number ("1,850", "3.5") times a unit multiplier.
func amountTimes(s string, mult int64) (int64, bool) {
	whole, frac, _ := strings.Cut(strings.Trim(s, "."), ".")
	return toPaise(whole, frac, mult)
}

// quotedAmount is one tagged amount as written ("₹999") and its value. approx
// marks a k / lakh shorthand ("about ₹3.5k"), a rounded figure; after is the
// text that follows it (for "per kg").
type quotedAmount struct {
	text       string
	paise      int64
	approx     bool
	after      string
	start, end int // byte span in normaliseAmounts(text)
}

// quotedAmounts lists the tagged amounts in text, after normaliseAmounts.
func quotedAmounts(text string) []quotedAmount {
	text = normaliseAmounts(text)
	var out []quotedAmount
	for _, m := range rupeeAmountRE.FindAllStringSubmatchIndex(text, -1) {
		num, unit := sub(text, m, 1), strings.ToLower(sub(text, m, 2))
		if num == "" {
			num = sub(text, m, 3)
		}
		v, ok := amountTimes(num, priceMultipliers[unit])
		if !ok {
			continue
		}
		out = append(out, quotedAmount{text: strings.TrimRight(strings.TrimSpace(text[m[0]:m[1]]), ","),
			paise: v, approx: unit != "", after: text[m[1]:], start: m[0], end: m[1]})
	}
	return out
}

func sub(s string, m []int, i int) string {
	if m[2*i] < 0 {
		return ""
	}
	return s[m[2*i]:m[2*i+1]]
}

// blankAmounts replaces each of text's amounts (found in this same text) by a
// space.
func blankAmounts(text string, amounts []quotedAmount) string {
	var b strings.Builder
	last := 0
	for _, a := range amounts {
		b.WriteString(text[last:a.start])
		b.WriteByte(' ')
		last = a.end
	}
	b.WriteString(text[last:])
	return b.String()
}

// countQuantities lists the first maxBaseQuantities whole numbers
// 2..maxQuantity a text states (its amounts already blanked: blankAmounts) and
// outside percentages ("24 pouches", "2 rooms", "x4"; never the "10" of
// "10%"), plus the product of any two ("2 rooms × 3 nights" = 6), each once.
func countQuantities(text string) []int64 {
	text = percentRE.ReplaceAllString(text, " ")
	seen := map[int64]bool{}
	var base []int64
	for _, n := range bareNumberRE.FindAllString(text, -1) {
		if strings.Contains(n, ".") {
			continue
		}
		v, err := strconv.ParseInt(strings.ReplaceAll(n, ",", ""), 10, 64)
		if err == nil && v >= 2 && v <= maxQuantity && !seen[v] {
			seen[v] = true
			base = append(base, v)
			if len(base) == maxBaseQuantities {
				break
			}
		}
	}
	out := append([]int64(nil), base...)
	for i, a := range base {
		for _, b := range base[i:] {
			if p := a * b; p <= maxQuantity && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// percents lists the whole percentages the text states, each once.
func percents(text string) []int64 {
	var out []int64
	for _, m := range percentRE.FindAllStringSubmatch(normaliseAmounts(text), -1) {
		if v, err := strconv.ParseInt(m[1], 10, 64); err == nil && v > 0 && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func near(a, b, slack int64) bool { return a-b <= slack && b-a <= slack }

// nameNumbers removes from text the pack sizes that belong to the items' own
// names when written after one of the name's words ("Royal Canin Mini Adult
// 2kg", "canin 2kg", "Basmati 5 kg"), so a pack size is never read as a
// quantity; "so 5 kg" stays a quantity. Each item's pattern is compiled once
// per guard.
func (g *priceGuard) nameNumbers(text string, items []Product) string {
	g.build()
	text = normaliseAmounts(text)
	for _, p := range items {
		re, ok := g.sizeRE[p.Name]
		if !ok {
			re = packSizeRE(p.Name)
			g.sizeRE[p.Name] = re
		}
		if re != nil {
			text = re.ReplaceAllString(text, "$1 ")
		}
	}
	return text
}

// packSizeRE matches a name word followed by one of the name's pack sizes;
// nil when the name has no word or no size.
func packSizeRE(name string) *regexp.Regexp {
	var words, sizes []string
	toks := strings.Fields(strings.ToLower(name))
	for i, tok := range toks {
		switch {
		case !strings.ContainsAny(tok, "0123456789"):
			if w := strings.Trim(tok, "()-,"); len(w) >= 2 {
				words = append(words, regexp.QuoteMeta(w))
			}
		case i+1 < len(toks) && strings.Trim(tok, "0123456789.,") == "":
			sizes = append(sizes, regexp.QuoteMeta(tok)+`\s*`+regexp.QuoteMeta(toks[i+1])) // "5 kg"
		default:
			sizes = append(sizes, regexp.QuoteMeta(tok))
		}
	}
	if len(words) == 0 || len(sizes) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)\b(` + strings.Join(words, "|") + `)\s+(?:` + strings.Join(sizes, "|") + `)`)
}
