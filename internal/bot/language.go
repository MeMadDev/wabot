package bot

import "github.com/memaddev/wabot/internal/langdetect"

// languageLine is the last line of the reply guidance: the latest message's
// language, decided in code (langdetect) so the model doesn't drift to English
// on a Hinglish message. English and unknown add nothing (replyRules already
// mirrors the language, and a bare "2" must not override a Hinglish chat).
func languageLine(lang langdetect.Lang) string {
	switch lang {
	case langdetect.Hinglish:
		return "\nLATEST MESSAGE LANGUAGE: Hinglish (Hindi in English letters) — reply in Hinglish."
	case langdetect.Hindi:
		return "\nLATEST MESSAGE LANGUAGE: Hindi (Devanagari) — reply in Hindi in Devanagari."
	}
	return ""
}
