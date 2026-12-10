package bot

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// PostgresStore implements marketing.CampaignStore — the Marketing pillar's
// campaigns + per-recipient send records (M2). Separate file so the campaign
// concern is grouped and marketing_store.go stays focused (TEAM R2).
var (
	_ marketing.CampaignStore = (*PostgresStore)(nil)
	_ marketing.WindowStore   = (*PostgresStore)(nil)
)

const marketingCampaignCols = `id::text, workspace_id::text, name, coalesce(template_id::text,''), template_name, language,
	variables, audience, status, total_count, sent_count, delivered_count, read_count, failed_count, created_at, updated_at,
	vertical`

func scanCampaign(row interface{ Scan(...any) error }) (marketing.Campaign, error) {
	var c marketing.Campaign
	var vars, aud []byte
	var created, updated time.Time
	if err := row.Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.TemplateID, &c.TemplateName, &c.Language,
		&vars, &aud, &c.Status, &c.TotalCount, &c.SentCount, &c.DeliveredCount, &c.ReadCount, &c.FailedCount,
		&created, &updated, &c.Vertical); err != nil {
		return marketing.Campaign{}, err
	}
	if len(vars) > 0 {
		_ = json.Unmarshal(vars, &c.Variables)
	}
	if len(aud) > 0 {
		_ = json.Unmarshal(aud, &c.Audience)
	}
	c.CreatedAt = created.Format(time.RFC3339)
	c.UpdatedAt = updated.Format(time.RFC3339)
	return c, nil
}

// ListMarketingCampaigns returns the mode's campaigns, newest first.
func (s *PostgresStore) ListMarketingCampaigns(wsID, vertical string) ([]marketing.Campaign, error) {
	rows, err := s.pool.Query(context.Background(),
		`select `+marketingCampaignCols+` from marketing_campaigns
		  where workspace_id=$1 and vertical=$2 order by created_at desc`, wsID, vertical)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []marketing.Campaign
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetMarketingCampaign fetches one of the mode's campaigns.
func (s *PostgresStore) GetMarketingCampaign(wsID, vertical, id string) (marketing.Campaign, error) {
	row := s.pool.QueryRow(context.Background(),
		`select `+marketingCampaignCols+` from marketing_campaigns where id=$1 and workspace_id=$2 and vertical=$3`,
		id, wsID, vertical)
	c, err := scanCampaign(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return marketing.Campaign{}, errors.New("campaign not found")
	}
	return c, err
}

// CreateMarketingCampaign inserts a campaign stamped with the mode.
func (s *PostgresStore) CreateMarketingCampaign(wsID, vertical string, c marketing.Campaign) (marketing.Campaign, error) {
	row := s.pool.QueryRow(context.Background(),
		`insert into marketing_campaigns
		   (workspace_id, name, template_id, template_name, language, variables, audience, status, total_count, vertical)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 returning `+marketingCampaignCols,
		wsID, c.Name, nullUUID(c.TemplateID), c.TemplateName, c.Language,
		marshalBindings(c.Variables), marshalAudience(c.Audience), nz(c.Status, marketing.CampaignDraft), c.TotalCount,
		vertical)
	return scanCampaign(row)
}

func (s *PostgresStore) SetMarketingCampaignStatus(wsID, id, status string) error {
	_, err := s.pool.Exec(context.Background(),
		`update marketing_campaigns set status=$3 where id=$1 and workspace_id=$2`, id, wsID, status)
	return err
}

// TryMarkCampaignSending atomically flips a campaign to 'sending' (recording the
// planned audience size) in a single conditional UPDATE, but ONLY when its current
// status is one of allowedFrom. ok=true iff exactly one row moved — so only one of
// several racing callers wins, which is the concurrency gate that stops a double-send
// / re-blast for both the initial send (allowedFrom=draft) and resume (partial/failed).
func (s *PostgresStore) TryMarkCampaignSending(wsID, id string, allowedFrom []string, total int) (bool, error) {
	tag, err := s.pool.Exec(context.Background(),
		`update marketing_campaigns set status='sending', total_count=$4
		   where id=$1 and workspace_id=$2 and status = any($3)`,
		id, wsID, allowedFrom, total)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ReconcileStuckCampaigns flips any campaign left 'sending' to 'partial' and returns
// the count moved. See the boot call site in cmd/server for the single-instance
// safety rationale.
func (s *PostgresStore) ReconcileStuckCampaigns() (int, error) {
	tag, err := s.pool.Exec(context.Background(),
		`update marketing_campaigns set status='partial' where status='sending'`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// ListOptedInContacts returns the mode's audience — opted-in contacts whose
// customer is a member of the mode and has no STOP on record for it — narrowed by
// the campaign's audience filter (filtered in Go to keep the query simple;
// audiences are small). A dynamic segment, when set, wins over tags — a campaign
// targets one audience.
func (s *PostgresStore) ListOptedInContacts(wsID, vertical string, filter marketing.AudienceFilter) ([]marketing.Contact, error) {
	contacts, err := scanContacts(s.pool.Query(context.Background(),
		`select `+marketingContactCols+` from marketing_contacts
		  where workspace_id=$1 and opt_in_status='opted_in' and `+audienceInModeSQL("marketing_contacts", "$2")+`
		  order by created_at desc`, wsID, vertical))
	if err != nil {
		return nil, err
	}
	return s.filterAudience(wsID, vertical, filter, contacts)
}

// filterAudience narrows opted-in contacts to the campaign's target audience: a
// dynamic segment (resolved from the spine to a phone set) when set, otherwise the
// tag filter (unchanged behaviour). No selection = every opted-in contact.
func (s *PostgresStore) filterAudience(wsID, vertical string, filter marketing.AudienceFilter, contacts []marketing.Contact) ([]marketing.Contact, error) {
	if filter.Segment != "" {
		phones, err := s.ResolveSegmentPhones(wsID, vertical, filter.Segment)
		if err != nil {
			return nil, err
		}
		inSegment := make(map[string]bool, len(phones))
		for _, p := range phones {
			inSegment[p] = true
		}
		var out []marketing.Contact
		for _, c := range contacts {
			if inSegment[c.Phone] {
				out = append(out, c)
			}
		}
		return out, nil
	}
	if len(filter.Tags) == 0 {
		return contacts, nil
	}
	var out []marketing.Contact
	for _, c := range contacts {
		if hasAnyTag(c.Tags, filter.Tags) {
			out = append(out, c)
		}
	}
	return out, nil
}

// audienceInModeSQL is the broadcast-audience rule for contact rows of table t in
// mode (SQL expressions): the customer is a member of the mode and has no STOP on
// record for it (the legacy all-mode flag is opt_in_status itself).
func audienceInModeSQL(t, mode string) string {
	return profileInModeSQL(t+".customer_profile_id", mode) + `
	   and not exists (select 1 from contact_opt_outs aud_oo
	                    where aud_oo.workspace_id = ` + t + `.workspace_id and aud_oo.vertical = ` + mode + `
	                      and aud_oo.phone = ` + t + `.phone)`
}

func hasAnyTag(have, want []string) bool {
	set := make(map[string]bool, len(have))
	for _, t := range have {
		set[t] = true
	}
	for _, t := range want {
		if set[t] {
			return true
		}
	}
	return false
}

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

// SetCampaignSendResult records a send attempt's outcome (wamid+status or
// failed+reason) plus the transport it used (template|freeform) and refreshes the
// parent campaign's counters.
func (s *PostgresStore) SetCampaignSendResult(sendID, wamid, status, reason, transport string) error {
	var campaignID string
	err := s.pool.QueryRow(context.Background(),
		`update marketing_campaign_sends set wa_message_id=nullif($2,''), status=$3, error_reason=$4, transport=$5
		 where id=$1 returning campaign_id::text`, sendID, wamid, status, reason, transport).Scan(&campaignID)
	if err != nil {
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

// recomputeCampaignCounters recomputes a campaign's roll-up counts from its sends.
func (s *PostgresStore) recomputeCampaignCounters(campaignID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update marketing_campaigns c set
		   sent_count      = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status in ('sent','delivered','read')),
		   delivered_count = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status in ('delivered','read')),
		   read_count      = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status='read'),
		   failed_count    = (select count(*) from marketing_campaign_sends s where s.campaign_id=c.id and s.status='failed')
		 where c.id=$1`, campaignID)
	return err
}

// CampaignAttributor resolves the last-touch campaign for an inbound WhatsApp
// sender. Best-effort by contract: any error returns "" (logged warn), never
// an error — attribution must never block a live reply.
type CampaignAttributor interface {
	ResolveCampaignAttribution(workspaceID, phone string) string
}

var _ CampaignAttributor = (*PostgresStore)(nil)

// ResolveCampaignAttribution returns the id of the newest campaign that reached
// (workspace, phone) within the 72h attribution window — last-touch, most recent
// send wins (founder decision). One indexed query: the status/window predicates
// verbatim-match the marketing_campaign_sends_attrib_idx partial index. The window
// is anchored on created_at (updated_at is poisoned by delivery webhooks). No
// matching send, an empty phone, or any error → "" (no attribution).
func (s *PostgresStore) ResolveCampaignAttribution(workspaceID, phone string) string {
	if phone == "" {
		return ""
	}
	var id string
	err := s.pool.QueryRow(context.Background(),
		`select campaign_id::text from marketing_campaign_sends
		 where workspace_id=$1 and phone=$2
		   and status in ('sent','delivered','read')
		   and created_at > now() - interval '72 hours'
		 order by created_at desc limit 1`, workspaceID, phone).Scan(&id)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.Warn("campaign attribution lookup failed", "workspace", workspaceID, "error", err)
		}
		return ""
	}
	return id
}

// CampaignAttributionCounts counts the campaign's attributed repliers and leads in
// one round trip: replied = distinct contacts with a stamped inbound message,
// leads = distinct contacts with a stamped enquiry event of buying intent
// low|medium|high (unclassified "" and "none" are excluded).
func (s *PostgresStore) CampaignAttributionCounts(campaignID string) (int, int, error) {
	var replied, leads int
	err := s.pool.QueryRow(context.Background(),
		`select
		   (select count(distinct wa_id) from messages where campaign_id=$1 and direction='in'),
		   (select count(distinct wa_id) from events   where campaign_id=$1 and kind='enquiry' and intent in ('low','medium','high'))`,
		campaignID).Scan(&replied, &leads)
	return replied, leads, err
}

// CountBroadcastsSent counts the workspace's campaign messages that reached 'sent'
// or beyond (same statuses as Campaign.SentCount), across the mode's campaigns.
func (s *PostgresStore) CountBroadcastsSent(wsID, vertical string) (int, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`select count(*) from marketing_campaign_sends cs
		   join marketing_campaigns c on c.id = cs.campaign_id and c.workspace_id = cs.workspace_id
		  where cs.workspace_id=$1 and c.vertical=$3 and cs.status = any($2)`,
		wsID, []string{marketing.SendSent, marketing.SendDelivered, marketing.SendRead}, vertical).Scan(&n)
	return n, err
}

// CampaignFreeformDelivered counts the campaign's free-form (Smart Send) messages
// that were actually received: transport='freeform' AND status delivered|read (a
// merely 'sent' free-form message isn't confirmed, so it isn't counted as saved).
func (s *PostgresStore) CampaignFreeformDelivered(campaignID string) (int, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`select count(*) from marketing_campaign_sends
		  where campaign_id=$1 and transport='freeform' and status = any($2)`,
		campaignID, []string{marketing.SendDelivered, marketing.SendRead}).Scan(&n)
	return n, err
}

// InWindowPhones returns the subset of phones with a recent inbound WhatsApp message
// to the workspace's number — i.e. still inside the 24h free-form window (a small
// safety margin under 24h). One round trip; reuses the messages(bot_id, wa_id,
// created_at) index (no new index). An empty phones slice short-circuits.
func (s *PostgresStore) InWindowPhones(wsID, phoneNumberID string, phones []string) (map[string]bool, error) {
	in := make(map[string]bool, len(phones))
	if len(phones) == 0 || phoneNumberID == "" {
		return in, nil
	}
	rows, err := s.pool.Query(context.Background(),
		`select distinct m.wa_id
		   from messages m join bots b on b.id = m.bot_id
		  where b.workspace_id=$1 and b.phone_number_id=$2
		    and m.direction='in' and m.channel='whatsapp'
		    and m.wa_id = any($3)
		    and m.created_at > now() - interval '23 hours 45 minutes'`,
		wsID, phoneNumberID, phones)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		in[p] = true
	}
	return in, rows.Err()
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

func marshalBindings(b []marketing.VariableBinding) []byte {
	if b == nil {
		b = []marketing.VariableBinding{}
	}
	out, err := json.Marshal(b)
	if err != nil {
		return []byte("[]")
	}
	return out
}

func marshalAudience(a marketing.AudienceFilter) []byte {
	out, err := json.Marshal(a)
	if err != nil {
		return []byte("{}")
	}
	return out
}
