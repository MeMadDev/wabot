package httpapi

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// draftServer builds a Server on a temp FileStore seeded with one live bot ("b1")
// whose published prompt is "LIVE prompt" + one valid template. Registry is loaded
// so publish/saveBot can call Reload().
func draftServer(t *testing.T) (*Server, *bot.FileStore) {
	t.Helper()
	fs := bot.NewFileStore(t.TempDir())
	if _, err := fs.Save(bot.BotConfig{
		ID:           "b1",
		Name:         "Live Bot",
		SystemPrompt: "LIVE prompt",
		Templates:    []bot.Template{{Name: "greet", Response: "live hello"}},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	reg, err := bot.LoadRegistry(fs)
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}
	return &Server{store: fs, registry: reg, log: slog.New(slog.NewTextHandler(io.Discard, nil))}, fs
}

// Publish must validate the draft's templates against the WhatsApp limits and
// reject a malformed draft with 400 — WITHOUT touching the live bot.
func TestPublishBotDraft_RejectsBadTemplateLiveUntouched(t *testing.T) {
	s, fs := draftServer(t)

	// Autosave an invalid draft (a text template with an empty response never
	// passes bot.ValidateTemplates).
	if err := fs.SaveBotDraft("b1", "", "DRAFT prompt", []bot.Template{{Name: "bad", Response: ""}}); err != nil {
		t.Fatalf("SaveBotDraft: %v", err)
	}

	w := httptest.NewRecorder()
	s.publishBotDraft(w, reqWithParams("POST", map[string]string{"id": "b1"}, "", ""))
	if w.Code != 400 {
		t.Fatalf("publish bad draft status = %d, want 400", w.Code)
	}
	// Live bot must be exactly as seeded — the malformed draft never went live.
	live, _ := fs.Get("b1")
	if live.SystemPrompt != "LIVE prompt" {
		t.Errorf("live prompt = %q, want unchanged after rejected publish", live.SystemPrompt)
	}
	// The draft is still present (rejected, not discarded).
	wd, _ := fs.GetBotWithDraft("b1", "")
	if !wd.HasDraft {
		t.Error("draft cleared by a rejected publish; want it preserved")
	}
}

// A valid draft publishes: draft→live, 200, draft cleared.
func TestPublishBotDraft_PromotesValidDraft(t *testing.T) {
	s, fs := draftServer(t)
	if err := fs.SaveBotDraft("b1", "", "NEW prompt", []bot.Template{{Name: "greet", Response: "new hello"}}); err != nil {
		t.Fatalf("SaveBotDraft: %v", err)
	}
	w := httptest.NewRecorder()
	s.publishBotDraft(w, reqWithParams("POST", map[string]string{"id": "b1"}, "", ""))
	if w.Code != 200 {
		t.Fatalf("publish valid draft status = %d, want 200", w.Code)
	}
	live, _ := fs.Get("b1")
	if live.SystemPrompt != "NEW prompt" {
		t.Errorf("after publish live prompt = %q, want promoted", live.SystemPrompt)
	}
	wd, _ := fs.GetBotWithDraft("b1", "")
	if wd.HasDraft {
		t.Error("draft not cleared after successful publish")
	}
}

// Publishing with no draft is a 400 (nothing to promote), live untouched.
func TestPublishBotDraft_NoDraftIs400(t *testing.T) {
	s, fs := draftServer(t)
	w := httptest.NewRecorder()
	s.publishBotDraft(w, reqWithParams("POST", map[string]string{"id": "b1"}, "", ""))
	if w.Code != 400 {
		t.Fatalf("publish with no draft status = %d, want 400", w.Code)
	}
	live, _ := fs.Get("b1")
	if live.SystemPrompt != "LIVE prompt" {
		t.Errorf("no-draft publish changed live prompt to %q", live.SystemPrompt)
	}
}

// The operational saveBot UPDATE path must IGNORE incoming system_prompt/templates
// and preserve the stored PUBLISHED behaviour — only name/flags change. Defense in
// depth so an operational save can never alter the live bot's behaviour.
func TestSaveBot_UpdatePreservesLiveBehaviour(t *testing.T) {
	s, fs := draftServer(t)

	body := `{"name":"Renamed Bot","system_prompt":"HIJACKED prompt","templates":[{"name":"x","response":"hijacked"}]}`
	w := httptest.NewRecorder()
	s.saveBot(w, reqWithParams("PUT", map[string]string{"id": "b1"}, "", body))
	if w.Code != 200 {
		t.Fatalf("saveBot update status = %d, want 200", w.Code)
	}

	live, _ := fs.Get("b1")
	if live.Name != "Renamed Bot" {
		t.Errorf("name = %q, want the operational field to update", live.Name)
	}
	if live.SystemPrompt != "LIVE prompt" {
		t.Errorf("system_prompt = %q, want preserved (behaviour is draft-only)", live.SystemPrompt)
	}
	if len(live.Templates) != 1 || live.Templates[0].Response != "live hello" {
		t.Errorf("templates = %+v, want preserved", live.Templates)
	}
}

// Autosave refuses a SmartSeller-reserved button id (pet: …) — such a button
// would be swallowed by the pet consent gate — and stores nothing; an ordinary
// draft still autosaves.
func TestSaveBotDraft_RejectsReservedButtonID(t *testing.T) {
	s, fs := draftServer(t)
	body := `{"system_prompt":"DRAFT","templates":[{"name":"ask","type":"buttons","body":"Remind?",
		"buttons":[{"id":" PET:remind:yes","title":"Yes"}]}]}`
	w := httptest.NewRecorder()
	s.saveBotDraft(w, reqWithParams("PUT", map[string]string{"id": "b1"}, "", body))
	if w.Code != 400 {
		t.Fatalf("reserved id draft status = %d, want 400", w.Code)
	}
	if wd, _ := fs.GetBotWithDraft("b1", ""); wd.HasDraft {
		t.Fatal("a rejected draft must not be stored")
	}

	ok := `{"system_prompt":"DRAFT","templates":[{"name":"ask","type":"buttons","body":"Book?",
		"buttons":[{"id":"book","title":"Book"}]}]}`
	w = httptest.NewRecorder()
	s.saveBotDraft(w, reqWithParams("PUT", map[string]string{"id": "b1"}, "", ok))
	if w.Code != 200 {
		t.Fatalf("ordinary draft status = %d, want 200: %s", w.Code, w.Body)
	}
}
