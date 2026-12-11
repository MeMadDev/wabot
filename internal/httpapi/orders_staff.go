package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// Staff create-order (lead→order, POST /api/orders): the owner records a
// negotiated WhatsApp order from the CRM. Prices come from the catalogue
// (buildOrderItems) or an explicit staff override — never Commerce.Quote: no
// fees/coupons apply to a hand-negotiated final figure.

const (
	maxStaffOrderName = 120
	maxStaffOrderAddr = 500
	maxStaffOrderNote = 500
	// maxStaffAmountOverride caps a hand-typed final price at ₹10,00,000 in paise
	// (fat-finger guard).
	maxStaffAmountOverride = 100_000_000
)

type staffOrderReq struct {
	CustomerName  string         `json:"customer_name"`
	CustomerPhone string         `json:"customer_phone"`
	CustomerAddr  string         `json:"customer_addr"`
	Items         []orderItemReq `json:"items"`
	// AmountOverride is the negotiated final price in paise. nil (absent) =
	// catalogue total; present = the override, INCLUDING 0 — a free
	// goodwill/replacement order is a legitimate final price.
	AmountOverride *int64 `json:"amount_override"`
	PaymentStatus  string `json:"payment_status,omitempty"` // paid | unpaid (default)
	Note           string `json:"note,omitempty"`
	// EnquiryEventID links the order back to the chat event it converted.
	EnquiryEventID int64 `json:"enquiry_event_id,omitempty"`
}

// staffOrderResp is the created order plus the enquiry event actually linked
// (0 = none / link failed after the order was created).
type staffOrderResp struct {
	bot.Order
	EnquiryEventID int64 `json:"enquiry_event_id,omitempty"`
}

// validateStaffOrder enforces the request bounds and normalizes phone + payment
// status in place. Returns the first violation (surfaced as a 400).
func validateStaffOrder(b *staffOrderReq) error {
	b.CustomerName = strings.TrimSpace(b.CustomerName)
	b.CustomerAddr = strings.TrimSpace(b.CustomerAddr)
	b.Note = strings.TrimSpace(b.Note)
	if utf8.RuneCountInString(b.CustomerName) > maxStaffOrderName {
		return fmt.Errorf("customer name is too long (max %d characters)", maxStaffOrderName)
	}
	if utf8.RuneCountInString(b.CustomerAddr) > maxStaffOrderAddr {
		return fmt.Errorf("address is too long (max %d characters)", maxStaffOrderAddr)
	}
	if utf8.RuneCountInString(b.Note) > maxStaffOrderNote {
		return fmt.Errorf("note is too long (max %d characters)", maxStaffOrderNote)
	}
	phone := marketing.NormalizePhone(b.CustomerPhone)
	if phone == "" {
		return errors.New("a valid customer phone number is required")
	}
	b.CustomerPhone = phone
	if len(b.Items) == 0 {
		return errors.New("at least one item is required")
	}
	if len(b.Items) > maxCartItems {
		return fmt.Errorf("too many items (max %d)", maxCartItems)
	}
	for _, it := range b.Items {
		if it.Qty < 1 || it.Qty > 99 {
			return errors.New("item quantity must be between 1 and 99")
		}
	}
	switch b.PaymentStatus {
	case "":
		b.PaymentStatus = "unpaid"
	case "paid", "unpaid":
	default:
		return errors.New(`payment_status must be "paid" or "unpaid"`)
	}
	if b.AmountOverride != nil && (*b.AmountOverride < 0 || *b.AmountOverride > maxStaffAmountOverride) {
		return errors.New("amount_override must be between 0 and ₹10,00,000, in paise")
	}
	if b.EnquiryEventID < 0 {
		return errors.New("invalid enquiry_event_id")
	}
	return nil
}

// createStaffOrder records a staff order: catalogue-priced (or overridden with an
// honest note), born pending → confirmed, optionally marked paid (with stock
// decrement — the same paid-only semantics as finalizePaidOrder), optionally
// linked to the enquiry event it converted. Fires the same confirmed-status
// side effects updateOrderStatus does.
func (s *Server) createStaffOrder(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	ps, ok2 := s.store.(bot.ProductStore)
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body staffOrderReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := validateStaffOrder(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Validate the enquiry link FIRST — a bad/cross-workspace id creates nothing.
	var ec bot.EnquiryConverter
	if body.EnquiryEventID != 0 {
		conv, okConv := s.store.(bot.EnquiryConverter)
		if !okConv {
			writeErr(w, http.StatusBadRequest, errors.New("enquiry linking unavailable"))
			return
		}
		ec = conv
		ev, err := ec.GetEventInWorkspace(wsID, modeFromCtx(r.Context()), body.EnquiryEventID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("enquiry not found"))
			return
		}
		// Re-conversion guard: one enquiry = one recorded order. Without this a
		// repeat submit would double-count attribution, stock, and the customer
		// message. The store re-checks under lock (racing loser degrades to the
		// logged link failure below).
		if ev.OrderID != nil {
			writeErr(w, http.StatusConflict, errors.New("This enquiry is already converted to an order."))
			return
		}
	}
	items, subtotal, kind, valid := s.buildOrderItems(ps, wsID, modeFromCtx(r.Context()), body.Items)
	if !valid {
		writeErr(w, http.StatusBadRequest, errors.New("no valid items"))
		return
	}
	amount := subtotal
	note := body.Note
	if body.AmountOverride != nil {
		amount = *body.AmountOverride
		// The honest record of the negotiation — the Discount field stays untouched.
		if note != "" {
			note += "\n"
		}
		note += fmt.Sprintf("Catalogue total %s — final price set by staff.", formatINR(subtotal))
	}
	saved, err := os.CreateOrder(bot.Order{
		WorkspaceID:     wsID,
		Source:          "whatsapp",
		Kind:            kind,
		CustomerName:    body.CustomerName,
		CustomerPhone:   body.CustomerPhone,
		CustomerAddr:    body.CustomerAddr,
		Note:            note,
		Items:           items,
		Subtotal:        subtotal,
		Amount:          amount,
		Currency:        "INR",
		PaymentProvider: "manual",
		Vertical:        modeFromCtx(r.Context()),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	order, err := os.UpdateOrderStatus(wsID, saved.ID, "confirmed")
	if err != nil {
		s.log.Error("staff order: confirm after create failed", "ws", wsID, "order", saved.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString(fmt.Sprintf("order %s was created but not confirmed — open it in Orders and confirm it", saved.ID)))
		return
	}
	// Best-effort after the order exists: a link failure is logged, never a 500
	// (the order is real either way); the response echoes only a successful link.
	var linked int64
	if body.EnquiryEventID != 0 {
		if err := ec.ConvertEnquiryEvent(wsID, body.EnquiryEventID, order); err != nil {
			s.log.Warn("enquiry→order link failed", "order", order.ID, "event", body.EnquiryEventID, "error", err)
		} else {
			linked = body.EnquiryEventID
		}
	}
	if body.PaymentStatus == "paid" {
		transitioned, err := os.MarkOrderPaid(order.ID, "manual", "")
		if err != nil {
			s.log.Warn("staff order paid mark failed", "order", order.ID, "error", err)
		} else if transitioned {
			order.PaymentStatus = "paid"
			order.PaymentProvider = "manual"
			// Paid-only stock semantics, same as finalizePaidOrder — but NO paid
			// message: the customer gets one confirmation, below.
			if sd, ok := s.store.(bot.StockStore); ok {
				if err := sd.DecrementStockForOrder(wsID, order.Items); err != nil {
					s.log.Error("stock decrement failed", "order", order.ID, "error", err)
				}
			}
		}
	}
	// The same unified lifecycle message updateOrderStatus fires on confirmed —
	// exactly-once, window-routed (a no-bot/window-closed send is a logged skip; the
	// order still succeeds).
	wsID, ord, ev := order.WorkspaceID, order, marketing.StatusToEvent(order.Status)
	s.goBackground("order lifecycle message", func() { s.sendOrderLifecycleMessage(context.Background(), wsID, ord, ev) })
	writeJSON(w, http.StatusOK, staffOrderResp{Order: order, EnquiryEventID: linked})
}
