package delivery

import "strings"

// Courier → our order status mapping (WhatsApp pillar B1). Deterministic + pure;
// no LLM, no network. These are the OUR-side statuses a courier update can land
// on (out_for_delivery + returned are new in B1).
const (
	statusShipped        = "shipped"
	statusOutForDelivery = "out_for_delivery"
	statusDelivered      = "delivered"
	statusReturned       = "returned"
)

// shiprocketDeliveredCode is the one numeric status Shiprocket documents as
// stable (7 == Delivered). It is used only as a BACKUP when the status string is
// unrecognized, so a future numeric-code change can never misfire a delivered
// notification on its own.
const shiprocketDeliveredCode = 7

// MapStatus collapses a Shiprocket status to OUR order status + whether to message
// the customer. It matches PRIMARILY on the normalized status string (robust to
// numeric-code drift). Order matters: failures/returns are checked BEFORE
// "delivered" because "Undelivered" contains the substring "delivered". An
// unrecognized status is a safe no-op ("", false) — never a wrong status write or
// a misfired customer message.
func (c *Shiprocket) MapStatus(rawStatus string, code int) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(rawStatus))
	switch {
	case containsAny(n, "exception", "delivery issue"):
		// TRANSIENT hiccup (a delivery attempt failed, not the shipment): no status
		// change — the owner sees it via tracking, and the order is NOT frozen as
		// Returned so a later successful delivery still advances it. No customer msg.
		return "", false
	case containsAny(n, "rto", "return", "undelivered", "cancel", "lost", "damaged"):
		// Terminal failure/return — owner-only, never sends the customer a message.
		return statusReturned, false
	case containsAny(n, "out for delivery", "ofd"):
		return statusOutForDelivery, true
	case strings.Contains(n, "delivered"):
		return statusDelivered, true
	case containsAny(n, "shipped", "in transit", "in-transit", "intransit", "picked up", "picked-up", "dispatched"):
		return statusShipped, true
	case containsAny(n, "awb assigned", "pickup", "manifest", "pending", "not picked"):
		// Pre-ship states: no status change, no message.
		return "", false
	default:
		// Unrecognized string → the numeric code is the only backup, and only for
		// the one documented-stable value (Delivered). Anything else is a no-op.
		if code == shiprocketDeliveredCode {
			return statusDelivered, true
		}
		return "", false
	}
}

// containsAny reports whether s contains any of subs.
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
