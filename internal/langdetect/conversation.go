package langdetect

import (
	"strings"
	"unicode"
)

// shortWords is the most words an English message can have and still be a
// reply word ("ok", "STOP", "thanks ji") rather than a choice of language.
const shortWords = 2

// ForConversation is the language for a FIXED line (a STOP confirmation, a
// holding line, an order update): the latest message's language, unless that
// message has no letters or is English of at most two words, in which case the
// newest earlier customer turn that is neither wins. priorUser holds the
// customer's earlier turns, oldest first. With no such turn it is the latest
// message's own result. The AI reply keeps Detect on the latest message alone.
func ForConversation(latest string, priorUser []string) Lang {
	l, ok := Settled(latest)
	if ok {
		return l
	}
	for i := len(priorUser) - 1; i >= 0; i-- {
		if p, ok := Settled(priorUser[i]); ok {
			return p
		}
	}
	return l
}

// Settled is Detect plus whether the message settles the conversation's
// language on its own (ok=false: no letters, or English of at most two words),
// so a caller can skip reading the history when it does.
func Settled(msg string) (Lang, bool) {
	l := Detect(msg)
	return l, decisive(msg, l)
}

func decisive(msg string, l Lang) bool {
	switch l {
	case Unknown:
		return false
	case English:
		return len(strings.FieldsFunc(msg, func(r rune) bool { return !unicode.IsLetter(r) })) > shortWords
	}
	return true
}

// Copy is one fixed line in several languages. English is required; a missing
// language falls back Marathi → Hindi → English, anything else → English.
type Copy map[Lang]string

// In returns the line for lang.
func (c Copy) In(lang Lang) string {
	if s, ok := c[lang]; ok {
		return s
	}
	if lang == Marathi {
		if s, ok := c[Hindi]; ok {
			return s
		}
	}
	return c[English]
}
