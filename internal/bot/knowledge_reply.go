package bot

import (
	"strings"
	"unicode"

	"github.com/memaddev/wabot/internal/knowledge"
	"github.com/memaddev/wabot/internal/outbound"
)

// "Teach your bot" on the reply path: the owner's facts go into the prompt, and
// a question the bot couldn't answer is captured (never guessed) and flagged.

// The deterministic customer reply when the model flagged an unanswered
// question but produced nothing visible itself — in the customer's language.
const (
	honestCheckReply         = "Let me check that with the team and get back to you shortly 🙏"
	honestCheckReplyHindi    = "हम टीम से पता करके आपको जल्द ही बताते हैं 🙏"
	honestCheckReplyHinglish = "Hum team se check karke aapko jaldi batate hain 🙏"
)

// hinglishMarkers are common romanized-Hindi words; one in a Latin-script
// message is a strong enough signal for a holding reply.
var hinglishMarkers = map[string]bool{
	"kya": true, "hai": true, "hain": true, "ka": true, "ki": true, "ke": true, "ko": true,
	"mujhe": true, "chahiye": true, "kitna": true, "kitne": true, "kitni": true, "haan": true,
	"han": true, "nahi": true, "nahin": true, "kab": true, "kahan": true, "kaise": true,
	"aap": true, "aapka": true, "aapke": true, "milega": true, "milegi": true, "bhai": true,
	"karna": true, "karo": true, "kar": true, "batao": true, "bataiye": true, "hoga": true,
}

// honestCheckReplyFor picks the holding reply in the customer's language:
// Devanagari → Hindi; Latin with a Hinglish marker → Hinglish; else English.
func honestCheckReplyFor(customerMsg string) string {
	for _, r := range customerMsg {
		if unicode.Is(unicode.Devanagari, r) {
			return honestCheckReplyHindi
		}
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(customerMsg), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		if hinglishMarkers[w] {
			return honestCheckReplyHinglish
		}
	}
	return honestCheckReply
}

// SetKnowledgeStore attaches the facts + unanswered-question store. nil (file
// mode, tests) means no facts in the prompt and nothing recorded.
func (p *Processor) SetKnowledgeStore(k knowledge.Store) { p.knowledge = k }

// loadFacts returns the bot's facts for the prompt. Best-effort: a lookup error
// is logged and the reply goes on without them.
func (p *Processor) loadFacts(b *Bot) []knowledge.Fact {
	if p.knowledge == nil || b.WorkspaceID == "" {
		return nil
	}
	facts, err := p.knowledge.ListFacts(b.WorkspaceID, b.ID)
	if err != nil {
		p.log.Error("load bot knowledge failed, replying without it", "bot", b.Name, "error", err)
		return nil
	}
	return facts
}

// hasUnanswered reports whether the batch carries an unanswered-question signal.
func hasUnanswered(msgs []outbound.Message) bool {
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify && m.Kind == outbound.NotifyUnanswered {
			return true
		}
	}
	return false
}

// flagNotify handles one notify signal for a real customer conversation: an
// unanswered question is recorded for the owner's Teach-your-bot list and
// flagged as an enquiry (so staff see the customer is waiting); any other kind
// is flagged as before.
func (p *Processor) flagNotify(b *Bot, peer, channel string, m outbound.Message, customerMsg, campaignID string) {
	if m.Kind != outbound.NotifyUnanswered {
		note := staffNote(m.Note, customerMsg)
		p.convos.Flag(b.ID, peer, m.Kind, note, m.Intent, campaignID)
		p.log.Info("event flagged for staff", "bot", b.Name, "channel", channel, "from", phoneTail(peer), "kind", m.Kind, "intent", m.Intent)
		return
	}
	question := m.Question
	if question == "" {
		question = customerMsg
	}
	if p.knowledge != nil && b.WorkspaceID != "" {
		if err := p.knowledge.RecordUnanswered(b.WorkspaceID, b.ID, peer, channel, question); err != nil {
			p.log.Error("record unanswered question failed", "bot", b.Name, "error", err)
		}
	}
	note := "Bot couldn't answer: " + knowledge.CleanQuestion(question) + " — reply here, then add the answer in Teach your bot."
	p.convos.Flag(b.ID, peer, "enquiry", note, m.Intent, campaignID)
	p.log.Info("unanswered question captured", "bot", b.Name, "channel", channel, "from", phoneTail(peer))
}
