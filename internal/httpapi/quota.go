package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// skuMessagePack tags message-pack orders in Razorpay notes + billing intents.
// Not a product SKU: packs top up the WhatsApp allowance, they don't unlock a pillar.
const skuMessagePack = "message_pack"

// quotaStore is the persistence the allowance + message-pack flow needs.
// PostgresStore implements it; file mode doesn't (then everything is unmetered).
type quotaStore interface {
	bot.SendQuota
	AddMessagePack(wsID string, messages int, amountPaise int64, source, ref string) (bool, error)
	SaveBillingIntent(in bot.BillingIntent) error
	BillingIntent(razorpayID string) (bot.BillingIntent, error)
}

func (s *Server) quotaStore() (quotaStore, bool) {
	q, ok := s.store.(quotaStore)
	return q, ok
}

// checkWhatsAppSend is the HTTP side of the plan + allowance gate (same rules
// the processor applies to bot replies). nil processor (tests/dev) => allowed.
func (s *Server) checkWhatsAppSend(wsID string, n int) error {
	if s.processor == nil {
		return nil
	}
	return s.processor.CheckWhatsAppSend(wsID, n)
}

func (s *Server) recordWhatsAppSends(wsID string, n int) {
	if s.processor != nil {
		s.processor.RecordWhatsAppSends(wsID, n)
	}
}

// writeSendGateErr maps a gate refusal to a 402 the CRM understands and reports
// whether it handled err. Not live → the standard paywall body (go live on
// /billing). Limit reached → code "message_limit", which opens the message-pack popup.
func writeSendGateErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, bot.ErrWhatsAppNotLive):
		writeJSON(w, http.StatusPaymentRequired, map[string]any{
			"error":       "WhatsApp isn't live on your account yet. Go live to message real customers — Test chat stays free.",
			"code":        "whatsapp_not_live",
			"product":     string(products.WhatsApp),
			"upgrade_url": "/billing",
		})
		return true
	case errors.Is(err, bot.ErrMessageLimitReached):
		writeJSON(w, http.StatusPaymentRequired, map[string]any{
			"error": "You've used all your WhatsApp messages for this month. Add a message pack to keep replying.",
			"code":  "message_limit",
		})
		return true
	}
	return false
}

// usageView is the allowance as the CRM shows it.
type usageView struct {
	bot.Allowance
	Limit          int   `json:"limit"`
	Remaining      int   `json:"remaining"`
	Blocked        bool  `json:"blocked"`  // real sends are refused right now
	Enforced       bool  `json:"enforced"` // the gate is on (kill switch)
	PackSize       int   `json:"pack_size"`
	PackPricePaise int64 `json:"pack_price_paise"`
	MaxPacks       int   `json:"max_packs"`
	CanBuy         bool  `json:"can_buy"` // online payment is configured
	Metered        bool  `json:"metered"` // false in file mode
}

func (s *Server) usageViewFor(wsID string) (usageView, error) {
	v := usageView{
		Enforced: bot.EnforceWhatsAppPlan, PackSize: bot.MessagePackSize,
		PackPricePaise: bot.MessagePackPricePaise, MaxPacks: bot.MaxPacksPerPurchase,
		CanBuy: s.billing != nil,
	}
	q, ok := s.quotaStore()
	if !ok {
		return v, nil
	}
	a, err := q.WhatsAppAllowance(wsID)
	if err != nil {
		return v, err
	}
	v.Allowance, v.Metered = a, true
	v.Limit, v.Remaining = a.Limit(), a.Remaining()
	v.Blocked = a.Check(1) != nil
	return v, nil
}

// GET /api/usage/whatsapp — this month's WhatsApp messages for the caller's workspace.
func (s *Server) getWhatsAppUsage(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errorString("no workspace"))
		return
	}
	v, err := s.usageViewFor(wsID)
	if err != nil {
		s.log.Error("whatsapp usage lookup failed", "workspace", wsID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("couldn't load your message usage"))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// errPaymentsOff is what every checkout says when the platform Razorpay keys
// aren't configured — the CRM shows it instead of a failed payment.
const errPaymentsOff = errorString("Online payment isn't enabled yet — contact us and we'll set it up for you.")

// billingOverviewStore is the read side behind the CRM "My subscription" view.
type billingOverviewStore interface {
	BillingOverview(wsID string) (bot.BillingOverview, error)
}

// GET /api/billing/overview — the caller's subscriptions (start date, last
// payment), message packs, this month's daily sends and payment history.
// Read-only and bound to the caller's workspace.
func (s *Server) getBillingOverview(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errorString("no workspace"))
		return
	}
	resp := map[string]any{
		"can_buy":       s.billing != nil,
		"subscriptions": []bot.SubscriptionDetail{},
		"packs":         []bot.MessagePackRecord{},
		"daily":         []bot.DailyWhatsAppUsage{},
		"payments":      []products.BillingRecord{},
	}
	if ovs, ok := s.store.(billingOverviewStore); ok {
		ov, err := ovs.BillingOverview(wsID)
		if err != nil {
			s.log.Error("billing overview failed", "workspace", wsID, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString("couldn't load your subscription"))
			return
		}
		resp["subscriptions"], resp["packs"], resp["daily"] = ov.Subscriptions, ov.Packs, ov.Daily
	}
	if es, ok := s.entitlementStore(); ok {
		recs, err := es.BillingHistory(wsID)
		if err != nil {
			s.log.Error("billing history failed", "workspace", wsID, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString("couldn't load your payments"))
			return
		}
		// Customers see money movements only; admin adjustments are internal notes.
		pays := []products.BillingRecord{}
		for _, rec := range recs {
			if rec.Kind != products.KindAdjustment {
				pays = append(pays, rec)
			}
		}
		resp["payments"] = pays
	}
	writeJSON(w, http.StatusOK, resp)
}

// POST /api/billing/messages/checkout {packs} — a one-time Razorpay order for
// packs × 1,000 messages. The amount is set here, never by the client, and the
// intent is stored so verification credits exactly what was paid for.
func (s *Server) messagePackCheckout(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errPaymentsOff)
		return
	}
	q, ok := s.quotaStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	var body struct {
		Packs int `json:"packs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Packs < 1 || body.Packs > bot.MaxPacksPerPurchase {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("choose between 1 and %d packs", bot.MaxPacksPerPurchase))
		return
	}
	amount := int64(body.Packs) * bot.MessagePackPricePaise
	ref := fmt.Sprintf("msgpack_%d_%d", body.Packs, time.Now().UnixNano())
	intent, err := s.billing.CreateIntent(r.Context(), payment.Order{
		Ref: ref, Amount: amount, Currency: "INR", Customer: emailFromCtx(r.Context()),
		Notes: map[string]string{"workspace_id": wsID, "sku": skuMessagePack, "packs": strconv.Itoa(body.Packs)},
	})
	if err != nil {
		s.log.Error("message pack checkout: create order failed", "error", err)
		writeErr(w, http.StatusBadGateway, errorString("Payment is temporarily unavailable. Please try again in a moment."))
		return
	}
	orderID, _ := intent.Params["razorpay_order_id"].(string)
	if orderID == "" {
		s.log.Error("message pack checkout: provider returned no order id")
		writeErr(w, http.StatusBadGateway, errorString("Payment is temporarily unavailable. Please try again in a moment."))
		return
	}
	if err := q.SaveBillingIntent(bot.BillingIntent{
		RazorpayID: orderID, WorkspaceID: wsID, Kind: skuMessagePack, Packs: body.Packs, AmountPaise: amount,
	}); err != nil {
		s.log.Error("message pack checkout: save intent failed", "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("couldn't start checkout — please try again"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": "order", "ref": ref, "amount": amount, "currency": "INR", "packs": body.Packs,
		"key_id": intent.Params["key_id"], "razorpay_order_id": orderID,
	})
}

// POST /api/billing/messages/verify {razorpay_order_id, razorpay_payment_id,
// razorpay_signature} — signature-verified, then the stored intent's packs are
// credited. Idempotent with the webhook (same order id = same credit).
func (s *Server) messagePackVerify(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("billing is not configured"))
		return
	}
	q, ok := s.quotaStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	var body struct {
		RazorpayOrderID   string `json:"razorpay_order_id"`
		RazorpayPaymentID string `json:"razorpay_payment_id"`
		RazorpaySignature string `json:"razorpay_signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in, err := q.BillingIntent(body.RazorpayOrderID)
	if err != nil || in.Kind != skuMessagePack || in.WorkspaceID != wsID {
		writeErr(w, http.StatusBadRequest, errorString("this payment doesn't match a message-pack checkout on your account"))
		return
	}
	res, err := s.billing.Verify(r.Context(), body.RazorpayOrderID, map[string]any{
		"razorpay_order_id":   body.RazorpayOrderID,
		"razorpay_payment_id": body.RazorpayPaymentID,
		"razorpay_signature":  body.RazorpaySignature,
	})
	if err != nil || !res.Paid {
		writeErr(w, http.StatusBadRequest, errorString("payment could not be verified"))
		return
	}
	if err := s.creditMessagePack(q, in); err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("payment received but couldn't add the messages — contact support"))
		return
	}
	v, _ := s.usageViewFor(wsID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": in.Packs * bot.MessagePackSize, "usage": v})
}

// creditMessagePack adds a paid pack exactly once (keyed by the Razorpay order id)
// and writes the billing ledger on the first credit only.
func (s *Server) creditMessagePack(q quotaStore, in bot.BillingIntent) error {
	added, err := q.AddMessagePack(in.WorkspaceID, in.Packs*bot.MessagePackSize, in.AmountPaise, "purchase", in.RazorpayID)
	if err != nil {
		s.log.Error("credit message pack failed", "workspace", in.WorkspaceID, "order", in.RazorpayID, "error", err)
		return err
	}
	if added {
		if es, ok := s.entitlementStore(); ok {
			_ = es.LogBilling(in.WorkspaceID, products.BillingEvent{
				SKU: skuMessagePack, Kind: products.KindPurchase, AmountPaise: in.AmountPaise, RazorpayRef: in.RazorpayID,
			})
		}
		s.log.Info("message pack credited", "workspace", in.WorkspaceID, "packs", in.Packs, "order", in.RazorpayID)
	}
	return nil
}

// POST /api/admin/workspaces/{wsID}/message-packs {messages} — comp extra messages
// for this month (friends & family, support). Free; logged as an adjustment.
func (s *Server) adminAddMessages(w http.ResponseWriter, r *http.Request) {
	q, ok := s.quotaStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	wsID := chi.URLParam(r, "wsID")
	if !s.adminWorkspaceFound(w, r, wsID) {
		return
	}
	var body struct {
		Messages int `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Messages < 1 || body.Messages > 1_000_000 {
		writeErr(w, http.StatusBadRequest, errorString("messages must be between 1 and 1,000,000"))
		return
	}
	ref := fmt.Sprintf("admin_%s_%d", wsID, time.Now().UnixNano())
	if _, err := q.AddMessagePack(wsID, body.Messages, 0, "admin", ref); err != nil {
		s.log.Error("admin add messages failed", "workspace", wsID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("couldn't add messages"))
		return
	}
	if es, ok := s.entitlementStore(); ok {
		_ = es.LogBilling(wsID, products.BillingEvent{SKU: skuMessagePack, Kind: products.KindAdjustment, RazorpayRef: ref})
	}
	v, _ := s.usageViewFor(wsID)
	writeJSON(w, http.StatusOK, v)
}

// GET /api/admin/workspaces/{wsID}/usage — a workspace's WhatsApp usage (admin view).
func (s *Server) adminWorkspaceUsage(w http.ResponseWriter, r *http.Request) {
	wsID := chi.URLParam(r, "wsID")
	if !s.adminWorkspaceFound(w, r, wsID) {
		return
	}
	v, err := s.usageViewFor(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("couldn't load usage"))
		return
	}
	writeJSON(w, http.StatusOK, v)
}
