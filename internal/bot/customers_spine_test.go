package bot

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestCustomerProfileDigestLive verifies the lightened 360 read (E7/E8): the profile
// carries a message COUNT (not the full thread), a single most-recent preview, the
// first-contact marker, the owning bot for the in-app deep link, and enquiry events
// in the timeline — while the per-message message_in/message_out dump is gone. Uses a
// throwaway workspace (cascade-deleted) so it never touches real data or the live bot.
//
//	DATABASE_URL=... go test -run TestCustomerProfileDigestLive ./internal/bot/ -v
func TestCustomerProfileDigestLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live customer-profile-digest test")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-digest') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) // cascades to bots/messages/events/profiles

	const (
		botID = "itest-digest-bot"
		phone = "919876599001"
	)
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1,'t',$2) on conflict (id) do nothing`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	p, err := s.ResolveProfile(wsID, phone, "", "Ravi", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}

	// Three WhatsApp messages in known time order; the last is inbound "Any discount?".
	base := time.Now().Add(-3 * time.Hour)
	msgs := []struct {
		dir, body string
		at        time.Time
	}{
		{"in", "Hi, do you have blue kurtas?", base},
		{"out", "Yes! Sending the catalogue.", base.Add(1 * time.Minute)},
		{"in", "Any discount?", base.Add(2 * time.Minute)},
	}
	for _, m := range msgs {
		if _, err := s.pool.Exec(ctx,
			`insert into messages (bot_id, wa_id, direction, body, channel, customer_profile_id, created_at)
			 values ($1,$2,$3,$4,'whatsapp',$5,$6)`, botID, phone, m.dir, m.body, p.ID, m.at); err != nil {
			t.Fatal(err)
		}
	}

	// One enquiry event (must land in the timeline) + one order-notify event (must NOT
	// duplicate — orders are represented by the orders table, not the events dump).
	if _, err := s.pool.Exec(ctx,
		`insert into events (bot_id, wa_id, kind, summary, intent, created_at)
		 values ($1,$2,'enquiry','Asked about blue kurtas','high',$3)`, botID, phone, base.Add(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx,
		`insert into events (bot_id, wa_id, kind, summary, created_at)
		 values ($1,$2,'order','Notify order placed',$3)`, botID, phone, base.Add(150*time.Second)); err != nil {
		t.Fatal(err)
	}

	prof, err := s.GetCustomerByPhone(wsID, VerticalNone, phone)
	if err != nil {
		t.Fatal(err)
	}

	// Count, not the full list.
	if prof.MessageCount != 3 {
		t.Errorf("MessageCount = %d, want 3", prof.MessageCount)
	}
	// One-row preview = the most-recent message.
	if prof.LastMessage == nil {
		t.Fatalf("LastMessage is nil, want the most-recent message")
	}
	if prof.LastMessage.Body != "Any discount?" || prof.LastMessage.Direction != "in" {
		t.Errorf("LastMessage = %+v, want the inbound 'Any discount?'", prof.LastMessage)
	}
	// First-contact timestamp = the earliest message.
	if prof.FirstSeen == "" {
		t.Errorf("FirstSeen empty, want the first message time")
	}
	// Owning bot for the deep link.
	if prof.BotID != botID {
		t.Errorf("BotID = %q, want %q", prof.BotID, botID)
	}

	// Timeline: enquiry present + first-contact marker present; NO per-message dump,
	// and the order-notify event is not duplicated in.
	var enquiry, firstContact, orderNotify int
	for _, e := range prof.Timeline {
		switch e.Kind {
		case EventKindEnquiry:
			enquiry++
			if e.Text != "Asked about blue kurtas" || e.Meta != "high" {
				t.Errorf("enquiry event = %+v, want text/intent populated", e)
			}
		case EventKindFirstContact:
			firstContact++
		case "message_in", "message_out":
			t.Errorf("per-message event leaked into the timeline: %+v", e)
		}
		if e.Text == "Notify order placed" {
			orderNotify++
		}
	}
	if enquiry != 1 {
		t.Errorf("enquiry events in timeline = %d, want 1", enquiry)
	}
	if firstContact != 1 {
		t.Errorf("first-contact markers = %d, want 1", firstContact)
	}
	if orderNotify != 0 {
		t.Errorf("order-notify event duplicated into the timeline %d time(s), want 0", orderNotify)
	}
}
