package bot

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// These recovery tests reuse scriptedProvider (generate_test.go): a queued
// sequence of responses (+ optional per-call tokens) that counts calls, so a test
// can assert recovery is bounded (at most one extra call) and that recovery tokens
// are summed into the total.

// replyForTest runs the channel-agnostic reply core (generateReply) and drops
// the generation error, which these tests don't inspect.
func replyForTest(p *Processor, ctx context.Context, b *Bot, body string, interactive bool, prior []llm.Message) ([]outbound.Message, string, int) {
	msgs, source, tokens, _ := p.generateReply(ctx, b, body, interactive, prior)
	return msgs, source, tokens
}

func hasText(msgs []outbound.Message, want string) bool {
	for _, m := range msgs {
		if m.Type == outbound.TypeText && m.Body == want {
			return true
		}
	}
	return false
}

// isFallback reports a fallback line in any language.
func isFallback(msgs []outbound.Message) bool {
	for _, line := range fallbackReplyCopy {
		if hasText(msgs, line) {
			return true
		}
	}
	return false
}

// The reported bug: the AI-generated prompt refers to a "greeting" template the
// owner has since deleted, so expandTemplates drops the only message and the
// customer gets the fallback error. Recovery must turn that into a real reply.
func TestReply_RecoversWhenTemplateRefDropped(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"template","name":"greeting"}]}`,        // refs a template the bot no longer has
		`{"messages":[{"type":"text","body":"Hi! How can I help?"}]}`, // recovery
	}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"} // no templates

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if isFallback(msgs) {
		t.Fatalf("customer must NOT get the fallback when recovery yields text: %+v", msgs)
	}
	if !hasText(msgs, "Hi! How can I help?") {
		t.Fatalf("expected the recovered text, got %+v", msgs)
	}
	if source != "recovery" {
		t.Errorf("source = %q, want recovery", source)
	}
	if q.calls != 2 {
		t.Errorf("expected 2 GenerateJSON calls (primary + one recovery), got %d", q.calls)
	}
}

// Recovery is bounded: if the recovery pass ALSO references a missing template it
// stays empty, and we fall back exactly once — never loop.
func TestReply_RecoveryStillEmptyFallsBackBounded(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"template","name":"greeting"}]}`,
		`{"messages":[{"type":"template","name":"greeting"}]}`, // recovery re-refs -> dropped
	}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if !isFallback(msgs) {
		t.Fatalf("expected the fallback when recovery is still empty, got %+v", msgs)
	}
	if source != "fallback" {
		t.Errorf("source = %q, want fallback", source)
	}
	if q.calls != 2 {
		t.Errorf("recovery must run at most once: expected 2 calls, got %d", q.calls)
	}
}

// A partial drop (a dead template ref alongside a real text) must keep the
// surviving text and NOT waste a recovery call.
func TestReply_PartialDropNoRecovery(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"template","name":"greeting"},{"type":"text","body":"hi there"}]}`,
	}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if !hasText(msgs, "hi there") {
		t.Fatalf("the surviving text must be kept, got %+v", msgs)
	}
	if isFallback(msgs) {
		t.Fatalf("must not fall back when a visible message survives: %+v", msgs)
	}
	if source != "llm" {
		t.Errorf("source = %q, want llm (no recovery)", source)
	}
	if q.calls != 1 {
		t.Errorf("no recovery expected: 1 call, got %d", q.calls)
	}
}

// The empty-visible check is shared across all four dropped siblings: an unknown
// product ref, a catalogue with no products, and a raw image each collapse to an
// empty batch and must trigger recovery.
func TestReply_AllDroppedSiblingsTriggerRecovery(t *testing.T) {
	cases := []struct{ name, primary string }{
		{"unknown product", `{"messages":[{"type":"product","name":"ghost-widget"}]}`},
		{"empty catalogue", `{"messages":[{"type":"catalogue"}]}`},
		{"raw image", `{"messages":[{"type":"image","image_link":"https://example.com/a.jpg","image_caption":"x"}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q := &scriptedProvider{responses: []string{
				c.primary,
				`{"messages":[{"type":"text","body":"Sure, happy to help!"}]}`,
			}}
			p := &Processor{llm: q, log: quietLogger()} // nil products -> empty catalogue
			b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

			msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
			if !hasText(msgs, "Sure, happy to help!") {
				t.Fatalf("%s: expected recovered text, got %+v", c.name, msgs)
			}
			if isFallback(msgs) {
				t.Fatalf("%s: unexpected fallback: %+v", c.name, msgs)
			}
			if source != "recovery" {
				t.Errorf("%s: source = %q, want recovery", c.name, source)
			}
			if q.calls != 2 {
				t.Errorf("%s: expected 2 calls, got %d", c.name, q.calls)
			}
		})
	}
}

// A healthy template ref resolves to its stored content — no recovery, one call.
func TestReply_HealthyTemplateNoRecovery(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"template","name":"greeting"}]}`,
	}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{
		Name:         "Sahil Garments",
		SystemPrompt: "be nice",
		Templates: []Template{
			{Name: "greeting", Description: "greet a new customer", Type: "text", Response: "Namaste! Welcome to Sahil Garments."},
		},
	}

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if !hasText(msgs, "Namaste! Welcome to Sahil Garments.") {
		t.Fatalf("healthy template must expand to its content, got %+v", msgs)
	}
	if source != "llm" {
		t.Errorf("source = %q, want llm (no recovery)", source)
	}
	if q.calls != 1 {
		t.Errorf("healthy path must not recover: 1 call, got %d", q.calls)
	}
}

// A healthy product ref resolves to a real card — no recovery, one call.
func TestReply_HealthyProductNoRecovery(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"product","name":"Cotton Saree"}]}`,
	}}
	cat := &fakeCatalogue{byWorkspace: map[string][]Product{
		"ws-1": {{Name: "Cotton Saree", Price: "₹1,799", Active: true}},
	}}
	p := &Processor{llm: q, log: quietLogger(), products: cat}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice", WorkspaceID: "ws-1"}

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if len(msgs) == 0 || isFallback(msgs) {
		t.Fatalf("healthy product must expand to a card, got %+v", msgs)
	}
	if source != "llm" {
		t.Errorf("source = %q, want llm (no recovery)", source)
	}
	if q.calls != 1 {
		t.Errorf("healthy path must not recover: 1 call, got %d", q.calls)
	}
}

// Usage accounting must include the recovery pass's tokens.
func TestReply_RecoveryTokensCounted(t *testing.T) {
	q := &scriptedProvider{
		responses: []string{
			`{"messages":[{"type":"template","name":"greeting"}]}`,
			`{"messages":[{"type":"text","body":"Hi there!"}]}`,
		},
		tokens: []int{7, 3},
	}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

	_, _, tokens := replyForTest(p, context.Background(), b, "hi", true, nil)
	if tokens != 10 {
		t.Errorf("tokens = %d, want 10 (7 primary + 3 recovery)", tokens)
	}
}

// Regression: a hard generation error (invalid JSON exhausting the correction
// loop) must short-circuit straight to the fallback with NO recovery pass.
func TestReply_GenerateErrorShortCircuitsNoRecovery(t *testing.T) {
	q := &scriptedProvider{responses: []string{"not json", "still not json"}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if !isFallback(msgs) {
		t.Fatalf("expected the fallback on a generation error, got %+v", msgs)
	}
	if source != "fallback" {
		t.Errorf("source = %q, want fallback", source)
	}
	// The two calls are generateValidated's own correction attempts, NOT recovery.
	if q.calls != maxCorrectionAttempts {
		t.Errorf("expected %d calls (no recovery), got %d", maxCorrectionAttempts, q.calls)
	}
}

// A notify is internal, so a notify-only batch leaves the customer with nothing
// visible — recovery must append real text WHILE preserving the staff flag.
func TestReply_NotifyOnlyRecoversAndKeepsFlag(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"notify","kind":"enquiry","note":"customer asking about bulk wedding card pricing"}]}`,
		`{"messages":[{"type":"text","body":"Sure — how many cards do you need?"}]}`,
	}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

	msgs, source, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if !hasText(msgs, "Sure — how many cards do you need?") {
		t.Fatalf("recovered text must reach the customer, got %+v", msgs)
	}
	var gotNotify bool
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify {
			gotNotify = true
		}
	}
	if !gotNotify {
		t.Errorf("the staff notify must be preserved alongside the recovered text: %+v", msgs)
	}
	if source != "recovery" {
		t.Errorf("source = %q, want recovery", source)
	}
	if q.calls != 2 {
		t.Errorf("expected 2 calls, got %d", q.calls)
	}
}

// The primary batch's notify is preserved, but if the recovery pass ALSO emits a
// notify the same customer turn must not double-flag staff — recovery notifies are
// stripped, so exactly one notify (the original) survives.
func TestReply_RecoveryDoesNotDoubleFlagStaff(t *testing.T) {
	q := &scriptedProvider{responses: []string{
		`{"messages":[{"type":"notify","kind":"enquiry","note":"customer asking about bulk wedding card pricing"}]}`,
		`{"messages":[{"type":"text","body":"Sure — how many cards do you need?"},{"type":"notify","kind":"enquiry","note":"duplicate flag from recovery"}]}`,
	}}
	p := &Processor{llm: q, log: quietLogger()}
	b := &Bot{Name: "Sahil Garments", SystemPrompt: "be nice"}

	msgs, _, _ := replyForTest(p, context.Background(), b, "hi", true, nil)
	if !hasText(msgs, "Sure — how many cards do you need?") {
		t.Fatalf("recovered text must reach the customer, got %+v", msgs)
	}
	notifies := 0
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify {
			notifies++
		}
	}
	if notifies != 1 {
		t.Errorf("expected exactly one notify (the original), got %d: %+v", notifies, msgs)
	}
}
