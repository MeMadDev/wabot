package langdetect

import (
	"strings"
	"unicode"
)

// scripts maps each Unicode script we read to its language. Devanagari comes
// first so it wins a tie, as "any Devanagari" did before; it is split into
// Hindi and Marathi by devanagari.
var scripts = []struct {
	table *unicode.RangeTable
	lang  Lang
}{
	{unicode.Devanagari, Hindi},
	{unicode.Bengali, Bengali},
	{unicode.Gujarati, Gujarati},
	{unicode.Gurmukhi, Punjabi},
	{unicode.Tamil, Tamil},
	{unicode.Telugu, Telugu},
	{unicode.Kannada, Kannada},
	{unicode.Malayalam, Malayalam},
	{unicode.Oriya, Odia},
	{unicode.Arabic, Urdu},
}

// byScript returns the language of the script with the most letters (vowel
// signs count; digits do not), ignoring Latin: "Royal Canin விலை?" is Tamil.
// ok is false when the message has no letter of any of these scripts.
func byScript(msg string) (Lang, bool) {
	counts := make([]int, len(scripts))
	for _, r := range msg {
		if !unicode.IsLetter(r) && !unicode.IsMark(r) {
			continue
		}
		for i, s := range scripts {
			if unicode.Is(s.table, r) {
				counts[i]++
				break
			}
		}
	}
	best := -1
	for i, n := range counts {
		if n > 0 && (best < 0 || n > counts[best]) {
			best = i
		}
	}
	if best < 0 {
		return Unknown, false
	}
	if scripts[best].lang == Hindi {
		return devanagari(msg), true
	}
	return scripts[best].lang, true
}

// Marathi words that ordinary Hindi does not use, and Hindi words Marathi does
// not use. One Marathi marker makes the message Marathi unless it also has a
// Hindi-only word ("मला" can be Hindi "rubbed"; "करा" is Hindi in "ठीक करा दो").
// Nepali has neither list's words and stays Hindi.
var (
	marathiMarkers = WordSet("आहे", "आहेत", "आहात", "आहोत", "नाही", "नाहीत", "काय", "मला", "मी", "तुम्ही",
		"तुम्हाला", "आम्ही", "आम्हाला", "आणि", "पाहिजे", "पाहिजेत", "हवे", "हवी", "हवंय", "कसे", "कसा",
		"कशी", "करा", "द्या", "मिळेल", "मिळतील", "सांगा", "किंमत", "तुमचा", "तुमची", "तुमचे", "आमचा",
		"आमची", "आमचे", "नको", "कधी", "कुठे", "किती", "झाले", "होईल")
	hindiOnly = WordSet("है", "हैं", "हूँ", "हूं", "नहीं", "क्या", "मुझे", "मेरा", "मेरी", "मेरे", "आप", "आपका",
		"आपकी", "आपके", "कितना", "कितने", "कितनी", "चाहिए", "में", "था", "थी", "थे", "रहा", "रही", "रहे",
		"सकता", "सकते", "सकती", "कैसे", "कब", "कहाँ", "कहां", "बताओ", "बताइए", "बताइये", "करो", "करें",
		"दो", "दीजिए", "दीजिये", "और", "भी", "को", "से", "हम", "हमें", "यह", "वह", "कीमत", "मिलेगा",
		"मिलेगी", "होगा", "होगी")
)

// devanagari tells Marathi from Hindi by marker words (whole words only).
func devanagari(msg string) Lang {
	words := strings.FieldsFunc(msg, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && r != '‌' && r != '‍'
	})
	marathi := false
	for _, w := range words {
		if hindiOnly[w] {
			return Hindi
		}
		marathi = marathi || marathiMarkers[w]
	}
	if marathi {
		return Marathi
	}
	return Hindi
}

var names = [...]string{"unknown", "english", "hinglish", "hindi", "marathi", "bengali", "gujarati", "punjabi",
	"tamil", "telugu", "kannada", "malayalam", "odia", "urdu"}

// String is the language's lower-case name, for logs.
func (l Lang) String() string {
	if l < 0 || int(l) >= len(names) {
		return "unknown"
	}
	return names[l]
}
