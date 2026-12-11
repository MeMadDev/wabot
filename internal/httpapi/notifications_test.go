package httpapi

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/notify"
)

func TestDeviceLabel(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 (Linux; Android 14; SM-A146B) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36":                      "Android · Chrome",
		"Mozilla/5.0 (Linux; Android 13; SM-A146B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/23.0 Chrome/115.0 Mobile Safari/537.36":  "Android · Samsung Internet",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1": "iPhone · Safari",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36 Edg/120.0":                   "Windows · Edge",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:121.0) Gecko/20100101 Firefox/121.0":                                                    "Mac · Firefox",
		"": "Browser",
	}
	for ua, want := range cases {
		if got := deviceLabel(ua); got != want {
			t.Errorf("deviceLabel(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestValidSessionID(t *testing.T) {
	ok := []string{"a", "abc_DEF-123", strings.Repeat("a", 64), newSessionID()}
	bad := []string{"", strings.Repeat("a", 65), "has space", "web:x", "a/b", "ünï", "a\nb", "<script>"}
	for _, s := range ok {
		if !validSessionID(s) {
			t.Errorf("rejected %q", s)
		}
	}
	for _, s := range bad {
		if validSessionID(s) {
			t.Errorf("accepted %q", s)
		}
	}
}

// The public widget's session id becomes the chat id; an oversized or odd one
// is replaced by a server-made id, a valid one is kept.
func TestPublicChatCapsSessionID(t *testing.T) {
	b := liveBot()
	h := newE2E(t, &replyLLM{}, b)
	h.srv.registry.ByID(b.ID).PublicEnabled = true // the file store does not persist the flag
	for _, c := range []struct {
		in   string
		keep bool
	}{{"visitor_123-abc", true}, {strings.Repeat("x", 65), false}, {"web:../../etc", false}} {
		body, _ := json.Marshal(map[string]string{"text": "hi", "session": c.in})
		req := httptest.NewRequest(http.MethodPost, "/public/chat/"+b.ID, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("code %d: %s", rec.Code, rec.Body)
		}
		var out struct{ Session string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if c.keep && out.Session != c.in {
			t.Errorf("valid session %q replaced by %q", c.in, out.Session)
		}
		if !c.keep && (out.Session == c.in || !validSessionID(out.Session)) {
			t.Errorf("session %q kept or replaced by an invalid id %q", c.in, out.Session)
		}
	}
}

// m3: the public chat body is capped before decoding; a normal message still works.
func TestPublicChatBodyCapped(t *testing.T) {
	b := liveBot()
	h := newE2E(t, &replyLLM{}, b)
	h.srv.registry.ByID(b.ID).PublicEnabled = true
	for _, c := range []struct {
		text string
		code int
	}{{"hi", http.StatusOK}, {strings.Repeat("a", maxPublicChatBody), http.StatusRequestEntityTooLarge}} {
		body, _ := json.Marshal(map[string]string{"text": c.text})
		req := httptest.NewRequest(http.MethodPost, "/public/chat/"+b.ID, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.9:1234"
		rec := httptest.NewRecorder()
		h.router.ServeHTTP(rec, req)
		if rec.Code != c.code {
			t.Fatalf("%d-byte body: code %d, want %d: %s", len(body), rec.Code, c.code, rec.Body)
		}
	}
}

type notifyEnv struct {
	pg       *bot.PostgresStore
	st       *notify.PGStore
	s        *Server
	h        http.Handler
	az       adminAuthz
	admin    string
	tokA     string
	tokB     string
	wsA, wsB string
	userA    string
}

func tokenFor(t *testing.T, az adminAuthz, sub string, appMeta map[string]any) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"aud": "authenticated", "sub": sub, "email": sub[:8] + "@example.com",
		"exp": time.Now().Add(time.Hour).Unix(), "app_metadata": appMeta,
	})
	s, err := tok.SignedString(az.priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newNotifyEnv(t *testing.T) *notifyEnv {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: DB-gated notification route tests NOT RUN")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	e := &notifyEnv{pg: pg, st: notify.NewPGStore(pg.Pool()), az: newAdminAuthz(t)}
	e.userA = randomTestUUID(t)
	userB := randomTestUUID(t)
	for _, u := range []struct {
		user string
		ws   *string
	}{{e.userA, &e.wsA}, {userB, &e.wsB}} {
		w, err := pg.GetOrCreateWorkspace(u.user)
		if err != nil {
			t.Fatal(err)
		}
		*u.ws = w.ID
		id := w.ID
		t.Cleanup(func() { _, _ = pg.Pool().Exec(context.Background(), `delete from workspaces where id = $1::uuid`, id) })
	}
	e.s = &Server{store: pg, keyFunc: e.az.keyFunc, notifyStore: e.st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.h = e.s.Router()
	e.admin = tokenFor(t, e.az, randomTestUUID(t), map[string]any{"role": "admin"})
	e.tokA = tokenFor(t, e.az, e.userA, map[string]any{"role": "user"})
	e.tokB = tokenFor(t, e.az, userB, map[string]any{"role": "user"})
	return e
}

func (e *notifyEnv) do(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/120.0 Mobile Safari/537.36")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, code int, what string) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("%s: code %d, want %d: %s", what, rec.Code, code, rec.Body)
	}
}

// deviceBody is a PushSubscription.toJSON() with fresh valid keys; it also
// returns the p256dh value so a test can check it is never echoed.
func deviceBody(t *testing.T, endpoint string) (body, p256dh string) {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	p256dh = base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())
	return rawDeviceBody(endpoint, p256dh, base64.RawURLEncoding.EncodeToString(auth)), p256dh
}

func rawDeviceBody(endpoint, p256dh, auth string) string {
	b, _ := json.Marshal(map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": p256dh, "auth": auth}})
	return string(b)
}

func TestNotificationSettingsRoutes(t *testing.T) {
	e := newNotifyEnv(t)
	rec := e.do(t, e.tokA, http.MethodGet, "/api/notifications/settings", "")
	wantCode(t, rec, http.StatusOK, "get settings")
	var view struct {
		Enabled  bool
		Settings notify.Settings
		Devices  []json.RawMessage
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	if view.Enabled || !view.Settings.Waiting || view.Settings.EveryMessage || view.Devices == nil {
		t.Fatalf("defaults: %s", rec.Body)
	}

	rec = e.do(t, e.tokA, http.MethodPut, "/api/notifications/settings", `{"every_message":true,"quiet_start":60,"preview":"name_only"}`)
	wantCode(t, rec, http.StatusOK, "put settings")
	var st notify.Settings
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.EveryMessage || st.QuietStart != 60 || st.Preview != notify.PreviewNameOnly || !st.Order || st.QuietEnd != notify.DefaultQuietEnd {
		t.Fatalf("partial update: %s", rec.Body)
	}
	wantCode(t, e.do(t, e.tokA, http.MethodPut, "/api/notifications/settings", `{"preview":"everything"}`), http.StatusBadRequest, "bad preview")
	wantCode(t, e.do(t, e.tokA, http.MethodPut, "/api/notifications/settings", `{"quiet_end":1440}`), http.StatusBadRequest, "bad quiet_end")

	// Owner B's settings are untouched by A's write.
	rec = e.do(t, e.tokB, http.MethodGet, "/api/notifications/settings", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	if view.Settings.EveryMessage {
		t.Fatal("owner A's settings leaked into owner B's")
	}

	rec = e.do(t, e.tokA, http.MethodPut, "/api/notifications/settings", `{"reset":true}`)
	wantCode(t, rec, http.StatusOK, "reset")
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.EveryMessage || st.QuietStart != notify.DefaultQuietStart || st.Preview != notify.PreviewFull {
		t.Fatalf("reset did not restore defaults: %s", rec.Body)
	}
}

// S2b-4: one workspace can neither see nor delete another's devices, nor take
// over a device registered to another account.
func TestNotificationDevicesCrossWorkspace(t *testing.T) {
	e := newNotifyEnv(t)
	endpoint := "https://fcm.googleapis.com/fcm/send/dev-" + e.userA
	body, p256dh := deviceBody(t, endpoint)
	rec := e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", body)
	wantCode(t, rec, http.StatusCreated, "register A")
	if strings.Contains(rec.Body.String(), "fcm.googleapis.com") || strings.Contains(rec.Body.String(), p256dh) {
		t.Fatalf("endpoint or keys echoed back: %s", rec.Body)
	}
	var dev struct {
		ID          string `json:"id"`
		DeviceLabel string `json:"device_label"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dev)
	if dev.ID == "" || dev.DeviceLabel != "Android · Chrome" {
		t.Fatalf("device: %s", rec.Body)
	}

	evil, _ := deviceBody(t, "http://evil.example/x")
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", evil), http.StatusBadRequest, "non-allowlisted endpoint")
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", `{"endpoint":`), http.StatusBadRequest, "bad JSON")
	other, _ := deviceBody(t, endpoint)
	wantCode(t, e.do(t, e.tokB, http.MethodPost, "/api/notifications/devices", other), http.StatusConflict, "B takes A's endpoint")

	rec = e.do(t, e.tokB, http.MethodGet, "/api/notifications/settings", "")
	if strings.Contains(rec.Body.String(), dev.ID) {
		t.Fatalf("B sees A's device: %s", rec.Body)
	}
	wantCode(t, e.do(t, e.tokB, http.MethodDelete, "/api/notifications/devices/"+dev.ID, ""), http.StatusNotFound, "B deletes A's device")
	wantCode(t, e.do(t, e.tokB, http.MethodDelete, "/api/notifications/devices/not-a-uuid", ""), http.StatusNotFound, "malformed id")
	if !strings.Contains(e.do(t, e.tokA, http.MethodGet, "/api/notifications/settings", "").Body.String(), dev.ID) {
		t.Fatal("A's device disappeared after B's delete attempt")
	}
	wantCode(t, e.do(t, e.tokA, http.MethodDelete, "/api/notifications/devices/"+dev.ID, ""), http.StatusNoContent, "A deletes own")
	wantCode(t, e.do(t, e.tokA, http.MethodDelete, "/api/notifications/devices/"+dev.ID, ""), http.StatusNotFound, "delete twice")
}

func TestNotificationListAndRead(t *testing.T) {
	e := newNotifyEnv(t)
	ctx := context.Background()
	if _, _, err := e.st.InsertNotification(ctx, notify.Notification{WorkspaceID: e.wsA, UserID: e.userA,
		Event: notify.EventWaiting, Title: "Riya is waiting for a reply", Body: "is the red kurta in stock?", URL: "/"}); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Notifications []notify.Notification
		Unread        int
	}
	rec := e.do(t, e.tokB, http.MethodGet, "/api/notifications", "")
	wantCode(t, rec, http.StatusOK, "list B")
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Notifications) != 0 || list.Unread != 0 {
		t.Fatalf("B sees A's notifications: %s", rec.Body)
	}
	rec = e.do(t, e.tokA, http.MethodGet, "/api/notifications?limit=5", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Notifications) != 1 || list.Unread != 1 {
		t.Fatalf("A's list: %s", rec.Body)
	}
	wantCode(t, e.do(t, e.tokB, http.MethodPost, "/api/notifications/read", ""), http.StatusOK, "B read")
	rec = e.do(t, e.tokA, http.MethodGet, "/api/notifications", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Unread != 1 {
		t.Fatal("B's mark-read touched A's rows")
	}
	rec = e.do(t, e.tokA, http.MethodPost, "/api/notifications/read", "")
	wantCode(t, rec, http.StatusOK, "A read")
	if !strings.Contains(rec.Body.String(), `"marked":1`) {
		t.Fatalf("mark read: %s", rec.Body)
	}
}

// The bell's unread count skips test pings; POST /read with ids marks only the
// caller's named rows, bad ids are 400, and no body still marks everything.
func TestNotificationMarkReadByIDs(t *testing.T) {
	e := newNotifyEnv(t)
	ctx := context.Background()
	ownerB, err := e.st.WorkspaceOwner(ctx, e.wsB)
	if err != nil {
		t.Fatal(err)
	}
	insert := func(ws, user, event string) string {
		t.Helper()
		id, _, err := e.st.InsertNotification(ctx, notify.Notification{WorkspaceID: ws, UserID: user, Event: event, Title: event, URL: "/"})
		if err != nil || id == "" {
			t.Fatalf("insert %s: %q %v", event, id, err)
		}
		return id
	}
	a1 := insert(e.wsA, e.userA, notify.EventWaiting)
	insert(e.wsA, e.userA, notify.EventOrder)
	insert(e.wsA, e.userA, notify.EventTest)
	b1 := insert(e.wsB, ownerB, notify.EventWaiting)
	unread := func(tok string) int {
		t.Helper()
		var v struct{ Unread int }
		rec := e.do(t, tok, http.MethodGet, "/api/notifications", "")
		wantCode(t, rec, http.StatusOK, "list")
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		return v.Unread
	}
	if u := unread(e.tokA); u != 2 {
		t.Fatalf("unread = %d, want 2 (test ping excluded)", u)
	}
	for _, body := range []string{`{"ids":["not-a-uuid"]}`, `{"ids":[]}`, `{"ids":"x"}`, `{"id":["` + a1 + `"]}`, `{`,
		`{"ids":[` + strings.TrimSuffix(strings.Repeat(`"`+a1+`",`, notify.MaxMarkRead+1), ",") + `]}`} {
		wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/read", body), http.StatusBadRequest, body)
	}
	rec := e.do(t, e.tokA, http.MethodPost, "/api/notifications/read", `{"ids":["`+a1+`","`+b1+`"]}`)
	wantCode(t, rec, http.StatusOK, "read by ids")
	if !strings.Contains(rec.Body.String(), `"marked":1`) {
		t.Fatalf("read by ids: %s", rec.Body)
	}
	if u := unread(e.tokB); u != 1 {
		t.Fatalf("B unread = %d: A's request marked B's row", u)
	}
	if u := unread(e.tokA); u != 1 {
		t.Fatalf("A unread = %d, want 1 (only a1 marked)", u)
	}
	rec = e.do(t, e.tokA, http.MethodPost, "/api/notifications/read", `{}`)
	wantCode(t, rec, http.StatusOK, "mark all with {}")
	if !strings.Contains(rec.Body.String(), `"marked":2`) { // the order + the test ping
		t.Fatalf("mark all: %s", rec.Body)
	}
}

func testVAPID(t *testing.T) notify.Config {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := k.Bytes()
	pt, _ := k.PublicKey.Bytes()
	return notify.Config{Enabled: true, VAPIDPublicKey: base64.RawURLEncoding.EncodeToString(pt),
		VAPIDPrivateKey: base64.RawURLEncoding.EncodeToString(raw), VAPIDSubject: "mailto:test@example.com"}
}

// insertBrokenDevice stores a device whose keys the sender rejects before any
// network I/O (a row from before key validation): every push to it fails.
func (e *notifyEnv) insertBrokenDevice(t *testing.T) {
	t.Helper()
	if _, err := e.pg.Pool().Exec(context.Background(), `insert into push_subscriptions
		(workspace_id, user_id, channel, endpoint, p256dh, auth, device_label)
		values ($1::uuid, $2::uuid, 'webpush', $3, 'bad', 'bad', 'Android · Chrome')`,
		e.wsA, e.userA, "https://fcm.googleapis.com/fcm/send/broken-"+e.userA); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationTestPing(t *testing.T) {
	e := newNotifyEnv(t)
	// Switched off: 503, and it never spends the rate-limit budget.
	for i := 0; i < testPingsPerMin+2; i++ {
		wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/test", ""), http.StatusServiceUnavailable, "switched off")
	}

	n, err := notify.New(testVAPID(t), e.st, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.s.SetNotifications(n, e.st)
	rec := e.do(t, e.tokA, http.MethodGet, "/api/notifications/settings", "")
	if !strings.Contains(rec.Body.String(), `"enabled":true`) || !strings.Contains(rec.Body.String(), n.PublicKey()) {
		t.Fatalf("settings view when on: %s", rec.Body)
	}
	// Ping 1: no device.
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/test", ""), http.StatusUnprocessableEntity, "no device")
	// Ping 2 (D3): the only device refuses it: 422 with a clear message, not 200 {sent:0}.
	e.insertBrokenDevice(t)
	rec = e.do(t, e.tokA, http.MethodPost, "/api/notifications/test", "")
	wantCode(t, rec, http.StatusUnprocessableEntity, "every device failed")
	if !strings.Contains(rec.Body.String(), "stopped receiving notifications") {
		t.Fatalf("all-failed message: %s", rec.Body)
	}
	// Ping 3: the broken device was disabled by ping 2: no device again.
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/test", ""), http.StatusUnprocessableEntity, "device disabled")
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/test", ""), http.StatusTooManyRequests, "4th ping in a minute")
	// D2: no ping reached a device, so the bell has no "Notifications are on" row.
	list, err := e.st.ListNotifications(context.Background(), e.wsA, e.userA, 10)
	if err != nil || len(list) != 0 {
		t.Fatalf("bell rows after failed pings = %+v, %v", list, err)
	}
}

// M1: device registration is rate-limited per workspace and refuses keys that
// are not a P-256 point + 16-byte auth secret.
func TestNotificationDeviceValidationAndRateLimit(t *testing.T) {
	e := newNotifyEnv(t)
	_, goodKey := deviceBody(t, "x")
	for name, body := range map[string]string{
		"bad point": rawDeviceBody("https://fcm.googleapis.com/fcm/send/v1-"+e.userA, "a2V5QQ", "YXV0aHNlY3JldGF1dGgxMg"),
		"bad auth":  rawDeviceBody("https://fcm.googleapis.com/fcm/send/v2-"+e.userA, goodKey, "YXV0aA"),
	} {
		wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", body), http.StatusBadRequest, name)
	}
	for i := 2; i < devicesPerMin; i++ {
		body, _ := deviceBody(t, fmt.Sprintf("https://fcm.googleapis.com/fcm/send/rl%d-%s", i, e.userA))
		wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", body), http.StatusCreated, "register under limit")
	}
	body, _ := deviceBody(t, "https://fcm.googleapis.com/fcm/send/over-"+e.userA)
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", body), http.StatusTooManyRequests, "over the per-workspace limit")
	wantCode(t, e.do(t, e.tokB, http.MethodPost, "/api/notifications/devices", body), http.StatusCreated, "limit is per workspace")
}

func TestAdminNotificationRoutes(t *testing.T) {
	e := newNotifyEnv(t)
	ctx := context.Background()
	base := "/api/admin/workspaces/" + e.wsA + "/notifications"
	for _, rt := range []struct{ method, path string }{
		{http.MethodGet, base}, {http.MethodDelete, base + "/devices"}, {http.MethodPost, base + "/test"},
	} {
		wantCode(t, e.do(t, e.tokA, rt.method, rt.path, ""), http.StatusForbidden, "owner on "+rt.method+" "+rt.path)
	}
	wantCode(t, e.do(t, e.admin, http.MethodGet, "/api/admin/workspaces/"+randomTestUUID(t)+"/notifications", ""), http.StatusNotFound, "unknown workspace")
	wantCode(t, e.do(t, e.admin, http.MethodGet, "/api/admin/workspaces/not-a-uuid/notifications", ""), http.StatusNotFound, "malformed workspace")

	devBody, p256dh := deviceBody(t, "https://fcm.googleapis.com/fcm/send/adm-"+e.userA)
	wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", devBody), http.StatusCreated, "register")
	if _, _, err := e.st.InsertNotification(ctx, notify.Notification{WorkspaceID: e.wsA, UserID: e.userA,
		Event: notify.EventOrder, BotID: "", WaID: "919811112222", Title: "New order from Riya", Body: "2 red kurtas size M", URL: "/"}); err != nil {
		t.Fatal(err)
	}
	rec := e.do(t, e.admin, http.MethodGet, base, "")
	wantCode(t, rec, http.StatusOK, "admin get")
	body := rec.Body.String()
	for _, secret := range []string{"Riya", "red kurtas", "919811112222", "fcm.googleapis.com", p256dh} {
		if strings.Contains(body, secret) {
			t.Errorf("admin view leaks %q: %s", secret, body)
		}
	}
	var view adminNotifyView
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	if view.Enabled || len(view.Devices) != 1 || len(view.Recent) != 1 || view.Counts[notify.EventOrder] != 1 || view.Unread != 1 {
		t.Fatalf("admin view: %s", body)
	}
	var audit bytes.Buffer
	e.s.log = slog.New(slog.NewTextHandler(&audit, nil))
	wantCode(t, e.do(t, e.admin, http.MethodPost, base+"/test", ""), http.StatusServiceUnavailable, "admin test when off")
	if line := audit.String(); !strings.Contains(line, `msg="admin sent test notification"`) ||
		!strings.Contains(line, "workspace="+e.wsA) || !strings.Contains(line, "admin=") {
		t.Fatalf("admin test ping not audit-logged: %q", line)
	}

	rec = e.do(t, e.admin, http.MethodDelete, base+"/devices", "")
	wantCode(t, rec, http.StatusOK, "admin remove all")
	if !strings.Contains(rec.Body.String(), `"removed":1`) {
		t.Fatalf("remove all: %s", rec.Body)
	}
	if subs, _ := e.st.ListSubscriptions(ctx, e.wsA); len(subs) != 0 {
		t.Fatalf("devices left after remove all: %d", len(subs))
	}
}

// DELETE /api/notifications/devices removes the caller's devices only: another
// user's device in the same workspace and another workspace's device stay.
func TestNotificationRemoveAllDevices(t *testing.T) {
	e := newNotifyEnv(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		b, _ := deviceBody(t, fmt.Sprintf("https://fcm.googleapis.com/fcm/send/all-%d-%s", i, e.userA))
		wantCode(t, e.do(t, e.tokA, http.MethodPost, "/api/notifications/devices", b), http.StatusCreated, "register A")
	}
	bBody, _ := deviceBody(t, "https://fcm.googleapis.com/fcm/send/all-b-"+e.userA)
	wantCode(t, e.do(t, e.tokB, http.MethodPost, "/api/notifications/devices", bBody), http.StatusCreated, "register B")
	if _, err := e.pg.Pool().Exec(ctx, `insert into push_subscriptions (workspace_id, user_id, endpoint, p256dh, auth)
		values ($1::uuid, $2::uuid, $3, 'k', 'a')`, e.wsA, randomTestUUID(t), "https://fcm.googleapis.com/fcm/send/all-other-"+e.userA); err != nil {
		t.Fatal(err)
	}

	rec := e.do(t, e.tokA, http.MethodDelete, "/api/notifications/devices", "")
	wantCode(t, rec, http.StatusOK, "remove all")
	if strings.TrimSpace(rec.Body.String()) != `{"removed":2}` {
		t.Fatalf("remove all body: %s", rec.Body)
	}
	if subs, _ := e.st.ListSubscriptions(ctx, e.wsA); len(subs) != 1 || subs[0].UserID == e.userA {
		t.Fatalf("workspace A after remove all: %+v (want only the other user's device)", subs)
	}
	if subs, _ := e.st.ListSubscriptions(ctx, e.wsB); len(subs) != 1 {
		t.Fatalf("workspace B lost its device: %+v", subs)
	}
	rec = e.do(t, e.tokA, http.MethodDelete, "/api/notifications/devices", "")
	wantCode(t, rec, http.StatusOK, "remove all twice")
	if strings.TrimSpace(rec.Body.String()) != `{"removed":0}` {
		t.Fatalf("second remove all body: %s", rec.Body)
	}
	wantCode(t, e.do(t, "", http.MethodDelete, "/api/notifications/devices", ""), http.StatusUnauthorized, "no token")
}

func TestNotificationRemoveAllDevicesNoStore(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := context.WithValue(context.Background(), ctxKeyWorkspace, "00000000-0000-4000-8000-0000000000aa")
	ctx = context.WithValue(ctx, ctxKeyOwner, "00000000-0000-4000-8000-0000000000bb")
	rec := httptest.NewRecorder()
	s.deleteAllNotificationDevices(rec, httptest.NewRequest(http.MethodDelete, "/api/notifications/devices", nil).WithContext(ctx))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no Postgres = %d, want 503", rec.Code)
	}
}
