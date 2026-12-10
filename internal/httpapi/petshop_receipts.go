package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
)

// The counter bill's WhatsApp receipt (PET_API.md "Bills"): whether one can be
// queued at all, and how it is shown. The daily caps are enforced atomically by
// the store (bot.CreateCounterBill); the scheduler worker repeats every
// send-time check.

type billReceiptJSON struct {
	Status      string     `json:"status"`
	Reason      string     `json:"reason,omitempty"`
	TemplateKey string     `json:"template_key,omitempty"`
	DueAt       *time.Time `json:"due_at,omitempty"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
}

// planReceipt decides whether the bill's receipt can be queued and, if so, sets
// in.Receipt; otherwise it returns the skip reason. These checks give the
// counter an honest status up front; the store re-applies the daily caps under
// a lock and the worker repeats the send-time checks. A free bill gets no
// receipt, and says so ahead of any other reason.
func (s *Server) planReceipt(ctx context.Context, ps petStore, wsID, phone, language string, in *bot.CounterBillInput, lines []petshop.Line) (string, error) {
	if in.AmountPaise == 0 {
		return petshop.ReceiptSkipZeroTotal, nil
	}
	if skip, err := s.receiptBlocked(ctx, ps, wsID, phone); skip != "" || err != nil {
		return skip, err
	}
	shop := petshop.ReceiptShopName(s.storeNameFor(wsID))
	if shop == "" {
		return petshop.ReceiptSkipShopName, nil
	}
	key, err := approvedReceiptKey(ps, wsID, language)
	if err != nil || key == "" {
		return petshop.ReceiptSkipNoTemplate, err
	}
	payload, err := json.Marshal(scheduler.Payload{BodyParams: petshop.ReceiptParams(
		shop, in.OrderID, time.Now(), lines, in.AmountPaise)})
	if err != nil {
		return "", err
	}
	in.Receipt = &scheduler.Message{Kind: petshop.ReceiptKind, Category: consent.CategoryReceipt,
		TemplateKey: key, Payload: payload}
	return "", nil
}

// receiptBlocked returns why no receipt may be queued for this bill ("" = none).
// An unexpected plan-gate error is returned as an error, never as a reason. The
// daily caps are applied only by the store, under its lock.
func (s *Server) receiptBlocked(ctx context.Context, ps petStore, wsID, phone string) (string, error) {
	if !petshop.ReceiptPhoneOK(phone) {
		return petshop.ReceiptSkipPhone, nil
	}
	if live, err := petLive(ps, wsID); err != nil || !live {
		return petshop.ReceiptSkipNotLive, err
	}
	if skip, err := s.whatsAppPlanSkip(wsID); skip != "" || err != nil {
		return skip, err
	}
	if out, err := ps.OptedOutOfMode(ctx, wsID, bot.VerticalPetShop, phone); err != nil || out {
		return petshop.ReceiptSkipOptedOut, err
	}
	if _, _, _, ok := ps.MarketingCreds(wsID, bot.VerticalPetShop); !ok {
		return petshop.ReceiptSkipNotConnected, nil
	}
	return "", nil
}

// whatsAppPlanSkip is the receipt skip reason from the workspace's WhatsApp plan
// gate for one more real send ("" = allowed): not live, or this month's messages
// used up.
func (s *Server) whatsAppPlanSkip(wsID string) (string, error) {
	if s.processor == nil {
		return "", nil
	}
	switch err := s.processor.CheckWhatsAppSend(wsID, 1); {
	case errors.Is(err, bot.ErrWhatsAppNotLive):
		return petshop.ReceiptSkipWANotLive, nil
	case errors.Is(err, bot.ErrMessageLimitReached):
		return petshop.ReceiptSkipQuota, nil
	default:
		return "", err
	}
}

// approvedReceiptKey picks the approved receipt template — only a sendable pack
// row counts (petshop.Sendable), never an owner template that shares the name
// or a pack row Meta recategorised or that was edited away from our copy.
func approvedReceiptKey(ps petStore, wsID, language string) (string, error) {
	tpls, err := ps.ListMarketingTemplates(wsID, bot.VerticalPetShop)
	if err != nil {
		return "", err
	}
	approved := map[string]bool{}
	for _, t := range tpls {
		if petshop.Sendable(t) {
			approved[t.MetaName()] = true
		}
	}
	return petshop.ReceiptKey(language, approved), nil
}
