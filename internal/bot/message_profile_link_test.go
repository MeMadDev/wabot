package bot

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// TestLiveMessagesLinkToProfile is the regression for G6: messages written by
// the LIVE inbound path (not just the one-time backfill) must carry
// customer_profile_id, or the Customers view and the Brain silently lose every
// conversation after the backfill ran. Uses the real HandleInbound with the
// Postgres store as both conversation log and profile resolver, in a throwaway
// workspace that is cascade-deleted.
//
//	DATABASE_URL=... go test -run TestLiveMessagesLinkToProfile ./internal/bot/ -v
func TestLiveMessagesLinkToProfile(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live message→profile link test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-g6') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)

	const botID, phone = "itest-g6-bot", "919876500606"
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1,'t',$2) on conflict (id) do nothing`, botID, wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from bots where id=$1`, botID)

	b := testBot() // "hello" matches a template — no LLM needed
	b.ID, b.WorkspaceID = botID, wsID
	p := &Processor{convos: s, profiles: s, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	send := func(context.Context, outbound.Message) (string, error) { return "wamid.out-g6", nil }

	// First contact: the profile doesn't exist yet when the inbound row is written.
	p.HandleInbound(ctx, b, Inbound{SenderID: phone, SenderName: "Meena", Body: "hello", MessageID: "wamid.g6-1"}, ChannelWhatsApp, send)
	// Staff reply from the panel goes through RecordOutbound directly.
	s.RecordOutbound(botID, phone, "Yes, we deliver to Noida", "wamid.staff-g6", ChannelWhatsApp)
	// A second customer turn.
	p.HandleInbound(ctx, b, Inbound{SenderID: phone, SenderName: "Meena", Body: "hello", MessageID: "wamid.g6-2"}, ChannelWhatsApp, send)

	var total, unlinked int
	var profileName string
	if err := s.pool.QueryRow(ctx,
		`select count(*), count(*) filter (where m.customer_profile_id is null),
		        coalesce(max(cp.name), '')
		   from messages m left join customer_profiles cp on cp.id = m.customer_profile_id
		  where m.bot_id = $1 and m.wa_id = $2`, botID, phone).Scan(&total, &unlinked, &profileName); err != nil {
		t.Fatal(err)
	}
	if total < 4 { // 2 inbound + ≥1 bot reply + 1 staff reply
		t.Fatalf("expected at least 4 messages, got %d", total)
	}
	if unlinked != 0 {
		t.Fatalf("%d of %d live messages are not linked to the customer profile", unlinked, total)
	}
	if profileName != "Meena" {
		t.Fatalf("linked profile name = %q, want Meena", profileName)
	}

	// Web-widget threads are not phone customers: they must stay unlinked (never
	// matched to some profile by accident).
	s.RecordOutbound(botID, "web:abc-123", "hi from the widget", "", "web")
	var webLinked int
	if err := s.pool.QueryRow(ctx,
		`select count(*) from messages where bot_id=$1 and wa_id='web:abc-123' and customer_profile_id is not null`,
		botID).Scan(&webLinked); err != nil {
		t.Fatal(err)
	}
	if webLinked != 0 {
		t.Fatalf("a web-widget message was linked to a phone profile")
	}
}
