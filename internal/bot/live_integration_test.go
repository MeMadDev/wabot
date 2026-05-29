package bot

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/llm"
)

// TestLiveGeminiGenerateValidated exercises the real Gemini API through the full
// two-layer loop (generate JSON -> parse -> validate). It is skipped unless
// GEMINI_API_KEY is set, so normal `go test` stays offline and fast.
//
//	GEMINI_API_KEY=... go test -run TestLiveGemini ./internal/bot/ -v
func TestLiveGeminiGenerateValidated(t *testing.T) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("set GEMINI_API_KEY to run the live Gemini integration test")
	}

	p := llm.NewGemini(key, os.Getenv("GEMINI_MODEL"))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const prompt = "You are BarberShow AI, a friendly WhatsApp assistant for a barber shop. Keep replies short."

	msgs, _, err := generateValidated(ctx, p, quietLogger(), prompt, nil, "hi, what services do you offer?")
	if err != nil {
		t.Fatalf("live generate failed: %v", err)
	}
	if len(msgs) == 0 {
		t.Fatal("expected at least one message")
	}
	for i, m := range msgs {
		if err := m.Validate(); err != nil {
			t.Errorf("message[%d] invalid: %v", i, err)
		}
		t.Logf("message[%d] type=%s body=%q bodytext=%q", i, m.Type, m.Body, m.BodyText)
	}
}
