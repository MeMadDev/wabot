package bot

// Alerter tells the owner their bot stopped answering real customers because the
// plan is not live or this month's messages are used up (reason is
// ErrWhatsAppNotLive or ErrMessageLimitReached). It must return at once: it is
// called on the reply path. cmd/server wires it to internal/notify.
type Alerter interface {
	BotStopped(botID, workspaceID string, reason error)
}

// SetAlerter attaches the bot-stopped alert; nil turns it off.
func (p *Processor) SetAlerter(a Alerter) { p.alerter = a }
