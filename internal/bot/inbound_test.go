package bot

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// recordedInbound / recordedOutbound capture what the generic core persisted so
// the test can assert the channel value, dedup, and notify/sendable split.
type recordedInbound struct {
	botID, waID, body, msgID, channel, campaignID string
}
type recordedOutbound struct {
	botID, waID, body, msgID, channel string
}
type recordedFlag struct {
	botID, waID, kind, note, intent, campaignID string
}
type recordedPause struct {
	botID, waID string
	paused      bool
}

// fakeConvos is a minimal ConvoLog for exercising HandleInbound without a DB. It
// dedupes by message id exactly like the Postgres store (empty id is always new).
type fakeConvos struct {
	inbound  []recordedInbound
	outbound []recordedOutbound
	flags    []recordedFlag
	usage    int
	seen     map[string]bool
	// Per-conversation pause state. paused/pausedAt/resumeMinutes are keyed by
	// botID|waID (resumeMinutes unset = 0, which pauseGate must treat as the
	// default window); pauseCalls records every SetPaused; pauseErr forces
	// IsPaused to error.
	paused        map[string]bool
	pausedAt      map[string]time.Time
	resumeMinutes map[string]int
	pauseCalls    []recordedPause
	pauseErr      error
}

func newFakeConvos() *fakeConvos {
	return &fakeConvos{
		seen:          map[string]bool{},
		paused:        map[string]bool{},
		pausedAt:      map[string]time.Time{},
		resumeMinutes: map[string]int{},
	}
}

func pauseKey(botID, waID string) string { return botID + "|" + waID }

func (f *fakeConvos) RecordInbound(botID, waID, body, msgID, channel, campaignID string) bool {
	if msgID != "" && f.seen[msgID] {
		return false
	}
	if msgID != "" {
		f.seen[msgID] = true
	}
	f.inbound = append(f.inbound, recordedInbound{botID, waID, body, msgID, channel, campaignID})
	return true
}
func (f *fakeConvos) RecordOutbound(botID, waID, body, msgID, channel string) {
	f.outbound = append(f.outbound, recordedOutbound{botID, waID, body, msgID, channel})
}
func (f *fakeConvos) RecordOutboundMedia(botID, waID, body, msgID, channel, _, _, _, _ string, _ int64) {
	f.outbound = append(f.outbound, recordedOutbound{botID, waID, body, msgID, channel})
}
func (f *fakeConvos) UpdateStatus(string, string, string) {}
func (f *fakeConvos) Flag(botID, waID, kind, note, intent, campaignID string) {
	f.flags = append(f.flags, recordedFlag{botID, waID, kind, note, intent, campaignID})
}
func (f *fakeConvos) SetHandled(string, string)     {}
func (f *fakeConvos) AddUsage(_ string, tokens int) { f.usage += tokens }
func (f *fakeConvos) IsPaused(botID, waID string) (PauseState, error) {
	if f.pauseErr != nil {
		return PauseState{}, f.pauseErr
	}
	k := pauseKey(botID, waID)
	return PauseState{Paused: f.paused[k], Since: f.pausedAt[k], ResumeMinutes: f.resumeMinutes[k]}, nil
}
func (f *fakeConvos) SetPaused(botID, waID string, paused bool) error {
	f.pauseCalls = append(f.pauseCalls, recordedPause{botID, waID, paused})
	k := pauseKey(botID, waID)
	f.paused[k] = paused
	if paused {
		f.pausedAt[k] = time.Now()
	} else {
		delete(f.pausedAt, k)
	}
	return nil
}
func (f *fakeConvos) History(string, string) []llm.Message {
	// One turn: the just-recorded user message (matches how the real store returns
	// history including the latest inbound).
	return []llm.Message{{Role: llm.RoleUser, Text: "hello"}}
}

func quietProcessor(convos ConvoLog) *Processor {
	return &Processor{convos: convos, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// TestHandleInbound_TemplateReply_PersistsAndSends is the characterization test
// for the channel-generic core: a known inbound that matches a template (so no
// LLM call) should produce one outbound, persist inbound + outbound on the GIVEN
// channel, and deliver via the injected sender. This is the seam the Instagram
// ticket builds on.
func TestHandleInbound_TemplateReply_PersistsAndSends(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	b := testBot() // has a "greeting" keyword template: "hello" -> "hi!"

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-msg-1", nil
	}

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID:  "user-1",
		Body:      "hello",
		MessageID: "in-msg-1",
	}, "instagram", send)

	// Inbound persisted on the given channel.
	if len(convos.inbound) != 1 {
		t.Fatalf("want 1 inbound recorded, got %d", len(convos.inbound))
	}
	if got := convos.inbound[0].channel; got != "instagram" {
		t.Errorf("inbound channel = %q, want %q", got, "instagram")
	}
	if got := convos.inbound[0].body; got != "hello" {
		t.Errorf("inbound body = %q, want %q", got, "hello")
	}

	// One template reply was sent and persisted on the same channel with the
	// sender-returned message id (for status matching).
	if len(sent) != 1 || sent[0].Type != outbound.TypeText || sent[0].Body != "hi!" {
		t.Fatalf("sent = %+v, want one text reply %q", sent, "hi!")
	}
	if len(convos.outbound) != 1 {
		t.Fatalf("want 1 outbound recorded, got %d", len(convos.outbound))
	}
	out := convos.outbound[0]
	if out.channel != "instagram" || out.msgID != "out-msg-1" || out.body != "hi!" {
		t.Errorf("outbound = %+v, want channel=instagram msgID=out-msg-1 body=hi!", out)
	}

	// Template match means zero LLM tokens recorded.
	if convos.usage != 0 {
		t.Errorf("usage = %d, want 0 for a template reply", convos.usage)
	}
}

// TestHandleInbound_DedupesRetries proves the generic core skips a redelivered
// message (same id) — the property that stops duplicate replies on provider
// retries, now channel-agnostic.
func TestHandleInbound_DedupesRetries(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	b := testBot()

	sends := 0
	send := func(_ context.Context, _ outbound.Message) (string, error) { sends++; return "x", nil }
	in := Inbound{SenderID: "user-1", Body: "hello", MessageID: "dup-1"}

	p.HandleInbound(context.Background(), b, in, ChannelWhatsApp, send)
	p.HandleInbound(context.Background(), b, in, ChannelWhatsApp, send) // retry

	if sends != 1 {
		t.Errorf("send called %d times, want 1 (retry must be deduped)", sends)
	}
	if len(convos.inbound) != 1 {
		t.Errorf("inbound recorded %d times, want 1", len(convos.inbound))
	}
}

// TestHandleInbound_DisabledBot proves a disabled bot is ignored before any
// record or send (no inbound persisted, nothing sent).
func TestHandleInbound_DisabledBot(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	b := testBot()
	b.Disabled = true

	sends := 0
	send := func(_ context.Context, _ outbound.Message) (string, error) { sends++; return "x", nil }
	p.HandleInbound(context.Background(), b, Inbound{SenderID: "u", Body: "hello", MessageID: "m"}, ChannelWhatsApp, send)

	if sends != 0 || len(convos.inbound) != 0 {
		t.Errorf("disabled bot did work: sends=%d inbound=%d, want 0/0", sends, len(convos.inbound))
	}
}
