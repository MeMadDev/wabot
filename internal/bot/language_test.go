package bot

import (
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/llm"
)

// The holding reply follows the shared detector; unknown is English.
func TestHonestCheckReplyFor(t *testing.T) {
	cases := map[string]string{
		"2":                                  honestCheckReply,
		"Abhi here, do you have puppy food?": honestCheckReply,
		"Shop kitne baje khulta hai?":        honestCheckReplyHinglish,
		"क्या पार्किंग है?": honestCheckReplyHindi,
	}
	for in, want := range cases {
		if got := honestCheckReplyFor(in); got != want {
			t.Errorf("honestCheckReplyFor(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every language but English and Unknown gets one line naming the language
// and its script; the lines already in prod stay byte-identical.
func TestLanguageLine(t *testing.T) {
	for _, l := range []langdetect.Lang{langdetect.English, langdetect.Unknown} {
		if got := languageLine(l); got != "" {
			t.Errorf("%v must add nothing, got %q", l, got)
		}
	}
	if got := languageLine(langdetect.Hindi); got != "\nLATEST MESSAGE LANGUAGE: Hindi (Devanagari) — reply in Hindi in Devanagari."+ownTextLine {
		t.Errorf("Hindi line changed: %q", got)
	}
	if got := languageLine(langdetect.Hinglish); got != "\nLATEST MESSAGE LANGUAGE: Hinglish (Hindi in English letters) — reply in Hinglish." {
		t.Errorf("Hinglish line changed: %q", got)
	}
	cases := map[langdetect.Lang][]string{
		langdetect.Marathi:   {"Marathi", "Devanagari", "reply in Marathi", "not in Hindi"},
		langdetect.Bengali:   {"Bengali script", "Assamese", "same language", "in Bengali script", "not in English letters"},
		langdetect.Gujarati:  {"reply in Gujarati", "Gujarati script"},
		langdetect.Punjabi:   {"reply in Punjabi", "Gurmukhi script"},
		langdetect.Tamil:     {"reply in Tamil", "Tamil script"},
		langdetect.Telugu:    {"reply in Telugu", "Telugu script"},
		langdetect.Kannada:   {"reply in Kannada", "Kannada script"},
		langdetect.Malayalam: {"reply in Malayalam", "Malayalam script"},
		langdetect.Odia:      {"reply in Odia", "Odia script"},
		langdetect.Urdu:      {"Arabic script", "Urdu", "same language", "in Arabic script", "not in English letters"},
	}
	for l, wants := range cases {
		got := languageLine(l)
		if !strings.HasPrefix(got, "\nLATEST MESSAGE LANGUAGE: ") || strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, ownTextLine) {
			t.Errorf("%v: line must be one LATEST MESSAGE LANGUAGE line ending with ownTextLine, got %q", l, got)
		}
		for _, w := range wants {
			if !strings.Contains(got, w) {
				t.Errorf("%v: line %q lacks %q", l, got, w)
			}
		}
	}
	// Detection reaches the line: a Tamil question gets the Tamil line.
	if got := languageLine(langdetect.Detect("Royal Canin விலை?")); !strings.Contains(got, "reply in Tamil") {
		t.Errorf("Tamil question got %q", got)
	}
}

type historyConvos struct {
	*fakeConvos
	turns []llm.Message
}

func (h historyConvos) History(string, string) []llm.Message { return h.turns }

// A fixed line follows the customer's last real language: "ok" after Hindi is
// Hindi; no history or no store is Unknown (read as English); the bot's own
// turns never count.
func TestCustomerLanguage(t *testing.T) {
	user := func(s string) llm.Message { return llm.Message{Role: llm.RoleUser, Text: s} }
	bot := func(s string) llm.Message { return llm.Message{Role: llm.RoleAssistant, Text: s} }
	cases := []struct {
		name  string
		turns []llm.Message
		want  langdetect.Lang
	}{
		{"ok after Hindi", []llm.Message{user("कितना है?"), bot("₹760 है"), user("ok")}, langdetect.Hindi},
		{"latest Tamil", []llm.Message{user("कितना है?"), user("விலை என்ன?")}, langdetect.Tamil},
		{"bot turns ignored", []llm.Message{user("Do you deliver to Noida?"), bot("हाँ, हम डिलीवरी करते हैं"), user("thanks")}, langdetect.English},
		{"only a bot turn", []llm.Message{bot("नमस्ते")}, langdetect.Unknown},
		{"no history", nil, langdetect.Unknown},
	}
	for _, c := range cases {
		p := quietProcessor(historyConvos{newFakeConvos(), c.turns})
		if got := p.CustomerLanguage("b1", "919800000001"); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if got := (&Processor{}).CustomerLanguage("b1", "919800000001"); got != langdetect.Unknown {
		t.Errorf("no store: got %v, want unknown", got)
	}
}
