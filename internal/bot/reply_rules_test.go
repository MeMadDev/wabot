package bot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

// Live QA: a Hindi reply whose button title / list CTA was over the limit (in
// bytes, or a few characters) failed validation twice and the guest got the
// fallback. Now it is repaired and sent on the FIRST call.
func TestGenerateValidated_HindiLabelsNeverFallBack(t *testing.T) {
	p := &scriptedProvider{responses: []string{`{"messages":[
		{"type":"buttons","body_text":"आप कौन सा कमरा चाहेंगे?","buttons":[
			{"id":"deluxe","title":"डीलक्स रूम बुक करें"},
			{"id":"suite","title":"फैमिली सुइट अभी बुक करें प्लीज़"}]},
		{"type":"list","body_text":"हमारे कमरे","list_cta":"सभी कमरे और उनका किराया देखें","sections":[{"title":"कमरे","rows":[
			{"id":"r1","title":"डीलक्स","description":"₹3,499 प्रति रात"}]}]}]}`}}
	msgs, _, err := generateValidated(context.Background(), p, quietLogger(), "sys", nil, "कमरे का किराया क्या है?")
	if err != nil {
		t.Fatalf("Hindi reply must not fail validation: %v", err)
	}
	if p.calls != 1 {
		t.Errorf("calls = %d, want 1 (no correction round-trip for a cosmetic length issue)", p.calls)
	}
	if msgs[0].Buttons[0].Title != "डीलक्स रूम बुक करें" {
		t.Errorf("a title within 20 characters must be kept as-is, got %q", msgs[0].Buttons[0].Title)
	}
	if !strings.HasSuffix(msgs[0].Buttons[1].Title, "…") || !strings.HasSuffix(msgs[1].ListCTA, "…") {
		t.Errorf("over-long labels should be clipped with an ellipsis: %q / %q", msgs[0].Buttons[1].Title, msgs[1].ListCTA)
	}
}

// The reply rules + today's date reach every reply prompt, after the bot's own
// prompt and before the output contract.
func TestReplyPrompt_CarriesOwnerControlRules(t *testing.T) {
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	if _, _, _ = replyForTest(p, context.Background(), hotelBot(), "room rates?", false, nil); len(llmFake.systems) != 1 {
		t.Fatalf("calls = %d", len(llmFake.systems))
	}
	sys := llmFake.systems[0]
	for _, want := range []string{
		"NEVER promise or grant a refund", `"confirmed"`, `never merge "A or B" into "A and B"`,
		"SHOW the prices first", `"kal"/"tomorrow"`, "ALL the missing ones together in ONE",
		`notify kind "complaint"`, "TODAY: ",
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("reply prompt missing %q", want)
		}
	}
	if strings.Index(sys, "REPLY RULES") < strings.Index(sys, hotelBot().SystemPrompt) ||
		strings.Index(sys, "REPLY RULES") > strings.Index(sys, "OUTPUT FORMAT (STRICT)") {
		t.Error("reply rules must sit between the bot prompt and the output format")
	}
}

// A self-serve bot (Meera) keeps the quality rules but not the owner-control
// block, so it can send the signup link and say a product is available.
func TestReplyPrompt_SelfServeSkipsOwnerControl(t *testing.T) {
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	b := hotelBot()
	b.SelfServe = true
	if _, _, _ = replyForTest(p, context.Background(), b, "I want the yearly plan", false, nil); len(llmFake.systems) != 1 {
		t.Fatalf("calls = %d", len(llmFake.systems))
	}
	sys := llmFake.systems[0]
	if strings.Contains(sys, "OWNER STAYS IN CONTROL") || strings.Contains(sys, "NEVER promise or grant a refund") {
		t.Error("self-serve bot must not get the owner-control rules")
	}
	for _, want := range []string{"REPLY RULES", "SHOW the prices first", `notify kind "complaint"`, "TODAY: "} {
		if !strings.Contains(sys, want) {
			t.Errorf("self-serve reply prompt missing %q", want)
		}
	}
}

// Exceptions come only from the bot's instructions: owner facts never change
// rules, so the rules must not say "or BUSINESS FACTS" may allow a promise.
func TestOwnerControlRules_ExceptionsOnlyFromInstructions(t *testing.T) {
	if strings.Contains(ownerControlRules, "BUSINESS FACTS") {
		t.Error("owner-control exceptions must come only from the instructions, not BUSINESS FACTS")
	}
	for _, want := range []string{"handles by hand", "send the matching template"} {
		if !strings.Contains(ownerControlRules+replyRules, want) {
			t.Errorf("rules missing %q", want)
		}
	}
}

func TestTodayLine_IndiaTime(t *testing.T) {
	// 20:00 UTC on 22 Nov is already 23 Nov in India.
	got := todayLine(time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC))
	if got != "TODAY: Monday, 23 November 2026 (India time)." {
		t.Errorf("todayLine = %q", got)
	}
}

// A complaint notify is flagged as its own kind (not an enquiry lead), and only
// the apology reaches the customer.
func TestHandleInbound_ComplaintFlaggedAsComplaint(t *testing.T) {
	convos := newFakeConvos()
	llmFake := &promptCapture{response: `{"messages":[
		{"type":"text","body":"I'm so sorry the AC isn't working 🙏 I've informed our team — they'll sort it out right away."},
		{"type":"notify","kind":"complaint","intent":"none","note":"Guest says AC is not working and wants a refund"}]}`}
	p := &Processor{convos: convos, llm: llmFake, log: quietLogger()}
	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) { sent = append(sent, m); return "w1", nil }
	p.HandleInbound(context.Background(), hotelBot(), Inbound{SenderID: "919800000009", Body: "AC not working, I want a refund now", MessageID: "c1"}, ChannelWhatsApp, send)

	if len(convos.flags) != 1 || convos.flags[0].kind != outbound.NotifyComplaint {
		t.Fatalf("flags = %+v, want one complaint", convos.flags)
	}
	if !strings.Contains(convos.flags[0].note, "AC is not working") {
		t.Errorf("note = %q", convos.flags[0].note)
	}
	if len(sent) != 1 || sent[0].Type != outbound.TypeText {
		t.Fatalf("sent = %+v, want only the apology", sent)
	}
}

func TestEventKind_AllowList(t *testing.T) {
	for in, want := range map[string]string{
		"order": "order", "complaint": "complaint", "enquiry": "enquiry",
		"unanswered": "enquiry", "": "enquiry", "lead": "enquiry",
	} {
		if got := eventKind(in); got != want {
			t.Errorf("eventKind(%q) = %q, want %q", in, got, want)
		}
	}
}
