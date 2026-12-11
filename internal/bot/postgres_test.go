package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestPostgresDedupLive exercises inbound dedup against a real Postgres
// (Supabase). Skipped unless DATABASE_URL is set.
//
//	DATABASE_URL=... go test -run TestPostgresDedup ./internal/bot/ -v
func TestPostgresDedupLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres dedup test")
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

	botID := "itest-bot"
	wamid := fmt.Sprintf("itest-wamid-%d", time.Now().UnixNano())
	// messages.bot_id has an FK to bots, so the test must own its bot row (otherwise
	// every insert silently fails the FK check). The bot needs a workspace (NOT NULL
	// in prod). Self-contained: create a throwaway workspace + bot, clean up via the
	// workspace cascade (workspace → bot → messages).
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-dedup') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1, 'itest', $2) on conflict (id) do nothing`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	if !s.RecordInbound(botID, "itest-wa", "hello", wamid, "whatsapp", "") {
		t.Error("first delivery should be recorded as new")
	}
	if s.RecordInbound(botID, "itest-wa", "hello", wamid, "whatsapp", "") {
		t.Error("duplicate wamid must be skipped (the bug fix)")
	}

	outWamid := fmt.Sprintf("itest-out-%d", time.Now().UnixNano())
	s.RecordOutbound(botID, "itest-wa", "hi there", outWamid, "whatsapp")
	if got := len(s.History(botID, "itest-wa")); got != 2 {
		t.Errorf("history = %d, want 2 (1 in + 1 out, dup not stored)", got)
	}

	convos, err := s.Conversations(botID)
	if err != nil {
		t.Fatal(err)
	}
	if len(convos) != 1 || convos[0].Count != 2 {
		t.Errorf("conversations = %+v, want 1 thread with count 2", convos)
	}

	// status: sent -> read; a stale "delivered" afterwards must not downgrade it.
	s.UpdateStatus(outWamid, "read", "")
	s.UpdateStatus(outWamid, "delivered", "")
	msgs, err := s.ConversationMessages(botID, "itest-wa")
	if err != nil {
		t.Fatal(err)
	}
	var outStatus string
	for _, m := range msgs {
		if m.Direction == "out" {
			outStatus = m.Status
		}
	}
	if outStatus != "read" {
		t.Errorf("outbound status = %q, want read (no downgrade)", outStatus)
	}
}

// TestPostgresConversationsExcludesCommentRows proves the inbox list (Conversations)
// excludes the `instagram_comment` channel (an audit/dedup record, not a thread) while
// keeping real `instagram` DM threads (H-9 Fix 2). Skipped unless DATABASE_URL is set.
//
//	DATABASE_URL=... go test -run TestPostgresConversationsExcludesCommentRows ./internal/bot/ -v
func TestPostgresConversationsExcludesCommentRows(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres conversations test")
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

	botID := fmt.Sprintf("itest-convo-%d", time.Now().UnixNano())
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-convo') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1, 'itest', $2) on conflict (id) do nothing`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	// A real IG DM thread (contact key carries the ig: prefix, channel "instagram").
	s.RecordInbound(botID, "ig:dm-user", "hi", fmt.Sprintf("itest-dm-%d", time.Now().UnixNano()), "instagram", "")
	// A comment-to-DM audit row (channel "instagram_comment") — must NOT surface.
	s.RecordInbound(botID, "comment-user", "PRICE?", fmt.Sprintf("itest-cmt-%d", time.Now().UnixNano()), "instagram_comment", "")

	convos, err := s.Conversations(botID)
	if err != nil {
		t.Fatal(err)
	}
	if len(convos) != 1 {
		t.Fatalf("conversations = %+v, want exactly 1 (DM thread; comment row excluded)", convos)
	}
	if convos[0].WaID != "ig:dm-user" {
		t.Errorf("surfaced thread wa_id = %q, want the ig: DM thread (comment row leaked)", convos[0].WaID)
	}
}

// TestPostgresOutboundMediaRoundTrip proves a staff-sent media message persists its
// media columns (0036) and reads back through ConversationMessages, while a plain
// RecordOutbound stays media-free (media_type ”). Skipped unless DATABASE_URL is set.
//
//	DATABASE_URL=... go test -run TestPostgresOutboundMediaRoundTrip ./internal/bot/ -v
func TestPostgresOutboundMediaRoundTrip(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres media round-trip test")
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

	botID := fmt.Sprintf("itest-media-%d", time.Now().UnixNano())
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-media') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1, 'itest', $2) on conflict (id) do nothing`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	waID := "919000000000"
	s.RecordOutbound(botID, waID, "plain text", fmt.Sprintf("itest-txt-%d", time.Now().UnixNano()), "whatsapp")
	// Document last-message carries an empty body (no doc caption); the list derives
	// the preview from media_type + media_name instead.
	s.RecordOutboundMedia(botID, waID, "", fmt.Sprintf("itest-doc-%d", time.Now().UnixNano()),
		"whatsapp", "document", "https://cdn.example/ws/abc.pdf", "report.pdf", "application/pdf", 123456)

	msgs, err := s.ConversationMessages(botID, waID)
	if err != nil {
		t.Fatal(err)
	}
	var text, media *StoredMessage
	for i := range msgs {
		switch msgs[i].MediaType {
		case "":
			text = &msgs[i]
		case "document":
			media = &msgs[i]
		}
	}
	if text == nil {
		t.Fatal("plain outbound not found")
	}
	if text.MediaURL != "" || text.MediaName != "" || text.MediaSize != 0 {
		t.Errorf("plain text row carried media metadata: %+v", text)
	}
	if media == nil {
		t.Fatal("media outbound not found")
	}
	if media.MediaURL != "https://cdn.example/ws/abc.pdf" || media.MediaName != "report.pdf" ||
		media.MediaMime != "application/pdf" || media.MediaSize != 123456 {
		t.Errorf("media columns not round-tripped: %+v", media)
	}

	// The Conversations list surfaces the LAST message's media so a photo/PDF thread
	// doesn't show a blank preview (D1).
	convos, err := s.Conversations(botID)
	if err != nil {
		t.Fatal(err)
	}
	if len(convos) != 1 {
		t.Fatalf("conversations = %d, want 1", len(convos))
	}
	if convos[0].MediaType != "document" || convos[0].MediaName != "report.pdf" {
		t.Errorf("summary media = %q/%q, want document/report.pdf", convos[0].MediaType, convos[0].MediaName)
	}
}

// MarkConversationHandled returns the write's error (the inbox route answers
// 500 on it); nothing open is not an error.
func TestMarkConversationHandledReturnsError(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the Postgres handled-write test")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkConversationHandled("itest-handled-none", "919800000009"); err != nil {
		t.Errorf("nothing open = %v, want nil", err)
	}
	s.Close()
	if err := s.MarkConversationHandled("itest-handled-none", "919800000009"); err == nil {
		t.Error("write on a closed pool = nil, want an error")
	}
}
