// Package langdetect tells, in code and at zero tokens, which language a
// customer or owner message is in: English, Hindi (Devanagari) or Hinglish
// (Hindi typed in English letters). The WhatsApp reply path (internal/bot) and
// Meera (internal/assistant) share it so the two never drift apart.
package langdetect

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lang is the language and script of one message.
type Lang int

const (
	Unknown  Lang = iota // no letters: a number, an emoji, empty
	English              // Latin letters, no Hinglish signal
	Hinglish             // Hindi typed in English letters
	Hindi                // any Devanagari
)

// Romanized-Hindi marker words. Strong markers almost never appear in English.
// Weak ones double as Indian names or English words ("Abhi", "Ki", "Kal's",
// "Kar harness", "Wala brand", "hum"), so they only count next to a strong one.
var (
	strong = WordSet("kya", "kaise", "kaisa", "kyun", "kyon", "kyu", "nahi", "nahin", "hai", "hain",
		"mera", "meri", "mere", "mujhe", "kitne", "kitna", "kitni", "bache", "aaj", "karna", "karun",
		"karu", "chahiye", "kaun", "aur", "batao", "bataiye", "kab", "kahan", "kuch", "bhejun", "bheju",
		"bhejna", "mein", "hoga", "yeh", "dikhao", "karo", "haan", "aap", "aapka", "aapke", "milega",
		"milegi", "baje", "khulta", "khulti", "khulega", "dawai", "dawa", "kaunsi", "kaunsa", "konsi",
		"konsa", "hoon", "bhi", "parso", "sakta", "sakte", "sakti", "dijiye", "bhejo", "bhejiye", "woh",
		"accha", "acha", "theek", "thik", "chahte", "chahti", "kripya", "humko", "ulti", "lagega",
		"lagegi", "lagenge", "jayegi", "jayega", "jaayegi", "jaayega", "hogi", "honge", "milenge", "denge",
		"dena", "kijiye", "bataye", "bachat", "padega", "padegi")
	weak = WordSet("abhi", "raha", "rahi", "rahe", "kaha", "ka", "ki", "ke", "ko", "se", "ye", "kar",
		"kal", "wala", "wali", "wale", "hum", "ho", "hu", "han", "tha", "thi", "du", "dun", "doon",
		"lena", "bhai", "pe", "ek")
	// greetings: a first word that is "hi" typed as a marker ("Hai, do you have…").
	greetings = WordSet("hai", "hii")
	// postpositions and the commerce words they mark in short Hinglish
	// questions: "Litter ka rate?", "Royal Canin pe offer?".
	postpositions = WordSet("ka", "ke", "ki", "pe", "par")
	commerce      = WordSet("rate", "price", "offer", "offers", "discount", "total", "delivery", "mrp", "emi",
		"stock", "order", "bill", "size", "packet", "pack", "daam", "dam", "charge", "charges", "gst")
	// questions: strong markers that start a question, never a proper noun
	// ("Kitna Royal Canin?").
	questions = WordSet("kitna", "kitne", "kitni", "kya", "kaun", "kaunsa", "kaunsi", "konsa", "konsi", "kab",
		"kahan", "kaise", "kaisa", "kyun", "kyon", "kyu")
	// english function words: a message with one is English-shaped.
	englishFunction = WordSet("the", "is", "are", "a", "an", "of", "for", "to", "in", "on", "at", "do", "does",
		"you", "your", "what", "how", "much", "please", "can", "i", "my", "me", "this", "that", "it",
		"have", "has", "with", "and", "any", "there", "here", "near", "from")
)

// WordSet is a set of words, for lookups by exact word.
func WordSet(ws ...string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}

// Detect classifies one message: any Devanagari → Hindi; no letters → Unknown;
// Latin text with a strong marker plus one more marker (strong or weak), or a
// strong marker in a question ("Whiskas cat food hai?") or in a message of at
// most three words → Hinglish; else English. Two kinds of marker are doubted:
// "hai"/"hii" as the first word is a greeting ("Hai, do you have dog food?")
// in an English-shaped message and never counts ("Hai?" and "Hai koi offer?"
// do); a question word always counts ("Kitna Royal Canin?"); a capitalised marker right before a
// capitalised word is a proper noun ("Dena Bank", "Aaj Tak") unless the
// message has another marker ("Kitna Royal Canin ka?") or is in Title Case
// ("Mera Order Kab Aayega"). In a message with no English function word, a
// postposition before a commerce word is a strong marker ("Litter ka rate?").
func Detect(msg string) Lang {
	hasLetter := false
	for _, r := range msg {
		if unicode.Is(unicode.Devanagari, r) {
			return Hindi
		}
		if unicode.IsLetter(r) {
			hasLetter = true
		}
	}
	if !hasLetter {
		return Unknown
	}
	words := strings.FieldsFunc(msg, func(r rune) bool { return !unicode.IsLetter(r) })
	titleCase, englishShaped := 0, false
	for _, word := range words {
		if capitalised(word) {
			titleCase++
		}
		englishShaped = englishShaped || englishFunction[strings.ToLower(word)]
	}
	doubtNames := len(words) < 4 || titleCase*4 < len(words)*3 // Title Case Hinglish names no one
	s, w, ds, dw := 0, 0, 0, 0                                 // strong, weak; and the same for doubted proper-noun markers
	for i, word := range words {
		lw := strings.ToLower(word)
		if i == 0 && len(words) > 1 && greetings[lw] && englishShaped {
			continue
		}
		properNoun := doubtNames && !questions[lw] && capitalised(word) && i+1 < len(words) && capitalised(words[i+1])
		marksCommerce := !englishShaped && postpositions[lw] && i+1 < len(words) && commerce[strings.ToLower(words[i+1])]
		switch {
		case marksCommerce:
			s++
		case strong[lw] && properNoun:
			ds++
		case weak[lw] && properNoun:
			dw++
		case strong[lw]:
			s++
		case weak[lw]:
			w++
		}
	}
	if s+w > 0 {
		s, w = s+ds, w+dw
	}
	if s >= 1 && (s+w >= 2 || len(words) <= 3 || strings.HasSuffix(strings.TrimSpace(msg), "?")) {
		return Hinglish
	}
	return English
}

func capitalised(word string) bool {
	r, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(r)
}
