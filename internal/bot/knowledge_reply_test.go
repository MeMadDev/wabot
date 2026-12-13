package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/knowledge"
	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// fakeKnowledge is an in-memory knowledge.Store recording unanswered questions.
type fakeKnowledge struct {
	facts    []knowledge.Fact
	recorded []struct{ ws, bot, peer, channel, question string }
}

func (f *fakeKnowledge) ListFacts(string, string) ([]knowledge.Fact, error) { return f.facts, nil }
func (f *fakeKnowledge) SaveFact(_, _ string, x knowledge.Fact) (knowledge.Fact, error) {
	return x, nil
}
func (f *fakeKnowledge) DeleteFact(string, string, int64) error { return nil }
func (f *fakeKnowledge) RecordUnanswered(ws, bot, peer, channel, q string) error {
	f.recorded = append(f.recorded, struct{ ws, bot, peer, channel, question string }{ws, bot, peer, channel, q})
	return nil
}
func (f *fakeKnowledge) ListUnanswered(string, string, string, int) ([]knowledge.Question, error) {
	return nil, nil
}
func (f *fakeKnowledge) GetUnanswered(string, string, int64) (knowledge.Question, error) {
	return knowledge.Question{}, knowledge.ErrNotFound
}
func (f *fakeKnowledge) OpenUnansweredCount(string, string) (int, error) { return 0, nil }
func (f *fakeKnowledge) AnswerQuestion(_, _ string, _ int64, x knowledge.Fact) (knowledge.Fact, error) {
	return x, nil
}
func (f *fakeKnowledge) SetQuestionStatus(string, string, int64, string) error { return nil }

// promptCapture returns one fixed response and records the system prompt it saw.
type promptCapture struct {
	response string
	systems  []string
}

func (p *promptCapture) Generate(_ context.Context, sys string, _ []llm.Message, _ string) (string, int, error) {
	p.systems = append(p.systems, sys)
	return p.response, 10, nil
}
func (p *promptCapture) GenerateJSON(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	return p.Generate(ctx, sys, h, u)
}

func hotelBot() *Bot {
	return &Bot{ID: "hotel-bot", Name: "Lake View Hotel", WorkspaceID: "ws-1", SystemPrompt: "You are the hotel's assistant."}
}

// The model emits the new structured signal (honest reply + unanswered notify):
// the question is recorded for the owner, the chat is flagged as an enquiry, and
// only the honest reply reaches the customer.
func TestHandleInbound_UnansweredQuestionRecordedFlaggedAndHonest(t *testing.T) {
	convos := newFakeConvos()
	kn := &fakeKnowledge{}
	llmFake := &promptCapture{response: `{"messages":[
		{"type":"text","body":"Let me check that with the team and get back to you shortly 🙏"},
		{"type":"notify","kind":"unanswered","question":"Is smoking allowed in rooms?","note":"Guest asks about smoking in rooms"}]}`}
	p := &Processor{convos: convos, llm: llmFake, log: quietLogger()}
	p.SetKnowledgeStore(kn)

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) { sent = append(sent, m); return "w1", nil }
	p.HandleInbound(context.Background(), hotelBot(), Inbound{SenderID: "919800000001", Body: "kya rooms me smoking allowed hai?", MessageID: "m1"}, ChannelWhatsApp, send)

	if len(kn.recorded) != 1 {
		t.Fatalf("recorded = %+v, want 1 unanswered question", kn.recorded)
	}
	r := kn.recorded[0]
	if r.ws != "ws-1" || r.bot != "hotel-bot" || r.peer != "919800000001" || r.channel != ChannelWhatsApp || r.question != "Is smoking allowed in rooms?" {
		t.Errorf("recorded = %+v", r)
	}
	if len(convos.flags) != 1 || convos.flags[0].kind != "enquiry" || !strings.Contains(convos.flags[0].note, "Is smoking allowed in rooms?") {
		t.Fatalf("flags = %+v, want one enquiry naming the question", convos.flags)
	}
	if len(sent) != 1 || sent[0].Type != outbound.TypeText || !strings.Contains(sent[0].Body, "check that with the team") {
		t.Fatalf("sent = %+v, want only the honest reply", sent)
	}
}

// A notify-only batch (the model didn't guess but forgot to say anything) gets a
// deterministic honest reply — no extra LLM call, never the error fallback.
func TestReply_UnansweredOnlyGetsHonestBackstop(t *testing.T) {
	q := &scriptedProvider{responses: []string{`{"messages":[{"type":"notify","kind":"unanswered","question":"Do you have parking?"}]}`}}
	p := &Processor{llm: q, log: quietLogger()}
	msgs, source, _ := replyForTest(p, context.Background(), hotelBot(), "parking?", false, nil)
	if !hasText(msgs, honestCheckReply) || isFallback(msgs) {
		t.Fatalf("msgs = %+v, want the honest reply", msgs)
	}
	if source != "unanswered" || q.calls != 1 {
		t.Errorf("source=%q calls=%d, want unanswered/1", source, q.calls)
	}
	// The question survives as the note (note was empty) so Validate passed.
	if !hasUnanswered(msgs) {
		t.Error("the unanswered signal must be kept for flagging")
	}
}

// The holding reply follows the customer's language.
func TestHonestCheckReplyLanguage(t *testing.T) {
	cases := map[string]string{
		"Do you have parking?":      honestCheckReply,
		"क्या पार्किंग है?":         honestCheckReplyHindi,
		"parking milegi kya?":       honestCheckReplyHinglish,
		"Mujhe AC room chahiye":     honestCheckReplyHinglish,
		"Check-in kab hai?":         honestCheckReplyHinglish,
		"Is the kitchen open late?": honestCheckReply,
		"":                          honestCheckReply,
	}
	for in, want := range cases {
		if got := honestCheckReplyFor(in); got != want {
			t.Errorf("honestCheckReplyFor(%q) = %q, want %q", in, got, want)
		}
	}
	q := &scriptedProvider{responses: []string{`{"messages":[{"type":"notify","kind":"unanswered","question":"parking"}]}`}}
	p := &Processor{llm: q, log: quietLogger()}
	if msgs, _, _ := replyForTest(p, context.Background(), hotelBot(), "parking milegi kya?", false, nil); !hasText(msgs, honestCheckReplyHinglish) {
		t.Fatalf("msgs = %+v, want the Hinglish holding reply", msgs)
	}
}

// The public web widget captures unanswered questions on the "web" channel too.
func TestPublicReply_RecordsUnanswered(t *testing.T) {
	convos := newFakeConvos()
	kn := &fakeKnowledge{}
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"Let me check."},{"type":"notify","kind":"unanswered","question":"Are pets allowed?"}]}`}
	p := &Processor{convos: convos, llm: llmFake, log: quietLogger()}
	p.SetKnowledgeStore(kn)
	visible, _ := p.PublicReply(context.Background(), hotelBot(), "sess-1", "can I bring my dog")
	if len(visible) != 1 || len(kn.recorded) != 1 || kn.recorded[0].channel != "web" || kn.recorded[0].peer != "web:sess-1" {
		t.Fatalf("visible=%+v recorded=%+v", visible, kn.recorded)
	}
}

// Owner facts reach the reply prompt as authoritative BUSINESS FACTS, alongside
// the honesty rule and the unanswered contract.
func TestReply_FactsInjectedIntoPrompt(t *testing.T) {
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"Check-in is at 12 PM."}]}`}
	p := &Processor{llm: llmFake, log: quietLogger()}
	p.SetKnowledgeStore(&fakeKnowledge{facts: []knowledge.Fact{{Question: "Check-in time", Answer: "12:00 PM"}}})
	replyForTest(p, context.Background(), hotelBot(), "check in kab hai?", false, nil)
	if len(llmFake.systems) != 1 {
		t.Fatalf("calls = %d", len(llmFake.systems))
	}
	sys := llmFake.systems[0]
	for _, want := range []string{"You are the hotel's assistant.", "BUSINESS FACTS", "- Check-in time: 12:00 PM", "HONESTY RULE", `"kind":"unanswered"`} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
	if strings.Index(sys, "BUSINESS FACTS") < strings.Index(sys, "You are the hotel's assistant.") {
		t.Error("facts must follow the owner's instructions")
	}
}

// Without a knowledge store (file mode) nothing breaks: the honesty rule is still
// in the prompt and an unanswered signal still flags the chat.
func TestHandleInbound_UnansweredWithoutStoreStillFlags(t *testing.T) {
	convos := newFakeConvos()
	llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"Let me check."},{"type":"notify","kind":"unanswered","note":"Is there a TV?"}]}`}
	p := &Processor{convos: convos, llm: llmFake, log: quietLogger()}
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }
	p.HandleInbound(context.Background(), hotelBot(), Inbound{SenderID: "u", Body: "TV hai?", MessageID: "m"}, ChannelWhatsApp, send)
	if len(convos.flags) != 1 || !strings.Contains(convos.flags[0].note, "Is there a TV?") {
		t.Fatalf("flags = %+v", convos.flags)
	}
	if !strings.Contains(llmFake.systems[0], "HONESTY RULE") {
		t.Error("honesty rule must always be in the prompt")
	}
}

func TestUnitRenderedInCatalogueText(t *testing.T) {
	prods := []Product{
		{Name: "Deluxe Room", Price: "₹3,499", Unit: "per night", Active: true, ImageURL: "https://cdn.example/room.jpg"},
		{Name: "Tea", Price: "₹20", Active: true},
	}
	instr := productInstructions(prods)
	if !strings.Contains(instr, "- Deluxe Room (₹3,499 per night)") || !strings.Contains(instr, "- Tea (₹20)") {
		t.Errorf("productInstructions = %s", instr)
	}
	card := buildProductCard(prods[0], langdetect.English)
	if card.Type != outbound.TypeImage || !strings.Contains(card.ImageCaption, "Deluxe Room — ₹3,499 per night") || card.ImageLink == "" {
		t.Errorf("card = %+v (photo + unit price expected)", card)
	}
	page, ok := buildCataloguePage(prods, "", 0, langdetect.English)
	if !ok || page.Sections[0].Rows[0].Description != "₹3,499 per night" {
		t.Errorf("catalogue row = %+v", page)
	}
	gallery := buildProductCard(Product{Name: "Suite", Images: []string{"http://insecure/x.jpg", "https://cdn.example/suite.jpg"}}, langdetect.English)
	if gallery.Type != outbound.TypeImage || gallery.ImageLink != "https://cdn.example/suite.jpg" {
		t.Errorf("gallery-only product card = %+v, want the first https gallery photo", gallery)
	}
	if (Product{Unit: "per kg"}).PriceWithUnit() != "" {
		t.Error("a unit without a price renders nothing")
	}
}
