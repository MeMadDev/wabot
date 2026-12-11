package bot

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// Staff-flag logs carry the sender's last 4 digits only, and never the note
// (it quotes the customer's message).
func TestFlagNotifyLogsNoPhoneOrNote(t *testing.T) {
	var logs bytes.Buffer
	p := &Processor{convos: newFakeConvos(), log: slog.New(slog.NewTextHandler(&logs, nil))}
	b := modeBot(VerticalNone)
	const peer = "919876543210"
	p.flagNotify(b, peer, ChannelWhatsApp, outbound.Message{Kind: "order", Note: "wants 3 kg secret-note"}, "my address is secret-msg", "")
	p.flagNotify(b, peer, ChannelWhatsApp, outbound.Message{Kind: outbound.NotifyUnanswered, Question: "secret-question?"}, "secret-msg", "")
	out := logs.String()
	if strings.Count(out, "…3210") != 2 {
		t.Fatalf("want both lines to carry the masked sender: %s", out)
	}
	for _, leak := range []string{peer, "9876543210", "secret-note", "secret-msg", "secret-question"} {
		if strings.Contains(out, leak) {
			t.Errorf("log leaks %q: %s", leak, out)
		}
	}
}
