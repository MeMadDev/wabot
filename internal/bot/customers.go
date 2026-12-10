package bot

import (
	"time"

	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/reputation"
)

// Unified customer view ("Customer 360") — the manifesto's "one customer, one
// timeline." The reads are driven by the persisted spine (customer_profiles); see
// customers_spine.go for ListCustomersByWorkspace / GetCustomerByPhone. This file
// holds the shared view types and timestamp helper.

// CustomerSummary is one row in the Customers list.
type CustomerSummary struct {
	Phone          string   `json:"phone"` // normalized (e.g. 919876543210)
	Name           string   `json:"name"`
	OptInStatus    string   `json:"opt_in_status,omitempty"` // opted_in|opted_out|unknown
	Tags           []string `json:"tags,omitempty"`
	Channels       []string `json:"channels"` // any of: whatsapp, website, marketing, reviews
	Orders         int      `json:"orders"`
	TotalSpent     int64    `json:"total_spent"` // paise, orders that count as spend (countsAsSpend)
	TotalDue       int64    `json:"total_due"`   // paise, the part of TotalSpent still owed (counterBillDue)
	Conversations  int      `json:"conversations"`
	NeedsAttention bool     `json:"needs_attention"`
	LastActivity   string   `json:"last_activity"` // RFC3339, max across sources
}

// CustomerProfile is the full 360 view for one customer. The chat thread itself is
// NOT carried here — the conversation panel owns that; the 360 page needs only a
// lightweight digest (count + latest preview + the owning bot for the in-app deep
// link) plus the key-events timeline.
type CustomerProfile struct {
	Phone        string                `json:"phone"`
	BotID        string                `json:"bot_id,omitempty"` // owning bot of the most-recent WhatsApp message → /bots/{bot_id}/chats?wa=<digits>; empty for web/IG-only contacts
	Name         string                `json:"name"`
	Email        string                `json:"email,omitempty"`
	OptInStatus  string                `json:"opt_in_status,omitempty"`
	Tags         []string              `json:"tags,omitempty"`
	Channels     []string              `json:"channels"`
	Orders       []Order               `json:"orders"`
	TotalSpent   int64                 `json:"total_spent"`            // paise, as CustomerSummary.TotalSpent
	TotalDue     int64                 `json:"total_due"`              // paise, as CustomerSummary.TotalDue
	MessageCount int                   `json:"message_count"`          // persisted messages on this profile
	FirstSeen    string                `json:"first_seen,omitempty"`   // RFC3339, first message exchanged (channel first-contact)
	LastMessage  *StoredMessage        `json:"last_message,omitempty"` // most-recent message preview (one row, not the thread)
	Reputation   []reputation.Response `json:"reputation,omitempty"`   // matched by phone in `contact`
	Timeline     []CustomerEvent       `json:"timeline"`               // key events only, newest first
}

// A customer's total spent is what they bought, whether or not they have paid
// yet: every paid order, plus every counter bill that stands (paid at the counter,
// or on due and not settled yet). A voided counter bill never counts. Total due is
// the part of that still owed: standing counter bills recorded unpaid. Online
// orders count only once paid (an unpaid one is an abandoned checkout).
// spendSQL / dueSQL are the same rules over an orders row aliased o.
var (
	spendSQL = `(case when o.source = '` + petshop.OrderSource + `' then o.status <> '` + petshop.OrderVoidStatus +
		`' and o.payment_status in ('paid', 'unpaid') else o.payment_status = 'paid' end)`
	dueSQL = `(o.source = '` + petshop.OrderSource + `' and o.status <> '` + petshop.OrderVoidStatus +
		`' and o.payment_status = 'unpaid')`
)

// countsAsSpend: does the order count toward the customer's total spent (spendSQL).
func countsAsSpend(o Order) bool {
	if o.Source == petshop.OrderSource {
		return o.Status != petshop.OrderVoidStatus && (o.PaymentStatus == "paid" || o.PaymentStatus == "unpaid")
	}
	return o.PaymentStatus == "paid"
}

// counterBillDue: is the order a standing counter bill still owed (dueSQL).
func counterBillDue(o Order) bool {
	return o.Source == petshop.OrderSource && o.Status != petshop.OrderVoidStatus && o.PaymentStatus == "unpaid"
}

// CustomerEvent is one entry in the unified activity timeline.
type CustomerEvent struct {
	At   string `json:"at"`   // RFC3339
	Kind string `json:"kind"` // see the EventKind* taxonomy
	Text string `json:"text"`
	Meta string `json:"meta,omitempty"`
}

// EventKind* is the single taxonomy for CustomerEvent.Kind, shared by the timeline
// builder and the frontend renderer. Only key events land in the timeline now — the
// per-message dump was dropped.
const (
	EventKindOrder        = "order"
	EventKindEnquiry      = "enquiry"
	EventKindReview       = "review"
	EventKindFeedback     = "feedback"
	EventKindFirstContact = "first_contact"
)

// parseTS parses an RFC3339-ish timestamp; zero time on failure (so it sorts last).
func parseTS(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02T15:04:05Z07:00", s); err == nil {
		return t
	}
	return time.Time{}
}
