package bot

import (
	"regexp"
	"slices"
	"strings"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
)

// The price guard (D1) is the code backstop behind "the bot never invents a
// price": every rupee amount in the model's own text must be explained by the
// catalogue or the owner's words, ANCHORED to what this conversation is about.
// Zero tokens when the reply quotes no amount or only allowed ones; one
// correction call otherwise.
//
// What a reply may quote (replay of real replies + invented probes, 2026-12-12:
// free "any price × 1..20" and "any two prices summed" accepted 56-87% of
// random amounts, so the sets are now built per reply):
//   - an amount the owner wrote with a currency tag (prompt, facts,
//     templates: "Rs 600", never a bare "since 1995"), as written, but only
//     where the reply names no catalogue item next to the amount;
//   - the price, MRP or variant price of an item the conversation NAMES (full
//     name, the longest where names hold each other, two thirds of its name
//     words, or one naming word held by at most maxWordItems items and not
//     generic: price_names.go); a Devanagari word names a Devanagari catalogue
//     name as written, or the items whose words sound like it, a two-consonant
//     sound only beside a word that sounds like the same item
//     (price_translit.go);
//   - an amount next to a named item (same clause, before or after it) must
//     come from THAT item: its prices × a stated quantity, its saving, a share
//     or a per-unit split of them; a clause naming items only by one word also
//     takes the items named in full in the same message since the previous
//     amount, never the conversation's;
//   - price × quantity only for a quantity the conversation states ("24
//     pouches", "2 rooms × 3 nights"), and owner amounts × such a quantity;
//   - sums of up to 3 such terms on different bases, each on a firmly named
//     item or an amount the reply shows ("Royal Canin ₹3,349" adds two lines
//     named by one shared word, neither shown: held);
//   - a button or list option is read with its message body; an owner amount
//     there passes only in the owner's own words ("₹600 book karo" under
//     "Grooming bath"), two of them under a catalogue item;
//   - an N% share when the text states N%, a named item's MRP − price saving
//     (× a stated quantity), and base ÷ quantity when "per", "/", "each" or "प्रति" follows (±₹1);
//   - a k / lakh shorthand within approxShare% of an allowed amount.
//
// The work is bounded whatever the customer types: at most maxNamedItems
// items (whole names first), maxBaseQuantities numbers and maxScopeTerms terms. Past the term cap
// only exact amounts pass; the rest are held back, never sent wrong.
// Known miss, held back (owner flagged, never a wrong price): a total from a
// pack rate ("2,000 messages" at "₹100 per 1,000").

const (
	// maxCorrectionItems caps the catalogue lines named in a correction prompt.
	maxCorrectionItems = 5
	// maxNamedItems caps the items a conversation names (first by position).
	maxNamedItems = 10
	// maxScopeTerms caps base × quantity terms; sums cost terms² per amount.
	maxScopeTerms = 150
	// priceHoldNote prefixes the staff note when a price was held back.
	priceHoldNote = "Bot held back a price that is not in your catalogue: "
	// priceHoldUnnamedNote ends the staff note when the reply named no item.
	priceHoldUnnamedNote = " because the reply didn't say which item it's for. Please reply to the customer with the right price."
)

// priceGuard holds what a reply may quote. The owner's texts (owner) are read
// only when a reply quotes an amount: a reply with none never builds anything.
// One guard serves one reply on one goroutine (it caches and reuses buffers).
type priceGuard struct {
	prods []Product
	owner func() []string

	built      bool
	ownerExact map[int64]bool            // every currency-tagged amount the owner wrote
	ownerBases []int64                   // the same amounts, in order: × a stated quantity
	ownerAbout map[int64][]string        // each owner amount's clause words ("grooming", "bath")
	sizeRE     map[string]*regexp.Regexp // packSizeRE, per item name

	// name index (indexNames): every active name split once
	items     []nameItem
	vocab     map[string]int32     // name word → id
	words     []string             // id → name word
	posting   [][]nameHit          // id → items whose names hold it
	skeletons map[string][]int32   // a name word's sound (latinSkeleton) → its ids
	joined    map[string][][]int32 // consecutive name words written as one ("superdeluxe"; price_words.go)
	walked    int                  // posting entries walked (work, for tests)
	together  map[[2]int32]bool    // shareItem's answers for the text being read
	unnamed   bool                 // the last check's batch and conversation named no item
	wordless  []int32              // items whose names have no word
	at        []int32              // named's buffers (see there)
	mask      []uint32
	touched   []int32
}

func newPriceGuard(prods []Product, owner func() []string) *priceGuard {
	return &priceGuard{prods: prods, owner: owner}
}

func (g *priceGuard) build() {
	if g.built {
		return
	}
	g.built = true
	g.ownerExact, g.ownerAbout, g.sizeRE = map[int64]bool{}, map[int64][]string{}, map[string]*regexp.Regexp{}
	g.indexNames()
	if g.owner == nil {
		return
	}
	for _, t := range g.owner() {
		t = strings.ToLower(normaliseAmounts(t))
		as := quotedAmounts(t)
		for _, a := range as {
			if !g.ownerExact[a.paise] {
				g.ownerBases = append(g.ownerBases, a.paise)
			}
			g.ownerExact[a.paise] = true
			lo, hi := clauseBounds(t, as, a)
			for _, w := range nameWords(t[lo:a.start] + " " + t[a.end:hi]) {
				if !ownerFillers[w] {
					g.ownerAbout[a.paise] = append(g.ownerAbout[a.paise], w)
				}
			}
		}
	}
}

// ownerFillers say nothing about what an owner amount is for.
var ownerFillers = langdetect.WordSet("the", "and", "for", "with", "from", "only", "above", "below", "over", "under",
	"orders", "order", "price", "rate", "each", "also", "just", "all", "our", "you", "your", "are", "per", "upto")

// ownerFor counts the words of text that say what owner amount v is for (the
// words of its clause in the owner's text), and how many of them are anchors
// (not ownerWeak): "Grooming bath" has two, both anchors; "Free home" two,
// no anchor; a bare "Kaunsa pack lenge?" none.
func (g *priceGuard) ownerFor(v int64, text string) (n, anchors int) {
	words := nameWords(strings.ToLower(text))
	for _, w := range g.ownerAbout[v] {
		if slices.Contains(words, w) {
			n++
			if !ownerWeak[w] {
				anchors++
			}
		}
	}
	return n, anchors
}

// ownerWeak are owner-clause words that do not say what the amount is for on
// their own ("Free home ₹999" is not "home delivery").
var ownerWeak = langdetect.WordSet("free", "home", "both", "available", "now", "get", "best", "new", "same", "day",
	"days", "all", "any", "more", "less", "than", "minimum", "maximum", "min", "max", "flat", "extra", "off")

// productPrices: an item's price, MRP and variant prices, in paise (> 0).
func productPrices(p Product) []int64 {
	var out []int64
	add := func(s string) {
		if strings.TrimSpace(s) == "" {
			return
		}
		if v, ok := ParsePricePaise(s); ok { // one amount: nothing more to find
			if v > 0 {
				out = append(out, v)
			}
			return
		}
		for _, a := range quotedAmounts(s) {
			if a.paise > 0 {
				out = append(out, a.paise)
			}
		}
	}
	add(p.Price)
	add(p.MRP)
	for _, v := range p.Variants.Options {
		add(v.Price)
	}
	return out
}

// check runs the guard on one batch: the disallowed amounts (deduplicated, as
// written) and the batch without the messages that quote them. convo is the
// conversation the reply answers. A batch quoting no amount returns at once,
// without building anything (no owner texts read, zero work).
func (g *priceGuard) check(convo string, msgs []outbound.Message) (bad []string, kept []outbound.Message) {
	amounts := make([][]quotedAmount, len(msgs))
	bodyLen := make([]int, len(msgs)) // where a buttons or list message's body ends
	var parts []string
	found := false
	for i, m := range msgs {
		text := normaliseAmounts(modelText(m)) // amounts index into this form
		amounts[i] = quotedAmounts(text)
		bodyLen[i] = len(text) + 1
		if m.Type == outbound.TypeButtons || m.Type == outbound.TypeList {
			bodyLen[i] = len(normaliseAmounts(m.BodyText))
		}
		found = found || len(amounts[i]) > 0
		parts = append(parts, text)
		if m.Type == outbound.TypeProduct {
			convo += "\n" + m.ProductName
		}
	}
	if !found {
		return nil, msgs
	}
	all := convo + "\n" + strings.Join(parts, "\n")
	items, loose := g.namedIn(all)
	g.unnamed = len(items) == 0
	blank := []string{blankAmounts(normaliseAmounts(convo), quotedAmounts(convo))} // the text without its amounts
	for i, p := range parts {
		blank = append(blank, blankAmounts(p, amounts[i]))
	}
	qty, pcts := append([]int64{1}, countQuantities(g.nameNumbers(strings.Join(blank, "\n"), items))...), percents(all)
	var quoted []quotedAmount
	shown := map[int64]bool{}
	for _, as := range amounts {
		quoted = append(quoted, as...)
		for _, a := range as {
			shown[a.paise] = shown[a.paise] || !a.approx
		}
	}
	bs := &batchScopes{g: g, items: items, loose: loose, quoted: quoted, shown: shown, qty: qty, pcts: pcts,
		beside: map[string]*priceScope{}}
	bs.global = g.newScope(items, loose, quoted, shown, qty, pcts, true)
	seen := map[string]bool{}
	kept = make([]outbound.Message, 0, len(msgs))
	for i, m := range msgs {
		ok := true
		for j, a := range amounts[i] {
			if bs.allowed(parts[i], amounts[i], j, bodyLen[i]) {
				continue
			}
			ok = false
			if !seen[a.text] {
				seen[a.text] = true
				bad = append(bad, a.text)
			}
		}
		if ok {
			kept = append(kept, m)
		}
	}
	return bad, kept
}
