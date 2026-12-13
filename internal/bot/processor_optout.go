package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/obs"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/petshop"
)

// WhatsApp STOP / START keywords, per mode (founder 2026-12-10): a STOP to a
// mode's number stops that mode only; START to it lifts only that STOP.

// STOP acknowledgements, one per mode, naming exactly what a STOP to that mode's
// number suppresses. Products: broadcasts (marketing.go campaign send) and the
// automatic order updates (order_lifecycle.go). Pets: broadcasts, counter bills
// (petshop_receipts.go), the reminders consent question and reminders
// (scheduler; the reminders consent is revoked too). Bot replies continue.
// Each says how to come back (START) and comes in the conversation's language.
var (
	optOutConfirmProducts = langdetect.Copy{
		langdetect.English:  "You're unsubscribed — you won't get any more promotions or order updates from us on this number. Reply START anytime to subscribe again. 🙏",
		langdetect.Hinglish: "Aap unsubscribed hain — is number se ab promotions ya order updates nahi aayenge. Dobara judne ke liye START bhejein. 🙏",
		langdetect.Hindi:    "आपको अनसब्सक्राइब कर दिया गया है — इस नंबर से अब प्रमोशन या ऑर्डर अपडेट नहीं आएँगे। दोबारा जुड़ने के लिए START भेजें। 🙏",
	}
	optOutConfirmPets = langdetect.Copy{
		langdetect.English:  "You're unsubscribed — you won't get any more promotions, bills or reminders from us on this number. Reply START anytime to subscribe again. 🙏",
		langdetect.Hinglish: "Aap unsubscribed hain — is number se ab promotions, bills ya reminders nahi aayenge. Dobara judne ke liye START bhejein. 🙏",
		langdetect.Hindi:    "आपको अनसब्सक्राइब कर दिया गया है — इस नंबर से अब प्रमोशन, बिल या रिमाइंडर नहीं आएँगे। दोबारा जुड़ने के लिए START भेजें। 🙏",
	}
)

// optOutConfirmIn is the STOP acknowledgement for the mode in the
// conversation's language (Processor.inboundLang: a bare "STOP" or a tapped
// "Stop promotions" in a Hindi chat gets Hindi).
func optOutConfirmIn(vertical string, lang langdetect.Lang) string {
	if vertical == VerticalPetShop {
		return optOutConfirmPets.In(lang)
	}
	return optOutConfirmProducts.In(lang)
}

// optInConfirm is the one-time acknowledgement sent when a contact who STOPped
// this number texts a START keyword and is subscribed again.
var optInConfirm = langdetect.Copy{
	langdetect.English:  "You're subscribed again — you'll get our updates on this number. Reply STOP anytime to unsubscribe. 🙏",
	langdetect.Hinglish: "Aap dobara subscribed hain — is number par hamare updates aayenge. Unsubscribe karne ke liye kabhi bhi STOP bhejein. 🙏",
	langdetect.Hindi:    "आप फिर से सब्सक्राइब हो गए हैं — इस नंबर पर हमारे अपडेट आएँगे। अनसब्सक्राइब करने के लिए कभी भी STOP भेजें। 🙏",
}

// optInLegacyBlocked answers START from a contact still opted out by the legacy
// all-mode flag (before modes existed), which only staff can lift.
var optInLegacyBlocked = langdetect.Copy{
	langdetect.English:  "You're still unsubscribed from this shop's messages. Please ask the shop to turn them back on. 🙏",
	langdetect.Hinglish: "Aap abhi bhi is shop ke messages se unsubscribed hain. Inhe dobara chalu karwane ke liye shop se baat kijiye. 🙏",
	langdetect.Hindi:    "आप अभी भी इस दुकान के मैसेज से अनसब्सक्राइब हैं। इन्हें फिर से चालू करवाने के लिए दुकान से कहिए। 🙏",
}

// handleStopKeyword auto-unsubscribes a WhatsApp sender who texts a STOP keyword
// (English/Hindi/Hinglish) from this number's MODE (b.Vertical: founder
// 2026-12-10, a STOP to the Pets number stops Pets, not Products) and returns
// true when the message was fully handled, so the caller must NOT fall through
// to the AI. It is deliberately conservative: any precondition miss or non-fatal
// error returns false so a normal reply is never swallowed. WhatsApp-only,
// workspace-scoped, and skipped in file mode (p.optOut nil). Idempotent — a
// contact already opted out of the mode (or of every mode, the legacy flag) is
// acknowledged silently, never re-confirmed.
func (p *Processor) handleStopKeyword(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender) bool {
	if channel != ChannelWhatsApp || b.WorkspaceID == "" || p.optOut == nil {
		return false
	}
	if !isStopRequest(in) && !p.declinesPromotion(ctx, b, in) {
		return false
	}
	phone := marketing.NormalizePhone(in.SenderID)
	if phone == "" {
		return false // unparseable sender — let the normal engine handle it
	}
	already, err := p.optOut.OptedOutOfMode(ctx, b.WorkspaceID, b.Vertical, phone)
	if err != nil {
		p.log.Error("whatsapp opt-out status lookup failed", "bot", b.Name, "error", err)
		return false // a lookup error must never swallow a normal reply
	}
	if already {
		p.revokeScheduledOnOptOut(ctx, b, phone)
		p.log.Info("stop keyword from already-opted-out contact, no re-confirm", "bot", b.Name, "from", phoneTail(in.SenderID))
		return true
	}
	if _, err := p.optOut.RecordModeOptOut(ctx, b.WorkspaceID, b.Vertical, phone, b.ID); err != nil {
		p.log.Error("whatsapp opt-out write failed", "bot", b.Name, "error", err)
		return false // couldn't record it — fall through rather than lie to the user
	}
	p.revokeScheduledOnOptOut(ctx, b, phone)
	p.sendKeywordAck(ctx, b, in, channel, send, optOutConfirmIn(b.Vertical, p.inboundLang(b, in)))
	p.log.Info("whatsapp opt-out recorded via stop", "bot", b.Name, "vertical", b.Vertical, "from", phoneTail(in.SenderID))
	return true
}

// handleStartKeyword re-subscribes a sender who STOPped this number's mode and
// now texts a START keyword: their STOP for the mode is removed and confirmed
// once; on a Pets number the reminders consent that STOP turned off comes back
// on too (ClearModeOptOut, founder 2026-12-11). A legacy all-mode opt-out
// (before modes existed) is not lifted by START: the sender is told, with a
// fixed line, to ask the shop (staff re-subscribe from the CRM). Returns false (normal reply) for anyone who is not opted out of
// the mode — a new customer's "start" is a normal message — and on any error.
func (p *Processor) handleStartKeyword(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender) bool {
	if channel != ChannelWhatsApp || b.WorkspaceID == "" || p.optOut == nil {
		return false
	}
	if in.Interactive || !marketing.IsStartKeyword(in.Body) {
		return false
	}
	phone := marketing.NormalizePhone(in.SenderID)
	if phone == "" {
		return false
	}
	removed, err := p.optOut.ClearModeOptOut(ctx, b.WorkspaceID, b.Vertical, phone, b.ID)
	if err != nil {
		p.log.Error("whatsapp opt-in (start) write failed", "bot", b.Name, "error", err)
		return false
	}
	still, err := p.optOut.OptedOutOfMode(ctx, b.WorkspaceID, b.Vertical, phone)
	if err != nil {
		p.log.Error("whatsapp opt-out status lookup after start failed", "bot", b.Name, "error", err)
		return false
	}
	switch {
	case still: // only the legacy all-mode flag can still block here
		p.sendKeywordAck(ctx, b, in, channel, send, optInLegacyBlocked.In(p.inboundLang(b, in)))
		p.log.Info("start keyword from a legacy all-mode opt-out, not lifted", "bot", b.Name, "vertical", b.Vertical, "from", phoneTail(in.SenderID), "mode_stop_cleared", removed)
		return true
	case !removed:
		return false
	}
	p.sendKeywordAck(ctx, b, in, channel, send, optInConfirm.In(p.inboundLang(b, in)))
	p.log.Info("whatsapp opt-out cleared via start", "bot", b.Name, "vertical", b.Vertical, "from", phoneTail(in.SenderID))
	return true
}

// phoneTail is a phone for logs: its last 4 digits only, never the number.
func phoneTail(phone string) string { return obs.MaskPhone(phone, obs.PhoneLog) }

// sendKeywordAck sends and records the one-line STOP / START acknowledgement.
func (p *Processor) sendKeywordAck(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender, text string) {
	msgID, err := send(ctx, outbound.Text(text))
	if errors.Is(err, ErrWhatsAppNotLive) || errors.Is(err, ErrMessageLimitReached) {
		p.log.Warn("opt-out keyword ack not sent: workspace cannot send", "error", err, "to", phoneTail(in.SenderID))
		return // the opt-out itself is already recorded; the plan gate refusing the ack is expected
	}
	if err != nil {
		p.log.Error("opt-out keyword ack send failed", "error", err, "to", phoneTail(in.SenderID))
		return
	}
	p.convos.RecordOutbound(b.ID, in.SenderID, text, msgID, channel)
}

// scheduledOptOutRevoker is the optional Pets side of a WhatsApp STOP
// (PostgresStore implements it): revoke reminders consent + cancel the mode's
// open scheduled messages. A no-op unless the receiving bot is a Pets bot.
type scheduledOptOutRevoker interface {
	RevokeOnWhatsAppOptOut(ctx context.Context, wsID, vertical, phone string) (int, error)
}

// revokeScheduledOnOptOut runs after the opt-out is recorded (also for an
// already-opted-out contact, so a consent granted since is still revoked). Its
// errors are logged only — the STOP reply is never affected.
func (p *Processor) revokeScheduledOnOptOut(ctx context.Context, b *Bot, phone string) {
	r, ok := p.optOut.(scheduledOptOutRevoker)
	if !ok {
		return
	}
	n, err := r.RevokeOnWhatsAppOptOut(ctx, b.WorkspaceID, b.Vertical, phone)
	if err != nil {
		p.log.Error("revoke scheduled messages on opt-out failed", "bot", b.Name, "error", err)
		return
	}
	if n > 0 {
		p.log.Info("scheduled messages cancelled on opt-out", "bot", b.Name, "count", n)
	}
}

// isStopRequest reports whether this inbound asks to opt out: a whole
// free-text STOP message, a template quick-reply tap whose button text or
// payload is an opt-out (marketing.IsTemplateStopButton), or an interactive
// tap titled with a STOP phrase of two words or more ("Stop offers"). A
// one-word interactive title ("Stop", "Cancel") is a common label, so it
// never counts: treating it as STOP would silently opt the customer out and
// swallow the tap. Shared by the opt-out handler and the campaign-attribution
// guard so the rules can't drift.
func isStopRequest(in Inbound) bool {
	switch {
	case strings.HasPrefix(in.InteractiveID, petshop.ButtonPrefix):
		return false // pet consent taps (pet:* payloads) belong to petConsentGate
	case in.TemplateReply:
		return marketing.IsTemplateStopButton(in.Body) || marketing.IsTemplateStopButton(in.InteractiveID)
	case in.Interactive:
		return strings.Contains(strings.TrimSpace(in.Body), " ") && marketing.IsStopKeyword(in.Body)
	}
	return marketing.IsStopKeyword(in.Body)
}

// campaignTouch is the optional store seam (PostgresStore implements it) that
// tells whether the last thing this number sent the contact was a campaign.
type campaignTouch interface {
	LastOutboundWasCampaign(ctx context.Context, wsID, botID, waID string) (bool, error)
}

// declinesPromotion: a bare "nahi chahiye" typed as the answer to a campaign
// (the last outbound message to the contact) opts out; after anything else it
// is a normal reply about the item just offered.
// Errors and stores without the seam answer false (a normal reply).
func (p *Processor) declinesPromotion(ctx context.Context, b *Bot, in Inbound) bool {
	if in.Interactive || !marketing.IsDeclineKeyword(in.Body) {
		return false
	}
	ct, ok := p.optOut.(campaignTouch)
	if !ok {
		return false
	}
	yes, err := ct.LastOutboundWasCampaign(ctx, b.WorkspaceID, b.ID, in.SenderID)
	if err != nil {
		p.log.Error("last outbound lookup failed", "bot", b.Name, "error", err)
		return false
	}
	return yes
}
