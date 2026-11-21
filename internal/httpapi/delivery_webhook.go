package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// Shiprocket status webhook (WhatsApp pillar B1). Public + unauthenticated (a
// courier presents no bearer token). Security posture:
//   - rate-limited per source IP;
//   - authenticated by the per-workspace webhook token (header preferred, body
//     fallback) — an unknown/blank token is rejected 401;
//   - mapped to OUR order by AWB (GetOrderByAWB), NEVER trusting a workspace id in
//     the payload; the token's workspace must own that order (defence in depth);
//   - parsed LENIENTLY (every field optional) so a malformed/partial body never
//     panics or 500s;
//   - ACK-first (200 the moment the token checks out) then processed detached;
//   - idempotent — a redundant status write is skipped, and the order_notifications
//     ledger dedups the customer message.
//
// No LLM anywhere on this path (token-frugal): a courier status maps to our status
// via the deterministic delivery.MapStatus table.

// shiprocketWebhookRL bounds the webhook per source IP. The real backstop is the
// token; this just blunts a flood. Reuses the public fixed-window limiter.
var shiprocketWebhookRL = newRateLimiter(120, time.Minute)

// shiprocketTokenHeader is the header the courier echoes the seller-set webhook
// token on (Shiprocket sends the configured token as x-api-key).
const shiprocketTokenHeader = "x-api-key"

// shiprocketWebhookPayload is a lenient view of the courier callback — every field
// is optional, so a missing/extra field is tolerated (never a panic or 500).
type shiprocketWebhookPayload struct {
	AWB            string      `json:"awb"`
	AWBCode        string      `json:"awb_code"`
	CurrentStatus  string      `json:"current_status"`
	ShipmentStatus json.Number `json:"shipment_status"`
	StatusID       json.Number `json:"current_status_id"`
	Token          string      `json:"token"` // token fallback when not sent as a header
}

// awb returns whichever AWB field the courier populated.
func (p shiprocketWebhookPayload) awb() string {
	if p.AWB != "" {
		return p.AWB
	}
	return p.AWBCode
}

// code returns the numeric status (backup to the string), preferring a non-zero
// shipment_status, then current_status_id.
func (p shiprocketWebhookPayload) code() int {
	if n, err := p.ShipmentStatus.Int64(); err == nil && n != 0 {
		return int(n)
	}
	if n, err := p.StatusID.Int64(); err == nil {
		return int(n)
	}
	return 0
}

// shiprocketWebhook receives a courier status push.
func (s *Server) shiprocketWebhook(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.deliveryShipmentStore()
	if !ok {
		http.NotFound(w, r) // inert in file mode / unconfigured deploy
		return
	}
	if !shiprocketWebhookRL.allow(clientIP(r)) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}
	// Lenient parse: a malformed body is ACKed (200) and dropped — nothing to act
	// on, and never a retry loop.
	var p shiprocketWebhookPayload
	if jerr := json.Unmarshal(body, &p); jerr != nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Authenticate: token from the header (preferred) or the body. An unknown/blank
	// token is rejected — do NOT reveal which check failed.
	token := r.Header.Get(shiprocketTokenHeader)
	if token == "" {
		token = p.Token
	}
	wsID, tokenOK := ss.GetWorkspaceByWebhookToken(token)
	if !tokenOK {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// ACK immediately; process detached so the courier never retries on our time.
	w.WriteHeader(http.StatusOK)
	awb, rawStatus, code := p.awb(), p.CurrentStatus, p.code()
	s.goBackground("courier status", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		s.processDeliveryStatus(ctx, wsID, awb, rawStatus, code)
	})
}

// processDeliveryStatus wires the webhook to the real send path (production).
func (s *Server) processDeliveryStatus(ctx context.Context, wsID, awb, rawStatus string, code int) {
	s.deliverDeliveryStatus(ctx, wsID, awb, rawStatus, code, serverLifecycleTransport{s})
}

// deliverDeliveryStatus is the testable core: map the AWB to OUR order, verify the
// token's workspace owns it, map the courier status, and — only on a real change —
// persist it and (when the status messages the customer) fire the SAME lifecycle
// send B2 built. tx is the send seam so this is unit-testable without a live client.
func (s *Server) deliverDeliveryStatus(ctx context.Context, wsID, awb, rawStatus string, code int, tx orderLifecycleTransport) {
	ss, ok := s.deliveryShipmentStore()
	os, ok2 := s.orderStore()
	if !ok || !ok2 || awb == "" {
		return
	}
	order, found := ss.GetOrderByAWB(awb)
	if !found {
		s.log.Info("delivery webhook: no order for AWB")
		return
	}
	// Defence in depth: the token's workspace must own the AWB's order.
	if order.WorkspaceID != wsID {
		s.log.Warn("delivery webhook: token workspace does not own the AWB order", "order", order.ID)
		return
	}
	newStatus, notify := s.deliveryProvider().MapStatus(rawStatus, code)
	// No mapped change, or already at that status → nothing to do (idempotent).
	if newStatus == "" || newStatus == order.Status {
		return
	}
	// Forward-only: a reordered/duplicate courier callback (e.g. out-for-delivery
	// arriving AFTER delivered) must never regress the status or move off a terminal
	// state. Such a transition is ACKed and ignored — no status write, no stale
	// customer message.
	if !forwardDeliveryTransition(order.Status, newStatus) {
		s.log.Info("delivery webhook: ignoring non-forward status transition",
			"order", order.ID, "from", order.Status, "to", newStatus)
		return
	}
	updated, err := os.UpdateOrderStatus(wsID, order.ID, newStatus)
	if err != nil {
		s.log.Error("delivery webhook: status update failed", "order", order.ID, "error", err)
		return
	}
	if notify {
		s.deliverOrderLifecycle(ctx, wsID, updated, marketing.StatusToEvent(newStatus), tx)
	}
}

// forwardDeliveryTransition reports whether a courier update may advance an order
// from → to. It only moves FORWARD along bot.OrderStatuses and never off a
// terminal state (delivered/cancelled/returned), so a reordered or duplicate
// callback can never regress the status or re-open a closed order.
func forwardDeliveryTransition(from, to string) bool {
	if deliveryTerminalStatus(from) {
		return false
	}
	fi, ti := deliveryStatusRank(from), deliveryStatusRank(to)
	return fi >= 0 && ti > fi
}

// deliveryStatusRank is a status's position in the canonical progression (-1 when
// unknown).
func deliveryStatusRank(status string) int {
	for i, s := range bot.OrderStatuses {
		if s == status {
			return i
		}
	}
	return -1
}

// deliveryTerminalStatus reports whether a status is an end state a courier
// callback must not move away from.
func deliveryTerminalStatus(status string) bool {
	switch status {
	case "delivered", "cancelled", "returned":
		return true
	}
	return false
}
