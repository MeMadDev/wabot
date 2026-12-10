package bot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeVerticals struct {
	byWS  map[string]string
	err   error
	calls int
}

func (f *fakeVerticals) GetWorkspace(id string) (Workspace, error) {
	f.calls++
	if f.err != nil {
		return Workspace{}, f.err
	}
	return Workspace{ID: id, Vertical: f.byWS[id]}, nil
}

func petBot() *Bot {
	return &Bot{ID: "pet-bot", Name: "Happy Paws", WorkspaceID: "ws-pet", SystemPrompt: "You are the pet shop's assistant."}
}

func capturedPrompt(t *testing.T, src VerticalSource, b *Bot) string {
	t.Helper()
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	if src != nil {
		p.SetVerticalSource(src)
	}
	if _, _, _ = replyForTest(p, context.Background(), b, "hello there", false, nil); len(llmFake.systems) != 1 {
		t.Fatalf("calls = %d", len(llmFake.systems))
	}
	return llmFake.systems[0]
}

// The guidance for every bot outside a vertical is exactly what it was before
// vertical rules existed: not one byte (or token) added.
func TestReplyGuidance_NoVerticalIsByteIdentical(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	head := "\n\nREPLY RULES (always follow):\n"
	tail := "\n" + todayLine(now)
	if got, want := replyGuidance(now, false, VerticalNone), head+ownerControlRules+replyRules+tail; got != want {
		t.Error("generic guidance changed")
	}
	if got, want := replyGuidance(now, true, VerticalNone), head+replyRules+tail; got != want {
		t.Error("self-serve guidance changed")
	}
	if replyGuidance(now, false, "clinic") != replyGuidance(now, false, VerticalNone) {
		t.Error("a vertical without a rule pack must add nothing")
	}
	if got, want := replyGuidance(now, false, VerticalPetShop), head+ownerControlRules+replyRules+petShopRules+tail; got != want {
		t.Error("pet shop guidance must be the generic guidance plus petShopRules")
	}
}

// End to end through the processor: a workspace with no vertical gets the same
// prompt whether or not a vertical source is attached.
func TestReplyPrompt_NonPetWorkspaceUnchanged(t *testing.T) {
	src := &fakeVerticals{byWS: map[string]string{"ws-pet": VerticalPetShop}}
	without := capturedPrompt(t, nil, hotelBot())
	with := capturedPrompt(t, src, hotelBot())
	if with != without {
		t.Error("non-pet workspace prompt changed when a vertical source is attached")
	}
	if strings.Contains(with, "PET HEALTH") {
		t.Error("non-pet workspace must not get the pet rule")
	}
}

func TestReplyPrompt_PetShopCarriesNoMedicalAdviceRule(t *testing.T) {
	src := &fakeVerticals{byWS: map[string]string{"ws-pet": VerticalPetShop}}
	sys := capturedPrompt(t, src, petBot())
	for _, want := range []string{
		"PET HEALTH", "NEVER diagnose", "medicine, dose or treatment", "whether a symptom is serious",
		"should see a vet", `"please contact a vet now"`, `"unanswered" notify`,
		"only from the instructions, BUSINESS FACTS and catalogue",
		"OWNER STAYS IN CONTROL", "SHOW the prices first",
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("pet shop reply prompt missing %q", want)
		}
	}
	at := strings.Index(sys, "PET HEALTH")
	if at < strings.Index(sys, "REPLY RULES") || at > strings.Index(sys, "TODAY: ") || at > strings.Index(sys, "OUTPUT FORMAT (STRICT)") {
		t.Error("pet rule must sit inside the reply rules, before TODAY and the output format")
	}
	if sys != strings.Replace(capturedPrompt(t, nil, petBot()), replyRules, replyRules+petShopRules, 1) {
		t.Error("pet shop prompt must differ from the generic one only by petShopRules")
	}
}

// The plain-text recovery pass is a customer reply too.
func TestRecoveryPrompt_PetShopCarriesRule(t *testing.T) {
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	p.SetVerticalSource(&fakeVerticals{byWS: map[string]string{"ws-pet": VerticalPetShop}})
	p.recoverPlainText(context.Background(), petBot(), nil, nil, "my dog is sick")
	if len(llmFake.systems) != 1 || !strings.Contains(llmFake.systems[0], "PET HEALTH") {
		t.Error("recovery prompt must carry the pet rule")
	}
}

// Meera (self_serve) never gets a vertical block, and is never looked up.
func TestReplyPrompt_SelfServeSkipsVerticalRules(t *testing.T) {
	src := &fakeVerticals{byWS: map[string]string{"ws-pet": VerticalPetShop}}
	b := petBot()
	b.SelfServe = true
	sys := capturedPrompt(t, src, b)
	if strings.Contains(sys, "PET HEALTH") || strings.Contains(sys, "OWNER STAYS IN CONTROL") {
		t.Error("self-serve bot must not get the pet or owner-control rules")
	}
	if src.calls != 0 {
		t.Errorf("self-serve bot looked up its workspace %d times, want 0", src.calls)
	}
	now := time.Now()
	if replyGuidance(now, true, VerticalPetShop) != replyGuidance(now, true, VerticalNone) {
		t.Error("self-serve guidance must ignore the vertical")
	}
}

func TestVerticalFor_CachedPerWorkspaceAndKeepsLastKnownOnError(t *testing.T) {
	src := &fakeVerticals{byWS: map[string]string{"ws-pet": VerticalPetShop}}
	p := &Processor{log: quietLogger()}
	if p.verticalFor(petBot()) != VerticalNone {
		t.Error("no source must mean no vertical")
	}
	p.SetVerticalSource(src)
	for i := 0; i < 3; i++ {
		if p.verticalFor(petBot()) != VerticalPetShop {
			t.Fatal("pet workspace not resolved")
		}
		if p.verticalFor(hotelBot()) != VerticalNone {
			t.Fatal("hotel workspace must have no vertical")
		}
	}
	if src.calls != 2 {
		t.Errorf("lookups = %d, want 2 (one per workspace, then cached)", src.calls)
	}
	if p.verticalFor(&Bot{ID: "file-bot"}) != VerticalNone || src.calls != 2 {
		t.Error("a bot without a workspace must not be looked up")
	}

	expire := func() {
		p.verticals.mu.Lock()
		e := p.verticals.byWS["ws-pet"]
		e.until = time.Now().Add(-time.Second)
		p.verticals.byWS["ws-pet"] = e
		p.verticals.mu.Unlock()
	}

	// Expire the entry, then fail the read: the safety rule must survive a blip.
	expire()
	src.err = errors.New("db down")
	if p.verticalFor(petBot()) != VerticalPetShop {
		t.Error("a failed lookup must keep the last known vertical")
	}
	// During the outage the failure is reused briefly: no re-read per message.
	before := src.calls
	for i := 0; i < 5; i++ {
		if p.verticalFor(petBot()) != VerticalPetShop {
			t.Fatal("the last known vertical must hold during the outage")
		}
	}
	if src.calls != before {
		t.Errorf("lookups during the outage = %d, want 0 (failure cached for %s)", src.calls-before, verticalRetryAfter)
	}
	p.verticals.mu.Lock()
	if left := time.Until(p.verticals.byWS["ws-pet"].until); left > verticalRetryAfter {
		t.Errorf("a failed lookup is reused for %s, want at most %s", left, verticalRetryAfter)
	}
	p.verticals.mu.Unlock()

	// A workspace never read before that fails: generic, also cached briefly.
	src.err = errors.New("db down")
	newBot := &Bot{ID: "new-bot", WorkspaceID: "ws-new"}
	before = src.calls
	if p.verticalFor(newBot) != VerticalNone || p.verticalFor(newBot) != VerticalNone || src.calls != before+1 {
		t.Errorf("first-lookup failure: lookups = %d, want 1", src.calls-before)
	}

	// The database recovers: the next read after the retry window is fresh.
	expire()
	src.err = nil
	src.byWS["ws-pet"] = VerticalNone
	if p.verticalFor(petBot()) != VerticalNone {
		t.Error("an expired entry must be re-read (pet mode switched off)")
	}
}

// The block is paid for on every pet-shop reply: keep it short.
func TestPetShopRules_StayShort(t *testing.T) {
	if n := len(strings.Fields(petShopRules)); n > 90 {
		t.Errorf("petShopRules is %d words, keep it within 90", n)
	}
	if !strings.HasPrefix(petShopRules, "\n") || strings.HasSuffix(petShopRules, "\n") {
		t.Error("petShopRules must start with a newline and end without one")
	}
}

// Generated bots for a pet shop are told the no-medical-advice rule up front,
// like the clinic entry.
func TestConfigMetaPrompt_PetShopPlaybook(t *testing.T) {
	at := strings.Index(configMetaPrompt, "- Pet shop / pet store / pet grooming:")
	if at < 0 {
		t.Fatal("playbook has no pet shop entry")
	}
	entry := configMetaPrompt[at:]
	entry = entry[:strings.Index(entry, "\n- ")]
	for _, want := range []string{"ORDER flow", "BOOKING flow", "NEVER give medical advice", "see a vet", "GROUND RULES"} {
		if !strings.Contains(entry, want) {
			t.Errorf("pet shop playbook entry missing %q", want)
		}
	}
	if !strings.Contains(configMetaPrompt, "- Clinic / dentist / doctor:") {
		t.Error("clinic entry must remain")
	}
}
