package bot

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/langdetect"
)

// Which items sit beside an amount (the clause around it), and which name
// owns a span of text.

// besideItems: the items named next to amount j of text, in its clause: the
// words between the previous amount and it ("Grooming is ₹600 and Royal Canin
// is ₹1,499": nothing, then Royal Canin), or, when the amount leads, the words
// up to the next amount ("₹1,499 mein Royal Canin"). Nil when no item is
// beside it ("Total ₹2,718"). text is already normalised (normaliseAmounts),
// as the amounts' offsets are. loose is namedIn's.
func (g *priceGuard) besideItems(text string, amounts []quotedAmount, j int) (items []Product, loose []bool) {
	items, loose, _ = g.besideSpan(text, amounts, j)
	return items, loose
}

// besideSpan is besideItems, and where the text it read ends: the amount's
// end when it read nothing after it. Words before the amount that name
// nothing ("Sir ₹1,850 Drools Chicken Adult") leave it to the words after,
// unless they are the owner's own label for it.
func (g *priceGuard) besideSpan(text string, amounts []quotedAmount, j int) (items []Product, loose []bool, end int) {
	a := amounts[j]
	lo, hi := clauseOf(text, amounts, j)
	if before := text[lo:a.start]; strings.IndexFunc(before, unicode.IsLetter) >= 0 {
		if items, loose = g.namedIn(before); len(items) > 0 {
			return items, loose, a.end
		}
		if _, anchors := g.ownerFor(a.paise, before); anchors > 0 { // labelled in the owner's words ("Grooming is ₹600 and …")
			return nil, nil, a.end
		}
	}
	if a.end < hi {
		if items, loose = g.namedIn(text[a.end:hi]); len(items) > 0 {
			return items, loose, hi
		}
	}
	return nil, nil, a.end
}

// clauseOf is amount j's clause, between its neighbour amounts.
func clauseOf(text string, amounts []quotedAmount, j int) (lo, hi int) {
	lo, hi = clauseBounds(text, amounts, amounts[j])
	if j > 0 {
		lo = max(lo, amounts[j-1].end)
	}
	if j+1 < len(amounts) {
		hi = min(hi, amounts[j+1].start)
	}
	return lo, hi
}

// clauseBounds is the clause around amount a: cut at . ! ? । ; : newline and
// ", " (cutAt).
func clauseBounds(text string, amounts []quotedAmount, a quotedAmount) (int, int) {
	lo, hi := 0, len(text)
	for i := a.start - 1; i >= 0; i-- {
		label := text[i] == ':' && strings.TrimSpace(text[i+1:a.start]) == "" // "Leash: ₹1,850": the label is the clause
		if cutAt(text, amounts, i, true) && !label {
			lo = i + 1
			break
		}
	}
	for i := a.end; i < len(text); i++ {
		if cutAt(text, amounts, i, true) {
			hi = i
			break
		}
	}
	return lo, hi
}

// sentenceStart is where amount j's sentence starts: after the last sentence
// cut before it (cutAt without commas), or after the previous amount. An
// amount under a heading line belongs to the heading too (headingAmount).
func (g *priceGuard) sentenceStart(text string, amounts []quotedAmount, j int) int {
	a, from := amounts[j], 0
	if j > 0 {
		from = amounts[j-1].end
	}
	for i := a.start - 1; i >= from; i-- {
		if !cutAt(text, amounts, i, false) {
			continue
		}
		if text[i] == '\n' && opensLine(text, a) && g.headingAmount(text, a) {
			if k := strings.LastIndexByte(text[from:i], '\n'); k >= 0 {
				return from + k + 1
			}
			return from
		}
		return i + 1
	}
	return from
}

// headingAmount: an amount that opens its line prices the line above
// ("Premium Room — 4999\n₹4,999 per night — king bed") when its own line says
// only a unit and names nothing ("Mini Puppy\n₹1,850 leash", "₹1,850 per
// leash", "₹1,850 only, leash" do). A description after a dash describes the
// heading ("— king bed").
func (g *priceGuard) headingAmount(text string, a quotedAmount) bool {
	rest := lineAfter(text, a)
	if !headingUnitRE.MatchString(rest) {
		return false
	}
	if k := headingDashRE.FindStringIndex(rest); k != nil {
		rest = rest[:k[0]]
	}
	items, _ := g.namedIn(rest)
	return len(items) == 0
}

// lineAfter is the rest of amount a's line.
func lineAfter(text string, a quotedAmount) string {
	rest := text[a.end:]
	if k := strings.IndexByte(rest, '\n'); k >= 0 {
		rest = rest[:k]
	}
	return rest
}

// opensLine: nothing but punctuation stands before amount a on its line.
func opensLine(text string, a quotedAmount) bool {
	return strings.IndexFunc(text[strings.LastIndexByte(text[:a.start], '\n')+1:a.start], unicode.IsLetter) < 0
}

// headingUnitRE: what may follow an amount under a heading: nothing, the
// sentence's end, or a unit ("per night", "/kg", "only").
var headingUnitRE = regexp.MustCompile(`(?i)^[ \t]*(?:$|[.!?;)]|/|प्रति|किलो|(?:per|each|only|onwards|nights?|months?|years?|days?|hours?|hrs?|kgs?|gms?|grams?|g|ml|ltrs?|litres?|l|pcs?|pieces?|plates?|pp|persons?)\b)`)

// headingDashRE: a spaced dash that starts the heading's description.
var headingDashRE = regexp.MustCompile(`\s[—–-]\s`)

// cutAt: text[i] ends a sentence (! ? ; । newline, and . or : before a space)
// or, with commas, a clause (", " too). Never inside an amount ("Rs. 1,499",
// "₹1.2k"), nor the dot of an abbreviation that the next word continues
// ("approx. ₹999", "St. Bernard Food"; abbreviated).
func cutAt(text string, amounts []quotedAmount, i int, commas bool) bool {
	if slices.ContainsFunc(amounts, func(q quotedAmount) bool { return i >= q.start && i < q.end }) {
		return false
	}
	spaced := i+1 == len(text) || text[i+1] == ' '
	switch text[i] {
	case '!', '?', ';', '\n':
		return true
	case ':':
		return spaced
	case ',':
		return commas && spaced
	case '.':
		amountNext := slices.ContainsFunc(amounts, func(q quotedAmount) bool { return q.start > i && q.start <= i+3 }) // "approx. Rs 999"
		return spaced && !abbreviated(text[:i], text[i+1:], amountNext)
	}
	return strings.HasPrefix(text[i:], "।")
}

// abbreviated: the dot between before and after ends an abbreviation that
// the next word continues. Any of them goes on into a number, ₹ or an amount
// (amountNext: "approx. Rs 999", "No. INR 999"); a title ("St.", "Dr.") also
// as Title Case into a capitalised name; a list word ("etc.", "e.g.") also
// into a lower-case word; "vs." always (it never ends a sentence). Otherwise
// the dot ends the sentence: "Mini Puppy etc. The leash", "sorry, no. Leash",
// "MG Road st. Leash".
func abbreviated(before, after string, amountNext bool) bool {
	w := before[strings.LastIndexAny(before, " \t\n")+1:]
	w = strings.TrimLeftFunc(w, func(r rune) bool { return !unicode.IsLetter(r) })
	next, _ := utf8.DecodeRuneInString(strings.TrimLeft(after, " \t"))
	number := unicode.IsDigit(next) || next == '₹' || amountNext
	switch abbreviations[strings.ToLower(w)] {
	case abbrNumber:
		return number
	case abbrTitle:
		first, _ := utf8.DecodeRuneInString(w)
		return unicode.IsUpper(first) && unicode.IsUpper(next) || number
	case abbrList:
		return unicode.IsLower(next) || number
	case abbrAlways:
		return true
	}
	return false
}

// abbreviation kinds: what may follow an abbreviation's dot (abbreviated).
const (
	abbrNone = iota
	abbrNumber
	abbrTitle
	abbrList
	abbrAlways
)

var abbreviations = map[string]int{
	"approx": abbrNumber, "appx": abbrNumber, "apx": abbrNumber, "no": abbrNumber, "nos": abbrNumber,
	"rs": abbrNumber, "inr": abbrNumber, "sq": abbrNumber, "ft": abbrNumber, "min": abbrNumber, "max": abbrNumber,
	"st": abbrTitle, "dr": abbrTitle,
	"etc": abbrList, "incl": abbrList, "excl": abbrList, "e.g": abbrList, "i.e": abbrList,
	"vs": abbrAlways,
}

// optionLabel is what an option's amount is labelled with: the option's own
// line (a button title, a list row), or the message body when the option
// says nothing of its own beside the amount ("₹600 book karo").
func optionLabel(text string, a quotedAmount, bodyLen int) string {
	lo := strings.LastIndexByte(text[:a.start], '\n') + 1
	hi := len(text)
	if k := strings.IndexByte(text[a.end:], '\n'); k >= 0 {
		hi = a.end + k
	}
	line := text[lo:a.start] + " " + text[a.end:hi]
	for _, w := range nameWords(strings.ToLower(line)) {
		if !optionActions[w] {
			return line
		}
	}
	return text[:bodyLen]
}

// optionActions say what to do with an option, not what it is.
var optionActions = langdetect.WordSet("book", "karo", "karein", "karen", "kare", "karna", "now", "select", "choose",
	"lijiye", "lena", "buy", "pay", "order", "confirm", "yes", "haan", "this", "wala", "wali", "wale", "only", "sirf", "abhi")

// itemsKey identifies a set of items (for caching their scope).
func itemsKey(items []Product) string {
	var b strings.Builder
	for _, p := range items {
		b.WriteString(p.Name + "\x00" + p.Price + "\x00")
	}
	return b.String()
}

// longestNames drops a whole name found only inside a longer one ("Deluxe
// Room" within "Super Deluxe Rooms"): that span names the longer item alone.
func longestNames(lower string, exact []namePick) []namePick {
	if len(exact) < 2 {
		return exact
	}
	var longer [][2]int // spans of names that hold another found name
	for _, a := range exact {
		for _, b := range exact {
			if len(b.it.lower) > len(a.it.lower) && strings.Contains(b.it.lower, a.it.lower) {
				longer = append(longer, spans(lower, b.it.lower)...)
			}
		}
	}
	if len(longer) == 0 {
		return exact
	}
	kept := exact[:0:0]
	for _, a := range exact {
		for _, sp := range spans(lower, a.it.lower) {
			if !slices.ContainsFunc(longer, func(l [2]int) bool { return l[0] <= sp[0] && sp[1] <= l[1] && l != sp }) {
				a.pos = sp[0]
				kept = append(kept, a)
				break
			}
		}
	}
	return kept
}

// spans: every place name occurs in lower as the start of a word.
func spans(lower, name string) [][2]int {
	var out [][2]int
	for at := 0; ; {
		k := strings.Index(lower[at:], name)
		if k < 0 {
			return out
		}
		if atWordStart(lower, at+k) {
			out = append(out, [2]int{at + k, at + k + len(name)})
		}
		at += k + 1
	}
}

// wordStart is where name first occurs in lower starting a word ("deluxe
// room" is not in "superdeluxe room"), or -1.
func wordStart(lower, name string) int {
	if sp := spans(lower, name); len(sp) > 0 {
		return sp[0][0]
	}
	return -1
}

func atWordStart(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return i == 0 || !isNameRune(r) && !unicode.IsDigit(r)
}
