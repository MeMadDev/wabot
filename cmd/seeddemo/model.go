package main

import (
	"time"
)

// model is the whole demo data set, built in memory (pure, deterministic for a
// given clock) before any SQL is queued. emit.go turns it into inserts.
type model struct {
	ws       target
	clk      *clock
	bots     map[string]string // mode → bot id
	newBots  []botRow
	profiles map[int]*profileRow // person n → profile
	order    []int               // person numbers in first-touch order
	subjects []subjectRow
	messages []msgRow
	events   []eventRow
	states   []stateRow
	optOuts  []optOutRow
	orders   []orderRow
	sched    []schedRow
	consents []consentRow
	contacts map[int]*contactRow
	camps    []campaignRow
}

type botRow struct{ ID, Name, Mode, Prompt string }

// botIDs are the bots the demo rows point at, one per mode.
func (m *model) botIDs() []string {
	return []string{m.bots[modeProducts], m.bots[modePets]}
}

type profileRow struct {
	ID       string
	P        person
	Channels []string
	First    time.Time
	Last     time.Time
	Modes    map[string][2]time.Time // mode → first, last activity
}

type subjectRow struct {
	ID, Phone, Name, Species, Breed, Status string
	Birthday                                time.Time
	Attrs                                   map[string]any
	At                                      time.Time
}

type msgRow struct {
	Mode, Phone, Body, Status, CampaignID, Key string
	In                                         bool
	At                                         time.Time
}

type eventRow struct {
	Mode, Phone, Kind, Intent, Summary, Status, CampaignID string
	At                                                     time.Time
}

type stateRow struct {
	Mode, Phone string
	PausedAt    time.Time
}

type optOutRow struct {
	Mode, Phone string
	At          time.Time
}

type orderLine struct {
	Key       string
	Qty       int
	SubjectID string
}

type orderRow struct {
	ID, Mode, Source, Kind, Phone, Name, Addr, Note string
	Lines                                           []orderLine
	Status, PayStatus, PayProvider, PaidVia         string
	DeliveryFee                                     int64
	At                                              time.Time
	ScheduledAt, PaidAt                             *time.Time
}

type schedRow struct {
	ID, Phone, SubjectID, Kind, Category, TemplateKey, Status, LastError, Dedupe, Wamid string
	Payload                                                                             map[string]any
	Due                                                                                 time.Time
	Sent                                                                                *time.Time
}

type consentRow struct {
	Phone, Status, Source, CapturedBy string
	At                                time.Time
}

type contactRow struct {
	ID, Phone, Name, OptIn, Source string
	Tags                           []string
	At                             time.Time
	LastContacted                  *time.Time
}

type campaignRow struct {
	ID, Mode, Name, Template string
	Audience                 map[string]any
	At                       time.Time
	Sends                    []sendRow
}

type sendRow struct {
	ID, Phone, ContactID, Status, Err string
	At                                time.Time
}

func newModel(t target, now time.Time) *model {
	return &model{ws: t, clk: newClock(now), bots: map[string]string{},
		profiles: map[int]*profileRow{}, contacts: map[int]*contactRow{}}
}

// touch records that person p was active in mode at t (creating the profile).
func (m *model) touch(p person, mode string, t time.Time, channel string) *profileRow {
	pr := m.profiles[p.N]
	if pr == nil {
		pr = &profileRow{ID: demoUUID("profile", m.ws.WorkspaceID+p.Phone), P: p, First: t, Last: t,
			Modes: map[string][2]time.Time{}}
		m.profiles[p.N] = pr
		m.order = append(m.order, p.N)
	}
	if t.Before(pr.First) {
		pr.First = t
	}
	if t.After(pr.Last) {
		pr.Last = t
	}
	r, ok := pr.Modes[mode]
	if !ok {
		r = [2]time.Time{t, t}
	}
	if t.Before(r[0]) {
		r[0] = t
	}
	if t.After(r[1]) {
		r[1] = t
	}
	pr.Modes[mode] = r
	if channel != "" && !contains(pr.Channels, channel) {
		pr.Channels = append(pr.Channels, channel)
	}
	return pr
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// chat adds one WhatsApp session of script s with person p in mode, starting at
// start; returns the time of the last turn.
func (m *model) chat(mode string, p person, pt pet, s script, start time.Time, campaignID string) time.Time {
	at := start
	for i, tn := range s.Turns {
		if i > 0 {
			at = at.Add(time.Duration(1+m.clk.intn(4)) * time.Minute)
		}
		row := msgRow{Mode: mode, Phone: p.Phone, In: tn.In, Body: fill(tn.Text, p, pt), At: at,
			Key: mode + "|" + p.Phone + "|" + s.Key + "|" + start.Format(time.RFC3339) + "|" + itoa(int64(i))}
		if !tn.In {
			row.Status = "read"
			if m.clk.now.Sub(at) < 6*time.Hour {
				row.Status = "delivered"
			}
		}
		if tn.In && i == 0 {
			row.CampaignID = campaignID
		}
		m.messages = append(m.messages, row)
	}
	m.touch(p, mode, at, "whatsapp")
	return at
}

// lead records the script's lead (if any) at at; open = still waiting on staff.
func (m *model) lead(mode string, p person, pt pet, s script, at time.Time, open bool, campaignID string) {
	if s.Lead == nil {
		return
	}
	st := "handled"
	if open {
		st = "new"
	}
	m.events = append(m.events, eventRow{Mode: mode, Phone: p.Phone, Kind: s.Lead.Kind, Intent: s.Lead.Intent,
		Summary: fill(s.Lead.Summary, p, pt), Status: st, CampaignID: campaignID, At: at})
}

// stop records a per-mode STOP (contact_opt_outs row, the S2b write path).
func (m *model) stop(mode string, p person, at time.Time) {
	m.optOuts = append(m.optOuts, optOutRow{Mode: mode, Phone: p.Phone, At: at})
}

// contact upserts person p's marketing contact (one row per phone per
// workspace); tags from both modes merge.
func (m *model) contact(p person, optIn, source string, tags []string, at time.Time) *contactRow {
	c := m.contacts[p.N]
	if c == nil {
		c = &contactRow{ID: demoUUID("contact", m.ws.WorkspaceID+p.Phone), Phone: p.Phone, Name: p.Name,
			OptIn: optIn, Source: source, At: at}
		m.contacts[p.N] = c
	}
	for _, t := range tags {
		if !contains(c.Tags, t) {
			c.Tags = append(c.Tags, t)
		}
	}
	if optIn == "opted_out" {
		c.OptIn = optIn
	}
	if at.Before(c.At) {
		c.At = at
	}
	return c
}

// campaign adds a finished broadcast to the opted-in contacts among recipients.
func (m *model) campaign(mode, key, name, template string, at time.Time, recipients []person, skip map[int]bool) campaignRow {
	c := campaignRow{ID: demoUUID("campaign", m.ws.WorkspaceID+key), Mode: mode, Name: name, Template: template,
		Audience: map[string]any{}, At: at}
	for i, p := range recipients {
		ct := m.contacts[p.N]
		if ct == nil || ct.OptIn != "opted_in" || skip[p.N] {
			continue
		}
		s := sendRow{ID: demoUUID("send", c.ID+p.Phone), Phone: p.Phone, ContactID: ct.ID,
			At: at.Add(time.Duration(i*7) * time.Second)}
		switch i % 10 {
		case 0:
			s.Status, s.Err = "failed", "131026: message undeliverable"
		case 1, 2, 3:
			s.Status = "delivered"
		case 4:
			s.Status = "sent"
		default:
			s.Status = "read"
		}
		last := s.At
		if ct.LastContacted == nil || ct.LastContacted.Before(last) {
			ct.LastContacted = &last
		}
		c.Sends = append(c.Sends, s)
	}
	m.camps = append(m.camps, c)
	return c
}

// statusForAge picks a believable order status for an order placed daysAgo.
func statusForAge(daysAgo, salt int, booking bool) string {
	switch {
	case salt%11 == 5:
		return "cancelled"
	case booking && daysAgo <= 2:
		return "pending"
	case booking && daysAgo <= 10:
		return "confirmed"
	case booking:
		return "delivered"
	case daysAgo == 0:
		return "pending"
	case daysAgo <= 2:
		return []string{"confirmed", "packed"}[salt%2]
	case daysAgo <= 5:
		return []string{"shipped", "out_for_delivery"}[salt%2]
	case salt%29 == 3:
		return "returned"
	}
	return "delivered"
}

func payFor(status string, salt int) string {
	switch status {
	case "pending":
		return "unpaid"
	case "cancelled":
		if salt%2 == 0 {
			return "refunded"
		}
		return "unpaid"
	case "returned":
		return "refunded"
	}
	return "paid"
}
