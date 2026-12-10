package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestInboxMetricsAgreeLive proves every surface reads the SAME "needs reply" and
// "hot leads" numbers (metrics.go): the dashboard (AggregateStatsByWorkspace), the
// WhatsApp Overview (Stats), the Daily Brief snapshot (BusinessSnapshot) and the
// Conversations list (needs_attention rows) — before and after "Mark handled".
// A conversation with TWO open events counts once. Throwaway workspace/bot.
//
//	DATABASE_URL=... go test -run TestInboxMetricsAgreeLive ./internal/bot/ -v
func TestInboxMetricsAgreeLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live inbox-metrics test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-metrics') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) })
	botID := fmt.Sprintf("itest-metrics-bot-%d", time.Now().UnixNano())
	if _, err := s.pool.Exec(ctx, `insert into bots (id, name, workspace_id) values ($1, 'itest', $2)`, botID, wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.pool.Exec(ctx, `delete from events where bot_id=$1`, botID)
		s.pool.Exec(ctx, `delete from messages where bot_id=$1`, botID)
		s.pool.Exec(ctx, `delete from bots where id=$1`, botID)
	})

	const a, b, c, d = "919800000101", "919800000102", "919800000103", "919800000104"
	for i, wa := range []string{a, b, c, d} {
		s.RecordInbound(botID, wa, "hi", fmt.Sprintf("wamid.itest.%s.%d", botID, i), ChannelWhatsApp, "")
	}
	s.Flag(botID, a, "order", "room for 2 nights", "high", "") // a: two open events
	s.Flag(botID, a, "enquiry", "parking?", "medium", "")
	s.Flag(botID, b, "enquiry", "late checkout?", "high", "") // b: one open event
	s.Flag(botID, c, "enquiry", "wifi?", "low", "")           // c: handled below
	s.SetHandled(botID, c)
	// d complains: needs a reply, but a complaint is never a hot lead — neither a
	// new one (Flag forces intent none, kind matched case-insensitively) nor a
	// legacy row that still carries intent high.
	s.Flag(botID, d, "Complaint", "AC broken", "high", "")
	var dIntent string
	if err := s.pool.QueryRow(ctx, `select intent from events where bot_id=$1 and wa_id=$2 and kind='complaint'`, botID, d).Scan(&dIntent); err != nil || dIntent != "none" {
		t.Errorf("complaint intent = %q (err %v), want none", dIntent, err)
	}
	if _, err := s.pool.Exec(ctx, `insert into events (bot_id,wa_id,kind,summary,intent) values ($1,$2,'complaint','legacy','high')`, botID, d); err != nil {
		t.Fatal(err)
	}

	check := func(label string, wantNeeds, wantHot int) {
		t.Helper()
		agg, err := s.AggregateStatsByWorkspace(wsID, "")
		if err != nil {
			t.Fatal(err)
		}
		st, err := s.Stats(botID)
		if err != nil {
			t.Fatal(err)
		}
		snap, err := s.BusinessSnapshot(wsID)
		if err != nil {
			t.Fatal(err)
		}
		convos, err := s.Conversations(botID)
		if err != nil {
			t.Fatal(err)
		}
		list := 0
		for _, cv := range convos {
			if cv.NeedsAttention {
				list++
			}
		}
		got := map[string]int{"dashboard": agg.NeedsReply, "overview": st.NeedsReply, "brief": snap.NeedsReplyCount, "conversations": list}
		for k, v := range got {
			if v != wantNeeds {
				t.Errorf("%s: %s needs_reply = %d, want %d (all: %v)", label, k, v, wantNeeds, got)
			}
		}
		hot := map[string]int{"dashboard": agg.HotLeads, "overview": st.HotLeads, "brief": snap.HotLeadsCount}
		for k, v := range hot {
			if v != wantHot {
				t.Errorf("%s: %s hot_leads = %d, want %d (all: %v)", label, k, v, wantHot, hot)
			}
		}
	}
	check("before", 3, 2)
	s.SetHandled(botID, a) // "Mark handled" on a
	check("after mark handled", 2, 1)

	agg, _ := s.AggregateStatsByWorkspace(wsID, "")
	if agg.OpenWhatsAppOrders != 0 {
		t.Errorf("open WhatsApp orders = %d, want 0 after handling a", agg.OpenWhatsAppOrders)
	}
}
