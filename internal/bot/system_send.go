package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/outbound"
)

// SystemReply sends an automatic text to a customer (an order-paid message, an
// order update) from the mode's number and records it, with the same plan gate
// and metering as ManualReply. It honours STOP: a contact opted out of vertical
// (Processor.OptedOutOfMode on the normalized phone) gets nothing
// (ErrOptedOut), and a failed lookup sends nothing either (fail closed). No
// human took over, so the chat is not marked handled and the AI is not paused:
// the customer's next message still gets a reply.
func (p *Processor) SystemReply(ctx context.Context, from SendFrom, vertical, to, text string) error {
	// Checked here as well as in sendText so a web/ig peer costs no opt-out read.
	if notWhatsAppPeer(to) {
		return ErrChannelNotReplyable
	}
	if err := p.optOutGate(ctx, from.WorkspaceID, vertical, to); err != nil {
		return err
	}
	return p.sendText(ctx, from, to, text)
}

// optOutGate refuses a send to a contact opted out of the mode (ErrOptedOut)
// and, failing closed, any send whose opt-out lookup failed (ErrOptOutCheck).
func (p *Processor) optOutGate(ctx context.Context, wsID, vertical, to string) error {
	switch out, err := p.OptedOutOfMode(ctx, wsID, vertical, to); {
	case err != nil:
		return fmt.Errorf("%w: %v", ErrOptOutCheck, err)
	case out:
		return ErrOptedOut
	}
	return nil
}

// sendText sends and records one text to a WhatsApp peer (metered). Peers on a
// non-WhatsApp channel (web widget, Instagram DM) short-circuit with
// ErrChannelNotReplyable: there is no WhatsApp destination.
func (p *Processor) sendText(ctx context.Context, from SendFrom, to, text string) error {
	if notWhatsAppPeer(to) {
		return ErrChannelNotReplyable
	}
	wamid, err := p.sendMetered(ctx, from, to, outbound.Text(text))
	if err != nil {
		return err
	}
	p.convos.RecordOutbound(from.BotID, to, text, wamid, ChannelWhatsApp)
	return nil
}

// notWhatsAppPeer reports a web widget or Instagram conversation key.
func notWhatsAppPeer(to string) bool {
	return strings.HasPrefix(to, "web:") || strings.HasPrefix(to, "ig:")
}
