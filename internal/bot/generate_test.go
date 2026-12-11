package bot

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// scriptedProvider returns a queued sequence of responses, one per call, so we
// can simulate a bad first attempt followed by a corrected one. tokens is optional
// and parallel to responses (0 when absent) — set it to assert token accounting
// across calls (e.g. a primary generation plus a recovery pass).
type scriptedProvider struct {
	responses []string
	tokens    []int
	calls     int
	users     []string // each GenerateJSON user message, in order
}

func (s *scriptedProvider) Generate(_ context.Context, _ string, _ []llm.Message, _ string) (string, int, error) {
	return s.next()
}

func (s *scriptedProvider) GenerateJSON(_ context.Context, _ string, _ []llm.Message, user string) (string, int, error) {
	s.users = append(s.users, user)
	return s.next()
}

func (s *scriptedProvider) next() (string, int, error) {
	i := s.calls
	s.calls++
	tok := 0
	if i < len(s.tokens) {
		tok = s.tokens[i]
	}
	return s.responses[i], tok, nil
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestGenerateValidatedFirstTry(t *testing.T) {
	p := &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"Hello!"}]}`}}
	msgs, _, err := generateValidated(context.Background(), p, quietLogger(), "sys", nil, "hi")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Body != "Hello!" {
		t.Errorf("unexpected: %+v", msgs)
	}
	if p.calls != 1 {
		t.Errorf("expected 1 call, got %d", p.calls)
	}
}

func TestGenerateValidatedSelfCorrects(t *testing.T) {
	// First attempt: invalid (4 buttons exceeds max 3). Second: corrected.
	p := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"buttons","body_text":"pick","buttons":[{"id":"a","title":"A"},{"id":"b","title":"B"},{"id":"c","title":"C"},{"id":"d","title":"D"}]}]}`,
		`{"messages":[{"type":"buttons","body_text":"pick","buttons":[{"id":"a","title":"A"},{"id":"b","title":"B"},{"id":"c","title":"C"}]}]}`,
	}}
	msgs, _, err := generateValidated(context.Background(), p, quietLogger(), "sys", nil, "show options")
	if err != nil {
		t.Fatalf("expected self-correction to succeed, got %v", err)
	}
	if p.calls != 2 {
		t.Errorf("expected 2 calls (1 retry), got %d", p.calls)
	}
	if len(msgs) != 1 || len(msgs[0].Buttons) != 3 {
		t.Errorf("unexpected corrected result: %+v", msgs)
	}
}

func TestGenerateValidatedGivesUp(t *testing.T) {
	// Always invalid JSON -> exhausts attempts -> returns error (caller falls back).
	p := &scriptedProvider{responses: []string{"not json", "still not json"}}
	_, _, err := generateValidated(context.Background(), p, quietLogger(), "sys", nil, "hi")
	if err == nil {
		t.Fatal("expected error after exhausting attempts")
	}
	if p.calls != maxCorrectionAttempts {
		t.Errorf("expected %d calls, got %d", maxCorrectionAttempts, p.calls)
	}
}
