package assistant

import "testing"

// Meera answers a Marathi question in Hindi (both Devanagari), and any other
// Indian script in English, as before.
func TestDetectLanguageRegional(t *testing.T) {
	for q, want := range map[string]string{
		"मला आजच्या ऑर्डर दाखवा, किती आहेत?": LangHindi,
		"இன்றைய ஆர்டர்கள் எத்தனை?":           LangEnglish,
		"आज कितने ऑर्डर आए?":                 LangHindi,
	} {
		if got := DetectLanguage(q); got != want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", q, got, want)
		}
	}
}
