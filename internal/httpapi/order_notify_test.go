package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/store"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// graphTo records the recipient of every Graph send.
type graphTo struct{ to []string }

func (g *graphTo) RoundTrip(r *http.Request) (*http.Response, error) {
	var body struct {
		To string `json:"to"`
	}
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &body)
	g.to = append(g.to, body.To)
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.OK"}]}`))}, nil
}

// notifyServer is a Server with a real Processor (opt-out from f, the
// in-memory conversation log) and a connected Products bot.
func notifyServer(t *testing.T, f *lifecycleFake) (*Server, *store.ConversationStore, *bot.BotConfig, *graphTo) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	conv := store.NewConversationStore(12)
	b := bot.BotConfig{ID: langBot, WorkspaceID: "wsA", PhoneNumberID: "pn1"}
	g := &graphTo{}
	old := http.DefaultTransport
	http.DefaultTransport = g
	t.Cleanup(func() { http.DefaultTransport = old })
	s := &Server{
		store:     langFake{f, []bot.BotConfig{b}},
		processor: bot.NewProcessor(nil, nil, whatsapp.NewClient("tok"), conv, nil, nil, f, nil, log),
		log:       log,
	}
	return s, conv, &b, g
}

// The order's phone is normalized once: the send, the recorded conversation and
// the opt-out key all use the wa_id, however the phone was typed.
func TestNotifyCustomerNormalizesPhone(t *testing.T) {
	const waID = "919876543210"
	for _, typed := range []string{"+91 98765 43210", "98765 43210", waID} {
		s, conv, b, g := notifyServer(t, newLifecycleFake())
		s.notifyCustomer(context.Background(), "wsA", bot.VerticalNone, b, typed, "Your order is confirmed")
		if len(g.to) != 1 || g.to[0] != waID {
			t.Errorf("%q: sent to %v, want [%s]", typed, g.to, waID)
		}
		if h := conv.History(langBot, waID); len(h) != 1 || h[0].Text != "Your order is confirmed" {
			t.Errorf("%q: recorded under the wa_id = %+v", typed, h)
		}
	}
	// opted out under the wa_id: a typed phone is still recognised, nothing is sent
	f := newLifecycleFake()
	f.optedOut[waID] = true
	s, _, b, g := notifyServer(t, f)
	s.notifyCustomer(context.Background(), "wsA", bot.VerticalNone, b, "+91 98765 43210", "Your order is confirmed")
	if len(g.to) != 0 {
		t.Errorf("opted-out contact got a send: %v", g.to)
	}
	// an unusable phone or no connected bot sends nothing
	s, _, b, g = notifyServer(t, newLifecycleFake())
	s.notifyCustomer(context.Background(), "wsA", bot.VerticalNone, b, "12-34", "x")
	s.notifyCustomer(context.Background(), "wsA", bot.VerticalNone, nil, waID, "x")
	if len(g.to) != 0 {
		t.Errorf("unusable phone / no bot sent: %v", g.to)
	}
}
