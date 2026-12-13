package bot

import (
	"context"
	"strings"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// The pet shop reminders-consent buttons on the inbound path (PETSHOP_PLAN §3):
// a customer's own "Yes, remind me" tap grants reminders; "No thanks" / "Stop
// reminders" revoke reminders ONLY (bills keep sending). Typed text never lands
// here — "cancel"/"stop" are STOP keywords handled by handleStopKeyword as a full
// opt-out. Inert for every other tap and every non-pet workspace.

// petConsentRecorder records a customer's own consent tap (PostgresStore).
// handled=false when the workspace is not a granted pet shop, the sender has no customer
// profile there, or the tap doesn't reply to a message we sent that customer.
type petConsentRecorder interface {
	RecordPetConsentTap(ctx context.Context, wsID, vertical, phone, replyToID string, granted bool) (handled bool, err error)
}

var _ petConsentRecorder = (*PostgresStore)(nil)

// petConsentGate owns every tap on a pet consent button (the pet: id namespace
// is reserved — outbound.Validate refuses it in owner templates and AI replies),
// so it returns true for all of them: a tap that is recorded gets the fixed
// acknowledgement; one that can't be recorded is logged and dropped, never
// handed to the reply engine. Any other message costs one prefix check.
func (p *Processor) petConsentGate(ctx context.Context, b *Bot, in Inbound, channel string, send InboundSender) bool {
	if channel != ChannelWhatsApp || b.WorkspaceID == "" || !strings.HasPrefix(in.InteractiveID, petshop.ButtonPrefix) {
		return false
	}
	tap := petshop.ParseConsentTap(in.InteractiveID)
	rec, ok := p.profiles.(petConsentRecorder)
	phone := marketing.NormalizePhone(in.SenderID)
	if tap == petshop.TapNone || !ok || phone == "" {
		p.log.Info("pet button tap ignored", "bot", b.Name, "id", in.InteractiveID)
		return true
	}
	handled, err := rec.RecordPetConsentTap(ctx, b.WorkspaceID, verticalFor(b), phone, in.ReplyToID, tap == petshop.TapGrant)
	if err != nil {
		p.log.Error("pet consent tap not recorded", "bot", b.Name, "error", err)
		return true
	}
	if !handled {
		p.log.Info("pet consent tap not applied (not a pet shop customer, or not a reply to our message)", "bot", b.Name)
		return true
	}
	reply := petshop.ConsentReply(tap, p.inboundLang(b, in))
	if msgID, serr := send(ctx, outbound.Text(reply)); serr != nil {
		p.log.Warn("pet consent ack not sent", "bot", b.Name, "error", serr)
	} else {
		p.convos.RecordOutbound(b.ID, in.SenderID, reply, msgID, channel)
	}
	p.log.Info("pet reminders consent tap recorded", "bot", b.Name, "granted", tap == petshop.TapGrant)
	return true
}

// RecordPetConsentTap sets the customer's reminders consent from their own tap
// (source customer_tap — the only source that may re-grant a customer's revoke).
// The tap must reply to a message we sent this customer (replyToID = WhatsApp's
// context.id: a free-form message from one of the workspace's bots, or a
// scheduled template): a button can't be replayed from anywhere else. A revoke
// also cancels their open reminder rows (SetConsent). It needs a tap on a Pets
// bot (vertical = the receiving bot's mode, not the workspace's active mode: the
// Pets number keeps working while the owner is in Products) AND a granted
// pet_shop entitlement (products.VerticalGranted).
func (s *PostgresStore) RecordPetConsentTap(ctx context.Context, wsID, vertical, phone, replyToID string, granted bool) (bool, error) {
	if replyToID == "" || vertical != VerticalPetShop {
		return false, nil
	}
	var profileID string
	var entitled, ours bool
	err := s.pool.QueryRow(ctx, `
		select coalesce(cp.id::text, ''),
		       exists (select 1 from workspace_products wp
		                where wp.workspace_id = w.id and wp.sku = $4 and wp.state = any($5)),
		       exists (select 1 from messages m join bots b on b.id = m.bot_id
		                where b.workspace_id = w.id and m.direction = 'out'
		                  and m.wa_message_id = $3 and m.wa_id = $2)
		       or exists (select 1 from scheduled_messages sm
		                   where sm.workspace_id = w.id and sm.customer_profile_id = cp.id
		                     and sm.wa_message_id = $3)
		  from workspaces w
		  left join customer_profiles cp on cp.workspace_id = w.id and cp.phone_normalized = $2
		 where w.id = $1`, wsID, phone, replyToID, string(products.PetShop), grantedStates()).
		Scan(&profileID, &entitled, &ours)
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !entitled || profileID == "" || !ours {
		return false, nil
	}
	st := consent.StatusRevoked
	if granted {
		st = consent.StatusGranted
	}
	_, _, err = s.SetConsent(ctx, consent.Consent{WorkspaceID: wsID, CustomerProfileID: profileID,
		Category: consent.CategoryReminders, Status: st, Source: consent.SourceCustomerTap})
	return err == nil, err
}

// grantedStates is products.VerticalGrantedStates as SQL text values.
func grantedStates() []string {
	out := make([]string, len(products.VerticalGrantedStates))
	for i, st := range products.VerticalGrantedStates {
		out[i] = string(st)
	}
	return out
}

// SendConsentAsk sends the in-window "Want reminders?" question (two pet consent
// buttons) from the bot's number, in the customer's language (CustomerLanguage).
// Plan + allowance gated and counted like every real send; unlike a staff reply
// it does not pause the bot on the thread.
// WhatsApp rejects it outside the 24-hour window, so callers check that first.
func (p *Processor) SendConsentAsk(ctx context.Context, from SendFrom, to, shop string) error {
	msg := petshop.ConsentAsk(shop, p.CustomerLanguage(from.BotID, to))
	if err := msg.ValidateSend(); err != nil {
		return whatsapp.NotSent(err)
	}
	wamid, err := p.sendMetered(ctx, from, to, msg)
	if err != nil {
		return err
	}
	p.convos.RecordOutbound(from.BotID, to, transcript([]outbound.Message{msg}), wamid, ChannelWhatsApp)
	return nil
}
