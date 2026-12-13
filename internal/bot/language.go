package bot

import (
	"strings"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/marketing"
)

// languageLines is the last line of the reply guidance: the latest message's
// language, decided in code (langdetect) so the model doesn't drift to English.
// English and unknown add nothing (replyRules already mirrors the language,
// and a bare "2" must not override a Hinglish chat). Bengali and Arabic script
// each carry more than one language, so those lines name the script and let
// the model mirror the language.
var languageLines = map[langdetect.Lang]string{
	langdetect.Hinglish:  "\nLATEST MESSAGE LANGUAGE: Hinglish (Hindi in English letters) — reply in Hinglish.",
	langdetect.Hindi:     "\nLATEST MESSAGE LANGUAGE: Hindi (Devanagari) — reply in Hindi in Devanagari.",
	langdetect.Marathi:   "\nLATEST MESSAGE LANGUAGE: Marathi (Devanagari) — reply in Marathi, in Devanagari, not in Hindi.",
	langdetect.Bengali:   "\nLATEST MESSAGE LANGUAGE: Bengali script (Bengali or Assamese) — reply in the same language, in Bengali script, not in English letters.",
	langdetect.Gujarati:  "\nLATEST MESSAGE LANGUAGE: Gujarati (Gujarati script) — reply in Gujarati, in Gujarati script.",
	langdetect.Punjabi:   "\nLATEST MESSAGE LANGUAGE: Punjabi (Gurmukhi script) — reply in Punjabi, in Gurmukhi script.",
	langdetect.Tamil:     "\nLATEST MESSAGE LANGUAGE: Tamil (Tamil script) — reply in Tamil, in Tamil script.",
	langdetect.Telugu:    "\nLATEST MESSAGE LANGUAGE: Telugu (Telugu script) — reply in Telugu, in Telugu script.",
	langdetect.Kannada:   "\nLATEST MESSAGE LANGUAGE: Kannada (Kannada script) — reply in Kannada, in Kannada script.",
	langdetect.Malayalam: "\nLATEST MESSAGE LANGUAGE: Malayalam (Malayalam script) — reply in Malayalam, in Malayalam script.",
	langdetect.Odia:      "\nLATEST MESSAGE LANGUAGE: Odia (Odia script) — reply in Odia, in Odia script.",
	langdetect.Urdu:      "\nLATEST MESSAGE LANGUAGE: Arabic script (usually Urdu) — reply in the same language, in Arabic script, not in English letters.",
}

// ownTextLine follows the line for every non-Latin script: a product card or
// list carries catalogue text (often English), so the model must add words of
// its own in the customer's language (live eval 2026-12-13: a Bengali question
// got only an English card).
const ownTextLine = " Write at least one short line of your own in that language, even next to a product card or list."

func languageLine(lang langdetect.Lang) string {
	line, ok := languageLines[lang]
	if !ok || lang == langdetect.Hinglish {
		return line
	}
	return line + ownTextLine
}

// CustomerLanguage is the language for a fixed line sent to waID outside the
// reply to a fresh message (order paid, order update, consent ask):
// langdetect.ForConversation over the customer's own turns in the recent
// history. A phone is normalized to the stored wa_id first. A web:/ig: peer is
// kept as is: NormalizePhone would keep any 8+ digits of a web session id and
// read the wrong conversation. No history gives Unknown (read as English).
func (p *Processor) CustomerLanguage(botID, waID string) langdetect.Lang {
	if p.convos == nil {
		return langdetect.Unknown
	}
	if n := marketing.NormalizePhone(waID); n != "" && !strings.Contains(waID, ":") {
		waID = n
	}
	return langdetect.ForConversation("", customerTurns(p.convos.History(botID, waID)))
}

// inboundLang is the language for a fixed line answering in (a STOP or START
// acknowledgement, a media ack, a consent tap reply, a catalogue page):
// conversationLang over the message and the customer's earlier turns. History
// (one read) is consulted only when the message does not settle it; it already
// holds in as its newest turn.
func (p *Processor) inboundLang(b *Bot, in Inbound) langdetect.Lang {
	if l, ok := langdetect.Settled(in.Body); (ok && !in.Interactive) || p.convos == nil {
		return l
	}
	history := p.convos.History(b.ID, in.SenderID)
	if n := len(history); n > 0 && history[n-1].Role == llm.RoleUser && history[n-1].Text == in.Body {
		history = history[:n-1]
	}
	return conversationLang(in.Body, in.Interactive, customerTurns(history), langdetect.Detect(in.Body))
}

// conversationLang is the language of our fixed lines for this turn:
// langdetect.ForConversation over the message (detected as l) and the
// customer's earlier turns. A tap (button or list row) carries our own label,
// so it settles nothing; its text decides only when no earlier turn does.
func conversationLang(body string, tap bool, prior []string, l langdetect.Lang) langdetect.Lang {
	if !tap {
		return langdetect.ForConversation(body, prior)
	}
	if c := langdetect.ForConversation("", prior); c != langdetect.Unknown {
		return c
	}
	return l
}

// turnLang is conversationLang for a reply turn: body (a tap or not) after
// the prior history.
func turnLang(body string, tap bool, prior []llm.Message) langdetect.Lang {
	return conversationLang(body, tap, customerTurns(prior), langdetect.Detect(body))
}

// How transcript records the buttons or rows a message offered;
// customerTurns reads them back to recognise a tap.
const (
	optionsOpen  = " [options: "
	optionSep    = ", "
	optionsClose = "]"
)

// customerTurns is the customer's own texts in msgs, oldest first. A turn
// that is exactly one of the options the bot offered earlier (a tapped button
// or list row; transcript records them as "[options: a, b]") is our label, not
// the customer's language, and is skipped. Any other turn is kept, even when
// the bot used the same words ("नमस्ते" after a Hindi campaign).
func customerTurns(msgs []llm.Message) []string {
	var out, offered []string
	for _, m := range msgs {
		if m.Role != llm.RoleUser {
			offered = append(offered, offeredOptions(m.Text)...)
			continue
		}
		if t := strings.TrimSpace(m.Text); t != "" && !isOffered(offered, t) {
			out = append(out, m.Text)
		}
	}
	return out
}

// offeredOptions returns each "[options: …]" list in a bot turn's transcript,
// wrapped as ", a, b, " so a whole label is matched by its separators even
// when it holds ", " itself ("Yes, remind me").
func offeredOptions(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		i := strings.LastIndex(line, optionsOpen)
		if i < 0 || !strings.HasSuffix(line, optionsClose) {
			continue
		}
		out = append(out, optionSep+line[i+len(optionsOpen):len(line)-len(optionsClose)]+optionSep)
	}
	return out
}

// isOffered reports whether turn is one whole label of an offered list.
func isOffered(offered []string, turn string) bool {
	for _, o := range offered {
		if strings.Contains(o, optionSep+turn+optionSep) {
			return true
		}
	}
	return false
}
