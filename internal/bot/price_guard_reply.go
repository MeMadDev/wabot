package bot

import (
	"context"
	"strings"
	"unicode"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// The price guard on the reply path: which words are the model's, the one
// correction round, and the hold-back when it still invents a price.

// modelText is the customer-visible text the MODEL wrote in m. References the
// server fills (template, product, catalogue) and staff notifies carry none.
func modelText(m outbound.Message) string {
	switch m.Type {
	case outbound.TypeText:
		return m.Body
	case outbound.TypeImage:
		return m.ImageCaption
	case outbound.TypeDocument:
		return m.DocumentCaption
	case outbound.TypeButtons:
		parts := []string{m.BodyText}
		for _, b := range m.Buttons {
			parts = append(parts, b.Title)
		}
		return strings.Join(parts, "\n")
	case outbound.TypeList:
		parts := []string{m.BodyText, m.ListCTA}
		for _, s := range m.Sections {
			parts = append(parts, s.Title)
			for _, r := range s.Rows {
				parts = append(parts, r.Title+" "+r.Description) // one clause: the row's price belongs to its title
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// correction is the one re-ask: it names the wrong amounts and gives the
// catalogue's own display prices (never raw paise) for the items involved.
func (g *priceGuard) correction(bad []string, replyText, customerMsg string) string {
	var b strings.Builder
	b.WriteString("Your previous reply quoted " + strings.Join(bad, ", ") +
		", which is not a price in the CATALOGUE or the instructions. Never invent a price.")
	listed := 0
	for _, p := range g.named(replyText + "\n" + customerMsg) {
		if p.PriceWithUnit() == "" || listed == maxCorrectionItems {
			continue
		}
		if listed == 0 {
			b.WriteString(" The right prices:")
		}
		listed++
		b.WriteString("\n- " + p.Name + ": " + p.PriceWithUnit())
	}
	b.WriteString("\nA total is a catalogue price × quantity. If a price is not listed, say the team will confirm it." +
		"\nReturn ONLY corrected JSON that follows the OUTPUT FORMAT exactly.")
	return b.String()
}

// guardTurns is how many earlier turns count as the conversation the reply
// answers (the item and quantity often came one message earlier);
// referTurns when the customer points back at one ("woh wala, 2 de do"
// after an "acha" / "aur kuch?" exchange).
const (
	guardTurns = 2
	referTurns = 6
)

// referWords point back at an item named earlier.
var referWords = langdetect.WordSet("woh", "wo", "vo", "voh", "wahi", "vahi", "wohi", "same", "yahi", "usi", "isi",
	"uska", "iska", "usko", "isko", "that", "this", "वो", "वह", "वही", "यही", "उसी", "इसी", "उसका", "इसका")

// refersBack: the message points at an earlier item ("woh wala", "that one",
// "ye wala", "same").
func refersBack(body string) bool {
	words := strings.FieldsFunc(strings.ToLower(body), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) })
	for i, w := range words {
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		if (referWords[w] && (w != "that" && w != "this" || next == "one")) || ((w == "ye" || w == "yeh") && next == "wala") {
			return true
		}
	}
	return false
}

// guardConvo is the conversation the guard reads: the latest customer message
// and the last guardTurns turns before it (referTurns when it refers back),
// customer and bot alike.
func guardConvo(prior []llm.Message, body string) string {
	n := guardTurns
	if refersBack(body) {
		n = referTurns
	}
	parts := []string{body}
	for i := len(prior) - 1; i >= 0 && i >= len(prior)-n; i-- {
		parts = append(parts, prior[i].Text)
	}
	return strings.Join(parts, "\n")
}

// enforcePrices runs the guard on a generated batch (before template/product
// expansion, so only the model's own words are checked). A violation gets ONE
// correction round; if that still quotes an invented amount, the batch is held
// back (holdBack). Returns the batch and the extra tokens used.
func (p *Processor) enforcePrices(ctx context.Context, b *Bot, g *priceGuard, system string, prior []llm.Message, body string, msgs []outbound.Message) ([]outbound.Message, int) {
	convo := guardConvo(prior, body)
	bad, kept := g.check(convo, msgs)
	if len(bad) == 0 {
		return msgs, 0
	}
	said := transcript(msgs)
	history := append(append([]llm.Message(nil), prior...),
		llm.Message{Role: llm.RoleUser, Text: body},
		llm.Message{Role: llm.RoleAssistant, Text: said})
	fixed, tokens, err := generateValidated(ctx, p.llm, p.log, system, history, g.correction(bad, said, body))
	if err != nil {
		p.log.Warn("price guard: invented price held back", "bot", b.Name, "amounts", bad, "tokens", tokens, "correction_error", true)
		return g.holdBack(bad, body, kept), tokens
	}
	out, again := g.holdBackInvented(convo, body, dropRawImages(fixed, p.log))
	if len(again) == 0 {
		p.log.Warn("price guard: invented price corrected", "bot", b.Name, "amounts", bad, "tokens", tokens)
	} else {
		p.log.Warn("price guard: invented price held back", "bot", b.Name, "amounts", again, "tokens", tokens, "correction_error", false)
	}
	return out, tokens
}

// recoverPriced is the plain-text recovery pass with the same price guard: an
// invented amount in it is held back like on the main path.
func (p *Processor) recoverPriced(ctx context.Context, b *Bot, g *priceGuard, factsSection string, lang langdetect.Lang, prior []llm.Message, body string) ([]outbound.Message, int) {
	recovered, tokens := p.recoverPlainText(ctx, b, factsSection, lang, prior, body)
	recovered, bad := g.holdBackInvented(guardConvo(prior, body), body, recovered)
	if len(bad) > 0 {
		p.log.Warn("price guard: invented price held back from recovery", "bot", b.Name, "amounts", bad)
	}
	return recovered, tokens
}

// holdBackInvented checks a batch once and, when it quotes an invented
// amount, returns it held back (holdBack) with the amounts; otherwise the
// batch unchanged and no amounts.
func (g *priceGuard) holdBackInvented(convo, body string, msgs []outbound.Message) ([]outbound.Message, []string) {
	bad, kept := g.check(convo, msgs)
	if len(bad) == 0 {
		return msgs, nil
	}
	return g.holdBack(bad, body, kept), bad
}

// holdBack is the batch sent when an invented price was dropped: what was
// kept, the honest holding line in the customer's language, and a staff flag
// naming the amounts so the owner can answer with the right price. The flag
// says why: an amount no item explains, or (the last check named no item) an
// amount the reply never tied to an item.
func (g *priceGuard) holdBack(bad []string, body string, kept []outbound.Message) []outbound.Message {
	note := priceHoldNote + strings.Join(bad, ", ") + ". Please reply with the right price."
	if g.unnamed {
		note = "Bot held back " + strings.Join(bad, ", ") + priceHoldUnnamedNote
	}
	return append(kept,
		outbound.Text(honestCheckReplyFor(body)),
		outbound.Message{Type: outbound.TypeNotify, Kind: "enquiry", Note: note})
}

// templateTexts is the owner's template wording, for the guard's allowed amounts.
func (b *Bot) templateTexts() []string {
	var out []string
	for _, t := range b.Templates {
		if m, err := t.ToMessage(); err == nil {
			out = append(out, modelText(m))
		}
	}
	return out
}
