package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// replyChannelServer builds a Server on a temp FileStore with one bot ("b1") and a
// real Processor. The Processor's ManualReply short-circuits web:/ig: peers before
// any send, so nil transport deps are safe.
func replyChannelServer(t *testing.T) *Server {
	t.Helper()
	fs := bot.NewFileStore(t.TempDir())
	if _, err := fs.Save(bot.BotConfig{ID: "b1", Name: "Bot"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	proc := bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, log)
	return &Server{store: fs, processor: proc, log: log}
}

// A staff reply to a non-WhatsApp thread (web widget / Instagram DM) returns 409
// with the stable code and a channel-accurate message — never a 502 from a Meta
// call we never made.
func TestReplyConversation_NonWhatsAppChannel_409(t *testing.T) {
	cases := []struct {
		name, waID, wantSubstr string
	}{
		{"web widget", "web:sess-1", "website widget"},
		{"instagram dm", "ig:17890000001", "Instagram"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := replyChannelServer(t)
			w := httptest.NewRecorder()
			r := reqWithParams("POST", map[string]string{"id": "b1", "waId": c.waID}, "", `{"text":"hi"}`)
			s.replyConversation(w, r)

			if w.Code != 409 {
				t.Fatalf("status = %d, want 409", w.Code)
			}
			var body struct{ Code, Message string }
			if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if body.Code != "channel_not_replyable" {
				t.Errorf("code = %q, want channel_not_replyable", body.Code)
			}
			if !strings.Contains(body.Message, c.wantSubstr) {
				t.Errorf("message = %q, want it to mention %q", body.Message, c.wantSubstr)
			}
		})
	}
}

// A staff text reply from a bot with no WhatsApp number connected answers 409
// whatsapp_not_connected with actionable copy — never a 502 "couldn't send the file".
// The Processor's sender is nil: reaching SendAs would panic, proving no Meta call.
func TestReplyConversation_NotConnected_409(t *testing.T) {
	s := replyChannelServer(t) // b1 has no PhoneNumberID
	w := httptest.NewRecorder()
	r := reqWithParams("POST", map[string]string{"id": "b1", "waId": "919800000001"}, "", `{"text":"hi"}`)
	s.replyConversation(w, r)

	if w.Code != 409 {
		t.Fatalf("status = %d, want 409", w.Code)
	}
	var body struct{ Code, Message string }
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != "whatsapp_not_connected" {
		t.Errorf("code = %q, want whatsapp_not_connected", body.Code)
	}
	if body.Message != "Connect a WhatsApp number to reply from here" {
		t.Errorf("message = %q", body.Message)
	}
}

// A text send failure names a "message", a media failure a "file".
func TestFriendlySendError_Noun(t *testing.T) {
	if _, msg := friendlySendError(errors.New("boom"), "message"); !strings.Contains(msg, "send the message") || strings.Contains(msg, "file") {
		t.Errorf("text send copy = %q", msg)
	}
	if st, msg := friendlySendError(errors.New("(#131047) Re-engagement message"), "message"); st != 409 || !strings.Contains(msg, "send a message") {
		t.Errorf("24h copy = %d %q", st, msg)
	}
	if _, msg := friendlySendError(errors.New("boom"), "file"); !strings.Contains(msg, "send the file") {
		t.Errorf("media copy = %q", msg)
	}
}
