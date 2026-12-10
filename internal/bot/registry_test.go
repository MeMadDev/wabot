package bot

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// memStore is a minimal in-memory Store for registry tests.
type memStore struct{ cfgs []BotConfig }

func (m *memStore) List() ([]BotConfig, error)          { return m.cfgs, nil }
func (m *memStore) Get(id string) (BotConfig, error)    { return BotConfig{}, nil }
func (m *memStore) Save(c BotConfig) (BotConfig, error) { return c, nil }
func (m *memStore) Delete(id string) error              { return nil }

// Workspace-scoped variants — not needed in registry tests; delegate to unscoped.
func (m *memStore) ListByWorkspace(_, _ string) ([]BotConfig, error)         { return m.List() }
func (m *memStore) GetInWorkspace(id, _ string) (BotConfig, error)           { return m.Get(id) }
func (m *memStore) SaveInWorkspace(c BotConfig, _ string) (BotConfig, error) { return m.Save(c) }
func (m *memStore) DeleteInWorkspace(id, _ string) error                     { return m.Delete(id) }

// Draft/publish (#7) — not exercised by registry tests; trivial no-ops.
func (m *memStore) SaveBotDraft(_, _, _ string, _ []Template) error    { return nil }
func (m *memStore) PublishBotDraft(_, _, _ string, _ []Template) error { return nil }
func (m *memStore) DiscardBotDraft(_, _ string) error                  { return nil }
func (m *memStore) GetBotWithDraft(id, _ string) (BotConfig, error)    { return m.Get(id) }

// The core safety guarantee of the pivot: creating a bot WITHOUT a WhatsApp
// number must not break WhatsApp routing for the bots that have one (the live
// looks-salon bot). buildRegistry must skip empty-phone bots, not error.
func TestRegistry_NumberlessBotDoesNotBreakWhatsAppRouting(t *testing.T) {
	store := &memStore{cfgs: []BotConfig{
		{ID: "looks-salon", Name: "Looks Salon", PhoneNumberID: "909170012289535"},
		{ID: "draft-bot", Name: "Draft", PhoneNumberID: ""}, // not connected yet
	}}
	reg, err := LoadRegistry(store)
	if err != nil {
		t.Fatalf("LoadRegistry errored on a number-less bot: %v", err)
	}

	// WhatsApp routing still works for the connected bot.
	if b := reg.Lookup("909170012289535"); b == nil || b.ID != "looks-salon" {
		t.Errorf("Lookup(connected number) = %v, want looks-salon", b)
	}
	// The number-less bot is NOT reachable over WhatsApp...
	if b := reg.Lookup(""); b != nil {
		t.Errorf("Lookup(\"\") = %v, want nil (no empty-number routing)", b)
	}
	// ...but IS addressable by ID (for the in-app test chat).
	if b := reg.ByID("draft-bot"); b == nil || b.Name != "Draft" {
		t.Errorf("ByID(draft-bot) = %v, want the Draft bot", b)
	}
	if b := reg.ByID("looks-salon"); b == nil {
		t.Errorf("ByID(looks-salon) should also resolve")
	}
	if got := len(reg.Bots()); got != 2 {
		t.Errorf("Bots() = %d, want 2", got)
	}
}

// A bot with an invalid template config must be SKIPPED and logged — never fatal.
// One bad row can't abort LoadRegistry and take the whole multi-tenant fleet
// offline; every valid bot still loads (and still routes over WhatsApp).
func TestBuildRegistry_SkipsInvalidTemplateBotNotFatal(t *testing.T) {
	store := &memStore{cfgs: []BotConfig{
		{ID: "good", Name: "Good", PhoneNumberID: "111",
			Templates: []Template{{Name: "greet", Response: "hi"}}},
		{ID: "bad", Name: "Bad", PhoneNumberID: "222",
			Templates: []Template{{Name: "broken", Response: ""}}}, // empty text → invalid
	}}
	reg, err := LoadRegistry(store)
	if err != nil {
		t.Fatalf("LoadRegistry must not fail on one bad bot, got: %v", err)
	}
	if reg.ByID("good") == nil {
		t.Error("valid bot 'good' should still load")
	}
	if reg.Lookup("111") == nil {
		t.Error("valid bot's WhatsApp routing should still work")
	}
	if reg.ByID("bad") != nil {
		t.Error("bot 'bad' with an invalid template must be skipped, not loaded")
	}
	if reg.Lookup("222") != nil {
		t.Error("skipped bot must not participate in WhatsApp routing")
	}
}

// An owner template may not carry a platform-reserved button id (the pet:
// consent namespace): save/publish validation refuses it, expansion drops it on
// every reply, but a live bot that already has one keeps loading.
func TestReservedButtonIDTemplate(t *testing.T) {
	forged := Template{Name: "fake-consent", Type: "buttons", Body: "Remind you?",
		Buttons: []ButtonSpec{{ID: "pet:remind:yes", Title: "Yes"}}}
	if err := ValidateTemplates([]Template{forged}); !errors.Is(err, outbound.ErrReservedID) {
		t.Fatalf("ValidateTemplates = %v, want ErrReservedID", err)
	}
	reg, err := LoadRegistry(&memStore{cfgs: []BotConfig{{ID: "live", Name: "Live", PhoneNumberID: "333",
		Templates: []Template{{Name: "greet", Response: "hi"}, forged}}}})
	if err != nil || reg.Lookup("333") == nil {
		t.Fatalf("a live bot with a reserved-id template must still load: %v", err)
	}
	// A reserved id can't hide a genuinely invalid template on the same bot.
	reg, err = LoadRegistry(&memStore{cfgs: []BotConfig{{ID: "mixed", Name: "Mixed", PhoneNumberID: "444",
		Templates: []Template{forged, {Name: "broken", Response: ""}}}}})
	if err != nil || reg.ByID("mixed") != nil {
		t.Fatalf("a bot with an invalid template behind a reserved-id one must be skipped (err %v)", err)
	}
	reg, _ = LoadRegistry(&memStore{cfgs: []BotConfig{{ID: "live", Name: "Live", PhoneNumberID: "333",
		Templates: []Template{{Name: "greet", Response: "hi"}, forged}}}})
	out := reg.Lookup("333").expandTemplates([]outbound.Message{{Type: outbound.TypeTemplate, TemplateName: "fake-consent"}}, slog.Default())
	if len(out) != 0 {
		t.Fatalf("reserved-id template expanded to %+v", out)
	}
}

// Two CONNECTED bots may not share a number (one number = one bot), but any
// number of number-less bots can coexist.
func TestRegistry_DuplicateConnectedNumberRejected(t *testing.T) {
	dup := &memStore{cfgs: []BotConfig{
		{ID: "a", Name: "A", PhoneNumberID: "123"},
		{ID: "b", Name: "B", PhoneNumberID: "123"},
	}}
	if _, err := LoadRegistry(dup); err == nil {
		t.Error("expected error for two bots sharing a phone_number_id")
	}

	many := &memStore{cfgs: []BotConfig{
		{ID: "a", Name: "A", PhoneNumberID: ""},
		{ID: "b", Name: "B", PhoneNumberID: ""},
		{ID: "c", Name: "C", PhoneNumberID: ""},
	}}
	reg, err := LoadRegistry(many)
	if err != nil {
		t.Fatalf("number-less bots should coexist, got: %v", err)
	}
	if got := len(reg.Bots()); got != 3 {
		t.Errorf("Bots() = %d, want 3", got)
	}
}
