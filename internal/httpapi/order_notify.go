package httpapi

import (
	"context"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/marketing"
)

// Automatic WhatsApp messages to an order's customer (order paid, order
// lifecycle updates), sent from the order's mode's number in the customer's
// language. The caller looks the bot up once (connectedBot) and passes it on.

// notifyCustomer sends a free-form WhatsApp message to the customer from b, the
// connected bot of the order's mode. The phone may be typed any way; it is
// normalized once here and that value is the send target, the recorded
// conversation key and the opt-out key. Best-effort: it logs and returns on any
// problem (unusable phone, no connected bot in that mode, the contact opted out,
// send failure, 24h-window rejection — OQ-9). Never blocks the order flow and
// never sends from the other mode's number.
func (s *Server) notifyCustomer(ctx context.Context, wsID, vertical string, b *bot.BotConfig, phone, text string) {
	if text == "" || s.processor == nil {
		return
	}
	to := marketing.NormalizePhone(phone)
	if to == "" {
		s.log.Info("order notify skipped: unusable phone", "workspace", wsID, "vertical", vertical)
		return
	}
	if b == nil {
		s.log.Info("order notify skipped: not_connected", "workspace", wsID, "vertical", vertical)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// SystemReply honours the mode's STOP, applies the plan + allowance gate and
	// counts the message; unlike a staff reply it leaves the AI answering.
	if err := s.processor.SystemReply(ctx, b.SendFrom(), vertical, to, text); err != nil {
		s.log.Warn("order WhatsApp notify not sent", "workspace", wsID, "error", err)
	}
}

// connectedBot returns the first bot with a WhatsApp number in one mode of the
// workspace (nil if that mode has none — never another mode's bot).
func (s *Server) connectedBot(wsID, vertical string) *bot.BotConfig {
	bots, err := s.store.ListByWorkspace(wsID, vertical)
	if err != nil {
		return nil
	}
	for i := range bots {
		if bots[i].PhoneNumberID != "" {
			return &bots[i]
		}
	}
	return nil
}

// customerLanguage is the language of the customer's recent turns with b, the
// mode's connected bot (Processor.CustomerLanguage, which normalizes the phone
// to the stored wa_id). No processor, no bot or no history gives Unknown, which
// every fixed line reads as English.
func (s *Server) customerLanguage(b *bot.BotConfig, phone string) langdetect.Lang {
	if s.processor == nil || b == nil {
		return langdetect.Unknown
	}
	return s.processor.CustomerLanguage(b.ID, phone)
}

// orderPaidMessage is the payment confirmation in lang (marketing.OrderPaidMessage).
func orderPaidMessage(o bot.Order, lang langdetect.Lang) string {
	return marketing.OrderPaidMessage(orderNoun(o), firstNameIn(o.CustomerName, lang), formatINR(o.Amount), lang)
}

// noNameCopy stands in for a missing name in a greeting ("Hi there",
// "Namaste ji", "नमस्ते जी").
var noNameCopy = langdetect.Copy{langdetect.English: "there", langdetect.Hinglish: "ji", langdetect.Hindi: "जी"}

// firstNameIn is the customer's first name, or the greeting's stand-in in lang.
func firstNameIn(name string, lang langdetect.Lang) string {
	name = strings.TrimSpace(name)
	if i := strings.IndexByte(name, ' '); i > 0 {
		return name[:i]
	}
	if name == "" {
		return noNameCopy.In(lang)
	}
	return name
}
