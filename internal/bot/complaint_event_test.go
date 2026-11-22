package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestFlagComplaintLive: a complaint notify is stored as kind='complaint' (not
// coerced to an enquiry), repeat complaints from one contact merge into ONE open
// row separate from their open enquiry, and the Brain snapshot counts it.
//
//	DATABASE_URL=... go test -run TestFlagComplaintLive ./internal/bot/ -v
func TestFlagComplaintLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live complaint-event test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-complaint') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) })
	botID := fmt.Sprintf("itest-complaint-bot-%d", time.Now().UnixNano())
	if _, err := s.pool.Exec(ctx, `insert into bots (id, name, workspace_id) values ($1, 'itest', $2)`, botID, wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.pool.Exec(ctx, `delete from bots where id=$1`, botID) })

	const wa = "919800000077"
	s.Flag(botID, wa, "enquiry", "Asked Deluxe rate for 20 Dec", "medium", "")
	s.Flag(botID, wa, "complaint", "AC not working in room, wants a refund", "none", "")
	s.Flag(botID, wa, "complaint", "Still no AC after an hour, very angry", "none", "")

	count := func(kind string) int {
		var n int
		_ = s.pool.QueryRow(ctx, `select count(*) from events where bot_id=$1 and wa_id=$2 and kind=$3 and status='new'`, botID, wa, kind).Scan(&n)
		return n
	}
	if got := count("complaint"); got != 1 {
		t.Errorf("open complaints = %d, want 1 (merged)", got)
	}
	if got := count("enquiry"); got != 1 {
		t.Errorf("open enquiries = %d, want 1 (a complaint must not merge into the lead)", got)
	}
	evs, err := s.Events(botID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "complaint" {
			found = true
			if e.Summary != "Still no AC after an hour, very angry" {
				t.Errorf("complaint summary = %q, want the newest note", e.Summary)
			}
		}
	}
	if !found {
		t.Fatalf("Events() has no complaint: %+v", evs)
	}
	snap, err := s.BusinessSnapshot(wsID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.ComplaintsCount != 1 {
		t.Errorf("snapshot complaints = %d, want 1", snap.ComplaintsCount)
	}
	s.SetHandled(botID, wa)
	if snap, _ = s.BusinessSnapshot(wsID); snap.ComplaintsCount != 0 {
		t.Errorf("a handled complaint must drop out of the snapshot, got %d", snap.ComplaintsCount)
	}
}
