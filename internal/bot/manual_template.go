package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Sending an approved WhatsApp template from the inbox (PET_TEMPLATES_PLAN S2):
// the only way to reach a customer whose 24-hour window has closed. Which
// templates and values qualify is marketing.InboxSendable / CheckTemplateParams.

var (
	// ErrNoConversation: the number never messaged this bot (or the chat id is
	// not a plain WhatsApp number), so the inbox may not start a conversation.
	ErrNoConversation = errors.New("no inbound message from this number")
	// ErrOptedOut: the customer sent STOP to this mode's number (or opted out of
	// every mode). Detected before any Meta call.
	ErrOptedOut = errors.New("customer opted out of WhatsApp messages from this mode")
	// ErrOptOutCheck: the opt-out lookup failed, so nothing is sent.
	ErrOptOutCheck = errors.New("opt-out check failed")
	// ErrTemplateNotSendable: no such template in this workspace and mode, or it
	// is not marketing.InboxSendable.
	ErrTemplateNotSendable = errors.New("template is not sendable from a chat")
	// ErrMarketingLimit: Meta refused the send under its per-user marketing
	// limit (error 131049).
	ErrMarketingLimit = errors.New("meta per-user marketing limit (131049)")
)

// InboundChecker reports whether a WhatsApp number has messaged a bot.
type InboundChecker interface {
	HasInboundFrom(botID, waID string) (bool, error)
}

// HasInboundFrom reports whether waID has sent this bot at least one WhatsApp
// message (rides the messages (bot_id, wa_id, created_at) index).
func (s *PostgresStore) HasInboundFrom(botID, waID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(context.Background(),
		`select exists (select 1 from messages
		  where bot_id=$1 and wa_id=$2 and direction='in' and channel='whatsapp')`, botID, waID).Scan(&ok)
	return ok, err
}

// TemplateSend is one inbox template send, as resolved by the request.
type TemplateSend struct {
	BotID, PhoneNumberID string
	AdminPaused          bool
	// WorkspaceID meters the send and, with Vertical, scopes the opt-out check.
	WorkspaceID, Vertical string
	// To is the chat's wa_id; it must already be the normalised number.
	To string
	// HasConversation: To has messaged this bot (InboundChecker).
	HasConversation bool
	// Template is the caller's lookup in this workspace + mode; nil = not found.
	Template *marketing.Template
	Params   []string
}

// ManualTemplate sends an approved template to a customer from the inbox and
// returns the text recorded for it (marketing.FreeformMirror of the filled
// template). Refusals, in order, all before any Meta call: a non-WhatsApp peer;
// no connected number or an admin-paused bot; a chat id that is not a
// normalised number or never messaged the bot; an opted-out customer; a
// template not sendable from a chat; invalid values; the plan + allowance gate.
// A Meta 131049 refusal is ErrMarketingLimit. On success the send is counted,
// recorded, the chat marked handled and the AI paused on it.
func (p *Processor) ManualTemplate(ctx context.Context, in TemplateSend) (string, error) {
	if strings.HasPrefix(in.To, "web:") || strings.HasPrefix(in.To, "ig:") {
		return "", ErrChannelNotReplyable
	}
	tg := manualTarget{botID: in.BotID, phoneNumberID: in.PhoneNumberID, wsID: in.WorkspaceID, adminPaused: in.AdminPaused}
	if err := p.checkTarget(tg); err != nil {
		return "", err
	}
	if !canonicalWaID(in.To) || !in.HasConversation {
		return "", ErrNoConversation
	}
	switch out, err := p.OptedOutOfMode(ctx, in.WorkspaceID, in.Vertical, in.To); {
	case err != nil:
		return "", fmt.Errorf("%w: %v", ErrOptOutCheck, err)
	case out:
		return "", ErrOptedOut
	}
	if in.Template == nil || !marketing.InboxSendable(*in.Template) {
		return "", ErrTemplateNotSendable
	}
	t := *in.Template
	params, err := marketing.CheckTemplateParams(t, in.Params)
	if err != nil {
		return "", err
	}
	// InboxSendable + CheckTemplateParams leave nothing FreeformMirror refuses;
	// kept so a future shape rule can't record a mirror that wasn't built.
	mirror, ok := marketing.FreeformMirror(t, params)
	if !ok {
		return "", ErrTemplateNotSendable
	}
	wamid, err := p.meteredSend(ctx, tg, func(ctx context.Context, token string) (string, error) {
		return p.sender.SendTemplate(ctx, token, in.PhoneNumberID, in.To, whatsapp.TemplateMessage{
			Name: t.MetaName(), Language: t.Language, BodyParams: params,
		})
	})
	if err != nil {
		if scheduler.IsPerUserLimitReason(err.Error()) {
			return "", fmt.Errorf("%w: %v", ErrMarketingLimit, err)
		}
		return "", err
	}
	p.convos.RecordOutbound(in.BotID, in.To, mirror.Body, wamid, ChannelWhatsApp)
	p.afterManualSend(in.BotID, in.To, "template")
	return mirror.Body, nil
}

// canonicalWaID reports whether to is a WhatsApp id as Meta sends it: ASCII
// digits already in marketing.NormalizePhone form, never a leading 0.
func canonicalWaID(to string) bool {
	return to != "" && to[0] != '0' && marketing.NormalizePhone(to) == to
}

// OptedOutOfMode reports whether phone opted out of WhatsApp from the mode (or
// every mode). No opt-out store (file mode) = not opted out.
func (p *Processor) OptedOutOfMode(ctx context.Context, wsID, vertical, phone string) (bool, error) {
	if p.optOut == nil {
		return false, nil
	}
	return p.optOut.OptedOutOfMode(ctx, wsID, vertical, marketing.NormalizePhone(phone))
}
