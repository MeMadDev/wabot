package bot

import "context"

var _ campaignTouch = (*PostgresStore)(nil)

// LastOutboundWasCampaign reports whether the newest message this number's
// workspace sent the contact is a campaign send of the bot's own mode
// (marketing_campaigns.vertical = bots.vertical; sent, delivered or read,
// within the 72h attribution window) newer than every message the bot itself
// recorded to them. Campaign sends live in marketing_campaign_sends, bot and
// staff messages in messages; one round trip.
func (s *PostgresStore) LastOutboundWasCampaign(ctx context.Context, wsID, botID, waID string) (bool, error) {
	var yes bool
	err := s.pool.QueryRow(ctx,
		`select exists (
		   select 1 from marketing_campaign_sends c
		     join marketing_campaigns mc on mc.id = c.campaign_id
		     join bots b on b.id = $2 and b.workspace_id = c.workspace_id
		    where c.workspace_id = $1 and c.phone = $3
		      and mc.vertical = b.vertical
		      and c.status in ('sent','delivered','read')
		      and c.created_at > now() - interval '72 hours'
		      and c.created_at > coalesce((select max(m.created_at) from messages m
		                                    where m.bot_id = $2 and m.wa_id = $4 and m.direction = 'out'), '-infinity'))`,
		wsID, botID, normalizedPeer(waID, ChannelWhatsApp), waID).Scan(&yes)
	return yes, err
}
