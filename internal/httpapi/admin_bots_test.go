package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// The cross-tenant bot pause and the attention list are admin-only: 401 without
// a token, 403 for a signed-in non-admin, the handler (503, no store) for an admin.
func TestAdminBotsAndAttentionRequirePlatformAdmin(t *testing.T) {
	az := newAdminAuthz(t)
	s := &Server{keyFunc: az.keyFunc, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	h := s.Router()
	call := func(method, path, token, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	user := az.token(t, map[string]any{"role": "user"})
	spoofed := az.token(t, map[string]any{"role": "Admin", "is_admin": "true"})
	admin := az.token(t, map[string]any{"role": "admin"})
	for _, rt := range []struct{ method, path, body string }{
		{http.MethodPut, "/api/admin/bots/kurta-house/disabled", `{"disabled":true}`},
		{http.MethodGet, "/api/admin/attention", ""},
	} {
		if code := call(rt.method, rt.path, "", rt.body); code != http.StatusUnauthorized {
			t.Errorf("%s %s no token: got %d, want 401", rt.method, rt.path, code)
		}
		for name, tok := range map[string]string{"non-admin": user, "look-alike role": spoofed} {
			if code := call(rt.method, rt.path, tok, rt.body); code != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", rt.method, rt.path, name, code)
			}
		}
		if code := call(rt.method, rt.path, admin, rt.body); code != http.StatusServiceUnavailable {
			t.Errorf("%s %s admin without store: got %d, want 503 (handler reached)", rt.method, rt.path, code)
		}
	}
}

// An admin pause silences the bot on the real webhook → processor → send path
// straight away, and a resume brings the replies back. A non-admin can't pause.
func TestAdminPauseStopsWebhookReplies(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	az := newAdminAuthz(t)
	h.srv.keyFunc = az.keyFunc
	admin := az.token(t, map[string]any{"role": "admin"})
	user := az.token(t, map[string]any{"role": "user"})
	path := "/api/admin/bots/" + liveBot().ID + "/disabled"

	if rec := adminPut(t, h.router, path, user, `{"disabled":true}`); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin pause: got %d, want 403", rec.Code)
	}
	rec := adminPut(t, h.router, path, admin, `{"disabled":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin pause: got %d (%s), want 200", rec.Code, rec.Body)
	}
	var out struct {
		Bot bot.BotConfig `json:"bot"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Bot.AdminPaused || out.Bot.Disabled || out.Bot.ID != liveBot().ID {
		t.Fatalf("pause response: %s (err %v)", rec.Body, err)
	}
	body := inboundBody(e2ePhoneID, e2eCustomer, "wamid.paused", "hi")
	h.post(t, body, sign(body))
	h.drain(t)
	if n := len(h.graph.all()); n != 0 {
		t.Fatalf("paused bot sent %d messages", n)
	}
	if n := h.llm.calls.Load(); n != 0 {
		t.Fatalf("paused bot made %d LLM calls", n)
	}

	if rec := adminPut(t, h.router, path, admin, `{"disabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("admin resume: got %d (%s)", rec.Code, rec.Body)
	}
	body = inboundBody(e2ePhoneID, e2eCustomer, "wamid.resumed", "hi")
	h.post(t, body, sign(body))
	h.drain(t)
	if n := len(h.graph.all()); n != 1 {
		t.Fatalf("resumed bot sent %d messages, want 1", n)
	}
}

func TestAdminSetBotDisabledErrors(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	az := newAdminAuthz(t)
	h.srv.keyFunc = az.keyFunc
	admin := az.token(t, map[string]any{"role": "admin"})
	for _, c := range []struct {
		path, body string
		want       int
	}{
		{"/api/admin/bots/no-such-bot/disabled", `{"disabled":true}`, http.StatusNotFound},
		{"/api/admin/bots/" + liveBot().ID + "/disabled", `{}`, http.StatusBadRequest},
		{"/api/admin/bots/" + liveBot().ID + "/disabled", `{"disabled":"yes"}`, http.StatusBadRequest},
		{"/api/admin/bots/" + liveBot().ID + "/disabled", `not json`, http.StatusBadRequest},
	} {
		if rec := adminPut(t, h.router, c.path, admin, c.body); rec.Code != c.want {
			t.Errorf("%s %s: got %d (%s), want %d", c.path, c.body, rec.Code, rec.Body, c.want)
		}
	}
	got, err := h.srv.store.Get(liveBot().ID)
	if err != nil || got.Disabled || got.AdminPaused {
		t.Fatalf("a rejected request changed the bot: disabled=%v admin_paused=%v err=%v", got.Disabled, got.AdminPaused, err)
	}
}

// Meera is never paused from the admin panel: 409 with a clear reason, the bot
// stays enabled and keeps replying on the webhook path.
func TestAdminPauseRefusesMeera(t *testing.T) {
	meera := liveBot()
	meera.ID = bot.MeeraBotID
	h := newE2E(t, &replyLLM{}, meera)
	az := newAdminAuthz(t)
	h.srv.keyFunc = az.keyFunc
	admin := az.token(t, map[string]any{"role": "admin"})

	rec := adminPut(t, h.router, "/api/admin/bots/"+bot.MeeraBotID+"/disabled", admin, `{"disabled":true}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "cannot be paused") {
		t.Fatalf("pause Meera: got %d (%s), want 409 with a reason", rec.Code, rec.Body)
	}
	got, err := h.srv.store.Get(bot.MeeraBotID)
	if err != nil || got.Disabled {
		t.Fatalf("refused pause changed Meera: disabled=%v err=%v", got.Disabled, err)
	}
	body := inboundBody(e2ePhoneID, e2eCustomer, "wamid.meera", "hi")
	h.post(t, body, sign(body))
	h.drain(t)
	if n := len(h.graph.all()); n != 1 {
		t.Fatalf("Meera sent %d messages after a refused pause, want 1", n)
	}
	if rec := adminPut(t, h.router, "/api/admin/bots/"+bot.MeeraBotID+"/disabled", admin, `{"disabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("resume Meera: got %d (%s), want 200", rec.Code, rec.Body)
	}
}

// An admin-paused bot can't be deleted by its owner (deleting it would free the
// number for a new, unpaused bot): 409, nothing deleted. GET /api/bots/{id}
// carries admin_paused so the owner screen can say why. After an admin resume
// the delete works; an admin workspace reset still removes a paused bot.
func TestOwnerCannotDeleteAdminPausedBot(t *testing.T) {
	s, pg := knowledgeServer(t)
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	s.registry = reg
	ctx := context.Background()
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.ResetWorkspace(context.Background(), ws.ID) })
	fx := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "pausedel")
	h := modeRouter(s, owner)
	path := "/api/bots/" + fx.botID

	if _, err := pg.SetBotDisabled(ctx, fx.botID, true); err != nil {
		t.Fatal(err)
	}
	w := modeDo(t, h, http.MethodGet, path, nil)
	var got map[string]any
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil ||
		got["admin_paused"] != true || got["disabled"] != false {
		t.Fatalf("GET paused bot = %d %s, want admin_paused:true disabled:false (the owner's flag is untouched)", w.Code, w.Body)
	}
	w = modeDo(t, h, http.MethodDelete, path, nil)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Paused by SmartSeller: contact support") {
		t.Fatalf("DELETE paused bot = %d %s, want 409 Paused by SmartSeller", w.Code, w.Body)
	}
	before, err := pg.GetInWorkspace(fx.botID, ws.ID)
	if err != nil || before.PhoneNumberID == "" {
		t.Fatalf("fixture bot has no number: %+v err=%v", before, err)
	}
	w = modeDo(t, h, http.MethodPut, path, map[string]any{"name": before.Name, "phone_number_id": "", "model": before.Model})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Paused by SmartSeller: contact support") {
		t.Fatalf("PUT clearing the number of a paused bot = %d %s, want 409", w.Code, w.Body)
	}
	if after, err := pg.GetInWorkspace(fx.botID, ws.ID); err != nil || after.PhoneNumberID != before.PhoneNumberID {
		t.Fatalf("refused PUT freed the number: %q -> %q err=%v", before.PhoneNumberID, after.PhoneNumberID, err)
	}
	if _, err := pg.GetInWorkspace(fx.botID, ws.ID); err != nil {
		t.Fatalf("refused delete removed the bot: %v", err)
	}

	if _, err := pg.SetBotDisabled(ctx, fx.botID, false); err != nil {
		t.Fatal(err)
	}
	w = modeDo(t, h, http.MethodGet, path, nil)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "admin_paused") {
		t.Fatalf("GET resumed bot = %d %s, want no admin_paused", w.Code, w.Body)
	}
	if w = modeDo(t, h, http.MethodDelete, path, nil); w.Code != http.StatusNoContent {
		t.Fatalf("DELETE resumed bot = %d %s, want 204", w.Code, w.Body)
	}
	if _, err := pg.GetInWorkspace(fx.botID, ws.ID); err == nil {
		t.Fatal("resumed bot still exists after delete")
	}

	fx2 := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "pausereset")
	if _, err := pg.SetBotDisabled(ctx, fx2.botID, true); err != nil {
		t.Fatal(err)
	}
	if err := pg.ResetWorkspace(ctx, ws.ID); err != nil {
		t.Fatalf("admin reset with a paused bot: %v", err)
	}
	if _, err := pg.GetInWorkspace(fx2.botID, ws.ID); err == nil {
		t.Fatal("admin reset left the paused bot")
	}
}

// N6: an owner who turned their bot off keeps it off through an admin pause and
// resume; the bot stays silent on the webhook path the whole time.
func TestAdminResumeKeepsOwnerOff(t *testing.T) {
	ownerOff := liveBot()
	ownerOff.Disabled = true
	h := newE2E(t, &replyLLM{}, ownerOff)
	az := newAdminAuthz(t)
	h.srv.keyFunc = az.keyFunc
	admin := az.token(t, map[string]any{"role": "admin"})
	path := "/api/admin/bots/" + ownerOff.ID + "/disabled"
	inbound := func(step, msgID string) {
		t.Helper()
		body := inboundBody(e2ePhoneID, e2eCustomer, msgID, "hi")
		h.post(t, body, sign(body))
		h.drain(t)
		if n := len(h.graph.all()); n != 0 {
			t.Fatalf("%s: sent %d messages, want 0", step, n)
		}
	}
	for _, step := range []struct {
		body   string
		paused bool
	}{{`{"disabled":true}`, true}, {`{"disabled":false}`, false}} {
		rec := adminPut(t, h.router, path, admin, step.body)
		var out struct {
			Bot bot.BotConfig `json:"bot"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("admin %s: %d %s", step.body, rec.Code, rec.Body)
		}
		if out.Bot.AdminPaused != step.paused || !out.Bot.Disabled {
			t.Fatalf("admin %s: admin_paused=%v disabled=%v, want %v and the owner's off kept",
				step.body, out.Bot.AdminPaused, out.Bot.Disabled, step.paused)
		}
		inbound("admin "+step.body, "wamid.ownoff."+step.body[12:16])
	}
	if h.llm.calls.Load() != 0 {
		t.Fatalf("silenced bot made %d LLM calls", h.llm.calls.Load())
	}
}
