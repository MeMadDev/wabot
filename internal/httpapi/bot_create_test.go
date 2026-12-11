package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// A create never "succeeds" on another create's row: losing the derived id to a
// concurrent create in the same workspace is 409 bot_exists; losing it to
// another workspace re-derives the id. DB-gated.
func TestCreateBotIDRace(t *testing.T) {
	s, pg := knowledgeServer(t)
	wsA, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	wsB, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	name := "Race Shop " + wsA.ID[:8]
	held := bot.Slugify(name)
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: held, Name: name, SystemPrompt: "x"}, wsA.ID); err != nil {
		t.Fatal(err)
	}
	// Same workspace, id just taken by the same name: a duplicate, nothing written.
	if _, err := s.createBotInWorkspace(bot.BotConfig{ID: held, Name: name, SystemPrompt: "y"}, wsA.ID); !errors.Is(err, errBotDuplicate) {
		t.Fatalf("same-workspace id race = %v, want errBotDuplicate", err)
	}
	if got, _ := pg.GetInWorkspace(held, wsA.ID); got.SystemPrompt != "x" {
		t.Fatalf("the duplicate create overwrote the first bot: %+v", got)
	}
	// Another workspace lost the id race: it gets the next free id, its own bot.
	made, err := s.createBotInWorkspace(bot.BotConfig{ID: held, Name: name, SystemPrompt: "z"}, wsB.ID)
	if err != nil || made.ID == held || !strings.HasPrefix(made.ID, held) {
		t.Fatalf("cross-workspace id race = %+v, %v; want a fresh id", made, err)
	}
	if got, _ := pg.GetInWorkspace(held, wsA.ID); got.SystemPrompt != "x" {
		t.Fatalf("another workspace's create touched this bot: %+v", got)
	}
}

// Concurrent POST /api/bots with one name in one workspace: every 200 is its own
// new bot and every other answer is 409 bot_exists (never 200 x3, one bot).
func TestCreateBotConcurrentSameName(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	s.registry = reg
	h := modeRouter(s, owner)
	name := "Parallel Shop " + ws.ID[:8]
	const n = 4
	codes := make([]int, n)
	bodies := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := modeDo(t, h, http.MethodPost, "/api/bots", map[string]any{"name": name, "system_prompt": "x"})
			codes[i], bodies[i] = w.Code, w.Body.String()
		}(i)
	}
	wg.Wait()
	ok := 0
	for i := range codes {
		switch {
		case codes[i] == http.StatusOK:
			ok++
		case codes[i] == http.StatusConflict && strings.Contains(bodies[i], `"code":"`+codeBotExists+`"`):
		default:
			t.Errorf("create %d = %d %s", i, codes[i], bodies[i])
		}
	}
	bots, err := pg.ListByWorkspace(ws.ID, bot.VerticalNone)
	if err != nil {
		t.Fatal(err)
	}
	if ok == 0 || len(bots) != ok {
		t.Fatalf("%d creates answered 200 but the workspace has %d bots (codes %v)", ok, len(bots), codes)
	}
}

// graphIDStub answers every graph.facebook.com request with {"id": id} and
// counts them; other hosts are refused.
type graphIDStub struct {
	id    string
	calls int
	mu    sync.Mutex
}

func (g *graphIDStub) RoundTrip(r *http.Request) (*http.Response, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !strings.HasSuffix(r.URL.Host, "facebook.com") {
		return nil, errors.New("unexpected host " + r.URL.Host)
	}
	g.calls++
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(`{"id":"` + g.id + `"}`))}, nil
}

// Manual connect (security S1/S4): a pasted token must read the number at Meta
// before it is saved; a create with a number and no token is refused; a number
// held by another workspace's bot answers a generic message (no oracle).
func TestManualConnectVerifiesToken(t *testing.T) {
	s, pg := knowledgeServer(t)
	if err := bot.SetEncryptionKey(strings.Repeat("cd", 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bot.SetEncryptionKey("") })
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	s.registry = reg
	entitledWS := func() (string, http.Handler) {
		owner := randomTestUUID(t)
		ws, err := pg.GetOrCreateWorkspace(owner)
		if err != nil {
			t.Fatal(err)
		}
		if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
			t.Fatal(err)
		}
		return ws.ID, modeRouter(s, owner)
	}
	wsA, hA := entitledWS()
	pn := "77" + strings.ReplaceAll(wsA[:8], "-", "")
	stub := &graphIDStub{id: "someone-else"}
	old := http.DefaultTransport
	http.DefaultTransport = stub
	t.Cleanup(func() { http.DefaultTransport = old })

	body := func(name, token string) map[string]any {
		return map[string]any{"name": name, "system_prompt": "x", "phone_number_id": pn, "access_token": token}
	}
	if w := modeDo(t, hA, http.MethodPost, "/api/bots", body("No token "+wsA[:8], "")); w.Code != http.StatusBadRequest || stub.calls != 0 {
		t.Fatalf("create with a number and no token = %d %s (%d Meta calls)", w.Code, w.Body, stub.calls)
	}
	w := modeDo(t, hA, http.MethodPost, "/api/bots", body("Bad token "+wsA[:8], "tok-bad"))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "couldn't verify this number with WhatsApp") || stub.calls != 1 {
		t.Fatalf("token that can't read the number = %d %s (%d Meta calls)", w.Code, w.Body, stub.calls)
	}
	if bots, _ := pg.ListByWorkspace(wsA, bot.VerticalNone); len(bots) != 0 {
		t.Fatalf("an unverified connect saved a bot: %+v", bots)
	}
	stub.id = pn
	if w := modeDo(t, hA, http.MethodPost, "/api/bots", body("Good token "+wsA[:8], "tok-good")); w.Code != http.StatusOK {
		t.Fatalf("verified connect = %d %s", w.Code, w.Body)
	}

	_, hB := entitledWS()
	w = modeDo(t, hB, http.MethodPost, "/api/bots", body("Squatter "+wsA[:8], "tok-good"))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), bot.ErrNumberUnavailable.Error()) || strings.Contains(w.Body.String(), "already used") {
		t.Fatalf("number held by another workspace = %d %s, want the generic refusal", w.Code, w.Body)
	}
}

// Security A-M1: a number change on a bot with a STORED token and no pasted one
// must still prove control of the new number with that stored token. Meta
// refusing = 400 and the row untouched (no squatting an unbound number).
func TestNumberChangeWithStoredTokenIsVerified(t *testing.T) {
	s, pg := knowledgeServer(t)
	if err := bot.SetEncryptionKey(strings.Repeat("cd", 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bot.SetEncryptionKey("") })
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	s.registry = reg
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	id, pnOwn, pnVictim := "stored-tok-"+ws.ID[:8], "pnOwn"+ws.ID[:8], "pnVictim"+ws.ID[:8]
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: id, Name: "A", SystemPrompt: "x", PhoneNumberID: pnOwn, AccessToken: "own-token"}, ws.ID); err != nil {
		t.Fatal(err)
	}
	stub := &graphIDStub{id: "not-the-victim"} // Meta: the stored token can't read the victim number
	old := http.DefaultTransport
	http.DefaultTransport = stub
	t.Cleanup(func() { http.DefaultTransport = old })
	h := modeRouter(s, owner)

	w := modeDo(t, h, http.MethodPut, "/api/bots/"+id, map[string]any{"name": "A", "phone_number_id": pnVictim})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "couldn't verify this number with WhatsApp") || stub.calls != 1 {
		t.Fatalf("number change with stored token, Meta refusing = %d %s (%d Meta calls)", w.Code, w.Body, stub.calls)
	}
	if got, _ := pg.GetInWorkspace(id, ws.ID); got.PhoneNumberID != pnOwn {
		t.Fatalf("row changed after a refused number change: phone_number_id = %q", got.PhoneNumberID)
	}
	stub.id = pnVictim // the stored token does control it now
	if w := modeDo(t, h, http.MethodPut, "/api/bots/"+id, map[string]any{"name": "A", "phone_number_id": pnVictim}); w.Code != http.StatusOK {
		t.Fatalf("verified number change = %d %s", w.Code, w.Body)
	}
}
