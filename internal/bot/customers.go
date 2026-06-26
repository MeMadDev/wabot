package bot

import (
	"fmt"
	"sort"
	"time"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/reputation"
)

// Unified customer view ("Customer 360") — the manifesto's "one customer, one
// timeline." Read-only aggregation, BY NORMALIZED PHONE within a workspace, across
// the data we already have: commerce orders, WhatsApp conversations, the marketing
// contact (opt-in/tags), and Google-reputation responses. No schema change — we join
// existing tables in Go (fine at SMB scale). Lives in its own file so postgres.go
// stays focused (TEAM R2).

// CustomerSummary is one row in the Customers list.
type CustomerSummary struct {
	Phone          string   `json:"phone"` // normalized (e.g. 919876543210)
	Name           string   `json:"name"`
	OptInStatus    string   `json:"opt_in_status,omitempty"` // opted_in|opted_out|unknown
	Tags           []string `json:"tags,omitempty"`
	Channels       []string `json:"channels"` // any of: whatsapp, website, marketing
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

func addChannel(set map[string]bool, ch string) {
	if ch != "" {
		set[ch] = true
	}
}

func channelList(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for _, ch := range []string{"whatsapp", "website", "marketing"} {
		if set[ch] {
			out = append(out, ch)
		}
	}
	return out
}

type custAgg struct {
	sum  CustomerSummary
	last time.Time
	chs  map[string]bool
}

// ListCustomersByWorkspace aggregates every known customer in the workspace, keyed by
// normalized phone, across orders + conversations + marketing contacts.
func (s *PostgresStore) ListCustomersByWorkspace(wsID string) ([]CustomerSummary, error) {
	orders, err := s.ListOrdersByWorkspace(wsID)
	if err != nil {
		return nil, err
	}
	contacts, err := s.ListMarketingContacts(wsID)
	if err != nil {
		return nil, err
	}
	bots, err := s.ListByWorkspace(wsID)
	if err != nil {
		return nil, err
	}

	agg := map[string]*custAgg{}
	get := func(phone string) *custAgg {
		a := agg[phone]
		if a == nil {
			a = &custAgg{sum: CustomerSummary{Phone: phone}, chs: map[string]bool{}}
			agg[phone] = a
		}
		return a
	}
	touch := func(a *custAgg, ts string) {
		if t := parseTS(ts); t.After(a.last) {
			a.last = t
		}
	}

	// Orders → spend, names, website/whatsapp channel.
	for _, o := range orders {
		ph := marketing.NormalizePhone(o.CustomerPhone)
		if ph == "" {
			continue // can't unify a customer without a phone
		}
		a := get(ph)
		a.sum.Orders++
		if o.PaymentStatus == "paid" {
			a.sum.TotalSpent += o.Amount
		}
		if o.CustomerName != "" && a.sum.Name == "" {
			a.sum.Name = o.CustomerName
		}
		if o.Source == "web" {
			addChannel(a.chs, "website")
		} else {
			addChannel(a.chs, "whatsapp")
		}
		touch(a, o.CreatedAt)
	}

	// WhatsApp conversations across the workspace's bots.
	for _, b := range bots {
		convs, err := s.Conversations(b.ID)
		if err != nil {
			continue
		}
		for _, c := range convs {
			ph := marketing.NormalizePhone(c.WaID)
			if ph == "" {
				ph = c.WaID
			}
			a := get(ph)
			a.sum.Conversations += c.Count
			if c.NeedsAttention {
				a.sum.NeedsAttention = true
			}
			addChannel(a.chs, "whatsapp")
			touch(a, c.LastAt)
		}
	}

	// Marketing contacts → name, opt-in, tags.
	for _, c := range contacts {
		ph := marketing.NormalizePhone(c.Phone)
		if ph == "" {
			ph = c.Phone
		}
		a := get(ph)
		if c.Name != "" && a.sum.Name == "" {
			a.sum.Name = c.Name
		}
		a.sum.OptInStatus = string(c.OptInStatus)
		if len(c.Tags) > 0 {
			a.sum.Tags = c.Tags
		}
		addChannel(a.chs, "marketing")
		touch(a, c.LastContactedAt)
		touch(a, c.CreatedAt)
	}

	out := make([]CustomerSummary, 0, len(agg))
	for _, a := range agg {
		a.sum.Channels = channelList(a.chs)
		if !a.last.IsZero() {
			a.sum.LastActivity = a.last.Format(time.RFC3339)
		}
		out = append(out, a.sum)
	}
	// Newest activity first; needs-attention floated up within same instant is rare.
	sort.Slice(out, func(i, j int) bool { return out[i].LastActivity > out[j].LastActivity })
	return out, nil
}

// GetCustomerByPhone builds the full 360 profile for one normalized phone.
func (s *PostgresStore) GetCustomerByPhone(wsID, rawPhone string) (CustomerProfile, error) {
	phone := marketing.NormalizePhone(rawPhone)
	if phone == "" {
		phone = rawPhone
	}
	prof := CustomerProfile{Phone: phone, Orders: []Order{}, Messages: []StoredMessage{}, Timeline: []CustomerEvent{}}
	chs := map[string]bool{}

	// Orders for this phone.
	if orders, err := s.ListOrdersByWorkspace(wsID); err == nil {
		for _, o := range orders {
			if marketing.NormalizePhone(o.CustomerPhone) != phone {
				continue
			}
			prof.Orders = append(prof.Orders, o)
			if o.PaymentStatus == "paid" {
				prof.TotalSpent += o.Amount
			}
			if o.CustomerName != "" && prof.Name == "" {
				prof.Name = o.CustomerName
			}
			if o.Source == "web" {
				addChannel(chs, "website")
			} else {
				addChannel(chs, "whatsapp")
			}
			prof.Timeline = append(prof.Timeline, CustomerEvent{
				At:   o.CreatedAt,
				Kind: "order",
				Text: fmt.Sprintf("Order · ₹%d · %s", o.Amount/100, o.Status),
				Meta: o.ID,
			})
		}
	}

	// Marketing contact (opt-in/tags/name).
	if contacts, err := s.ListMarketingContacts(wsID); err == nil {
		for _, c := range contacts {
			if marketing.NormalizePhone(c.Phone) != phone {
				continue
			}
			if c.Name != "" && prof.Name == "" {
				prof.Name = c.Name
			}
			prof.OptInStatus = string(c.OptInStatus)
			prof.Tags = c.Tags
			addChannel(chs, "marketing")
		}
	}

	// WhatsApp conversation: find the matching wa_id across the workspace's bots.
	if bots, err := s.ListByWorkspace(wsID); err == nil {
		for _, b := range bots {
			convs, err := s.Conversations(b.ID)
			if err != nil {
				continue
			}
			for _, c := range convs {
				if marketing.NormalizePhone(c.WaID) != phone && c.WaID != phone {
					continue
				}
				msgs, err := s.ConversationMessages(b.ID, c.WaID)
				if err != nil {
					continue
				}
				prof.Messages = append(prof.Messages, msgs...)
				addChannel(chs, "whatsapp")
				for _, m := range msgs {
					kind := "message_in"
					if m.Direction == "out" {
						kind = "message_out"
					}
					prof.Timeline = append(prof.Timeline, CustomerEvent{At: m.CreatedAt, Kind: kind, Text: m.Body})
				}
			}
		}
	}

	// Reputation responses whose free-text contact matches this phone.
	if reps, err := s.ListReputationResponses(wsID, "", 200); err == nil {
		for _, rp := range reps {
			if marketing.NormalizePhone(rp.Contact) != phone {
				continue
			}
			prof.Reputation = append(prof.Reputation, rp)
			kind := "review"
			text := rp.ReviewText
			if rp.Route == "feedback" {
				kind = "feedback"
				text = rp.Feedback
			}
			prof.Timeline = append(prof.Timeline, CustomerEvent{
				At:   rp.CreatedAt,
				Kind: kind,
				Text: fmt.Sprintf("%d★ %s", rp.Rating, text),
			})
		}
	}

	prof.Channels = channelList(chs)
	// One timeline, newest first.
	sort.SliceStable(prof.Timeline, func(i, j int) bool {
		return parseTS(prof.Timeline[i].At).After(parseTS(prof.Timeline[j].At))
	})
	return prof, nil
}
