package bot

import (
	"fmt"

	"github.com/memaddev/wabot/internal/langdetect"
)

// Fixed customer lines of the reply path, in English, Hinglish and Hindi
// (founder 2026-12-13): Marathi reads Hindi, every other language English
// (langdetect.Copy). The language is the conversation's (conversationLang).

// fallbackReply is sent when the generator can't produce a valid reply after
// the correction loop, so the user is never left hanging.
const fallbackReply = "Sorry, I'm having a little trouble right now 🙏 Let me connect you with a teammate who can help."

var fallbackReplyCopy = langdetect.Copy{
	langdetect.English:  fallbackReply,
	langdetect.Hinglish: "Sorry, abhi thodi dikkat aa rahi hai 🙏 Hum aapko team ke kisi member se connect kar rahe hain.",
	langdetect.Hindi:    "माफ़ कीजिए, अभी थोड़ी दिक्कत आ रही है 🙏 हम आपको टीम के किसी सदस्य से जोड़ रहे हैं।",
}

// mediaAckCopy acknowledges an inbound media message. We don't process media
// in v1, so a human is flagged and the customer is never left on read. In
// English and Hinglish %s is the kind ("voice note"); in Hindi it is the whole
// "got your …" phrase (mediaGotHindi), because the verb agrees with the noun's
// gender ("आपकी फ़ोटो मिल गई", "आपका वीडियो मिल गया").
var mediaAckCopy = langdetect.Copy{
	langdetect.English:  "Thanks — got your %s 🙏 A team member will take a look and reply here shortly.",
	langdetect.Hinglish: "Thanks — aapka %s mil gaya 🙏 Team ka koi member dekh kar jaldi yahin reply karega.",
	langdetect.Hindi:    "धन्यवाद — %s 🙏 टीम का कोई सदस्य देखकर जल्द ही यहीं जवाब देगा।",
}

// mediaGotHindi is "got your <kind>" in Hindi per whatsapp media kind (the
// nouns of whatsapp.mediaNoun; TestMediaGotHindiCoversEveryKind keeps them in step).
var mediaGotHindi = map[string]string{
	"voice note":   "आपका वॉइस नोट मिल गया",
	"photo":        "आपकी फ़ोटो मिल गई",
	"document":     "आपका डॉक्यूमेंट मिल गया",
	"video":        "आपका वीडियो मिल गया",
	"sticker":      "आपका स्टिकर मिल गया",
	"location":     "आपकी लोकेशन मिल गई",
	"contact card": "आपका कॉन्टैक्ट कार्ड मिल गया",
}

// mediaGotHindiOther is the Hindi phrase for a kind not in mediaGotHindi.
const mediaGotHindiOther = "आपका मैसेज मिल गया"

// mediaAck is the media acknowledgement in lang for the kind.
func mediaAck(kind string, lang langdetect.Lang) string {
	tmpl := mediaAckCopy.In(lang)
	if tmpl != mediaAckCopy[langdetect.Hindi] {
		return fmt.Sprintf(tmpl, kind)
	}
	got, ok := mediaGotHindi[kind]
	if !ok {
		got = mediaGotHindiOther
	}
	return fmt.Sprintf(tmpl, got)
}
