package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/bot"
)

const testWS = "5ca1ab1e-0000-0000-0000-000000000001"

type fakeStore struct {
	bots  []bot.BotConfig // all bots of testWS
	saved []bot.BotConfig
}

func (f *fakeStore) ListByWorkspace(ws, v string) ([]bot.BotConfig, error) {
	var out []bot.BotConfig
	for _, b := range f.bots {
		if ws == testWS && b.Vertical == v {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeStore) SaveInWorkspace(cfg bot.BotConfig, _ string) (bot.BotConfig, error) {
	f.saved = append(f.saved, cfg)
	return cfg, nil
}

type fakeFiles map[string]bot.BotConfig

func (f fakeFiles) Get(id string) (bot.BotConfig, error) {
	b, ok := f[id]
	if !ok {
		return bot.BotConfig{}, fmt.Errorf("no file bot %s", id)
	}
	return b, nil
}

func TestParseOptionsRequiresWorkspaceAndBots(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"-bots", "demo"},
		{"-workspace", "not-a-uuid", "-bots", "demo"},
		{"-workspace", testWS},
		{"-workspace", testWS, "-bots", " , "},
		{"-workspace", testWS, "-bots", "demo", "-vertical", "petshop"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("parseOptions(%q) accepted, want refused", args)
		}
	}
	o, err := parseOptions([]string{"-workspace", testWS, "-bots", "demo, barber", "-vertical", "pet_shop"})
	if err != nil || len(o.ids) != 2 || o.vertical != bot.VerticalPetShop {
		t.Fatalf("valid args: %+v %v", o, err)
	}
}

func TestSyncOneGuards(t *testing.T) {
	files := fakeFiles{
		"smartseller-assistant": {ID: "smartseller-assistant", Name: "Meera"},
		"demo":                  {ID: "demo", Name: "Demo", SystemPrompt: "new prompt", PhoneNumberID: "999", AccessToken: "tok", WhatsAppNumber: "91999", PublicEnabled: true},
		"selfserve":             {ID: "selfserve", Name: "SS", SelfServe: true},
		"bound":                 {ID: "bound", Name: "Bound"},
		"second":                {ID: "second", Name: "Second"},
	}
	o := options{workspace: testWS, vertical: ""}

	cases := []struct {
		name, id, wantErr string
		bots              []bot.BotConfig
	}{
		{"meera by id", "smartseller-assistant", "Meera", nil},
		{"self-serve file", "selfserve", "self-serve", nil},
		{"bound bot is live", "bound", "live", []bot.BotConfig{{ID: "bound", Name: "B", PhoneNumberID: "123"}}},
		{"mode not empty", "second", "seeds only an empty mode", []bot.BotConfig{{ID: "other", Name: "O"}}},
	}
	for _, c := range cases {
		st := &fakeStore{bots: c.bots}
		_, err := syncOne(st, files, o, c.id)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.wantErr)
		}
		if len(st.saved) != 0 {
			t.Errorf("%s: wrote %d bot(s), want none", c.name, len(st.saved))
		}
	}

	// New bot: stamped with the mode, never bound, never public, no token.
	st := &fakeStore{bots: []bot.BotConfig{{ID: "meera-like", Name: "M", SelfServe: true}}}
	if _, err := syncOne(st, files, options{workspace: testWS, vertical: bot.VerticalPetShop}, "demo"); err != nil {
		t.Fatal(err)
	}
	got := st.saved[0]
	if got.Vertical != bot.VerticalPetShop || got.PhoneNumberID != "" || got.AccessToken != "" || got.WhatsAppNumber != "" || got.PublicEnabled {
		t.Errorf("new bot saved as %+v, want pet_shop, unbound, no token, not public", got)
	}

	// Existing unbound bot: only prompt + templates change.
	st = &fakeStore{bots: []bot.BotConfig{{ID: "demo", Name: "Owner name", Disabled: true, PublicEnabled: true, WhatsAppNumber: "9180", SystemPrompt: "old"}}}
	if _, err := syncOne(st, files, o, "demo"); err != nil {
		t.Fatal(err)
	}
	got = st.saved[0]
	if got.Name != "Owner name" || !got.Disabled || !got.PublicEnabled || got.WhatsAppNumber != "9180" || got.SystemPrompt != "new prompt" || got.PhoneNumberID != "" {
		t.Errorf("update saved as %+v, want owner fields kept and only the prompt replaced", got)
	}

	// Dry run writes nothing.
	st = &fakeStore{}
	if msg, err := syncOne(st, files, options{workspace: testWS, dryRun: true}, "demo"); err != nil || !strings.HasPrefix(msg, "dry-run") || len(st.saved) != 0 {
		t.Errorf("dry run: msg %q err %v saved %d", msg, err, len(st.saved))
	}
}

// DB-gated: the real PostgresStore insert names workspace_id + vertical (the old
// pg.Save failed NOT NULL workspace_id since 0011), a re-sync updates in place, and
// a bot of another workspace is refused.
func TestSyncBotsPostgres(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	exec := func(q string, args ...any) error { _, err := conn.Exec(ctx, q, args...); return err }
	ws, other := "5ca1ab1e-0000-0000-0000-0000000000a1", "5ca1ab1e-0000-0000-0000-0000000000a2"
	cleanup := func() {
		_ = exec(`delete from workspaces where id in ($1,$2)`, ws, other)
	}
	cleanup()
	t.Cleanup(cleanup)
	if err := exec(`insert into workspaces (id, owner_id, name) values ($1, gen_random_uuid(), 'sync'), ($2, gen_random_uuid(), 'other')`, ws, other); err != nil {
		t.Fatal(err)
	}
	if err := exec(`insert into bots (id, name, workspace_id) values ('itest-sync-taken','t',$1)`, other); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	writeBot := func(id, prompt string) {
		d := filepath.Join(dir, id)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(d, "bot.yaml"), []byte("name: Sync Test\nphone_number_id: \"777000777\"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(d, "prompt.txt"), []byte(prompt), 0o644)
	}
	writeBot("itest-sync", "v1")
	writeBot("itest-sync-taken", "x")
	files := bot.NewFileStore(dir)
	o := options{workspace: ws, vertical: bot.VerticalPetShop, ids: []string{"itest-sync"}}

	var lines []string
	logf := func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	if n := run(pg, files, o, logf); n != 0 {
		t.Fatalf("first sync failed: %v", lines)
	}
	writeBot("itest-sync", "v2")
	if n := run(pg, files, o, logf); n != 0 {
		t.Fatalf("re-sync failed: %v", lines)
	}
	got, err := pg.GetInWorkspace("itest-sync", ws)
	if err != nil {
		t.Fatal(err)
	}
	if got.WorkspaceID != ws || got.Vertical != bot.VerticalPetShop || got.SystemPrompt != "v2" || got.PhoneNumberID != "" {
		t.Errorf("synced bot = ws %s mode %q prompt %q number %q, want %s pet_shop v2 unbound",
			got.WorkspaceID, got.Vertical, got.SystemPrompt, got.PhoneNumberID, ws)
	}
	o.ids = []string{"itest-sync-taken"}
	o.vertical = ""
	if n := run(pg, files, o, logf); n != 1 {
		t.Errorf("another workspace's bot id: failed=%d, want 1 (refused); log %v", n, lines)
	}
}
