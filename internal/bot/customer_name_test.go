package bot

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// fakeProfileResolver is a minimal ProfileResolver recording each call, for
// exercising resolveCustomerName without a database.
type fakeProfileResolver struct {
	calls []resolveCall
	err   error
}

type resolveCall struct{ wsID, phone, email, name, channel string }

func (f *fakeProfileResolver) ResolveProfile(wsID, phone, email, name, channel string) (Profile, error) {
	if f.err != nil {
		return Profile{}, f.err
	}
	f.calls = append(f.calls, resolveCall{wsID, phone, email, name, channel})
	return Profile{WorkspaceID: wsID, Phone: phone, Name: name}, nil
}

// A WhatsApp inbound with a push name folds it into the spine profile via
// ResolveProfile, scoped to the bot's workspace and channel.
func TestHandleInbound_ResolvesCustomerName(t *testing.T) {
	convos := newFakeConvos()
	profiles := &fakeProfileResolver{}
	p := quietProcessor(convos)
	p.profiles = profiles
	b := testBot() // "hello" matches a template — no LLM call
	b.WorkspaceID = "ws-1"

	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }
	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", SenderName: "Asha", Body: "hello", MessageID: "in-1",
	}, ChannelWhatsApp, send)

	if len(profiles.calls) != 1 {
		t.Fatalf("want 1 ResolveProfile call, got %d", len(profiles.calls))
	}
	got := profiles.calls[0]
	want := resolveCall{wsID: "ws-1", phone: "919876543210", email: "", name: "Asha", channel: ChannelWhatsApp}
	if got != want {
		t.Errorf("resolveCall = %+v, want %+v", got, want)
	}
}

// No push name, no workspace, no profile store (file mode), or a non-WhatsApp
// channel must all skip the resolve — never call, never error, never block the
// reply.
func TestHandleInbound_ResolveCustomerName_Skips(t *testing.T) {
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }
	in := Inbound{SenderID: "919876543210", SenderName: "Asha", Body: "hello", MessageID: "in-skip"}

	cases := []struct {
		name     string
		bot      *Bot
		in       Inbound
		channel  string
		profiles *fakeProfileResolver // nil => file mode (no store)
	}{
		{"no push name", testBotWithWorkspace("ws-1"), Inbound{SenderID: "919876543210", Body: "hello", MessageID: "in-skip-1"}, ChannelWhatsApp, &fakeProfileResolver{}},
		{"no workspace", testBot(), in, ChannelWhatsApp, &fakeProfileResolver{}},
		{"nil profile store", testBotWithWorkspace("ws-1"), in, ChannelWhatsApp, nil},
		{"instagram channel", testBotWithWorkspace("ws-1"), in, ChannelInstagram, &fakeProfileResolver{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			convos := newFakeConvos()
			p := quietProcessor(convos)
			if c.profiles != nil {
				p.profiles = c.profiles
			}
			c.in.MessageID += "-" + c.name
			p.HandleInbound(context.Background(), c.bot, c.in, c.channel, send)
			if c.profiles != nil && len(c.profiles.calls) != 0 {
				t.Errorf("want no ResolveProfile call, got %d", len(c.profiles.calls))
			}
		})
	}
}

// testBotWithWorkspace returns testBot() stamped with a workspace id (the
// resolveCustomerName precondition testBot() alone doesn't set).
func testBotWithWorkspace(wsID string) *Bot {
	b := testBot()
	b.WorkspaceID = wsID
	return b
}
