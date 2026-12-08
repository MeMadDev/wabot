package marketing

import (
	"fmt"
	"strings"
)

// Order-lifecycle free-form messaging (WhatsApp pillar B2). The in-window body is
// deterministic {token} substitution — NEVER an LLM call, and every money value is
// pre-formatted to a ₹ string by the caller before it lands here. The out-of-window
// path uses the approved template ({{n}} variables) instead; see Automation.

// Lifecycle body tokens. Code resolves each to a pre-formatted value; the LLM is
// never involved. TokenTrackingLink and TokenReviewLink are "droppable": when their
// resolved value is empty, the whole line containing the token is removed (so an
// unshipped order's tracking line, or a review ask with reviews turned off, simply
// disappears rather than printing a dangling label).
const (
	TokenCustomerName = "customer_name"
	TokenOrderNumber  = "order_number"
	TokenAmount       = "amount"
	TokenTrackingLink = "tracking_link"
	TokenStoreName    = "store_name"
	TokenReviewLink   = "review_link"
)

// OrderNumber is the short order reference customers see (lifecycle messages,
// counter-bill receipts): the order id's first 8 characters, upper-cased.
func OrderNumber(orderID string) string {
	if len(orderID) > 8 {
		orderID = orderID[:8]
	}
	return strings.ToUpper(orderID)
}

// droppableTokens map to true when an empty value should drop the whole line.
var droppableTokens = map[string]bool{TokenTrackingLink: true, TokenReviewLink: true}

// RenderLifecycleBody substitutes {token} values into a lifecycle message body.
// Deterministic, zero-LLM. A droppable token (tracking_link / review_link) with an
// empty value removes its entire line before substitution, so the line only appears
// when there is a real link; every other {token} is replaced in place and any unknown
// token is left untouched. values must contain a key for every droppable token
// (even empty) so the drop check is reliable. The result is trimmed.
func RenderLifecycleBody(body string, values map[string]string) string {
	lines := strings.Split(body, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if lineDropped(line, values) {
			continue
		}
		for tok, val := range values {
			line = strings.ReplaceAll(line, "{"+tok+"}", val)
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// lineDropped reports whether a line references a droppable token whose value is empty.
func lineDropped(line string, values map[string]string) bool {
	for tok := range droppableTokens {
		if values[tok] == "" && strings.Contains(line, "{"+tok+"}") {
			return true
		}
	}
	return false
}

// DefaultAutomationBody is the seeded lifecycle copy for an event when the owner has
// not written their own (Automation.FreeformBody empty). It preserves the wording of
// the original hard-coded status messages so behaviour never regresses for owners who
// never open the editor. noun is "order" or "booking" (see the settings default =
// "order"); the delivered body's review-ask line drops when {review_link} is empty.
func DefaultAutomationBody(event, noun string) string {
	if noun == "" {
		noun = "order"
	}
	switch event {
	case EventOrderConfirmed:
		return fmt.Sprintf("Hi {customer_name}, your %s is confirmed ✅", noun)
	case EventOrderShipped:
		return fmt.Sprintf("Hi {customer_name}, your %s is on its way 🚚\n{tracking_link}", noun)
	case EventOrderOutForDelivery:
		return fmt.Sprintf("Hi {customer_name}, your %s is out for delivery today 🛵\n{tracking_link}", noun)
	case EventOrderDelivered:
		return fmt.Sprintf("Hi {customer_name}, your %s has been delivered 🎉\n\nEnjoyed it? Tap to rate us — it takes 10 seconds: {review_link}", noun)
	case EventOrderCancelled:
		return fmt.Sprintf("Hi {customer_name}, your %s {order_number} has been cancelled. If this wasn't expected, reply here and we'll help.", noun)
	}
	return ""
}

// OrderNotificationLedger is the exactly-once guard for order-lifecycle messages
// (the order_notifications table). ClaimOrderNotification records that (orderID,
// event) is being sent and returns true ONLY the first time — a re-fired courier
// webhook or a re-saved order status returns false, so the caller skips the duplicate
// send. Postgres-backed; unavailable in file mode.
type OrderNotificationLedger interface {
	ClaimOrderNotification(orderID, event string) (bool, error)
}
