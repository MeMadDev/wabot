package bot

import (
	"context"
	"encoding/json"

	"github.com/memaddev/wabot/internal/intel"
)

// The Brain's execution + outcome-attribution store (BRAIN_V2_PLAN §5.2/§5.3).
// Split from intel_store.go (R2): recommendation drafting/reads/roster stay there,
// the campaign-linking + attribution SQL lives here. intel stays a leaf package —
// the orchestration is in internal/httpapi/intel_exec.go; these are pure store
// helpers (0 tokens). All are workspace-scoped.

// GetRecommendationExecution returns a recommendation's non-PII execution state: the
// drafted message + any linked campaign + the persisted audience counts. It NEVER
// selects audience.phones (PII, BRAIN_V2_PLAN §7.2) — the send endpoint resolves
// phones fresh when it needs them and never echoes them.
func (s *PostgresStore) GetRecommendationExecution(wsID, id string) (intel.RecExecution, error) {
	var ex intel.RecExecution
	err := s.pool.QueryRow(context.Background(),
		`select coalesce(draft->>'message',''),
		        coalesce(audience->>'campaign_id',''),
		        coalesce(audience->>'template_id',''),
		        coalesce((audience->>'count')::int,0),
		        coalesce((audience->>'opted_in_count')::int,0)
		   from recommendations where workspace_id=$1 and id=$2`, wsID, id).
		Scan(&ex.DraftMessage, &ex.CampaignID, &ex.TemplateID, &ex.Count, &ex.OptedInCount)
	return ex, err
}

// LinkRecommendationCampaign atomically links a draft campaign to a recommendation and
// marks it approved, then returns the EFFECTIVE campaign_id the rec now points at. The
// claim is conditional — it only writes when no campaign is linked yet — so a concurrent
// double-click can't overwrite (and orphan) the first linked campaign. After the claim
// it re-reads the stored campaign_id: ours when we won the race, the concurrent winner's
// when we lost. On a lost race the caller's just-created losing draft (aud.CampaignID)
// is deleted here so a double-click leaves exactly ONE draft campaign. Idempotent; the
// owner reviews & sends in Marketing (opt-in re-enforced there); ComputeOutcomes flips
// the rec to executed once the campaign leaves draft. Phones are stored for later
// attribution and are never returned by any read API.
func (s *PostgresStore) LinkRecommendationCampaign(wsID, id string, aud intel.RecAudience) (string, error) {
	ctx := context.Background()
	payload, _ := json.Marshal(aud) // SentAt is nil here → omitted; frozen at reconcile
	if _, err := s.pool.Exec(ctx,
		`update recommendations set status='approved', audience=$3, acted_at=now()
		  where workspace_id=$1 and id=$2 and (audience->>'campaign_id') is null`,
		wsID, id, payload); err != nil {
		return "", err
	}
	var effective string
	if err := s.pool.QueryRow(ctx,
		`select coalesce(audience->>'campaign_id','') from recommendations where workspace_id=$1 and id=$2`,
		wsID, id).Scan(&effective); err != nil {
		return "", err
	}
	// Lost the race: the draft we just created is now an orphan — remove it (best-effort;
	// only ever deletes an unsent draft we made this call) so exactly one survives.
	if aud.CampaignID != "" && effective != aud.CampaignID {
		_, _ = s.pool.Exec(ctx,
			`delete from marketing_campaigns where workspace_id=$1 and id=$2 and status='draft'`,
			wsID, aud.CampaignID)
	}
	return effective, nil
}

// MarkRecommendationExecuted flips a recommendation to executed — the inbox lane's
// click-through and informational acknowledgements (no campaign to track).
func (s *PostgresStore) MarkRecommendationExecuted(wsID, id string) error {
	_, err := s.pool.Exec(context.Background(),
		`update recommendations set status='executed', acted_at=now() where workspace_id=$1 and id=$2`, wsID, id)
	return err
}

// TagAudienceContacts adds tag to the marketing_contacts matching any of phones
// (idempotent — never duplicates the tag) and returns how many contacts matched and,
// of those, how many have opted in (the send-eligible count the engine re-enforces at
// send via ListOptedInContacts). This is the bridge from the spine-resolved audience
// to the marketing engine (BRAIN_V2_PLAN §5.2). No opt-in is granted here.
func (s *PostgresStore) TagAudienceContacts(wsID string, phones []string, tag string) (matched, optedIn int, err error) {
	if len(phones) == 0 {
		return 0, 0, nil
	}
	// Only the Brain's mode's contacts are tagged; the opted-in count is its
	// send-eligible audience (audienceInModeSQL: no STOP to that mode).
	err = s.pool.QueryRow(context.Background(), `
		with upd as (
		  update marketing_contacts
		     set tags = case when tags @> to_jsonb($3::text) then tags
		                     else coalesce(tags,'[]'::jsonb) || to_jsonb($3::text) end
		   where workspace_id=$1 and phone = any($2::text[])
		     and `+profileInModeSQL("marketing_contacts.customer_profile_id", "$4")+`
		  returning opt_in_status = 'opted_in' and `+audienceInModeSQL("marketing_contacts", "$4")+` as eligible
		)
		select count(*), count(*) filter (where eligible) from upd`,
		wsID, phones, tag, brainMode).Scan(&matched, &optedIn)
	return matched, optedIn, err
}

// CountOptedInAmong counts how many of phones are opted-in marketing contacts (the
// send-eligible slice of a resolved audience). Read-only — it grants no opt-in and
// tags nothing, so the draft endpoint can surface the same count TagAudienceContacts
// returns on send, with no side effects. Empty phones ⇒ 0.
func (s *PostgresStore) CountOptedInAmong(wsID string, phones []string) (int, error) {
	if len(phones) == 0 {
		return 0, nil
	}
	var n int
	err := s.pool.QueryRow(context.Background(),
		`select count(*) from marketing_contacts
		  where workspace_id=$1 and phone = any($2::text[]) and opt_in_status='opted_in'
		    and `+audienceInModeSQL("marketing_contacts", "$3"),
		wsID, phones, brainMode).Scan(&n)
	return n, err
}

// ComputeOutcomes closes the Brain's learning loop (BRAIN_V2_PLAN §5.3), 0 tokens,
// two pure-SQL steps (workspace-scoped):
//
//  1. Reconcile — an approved rec whose linked campaign has LEFT draft flips to
//     executed and freezes sent_at from the campaign's updated_at (single source,
//     R1). Guarded on status='approved' so it happens once; sent_at never re-moves.
//
//  2. Attribute — for each executed rec in the last ~30d with a frozen send anchor
//     whose outcome isn't final yet: count the audience phones that placed a PAID
//     order within 7 days of sent_at (via the spine key customer_profiles.phone_
//     normalized ⋈ orders.customer_profile_id) and the revenue it brought. final
//     becomes true once the 7-day window has closed — frozen thereafter (the WHERE
//     stops re-touching it, so a late refund can't rewrite a settled outcome).
func (s *PostgresStore) ComputeOutcomes(wsID string) error {
	ctx := context.Background()

	// (1) Reconcile status + freeze the send anchor from the linked campaign, AND
	// overwrite the frozen cohort (audience.phones + opted_in_count) with the campaign's
	// ACTUAL sends. A dynamic-segment campaign resolves its recipients fresh at send time,
	// so the draft-time cohort we linked can diverge from who was really messaged; step
	// (2)'s attribution SQL must measure against the real cohort. sent = the distinct
	// phones that reached 'sent' or beyond (mirrors CountBroadcastsSent's statuses). When
	// a campaign has no send rows (edge/legacy), the existing frozen cohort is kept so
	// phones and opted_in_count stay mutually consistent (the returned≤sent invariant).
	// The campaign join is double-scoped to the rec's workspace (defense-in-depth).
	if _, err := s.pool.Exec(ctx, `
		update recommendations r set
		   status = 'executed',
		   acted_at = now(),
		   audience = jsonb_set(
		              jsonb_set(
		              jsonb_set(r.audience, '{sent_at}', to_jsonb(c.updated_at), true),
		              '{phones}', coalesce(sent.phones, r.audience->'phones', '[]'::jsonb), true),
		              '{opted_in_count}',
		              case when sent.phones is not null then to_jsonb(sent.n)
		                   else coalesce(r.audience->'opted_in_count', '0'::jsonb) end, true)
		  from marketing_campaigns c
		  left join lateral (
		      select jsonb_agg(distinct s.phone) as phones, count(distinct s.phone) as n
		        from marketing_campaign_sends s
		       where s.campaign_id = c.id and s.status in ('sent','delivered','read')
		  ) sent on true
		 where r.workspace_id = $1
		   and c.workspace_id = r.workspace_id
		   and r.status = 'approved'
		   and (r.audience->>'campaign_id') is not null
		   and c.id = (r.audience->>'campaign_id')::uuid
		   and c.status <> 'draft'`, wsID); err != nil {
		return err
	}

	// (2) Attribute outcomes for executed recs with a frozen send anchor. `returned`
	// and `revenue_paise` count ONLY within the cohort we actually messaged — the
	// opted-in recipients in the Brain's mode with no STOP to it (an EXISTS on
	// marketing_contacts + audienceInModeSQL) — so the returned set is a
	// strict subset of `sent` (= opted_in_count) and can never exceed it (an audience
	// member who is not opted-in was never sent to, so a paid order from them is not
	// attributed). Orders are double-scoped to the rec's workspace (defense-in-depth).
	// The correlated subqueries reference the target rec r (allowed in the SET clause);
	// the audience is tiny (≤500 phones), so the double scan is negligible.
	_, err := s.pool.Exec(ctx, `
		update recommendations r set outcome = jsonb_build_object(
		    'sent',          coalesce((r.audience->>'opted_in_count')::int, 0),
		    'replied',       (select count(distinct wa_id) from messages
		                       where campaign_id = nullif(r.audience->>'campaign_id','')::uuid and direction='in'),
		    'leads',         (select count(distinct wa_id) from events
		                       where campaign_id = nullif(r.audience->>'campaign_id','')::uuid
		                         and kind='enquiry' and intent in ('low','medium','high')),
		    'returned',      (select count(distinct o.customer_profile_id)
		                        from customer_profiles cp join orders o on o.customer_profile_id=cp.id and o.workspace_id=r.workspace_id and o.vertical=r.vertical
		                       where cp.workspace_id=r.workspace_id
		                         and cp.phone_normalized in (select jsonb_array_elements_text(r.audience->'phones'))
		                         and exists (select 1 from marketing_contacts mc
		                                      where mc.workspace_id=r.workspace_id
		                                        and mc.phone=cp.phone_normalized
		                                        and mc.opt_in_status='opted_in'
		                                        and `+audienceInModeSQL("mc", "$2")+`)
		                         and o.payment_status='paid'
		                         and o.created_at >= (r.audience->>'sent_at')::timestamptz
		                         and o.created_at <= (r.audience->>'sent_at')::timestamptz + interval '7 days'),
		    'revenue_paise', (select coalesce(sum(o.amount),0)
		                        from customer_profiles cp join orders o on o.customer_profile_id=cp.id and o.workspace_id=r.workspace_id and o.vertical=r.vertical
		                       where cp.workspace_id=r.workspace_id
		                         and cp.phone_normalized in (select jsonb_array_elements_text(r.audience->'phones'))
		                         and exists (select 1 from marketing_contacts mc
		                                      where mc.workspace_id=r.workspace_id
		                                        and mc.phone=cp.phone_normalized
		                                        and mc.opt_in_status='opted_in'
		                                        and `+audienceInModeSQL("mc", "$2")+`)
		                         and o.payment_status='paid'
		                         and o.created_at >= (r.audience->>'sent_at')::timestamptz
		                         and o.created_at <= (r.audience->>'sent_at')::timestamptz + interval '7 days'),
		    'computed_at',   now(),
		    'final',         ((r.audience->>'sent_at')::timestamptz < now() - interval '7 days')
		)
		 where r.workspace_id = $1
		   and r.status = 'executed'
		   and r.created_at >= now() - interval '30 days'
		   and coalesce(r.audience->>'sent_at','') <> ''
		   and coalesce(r.outcome->>'final','') <> 'true'`, wsID, brainMode)
	return err
}

// OutcomeProof aggregates the last 7 days of executed actions + what they brought
// back (BRAIN_V2_PLAN §5.3), for the GET /api/brief proof strip. NULL-tolerant so
// actions with no outcome yet (or inbox-lane actions, which carry no revenue) count
// toward actions_7d and contribute 0 to the returned/revenue totals. Cross-sell recs
// are EXCLUDED (S5): a billing-lane click is an owner upgrade, not customer work, so it
// must never inflate actions_7d or the returned/revenue proof.
func (s *PostgresStore) OutcomeProof(wsID string) (intel.Proof, error) {
	var p intel.Proof
	err := s.pool.QueryRow(context.Background(), `
		select count(*),
		       coalesce(sum((outcome->>'returned')::int),0),
		       coalesce(sum((outcome->>'revenue_paise')::bigint),0)
		  from recommendations
		 where workspace_id=$1 and status='executed' and acted_at >= now()-interval '7 days'
		   and capability_id not like 'crosssell_%'`, wsID).
		Scan(&p.Actions7d, &p.CustomersReturned, &p.RevenuePaise)
	return p, err
}
