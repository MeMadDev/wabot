package bot

import (
	"context"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"
)

// TestPostgresSmartSendLive proves the SQL-level Smart Send decisions against a real
// Postgres: InWindowPhones scoping (workspace + phone_number_id + inbound + whatsapp
// channel + 24h window) and CampaignFreeformDelivered (transport='freeform' AND
// delivered|read only). Self-contained: throwaway workspace/bots, cleaned up via the
// workspace cascade.
//
//	DATABASE_URL=... go test -run TestPostgresSmartSendLive ./internal/bot/ -v
func TestPostgresSmartSendLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres Smart Send test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-smartsend') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)

	uniq := time.Now().UnixNano()
	botA := fmt.Sprintf("itest-ss-a-%d", uniq)
	botB := fmt.Sprintf("itest-ss-b-%d", uniq)
	pnA := fmt.Sprintf("pnA-%d", uniq)
	pnB := fmt.Sprintf("pnB-%d", uniq)
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id, phone_number_id) values ($1,'a',$3,$5), ($2,'b',$4,$6)`,
		botA, botB, wsID, wsID, pnA, pnB); err != nil {
		t.Fatal(err)
	}

	msg := func(botID, phone, direction, channel string, ago time.Duration) {
		if _, err := s.pool.Exec(ctx,
			`insert into messages (bot_id, wa_id, direction, body, channel, created_at)
			 values ($1,$2,$3,'x',$4, now()-$5::interval)`,
			botID, phone, direction, channel, fmt.Sprintf("%d seconds", int(ago.Seconds()))); err != nil {
			t.Fatal(err)
		}
	}
	// In window: recent inbound whatsapp to botA (pnA).
	msg(botA, "919000000001", "in", "whatsapp", time.Hour)
	// Out of window: inbound to botA but > ~24h old.
	msg(botA, "919000000002", "in", "whatsapp", 25*time.Hour)
	// Excluded: an outbound message (direction filter).
	msg(botA, "919000000003", "out", "whatsapp", time.Hour)
	// Excluded: inbound to a DIFFERENT number (phone_number_id scoping).
	msg(botB, "919000000004", "in", "whatsapp", time.Hour)
	// Excluded: inbound on the web channel (channel filter).
	msg(botA, "919000000005", "in", "web", time.Hour)

	all := []string{"919000000001", "919000000002", "919000000003", "919000000004", "919000000005"}
	in, err := s.InWindowPhones(wsID, pnA, all)
	if err != nil {
		t.Fatal(err)
	}
	if len(in) != 1 || !in["919000000001"] {
		got := make([]string, 0, len(in))
		for p := range in {
			got = append(got, p)
		}
		sort.Strings(got)
		t.Fatalf("in-window = %v, want only [919000000001]", got)
	}
	// A foreign workspace never sees this number's window.
	if other, _ := s.InWindowPhones("00000000-0000-0000-0000-000000000000", pnA, all); len(other) != 0 {
		t.Errorf("foreign workspace saw %d in-window phones, want 0", len(other))
	}
	// Empty inputs short-circuit to an empty set (no query).
	if empty, _ := s.InWindowPhones(wsID, pnA, nil); len(empty) != 0 {
		t.Errorf("empty phones returned %d, want 0", len(empty))
	}

	// CampaignFreeformDelivered: freeform + delivered|read only.
	var campID string
	if err := s.pool.QueryRow(ctx,
		`insert into marketing_campaigns (workspace_id, name) values ($1,'ss') returning id::text`, wsID).Scan(&campID); err != nil {
		t.Fatal(err)
	}
	snd := func(status, transport string) {
		if _, err := s.pool.Exec(ctx,
			`insert into marketing_campaign_sends (campaign_id, workspace_id, phone, status, transport)
			 values ($1,$2,$3,$4,$5)`, campID, wsID, "919000000009", status, transport); err != nil {
			t.Fatal(err)
		}
	}
	snd("delivered", "freeform") // counts
	snd("read", "freeform")      // counts
	snd("sent", "freeform")      // sent-only → excluded
	snd("delivered", "template") // template → excluded
	snd("failed", "freeform")    // failed → excluded

	n, err := s.CampaignFreeformDelivered(campID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("CampaignFreeformDelivered = %d, want 2 (freeform delivered+read only)", n)
	}
}
