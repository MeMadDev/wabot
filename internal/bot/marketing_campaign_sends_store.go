package bot

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/marketing"
)

// Per-recipient campaign send rows (marketing_campaign_sends) and the campaign
// counters derived from them.

func (s *PostgresStore) CreateCampaignSend(snd marketing.CampaignSend) (marketing.CampaignSend, error) {
	var id string
	var created time.Time
	err := s.pool.QueryRow(context.Background(),
		`insert into marketing_campaign_sends (campaign_id, workspace_id, contact_id, phone, status)
		 values ($1,$2,$3,$4,$5) returning id::text, created_at`,
		snd.CampaignID, snd.WorkspaceID, nullUUID(snd.ContactID), snd.Phone, nz(snd.Status, marketing.SendQueued)).
		Scan(&id, &created)
	if err != nil {
		return marketing.CampaignSend{}, err
	}
	snd.ID = id
	snd.CreatedAt = created.Format(time.RFC3339)
	if snd.Status == "" {
		snd.Status = marketing.SendQueued
	}
	return snd, nil
}

// SetCampaignSendResult records a send's outcome (wamid+status, failed+reason,
// or skipped+reason) plus the transport it used (template|freeform) and
// refreshes the parent campaign's counters. In the same statement it deletes
// the phone's earlier skipped row in the campaign: a contact has one current
// skip at most, and none once a run made a real attempt (attribution anchors on
// the attempt row's own created_at).
func (s *PostgresStore) SetCampaignSendResult(sendID, wamid, status, reason, transport string) error {
	var campaignID string
	err := s.pool.QueryRow(context.Background(),
		`with upd as (
		   update marketing_campaign_sends set wa_message_id=nullif($2,''), status=$3, error_reason=$4, transport=$5
		    where id=$1 returning id, campaign_id, phone),
		 del as (
		   delete from marketing_campaign_sends d using upd
		    where d.campaign_id = upd.campaign_id and d.phone = upd.phone
		      and d.status = 'skipped' and d.id <> upd.id)
		 select campaign_id::text from upd`, sendID, wamid, status, reason, transport).Scan(&campaignID)
	if err != nil {
		return err
	}
	return s.recomputeCampaignCounters(campaignID)
}

// DropStaleCampaignSkips deletes the campaign's skipped rows for phones not in
// keep (the re-resolved audience of a resume) and refreshes the counters, so a
// contact who left the audience no longer shows as skipped.
func (s *PostgresStore) DropStaleCampaignSkips(wsID, campaignID string, keep []string) error {
	if keep == nil {
		keep = []string{}
	}
	if _, err := s.pool.Exec(context.Background(),
		`delete from marketing_campaign_sends
		  where workspace_id=$1 and campaign_id=$2 and status='skipped' and not (phone = any($3))`,
		wsID, campaignID, keep); err != nil {
		return err
	}
	return s.recomputeCampaignCounters(campaignID)
}

// sendRank orders the delivery lifecycle so the webhook never downgrades a status.
var sendRank = map[string]int{
	marketing.SendQueued: 0, marketing.SendSent: 1, marketing.SendDelivered: 2,
	marketing.SendRead: 3, marketing.SendFailed: 3,
}

// UpdateCampaignSendByWAMID advances a send's status from a delivery webhook
// (no-downgrade) and refreshes counters. ok=false when no send matches the wamid.
func (s *PostgresStore) UpdateCampaignSendByWAMID(wamid, status, reason string) bool {
	var id, campaignID, cur string
	err := s.pool.QueryRow(context.Background(),
		`select id::text, campaign_id::text, status from marketing_campaign_sends where wa_message_id=$1`, wamid).
		Scan(&id, &campaignID, &cur)
	if err != nil {
		return false // not a campaign send (likely a normal bot message)
	}
	if sendRank[status] <= sendRank[cur] && status != marketing.SendFailed {
		return true // matched, but this status doesn't advance — no change
	}
	if _, err := s.pool.Exec(context.Background(),
		`update marketing_campaign_sends set status=$2, error_reason=case when $2='failed' then $3 else error_reason end
		 where id=$1`, id, status, reason); err != nil {
		return true
	}
	_ = s.recomputeCampaignCounters(campaignID)
	return true
}

// recomputeCampaignCounters recomputes a campaign's roll-up counts from its
// sends. Each phone counts in one kind at most: sent (and beyond) wins, then
// failed (a real attempt, none reached), then skipped (no row but the skip).
func (s *PostgresStore) recomputeCampaignCounters(campaignID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update marketing_campaigns c set
		   sent_count      = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status in ('sent','delivered','read')),
		   delivered_count = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status in ('delivered','read')),
		   read_count      = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status='read'),
		   failed_count    = (select count(distinct s.phone) from marketing_campaign_sends s
		                       where s.campaign_id=c.id and s.status='failed'
		                         and not exists (select 1 from marketing_campaign_sends r
		                                          where r.campaign_id=s.campaign_id and r.phone=s.phone
		                                            and r.status in ('sent','delivered','read'))),
		   skipped_count   = (select count(distinct s.phone) from marketing_campaign_sends s
		                       where s.campaign_id=c.id and s.status='skipped'
		                         and not exists (select 1 from marketing_campaign_sends o
		                                          where o.campaign_id=s.campaign_id and o.phone=s.phone and o.status <> 'skipped'))
		 where c.id=$1`, campaignID)
	return err
}

func (s *PostgresStore) ListCampaignSends(wsID, campaignID string) ([]marketing.CampaignSend, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, campaign_id::text, workspace_id::text, coalesce(contact_id::text,''), phone,
		        coalesce(wa_message_id,''), status, error_reason, transport, created_at
		   from marketing_campaign_sends where workspace_id=$1 and campaign_id=$2 order by created_at`, wsID, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []marketing.CampaignSend
	for rows.Next() {
		var snd marketing.CampaignSend
		var created time.Time
		if err := rows.Scan(&snd.ID, &snd.CampaignID, &snd.WorkspaceID, &snd.ContactID, &snd.Phone,
			&snd.WAMessageID, &snd.Status, &snd.ErrorReason, &snd.Transport, &created); err != nil {
			return nil, err
		}
		snd.CreatedAt = created.Format(time.RFC3339)
		out = append(out, snd)
	}
	return out, rows.Err()
}
