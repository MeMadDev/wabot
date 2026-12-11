package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// pauseRoundTrip lets a test intercept the WhatsApp send: whatsapp.NewClient uses
// an http.Client with a nil Transport, which falls back to http.DefaultTransport,
// so swapping DefaultTransport captures the request without a network call.
type pauseRoundTrip func(*http.Request) (*http.Response, error)

func (f pauseRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// ── Per-conversation pause gate ──────────────────────────────────────────────

// A paused WhatsApp thread stays silent: the inbound is recorded and flagged for
// the human who owns it, but nothing is sent and the LLM is never called.
func TestHandleInbound_Paused_FlagsAndStaysSilent(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = panicProvider{t}
	b := testBot()
	b.ID = "bot-1"
	convos.paused[pauseKey("bot-1", "919876543210")] = true
	convos.pausedAt[pauseKey("bot-1", "919876543210")] = time.Now() // fresh pause, within the window

	sends := 0
	send := func(context.Context, outbound.Message) (string, error) { sends++; return "x", nil }

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", Body: "what is the price?", MessageID: "in-1",
	}, ChannelWhatsApp, send)

	if sends != 0 {
		t.Errorf("sent %d messages, want 0 (paused thread must stay silent)", sends)
	}
	if len(convos.inbound) != 1 {
		t.Errorf("inbound recorded %d times, want 1 (the message is still logged)", len(convos.inbound))
	}
	if len(convos.flags) != 1 || convos.flags[0].kind != "enquiry" {
		t.Fatalf("flags = %+v, want one enquiry flag for the human", convos.flags)
	}
	if !strings.Contains(convos.flags[0].note, "what is the price?") {
		t.Errorf("flag note = %q, want it to quote the customer's message", convos.flags[0].note)
	}
	if convos.usage != 0 {
		t.Errorf("usage = %d, want 0 (no LLM on a paused thread)", convos.usage)
	}
}

// A pause older than pauseTimeout auto-resumes: the gate clears the flag and the
// bot replies normally (here a template, so no LLM).
func TestHandleInbound_PauseExpired_AutoResumesAndReplies(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = panicProvider{t} // "hello" matches a template — the LLM must not be needed
	b := testBot()
	b.ID = "bot-1"
	convos.paused[pauseKey("bot-1", "919876543210")] = true
	convos.pausedAt[pauseKey("bot-1", "919876543210")] = time.Now().Add(-pauseTimeout - time.Hour)

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", Body: "hello", MessageID: "in-2",
	}, ChannelWhatsApp, send)

	// The stale pause was cleared (auto-resume) ...
	if len(convos.pauseCalls) != 1 || convos.pauseCalls[0].paused {
		t.Fatalf("pauseCalls = %+v, want one resume (SetPaused false)", convos.pauseCalls)
	}
	// ... and the bot replied with its template.
	if len(sent) != 1 || sent[0].Type != outbound.TypeText || sent[0].Body != "hi!" {
		t.Fatalf("sent = %+v, want the template reply %q", sent, "hi!")
	}
}

// The workspace's configured auto-resume window replaces the 12h default: with a
// 60-minute setting a 61-minute-old pause auto-resumes and the bot replies, while
// a 59-minute-old one stays silent (well inside 12h either way — only the
// workspace value explains the split).
func TestHandleInbound_WorkspaceResumeWindow(t *testing.T) {
	pausedAgo := func(t *testing.T, agoMin, windowMin int) (*fakeConvos, *Processor) {
		t.Helper()
		convos := newFakeConvos()
		p := quietProcessor(convos)
		p.llm = panicProvider{t} // "hello" matches a template — the LLM must not be needed
		k := pauseKey("bot-1", "919876543210")
		convos.paused[k] = true
		convos.pausedAt[k] = time.Now().Add(-time.Duration(agoMin) * time.Minute)
		convos.resumeMinutes[k] = windowMin
		return convos, p
	}
	b := testBot()
	b.ID = "bot-1"
	in := Inbound{SenderID: "919876543210", Body: "hello", MessageID: "in-w1"}

	t.Run("past the window: auto-resumes and replies", func(t *testing.T) {
		convos, p := pausedAgo(t, 61, 60)
		var sent []outbound.Message
		send := func(_ context.Context, m outbound.Message) (string, error) {
			sent = append(sent, m)
			return "out-w1", nil
		}
		p.HandleInbound(context.Background(), b, in, ChannelWhatsApp, send)
		if len(convos.pauseCalls) != 1 || convos.pauseCalls[0].paused {
			t.Fatalf("pauseCalls = %+v, want one resume (SetPaused false)", convos.pauseCalls)
		}
		if len(sent) != 1 || sent[0].Type != outbound.TypeText || sent[0].Body != "hi!" {
			t.Fatalf("sent = %+v, want the template reply %q", sent, "hi!")
		}
	})

	t.Run("inside the window: stays silent", func(t *testing.T) {
		convos, p := pausedAgo(t, 59, 60)
		sends := 0
		send := func(context.Context, outbound.Message) (string, error) { sends++; return "x", nil }
		p.HandleInbound(context.Background(), b, in, ChannelWhatsApp, send)
		if sends != 0 {
			t.Errorf("sent %d messages, want 0 (still inside the 60-min window)", sends)
		}
		if len(convos.pauseCalls) != 0 {
			t.Errorf("pauseCalls = %+v, want none (pause must not be cleared)", convos.pauseCalls)
		}
		if len(convos.flags) != 1 || convos.flags[0].kind != "enquiry" {
			t.Fatalf("flags = %+v, want one enquiry flag for the human", convos.flags)
		}
	})
}

// A store that reports no workspace window (ResumeMinutes 0 — file mode, or a
// degraded lookup) must fall back to the 12h pauseTimeout default, matching
// pre-0028 behaviour exactly.
func TestPauseGate_ZeroWindowUsesDefault(t *testing.T) {
	b := testBot()
	b.ID = "bot-1"
	in := Inbound{SenderID: "919876543210", Body: "hi"}
	k := pauseKey("bot-1", "919876543210")

	t.Run("inside the default window: gated", func(t *testing.T) {
		convos := newFakeConvos()
		convos.paused[k] = true
		convos.pausedAt[k] = time.Now().Add(-time.Hour) // resumeMinutes left 0
		if !quietProcessor(convos).pauseGate(b, in, ChannelWhatsApp, "") {
			t.Error("a 1h-old pause with no workspace window must still gate (12h default)")
		}
	})

	t.Run("past the default window: resumes", func(t *testing.T) {
		convos := newFakeConvos()
		convos.paused[k] = true
		convos.pausedAt[k] = time.Now().Add(-pauseTimeout - time.Hour)
		if quietProcessor(convos).pauseGate(b, in, ChannelWhatsApp, "") {
			t.Error("a pause past the 12h default must auto-resume (gate falls through)")
		}
		if len(convos.pauseCalls) != 1 || convos.pauseCalls[0].paused {
			t.Errorf("pauseCalls = %+v, want one resume (SetPaused false)", convos.pauseCalls)
		}
	})
}

// pauseGate must fall through (return false) on any non-WhatsApp channel, a nil
// store, or a lookup error — a store failure can never block a live reply.
func TestPauseGate_FallsThroughSafely(t *testing.T) {
	b := testBot()
	b.ID = "bot-1"
	in := Inbound{SenderID: "919876543210", Body: "hi"}

	t.Run("non-whatsapp channel", func(t *testing.T) {
		convos := newFakeConvos()
		convos.paused[pauseKey("bot-1", "919876543210")] = true
		convos.pausedAt[pauseKey("bot-1", "919876543210")] = time.Now()
		p := quietProcessor(convos)
		if p.pauseGate(b, in, "web", "") {
			t.Error("gated a non-WhatsApp thread, want fall-through")
		}
	})

	t.Run("lookup error", func(t *testing.T) {
		convos := newFakeConvos()
		convos.pauseErr = errors.New("db down")
		p := quietProcessor(convos)
		if p.pauseGate(b, in, ChannelWhatsApp, "") {
			t.Error("gated on a lookup error, want fall-through to the reply engine")
		}
		if len(convos.flags) != 0 {
			t.Error("flagged on a lookup error, want no side effect")
		}
	})

	t.Run("nil convos (file mode)", func(t *testing.T) {
		p := &Processor{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		if p.pauseGate(b, in, ChannelWhatsApp, "") {
			t.Error("gated with a nil store, want fall-through")
		}
	})
}

// A media message on a PAUSED thread must NOT get the automated media ack: the
// pause gate is ordered before the media gate, so the bot stays silent under the
// human takeover (the message is still flagged for the human, never sent to the
// LLM). Guards the disabled→dedup→STOP→pause→media ordering.
func TestHandleInbound_PausedMedia_NoAckStaysSilent(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = panicProvider{t}
	b := testBot()
	b.ID = "bot-1"
	convos.paused[pauseKey("bot-1", "919876543210")] = true
	convos.pausedAt[pauseKey("bot-1", "919876543210")] = time.Now() // fresh pause, within the window

	sends := 0
	send := func(context.Context, outbound.Message) (string, error) { sends++; return "x", nil }

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", Body: "[photo]", MessageID: "in-1", MediaKind: "photo",
	}, ChannelWhatsApp, send)

	if sends != 0 {
		t.Errorf("sent %d messages, want 0 (paused thread must not send the media ack)", sends)
	}
	if len(convos.flags) != 1 || convos.flags[0].kind != "enquiry" {
		t.Fatalf("flags = %+v, want exactly one enquiry flag from the pause gate", convos.flags)
	}
	if convos.usage != 0 {
		t.Errorf("usage = %d, want 0 (no LLM on a paused thread)", convos.usage)
	}
}

// An EXPIRED pause with a media message auto-resumes AND then acks the media: the
// auto-resume fall-through must continue to the media gate (not jump to the reply
// engine). Confirms the reordering keeps the expired-pause + media path working.
func TestHandleInbound_ExpiredPauseMedia_ResumesAndAcks(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.llm = panicProvider{t} // media never calls the LLM
	b := testBot()
	b.ID = "bot-1"
	convos.paused[pauseKey("bot-1", "919876543210")] = true
	convos.pausedAt[pauseKey("bot-1", "919876543210")] = time.Now().Add(-pauseTimeout - time.Hour)

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}

	p.HandleInbound(context.Background(), b, Inbound{
		SenderID: "919876543210", Body: "[voice note]", MessageID: "in-2", MediaKind: "voice note",
	}, ChannelWhatsApp, send)

	// The stale pause was cleared (auto-resume) ...
	if len(convos.pauseCalls) != 1 || convos.pauseCalls[0].paused {
		t.Fatalf("pauseCalls = %+v, want one resume (SetPaused false)", convos.pauseCalls)
	}
	// ... and the media ack was sent (fell through to the media gate, not the LLM).
	if len(sent) != 1 || sent[0].Type != outbound.TypeText || !strings.Contains(sent[0].Body, "voice note") {
		t.Fatalf("sent = %+v, want the media ack naming the kind", sent)
	}
}

// ── ManualReply pauses the thread ────────────────────────────────────────────

// A successful staff reply pauses the bot on that thread (staff took over). The
// send is intercepted via DefaultTransport so no real Meta call is made.
func TestManualReply_SetsPaused(t *testing.T) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.sender = whatsapp.NewClient("global-token")

	orig := http.DefaultTransport
	http.DefaultTransport = pauseRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.OK"}]}`)),
			Header:     make(http.Header),
		}, nil
	})
	defer func() { http.DefaultTransport = orig }()

	if err := p.ManualReply(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}, "919876543210", "on it!"); err != nil {
		t.Fatalf("ManualReply: %v", err)
	}
	if len(convos.pauseCalls) != 1 || !convos.pauseCalls[0].paused || convos.pauseCalls[0].waID != "919876543210" {
		t.Fatalf("pauseCalls = %+v, want one pause(true) for 919876543210", convos.pauseCalls)
	}
	if len(convos.outbound) != 1 {
		t.Errorf("outbound recorded %d times, want 1", len(convos.outbound))
	}
}

// SetConversationPaused / ConversationPaused are the toggle the pause endpoint
// delegates to: pause stamps a timestamp, resume clears it.
func TestSetConversationPaused_Toggles(t *testing.T) {
	p := quietProcessor(newFakeConvos())

	if paused, _ := p.ConversationPaused("bot-1", "919876543210"); paused {
		t.Fatal("a fresh thread should not be paused")
	}
	if err := p.SetConversationPaused("bot-1", "919876543210", true); err != nil {
		t.Fatal(err)
	}
	if paused, since := p.ConversationPaused("bot-1", "919876543210"); !paused || since.IsZero() {
		t.Fatalf("after pause: paused=%v since=%v, want true + a timestamp", paused, since)
	}
	if err := p.SetConversationPaused("bot-1", "919876543210", false); err != nil {
		t.Fatal(err)
	}
	if paused, _ := p.ConversationPaused("bot-1", "919876543210"); paused {
		t.Error("after resume: still paused")
	}
}

// A nil store must be safe (file mode): no panic, reads as not-paused, writes no-op.
func TestConversationPaused_NilStoreSafe(t *testing.T) {
	p := &Processor{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if paused, since := p.ConversationPaused("bot-1", "919876543210"); paused || !since.IsZero() {
		t.Errorf("nil store ConversationPaused = (%v, %v), want (false, zero)", paused, since)
	}
	if err := p.SetConversationPaused("bot-1", "919876543210", true); err != nil {
		t.Errorf("nil store SetConversationPaused = %v, want nil (no-op)", err)
	}
}

// ── Live Postgres upsert (skipped without DATABASE_URL) ──────────────────────

// TestPostgresPauseUpsertLive proves SetPaused UPSERTs on a fresh thread (no prior
// conversation_state row), IsPaused reads the flag + timestamp, Conversations
// surfaces it, and resume clears both. Skipped unless DATABASE_URL is set.
//
//	DATABASE_URL=... go test -run TestPostgresPauseUpsertLive ./internal/bot/ -v
func TestPostgresPauseUpsertLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres pause test")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	botID := fmt.Sprintf("itest-pause-%d", time.Now().UnixNano())
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-pause') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1, 'itest', $2) on conflict (id) do nothing`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	waID := "919000000001"
	// Fresh thread: no conversation_state row → not paused, no error.
	if st, err := s.IsPaused(botID, waID); err != nil || st.Paused {
		t.Fatalf("fresh thread IsPaused = (%+v, %v), want (not paused, nil)", st, err)
	}
	// SetPaused UPSERTs a brand-new row and stamps paused_at; the workspaces join
	// returns the default auto-resume window in the same round trip.
	if err := s.SetPaused(botID, waID, true); err != nil {
		t.Fatal(err)
	}
	st, err := s.IsPaused(botID, waID)
	if err != nil || !st.Paused || st.Since.IsZero() {
		t.Fatalf("after pause IsPaused = (%+v, %v), want paused with a timestamp", st, err)
	}
	if st.ResumeMinutes != DefaultPauseResumeMinutes {
		t.Errorf("ResumeMinutes = %d, want the %d default from the workspaces join", st.ResumeMinutes, DefaultPauseResumeMinutes)
	}
	// A workspace-customised window shows up on the SAME thread's next lookup —
	// the value is read at expiry-check time, so changing the setting applies to
	// already-paused threads.
	if _, err := s.pool.Exec(ctx, `update workspaces set pause_resume_minutes=60 where id=$1`, wsID); err != nil {
		t.Fatal(err)
	}
	if st, err := s.IsPaused(botID, waID); err != nil || st.ResumeMinutes != 60 {
		t.Fatalf("after workspace update IsPaused = (%+v, %v), want ResumeMinutes=60", st, err)
	}
	// Conversations surfaces the flag once the thread has a message.
	s.RecordInbound(botID, waID, "hi", fmt.Sprintf("itest-pmsg-%d", time.Now().UnixNano()), "whatsapp", "")
	convos, err := s.Conversations(botID)
	if err != nil {
		t.Fatal(err)
	}
	if len(convos) != 1 || !convos[0].BotPaused || convos[0].PausedAt == "" {
		t.Fatalf("conversations = %+v, want 1 thread bot_paused=true with paused_at", convos)
	}
	// Resume clears the flag and the timestamp.
	if err := s.SetPaused(botID, waID, false); err != nil {
		t.Fatal(err)
	}
	if st, err := s.IsPaused(botID, waID); err != nil || st.Paused || !st.Since.IsZero() {
		t.Fatalf("after resume IsPaused = (%+v, %v), want (not paused, zero since, nil)", st, err)
	}

	// A WORKSPACE-LESS bot (workspace_id NULL — the boot-seed file bots) must still
	// honour a pause: the bots/workspaces lookups are LEFT joins, so the paused row
	// survives and the window falls back to the default. An inner join here would
	// drop the row → not-paused → the AI replies over a human takeover.
	// Prod hardened bots.workspace_id to NOT NULL (Phase F), while fresh DBs from
	// 0001 keep it nullable — so this leg only runs where the schema allows the
	// scenario to exist at all. A 23502 here means the DB can't hold a
	// workspace-less bot, and the LEFT-JOIN behaviour is covered by the unit suite.
	noWsBot := fmt.Sprintf("itest-pause-nows-%d", time.Now().UnixNano())
	if _, err := s.pool.Exec(ctx, `insert into bots (id, name) values ($1, 'itest-nows')`, noWsBot); err != nil {
		if strings.Contains(err.Error(), "23502") || strings.Contains(err.Error(), "not-null") {
			t.Log("bots.workspace_id is NOT NULL on this DB — workspace-less leg not applicable, skipping")
			return
		}
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from bots where id=$1`, noWsBot) // conversation_state cascades
	if err := s.SetPaused(noWsBot, waID, true); err != nil {
		t.Fatal(err)
	}
	st, err = s.IsPaused(noWsBot, waID)
	if err != nil || !st.Paused || st.Since.IsZero() {
		t.Fatalf("workspace-less bot IsPaused = (%+v, %v), want paused with a timestamp", st, err)
	}
	if st.ResumeMinutes != DefaultPauseResumeMinutes {
		t.Errorf("workspace-less bot ResumeMinutes = %d, want the %d default", st.ResumeMinutes, DefaultPauseResumeMinutes)
	}
}
