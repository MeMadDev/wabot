package bot

import (
	_ "embed"
	"slices"
	"strings"
	"unicode"
)

// Latin name words as people write them: plurals ("rooms"), and two or three
// name words run together ("superdeluxe", "superdeluxeroom").

// pluralForms: the word, and its singular when it reads as an English plural
// ("rooms" → "room", "boxes" → "box"): never from "ss", "is" or "us"
// ("glass", "this", "bus"), and "es"
// only after s, x, z, ch or sh when the "s"-less form is no name word.
func (g *priceGuard) pluralForms(w string) []string {
	if !strings.HasSuffix(w, "s") || hasAnySuffix(w, "ss", "is", "us") {
		return []string{w}
	}
	one := w[:len(w)-1]
	if _, ok := g.vocab[one]; !ok {
		if stem := strings.TrimSuffix(w, "es"); stem != w && hasAnySuffix(stem, "s", "x", "z", "ch", "sh") {
			return []string{w, stem}
		}
	}
	return []string{w, one}
}

func hasAnySuffix(s string, suffixes ...string) bool {
	return slices.ContainsFunc(suffixes, func(x string) bool { return strings.HasSuffix(s, x) })
}

// singularForms: a Latin name word and, when it reads as an English plural,
// its singular ("biscuits" → "biscuit", "boxes" → "box"), never from "ss",
// "is" or "us" (pluralForms' rule, without the vocabulary).
func singularForms(w string) []string {
	if !strings.HasSuffix(w, "s") || hasAnySuffix(w, "ss", "is", "us") {
		return []string{w}
	}
	out := []string{w, w[:len(w)-1]}
	if stem := strings.TrimSuffix(w, "es"); stem != w && hasAnySuffix(stem, "s", "x", "z", "ch", "sh") {
		out = append(out, stem)
	}
	return out
}

// maxJoinWords: at most this many consecutive name words are read as one.
const maxJoinWords = 3

// indexJoins: two or three consecutive name words written as one
// ("superdeluxe", "deluxeroom", "superdeluxeroom") say those words, unless the
// joined form is a word of its own: a name word, or a common English word
// ("carpet" is no "Car Pet Seat").
func (g *priceGuard) indexJoins() {
	g.joined = map[string][][]int32{}
	for i := range g.items {
		ids := g.items[i].ids
		for k := range ids {
			key := g.words[ids[k]]
			for n := 2; n <= maxJoinWords && k+n <= len(ids); n++ {
				key += g.words[ids[k+n-1]]
				run := ids[k : k+n]
				if _, ok := g.vocab[key]; ok || englishCommon[key] {
					continue
				}
				if !slices.ContainsFunc(g.joined[key], func(r []int32) bool { return slices.Equal(r, run) }) {
					g.joined[key] = append(g.joined[key], run)
				}
			}
		}
	}
}

// gluedSize: a name word glued to the item's own pack size ("drools3kg" in
// "Drools Chicken and Egg 3kg") says both words; nil otherwise.
func (g *priceGuard) gluedSize(w string) []int32 {
	k := strings.IndexFunc(w, unicode.IsDigit)
	if k <= 0 {
		return nil
	}
	name, okName := g.vocab[w[:k]]
	size, okSize := g.vocab[w[k:]]
	if !okName || !okSize || !g.shareItem(name, size) {
		return nil
	}
	return []int32{name, size}
}

// englishCommon: everyday English words that read as two short words run
// together ("carpet", "today", "inside"): never a joined name.
var englishCommon = func() map[string]bool {
	set := map[string]bool{}
	for _, w := range listedWords(englishCommonText) {
		set[strings.ToLower(w)] = true
	}
	return set
}()

//go:embed price_english_common.txt
var englishCommonText string

// listedWords: an embedded word list as written (one or more words a line,
// "#" starts a comment).
func listedWords(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		out = append(out, strings.Fields(line)...)
	}
	return out
}
