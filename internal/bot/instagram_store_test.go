package bot

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestResolveProfileByIGSIDLive exercises the IGSID resolver against a real
// Postgres (gated on DATABASE_URL, like the other spine integration tests). It
// proves: (1) a first DM creates a phone-LESS profile + identity; (2) a second DM
// from the same IGSID is idempotent (same profile, no new identity row); (3) a
// different IGSID makes a distinct profile; (4) the 'instagram' channel is stamped.
// Uses a throwaway workspace so it never touches the live bot / Meta reviewer data.
//
//	DATABASE_URL=... go test -run TestResolveProfileByIGSIDLive ./internal/bot/ -v
func TestResolveProfileByIGSIDLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live ResolveProfileByIGSID integration test")
	}
	// The token-at-rest crypto is unrelated here, but UpsertInstagramConnection
	// needs a key; set one if the env didn't (32 raw bytes).
	if !EncryptionEnabled() {
		_ = SetEncryptionKey("0123456789abcdef0123456789abcdef")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-igsid') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) // cascades to profiles + identities

	const igsidA = "17841400000000001"
	const igsidB = "17841400000000002"

	// 1. First DM from A → phone-less profile + identity, channel stamped.
	p1, err := s.ResolveProfileByIGSID(ctx, wsID, igsidA, "Asha IG")
	if err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	if p1.ID == "" {
		t.Fatal("no profile id returned")
	}
	if p1.Phone != "" {
		t.Errorf("expected phone-less profile, got phone=%q", p1.Phone)
	}
	if len(p1.Channels) != 1 || p1.Channels[0] != "instagram" {
		t.Errorf("channels = %v, want [instagram]", p1.Channels)
	}
	// The phone column must actually be NULL (not empty string) for the partial
	// unique index to admit multiple phone-less rows.
	var phoneNull bool
	s.pool.QueryRow(ctx, `select phone_normalized is null from customer_profiles where id=$1`, p1.ID).Scan(&phoneNull)
	if !phoneNull {
		t.Error("phone_normalized should be NULL for an IG profile")
	}

	// 2. Second DM from the SAME IGSID → same profile, idempotent (no new identity).
	p2, err := s.ResolveProfileByIGSID(ctx, wsID, igsidA, "Asha IG")
	if err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	if p2.ID != p1.ID {
		t.Fatalf("identity split: %q vs %q (same IGSID must map to one profile)", p2.ID, p1.ID)
	}
	var idCount int
	s.pool.QueryRow(ctx,
		`select count(*) from customer_identities where workspace_id=$1 and channel='instagram' and external_id=$2`,
		wsID, igsidA).Scan(&idCount)
	if idCount != 1 {
		t.Errorf("identity rows for A = %d, want 1 (idempotent)", idCount)
	}

	// 3. Different IGSID → distinct profile.
	pB, err := s.ResolveProfileByIGSID(ctx, wsID, igsidB, "Other")
	if err != nil {
		t.Fatalf("resolve B: %v", err)
	}
	if pB.ID == p1.ID {
		t.Error("different IGSIDs collapsed into one profile")
	}

	// Exactly two profiles in this workspace.
	var n int
	s.pool.QueryRow(ctx, `select count(*) from customer_profiles where workspace_id=$1`, wsID).Scan(&n)
	if n != 2 {
		t.Errorf("profile count = %d, want 2", n)
	}

	// 4. Connection upsert + routing lookup round-trip (token never returned raw).
	if err := s.UpsertInstagramConnection(ctx, wsID, "17841400000000099", "asha_handle", "LONGLIVEDTOKEN", time.Now().Add(60*24*time.Hour)); err != nil {
		t.Fatalf("upsert connection: %v", err)
	}
	conn, err := s.GetInstagramConnectionByAccountID("17841400000000099")
	if err != nil {
		t.Fatalf("lookup by account id: %v", err)
	}
	if conn.WorkspaceID != wsID || conn.DisplayName != "asha_handle" || !conn.HasToken {
		t.Errorf("connection round-trip mismatch: %+v", conn)
	}
	// The decrypted token is reachable only via the explicit accessor.
	tok, _, err := s.InstagramAccessToken(wsID)
	if err != nil || tok != "LONGLIVEDTOKEN" {
		t.Errorf("token accessor: tok=%q err=%v", tok, err)
	}
}
