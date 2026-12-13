package bot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/langdetect"
)

func petBot() *Bot {
	return &Bot{ID: "pet-bot", Name: "Happy Paws", WorkspaceID: "ws-pet", SystemPrompt: "You are the pet shop's assistant.", Vertical: VerticalPetShop}
}

func capturedPrompt(t *testing.T, b *Bot) string {
	t.Helper()
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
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
	if got, want := replyGuidance(now, false, VerticalNone, langdetect.English), head+ownerControlRules+replyRules+tail; got != want {
		t.Error("generic guidance changed")
	}
	if got, want := replyGuidance(now, true, VerticalNone, langdetect.English), head+replyRules+tail; got != want {
		t.Error("self-serve guidance changed")
	}
	if replyGuidance(now, false, "clinic", langdetect.English) != replyGuidance(now, false, VerticalNone, langdetect.English) {
		t.Error("a vertical without a rule pack must add nothing")
	}
	if got, want := replyGuidance(now, false, VerticalPetShop, langdetect.English), head+ownerControlRules+replyRules+petShopRules+tail; got != want {
		t.Error("pet shop guidance must be the generic guidance plus petShopRules")
	}
}

// Mode separation: the rules follow the BOT's mode, never the workspace's. A
// Products-mode hotel bot gets the generic prompt (no pet block) even in a
// workspace switched to Pets, which is why the bot carries its own vertical.
func TestReplyPrompt_ProductsModeBotUnchanged(t *testing.T) {
	hotel := hotelBot()
	sys := capturedPrompt(t, hotel)
	if strings.Contains(sys, "PET HEALTH") {
		t.Error("a Products-mode bot must not get the pet rule")
	}
	pet := petBot()
	pet.Vertical = VerticalNone
	if capturedPrompt(t, pet) != strings.Replace(capturedPrompt(t, petBot()), petShopRules, "", 1) {
		t.Error("the same bot in Products mode must get exactly the generic prompt")
	}
}

func TestReplyPrompt_PetShopCarriesNoMedicalAdviceRule(t *testing.T) {
	sys := capturedPrompt(t, petBot())
	for _, want := range []string{
		"PET HEALTH", "NEVER diagnose", "medicine, dose or treatment", "whether a symptom is serious",
		"should see a vet", `"please contact a vet now"`, `A health question alone is NOT "unanswered"`,
		"notify only if they ALSO asked a shop question",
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
	generic := petBot()
	generic.Vertical = VerticalNone
	if sys != strings.Replace(capturedPrompt(t, generic), replyRules, replyRules+petShopRules, 1) {
		t.Error("pet shop prompt must differ from the generic one only by petShopRules")
	}
}

// The plain-text recovery pass is a customer reply too.
func TestRecoveryPrompt_PetShopCarriesRule(t *testing.T) {
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	p.recoverPlainText(context.Background(), petBot(), "", langdetect.English, nil, "my dog is sick")
	if len(llmFake.systems) != 1 || !strings.Contains(llmFake.systems[0], "PET HEALTH") {
		t.Error("recovery prompt must carry the pet rule")
	}
}

// Meera (self_serve) never gets a vertical block.
func TestReplyPrompt_SelfServeSkipsVerticalRules(t *testing.T) {
	b := petBot()
	b.SelfServe = true
	sys := capturedPrompt(t, b)
	if strings.Contains(sys, "PET HEALTH") || strings.Contains(sys, "OWNER STAYS IN CONTROL") {
		t.Error("self-serve bot must not get the pet or owner-control rules")
	}
	now := time.Now()
	if replyGuidance(now, true, VerticalPetShop, langdetect.English) != replyGuidance(now, true, VerticalNone, langdetect.English) {
		t.Error("self-serve guidance must ignore the vertical")
	}
}

func TestVerticalFor_FollowsTheBot(t *testing.T) {
	cases := []struct {
		b    *Bot
		want string
	}{
		{nil, VerticalNone},
		{hotelBot(), VerticalNone},
		{petBot(), VerticalPetShop},
		{&Bot{ID: "file-bot", Vertical: VerticalPetShop}, VerticalPetShop},
		{&Bot{ID: "meera", Vertical: VerticalPetShop, SelfServe: true}, VerticalNone},
	}
	for i, c := range cases {
		if got := verticalFor(c.b); got != c.want {
			t.Errorf("case %d: verticalFor = %q, want %q", i, got, c.want)
		}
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

// The guidance ends with the latest message's language for Hindi and Hinglish
// (deterministic, ~15 tokens); English and unknown add nothing.
func TestReplyGuidance_LatestMessageLanguage(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	base := replyGuidance(now, false, VerticalPetShop, langdetect.English)
	if replyGuidance(now, false, VerticalPetShop, langdetect.Unknown) != base {
		t.Error("unknown language must add nothing")
	}
	cases := map[langdetect.Lang]string{
		langdetect.Hinglish: "\nLATEST MESSAGE LANGUAGE: Hinglish (Hindi in English letters) — reply in Hinglish.",
		langdetect.Hindi:    "\nLATEST MESSAGE LANGUAGE: Hindi (Devanagari) — reply in Hindi in Devanagari." + ownTextLine,
	}
	for lang, line := range cases {
		if got := replyGuidance(now, false, VerticalPetShop, lang); got != base+line {
			t.Errorf("lang %d: guidance must be the English guidance plus %q, got tail %q", lang, line, got[len(got)-80:])
		}
	}
	// End to end: a Roman-script Hinglish message puts the line last in the reply prompt's rules.
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	replyForTest(p, context.Background(), petBot(), "Shop kitne baje khulta hai sunday ko?", false, nil)
	if len(llmFake.systems) != 1 || !strings.Contains(llmFake.systems[0], todayLine(time.Now())+cases[langdetect.Hinglish]) {
		t.Error("a Hinglish message must end the reply guidance with the Hinglish line")
	}
}

// L3: an item already discussed is resolved from context, with price × quantity.
func TestReplyRules_ResolveDiscussedItem(t *testing.T) {
	for _, want := range []string{"refers to an item already discussed", "answer directly", "total (price × quantity)"} {
		if !strings.Contains(replyRules, want) {
			t.Errorf("replyRules missing %q", want)
		}
	}
}
