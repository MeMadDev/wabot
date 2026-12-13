package langdetect

import "testing"

func TestDetectScripts(t *testing.T) {
	cases := map[string]Lang{
		// one product question per script
		"வணக்கம், விலை என்ன?":           Tamil,
		"Royal Canin 4kg விலை எவ்வளவு?": Tamil,
		"Royal Canin விலை?":             Tamil,
		"দাম কত?":                       Bengali,
		"রয়েল ক্যানিন খাবারের দাম কত?": Bengali,
		"দাম কিমান?":                    Bengali, // Assamese reads as Bengali script
		"ભાવ શું છે?":                   Gujarati,
		"કૂતરાના ખોરાકનો ભાવ શું છે?":   Gujarati,
		"ధర ఎంత?":                       Telugu,
		"కుక్క ఆహారం ధర ఎంత?":           Telugu,
		"ಬೆಲೆ ಎಷ್ಟು?":                   Kannada,
		"ನಾಯಿ ಆಹಾರದ ಬೆಲೆ ಎಷ್ಟು?":        Kannada,
		"വില എത്ര?":                     Malayalam,
		"നായയുടെ ഭക്ഷണത്തിന്റെ വില എത്രയാണ്?": Malayalam,
		"ਕੀਮਤ ਕੀ ਹੈ?":                  Punjabi,
		"ਕੁੱਤੇ ਦੇ ਖਾਣੇ ਦੀ ਕੀਮਤ ਕੀ ਹੈ?": Punjabi,
		"ଦାମ କେତେ?":                    Odia,
		"କୁକୁର ଖାଦ୍ୟର ଦାମ କେତେ?":       Odia,
		"قیمت کیا ہے؟":                 Urdu,
		"کتے کے کھانے کی قیمت کیا ہے؟": Urdu,
		// Marathi: one marker and no Hindi-only word
		"मला किंमत सांगा, किती आहे?":         Marathi,
		"तुमच्याकडे कुत्र्याचे खाणे आहे का?": Marathi,
		"मला दोन पाकिटे पाहिजेत":             Marathi,
		"डिलिव्हरी कधी होईल?":                Marathi,
		"नाही, नको":                     Marathi,
		"Royal Canin ची किंमत काय आहे?": Marathi,
		// Hindi, including Hindi sentences that carry a Marathi-looking word
		"कितना है?":                     Hindi,
		"कितने का है":                   Hindi,
		"क्या पार्किंग है?":             Hindi,
		"मुझे दो पैकेट चाहिए":           Hindi,
		"इसे ठीक करा दो":                Hindi, // करा marker, दो Hindi-only
		"मला नहीं, धोया है":             Hindi, // मला marker, नहीं/है Hindi-only
		"आप कब तक डिलीवरी कर सकते हैं?": Hindi,
		"नमस्ते":                        Hindi,
		"कुकुरको खानाको मूल्य कति छ?":   Hindi, // Nepali stays Hindi
		// mixed scripts: the script with the most letters
		"Royal Canin का price?": Hindi,
		"दाम? விலை என்ன சொல்லுங்கள்": Tamil,
		"விலை? दाम क्या है बताइए":    Hindi,
		// digits alone are not letters
		"௨": Unknown,
		"२": Unknown,
		"٢": Unknown,
		"🙏": Unknown,
	}
	for in, want := range cases {
		if got := Detect(in); got != want {
			t.Errorf("Detect(%q) = %v, want %v", in, got, want)
		}
	}
}

// A tie between scripts goes to the earlier one in the table (Devanagari first).
func TestDetectScriptTie(t *testing.T) {
	if got := Detect("दा தா"); got != Hindi {
		t.Errorf("tie = %v, want hindi", got)
	}
	if got := Detect("தா দা"); got != Bengali {
		t.Errorf("tie = %v, want bengali", got)
	}
}

func TestForConversation(t *testing.T) {
	cases := []struct {
		name   string
		latest string
		prior  []string
		want   Lang
	}{
		{"ok after Hindi", "ok", []string{"कितना है?"}, Hindi},
		{"2 after Tamil", "2", []string{"விலை என்ன?"}, Tamil},
		{"STOP after Hinglish", "STOP", []string{"Royal Canin ka price kya hai?"}, Hinglish},
		{"thanks ji after Marathi", "thanks ji", []string{"मला किंमत सांगा, किती आहे?"}, Marathi},
		{"three English words switch", "price list please", []string{"कितना है?"}, English},
		{"no history, short English", "ok", nil, English},
		{"no history, no letters", "👍", nil, Unknown},
		{"newest real turn wins", "ok", []string{"விலை என்ன?", "कितना है?", "yes", "👍"}, Hindi},
		{"only short turns before", "ok", []string{"hi", "2"}, English},
		{"latest Tamil stays", "விலை?", []string{"कितना है?"}, Tamil},
		{"short Hinglish is decisive", "hai?", []string{"Do you deliver to Noida?"}, Hinglish},
	}
	for _, c := range cases {
		if got := ForConversation(c.latest, c.prior); got != c.want {
			t.Errorf("%s: ForConversation(%q, %q) = %v, want %v", c.name, c.latest, c.prior, got, c.want)
		}
	}
}

func TestSettled(t *testing.T) {
	cases := []struct {
		msg  string
		lang Lang
		ok   bool
	}{
		{"ok", English, false}, {"thanks ji", English, false}, {"price list please", English, true},
		{"👍", Unknown, false}, {"hai?", Hinglish, true}, {"நன்றி", Tamil, true}, {"ठीक", Hindi, true},
	}
	for _, c := range cases {
		if l, ok := Settled(c.msg); l != c.lang || ok != c.ok {
			t.Errorf("Settled(%q) = %v, %v; want %v, %v", c.msg, l, ok, c.lang, c.ok)
		}
	}
}

func TestCopyIn(t *testing.T) {
	full := Copy{English: "en", Hindi: "hi", Hinglish: "hl", Tamil: "ta"}
	enHi := Copy{English: "en", Hindi: "hi"}
	cases := []struct {
		c    Copy
		lang Lang
		want string
	}{
		{full, Tamil, "ta"}, {full, Hinglish, "hl"}, {full, Unknown, "en"},
		{enHi, Marathi, "hi"}, {enHi, Hinglish, "en"}, {enHi, Gujarati, "en"}, {enHi, Urdu, "en"},
		{Copy{English: "en"}, Marathi, "en"},
	}
	for _, c := range cases {
		if got := c.c.In(c.lang); got != c.want {
			t.Errorf("%v.In(%v) = %q, want %q", c.c, c.lang, got, c.want)
		}
	}
}

func TestLangString(t *testing.T) {
	for l, want := range map[Lang]string{Unknown: "unknown", English: "english", Marathi: "marathi", Urdu: "urdu", Lang(99): "unknown", Lang(-1): "unknown"} {
		if got := l.String(); got != want {
			t.Errorf("Lang(%d).String() = %q, want %q", int(l), got, want)
		}
	}
}

// Every Marathi marker alone marks Marathi, and every Hindi-only word next to a
// marker keeps the message Hindi. The lists are typed here, not read from the
// maps, so dropping an entry fails.
func TestDevanagariLists(t *testing.T) {
	markers := []string{"आहे", "आहेत", "आहात", "आहोत", "नाही", "नाहीत", "काय", "मला", "मी", "तुम्ही",
		"तुम्हाला", "आम्ही", "आम्हाला", "आणि", "पाहिजे", "पाहिजेत", "हवे", "हवी", "हवंय", "कसे", "कसा",
		"कशी", "करा", "द्या", "मिळेल", "मिळतील", "सांगा", "किंमत", "तुमचा", "तुमची", "तुमचे", "आमचा",
		"आमची", "आमचे", "नको", "कधी", "कुठे", "किती", "झाले", "होईल"}
	hindi := []string{"है", "हैं", "हूँ", "हूं", "नहीं", "क्या", "मुझे", "मेरा", "मेरी", "मेरे", "आप", "आपका",
		"आपकी", "आपके", "कितना", "कितने", "कितनी", "चाहिए", "में", "था", "थी", "थे", "रहा", "रही", "रहे",
		"सकता", "सकते", "सकती", "कैसे", "कब", "कहाँ", "कहां", "बताओ", "बताइए", "बताइये", "करो", "करें",
		"दो", "दीजिए", "दीजिये", "और", "भी", "को", "से", "हम", "हमें", "यह", "वह", "कीमत", "मिलेगा",
		"मिलेगी", "होगा", "होगी"}
	if len(markers) != len(marathiMarkers) || len(hindi) != len(hindiOnly) {
		t.Errorf("lists changed: %d markers, %d Hindi-only words; update this test", len(marathiMarkers), len(hindiOnly))
	}
	for _, m := range markers {
		if got := Detect("ठीक " + m); got != Marathi {
			t.Errorf("marker %q: got %v, want marathi", m, got)
		}
	}
	for _, h := range hindi {
		if got := Detect("मला " + h); got != Hindi {
			t.Errorf("Hindi-only %q next to a marker: got %v, want hindi", h, got)
		}
	}
}
