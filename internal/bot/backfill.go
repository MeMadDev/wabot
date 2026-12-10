package bot

import (
	"context"
	"fmt"

	"github.com/memaddev/wabot/internal/marketing"
)

// One-time, idempotent backfill that populates the unified customer spine from the
// data we already have (orders, marketing contacts, reputation responses, WhatsApp
// conversations) and stamps each source row's customer_profile_id. Safe to re-run:
// ResolveProfile upserts by (workspace, phone) and every FK update is guarded with
// `customer_profile_id is null`, so a second run is a near no-op.
//
// Identity is resolved through the SAME marketing.NormalizePhone used at write time,
// so the persisted spine matches the live aggregation exactly (no SQL/Go drift). The
// rollup pass at the end joins on the FKs we just stamped, so it needs no
// normalization in SQL.

// BackfillReport summarizes what the backfill touched (for verification/logging).
type BackfillReport struct {
	Workspaces     int `json:"workspaces"`
	Profiles       int `json:"profiles"` // distinct profiles after backfill
	OrdersLinked   int `json:"orders_linked"`
	ContactsLinked int `json:"contacts_linked"`
	ReviewsLinked  int `json:"reviews_linked"`
	MessagesLinked int `json:"messages_linked"`
	EmailsBridged  int `json:"emails_bridged"`
	SkippedNoPhone int `json:"skipped_no_phone"` // rows whose phone couldn't normalize
}

// BackfillProfiles runs the backfill across every workspace. It returns a report and
// the first hard error (a transient per-row error is logged into SkippedNoPhone-style
// counters, not fatal, to maximize coverage on a one-time run).
func (s *PostgresStore) BackfillProfiles(ctx context.Context) (BackfillReport, error) {
	var rep BackfillReport

	wsIDs, err := s.listWorkspaceIDs(ctx)
	if err != nil {
		return rep, fmt.Errorf("list workspaces: %w", err)
	}
	rep.Workspaces = len(wsIDs)

	for _, ws := range wsIDs {
		// 1. Orders → identity + channel + FK (every mode).
		var orders []Order
		for _, v := range KnownVerticals() {
			list, err := s.ListOrdersByWorkspace(ws, v)
			if err != nil {
				return rep, fmt.Errorf("orders %s: %w", ws, err)
			}
			orders = append(orders, list...)
		}
		for _, o := range orders {
			ch := "website"
			if o.Source == "whatsapp" {
				ch = "whatsapp"
			}
			p, err := s.ResolveProfile(ws, o.CustomerPhone, "", o.CustomerName, ch)
			if err != nil {
				rep.SkippedNoPhone++
				continue
			}
			tag, _ := s.pool.Exec(ctx,
				`update orders set customer_profile_id=$1 where id=$2 and customer_profile_id is null`, p.ID, o.ID)
			rep.OrdersLinked += int(tag.RowsAffected())
			_ = touchProfileVertical(ctx, s.pool, ws, p.ID, o.Vertical)
		}

		// 2. Marketing contacts → identity + opt-in name + FK.
		contacts, err := s.listAllMarketingContacts(ws)
		if err == nil {
			for _, c := range contacts {
				p, err := s.ResolveProfile(ws, c.Phone, "", c.Name, "marketing")
				if err != nil {
					rep.SkippedNoPhone++
					continue
				}
				tag, _ := s.pool.Exec(ctx,
					`update marketing_contacts set customer_profile_id=$1 where id=$2 and customer_profile_id is null`, p.ID, c.ID)
				rep.ContactsLinked += int(tag.RowsAffected())
			}
		}

		// 3. Reputation responses → identity (from free-text contact) + FK.
		reps, err := s.ListReputationResponses(ws, "", 500)
		if err == nil {
			for _, r := range reps {
				p, err := s.ResolveProfile(ws, r.Contact, "", "", "reviews")
				if err != nil {
					rep.SkippedNoPhone++
					continue
				}
				tag, _ := s.pool.Exec(ctx,
					`update reputation_responses set customer_profile_id=$1 where id=$2 and customer_profile_id is null`, p.ID, r.ID)
				rep.ReviewsLinked += int(tag.RowsAffected())
			}
		}

		// 4. WhatsApp conversations → identity + FK on messages (per bot/wa_id).
		var bots []BotConfig
		var lerr error
		for _, v := range KnownVerticals() {
			var list []BotConfig
			if list, lerr = s.ListByWorkspace(ws, v); lerr != nil {
				break
			}
			bots = append(bots, list...)
		}
		if lerr == nil {
			for _, b := range bots {
				convs, err := s.Conversations(b.ID)
				if err != nil {
					continue
				}
				for _, c := range convs {
					if !isPhoneContact(c.WaID) {
						continue // anonymous web-widget session, not a phone customer
					}
					p, err := s.ResolveProfile(ws, c.WaID, "", "", "whatsapp")
					if err != nil {
						rep.SkippedNoPhone++
						continue
					}
					tag, _ := s.pool.Exec(ctx,
						`update messages set customer_profile_id=$1 where bot_id=$2 and wa_id=$3 and customer_profile_id is null`,
						p.ID, b.ID, c.WaID)
					rep.MessagesLinked += int(tag.RowsAffected())
					_ = touchProfileVertical(ctx, s.pool, ws, p.ID, b.Vertical)
				}
			}
		}

		// 5. Email bridge: link storefront login accounts (customers) to profiles by
		//    matching normalized phone, and copy the email + storefront_customer_id.
		rep.EmailsBridged += s.bridgeStorefrontEmails(ctx, ws)

		// 6. Rollup pass: real counts + true last_activity (joins on the stamped FKs,
		//    so this overwrites the now()-stamp ResolveProfile set during identity).
		if err := s.rollupProfiles(ctx, ws); err != nil {
			return rep, fmt.Errorf("rollup %s: %w", ws, err)
		}
	}

	_ = s.pool.QueryRow(ctx, `select count(*) from customer_profiles`).Scan(&rep.Profiles)
	return rep, nil
}

func (s *PostgresStore) listWorkspaceIDs(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `select id::text from workspaces order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// bridgeStorefrontEmails copies email + storefront_customer_id onto the matching
// profile (by normalized phone) for each storefront account that has a phone. Only
// fills an empty email — never overwrites one already set. Returns rows bridged.
func (s *PostgresStore) bridgeStorefrontEmails(ctx context.Context, ws string) int {
	rows, err := s.pool.Query(ctx,
		`select id::text, email, phone from customers where workspace_id=$1 and phone <> ''`, ws)
	if err != nil {
		return 0
	}
	defer rows.Close()
	type cust struct{ id, email, phone string }
	var custs []cust
	for rows.Next() {
		var c cust
		if err := rows.Scan(&c.id, &c.email, &c.phone); err == nil {
			custs = append(custs, c)
		}
	}
	rows.Close()

	n := 0
	for _, c := range custs {
		phone := marketing.NormalizePhone(c.phone)
		if phone == "" {
			continue
		}
		tag, _ := s.pool.Exec(ctx,
			`update customer_profiles set
			   email = coalesce(nullif(email,''), nullif($3,'')),
			   storefront_customer_id = coalesce(storefront_customer_id, $4::uuid)
			 where workspace_id=$1 and phone_normalized=$2
			   and (email is null or email='' or storefront_customer_id is null)`,
			ws, phone, c.email, c.id)
		n += int(tag.RowsAffected())
	}
	return n
}

// rollupProfiles recomputes orders_count / total_spent_paise / conversations_count /
// last_activity_at for every profile in a workspace from the linked source rows.
func (s *PostgresStore) rollupProfiles(ctx context.Context, ws string) error {
	// Orders rollup.
	if _, err := s.pool.Exec(ctx, `
		update customer_profiles cp set
		  orders_count = sub.cnt,
		  total_spent_paise = sub.paid
		from (
		  select o.customer_profile_id as pid,
		         count(*) as cnt,
		         coalesce(sum(case when `+spendSQL+` then amount else 0 end),0) as paid
		  from orders o
		  where o.workspace_id=$1 and o.customer_profile_id is not null
		  group by o.customer_profile_id
		) sub
		where cp.id = sub.pid and cp.workspace_id=$1`, ws); err != nil {
		return err
	}
	// Conversations rollup (message count per profile).
	if _, err := s.pool.Exec(ctx, `
		update customer_profiles cp set conversations_count = sub.cnt
		from (
		  select customer_profile_id as pid, count(*) as cnt
		  from messages where customer_profile_id is not null
		  group by customer_profile_id
		) sub
		where cp.id = sub.pid and cp.workspace_id=$1`, ws); err != nil {
		return err
	}
	// True last_activity = max across linked orders / messages / reputation.
	_, err := s.pool.Exec(ctx, `
		update customer_profiles cp set last_activity_at = greatest(
		  coalesce((select max(created_at) from orders                where customer_profile_id=cp.id), to_timestamp(0)),
		  coalesce((select max(created_at) from messages              where customer_profile_id=cp.id), to_timestamp(0)),
		  coalesce((select max(created_at) from reputation_responses  where customer_profile_id=cp.id), to_timestamp(0))
		)
		where cp.workspace_id=$1`, ws)
	return err
}
