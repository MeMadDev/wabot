package bot

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// Customer 360 reads, now driven by the persisted spine (customer_profiles) instead
// of the old four-table runtime aggregation. customer_profiles is the SINGLE SOURCE
// of who the customers are (deduped by phone, real phones only — web sessions
// excluded); per-customer metrics are computed via the stamped customer_profile_id
// FKs (always current, no rollup staleness); opt-in/tags come from the linked
// marketing contact. Return types are unchanged, so the API and frontend are
// untouched.

// ListCustomersByWorkspace returns every customer in the workspace (one row per
// person), newest activity first.
func (s *PostgresStore) ListCustomersByWorkspace(wsID string) ([]CustomerSummary, error) {
	ctx := context.Background()
	rows, err := s.pool.Query(ctx, `
		select cp.phone_normalized, cp.name, cp.channels, cp.last_activity_at,
		       (select count(*)::int from orders o where o.customer_profile_id = cp.id) as orders,
		       (select coalesce(sum(amount),0)::bigint from orders o
		          where o.customer_profile_id = cp.id and o.payment_status = 'paid') as spent,
		       (select count(*)::int from messages m where m.customer_profile_id = cp.id) as conversations,
		       exists(select 1 from events e
		                join messages m on m.bot_id = e.bot_id and m.wa_id = e.wa_id
		               where m.customer_profile_id = cp.id and e.status = 'new') as needs_attention
		  from customer_profiles cp
		 where cp.workspace_id = $1
		 order by cp.last_activity_at desc nulls last, cp.phone_normalized`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CustomerSummary{}
	for rows.Next() {
		var sum CustomerSummary
		var last *time.Time
		if err := rows.Scan(&sum.Phone, &sum.Name, &sum.Channels, &last,
			&sum.Orders, &sum.TotalSpent, &sum.Conversations, &sum.NeedsAttention); err != nil {
			return nil, err
		}
		if last != nil {
			sum.LastActivity = last.Format(time.RFC3339)
		}
		out = append(out, sum)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// opt-in status + tags live on the marketing contact; attach by phone.
	for phone, c := range s.marketingByPhone(wsID) {
		for i := range out {
			if out[i].Phone == phone {
				out[i].OptInStatus = string(c.OptInStatus)
				out[i].Tags = c.Tags
				if out[i].Name == "" {
					out[i].Name = c.Name
				}
			}
		}
	}
	return out, nil
}

// GetCustomerByPhone builds the full 360 profile for one normalized phone, reading
// the profile + its linked orders / messages / reputation by FK.
func (s *PostgresStore) GetCustomerByPhone(wsID, rawPhone string) (CustomerProfile, error) {
	phone := marketing.NormalizePhone(rawPhone)
	if phone == "" {
		phone = rawPhone
	}
	prof := CustomerProfile{Phone: phone, Orders: []Order{}, Messages: []StoredMessage{}, Timeline: []CustomerEvent{}}

	p, err := scanProfileRow(s.pool.QueryRow(context.Background(), profileSelectByPhone, wsID, phone))
	if errors.Is(err, pgx.ErrNoRows) {
		return prof, nil // no such customer in the spine — empty profile (no error)
	}
	if err != nil {
		return prof, err
	}
	prof.Name = p.Name
	prof.Email = p.Email
	prof.Channels = p.Channels

	if err := s.appendProfileOrders(&prof, p.ID); err != nil {
		return prof, err
	}
	if err := s.appendProfileMessages(&prof, p.ID); err != nil {
		return prof, err
	}
	s.appendProfileReputation(&prof, p.ID)

	// opt-in status + tags + name fallback from the marketing contact.
	if c, ok := s.marketingByPhone(wsID)[phone]; ok {
		prof.OptInStatus = string(c.OptInStatus)
		prof.Tags = c.Tags
		if prof.Name == "" {
			prof.Name = c.Name
		}
	}

	// One timeline, newest first.
	sort.SliceStable(prof.Timeline, func(i, j int) bool {
		return parseTS(prof.Timeline[i].At).After(parseTS(prof.Timeline[j].At))
	})
	return prof, nil
}

// marketingByPhone returns the workspace's marketing contacts keyed by normalized
// phone (for opt-in/tags attachment). Best-effort: an error yields an empty map.
func (s *PostgresStore) marketingByPhone(wsID string) map[string]marketing.Contact {
	out := map[string]marketing.Contact{}
	contacts, err := s.ListMarketingContacts(wsID)
	if err != nil {
		return out
	}
	for _, c := range contacts {
		if ph := marketing.NormalizePhone(c.Phone); ph != "" {
			out[ph] = c
		}
	}
	return out
}

func (s *PostgresStore) appendProfileOrders(prof *CustomerProfile, pid string) error {
	rows, err := s.pool.Query(context.Background(),
		orderSelect+` where customer_profile_id=$1 order by created_at desc`, pid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return err
		}
		prof.Orders = append(prof.Orders, o)
		if o.PaymentStatus == "paid" {
			prof.TotalSpent += o.Amount
		}
		prof.Timeline = append(prof.Timeline, CustomerEvent{
			At:   o.CreatedAt,
			Kind: "order",
			Text: fmt.Sprintf("Order · ₹%d · %s", o.Amount/100, o.Status),
			Meta: o.ID,
		})
	}
	return rows.Err()
}

func (s *PostgresStore) appendProfileMessages(prof *CustomerProfile, pid string) error {
	rows, err := s.pool.Query(context.Background(),
		`select direction, body, coalesce(status,''), coalesce(error_reason,''), created_at
		   from messages where customer_profile_id=$1 order by created_at asc, id asc limit 500`, pid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m StoredMessage
		var at time.Time
		if err := rows.Scan(&m.Direction, &m.Body, &m.Status, &m.ErrorReason, &at); err != nil {
			return err
		}
		m.CreatedAt = at.Format(time.RFC3339)
		prof.Messages = append(prof.Messages, m)
		kind := "message_in"
		if m.Direction == "out" {
			kind = "message_out"
		}
		prof.Timeline = append(prof.Timeline, CustomerEvent{At: m.CreatedAt, Kind: kind, Text: m.Body})
	}
	return rows.Err()
}

func (s *PostgresStore) appendProfileReputation(prof *CustomerProfile, pid string) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, rating, route, review_text, feedback, contact, approved, handled, created_at
		   from reputation_responses where customer_profile_id=$1 order by created_at desc`, pid)
	if err != nil {
		return
	}
	defer rows.Close()
	reps, err := scanResponses(rows)
	if err != nil {
		return
	}
	for _, rp := range reps {
		prof.Reputation = append(prof.Reputation, rp)
		kind, text := "review", rp.ReviewText
		if rp.Route == "feedback" {
			kind, text = "feedback", rp.Feedback
		}
		prof.Timeline = append(prof.Timeline, CustomerEvent{
			At:   rp.CreatedAt,
			Kind: kind,
			Text: fmt.Sprintf("%d★ %s", rp.Rating, text),
		})
	}
}
