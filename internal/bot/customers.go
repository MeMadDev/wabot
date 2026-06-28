package bot

import (
	"time"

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
	TotalSpent     int64    `json:"total_spent"` // paise, paid orders only
	Conversations  int      `json:"conversations"`
	NeedsAttention bool     `json:"needs_attention"`
	LastActivity   string   `json:"last_activity"` // RFC3339, max across sources
}

// CustomerProfile is the full 360 view for one customer.
type CustomerProfile struct {
	Phone       string                `json:"phone"`
	Name        string                `json:"name"`
	Email       string                `json:"email,omitempty"`
	OptInStatus string                `json:"opt_in_status,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	Channels    []string              `json:"channels"`
	Orders      []Order               `json:"orders"`
	TotalSpent  int64                 `json:"total_spent"`
	Messages    []StoredMessage       `json:"messages"`             // WhatsApp conversation
	Reputation  []reputation.Response `json:"reputation,omitempty"` // matched by phone in `contact`
	Timeline    []CustomerEvent       `json:"timeline"`             // merged, newest first
}

// CustomerEvent is one entry in the unified activity timeline.
type CustomerEvent struct {
	At   string `json:"at"`   // RFC3339
	Kind string `json:"kind"` // order | message_in | message_out | review | feedback
	Text string `json:"text"`
	Meta string `json:"meta,omitempty"`
}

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
