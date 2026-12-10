package bot

import (
	"context"
	"fmt"

	"github.com/memaddev/wabot/internal/marketing"
)

// Dynamic audience segments (brain-campaign-loop T1): resolve a spine-derived audience
// to normalized phone numbers so a campaign can target "lapsed buyers" without the
// owner hand-tagging anyone. Two of the four definitions delegate to the Brain's
// existing capability audience SQL (intel_store.go) so a segment and its matching
// capability can never drift; the other two are defined here. Every segment carries
// the same complaint suppression every promo lane uses (unhandledComplaintPredicate).

// segmentPhoneCap bounds a resolved segment. Marketing audiences are small (they're
// intersected with the opted-in contact list in Go), so this is only an abuse ceiling.
const segmentPhoneCap = 5000

// ResolveSegmentPhones returns the mode's normalized phone numbers for a dynamic
// audience segment, complaint-suppressed. An unknown segment is an error.
func (s *PostgresStore) ResolveSegmentPhones(wsID, vertical, segmentID string) ([]string, error) {
	inner, err := segmentPhonesSQL(segmentID)
	if err != nil {
		return nil, err
	}
	// The inner query exposes a single phone_normalized column; the outer wrap drops
	// null/blank phones (a phone-less IG-only profile can't be messaged) and caps.
	query := fmt.Sprintf(`select phone_normalized from (%s) seg
	  where phone_normalized is not null and phone_normalized <> '' limit %d`, inner, segmentPhoneCap)
	rows, err := s.pool.Query(context.Background(), query, wsID, vertical)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var phone string
		if err := rows.Scan(&phone); err != nil {
			return nil, err
		}
		out = append(out, phone)
	}
	return out, rows.Err()
}

// segmentPhonesSQL returns a single-column ($1 = workspace_id, $2 = mode) query yielding candidate
// phone_normalized values for a segment. lapsed/recent delegate to the Brain audience
// SQL (single source of the definition); repeat/high-intent are defined here.
// Mode-scoped orders and bots keep a segment's definition inside the campaign's
// mode; ListOptedInContacts then intersects it with the mode's audience.
func segmentPhonesSQL(segmentID string) (string, error) {
	switch marketing.SegmentID(segmentID) {
	case marketing.SegmentLapsedBuyers30d:
		return segmentDelegate(audienceSQL("winback_whatsapp")), nil
	case marketing.SegmentRecentBuyers14d:
		return segmentDelegate(audienceSQL("recommend_upsell")), nil
	case marketing.SegmentRepeatBuyers:
		return `select cp.phone_normalized from customer_profiles cp
		          join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.vertical=$2
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and ` + unhandledComplaintPredicate + `)
		         group by cp.id, cp.phone_normalized
		        having count(*) filter (where o.payment_status='paid') >= 2`, nil
	case marketing.SegmentHighIntentNoOrder72h:
		return `select distinct cp.phone_normalized
		          from events e
		          join bots b on b.id=e.bot_id
		          join customer_profiles cp on cp.workspace_id=$1 and cp.phone_normalized=e.wa_id
		         where b.workspace_id=$1 and b.vertical=$2
		           and e.kind='enquiry' and e.intent in ('medium','high')
		           and e.created_at >= now()-interval '7 days'
		           and e.created_at <= now()-interval '72 hours'
		           and not exists(select 1 from orders o where o.customer_profile_id=cp.id and o.vertical=$2 and o.payment_status='paid' and o.created_at > e.created_at)
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and ` + unhandledComplaintPredicate + `)`, nil
	default:
		return "", fmt.Errorf("unknown segment %q", segmentID)
	}
}

// segmentDelegate wraps a Brain audience query (which returns name + phone_normalized)
// to expose only the phone column, so ResolveSegmentPhones filters every segment
// uniformly. The wrapped query keeps its $1 = workspace_id, $2 = mode parameters.
func segmentDelegate(inner string) string {
	return `select phone_normalized from (` + inner + `) aud`
}
