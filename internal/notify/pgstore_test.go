package notify

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/notify/webpush"
)

// pgStore opens the test database (DATABASE_URL, never production) and
// migrates it the way the server does (bot.PostgresStore.Migrate: files already
// recorded in schema_migrations are skipped). Re-running every file would fail
// on a database other packages' tests have already filled (e.g. 0001's
// categories index after 0063 allowed a name per mode).
func pgStore(t *testing.T) (*PGStore, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: DB-gated store test NOT RUN")
	}
	ctx := context.Background()
	migrator, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	err = migrator.Migrate(ctx)
	migrator.Close()
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NewPGStore(pool), pool
}

func uuidv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// testKeys returns a fresh, valid subscription key pair (base64url).
func testKeys() (p256dh, auth string) {
	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	a := make([]byte, 16)
	_, _ = rand.Read(a)
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(a)
}

// seedWorkspace creates a workspace (and one bot) owned by a fresh user.
func seedWorkspace(t *testing.T, pool *pgxpool.Pool) (ws, owner, bot string) {
	t.Helper()
	ctx := context.Background()
	owner = uuidv4()
	if err := pool.QueryRow(ctx, `insert into workspaces (owner_id, name) values ($1::uuid, 'notify test') returning id::text`, owner).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	bot = "notify-test-" + owner[:8]
	if _, err := pool.Exec(ctx, `insert into bots (id, name, workspace_id) values ($1, 'Notify test', $2::uuid)`, bot, ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from workspaces where id = $1::uuid`, ws) })
	return ws, owner, bot
}

func TestPGSettings(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, _ := seedWorkspace(t, pool)
	ws2, _, _ := seedWorkspace(t, pool)

	got, err := s.GetSettings(ctx, owner)
	if err != nil || !got.Waiting || got.EveryMessage || got.QuietStart != DefaultQuietStart || got.Preview != PreviewFull {
		t.Fatalf("absent row = defaults: %+v %v", got, err)
	}
	if ow, err := s.WorkspaceOwner(ctx, ws); err != nil || ow != owner {
		t.Fatalf("WorkspaceOwner = %q %v", ow, err)
	}
	want := DefaultSettings()
	want.UserID, want.WorkspaceID = owner, ws
	want.Order, want.EveryMessage, want.Preview, want.QuietStart, want.QuietEnd = false, true, PreviewNameOnly, 23*60, 7*60
	if err := s.PutSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetSettings(ctx, owner)
	if got.Order || !got.EveryMessage || got.Preview != PreviewNameOnly || got.QuietStart != 1380 || got.QuietEnd != 420 || got.WorkspaceID != ws {
		t.Fatalf("round trip = %+v", got)
	}
	// Another workspace may not overwrite this owner's row.
	hijack := want
	hijack.WorkspaceID = ws2
	if err := s.PutSettings(ctx, hijack); !errors.Is(err, ErrWorkspaceMismatch) {
		t.Fatalf("cross-workspace put err = %v", err)
	}
	// A user may not write settings against a workspace they do not own.
	stranger := DefaultSettings()
	stranger.UserID, stranger.WorkspaceID = uuidv4(), ws
	if err := s.PutSettings(ctx, stranger); !errors.Is(err, ErrWorkspaceMismatch) {
		t.Fatalf("non-owner put err = %v", err)
	}
	if got, _ := s.GetSettings(ctx, stranger.UserID); got.WorkspaceID != "" {
		t.Fatalf("non-owner row written: %+v", got)
	}
	bad := want
	bad.Preview = "all"
	if err := s.PutSettings(ctx, bad); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("invalid put err = %v", err)
	}
	if err := s.ResetSettings(ctx, ws, owner); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetSettings(ctx, owner); !got.Order || got.EveryMessage {
		t.Fatalf("reset = %+v", got)
	}
}

func TestPGSubscriptions(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, _ := seedWorkspace(t, pool)
	ws2, owner2, _ := seedWorkspace(t, pool)
	ep := "https://fcm.googleapis.com/fcm/send/" + uuidv4()
	k1, a1 := testKeys()
	k2, a2 := testKeys()
	kx, ax := testKeys()

	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: "https://evil.example/x", P256dh: k1, Auth: a1}); !errors.Is(err, webpush.ErrEndpointNotAllowed) {
		t.Fatalf("off-list endpoint err = %v", err)
	}
	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws2, UserID: owner, Endpoint: ep, P256dh: k1, Auth: a1}); !errors.Is(err, ErrWorkspaceMismatch) {
		t.Fatalf("subscription into a workspace the user does not own err = %v", err)
	}
	sub, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: ep, P256dh: k1, Auth: a1, DeviceLabel: "Android · Chrome"})
	if err != nil || sub.ID == "" || sub.Channel != ChannelWebPush {
		t.Fatalf("save = %+v %v", sub, err)
	}
	// Failures: two soft, then gone.
	for i, gone := range []bool{false, false} {
		if d, err := s.MarkSendFailure(ctx, sub.ID, gone); err != nil || d {
			t.Fatalf("failure %d: disabled=%v err=%v", i, d, err)
		}
	}
	if err := s.MarkSendSuccess(ctx, sub.ID); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.MarkSendFailure(ctx, sub.ID, true); !d {
		t.Fatal("410 must disable")
	}
	if live, _ := s.LiveSubscriptions(ctx, owner); len(live) != 0 {
		t.Fatalf("disabled device still live: %+v", live)
	}
	if _, err := s.LiveSubscriptions(ctx, "bad"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad user id err = %v", err)
	}
	// Re-subscribing the same endpoint re-enables it.
	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: ep, P256dh: k2, Auth: a2}); err != nil {
		t.Fatal(err)
	}
	live, _ := s.LiveSubscriptions(ctx, owner)
	if len(live) != 1 || live[0].FailCount != 0 || live[0].P256dh != k2 || live[0].LastSuccessAt == nil {
		t.Fatalf("re-subscribe = %+v", live)
	}
	// Three soft failures disable.
	for i := 0; i < MaxFailures; i++ {
		_, _ = s.MarkSendFailure(ctx, sub.ID, false)
	}
	if live, _ = s.LiveSubscriptions(ctx, owner); len(live) != 0 {
		t.Fatal("3 failures must disable")
	}
	// Another owner without the keys cannot take the endpoint.
	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws2, UserID: owner2, Endpoint: ep, P256dh: kx, Auth: ax}); !errors.Is(err, ErrEndpointTaken) {
		t.Fatalf("takeover without keys err = %v", err)
	}
	// Same browser, other account (same keys): the device moves.
	moved, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws2, UserID: owner2, Endpoint: ep, P256dh: k2, Auth: a2})
	if err != nil || moved.ID != sub.ID {
		t.Fatalf("move = %+v %v", moved, err)
	}
	if l, _ := s.ListSubscriptions(ctx, ws); len(l) != 0 {
		t.Fatalf("old workspace still lists the device: %+v", l)
	}
	if l, _ := s.LiveSubscriptions(ctx, owner2); len(l) != 1 {
		t.Fatal("moved device should be live for the new owner")
	}
	// Workspace-scoped delete.
	if err := s.DeleteSubscription(ctx, ws, sub.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace delete err = %v", err)
	}
	if err := s.DeleteSubscription(ctx, ws2, "not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad id err = %v", err)
	}
	_, _ = s.SaveSubscription(ctx, Subscription{WorkspaceID: ws2, UserID: owner2, Endpoint: ep + "b", P256dh: kx, Auth: ax})
	if n, err := s.DeleteAllSubscriptions(ctx, ws2); err != nil || n != 2 {
		t.Fatalf("delete all = %d %v", n, err)
	}
}

func TestPGNotifications(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, bot := seedWorkspace(t, pool)

	id, ok, err := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: owner, Event: EventOrder,
		BotID: bot, WaID: "919800000001", Title: "New order from Riya", Body: "2 kg", URL: ChatURL(bot, "919800000001")})
	if err != nil || !ok || id == "" {
		t.Fatalf("insert = %q %v %v", id, ok, err)
	}
	if err := s.SetDelivery(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	// bot_stopped: once per IST day; wa_id empty becomes NULL.
	_, ok1, err1 := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: owner, Event: EventBotStopped, BotID: bot, Title: "stopped", URL: "/billing"})
	_, ok2, err2 := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: owner, Event: EventBotStopped, BotID: bot, Title: "stopped", URL: "/billing"})
	if err1 != nil || err2 != nil || !ok1 || ok2 {
		t.Fatalf("bot_stopped dedupe: %v %v %v %v", ok1, err1, ok2, err2)
	}
	q1, _, _ := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: owner, Event: EventWaiting, BotID: bot, WaID: "919800000002", Title: "Waiting", SuppressedReason: ReasonQuiet})
	q2, _, _ := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: owner, Event: EventHotLead, BotID: bot, WaID: "919800000003", Title: "Hot", SuppressedReason: ReasonQuiet})
	pend, err := s.QuietPending(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	mine := 0
	for _, p := range pend {
		if p.WorkspaceID == ws {
			mine++
		}
	}
	if mine != 2 {
		t.Fatalf("quiet pending = %d", mine)
	}
	sum := Notification{WorkspaceID: ws, UserID: owner, Event: EventSummary, Title: "While you were away: 2 notifications", URL: "/"}
	// A bad fold id aborts the whole transaction: no summary row, nothing folded.
	if _, err := s.InsertSummary(ctx, sum, []string{q1, "not-a-uuid"}); err == nil {
		t.Fatal("bad fold must fail")
	}
	if l, _ := s.ListNotifications(ctx, ws, owner, 10); len(l) != 4 {
		t.Fatalf("rolled-back summary changed rows: %d", len(l))
	}
	if _, err := s.InsertSummary(ctx, sum, []string{q1, q2}); err != nil {
		t.Fatal(err)
	}
	pend, _ = s.QuietPending(ctx, time.Now().Add(-time.Hour))
	for _, p := range pend {
		if p.WorkspaceID == ws {
			t.Fatal("folded rows still pending")
		}
	}
	list, err := s.ListNotifications(ctx, ws, owner, 10)
	if err != nil || len(list) != 5 {
		t.Fatalf("list = %d %v", len(list), err)
	}
	if other, _ := s.ListNotifications(ctx, uuidv4(), owner, 10); len(other) != 0 {
		t.Fatal("list must be workspace-scoped")
	}
	if n, _ := s.UnreadCount(ctx, ws, owner); n != 5 {
		t.Fatalf("unread = %d", n)
	}
	if n, _ := s.MarkAllRead(ctx, ws, owner); n != 5 {
		t.Fatalf("mark read = %d", n)
	}
	if _, _, err := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: owner, Event: EventTest, Title: "t", URL: "https://evil.example"}); err == nil {
		t.Fatal("absolute url must be refused by the schema")
	}
	if _, err := pool.Exec(ctx, `update notifications set created_at = now() - interval '31 days' where id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if d, err := s.DeleteOlderThan(ctx, time.Now().Add(-Retention)); err != nil || d < 1 {
		t.Fatalf("retention = %d %v", d, err)
	}
}

// End to end over the real store: the worker writes the row, pushes once, and
// a 410 disables the device in Postgres.
func TestPGNotifierGoneDisables(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, bot := seedWorkspace(t, pool)
	ep := "https://fcm.googleapis.com/fcm/send/" + uuidv4()
	k, a := testKeys()
	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: ep, P256dh: k, Auth: a}); err != nil {
		t.Fatal(err)
	}
	p := &fakePusher{err: map[string]error{ep: webpush.ErrGone}}
	n := newNotifier(s, p, nil, nil)
	n.now = func() time.Time { return ist(11, 0) }
	n.Handle(ctx, Event{BotID: bot, WorkspaceID: ws, WaID: "919800000009", Kind: "order", Source: SourceWhatsApp})
	if live, _ := s.LiveSubscriptions(ctx, owner); len(live) != 0 {
		t.Fatal("410 did not disable the device")
	}
	list, _ := s.ListNotifications(ctx, ws, owner, 5)
	if len(list) != 1 || list[0].Event != EventOrder || list[0].SuppressedReason != ReasonFailed {
		t.Fatalf("row = %+v", list)
	}
}

// M1: malformed keys are refused at registration, and an owner keeps at most
// MaxDevices devices: disabled ones are evicted first, then the oldest, never
// the one just saved.
func TestPGDeviceKeysAndCap(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, _ := seedWorkspace(t, pool)
	base := "https://fcm.googleapis.com/fcm/send/cap-" + uuidv4() + "-"
	k, a := testKeys()
	for name, keys := range map[string][2]string{"bad point": {"a2V5QQ", a}, "bad auth": {k, "YXV0aA"}, "empty": {"", ""}} {
		if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: base + "bad", P256dh: keys[0], Auth: keys[1]}); !errors.Is(err, webpush.ErrBadKeys) {
			t.Fatalf("%s: err = %v, want ErrBadKeys", name, err)
		}
	}
	var ids []string
	for i := 0; i < MaxDevices; i++ {
		k, a := testKeys()
		sub, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: fmt.Sprintf("%s%d", base, i), P256dh: k, Auth: a})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sub.ID)
		// Distinct created_at so "oldest" is well defined.
		if _, err := pool.Exec(ctx, `update push_subscriptions set created_at = now() - make_interval(mins => $2) where id = $1::uuid`, sub.ID, 100-i); err != nil {
			t.Fatal(err)
		}
	}
	// Device 5 is disabled: it goes before the oldest live one.
	if _, err := s.MarkSendFailure(ctx, ids[5], true); err != nil {
		t.Fatal(err)
	}
	k, a = testKeys()
	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: base + "11th", P256dh: k, Auth: a}); err != nil {
		t.Fatal(err)
	}
	all, _ := s.ListSubscriptions(ctx, ws)
	has := func(id string) bool {
		for _, x := range all {
			if x.ID == id {
				return true
			}
		}
		return false
	}
	if len(all) != MaxDevices || has(ids[5]) || !has(ids[0]) {
		t.Fatalf("after 11th: %d devices, disabled kept=%v oldest kept=%v", len(all), has(ids[5]), has(ids[0]))
	}
	k, a = testKeys()
	if _, err := s.SaveSubscription(ctx, Subscription{WorkspaceID: ws, UserID: owner, Endpoint: base + "12th", P256dh: k, Auth: a}); err != nil {
		t.Fatal(err)
	}
	all, _ = s.ListSubscriptions(ctx, ws)
	if len(all) != MaxDevices || has(ids[0]) || !has(ids[1]) {
		t.Fatalf("after 12th: %d devices, oldest kept=%v", len(all), has(ids[0]))
	}
	live, _ := s.LiveSubscriptions(ctx, owner)
	if len(live) != MaxDevices {
		t.Fatalf("live = %d", len(live))
	}
}

// The bell badge skips test pings, and a per-id mark-read touches only the
// caller's named rows: another workspace's id in the list marks nothing.
func TestPGUnreadAndMarkRead(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, _ := seedWorkspace(t, pool)
	wsB, ownerB, _ := seedWorkspace(t, pool)
	insert := func(ws, user, event string) string {
		t.Helper()
		id, ok, err := s.InsertNotification(ctx, Notification{WorkspaceID: ws, UserID: user, Event: event, Title: event, URL: "/"})
		if err != nil || !ok {
			t.Fatalf("insert %s: %v %v", event, ok, err)
		}
		return id
	}
	waiting, order := insert(ws, owner, EventWaiting), insert(ws, owner, EventOrder)
	insert(ws, owner, EventTest)
	other := insert(wsB, ownerB, EventWaiting)

	if n, err := s.UnreadCount(ctx, ws, owner); err != nil || n != 2 {
		t.Fatalf("unread = %d %v, want 2 (test ping excluded)", n, err)
	}
	if n, err := s.MarkRead(ctx, ws, owner, []string{waiting, other}); err != nil || n != 1 {
		t.Fatalf("mark read = %d %v, want 1", n, err)
	}
	if n, _ := s.UnreadCount(ctx, wsB, ownerB); n != 1 {
		t.Fatalf("other workspace unread = %d, want 1: its row was marked", n)
	}
	if n, _ := s.UnreadCount(ctx, ws, owner); n != 1 {
		t.Fatalf("unread after per-id read = %d, want 1 (order untouched)", n)
	}
	// Right workspace, wrong user: nothing.
	if n, err := s.MarkRead(ctx, ws, ownerB, []string{order}); err != nil || n != 0 {
		t.Fatalf("wrong user marked %d %v", n, err)
	}
	// Same user, a row filed under another workspace: nothing.
	sameUserOtherWS := insert(wsB, owner, EventWaiting)
	if n, err := s.MarkRead(ctx, ws, owner, []string{sameUserOtherWS}); err != nil || n != 0 {
		t.Fatalf("other workspace's row marked %d %v", n, err)
	}
	tooMany := make([]string, MaxMarkRead+1)
	for i := range tooMany {
		tooMany[i] = uuidv4()
	}
	for name, bad := range map[string][]string{"empty": {}, "malformed": {order, "not-a-uuid"}, "too many": tooMany} {
		if _, err := s.MarkRead(ctx, ws, owner, bad); !errors.Is(err, ErrInvalidIDs) {
			t.Fatalf("%s: err = %v, want ErrInvalidIDs", name, err)
		}
	}
	if n, _ := s.UnreadCount(ctx, ws, owner); n != 1 {
		t.Fatalf("rejected calls changed rows: unread = %d", n)
	}
}

// An owner's "remove all" takes only their own devices in that workspace; each
// other row differs from the caller on exactly one key.
func TestPGDeleteOwnerSubscriptions(t *testing.T) {
	s, pool := pgStore(t)
	ctx := context.Background()
	ws, owner, _ := seedWorkspace(t, pool)
	ws2, _, _ := seedWorkspace(t, pool)
	stranger := uuidv4()
	insert := func(ws, user, tag string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `insert into push_subscriptions (workspace_id, user_id, endpoint, p256dh, auth)
			values ($1::uuid, $2::uuid, $3, 'k', 'a')`, ws, user, "https://fcm.googleapis.com/fcm/send/"+tag+"-"+uuidv4()); err != nil {
			t.Fatal(err)
		}
	}
	insert(ws, owner, "mine")
	insert(ws, owner, "mine")
	insert(ws, stranger, "same-ws-other-user")
	insert(ws2, owner, "same-user-other-ws")

	if n, err := s.DeleteOwnerSubscriptions(ctx, ws, owner); err != nil || n != 2 {
		t.Fatalf("delete owner = %d %v, want 2", n, err)
	}
	var left []string
	rows, _ := pool.Query(ctx, `select workspace_id::text || '/' || user_id::text from push_subscriptions
		where workspace_id in ($1::uuid, $2::uuid) order by 1`, ws, ws2)
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		left = append(left, k)
	}
	rows.Close()
	want := map[string]bool{ws + "/" + stranger: true, ws2 + "/" + owner: true}
	if len(left) != 2 || !want[left[0]] || !want[left[1]] {
		t.Fatalf("rows left = %v, want the other user's and the other workspace's", left)
	}
	if n, err := s.DeleteOwnerSubscriptions(ctx, ws, owner); err != nil || n != 0 {
		t.Fatalf("second delete = %d %v, want 0", n, err)
	}
	if _, err := s.DeleteOwnerSubscriptions(ctx, ws, "not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad user id err = %v", err)
	}
}
