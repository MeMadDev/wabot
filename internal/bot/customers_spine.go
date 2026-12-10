package bot

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/reputation"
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
		          where o.customer_profile_id = cp.id and `+spendSQL+`) as spent,
		       (select coalesce(sum(amount),0)::bigint from orders o
		          where o.customer_profile_id = cp.id and `+dueSQL+`) as due,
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
			&sum.Orders, &sum.TotalSpent, &sum.TotalDue, &sum.Conversations, &sum.NeedsAttention); err != nil {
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
	prof := CustomerProfile{Phone: phone, Orders: []Order{}, Timeline: []CustomerEvent{}}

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
	if err := s.appendMessageDigest(&prof, p.ID); err != nil {
		return prof, err
	}
	s.appendProfileEnquiries(&prof, p.ID)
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
		if countsAsSpend(o) {
			prof.TotalSpent += o.Amount
		}
		if counterBillDue(o) {
			prof.TotalDue += o.Amount
		}
		prof.Timeline = append(prof.Timeline, CustomerEvent{
			At:   o.CreatedAt,
			Kind: EventKindOrder,
			Text: fmt.Sprintf("Order · ₹%d · %s", o.Amount/100, o.Status),
			Meta: o.ID,
		})
	}
	return rows.Err()
}

// appendMessageDigest attaches the lightweight message summary — a count, the
// first-contact timestamp (+ a timeline marker), the single most-recent message as a
// preview, and the owning bot of the most-recent WhatsApp message (for the in-app
// chat deep link). It deliberately does NOT pull the thread: the conversation panel
// owns that, and the 360 page only needs the digest. Every read is filtered by
// customer_profile_id (covered by messages_profile_idx) — no full scan, no new index.
func (s *PostgresStore) appendMessageDigest(prof *CustomerProfile, pid string) error {
	ctx := context.Background()

	// Count + first contact in one cheap aggregate.
	var count int
	var firstSeen *time.Time
	if err := s.pool.QueryRow(ctx,
		`select count(*)::int, min(created_at) from messages where customer_profile_id=$1`, pid,
	).Scan(&count, &firstSeen); err != nil {
		return err
	}
	prof.MessageCount = count
	if firstSeen != nil {
		prof.FirstSeen = firstSeen.Format(time.RFC3339)
		prof.Timeline = append(prof.Timeline, CustomerEvent{
			At: prof.FirstSeen, Kind: EventKindFirstContact, Text: "First contact",
		})
	}

	// Most-recent message → a one-row preview (any channel).
	var lm StoredMessage
	var at time.Time
	err := s.pool.QueryRow(ctx,
		`select direction, body, coalesce(status,''), coalesce(error_reason,''), created_at
		   from messages where customer_profile_id=$1 order by created_at desc, id desc limit 1`, pid,
	).Scan(&lm.Direction, &lm.Body, &lm.Status, &lm.ErrorReason, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no messages on this profile
	}
	if err != nil {
		return err
	}
	lm.CreatedAt = at.Format(time.RFC3339)
	prof.LastMessage = &lm

	// Owning bot of the most-recent WhatsApp message → in-app chat deep link.
	// Left empty for a web/IG-only contact (the frontend then hides the link).
	var botID string
	err = s.pool.QueryRow(ctx,
		`select bot_id from messages
		  where customer_profile_id=$1 and channel='whatsapp'
		  order by created_at desc, id desc limit 1`, pid,
	).Scan(&botID)
	switch {
	case err == nil:
		prof.BotID = botID
	case errors.Is(err, pgx.ErrNoRows):
		// no WhatsApp message — no deep link
	default:
		return err
	}
	return nil
}

// appendProfileEnquiries adds the staff-notify enquiry events (the "customer asked
// about X" buying signals) to the timeline — previously missing from the 360 view.
// Events carry no customer_profile_id, so they bridge to the profile through its
// (bot_id, wa_id) conversations, the same join ListCustomersByWorkspace uses for
// needs-attention. Only kind='enquiry' is taken: order-kind events are already
// represented via the orders table (appendProfileOrders), so pulling them here would
// double up. Best-effort — a query error just yields no enquiry rows.
func (s *PostgresStore) appendProfileEnquiries(prof *CustomerProfile, pid string) {
	rows, err := s.pool.Query(context.Background(),
		`select e.summary, coalesce(e.intent,''), e.created_at
		   from events e
		  where e.kind='enquiry'
		    and (e.bot_id, e.wa_id) in (
		        select distinct m.bot_id, m.wa_id from messages m where m.customer_profile_id=$1)
		  order by e.created_at desc
		  limit 50`, pid)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var summary, intent string
		var at time.Time
		if err := rows.Scan(&summary, &intent, &at); err != nil {
			return
		}
		if summary == "" {
			summary = "Enquiry"
		}
		prof.Timeline = append(prof.Timeline, CustomerEvent{
			At: at.Format(time.RFC3339), Kind: EventKindEnquiry, Text: summary, Meta: intent,
		})
	}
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
		kind, text := EventKindReview, rp.ReviewText
		if rp.Route == reputation.RouteFeedback {
			kind, text = EventKindFeedback, rp.Feedback
		}
		if rp.Rating > 0 {
			text = fmt.Sprintf("%d★ %s", rp.Rating, text)
		}
		prof.Timeline = append(prof.Timeline, CustomerEvent{
			At:   rp.CreatedAt,
			Kind: kind,
			Text: text,
		})
	}
}
