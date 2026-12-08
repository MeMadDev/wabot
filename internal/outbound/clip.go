package outbound

import (
	"strconv"
	"strings"
	"unicode"
)

// StripControl replaces control and format characters (newlines, tabs, bidi
// overrides, zero-width marks) with spaces — for free text that ends up inside a
// customer message (a business name, an item name).
func StripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}

// wordCutMinShare is the share of the limit a clipped label must keep for Clip
// to prefer cutting at the last space over cutting mid-word.
const wordCutMinShare = 0.6

const zwj = '‍'

// Clip shortens s to at most max characters, ending in "…" when there is room,
// so a clipped label still reads as shortened. It prefers the last word
// boundary (when that keeps ≥60% of the limit) and never splits a grapheme:
// not inside an emoji ZWJ sequence, nor before a combining mark (incl.
// Devanagari matras), variation selector or skin-tone modifier, nor right after
// a virama.
func Clip(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if runeLen(s) <= max {
		return s
	}
	r := []rune(s)
	if max == 1 {
		return string(r[:safeCut(r, 1)])
	}
	k := safeCut(r, max-1)
	if !unicode.IsSpace(r[k]) {
		for p := k - 1; p > 0; p-- {
			if unicode.IsSpace(r[p]) {
				if float64(p) >= wordCutMinShare*float64(max) {
					k = p
				}
				break
			}
		}
	}
	return strings.TrimRightFunc(string(r[:k]), unicode.IsSpace) + "…"
}

// safeCut returns the largest index ≤ k at which r can be cut without splitting
// a grapheme cluster; k itself when the whole prefix is one cluster.
func safeCut(r []rune, k int) int {
	for i := k; i > 0; i-- {
		if i >= len(r) || !continuesCluster(r[i-1], r[i]) {
			return i
		}
	}
	return k
}

// continuesCluster reports whether next belongs to the same user-perceived
// character as prev, so a cut between them would break it.
func continuesCluster(prev, next rune) bool {
	switch {
	case prev == zwj || next == zwj:
		return true
	case unicode.In(next, unicode.Mn, unicode.Mc, unicode.Me):
		return true
	case isVariationSelector(next), next >= 0x1F3FB && next <= 0x1F3FF: // skin tones
		return true
	case isVirama(prev):
		return true
	}
	return false
}

func isVariationSelector(r rune) bool {
	return (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF)
}

// isVirama covers the Indic viramas (halant): the consonant after one joins it
// into a conjunct.
func isVirama(r rune) bool {
	switch r {
	case 0x094D, 0x09CD, 0x0A4D, 0x0ACD, 0x0B4D, 0x0BCD, 0x0C4D, 0x0CCD, 0x0D4D:
		return true
	}
	return false
}

// UniqueTitles makes button titles, and list row titles across all sections,
// unique (case-insensitive, trimmed) within their limits — WhatsApp rejects
// reply buttons that share a title, and clipping two long labels can produce
// the same "Deluxe Room Tonight…". A colliding title is shortened and suffixed
// " 2", " 3", … until it is distinct.
func UniqueTitles(m *Message) {
	switch m.Type {
	case TypeButtons:
		seen := map[string]bool{}
		for j := range m.Buttons {
			m.Buttons[j].Title = uniqueTitle(m.Buttons[j].Title, MaxButtonTitle, seen)
		}
	case TypeList:
		seen := map[string]bool{}
		for si := range m.Sections {
			for ri := range m.Sections[si].Rows {
				row := &m.Sections[si].Rows[ri]
				row.Title = uniqueTitle(row.Title, MaxRowTitle, seen)
			}
		}
	}
}

func uniqueTitle(title string, max int, seen map[string]bool) string {
	key := titleKey(title)
	if key == "" || !seen[key] {
		seen[key] = true
		return title
	}
	base := strings.TrimSpace(title)
	for n := 2; ; n++ {
		suffix := " " + strconv.Itoa(n)
		cand := strings.TrimRightFunc(Clip(base, max-runeLen(suffix)), unicode.IsSpace) + suffix
		if k := titleKey(cand); !seen[k] {
			seen[k] = true
			return cand
		}
	}
}

func titleKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// duplicateTitle returns the first title that repeats (case-insensitive,
// trimmed), or "" when all are distinct.
func duplicateTitle(titles []string) string {
	seen := map[string]bool{}
	for _, t := range titles {
		k := titleKey(t)
		if seen[k] {
			return t
		}
		seen[k] = true
	}
	return ""
}
