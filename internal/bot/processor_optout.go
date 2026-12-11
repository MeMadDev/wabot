package bot

import (
	"context"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
)

// WhatsApp STOP / START keywords, per mode (founder 2026-12-10): a STOP to a
// mode's number stops that mode only; START to it lifts only that STOP.

// STOP acknowledgements, one per mode, naming exactly what a STOP to that mode's
// number suppresses. Products: broadcasts (marketing.go campaign send) and the
// automatic order updates (order_lifecycle.go). Pets: broadcasts, counter-bill
// receipts (petshop_receipts.go), the reminders consent question and reminders
// (scheduler; the reminders consent is revoked too). Bot replies continue.
const (
	optOutConfirmProducts = "You're unsubscribed — you won't get any more promotions or order updates from us on this number. Reply anytime if you need help. 🙏"
	optOutConfirmPets     = "You're unsubscribed — you won't get any more promotions, receipts or reminders from us on this number. Reply anytime if you need help. 🙏"
)

// optOutConfirmFor is the STOP acknowledgement for the receiving bot's mode.
func optOutConfirmFor(vertical string) string {
	if vertical == VerticalPetShop {
		return optOutConfirmPets
	}
	return optOutConfirmProducts
}

// optInConfirm is the one-time acknowledgement sent when a contact who STOPped
// this number texts a START keyword and is subscribed again.
const optInConfirm = "You're subscribed again — you'll get our updates on this number. Reply STOP anytime to unsubscribe. 🙏"

// optInLegacyBlocked answers START from a contact still opted out by the legacy
// all-mode flag (before modes existed), which only staff can lift.
const optInLegacyBlocked = "You're still unsubscribed from this shop's messages. Please ask the shop to turn them back on. 🙏"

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
	if !isWholeMessageStop(in) {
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
	p.sendKeywordAck(ctx, b, in, channel, send, optOutConfirmFor(b.Vertical))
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
		p.sendKeywordAck(ctx, b, in, channel, send, optInLegacyBlocked)
		p.log.Info("start keyword from a legacy all-mode opt-out, not lifted", "bot", b.Name, "vertical", b.Vertical, "from", phoneTail(in.SenderID), "mode_stop_cleared", removed)
		return true
	case !removed:
		return false
	}
	p.sendKeywordAck(ctx, b, in, channel, send, optInConfirm)
	p.log.Info("whatsapp opt-out cleared via start", "bot", b.Name, "vertical", b.Vertical, "from", phoneTail(in.SenderID))
	return true
}

// phoneTail is a phone for logs: its last 4 digits only, never the number.
func phoneTail(phone string) string {
	d := marketing.NormalizePhone(phone)
	if len(d) < 4 {
		return "…"
	}
	return "…" + d[len(d)-4:]
}

// sendKeywordAck sends and records the one-line STOP / START acknowledgement.
func (p *Processor) sendKeywordAck(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender, text string) {
	msgID, err := send(ctx, outbound.Text(text))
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

// isWholeMessageStop reports whether this inbound is a whole free-text STOP
// message. An interactive tap's Body is the button/list-row TITLE (a common
// label like "Cancel"), so it never counts — treating it as STOP would silently
// opt the customer out and swallow the tap, mirroring the interactive-skip
// generateReply applies to template matching. Shared by the opt-out handler and the
// campaign-attribution guard so the interactive exemption can't drift.
func isWholeMessageStop(in Inbound) bool {
	return !in.Interactive && marketing.IsStopKeyword(in.Body)
}
