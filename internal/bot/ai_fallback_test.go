package bot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// downProvider fails every call the way the classified Gemini adapter does when
// prepaid credits run out.
type downProvider struct{}

func (downProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, &llm.ProviderError{Kind: llm.KindBilling, Status: 402, Provider: "gemini", Message: "credits depleted"}
}
func (d downProvider) GenerateJSON(ctx context.Context, s string, h []llm.Message, u string) (string, int, error) {
	return d.Generate(ctx, s, h, u)
}

// The customer still gets the friendly holding reply (never the error), and the
// conversation is flagged needs-reply so staff see someone is waiting.
func TestHandleInbound_AIDown_SendsHoldingReplyAndFlags(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = downProvider{}
	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) { sent = append(sent, m); return "x", nil }

	p.HandleInbound(context.Background(), testBot(), Inbound{SenderID: "cust-1", Body: "do you deliver to Noida?", MessageID: "m1"}, ChannelWhatsApp, send)

	if len(sent) != 1 || sent[0].Body != fallbackReply {
		t.Fatalf("sent = %+v, want the holding reply only", sent)
	}
	if len(convos.flags) != 1 {
		t.Fatalf("flags = %+v, want exactly 1", convos.flags)
	}
	f := convos.flags[0]
	if f.kind != "enquiry" || f.waID != "cust-1" ||
		!strings.HasPrefix(f.note, "AI was unavailable — customer is waiting.") ||
		!strings.Contains(f.note, "do you deliver to Noida?") {
		t.Fatalf("flag = %+v", f)
	}
}

// A fallback after failed validation (provider up) also promises a teammate, so
// it flags too — with a different reason.
func TestHandleInbound_InvalidReplyFallback_Flags(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = &scriptedProvider{responses: []string{"not json", "still not json", "nope"}}
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }

	p.HandleInbound(context.Background(), testBot(), Inbound{SenderID: "c", Body: "price?", MessageID: "m2"}, ChannelWhatsApp, send)

	if len(convos.flags) != 1 || !strings.HasPrefix(convos.flags[0].note, "The bot couldn't answer") {
		t.Fatalf("flags = %+v", convos.flags)
	}
}

// A real AI reply does not flag.
func TestHandleInbound_RealReply_NoFlag(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"Yes we do!"}]}`}}
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }

	p.HandleInbound(context.Background(), testBot(), Inbound{SenderID: "c", Body: "do you deliver?", MessageID: "m3"}, ChannelWhatsApp, send)

	if len(convos.flags) != 0 {
		t.Fatalf("flags = %+v, want none", convos.flags)
	}
}

func TestPublicReply_AIDown_Flags(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = downProvider{}

	msgs, _ := p.PublicReply(context.Background(), testBot(), "sess-1", "is it in stock?")

	if len(msgs) != 1 || msgs[0].Body != fallbackReply {
		t.Fatalf("msgs = %+v", msgs)
	}
	if len(convos.flags) != 1 || convos.flags[0].waID != "web:sess-1" ||
		!strings.HasPrefix(convos.flags[0].note, "AI was unavailable") {
		t.Fatalf("flags = %+v", convos.flags)
	}
}

// Test chat gets the error (so the owner is told the truth), not the holding reply.
func TestTestReplyFor_AIDown_ReturnsUnavailable(t *testing.T) {
	p := quietProcessor(newFakeConvos())
	p.llm = downProvider{}

	msgs, err := p.TestReplyFor(context.Background(), BotConfig{Name: "t", SystemPrompt: "x"}, nil, "hi there", false)
	if !errors.Is(err, llm.ErrProviderUnavailable) || msgs != nil {
		t.Fatalf("msgs=%+v err=%v, want ErrProviderUnavailable", msgs, err)
	}

	// A non-provider failure keeps the old behaviour (holding reply, no error).
	p.llm = &scriptedProvider{responses: []string{"x", "y", "z"}}
	msgs, err = p.TestReplyFor(context.Background(), BotConfig{Name: "t", SystemPrompt: "x"}, nil, "hi there", false)
	if err != nil || len(msgs) != 1 || msgs[0].Body != fallbackReply {
		t.Fatalf("msgs=%+v err=%v", msgs, err)
	}
}
