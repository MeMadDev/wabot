package bot

import "testing"

// seedBot creates a live bot on a temp FileStore with a known published prompt +
// templates, returning the store and the bot id.
func seedBot(t *testing.T) (*FileStore, string) {
	t.Helper()
	s := NewFileStore(t.TempDir())
	cfg, err := s.Save(BotConfig{
		Name:         "Draft Test",
		SystemPrompt: "LIVE prompt",
		Templates:    []Template{{Name: "greet", Response: "live hello"}},
	})
	if err != nil {
		t.Fatalf("seed Save: %v", err)
	}
	return s, cfg.ID
}

// The core live-safety guarantee of #7: SaveBotDraft writes the DRAFT columns only
// — the live/published pair the running bot reads stays untouched — and
// GetBotWithDraft surfaces the pending draft.
func TestSaveBotDraft_WritesDraftNotLive(t *testing.T) {
	s, id := seedBot(t)

	draftTpls := []Template{{Name: "greet", Response: "DRAFT hello"}}
	if err := s.SaveBotDraft(id, "", "DRAFT prompt", draftTpls); err != nil {
		t.Fatalf("SaveBotDraft: %v", err)
	}

	// Live read (what the running bot uses) must be unchanged.
	live, err := s.Get(id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if live.SystemPrompt != "LIVE prompt" {
		t.Errorf("live prompt = %q, want unchanged %q", live.SystemPrompt, "LIVE prompt")
	}
	if len(live.Templates) != 1 || live.Templates[0].Response != "live hello" {
		t.Errorf("live templates mutated: %+v", live.Templates)
	}
	if live.HasDraft {
		t.Error("Get() must not surface draft state (live path)")
	}

	// Draft read carries the pending values.
	wd, err := s.GetBotWithDraft(id, "")
	if err != nil {
		t.Fatalf("GetBotWithDraft: %v", err)
	}
	if !wd.HasDraft {
		t.Error("has_draft = false, want true after SaveBotDraft")
	}
	if wd.DraftSystemPrompt != "DRAFT prompt" {
		t.Errorf("draft prompt = %q, want %q", wd.DraftSystemPrompt, "DRAFT prompt")
	}
	if wd.SystemPrompt != "LIVE prompt" {
		t.Errorf("GetBotWithDraft live prompt = %q, want %q", wd.SystemPrompt, "LIVE prompt")
	}
	if len(wd.DraftTemplates) != 1 || wd.DraftTemplates[0].Response != "DRAFT hello" {
		t.Errorf("draft templates = %+v, want the DRAFT set", wd.DraftTemplates)
	}
}

// PublishBotDraft writes the caller's VALIDATED value into the live pair and clears
// the draft. Crucially, it promotes the value the caller passed — NOT whatever the
// draft column holds at UPDATE time — so a racing draft-write can't poison live.
func TestPublishBotDraft_PromotesValidatedValueNotDraftColumn(t *testing.T) {
	s, id := seedBot(t)
	// A draft exists on disk, but publish is told to promote a DIFFERENT (validated)
	// value — simulating the handler having already read+validated a snapshot while a
	// concurrent PUT /draft overwrote draft.json with something else.
	if err := s.SaveBotDraft(id, "", "POISONED draft", []Template{{Name: "greet", Response: ""}}); err != nil {
		t.Fatalf("SaveBotDraft: %v", err)
	}
	validated := []Template{{Name: "greet", Response: "validated hello"}}
	if err := s.PublishBotDraft(id, "", "VALIDATED prompt", validated); err != nil {
		t.Fatalf("PublishBotDraft: %v", err)
	}

	live, err := s.Get(id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if live.SystemPrompt != "VALIDATED prompt" {
		t.Errorf("live prompt = %q, want the VALIDATED value (not the poisoned draft)", live.SystemPrompt)
	}
	if len(live.Templates) != 1 || live.Templates[0].Response != "validated hello" {
		t.Errorf("live templates = %+v, want the VALIDATED set", live.Templates)
	}
	// Draft is cleared.
	wd, _ := s.GetBotWithDraft(id, "")
	if wd.HasDraft {
		t.Error("has_draft = true after publish, want false (draft cleared)")
	}
}

// DiscardBotDraft clears the draft and leaves the live pair untouched; it is
// idempotent (a second discard with no draft is fine).
func TestDiscardBotDraft_ClearsDraftKeepsLive(t *testing.T) {
	s, id := seedBot(t)
	if err := s.SaveBotDraft(id, "", "DRAFT prompt", []Template{{Name: "greet", Response: "DRAFT hello"}}); err != nil {
		t.Fatalf("SaveBotDraft: %v", err)
	}
	if err := s.DiscardBotDraft(id, ""); err != nil {
		t.Fatalf("DiscardBotDraft: %v", err)
	}
	wd, _ := s.GetBotWithDraft(id, "")
	if wd.HasDraft {
		t.Error("has_draft = true after discard, want false")
	}
	if wd.SystemPrompt != "LIVE prompt" {
		t.Errorf("discard changed live prompt to %q", wd.SystemPrompt)
	}
	// Idempotent second discard.
	if err := s.DiscardBotDraft(id, ""); err != nil {
		t.Fatalf("second DiscardBotDraft: %v", err)
	}
}
