package main

import (
	"encoding/json"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
)

// Every insert is idempotent: a fixed demo id with ON CONFLICT DO NOTHING, or
// (bigint-keyed tables) a NOT EXISTS on the row's stable demo key. A re-run
// therefore inserts 0 rows and changes nothing.

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// emitPhase1 queues the rows later rows point at: bots, categories, products,
// customers and their modes, pets, marketing contacts, broadcasts.
func (m *model) emitPhase1() *plan {
	p := newPlan()
	ws := m.ws.WorkspaceID
	for _, b := range m.newBots {
		p.add("bots", b.Mode, `insert into bots (id, name, model, system_prompt, templates, workspace_id, vertical)
			values ($1, $2, '', $3, '[]'::jsonb, $4, $5) on conflict (id) do nothing`, b.ID, b.Name, b.Prompt, ws, b.Mode)
	}
	m.emitCatalogue(p, modeProducts, hotelCategories, hotelCatalogue)
	m.emitCatalogue(p, modePets, petCategories, petCatalogue)
	for _, n := range m.order {
		pr := m.profiles[n]
		optIn := "unknown"
		if c := m.contacts[n]; c != nil {
			optIn = c.OptIn
		}
		ch := pr.Channels
		if ch == nil {
			ch = []string{}
		}
		p.add("customer_profiles", noMode, `insert into customer_profiles (id, workspace_id, phone_normalized, name, channels,
			opt_in_status, first_seen_at, last_activity_at, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $7) on conflict do nothing`,
			pr.ID, ws, pr.P.Phone, pr.P.Name, ch, optIn, pr.First, pr.Last)
		for _, mode := range []string{modeProducts, modePets} {
			r, ok := pr.Modes[mode]
			if !ok {
				continue
			}
			p.add("customer_profile_verticals", mode, `insert into customer_profile_verticals
				(workspace_id, customer_profile_id, vertical, first_seen_at, last_activity_at)
				values ($1, $2, $3, $4, $5) on conflict do nothing`, ws, pr.ID, mode, r[0], r[1])
		}
	}
	for _, s := range m.subjects {
		p.add("subjects", modePets, `insert into subjects (id, workspace_id, customer_profile_id, kind, name, species,
			breed, birthday, status, attrs, created_at, updated_at)
			values ($1, $2, $3, 'pet', $4, $5, $6, $7::date, $8, $9::jsonb, $10, $10) on conflict (id) do nothing`,
			s.ID, ws, m.profileID(s.Phone), s.Name, s.Species, s.Breed, s.Birthday.Format("2006-01-02"),
			s.Status, mustJSON(s.Attrs), s.At)
	}
	for _, n := range m.order {
		c := m.contacts[n]
		if c == nil {
			continue
		}
		p.add("marketing_contacts", noMode, `insert into marketing_contacts (id, workspace_id, phone, name, opt_in_status,
			opt_in_source, tags, attributes, last_contacted_at, customer_profile_id, created_at, updated_at)
			values ($1, $2, $3, $4, $5, $6, $7::jsonb, '{}'::jsonb, $8, $9, $10, $10) on conflict do nothing`,
			c.ID, ws, c.Phone, c.Name, c.OptIn, c.Source, mustJSON(c.Tags), c.LastContacted, m.profileID(c.Phone), c.At)
	}
	for _, c := range m.camps {
		m.emitCampaign(p, c)
	}
	return p
}

func (m *model) emitCatalogue(p *plan, mode string, cats []string, items []item) {
	ws := m.ws.WorkspaceID
	for i, c := range cats {
		p.add("categories", mode, `insert into categories (id, workspace_id, name, position, vertical)
			values ($1, $2, $3, $4, $5) on conflict do nothing`, demoUUID("category", ws+mode+c), ws, c, i, mode)
	}
	for i, it := range items {
		mrp := ""
		if it.MRPPaise > 0 {
			mrp = rupees(it.MRPPaise)
		}
		p.add("products", mode, `insert into products (workspace_id, vertical, name, description, price, mrp, category,
			position, active, kind, unit, stock, source_platform, source_id, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, true, $9, $10, $11, $12, $13, $14)
			on conflict (workspace_id, source_platform, source_id) where source_id is not null do nothing`,
			ws, mode, it.Name, it.Desc, rupees(it.Paise), mrp, it.Category, i, it.Kind, it.Unit, it.Stock,
			demoSource, it.Key, m.clk.now.AddDate(0, 0, -95))
	}
}

func (m *model) profileID(phone string) string {
	for _, pr := range m.profiles {
		if pr.P.Phone == phone {
			return pr.ID
		}
	}
	panic("seeddemo: no profile for " + phone)
}

// emitPhase2 queues everything else; productIDs maps catalogue key → products.id
// (empty in a dry run).
func (m *model) emitPhase2(productIDs map[string]int64) *plan {
	p := newPlan()
	ws := m.ws.WorkspaceID
	for _, o := range m.orders {
		m.emitOrder(p, o, productIDs)
	}
	for _, msg := range m.messages {
		dir := "out"
		if msg.In {
			dir = "in"
		}
		wamid := demoWamid(msg.Key)
		p.add("messages", msg.Mode, `insert into messages (bot_id, wa_id, direction, body, wa_message_id, status, channel,
			customer_profile_id, campaign_id, created_at)
			select $1::text, $2::text, $3::text, $4::text, $5::text, nullif($6::text, ''), 'whatsapp', $7::uuid,
			       nullif($8::text, '')::uuid, $9::timestamptz
			 where not exists (select 1 from messages where wa_message_id = $5::text)`,
			m.bots[msg.Mode], msg.Phone, dir, msg.Body, wamid, msg.Status, m.profileID(msg.Phone), msg.CampaignID, msg.At)
	}
	for _, e := range m.events {
		p.add("events", e.Mode, `insert into events (bot_id, wa_id, kind, summary, intent, status, campaign_id, created_at)
			select $1::text, $2::text, $3::text, $4::text, $5::text, $6::text, nullif($7::text, '')::uuid, $8::timestamptz
			 where not exists (select 1 from events where bot_id = $1::text and wa_id = $2::text and kind = $3::text and summary = $4::text)`,
			m.bots[e.Mode], e.Phone, e.Kind, e.Summary, e.Intent, e.Status, e.CampaignID, e.At)
	}
	for _, s := range m.states {
		p.add("conversation_state", s.Mode, `insert into conversation_state (bot_id, wa_id, needs_attention, bot_paused, paused_at, updated_at)
			values ($1, $2, true, true, $3, $3) on conflict (bot_id, wa_id) do nothing`, m.bots[s.Mode], s.Phone, s.PausedAt)
	}
	for _, o := range m.optOuts {
		p.add("contact_opt_outs", o.Mode, `insert into contact_opt_outs (workspace_id, vertical, phone, source, bot_id, created_at)
			values ($1, $2, $3, $4, $5, $6) on conflict do nothing`,
			ws, o.Mode, o.Phone, string(consent.SourceStopKeyword), m.bots[o.Mode], o.At)
	}
	for _, s := range m.sched {
		attempts := 0
		if s.Status == "sent" {
			attempts = 1
		}
		p.add("scheduled_messages", modePets, `insert into scheduled_messages (id, workspace_id, customer_profile_id,
			subject_id, kind, category, template_key, payload, due_at, status, dedupe_key, attempts, last_error,
			wa_message_id, created_at, updated_at, sent_at, vertical)
			values ($1, $2, $3, nullif($4, '')::uuid, $5, $6, $7, $8::jsonb, $9::timestamptz, $10, $11, $12, $13,
			        nullif($14, ''), $15, coalesce($16::timestamptz, $9::timestamptz), $16::timestamptz, $17) on conflict do nothing`,
			s.ID, ws, m.profileID(s.Phone), s.SubjectID, s.Kind, s.Category, s.TemplateKey, mustJSON(s.Payload),
			s.Due, s.Status, s.Dedupe, attempts, s.LastError, s.Wamid, s.Due.Add(-petshop.UndoWindow), s.Sent, modePets)
	}
	for _, c := range m.consents {
		p.add("contact_consents", modePets, `insert into contact_consents (workspace_id, customer_profile_id, category,
			status, source, captured_by, captured_at, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $7) on conflict do nothing`,
			ws, m.profileID(c.Phone), consent.CategoryReminders, c.Status, c.Source, c.CapturedBy, c.At)
	}
	return p
}

func (m *model) emitOrder(p *plan, o orderRow, productIDs map[string]int64) {
	cat := hotelCatalogue
	if o.Mode == modePets {
		cat = petCatalogue
	}
	items := make([]bot.OrderItem, len(o.Lines))
	var sub int64
	for i, l := range o.Lines {
		it := itemByKey(cat, l.Key)
		items[i] = bot.OrderItem{ProductID: productIDs[l.Key], Name: it.Name, Price: rupees(it.Paise),
			AmountEach: it.Paise, Qty: l.Qty, Kind: it.Kind, SubjectID: l.SubjectID}
		sub += it.Paise * int64(l.Qty)
	}
	var idem *string
	if o.Source == "counter" {
		k := demoSource + ":" + o.ID
		idem = &k
	}
	var paidVia *string
	if o.PaidVia != "" {
		paidVia = &o.PaidVia
	}
	p.add("orders", o.Mode, `insert into orders (id, workspace_id, source, kind, customer_name, customer_phone,
		customer_addr, note, items, amount, subtotal, delivery_fee, currency, status, payment_status, payment_provider,
		customer_profile_id, scheduled_at, paid_at, paid_via, idempotency_key, vertical, created_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, 'INR', $13, $14, $15, $16, $17, $18, $19, $20,
		        $21, $22, $22) on conflict do nothing`,
		o.ID, m.ws.WorkspaceID, o.Source, o.Kind, o.Name, o.Phone, o.Addr, o.Note, mustJSON(items), sub+o.DeliveryFee,
		sub, o.DeliveryFee, o.Status, o.PayStatus, o.PayProvider, m.profileID(o.Phone), o.ScheduledAt, o.PaidAt,
		paidVia, idem, o.Mode, o.At)
	// Pre-claim every lifecycle stage (the counter-bill / external-order guard):
	// no order-lifecycle message can ever fire for a demo order, even if a
	// number is bound later and staff edit its status.
	p.add("order_notifications", o.Mode, `insert into order_notifications (order_id, event)
		select $1, unnest($2::text[]) on conflict do nothing`, o.ID, marketing.AutomationEvents)
}

func (m *model) emitCampaign(p *plan, c campaignRow) {
	var sent, delivered, read, failed int
	for _, s := range c.Sends {
		switch s.Status {
		case "read":
			read++
			delivered++
			sent++
		case "delivered":
			delivered++
			sent++
		case "sent":
			sent++
		case "failed":
			failed++
		}
	}
	p.add("marketing_campaigns", c.Mode, `insert into marketing_campaigns (id, workspace_id, name, template_name, language,
		variables, audience, status, total_count, sent_count, delivered_count, read_count, failed_count, created_at,
		updated_at, vertical)
		values ($1, $2, $3, $4, 'en', '[]'::jsonb, $5::jsonb, $6, $7, $8, $9, $10, $11, $12, $13, $14) on conflict do nothing`,
		c.ID, m.ws.WorkspaceID, c.Name, c.Template, mustJSON(c.Audience), marketing.CampaignDone, len(c.Sends),
		sent, delivered, read, failed, c.At, c.At.Add(20*time.Minute), c.Mode)
	for _, s := range c.Sends {
		wamid := ""
		if s.Status != "failed" {
			wamid = demoWamid("send|" + s.ID)
		}
		p.add("marketing_campaign_sends", c.Mode, `insert into marketing_campaign_sends (id, campaign_id, workspace_id,
			contact_id, phone, wa_message_id, status, error_reason, created_at, updated_at, transport)
			values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8, $9, $9, $10) on conflict do nothing`,
			s.ID, c.ID, m.ws.WorkspaceID, s.ContactID, s.Phone, wamid, s.Status, s.Err, s.At, marketing.TransportTemplate)
	}
}
