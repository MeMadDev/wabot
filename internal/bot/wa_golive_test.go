package bot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// fakeOptOut is an in-memory marketing.OptOutStore for exercising the STOP /
// START → per-mode opt-out path without a database.
type fakeOptOut struct {
	status    map[string]string // legacy all-mode flag: "wsID|phone" -> opt_in_status
	modes     map[string]bool   // per-mode STOP: "wsID|vertical|phone"
	optOuts   []optOutRow       // every RecordModeOptOut that inserted
	statusErr error
	writeErr  error
}

type optOutRow struct{ ws, phone, vertical string }

func newFakeOptOut() *fakeOptOut {
	return &fakeOptOut{status: map[string]string{}, modes: map[string]bool{}}
}

func (f *fakeOptOut) key(ws, phone string) string { return ws + "|" + phone }

func (f *fakeOptOut) modeKey(ws, vertical, phone string) string {
	return ws + "|" + vertical + "|" + phone
}

func (f *fakeOptOut) OptedOutOfMode(_ context.Context, ws, vertical, phone string) (bool, error) {
	if f.statusErr != nil {
		return false, f.statusErr
	}
	return f.status[f.key(ws, phone)] == "opted_out" || f.modes[f.modeKey(ws, vertical, phone)], nil
}

func (f *fakeOptOut) RecordModeOptOut(_ context.Context, ws, vertical, phone, _ string) (bool, error) {
	if f.writeErr != nil {
		return false, f.writeErr
	}
	k := f.modeKey(ws, vertical, phone)
	if f.modes[k] {
		return false, nil
	}
	f.modes[k] = true
	f.optOuts = append(f.optOuts, optOutRow{ws, phone, vertical})
	return true, nil
}

func (f *fakeOptOut) ClearModeOptOut(_ context.Context, ws, vertical, phone, _ string) (bool, error) {
	if f.writeErr != nil {
		return false, f.writeErr
	}
	k := f.modeKey(ws, vertical, phone)
	had := f.modes[k]
	delete(f.modes, k)
	return had, nil
}

// panicProvider fails the test if the LLM is invoked — it proves the STOP and
// media gates short-circuit before the reply engine ever runs.
type panicProvider struct{ t *testing.T }

func (p panicProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	p.t.Helper()
	p.t.Fatal("LLM Generate called — a gate should have short-circuited")
	return "", 0, nil
}

func (p panicProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	p.t.Helper()
	p.t.Fatal("LLM GenerateJSON called — a gate should have short-circuited")
	return "", 0, nil
}

// ── Item 1: STOP → auto-opt-out ──────────────────────────────────────────────

// A WhatsApp "STOP" records an opt-out, confirms it once, and never reaches the
// AI (panicProvider would fail the test if it did).
func TestHandleInbound_StopKeyword_OptsOutAndConfirms(t *testing.T) {
	convos := newFakeConvos()
	optOut := newFakeOptOut()
	p := quietProcessor(convos)
	p.optOut = optOut
	p.llm = panicProvider{t}
	b := testBot()
	b.WorkspaceID = "ws-1"

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", SenderName: "Asha", Body: "STOP", MessageID: "in-1",
	}, ChannelWhatsApp, send)

	if len(optOut.optOuts) != 1 {
		t.Fatalf("want 1 opt-out recorded, got %d", len(optOut.optOuts))
	}
	if got := optOut.optOuts[0].phone; got != "919876543210" {
		t.Errorf("opt-out phone = %q, want normalized 919876543210", got)
	}
	if len(sent) != 1 || sent[0].Type != outbound.TypeText || !strings.Contains(sent[0].Body, "unsubscribed") {
		t.Fatalf("want exactly one confirm text, got %+v", sent)
	}
	if len(convos.outbound) != 1 {
		t.Errorf("want the confirm persisted once, got %d outbound", len(convos.outbound))
	}
	if convos.usage != 0 {
		t.Errorf("usage = %d, want 0 (no LLM on STOP)", convos.usage)
	}
}

// A second STOP from an already opted_out contact is idempotent: no re-write, no
// re-confirmation.
func TestHandleInbound_StopKeyword_SecondIsNoOp(t *testing.T) {
	convos := newFakeConvos()
	optOut := newFakeOptOut()
	optOut.status["ws-1|919876543210"] = "opted_out"
	p := quietProcessor(convos)
	p.optOut = optOut
	p.llm = panicProvider{t}
	b := testBot()
	b.WorkspaceID = "ws-1"

	sends := 0
	send := func(_ context.Context, _ outbound.Message) (string, error) { sends++; return "x", nil }

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", Body: "stop", MessageID: "in-2",
	}, ChannelWhatsApp, send)

	if len(optOut.optOuts) != 0 {
		t.Errorf("already opted-out contact must not be re-written, got %d writes", len(optOut.optOuts))
	}
	if sends != 0 {
		t.Errorf("already opted-out contact must not be re-confirmed, got %d sends", sends)
	}
}

// handleStopKeyword must fall through (return false, no opt-out) whenever a
// precondition is unmet or a lookup fails — so a normal reply is never swallowed.
func TestHandleStopKeyword_GuardsFallThrough(t *testing.T) {
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }
	stop := Inbound{SenderID: "919876543210", Body: "stop", MessageID: "m"}

	cases := []struct {
		name    string
		bot     *Bot
		in      Inbound
		channel string
		store   *fakeOptOut // nil => file mode (no store)
	}{
		{"non-whatsapp channel", &Bot{Name: "t", WorkspaceID: "ws-1"}, stop, "web", newFakeOptOut()},
		{"workspaceless bot", &Bot{Name: "t"}, stop, ChannelWhatsApp, newFakeOptOut()},
		{"nil store (file mode)", &Bot{Name: "t", WorkspaceID: "ws-1"}, stop, ChannelWhatsApp, nil},
		{"non-stop text", &Bot{Name: "t", WorkspaceID: "ws-1"},
			Inbound{SenderID: "919876543210", Body: "what is the price?"}, ChannelWhatsApp, newFakeOptOut()},
		{"unparseable sender", &Bot{Name: "t", WorkspaceID: "ws-1"},
			Inbound{SenderID: "web:sess", Body: "stop"}, ChannelWhatsApp, newFakeOptOut()},
		// An interactive tap whose row TITLE is a stop keyword ("Cancel" is a common
		// button label) must NOT opt out or be consumed — it's a flow choice, not a STOP.
		{"interactive stop-title tap", &Bot{Name: "t", WorkspaceID: "ws-1"},
			Inbound{SenderID: "919876543210", Body: "Cancel", Interactive: true}, ChannelWhatsApp, newFakeOptOut()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := quietProcessor(newFakeConvos())
			if c.store != nil {
				p.optOut = c.store
			}
			if p.handleStopKeyword(context.Background(), c.bot, c.in, c.channel, send) {
				t.Fatal("handled=true, want false (must fall through to the reply engine)")
			}
			if c.store != nil && len(c.store.optOuts) != 0 {
				t.Errorf("recorded an opt-out when it should have fallen through")
			}
		})
	}

	// A status-lookup error is non-fatal: fall through rather than swallow a reply.
	t.Run("lookup error falls through", func(t *testing.T) {
		store := newFakeOptOut()
		store.statusErr = errors.New("db down")
		p := quietProcessor(newFakeConvos())
		p.optOut = store
		b := &Bot{Name: "t", WorkspaceID: "ws-1"}
		if p.handleStopKeyword(context.Background(), b, stop, ChannelWhatsApp, send) {
			t.Error("handled=true on lookup error, want false")
		}
	})
}

// ── Item 3: inbound media ack ────────────────────────────────────────────────

// An inbound media message is acknowledged once, flagged for staff, and never
// sent to the LLM.
func TestHandleInbound_Media_AcksAndFlags(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = panicProvider{t}
	b := testBot()

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", Body: "[voice note]", MessageID: "in-1", MediaKind: "voice note",
	}, ChannelWhatsApp, send)

	if len(sent) != 1 || sent[0].Type != outbound.TypeText || !strings.Contains(sent[0].Body, "voice note") {
		t.Fatalf("want exactly one text ack naming the media, got %+v", sent)
	}
	if len(convos.flags) != 1 || convos.flags[0].kind != "enquiry" {
		t.Fatalf("want one enquiry flag, got %+v", convos.flags)
	}
	if !strings.Contains(convos.flags[0].note, "voice note") {
		t.Errorf("flag note should mention the media, got %q", convos.flags[0].note)
	}
	if convos.usage != 0 {
		t.Errorf("usage = %d, want 0 (no LLM for media)", convos.usage)
	}
}

// ── Item 4: web/ig peers are not replyable ───────────────────────────────────

// ManualReply short-circuits with the typed error BEFORE any send for a web or
// Instagram peer. p.sender is nil here — reaching SendAs would panic, proving no
// Meta call is made.
func TestManualReply_NonWhatsAppPeer_TypedErrorNoSend(t *testing.T) {
	for _, peer := range []string{"web:sess-1", "ig:17890000001"} {
		convos := newFakeConvos()
		p := quietProcessor(convos) // sender is nil
		err := p.ManualReply(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}, peer, "hi")
		if !errors.Is(err, ErrChannelNotReplyable) {
			t.Errorf("peer %q: got %v, want ErrChannelNotReplyable", peer, err)
		}
		if len(convos.outbound) != 0 {
			t.Errorf("peer %q: outbound recorded on a non-replyable channel", peer)
		}
	}
}

// ManualReplyMedia mirrors ManualReply's channel guard: a web/ig peer short-circuits
// with the typed error BEFORE any send (p.sender is nil — reaching SendAs would panic)
// and records nothing.
func TestManualReplyMedia_NonWhatsAppPeer_TypedErrorNoSend(t *testing.T) {
	for _, peer := range []string{"web:sess-1", "ig:17890000001"} {
		convos := newFakeConvos()
		p := quietProcessor(convos) // sender is nil
		err := p.ManualReplyMedia(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}, peer,
			MediaKindDocument, "https://x.com/a.pdf", "a.pdf", 1024, "application/pdf", "")
		if !errors.Is(err, ErrChannelNotReplyable) {
			t.Errorf("peer %q: got %v, want ErrChannelNotReplyable", peer, err)
		}
		if len(convos.outbound) != 0 {
			t.Errorf("peer %q: media recorded on a non-replyable channel", peer)
		}
	}
}

// An unknown media kind is rejected before any send (nil sender proves it).
func TestManualReplyMedia_UnknownKind_Errors(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos) // sender is nil
	err := p.ManualReplyMedia(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}, "919000000000",
		"sticker", "https://x.com/a.bin", "a.bin", 10, "application/octet-stream", "")
	if err == nil {
		t.Fatal("want an error for an unsupported media kind")
	}
	if len(convos.outbound) != 0 {
		t.Errorf("nothing should be recorded for an unsupported kind")
	}
}

// A bot with no WhatsApp number (empty phone_number_id) short-circuits with the typed
// error BEFORE any send — p.sender is nil, so reaching SendAs would panic.
func TestManualReply_NotConnected_TypedErrorNoSend(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	if err := p.ManualReply(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1"}, "919800000001", "hi"); !errors.Is(err, ErrWhatsAppNotConnected) {
		t.Errorf("text: got %v, want ErrWhatsAppNotConnected", err)
	}
	if err := p.ManualReplyMedia(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: " "}, "919800000001",
		MediaKindImage, "https://x.com/a.jpg", "a.jpg", 10, "image/jpeg", ""); !errors.Is(err, ErrWhatsAppNotConnected) {
		t.Errorf("media: got %v, want ErrWhatsAppNotConnected", err)
	}
	if len(convos.outbound) != 0 {
		t.Error("outbound recorded for an unconnected bot")
	}
}
