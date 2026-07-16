package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// fakeStore models a world where bot "a1" belongs to workspace "wsA". It records
// whether each data-layer method was reached, so a test can prove the authz gate
// stops a cross-workspace request BEFORE any data is read or written.
type fakeStore struct {
	convCalled, msgsCalled, eventsCalled, handleCalled, statsCalled, saveCalled bool
}

// bot.Store
func (f *fakeStore) GetInWorkspace(id, wsID string) (bot.BotConfig, error) {
	if id == "a1" && wsID == "wsA" {
		return bot.BotConfig{ID: "a1", PhoneNumberID: "pn1"}, nil
	}
	return bot.BotConfig{}, errors.New("not found")
}
func (f *fakeStore) Get(id string) (bot.BotConfig, error) {
	if id == "a1" {
		return bot.BotConfig{ID: "a1"}, nil
	}
	return bot.BotConfig{}, errors.New("not found")
}
func (f *fakeStore) ListByWorkspace(string) ([]bot.BotConfig, error) { return nil, nil }
func (f *fakeStore) SaveInWorkspace(cfg bot.BotConfig, _ string) (bot.BotConfig, error) {
	f.saveCalled = true
	return cfg, nil
}
func (f *fakeStore) DeleteInWorkspace(string, string) error { return nil }
func (f *fakeStore) List() ([]bot.BotConfig, error)         { return nil, nil }
func (f *fakeStore) Save(cfg bot.BotConfig) (bot.BotConfig, error) {
	f.saveCalled = true
	return cfg, nil
}
func (f *fakeStore) Delete(string) error { return nil }

// bot.Store draft/publish (#7) — not exercised by these IDOR tests.
func (f *fakeStore) SaveBotDraft(string, string, string, []bot.Template) error    { return nil }
func (f *fakeStore) PublishBotDraft(string, string, string, []bot.Template) error { return nil }
func (f *fakeStore) DiscardBotDraft(string, string) error                         { return nil }
func (f *fakeStore) GetBotWithDraft(id, wsID string) (bot.BotConfig, error) {
	return f.GetInWorkspace(id, wsID)
}

// bot.ConversationReader
func (f *fakeStore) Conversations(string) ([]bot.ConversationSummary, error) {
	f.convCalled = true
	return nil, nil
}
func (f *fakeStore) ConversationMessages(string, string) ([]bot.StoredMessage, error) {
	f.msgsCalled = true
	return nil, nil
}
func (f *fakeStore) Events(string) ([]bot.Event, error) { f.eventsCalled = true; return nil, nil }
func (f *fakeStore) HandleEvent(string, int64) error    { f.handleCalled = true; return nil }
func (f *fakeStore) Stats(string) (bot.BotStats, error) {
	f.statsCalled = true
	return bot.BotStats{}, nil
}

// bot.ProductStore — product id 7 belongs to workspace "wsA".
func (f *fakeStore) ListProducts(string) ([]bot.Product, error)             { return nil, nil }
func (f *fakeStore) ListProductsByWorkspace(string) ([]bot.Product, error)  { return nil, nil }
func (f *fakeStore) SaveProduct(string, bot.Product) (bot.Product, error)   { return bot.Product{}, nil }
func (f *fakeStore) DeleteProduct(string, int64) error                      { return nil }
func (f *fakeStore) ReplaceProducts(string, []bot.Product) error            { return nil }
func (f *fakeStore) ReplaceProductsInWorkspace(string, []bot.Product) error { return nil }
func (f *fakeStore) SaveProductInWorkspace(wsID string, p bot.Product) (bot.Product, error) {
	if p.ID != 0 && !(wsID == "wsA" && p.ID == 7) {
		return bot.Product{}, bot.ErrNotFound
	}
	return p, nil
}
func (f *fakeStore) DeleteProductInWorkspace(wsID string, id int64) error {
	if !(wsID == "wsA" && id == 7) {
		return bot.ErrNotFound
	}
	return nil
}

func quietServer(f *fakeStore) *Server {
	return &Server{store: f, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// reqWithParams builds a request carrying chi URL params + an optional resolved
// workspace id (as requireWorkspace would have set).
func reqWithParams(method string, params map[string]string, wsID, body string) *http.Request {
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rctx)
	if wsID != "" {
		ctx = context.WithValue(ctx, ctxKeyWorkspace, wsID)
	}
	return r.WithContext(ctx)
}

// TestBotSubresourceIDOR is the core authz regression: a logged-in user in
// workspace B must NOT be able to read another workspace's bot data by passing
// that bot's id. Cross-workspace → 404 and the data layer is never reached;
// same-workspace → 200 and the data is served.
func TestBotSubresourceIDOR(t *testing.T) {
	cases := []struct {
		name   string
		call   func(*Server, http.ResponseWriter, *http.Request)
		called func(*fakeStore) bool
		waID   string
	}{
		{"conversations", (*Server).listConversations, func(f *fakeStore) bool { return f.convCalled }, ""},
		{"messages", (*Server).conversationMessages, func(f *fakeStore) bool { return f.msgsCalled }, "wa1"},
		{"events", (*Server).listEvents, func(f *fakeStore) bool { return f.eventsCalled }, ""},
		{"stats", (*Server).botStats, func(f *fakeStore) bool { return f.statsCalled }, ""},
	}

	for _, c := range cases {
		params := func() map[string]string {
			p := map[string]string{"id": "a1"}
			if c.waID != "" {
				p["waId"] = c.waID
			}
			return p
		}

		t.Run(c.name+"/cross-workspace blocked", func(t *testing.T) {
			f := &fakeStore{}
			w := httptest.NewRecorder()
			c.call(quietServer(f), w, reqWithParams("GET", params(), "wsB", ""))
			if w.Code != http.StatusNotFound {
				t.Errorf("got %d, want 404", w.Code)
			}
			if c.called(f) {
				t.Error("data layer was reached on a cross-workspace request — IDOR leak")
			}
		})

		t.Run(c.name+"/same-workspace allowed", func(t *testing.T) {
			f := &fakeStore{}
			w := httptest.NewRecorder()
			c.call(quietServer(f), w, reqWithParams("GET", params(), "wsA", ""))
			if w.Code != http.StatusOK {
				t.Errorf("got %d, want 200", w.Code)
			}
			if !c.called(f) {
				t.Error("data layer not reached for a legitimate same-workspace request")
			}
		})
	}
}

// TestHandleEventIDOR covers the one WRITE among the sub-resources: marking an
// event handled must be blocked across workspaces.
func TestHandleEventIDOR(t *testing.T) {
	f := &fakeStore{}
	w := httptest.NewRecorder()
	quietServer(f).handleEvent(w, reqWithParams("POST", map[string]string{"id": "a1", "eventId": "5"}, "wsB", ""))
	if w.Code != http.StatusNotFound {
		t.Errorf("cross-workspace: got %d, want 404", w.Code)
	}
	if f.handleCalled {
		t.Error("HandleEvent reached cross-workspace — would mutate another workspace's data")
	}

	f2 := &fakeStore{}
	w2 := httptest.NewRecorder()
	quietServer(f2).handleEvent(w2, reqWithParams("POST", map[string]string{"id": "a1", "eventId": "5"}, "wsA", ""))
	if w2.Code != http.StatusNoContent {
		t.Errorf("same-workspace: got %d, want 204", w2.Code)
	}
	if !f2.handleCalled {
		t.Error("HandleEvent not reached for a legitimate request")
	}
}

// TestSaveBotPutIDOR ensures PUT /bots/{id} can't overwrite a bot in another
// workspace (the SaveInWorkspace upsert would otherwise clobber its config).
func TestSaveBotPutIDOR(t *testing.T) {
	f := &fakeStore{}
	w := httptest.NewRecorder()
	quietServer(f).saveBot(w, reqWithParams("PUT", map[string]string{"id": "a1"}, "wsB", `{"name":"hijack"}`))
	if w.Code != http.StatusNotFound {
		t.Errorf("cross-workspace PUT: got %d, want 404", w.Code)
	}
	if f.saveCalled {
		t.Error("SaveInWorkspace reached cross-workspace — bot overwrite/tamper")
	}
}

// TestProductMutationIDOR ensures workspace-scoped product edit/delete fail closed
// (404) on a cross-workspace attempt — never a silent success.
func TestProductMutationIDOR(t *testing.T) {
	t.Run("edit cross-workspace blocked", func(t *testing.T) {
		w := httptest.NewRecorder()
		quietServer(&fakeStore{}).saveProduct(w, reqWithParams("PUT", map[string]string{"pid": "7"}, "wsB", `{"name":"x"}`))
		if w.Code != http.StatusNotFound {
			t.Errorf("got %d, want 404", w.Code)
		}
	})
	t.Run("delete cross-workspace blocked", func(t *testing.T) {
		w := httptest.NewRecorder()
		quietServer(&fakeStore{}).deleteProduct(w, reqWithParams("DELETE", map[string]string{"pid": "7"}, "wsB", ""))
		if w.Code != http.StatusNotFound {
			t.Errorf("got %d, want 404", w.Code)
		}
	})
	t.Run("delete same-workspace allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		quietServer(&fakeStore{}).deleteProduct(w, reqWithParams("DELETE", map[string]string{"pid": "7"}, "wsA", ""))
		if w.Code != http.StatusNoContent {
			t.Errorf("got %d, want 204", w.Code)
		}
	})
}
