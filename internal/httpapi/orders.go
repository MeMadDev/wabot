package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/activation"
	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/config"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/website"
)

// Public storefront commerce endpoints are rate-limited per slug (spoof-proof —
// the slug is in the URL) on top of the existing publicSiteRL.
var publicOrderRL = newRateLimiter(30, time.Minute)

const maxCartItems = 50

// orderStore returns the order persistence if supported (Postgres).
func (s *Server) orderStore() (bot.OrderStore, bool) {
	os, ok := s.store.(bot.OrderStore)
	return os, ok
}

// rejectLandingCommerce writes a 404 and returns true when a resolved site is a LANDING
// page — landing sites take NO orders or payments (WEBSITE_DOMAINS_LANDING_PLAN §5.1).
// This endpoint-level block is the SECURITY GUARANTEE; hiding the storefront's checkout
// chrome is only UX (defence in depth). A store site (Config.Kind == KindStore) is never
// blocked, so every existing store is unaffected. Callers return immediately when true.
func rejectLandingCommerce(w http.ResponseWriter, cfg website.Config) bool {
	if cfg.Kind == website.KindLanding {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return true
	}
	return false
}

// ── public storefront: order → pay → confirm ────────────────────────────────

type orderItemReq struct {
	ProductID int64  `json:"product_id"`
	Qty       int    `json:"qty"`
	Variant   string `json:"variant,omitempty"` // selected option label, when the product has variants
}

type createOrderReq struct {
	Items    []orderItemReq `json:"items"`
	Customer struct {
		Name    string `json:"name"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	} `json:"customer"`
	Note   string `json:"note"`
	Coupon string `json:"coupon"`
	// ScheduledAt is the requested appointment time for a booking, as a full
	// ISO-8601 timestamp WITH a timezone offset (RFC3339, e.g.
	// "2026-07-15T14:30:00+05:30"). Applies only when the cart resolves to a
	// booking (a service is present); it is ignored for a product order. Empty =
	// an untimed booking. Parsed and stored as a UTC instant (see parseScheduledAt).
	ScheduledAt string `json:"scheduled_at,omitempty"`
}

// parseScheduledAt resolves the optional storefront-supplied booking time. It
// applies ONLY to bookings (kind=="booking") — a product order never carries a
// time, so it returns nil there even if a value was sent. An empty string is a
// valid untimed booking (nil, preserving the pre-column behaviour). A non-empty
// value must be a full ISO-8601 timestamp WITH an offset (RFC3339) and must be in
// the future; it is returned as a UTC instant. A malformed or past value is an
// error the caller surfaces as a 400.
func parseScheduledAt(raw, kind string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if kind != "booking" || raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, errors.New("scheduled_at must be an ISO-8601 date-time with a timezone offset")
	}
	if !t.After(time.Now()) {
		return nil, errors.New("scheduled_at must be a future date and time")
	}
	utc := t.UTC()
	return &utc, nil
}

// quoteReq is the body for the (read-only) total-preview endpoints: a cart + an
// optional coupon code. The server computes the authoritative breakdown.
type quoteReq struct {
	Items  []orderItemReq `json:"items"`
	Coupon string         `json:"coupon"`
}

// applyBreakdown copies a server-computed breakdown onto an order (Amount becomes
// the grand total the customer pays).
func applyBreakdown(o *bot.Order, b website.Breakdown) {
	o.Subtotal = b.Subtotal
	o.Discount = b.Discount
	o.DeliveryFee = b.DeliveryFee
	o.Tax = b.Tax
	o.TaxLabel = b.TaxLabel
	o.CouponCode = b.CouponCode
	o.Amount = b.Total
}

// buildOrderItems resolves requested {product_id, qty} against one mode's
// catalogue, computing line amounts SERVER-SIDE (never trusting client prices).
// Returns the items, the total in paise, the order kind ("booking" if any item
// is a service, else "order"), and ok=false when nothing valid remained.
func (s *Server) buildOrderItems(ps bot.ProductStore, wsID, vertical string, reqItems []orderItemReq) ([]bot.OrderItem, int64, string, bool) {
	catalogue, err := ps.ListProductsByWorkspace(wsID, vertical)
	if err != nil {
		return nil, 0, "", false
	}
	byID := make(map[int64]bot.Product, len(catalogue))
	for _, p := range catalogue {
		byID[p.ID] = p
	}
	var items []bot.OrderItem
	var amount int64
	hasService := false
	for _, it := range reqItems {
		p, ok := byID[it.ProductID]
		if !ok || !p.Active {
			continue
		}
		qty := it.Qty
		if qty < 1 {
			qty = 1
		}
		if qty > 99 {
			qty = 99
		}
		// Resolve a variant (if the product offers a group) SERVER-SIDE: the price
		// comes from the matched option, never the client. A variant product with
		// no valid selection is skipped (can't be priced unambiguously).
		priceStr := p.Price
		variantLabel := ""
		if p.HasVariants() {
			v, found := p.FindVariant(it.Variant)
			if !found {
				continue
			}
			variantLabel = v.Label
			if strings.TrimSpace(v.Price) != "" {
				priceStr = v.Price
			}
		}
		each := bot.LenientPriceToPaise(priceStr)
		kind := bot.NormalizeKind(p.Kind)
		if kind == "service" {
			hasService = true
		}
		items = append(items, bot.OrderItem{ProductID: p.ID, Name: p.Name, Variant: variantLabel, Price: priceStr, AmountEach: each, Qty: qty, Kind: kind})
		amount += each * int64(qty)
	}
	if len(items) == 0 {
		return nil, 0, "", false
	}
	kind := "order"
	if hasService {
		kind = "booking"
	}
	return items, amount, kind, true
}

// publicCreateOrder creates an order from the storefront. The AMOUNT is computed
// server-side from the catalogue (never trusted from the client). Returns the
// order ref + amount so the storefront can render the pay screen.
func (s *Server) publicCreateOrder(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	os, ok2 := s.orderStore()
	ps, ok3 := s.store.(bot.ProductStore)
	if !ok || !ok2 || !ok3 {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !publicOrderRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil || !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	if rejectLandingCommerce(w, site.Config) { // a landing page takes no orders
		return
	}

	var body createOrderReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(body.Items) == 0 || len(body.Items) > maxCartItems {
		writeErr(w, http.StatusBadRequest, errors.New("cart is empty"))
		return
	}
	if strings.TrimSpace(body.Customer.Name) == "" || strings.TrimSpace(body.Customer.Phone) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name and phone are required"))
		return
	}

	items, subtotal, kind, ok4 := s.buildOrderItems(ps, site.WorkspaceID, bot.VerticalNone, body.Items)
	if !ok4 {
		writeErr(w, http.StatusBadRequest, errors.New("no valid items in cart"))
		return
	}
	scheduledAt, err := parseScheduledAt(body.ScheduledAt, kind)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Compute the authoritative total (delivery/tax/coupon) from the store's
	// commerce settings — never trust a client-sent amount. Block below-minimum.
	bd := site.Config.Commerce.Quote(subtotal, kind, body.Coupon)
	if bd.BelowMin {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("minimum order is %s", formatINR(site.Config.Commerce.MinOrder)))
		return
	}
	// Link the order to the buyer's account if they're logged in to THIS store
	// (so it shows in their order history). Guests have no customer id.
	var customerID string
	if c, ok := s.customerFromRequest(r, site.WorkspaceID); ok {
		customerID = c.ID
	}
	order := bot.Order{
		WorkspaceID:     site.WorkspaceID,
		Source:          "web",
		Kind:            kind,
		CustomerName:    strings.TrimSpace(body.Customer.Name),
		CustomerPhone:   strings.TrimSpace(body.Customer.Phone),
		CustomerAddr:    strings.TrimSpace(body.Customer.Address),
		CustomerID:      customerID,
		Note:            strings.TrimSpace(body.Note),
		Items:           items,
		ScheduledAt:     scheduledAt,
		Currency:        "INR",
		PaymentProvider: s.paymentFor(site.WorkspaceID).Name(),
	}
	applyBreakdown(&order, bd)
	saved, err := os.CreateOrder(order)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// Activation funnel (S7): a REAL customer order landed (COD or online) — the
	// ladder's goal. Fires once per workspace; preview/test orders don't reach here.
	s.activation.Emit(site.WorkspaceID, activation.FirstOrder)
	writeJSON(w, http.StatusOK, map[string]any{"ref": saved.ID, "amount": saved.Amount, "currency": saved.Currency})
}

// publicQuote returns the live order total (delivery/tax/coupon) for a cart,
// computed server-side. The storefront calls it to show the breakdown + validate
// a coupon before checkout; placing the order recomputes it (never trusts this).
func (s *Server) publicQuote(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	ps, ok2 := s.store.(bot.ProductStore)
	if !ok || !ok2 {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !publicOrderRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil || !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	if rejectLandingCommerce(w, site.Config) { // a landing page has no cart to quote
		return
	}
	var body quoteReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	bd, ok3 := s.quoteFor(ps, site.WorkspaceID, bot.VerticalNone, site.Config.Commerce, body.Items, body.Coupon)
	if !ok3 {
		writeErr(w, http.StatusBadRequest, errors.New("no valid items in cart"))
		return
	}
	writeJSON(w, http.StatusOK, bd)
}

// quoteFor resolves a cart to its server-computed breakdown using a store's
// commerce settings (shared by the public + preview quote endpoints).
func (s *Server) quoteFor(ps bot.ProductStore, wsID, vertical string, cm website.Commerce, reqItems []orderItemReq, coupon string) (website.Breakdown, bool) {
	_, subtotal, kind, ok := s.buildOrderItems(ps, wsID, vertical, reqItems)
	if !ok {
		return website.Breakdown{}, false
	}
	return cm.Quote(subtotal, kind, coupon), true
}

// commerceForWorkspace loads a workspace's commerce settings from its site config
// (empty Commerce when there's no site yet) — used by the preview endpoints.
func (s *Server) commerceForWorkspace(wsID string) website.Commerce {
	ws, ok := s.websiteStore()
	if !ok {
		return website.Commerce{}
	}
	site, err := ws.GetByWorkspace(wsID)
	if err != nil || !site.Exists {
		return website.Commerce{}
	}
	return site.Config.Commerce
}

// publicStartPayment creates a payment intent for an order (the pay screen).
func (s *Server) publicStartPayment(w http.ResponseWriter, r *http.Request) {
	if !publicOrderRL.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please slow down"))
		return
	}
	os, ok := s.orderStore()
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	order, err := s.lookupPublicOrder(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	_ = os // order already loaded + slug-scoped
	intent, err := s.paymentFor(order.WorkspaceID).CreateIntent(r.Context(), payment.Order{
		Ref: order.ID, Amount: order.Amount, Currency: order.Currency, Customer: order.CustomerName,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, intent)
}

// publicConfirmPayment verifies a payment SERVER-SIDE (never a client "paid"
// flag), marks the order paid idempotently, and notifies the customer on
// WhatsApp once. The dummy provider reads the sandbox screen's posted outcome.
func (s *Server) publicConfirmPayment(w http.ResponseWriter, r *http.Request) {
	if !publicOrderRL.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please slow down"))
		return
	}
	os, ok := s.orderStore()
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	order, err := s.lookupPublicOrder(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var payload map[string]any
	_ = json.NewDecoder(r.Body).Decode(&payload)

	provider := s.paymentFor(order.WorkspaceID)
	result, err := provider.Verify(r.Context(), order.ID, payload)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if !result.Paid {
		_ = os.MarkOrderPaymentFailed(order.ID)
		writeJSON(w, http.StatusOK, map[string]any{"paid": false, "message": result.Message})
		return
	}
	transitioned, err := os.MarkOrderPaid(order.ID, provider.Name(), order.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if transitioned {
		s.finalizePaidOrder(order)
	}
	writeJSON(w, http.StatusOK, map[string]any{"paid": true, "ref": order.ID})
}

// finalizePaidOrder runs the once-per-order side effects after a payment is
// confirmed (stock decrement + customer WhatsApp notification). Call ONLY when
// MarkOrderPaid reported a real transition, so it stays idempotent. Shared by the
// client-confirm path and the gateway webhook.
func (s *Server) finalizePaidOrder(order bot.Order) {
	if sd, ok := s.store.(bot.StockStore); ok {
		if err := sd.DecrementStockForOrder(order.WorkspaceID, order.Items); err != nil {
			slog.Error("stock decrement failed", "order", order.ID, "err", err)
		}
	}
	wsID, vertical, phone, msg := order.WorkspaceID, order.Vertical, order.CustomerPhone, orderPaidMessage(order)
	s.goBackground("order paid notification", func() { s.notifyCustomer(context.Background(), wsID, vertical, phone, msg) })
}

// publicOrderStatus returns an order's status for the confirmation page.
func (s *Server) publicOrderStatus(w http.ResponseWriter, r *http.Request) {
	if !publicOrderRL.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please slow down"))
		return
	}
	order, err := s.lookupPublicOrder(r)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ref": order.ID, "status": order.Status, "payment_status": order.PaymentStatus,
		"amount": order.Amount, "currency": order.Currency, "kind": order.Kind,
		"customer_name": order.CustomerName, "items": order.Items,
		"subtotal": order.Subtotal, "discount": order.Discount, "delivery_fee": order.DeliveryFee,
		"tax": order.Tax, "tax_label": order.TaxLabel, "coupon_code": order.CouponCode,
		"scheduled_at": order.ScheduledAt,
	})
}

// lookupPublicOrder loads the order named in {ref} and verifies it belongs to the
// published site in {slug} (defence-in-depth on top of the unguessable uuid).
func (s *Server) lookupPublicOrder(r *http.Request) (bot.Order, error) {
	ws, ok := s.websiteStore()
	os, ok2 := s.orderStore()
	if !ok || !ok2 {
		return bot.Order{}, errors.New("not found")
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	ref := chi.URLParam(r, "ref")
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil || !site.Exists {
		return bot.Order{}, errors.New("store not found")
	}
	// A landing page takes no payments — block pay/confirm/status defensively even though
	// no order could have been created for it (§5.1: the endpoint block is the guarantee).
	if site.Config.Kind == website.KindLanding {
		return bot.Order{}, errors.New("order not found")
	}
	order, err := os.GetOrder(ref)
	if err != nil || order.WorkspaceID != site.WorkspaceID {
		return bot.Order{}, errors.New("order not found")
	}
	return order, nil
}

// ── preview orders (authed) — let the owner test checkout from the Preview tab ─
// These create REAL orders in the owner's workspace (so they appear in the Orders
// inbox), tagged as preview tests. They need no published slug. Until real
// payments land, this is how the owner sees the order loop.

func (s *Server) createPreviewOrder(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	ps, ok2 := s.store.(bot.ProductStore)
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body createOrderReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	mode := modeFromCtx(r.Context())
	items, subtotal, kind, valid := s.buildOrderItems(ps, wsID, mode, body.Items)
	if !valid {
		writeErr(w, http.StatusBadRequest, errors.New("no valid items"))
		return
	}
	scheduledAt, err := parseScheduledAt(body.ScheduledAt, kind)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	bd := s.commerceForWorkspace(wsID).Quote(subtotal, kind, body.Coupon)
	if bd.BelowMin {
		writeErr(w, http.StatusBadRequest, errors.New("below the store minimum order"))
		return
	}
	note := "🧪 Preview test order"
	if strings.TrimSpace(body.Note) != "" {
		note += " — " + strings.TrimSpace(body.Note)
	}
	order := bot.Order{
		WorkspaceID: wsID, Source: "web", Kind: kind,
		CustomerName: strings.TrimSpace(body.Customer.Name), CustomerPhone: strings.TrimSpace(body.Customer.Phone),
		CustomerAddr: strings.TrimSpace(body.Customer.Address), Note: note,
		Items: items, ScheduledAt: scheduledAt, Currency: "INR", PaymentProvider: "preview",
		Vertical: mode,
	}
	applyBreakdown(&order, bd)
	saved, err := os.CreateOrder(order)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ref": saved.ID, "amount": saved.Amount, "currency": saved.Currency})
}

// previewQuote mirrors publicQuote for the owner's authed Preview checkout.
func (s *Server) previewQuote(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.store.(bot.ProductStore)
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body quoteReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	bd, ok2 := s.quoteFor(ps, wsID, modeFromCtx(r.Context()), s.commerceForWorkspace(wsID), body.Items, body.Coupon)
	if !ok2 {
		writeErr(w, http.StatusBadRequest, errors.New("no valid items"))
		return
	}
	writeJSON(w, http.StatusOK, bd)
}

func (s *Server) confirmPreviewOrder(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.orderInMode(w, r, os, id); !ok {
		return
	}
	var body struct {
		Outcome string `json:"outcome"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Outcome == "fail" {
		_ = os.MarkOrderPaymentFailed(id)
		writeJSON(w, http.StatusOK, map[string]any{"paid": false})
		return
	}
	if _, err := os.MarkOrderPaid(id, "preview", id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"paid": true, "ref": id})
}

// ── admin: orders inbox ──────────────────────────────────────────────────────

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	if !ok {
		writeJSON(w, http.StatusOK, []bot.Order{})
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeJSON(w, http.StatusOK, []bot.Order{})
		return
	}
	orders, err := os.ListOrdersByWorkspace(wsID, modeFromCtx(r.Context()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if orders == nil {
		orders = []bot.Order{}
	}
	writeJSON(w, http.StatusOK, orders)
}

// orderInMode loads an order of the caller's workspace AND active mode; an
// unknown, cross-workspace or other-mode id writes 404 and returns ok=false.
func (s *Server) orderInMode(w http.ResponseWriter, r *http.Request, os bot.OrderStore, id string) (bot.Order, bool) {
	order, err := os.GetOrderInWorkspace(workspaceFromCtx(r.Context()), id)
	if err == nil && order.Vertical != modeFromCtx(r.Context()) {
		err = bot.ErrNotFound
	}
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("order not found"))
		return bot.Order{}, false
	}
	return order, true
}

// orderDetail adds the originating lead's bot + WhatsApp contact when one exists
// (E4-lighter: the reverse of the events→order link). Most orders have none —
// SourceBotID/SourceWaID stay empty and are omitted from the JSON.
type orderDetail struct {
	bot.Order
	SourceBotID string `json:"source_bot_id,omitempty"`
	SourceWaID  string `json:"source_wa_id,omitempty"`
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	order, ok := s.orderInMode(w, r, os, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	detail := orderDetail{Order: order}
	if lookup, ok := s.store.(bot.OrderSourceLookup); ok {
		if botID, waID, err := lookup.GetOrderSourceLead(wsID, order.ID); err == nil {
			detail.SourceBotID, detail.SourceWaID = botID, waID
		}
	}
	writeJSON(w, http.StatusOK, detail)
}

type updateOrderStatusReq struct {
	Status string `json:"status"`
}

// updateOrderStatus advances fulfilment and pushes a WhatsApp update to the
// customer.
func (s *Server) updateOrderStatus(w http.ResponseWriter, r *http.Request) {
	os, ok := s.orderStore()
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	var body updateOrderStatusReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !bot.ValidOrderStatus(body.Status) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid status"))
		return
	}
	if _, ok := s.orderInMode(w, r, os, chi.URLParam(r, "id")); !ok {
		return
	}
	order, err := os.UpdateOrderStatus(wsID, chi.URLParam(r, "id"), body.Status)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	// One unified, window-routed, exactly-once lifecycle message (B2) — replaces the
	// old double-fire. Detached: never blocks the status update. Statuses with no
	// customer stage (pending/packed/cancelled) map to "" and send nothing.
	wsID, ord, ev := order.WorkspaceID, order, marketing.StatusToEvent(order.Status)
	s.goBackground("order lifecycle message", func() { s.sendOrderLifecycleMessage(context.Background(), wsID, ord, ev) })
	writeJSON(w, http.StatusOK, order)
}

// ── WhatsApp customer notification ───────────────────────────────────────────

// notifyCustomer sends a free-form WhatsApp message to the customer using the
// connected bot of the given mode (the order's). Best-effort: it logs and returns on
// any problem (no connected bot in that mode, send failure, 24h-window rejection —
// OQ-9). Never blocks the order flow and never sends from the other mode's number.
func (s *Server) notifyCustomer(ctx context.Context, wsID, vertical, phone, text string) {
	phone = strings.TrimSpace(phone)
	if phone == "" || text == "" || s.processor == nil {
		return
	}
	b := s.connectedBot(wsID, vertical)
	if b == nil {
		s.log.Info("order notify skipped: not_connected", "workspace", wsID, "vertical", vertical)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// ManualReply applies the plan + allowance gate and counts the message.
	if err := s.processor.ManualReply(ctx, b.ID, b.PhoneNumberID, phone, text); err != nil {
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

func orderPaidMessage(o bot.Order) string {
	noun := "order"
	if o.Kind == "booking" {
		noun = "booking"
	}
	return fmt.Sprintf("✅ Hi %s, we've received your %s and payment of %s. Thank you! We'll keep you posted here on WhatsApp.",
		firstName(o.CustomerName), noun, formatINR(o.Amount))
}

// appBase returns the CRM origin for customer-facing links; unwired (tests, dev)
// falls back to the production default.
func (s *Server) appBase() string {
	if u := strings.TrimRight(strings.TrimSpace(s.appBaseURL), "/"); u != "" {
		return u
	}
	return config.DefaultAppBaseURL
}

func firstName(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.IndexByte(name, ' '); i > 0 {
		return name[:i]
	}
	if name == "" {
		return "there"
	}
	return name
}

// formatINR renders paise as a ₹ string (e.g. 179900 → "₹1,799").
func formatINR(paise int64) string {
	rupees := paise / 100
	// Indian digit grouping.
	s := fmt.Sprintf("%d", rupees)
	n := len(s)
	if n <= 3 {
		return "₹" + s
	}
	head := s[:n-3]
	tail := s[n-3:]
	var groups []string
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	groups = append([]string{head}, groups...)
	return "₹" + strings.Join(groups, ",") + "," + tail
}
