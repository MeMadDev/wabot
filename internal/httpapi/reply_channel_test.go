package httpapi

import (
	"encoding/json"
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
