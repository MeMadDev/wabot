package bot

import (
	"cmp"
	"math/bits"
	"slices"
	"strings"
	"unicode"

	"github.com/memaddev/wabot/internal/langdetect"
)

// Which catalogue items a text names.

// maxWordItems: a name word shared by more items than this is a category,
// not a name ("Royal Canin" with 14 lines names none of them by that word).
const maxWordItems = 3

// genericNameWords never name an item on their own, however few items hold
// them: pack sizes and units, life stages, pets, fillers.
var genericNameWords = langdetect.WordSet("food", "pack", "packs", "packet", "packets", "pouch", "pouches", "gm", "gms",
	"gram", "grams", "ml", "ltr", "litre", "liter", "pcs", "piece", "pieces", "wala", "wali", "wale", "the",
	"and", "for", "with", "new", "combo", "set", "kit", "adult", "dog", "dogs", "cat", "cats", "pet", "pets",
	"small", "medium", "large", "regular", "size", "bag", "bags", "box", "item", "items", "one", "all",
	"fresh", "extra", "special", "pro", "plus", "best", "super", "classic", "india", "indian", "veg", "non",
	"dry", "wet", "loose", "half", "full", "kids", "men", "women")

// nameWords splits a text into words of 3+ runes (letters, digits and the
// vowel signs of Devanagari words).
func nameWords(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) }) {
		if len([]rune(w)) >= 3 {
			out = append(out, w)
		}
	}
	return out
}

// maxNameWords: a name with more distinct words than this is only ever
// named whole (its words past this do not fit the partial-match mask and are
// not indexed).
const maxNameWords = 32

// nameHit: item holds a word as its k-th distinct name word.
type nameHit struct {
	item int32
	k    uint8
}

// nameItem is one active catalogue line, its name split once per guard.
type nameItem struct {
	p      Product
	lower  string  // trimmed, lower-case name
	ids    []int32 // its distinct name words, as ids into g.vocab, in order
	size   int     // name words that are not pack sizes ("5kg")
	naming uint32  // its words that name it alone (bit k = its k-th; namingWord)

	sharedMask uint32 // the last word mask sharedByOther answered, and its answer
	sharedSeen bool
	shared     bool
}

// namingWord: a word that names its items alone: letters only, 3+ letters,
// not generic, held by at most maxWordItems items ("persian", "drools",
// "salt"; not "adult", "2kg", or "royal" with 14 lines).
func (g *priceGuard) namingWord(v int32) bool {
	w := g.words[v]
	return len(g.posting[v]) <= maxWordItems && !genericNameWords[w] &&
		strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) }) < 0
}

// indexNames splits every active name once: each distinct word gets an id
// (vocab, words), posting[id] lists the items whose names hold it, and
// skeletons maps a word's sound (translit.go) to its ids, for Devanagari.
func (g *priceGuard) indexNames() {
	g.vocab, g.skeletons = map[string]int32{}, map[string][]int32{}
	for _, p := range g.prods {
		lower := nameText(strings.TrimSpace(p.Name))
		if !p.Active || lower == "" {
			continue
		}
		it := nameItem{p: p, lower: lower}
		i := int32(len(g.items))
		for _, w := range nameWords(lower) {
			if !strings.ContainsAny(w, "0123456789") {
				it.size++ // a pack size is not how people name an item
			}
			if v := g.wordID(w); !slices.Contains(it.ids, v) {
				if len(it.ids) < maxNameWords {
					g.posting[v] = append(g.posting[v], nameHit{i, uint8(len(it.ids))})
				}
				it.ids = append(it.ids, v)
			}
		}
		if len(it.ids) == 0 {
			g.wordless = append(g.wordless, i) // only a whole-name match finds it
		}
		g.items = append(g.items, it)
	}
	for i := range g.items {
		it := &g.items[i]
		for k, v := range it.ids[:min(len(it.ids), maxNameWords)] {
			if g.namingWord(v) {
				it.naming |= 1 << k
			}
		}
	}
	for v, w := range g.words {
		for _, form := range singularForms(w) { // "biscuits" sounds like बिस्कुट too
			if sk := latinSkeleton(form); len(sk) >= 2 && !slices.Contains(g.skeletons[sk], int32(v)) {
				g.skeletons[sk] = append(g.skeletons[sk], int32(v))
			}
		}
	}
	g.indexJoins()
	g.at, g.mask = make([]int32, len(g.words)), make([]uint32, len(g.items))
	for i := range g.at {
		g.at[i] = -1
	}
}

func (g *priceGuard) wordID(w string) int32 {
	v, ok := g.vocab[w]
	if !ok {
		v = int32(len(g.words))
		g.vocab[w] = v
		g.words = append(g.words, w)
		g.posting = append(g.posting, nil)
	}
	return v
}

// named returns the active items the text names, at most maxNamedItems:
// first the whole names in order of position, then, in the slots left, the
// items named by at least two and two thirds of their name words (pack
// sizes not counted; one word not already explained by a whole name; words
// that tell it apart from every other item), and last the items named by one
// naming word (namingWord) that no item named before holds. "deluxe room ...
// breakfast" names "Breakfast (for Deluxe Room)"; "Persian" names "Royal
// Canin Persian Adult 2kg"; "Royal Canin" names both Royal Canin lines of a
// shop with two; "Royal Canin Maxi Adult 4kg" does not name "Royal Canin Maxi
// Puppy 4kg". Devanagari words match a name word by sound ("ड्रूल्स" names
// Drools). Only items sharing a word with the text are looked at.
func (g *priceGuard) named(text string) []Product {
	items, _ := g.namedIn(text)
	return items
}

// namedIn is named, and which of the items are named loosely: by one naming
// word alone ("Royal Canin" for two Royal Canin lines). A loose item's prices
// pass as written; a sum uses them only when the reply shows them.
func (g *priceGuard) namedIn(text string) (items []Product, loose []bool) {
	g.build()
	lower := nameText(text)
	said := g.markWords(lower)
	defer g.clearMarks(said)
	exact, rest, explained := g.wholeNames(lower)
	return rankNamed(exact, g.partialNames(len(lower), exact, rest, explained))
}

// namePick is an item named at byte pos of the text; idx (its catalogue
// order) breaks ties of position.
type namePick struct {
	it    *nameItem
	idx   int32
	pos   int
	loose bool // named by one naming word only
}

// nameCandidate may be named by enough of its words, or by one naming word.
type nameCandidate struct {
	i               int32
	byWords, byWord bool
}

// markWords fills the guard's buffers for one text: g.at (where each name
// word is, -1 if absent), g.mask (each item's name words in the text, bit k =
// its k-th) and g.touched (the items with any). It returns the word ids
// marked. A plural says the name word too (pluralForms), and a Devanagari
// word says the name words that sound like it.
func (g *priceGuard) markWords(lower string) []int32 {
	var said []int32
	mark := func(v int32, at int) {
		if g.at[v] >= 0 {
			return
		}
		g.at[v] = int32(at)
		said = append(said, v)
		for _, e := range g.posting[v] {
			g.walked++
			if g.mask[e.item] == 0 {
				g.touched = append(g.touched, e.item)
			}
			g.mask[e.item] |= 1 << e.k
		}
	}
	g.touched = append(g.touched[:0], g.wordless...)
	if g.together == nil {
		g.together = map[[2]int32]bool{}
	}
	clear(g.together)
	words := nameWords(lower)
	for i, w := range words {
		if isDevanagari(w) {
			at := wordIndex(lower, w)
			if v, ok := g.vocab[w]; ok { // a Devanagari catalogue name, as written
				mark(v, at)
			}
			for _, v := range g.soundIDs(words, i) {
				mark(v, at)
			}
			continue
		}
		found := false
		for _, form := range g.pluralForms(w) {
			if v, ok := g.vocab[form]; ok {
				mark(v, wordIndex(lower, w))
				found = true
			}
		}
		if !found {
			for _, run := range g.joined[w] {
				for _, v := range run {
					mark(v, wordIndex(lower, w))
				}
			}
			for _, v := range g.gluedSize(w) {
				mark(v, wordIndex(lower, w))
			}
		}
	}
	return said
}

// clearMarks leaves the buffers clean for the next text.
func (g *priceGuard) clearMarks(said []int32) {
	for _, v := range said {
		g.at[v] = -1
	}
	for _, i := range g.touched {
		g.mask[i] = 0
	}
	g.touched = g.touched[:0]
}

// wholeNames: the touched items whose whole name is in the text, the words
// those names explain (nil when none), and the other items that could still
// be named by their words or by one naming word.
func (g *priceGuard) wholeNames(lower string) (exact []namePick, rest []nameCandidate, explained []bool) {
	for _, i := range g.touched {
		it := &g.items[i]
		n := bits.OnesCount32(g.mask[i])
		if n == min(len(it.ids), maxNameWords) { // every indexed word is in the text
			if k := wordStart(lower, it.lower); k >= 0 {
				exact = append(exact, namePick{it: it, idx: i, pos: k})
				if explained == nil {
					explained = make([]bool, len(g.words))
				}
				for _, v := range it.ids {
					explained[v] = true
				}
				continue
			}
		}
		knownShared := it.sharedSeen && it.sharedMask == g.mask[i] && it.shared
		c := nameCandidate{i: i,
			byWords: n >= 2 && n*3 >= it.size*2 && len(it.ids) <= maxNameWords && !knownShared,
			byWord:  g.mask[i]&it.naming != 0}
		if c.byWords || c.byWord {
			rest = append(rest, c)
		}
	}
	return longestNames(lower, exact), rest, explained
}

// partialNames: the candidates named by words that are fresh (not all
// explained by a whole name) and tell them apart, then those named by a
// naming word no item named so far holds.
func (g *priceGuard) partialNames(textLen int, exact []namePick, rest []nameCandidate, explained []bool) []namePick {
	var partial, byWord []namePick
	for _, c := range rest {
		it, m := &g.items[c.i], g.mask[c.i]
		fresh := explained == nil
		for k := 0; !fresh && k < len(it.ids) && k < maxNameWords; k++ {
			fresh = m&(1<<k) != 0 && !explained[it.ids[k]]
		}
		switch {
		case c.byWords && fresh && !g.sharedByOther(c.i, m):
			partial = append(partial, namePick{it: it, idx: c.i, pos: g.firstWord(it, m, textLen)})
		case c.byWord:
			byWord = append(byWord, namePick{it: it, idx: c.i, pos: g.firstWord(it, m&it.naming, textLen), loose: true})
		}
	}
	covered := make([]bool, len(g.words)) // words of the items named so far
	for _, h := range append(slices.Clip(exact), partial...) {
		for _, v := range h.it.ids {
			covered[v] = true
		}
	}
	for _, h := range byWord {
		m := g.mask[h.idx] & h.it.naming
		for k := 0; k < len(h.it.ids) && k < maxNameWords; k++ {
			if m&(1<<k) != 0 && !covered[h.it.ids[k]] {
				partial = append(partial, h)
				break
			}
		}
	}
	return partial
}

// firstWord is where the first of the item's words picked by m is in the text.
func (g *priceGuard) firstWord(it *nameItem, m uint32, textLen int) int {
	p := textLen
	for k, v := range it.ids[:min(len(it.ids), maxNameWords)] {
		if m&(1<<k) != 0 {
			p = min(p, int(g.at[v]))
		}
	}
	return p
}

// rankNamed: whole names first, then partial ones, each by position, at most
// maxNamedItems, and which are loose.
func rankNamed(exact, partial []namePick) ([]Product, []bool) {
	byPos := func(a, b namePick) int { return cmp.Or(a.pos-b.pos, int(a.idx-b.idx)) }
	slices.SortFunc(exact, byPos)
	slices.SortFunc(partial, byPos)
	items, loose := make([]Product, 0, maxNamedItems), make([]bool, 0, maxNamedItems)
	for _, h := range append(slices.Clip(exact), partial...) {
		if len(items) == maxNamedItems {
			break
		}
		items, loose = append(items, h.it.p), append(loose, h.loose)
	}
	return items, loose
}

// sharedByOther: another active item's name also holds every word of item
// i picked by mask, so those words do not tell i apart ("royal canin" with
// two Royal Canin lines). It walks the shortest posting list of those words,
// stops at the first other holder, and remembers the item's last answer.
func (g *priceGuard) sharedByOther(i int32, mask uint32) bool {
	it := &g.items[i]
	if it.sharedSeen && it.sharedMask == mask {
		return it.shared
	}
	var said []int32
	for k, v := range it.ids {
		if mask&(1<<k) != 0 {
			said = append(said, v)
		}
	}
	shortest := g.posting[said[0]]
	for _, v := range said[1:] {
		if len(g.posting[v]) < len(shortest) {
			shortest = g.posting[v]
		}
	}
	shared := false
	for _, e := range shortest {
		g.walked++
		o := e.item
		if g.items[o].lower != it.lower && !slices.ContainsFunc(said, func(v int32) bool { return !slices.Contains(g.items[o].ids, v) }) { // a line imported twice is not another item
			shared = true
			break
		}
	}
	it.sharedSeen, it.sharedMask, it.shared = true, mask, shared
	return shared
}

// wordIndex is the byte index of w as a whole word in s (-1 if absent).
func wordIndex(s, w string) int {
	for from := 0; ; {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(w)
		if (i == 0 || !isWordByte(s[i-1])) && (end == len(s) || !isWordByte(s[end])) {
			return i
		}
		from = i + 1
	}
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 0x80
}
