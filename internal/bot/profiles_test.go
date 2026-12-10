package bot

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
)

// --- Pure unit tests (no DB): the merge semantics that are the single source of
// truth for ResolveProfile. ---

func TestMergeChannels(t *testing.T) {
	cases := []struct {
		name     string
		existing []string
		add      []string
		want     []string
	}{
		{"empty", nil, nil, []string{}},
		{"single", nil, []string{"whatsapp"}, []string{"whatsapp"}},
		{"dedup", []string{"whatsapp"}, []string{"whatsapp"}, []string{"whatsapp"}},
		{"canonical order", nil, []string{"marketing", "whatsapp", "website"}, []string{"whatsapp", "website", "marketing"}},
		{"drop empty", []string{"whatsapp"}, []string{""}, []string{"whatsapp"}},
		{"union", []string{"whatsapp"}, []string{"reviews"}, []string{"whatsapp", "reviews"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mergeChannels(c.existing, c.add...)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("mergeChannels(%v, %v) = %v, want %v", c.existing, c.add, got, c.want)
			}
		})
	}
}

func TestIsPhoneContact(t *testing.T) {
	cases := map[string]bool{
		"918306033406":                         true,  // real WhatsApp number
		"907171084045264":                      true,  // bare international number
		"web:00ce90717a1c08bf404ef5e2fadb6ad4": false, // web session whose digits look like a phone
		"web:b3273adf627eb6e662a5057c81cf3da8": false,
		"":                                     false,
	}
	for in, want := range cases {
		if got := isPhoneContact(in); got != want {
			t.Errorf("isPhoneContact(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestApplyProfileMerge(t *testing.T) {
	t.Run("fills empty email and name", func(t *testing.T) {
		p := Profile{Phone: "919876543210"}
		applyProfileMerge(&p, "a@x.com", "Asha", "whatsapp")
		if p.Email != "a@x.com" || p.Name != "Asha" {
			t.Fatalf("got email=%q name=%q", p.Email, p.Name)
		}
		if !reflect.DeepEqual(p.Channels, []string{"whatsapp"}) {
			t.Fatalf("channels = %v", p.Channels)
		}
	})

	t.Run("never overwrites known email or name", func(t *testing.T) {
		p := Profile{Email: "first@x.com", Name: "Real Name"}
		applyProfileMerge(&p, "second@x.com", "Other", "website")
		if p.Email != "first@x.com" {
			t.Errorf("email overwritten: %q", p.Email)
		}
		if p.Name != "Real Name" {
			t.Errorf("name overwritten: %q", p.Name)
		}
	})

	t.Run("accumulates channels across calls", func(t *testing.T) {
		p := Profile{}
		applyProfileMerge(&p, "", "", "whatsapp")
		applyProfileMerge(&p, "", "", "website")
		applyProfileMerge(&p, "", "", "whatsapp") // dup
		if !reflect.DeepEqual(p.Channels, []string{"whatsapp", "website"}) {
			t.Errorf("channels = %v, want [whatsapp website]", p.Channels)
		}
	})

	t.Run("trims whitespace-only inputs", func(t *testing.T) {
		p := Profile{}
		applyProfileMerge(&p, "   ", "  ", "marketing")
		if p.Email != "" || p.Name != "" {
			t.Errorf("whitespace leaked: email=%q name=%q", p.Email, p.Name)
		}
	})
}

// --- Integration test (gated on DATABASE_URL): the full ResolveProfile round-trip
// against a real Postgres. Cleans up after itself; uses a throwaway workspace so it
// never touches the live bot or the Meta reviewer account.
//
//	DATABASE_URL=... go test -run TestResolveProfileLive ./internal/bot/ -v
func TestResolveProfileLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live ResolveProfile integration test")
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

	// Throwaway workspace so we never collide with real data.
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-profiles') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) // cascades to profiles

	// 1. First touch via WhatsApp with a messy phone → creates one profile.
	p1, err := s.ResolveProfile(wsID, "+91 98765 43210", "", "Asha", "whatsapp")
	if err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	if p1.Phone != "919876543210" {
		t.Errorf("phone not normalized: %q", p1.Phone)
	}
	if p1.Name != "Asha" {
		t.Errorf("name = %q", p1.Name)
	}

	// 2. Same person via storefront (different phone format + email) → SAME row, email added.
	p2, err := s.ResolveProfile(wsID, "098765 43210", "asha@example.com", "", "website")
	if err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	if p2.ID != p1.ID {
		t.Fatalf("identity split: %q vs %q (should be one profile)", p2.ID, p1.ID)
	}
	if p2.Email != "asha@example.com" {
		t.Errorf("email not merged: %q", p2.Email)
	}
	if p2.Name != "Asha" {
		t.Errorf("name lost on merge: %q", p2.Name)
	}
	wantCh := map[string]bool{"whatsapp": true, "website": true}
	if len(p2.Channels) != 2 || !wantCh[p2.Channels[0]] || !wantCh[p2.Channels[1]] {
		t.Errorf("channels = %v, want whatsapp+website", p2.Channels)
	}

	// 3. Idempotent: resolving again changes nothing structurally.
	p3, err := s.ResolveProfile(wsID, "919876543210", "", "", "whatsapp")
	if err != nil {
		t.Fatalf("third resolve: %v", err)
	}
	if p3.ID != p1.ID {
		t.Errorf("idempotent resolve created a new row: %q", p3.ID)
	}

	// 4. Unusable phone → ErrNoPhone, no row invented.
	if _, err := s.ResolveProfile(wsID, "123", "x@y.com", "Bad", "whatsapp"); err != ErrNoPhone {
		t.Errorf("expected ErrNoPhone for junk phone, got %v", err)
	}

	// Exactly one profile exists in this workspace.
	var n int
	if err := s.pool.QueryRow(ctx, `select count(*) from customer_profiles where workspace_id=$1`, wsID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("profile count = %d, want 1 (identity must be unified)", n)
	}
}

// TestWritableProfilesLive exercises edit + merge against a real Postgres.
//
//	DATABASE_URL=... go test -run TestWritableProfilesLive ./internal/bot/ -v
func TestWritableProfilesLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live writable-profiles test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-writable') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)

	// Two profiles for the same person (different numbers that didn't auto-unify).
	keep, _ := s.ResolveProfile(wsID, "919876500001", "", "Asha", "whatsapp")
	dup, _ := s.ResolveProfile(wsID, "919876500002", "asha@x.com", "", "website")

	// A message linked to the duplicate — must re-point to keep on merge.
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ('itest-wb-bot','t',$1) on conflict (id) do nothing`, wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from bots where id='itest-wb-bot'`)
	if _, err := s.pool.Exec(ctx,
		`insert into messages (bot_id, wa_id, direction, body, customer_profile_id)
		 values ('itest-wb-bot','919876500002','in','hi',$1)`, dup.ID); err != nil {
		t.Fatal(err)
	}

	// 1. Edit name/email on the kept profile.
	upd, err := s.UpdateProfileFields(wsID, "919876500001", "Asha Sharma", "asha.s@x.com")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if upd.Name != "Asha Sharma" || upd.Email != "asha.s@x.com" {
		t.Errorf("edit failed: name=%q email=%q", upd.Name, upd.Email)
	}

	// 2. Merge the duplicate into keep.
	merged, err := s.MergeProfiles(wsID, "919876500001", "919876500002")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	// Channels unioned.
	if len(merged.Channels) != 2 {
		t.Errorf("merged channels = %v, want whatsapp+website", merged.Channels)
	}
	// Duplicate profile gone → exactly one profile remains.
	var n int
	s.pool.QueryRow(ctx, `select count(*) from customer_profiles where workspace_id=$1`, wsID).Scan(&n)
	if n != 1 {
		t.Errorf("profiles after merge = %d, want 1", n)
	}
	// The duplicate's message now points at the kept profile.
	var msgProfile string
	s.pool.QueryRow(ctx,
		`select customer_profile_id::text from messages where bot_id='itest-wb-bot' and wa_id='919876500002'`).Scan(&msgProfile)
	if msgProfile != keep.ID {
		t.Errorf("message not re-pointed: got %s, want %s", msgProfile, keep.ID)
	}
	// Conversations rollup reflects the moved message.
	if merged.ConversationsCount != 1 {
		t.Errorf("conversations_count = %d, want 1 after merge", merged.ConversationsCount)
	}
}

// TestImportContactsSpineLive verifies the founder's "one contact store" rule end
// to end: a CSV batch import of marketing contacts must land in the unified spine
// (customer_profiles) in the SAME transaction — new people get a profile, people
// already known on another channel get the 'marketing' channel merged (and an
// empty name filled), and every contact row is FK-stamped. Uses a throwaway
// workspace (cascade-deleted) so it never touches real data or the live bot.
//
//	DATABASE_URL=... go test -run TestImportContactsSpineLive ./internal/bot/ -v
func TestImportContactsSpineLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live import→spine integration test")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-import-spine') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) // cascades to contacts + profiles

	// A pre-existing WhatsApp-only profile with no name — the import must MERGE
	// into it (add 'marketing', fill the name), not create a duplicate.
	pre, err := s.ResolveProfile(wsID, "919876511111", "", "", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}

	res, err := s.ImportMarketingContacts(wsID, VerticalNone, []marketing.Contact{
		{Phone: "919876511111", Name: "Asha Devi", OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceImport},
		{Phone: "919876522222", Name: "Ravi Kumar", OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceImport},
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Added != 2 {
		t.Errorf("added = %d, want 2", res.Added)
	}

	// Exactly two profiles — the existing one was reused, one new one created.
	var n int
	s.pool.QueryRow(ctx, `select count(*) from customer_profiles where workspace_id=$1`, wsID).Scan(&n)
	if n != 2 {
		t.Fatalf("profiles = %d, want 2 (import must not duplicate the WhatsApp profile)", n)
	}

	// The pre-existing profile got the marketing channel + the imported name.
	merged, err := s.GetProfileByPhone(wsID, "919876511111")
	if err != nil {
		t.Fatal(err)
	}
	if merged.ID != pre.ID {
		t.Errorf("identity split: %s vs %s", merged.ID, pre.ID)
	}
	if merged.Name != "Asha Devi" {
		t.Errorf("empty name not filled from import: %q", merged.Name)
	}
	hasMk := false
	for _, ch := range merged.Channels {
		if ch == "marketing" {
			hasMk = true
		}
	}
	if !hasMk {
		t.Errorf("channels = %v, want marketing merged in", merged.Channels)
	}

	// Every contact row is FK-stamped in the same import.
	var unlinked int
	s.pool.QueryRow(ctx,
		`select count(*) from marketing_contacts where workspace_id=$1 and customer_profile_id is null`, wsID).Scan(&unlinked)
	if unlinked != 0 {
		t.Errorf("unlinked contacts after import = %d, want 0", unlinked)
	}

	// And the Customers panel read path sees both people.
	list, err := s.ListCustomersByWorkspace(wsID, VerticalNone)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Errorf("ListCustomersByWorkspace = %d rows, want 2", len(list))
	}

	// Re-import is idempotent: no new profiles, counts flip to updated.
	res2, err := s.ImportMarketingContacts(wsID, VerticalNone, []marketing.Contact{
		{Phone: "919876522222", Name: "Ravi Kumar", OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceImport},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Updated != 1 || res2.Added != 0 {
		t.Errorf("re-import: added=%d updated=%d, want 0/1", res2.Added, res2.Updated)
	}
	s.pool.QueryRow(ctx, `select count(*) from customer_profiles where workspace_id=$1`, wsID).Scan(&n)
	if n != 2 {
		t.Errorf("profiles after re-import = %d, want 2", n)
	}
}
