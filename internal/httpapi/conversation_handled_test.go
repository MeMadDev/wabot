package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

func needsReply(t *testing.T, h http.Handler) int {
	t.Helper()
	var st struct {
		NeedsReply int `json:"needs_reply"`
	}
	if err := json.Unmarshal(modeGet(t, h, "/api/stats"), &st); err != nil {
		t.Fatal(err)
	}
	return st.NeedsReply
}

// Marking a chat handled closes its open events, so the needs-reply count drops
// by one; it sends nothing, counts nothing, leaves the AI unpaused, works for a
// web chat too, and a second call is still 204.
func TestMarkConversationHandledDB(t *testing.T) {
	f := newTplFixture(t)
	const wa, web = "919811100001", "web:handled-1"
	inbound(t, f.pg, f.petBot, wa, "1")
	inbound(t, f.pg, f.petBot, web, "1")
	before, used, sends := needsReply(t, f.h), f.used(t), f.graph.count()

	for i := 0; i < 2; i++ {
		if w := modeDo(t, f.h, http.MethodPost, f.chat(wa)+"/handled", nil); w.Code != http.StatusNoContent {
			t.Fatalf("handled #%d = %d %s, want 204", i+1, w.Code, w.Body.String())
		}
	}
	if n := f.openEvents(t, wa); n != 0 {
		t.Errorf("open events after handled = %d, want 0", n)
	}
	if got := needsReply(t, f.h); got != before-1 {
		t.Errorf("needs_reply = %d, want %d", got, before-1)
	}
	if w := modeDo(t, f.h, http.MethodPost, f.chat(web)+"/handled", nil); w.Code != http.StatusNoContent {
		t.Fatalf("web chat handled = %d %s, want 204", w.Code, w.Body.String())
	}
	if got := needsReply(t, f.h); got != before-2 {
		t.Errorf("needs_reply after web chat = %d, want %d", got, before-2)
	}
	if paused, _ := f.s.processor.ConversationPaused(f.petBot, wa); paused {
		t.Error("marking handled paused the AI")
	}
	if f.graph.count() != sends || f.used(t) != used {
		t.Errorf("marking handled sent %d / counted %d", f.graph.count()-sends, f.used(t)-used)
	}
}

// Another workspace's bot is a 404, and this workspace's other-mode bot is the
// other-mode 404; neither chat's events change.
func TestMarkConversationHandledScopedDB(t *testing.T) {
	f := newTplFixture(t)
	ws2, err := f.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	setMode(t, f.pg, ws2.ID, bot.VerticalPetShop)
	other := "itest-tpl-oth-" + ws2.ID[:8]
	if _, err := f.pg.SaveInWorkspace(bot.BotConfig{ID: other, Name: "Other", PhoneNumberID: "pn-oth-" + ws2.ID[:8], SystemPrompt: "x", Vertical: bot.VerticalPetShop}, ws2.ID); err != nil {
		t.Fatal(err)
	}
	gen := "itest-tpl-gen-" + f.wsID[:8]
	const wa = "919811100002"
	for _, b := range []string{other, gen} {
		inbound(t, f.pg, b, wa, "1")
	}

	w := modeDo(t, f.h, http.MethodPost, "/api/bots/"+other+"/conversations/"+wa+"/handled", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("other workspace's bot = %d %s, want 404", w.Code, w.Body.String())
	}
	w = modeDo(t, f.h, http.MethodPost, "/api/bots/"+gen+"/conversations/"+wa+"/handled", nil)
	assertCode(t, "other-mode bot", w, http.StatusNotFound, codeBotInOtherMode)

	for _, b := range []string{other, gen} {
		var n int
		if err := f.pg.Pool().QueryRow(context.Background(),
			`select count(*) from events where bot_id=$1 and wa_id=$2 and status='new'`, b, wa).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("bot %s: open events = %d, want 1 (untouched)", b, n)
		}
	}
}

// handledStore is a store whose "mark handled" write returns err.
type handledStore struct {
	*fakeStore
	err   error
	calls int
}

var _ handledMarker = (*handledStore)(nil)

func (h *handledStore) MarkConversationHandled(string, string) error {
	h.calls++
	return h.err
}

// A failed write is a 500, never a 204 the UI would read as "closed".
func TestMarkConversationHandledWriteFails(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want int
	}{
		{"write fails", errors.New("db down"), http.StatusInternalServerError},
		{"write ok", nil, http.StatusNoContent},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := &handledStore{fakeStore: &fakeStore{}, err: c.err}
			s := &Server{store: st, log: quietServer(nil).log}
			w := httptest.NewRecorder()
			s.markConversationHandled(w, reqWithParams(http.MethodPost, map[string]string{"id": "a1", "waId": "919811100009"}, "wsA", ""))
			if w.Code != c.want {
				t.Errorf("status = %d %s, want %d", w.Code, w.Body.String(), c.want)
			}
			if st.calls != 1 {
				t.Errorf("writes = %d, want 1", st.calls)
			}
		})
	}
}
