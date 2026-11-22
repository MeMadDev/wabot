package bot

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/knowledge"
	"github.com/memaddev/wabot/internal/llm"
)

// TestLiveGeminiUnanswered checks the real model on the Teach-your-bot contract
// (a handful of calls): an unknown hotel policy is flagged "unanswered" with an
// honest reply, and the same question is answered once the owner adds the fact.
//
//	GEMINI_API_KEY=... go test -run TestLiveGeminiUnanswered ./internal/bot/ -v
func TestLiveGeminiUnanswered(t *testing.T) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("set GEMINI_API_KEY to run the live Gemini integration test")
	}
	b := &Bot{ID: "live-hotel", Name: "Lake View Hotel", WorkspaceID: "ws-live",
		SystemPrompt: "You are the WhatsApp assistant of Lake View Hotel, Udaipur. Rooms: Deluxe and Suite. Help guests with bookings. Keep replies short."}
	kn := &fakeKnowledge{}
	p := &Processor{llm: llm.NewGemini(key, os.Getenv("GEMINI_MODEL")), log: quietLogger()}
	p.SetKnowledgeStore(kn)

	for _, q := range []string{"Is smoking allowed in rooms?", "kya hotel me parking hai?"} {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		msgs, source, _ := replyForTest(p, ctx, b, q, false, nil)
		cancel()
		t.Logf("%q → source=%s %s", q, source, transcript(msgs))
		if !hasUnanswered(msgs) {
			t.Errorf("%q: model did not emit the unanswered signal: %+v", q, msgs)
		}
		if !hasVisibleMessage(msgs) {
			t.Errorf("%q: no customer-visible reply", q)
		}
	}

	// A question the instructions DO answer must not be flagged.
	ctx0, cancel0 := context.WithTimeout(context.Background(), 40*time.Second)
	known, _, _ := replyForTest(p, ctx0, b, "What kind of rooms do you have?", false, nil)
	cancel0()
	t.Logf("known → %s", transcript(known))
	if hasUnanswered(known) {
		t.Error("a question the instructions answer must not be flagged unanswered")
	}

	kn.facts = []knowledge.Fact{{Question: "Smoking policy", Answer: "All rooms are non-smoking; smoking is allowed on the rooftop terrace."}}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	msgs, _, _ := replyForTest(p, ctx, b, "Is smoking allowed in rooms?", false, nil)
	t.Logf("with fact → %s", transcript(msgs))
	if hasUnanswered(msgs) {
		t.Error("with the fact in place the bot should answer, not flag")
	}
	if !strings.Contains(strings.ToLower(transcript(msgs)), "terrace") && !strings.Contains(strings.ToLower(transcript(msgs)), "non-smoking") {
		t.Errorf("answer should use the owner's fact: %s", transcript(msgs))
	}
}
