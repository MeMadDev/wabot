package bot

import (
	_ "embed"
	"strings"
	"unicode"
)

// A Devanagari word names a catalogue item when it sounds like one of the
// item's (Latin) name words: both sides reduce to a consonant skeleton
// ("ड्रूल्स" and "drools" → "drls", "रॉयल" and "royal" → "rl", "पेडिग्री" and
// "pedigree" → "pdgr"). Vowels and y drop out (Hindi spells them freely),
// doubled consonants collapse, and sounds Hindi writes one way share a letter
// (c/k/q → k, w/v → v, z/j → j, ph/f → f, sh/s → s). Zero tokens.

// latinSkeleton is a Latin name word's skeleton; "" for a word with digits or
// non-Latin letters.
func latinSkeleton(w string) string {
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return ""
		}
	}
	w = strings.NewReplacer("ch", "C", "ck", "k", "ph", "f", "sh", "s", "th", "t", "dh", "d", "bh", "b",
		"kh", "k", "gh", "g", "jh", "j", "qu", "k").Replace(w)
	var b strings.Builder
	for _, r := range w {
		switch r {
		case 'a', 'e', 'i', 'o', 'u', 'y':
		case 'c', 'q':
			b.WriteByte('k')
		case 'C':
			b.WriteByte('c')
		case 'x':
			b.WriteString("ks")
		case 'z':
			b.WriteByte('j')
		case 'w':
			b.WriteByte('v')
		default:
			b.WriteRune(r)
		}
	}
	return collapse(b.String())
}

// devanagariConsonants: each consonant's skeleton letter (y and the vowel
// signs are not listed: they drop out).
var devanagariConsonants = map[rune]byte{
	'क': 'k', 'ख': 'k', 'ग': 'g', 'घ': 'g', 'ङ': 'n', 'च': 'c', 'छ': 'c', 'ज': 'j', 'झ': 'j', 'ञ': 'n',
	'ट': 't', 'ठ': 't', 'ड': 'd', 'ढ': 'd', 'ण': 'n', 'त': 't', 'थ': 't', 'द': 'd', 'ध': 'd', 'न': 'n',
	'प': 'p', 'फ': 'f', 'ब': 'b', 'भ': 'b', 'म': 'm', 'र': 'r', 'ल': 'l', 'व': 'v', 'श': 's', 'ष': 's',
	'स': 's', 'ह': 'h', '\u095C': 'd', '\u095D': 'd', '\u0902': 'n',
}

// devanagariSkeleton is a Devanagari word's skeleton (nukta ignored: "ज़" is
// "ज").
func devanagariSkeleton(w string) string {
	var b strings.Builder
	for _, r := range w {
		if c, ok := devanagariConsonants[r]; ok {
			b.WriteByte(c)
		}
	}
	return collapse(b.String())
}

// nameText is the form names are matched in, on both sides: lower case,
// Devanagari digits as ASCII (normaliseAmounts), no nukta ("ज़ायका" is
// "जायका"), chandrabindu as anusvara ("आँवला" is "आंवला"), and words joined
// by - _ / or . (with or without spaces) or several spaces split by one space
// ("Super-Deluxe", "Super - Deluxe", "Super  Deluxe" are "super deluxe").
func nameText(s string) string {
	return splitJoins(devanagariFold.Replace(strings.ToLower(normaliseAmounts(s))))
}

// splitJoins turns a run of spaces and joiners (- _ / .) between two letters
// into one space; a run of spaces only between letters also becomes one.
func splitJoins(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if !strings.ContainsRune(" -_/.", r) || i == 0 || !isNameRune(rs[i-1]) {
			b.WriteRune(r)
			continue
		}
		j := i
		for j < len(rs) && strings.ContainsRune(" -_/.", rs[j]) {
			j++
		}
		if j < len(rs) && isNameRune(rs[j]) && (j-i > 1 || r != ' ') {
			b.WriteByte(' ')
			i = j - 1
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isNameRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) }

var devanagariFold = strings.NewReplacer("\u093C", "", "\u0901", "\u0902",
	"\u0958", "क", "\u0959", "ख", "\u095A", "ग", "\u095B", "ज", "\u095C", "ड", "\u095D", "ढ", "\u095E", "फ", "\u095F", "य")

// collapse merges runs of one letter ("knn" → "kn").
func collapse(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if i == 0 || s[i] != s[i-1] {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func isDevanagari(w string) bool {
	return strings.ContainsFunc(w, func(r rune) bool { return unicode.Is(unicode.Devanagari, r) })
}

// hindiCommon are common Hindi words that never name an item by sound
// ("कितने" sounds like "kitten", "पास" like "pass"): price_hindi_common.txt,
// folded like the text they are looked up in (nameText: "करोड़" is "करोड").
var hindiCommon = func() map[string]bool {
	set := map[string]bool{}
	for _, w := range listedWords(hindiCommonText) {
		set[nameText(w)] = true
	}
	return set
}()

//go:embed price_hindi_common.txt
var hindiCommonText string

// minSoundConsonants: a skeleton this long names on its own ("ड्रूल्स" →
// "drls"); a shorter one ("रॉयल" → "rl", "पास" → "ps") is too common a sound
// and names only beside a word that names the same item ("रॉयल कैनिन").
const minSoundConsonants = 3

// soundIDs: the name words that Devanagari word i of words sounds like.
func (g *priceGuard) soundIDs(words []string, i int) []int32 {
	ids, short := g.skeletonIDs(words[i])
	if !short {
		return ids
	}
	var out []int32
	for _, v := range ids {
		for _, n := range []int{i - 1, i + 1} {
			if n >= 0 && n < len(words) && g.sameItem(v, words[n]) {
				out = append(out, v)
				break
			}
		}
	}
	return out
}

// skeletonIDs: the name words a Devanagari word sounds like, and whether its
// skeleton is short (needs a neighbour). None for a common Hindi word or a
// one-consonant skeleton.
func (g *priceGuard) skeletonIDs(w string) (ids []int32, short bool) {
	if !isDevanagari(w) || hindiCommon[w] {
		return nil, false
	}
	sk := devanagariSkeleton(w)
	if stem := devanagariSingular(w); stem != w && len(g.skeletons[sk]) == 0 && !hindiCommon[stem] {
		sk = devanagariSkeleton(stem)
	}
	if len(sk) < 2 {
		return nil, false
	}
	return g.skeletons[sk], len(sk) < minSoundConsonants
}

// devanagariSingular drops a plural ending from an English word written in
// Devanagari ("बिस्कुटों", "बिस्कुटें", "बिस्कुट्स" → "बिस्कुट").
func devanagariSingular(w string) string {
	for _, end := range []string{"ों", "ें", "्स"} {
		if stem := strings.TrimSuffix(w, end); stem != w && stem != "" {
			return stem
		}
	}
	return w
}

// sameItem: neighbour w sounds like a name word of an item that holds word v.
func (g *priceGuard) sameItem(v int32, w string) bool {
	near, _ := g.skeletonIDs(w)
	for _, u := range near {
		if u != v && g.shareItem(v, u) {
			return true
		}
	}
	return false
}

// shareItem: some item holds both words v and u. Postings are sorted by item
// (indexNames adds items in order), so one linear merge answers it, and the
// answer is kept for the text being read (customer text can repeat a pair
// hundreds of times).
func (g *priceGuard) shareItem(v, u int32) bool {
	key := [2]int32{min(v, u), max(v, u)}
	if known, ok := g.together[key]; ok {
		return known
	}
	pv, pu, yes := g.posting[v], g.posting[u], false
	for i, j := 0, 0; i < len(pv) && j < len(pu); {
		g.walked++
		switch {
		case pv[i].item == pu[j].item:
			yes, i = true, len(pv)
		case pv[i].item < pu[j].item:
			i++
		default:
			j++
		}
	}
	g.together[key] = yes
	return yes
}
