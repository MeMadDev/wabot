package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/memaddev/wabot/internal/notify/webpush"
	"github.com/memaddev/wabot/internal/safego"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Tunables for the worker.
const (
	queueSize        = 256
	tickInterval     = time.Minute
	sweepWindow      = 24 * time.Hour // boot sweep / summary bound
	settingsCacheTTL = time.Minute
	ownerCacheTTL    = 10 * time.Minute // workspaces have one owner; it rarely changes
	eventTimeout     = 30 * time.Second
	retentionEvery   = time.Hour
	// sendTimeout bounds one event's whole fan-out (every device together);
	// sendParallel is how many devices are pushed at once.
	sendTimeout  = 15 * time.Second
	sendParallel = 4
)

// Config is the notifier's configuration. S2b fills it from internal/config
// (env NOTIFY_ENABLED, VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY, VAPID_SUBJECT).
type Config struct {
	Enabled         bool
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string
}

// ErrNotConfigured is returned by New when notifications are enabled but the
// VAPID keys are missing or invalid.
var ErrNotConfigured = errors.New("notify: VAPID keys missing or invalid")

// Pusher sends one encrypted push (webpush.Sender in production).
type Pusher interface {
	Send(ctx context.Context, sub webpush.Subscription, payload []byte, urgency string) error
}

// Resolver answers the two lookups the worker cannot do from its own tables.
// S2b implements it over the bot registry and the customer profile store.
type Resolver interface {
	// BotWorkspace returns the bot's workspace id, "" for an unknown bot. It
	// is called from Enqueue on the reply path, so it must be an in-memory
	// lookup (the bot registry), never a DB query.
	BotWorkspace(botID string) string
	// CustomerName returns the customer's display name, "" if unknown.
	CustomerName(ctx context.Context, workspaceID, waID string) string
}

// Notifier is the queue + worker. A nil *Notifier is valid and does nothing,
// so callers can wire it unconditionally.
type Notifier struct {
	store     Store
	push      Pusher
	resolve   Resolver
	log       *slog.Logger
	throttle  *Throttle
	queue     chan Event
	now       func() time.Time
	publicKey string
	sendWait  time.Duration // sendTimeout; tests shorten it

	mu            sync.Mutex
	settings      map[string]cachedSettings
	owners        map[string]cachedOwner
	stoppedDay    map[string]string // workspace -> IST day its bot_stopped row exists
	lastRetention time.Time
}

type cachedOwner struct {
	userID string
	at     time.Time
}

type cachedSettings struct {
	s  Settings
	at time.Time
}

// New builds the notifier. With cfg.Enabled false it returns (nil, nil): every
// method is then a no-op (the NOTIFY_ENABLED kill switch).
func New(cfg Config, store Store, resolve Resolver, log *slog.Logger) (*Notifier, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	v, err := webpush.ParseVAPID(cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	n := newNotifier(store, webpush.NewSender(v), resolve, log)
	n.publicKey = v.PublicKey()
	return n, nil
}

func newNotifier(store Store, push Pusher, resolve Resolver, log *slog.Logger) *Notifier {
	if log == nil {
		log = slog.Default()
	}
	return &Notifier{
		store: store, push: push, resolve: resolve, log: log,
		throttle:   NewThrottle(),
		queue:      make(chan Event, queueSize),
		now:        time.Now,
		sendWait:   sendTimeout,
		settings:   map[string]cachedSettings{},
		owners:     map[string]cachedOwner{},
		stoppedDay: map[string]string{},
	}
}

// PublicKey is the VAPID application server key ("" when disabled).
func (n *Notifier) PublicKey() string {
	if n == nil {
		return ""
	}
	return n.publicKey
}

// Enqueue hands an event to the worker without blocking. It reports false when
// the event was dropped (disabled, never-notify source, "every message" known
// to be off, or the queue is full). Safe to call from the reply path: it only
// reads in-memory caches, so every-message traffic cannot crowd out orders.
func (n *Notifier) Enqueue(e Event) bool {
	if n == nil {
		return false
	}
	key := Classify(e)
	if key == "" || (key == EventEveryMessage && n.cachedOff(e)) ||
		(key == EventBotStopped && n.stoppedToday(n.workspaceOf(e))) {
		return false
	}
	select {
	case n.queue <- e:
		return true
	default:
		n.log.Warn("notify: queue full, event dropped", "bot", e.BotID)
		return false
	}
}

// cachedOff reports whether fresh cached settings say the owner turned this
// event's key off. A cold cache answers false; the worker then fills it.
func (n *Notifier) cachedOff(e Event) bool {
	ws := n.workspaceOf(e)
	now := n.now()
	n.mu.Lock()
	defer n.mu.Unlock()
	o, ok := n.owners[ws]
	if !ok || now.Sub(o.at) >= ownerCacheTTL {
		return false
	}
	c, ok := n.settings[o.userID]
	return ok && now.Sub(c.at) < settingsCacheTTL && !c.s.Wants(Classify(e))
}

// workspaceOf is the event's workspace: its own, else the bot's (in memory).
func (n *Notifier) workspaceOf(e Event) string {
	if e.WorkspaceID == "" && n.resolve != nil {
		return n.resolve.BotWorkspace(e.BotID)
	}
	return e.WorkspaceID
}

// istDay is the shop-clock day bot_stopped is deduped on (as the table's index).
func (n *Notifier) istDay() string {
	return n.now().In(scheduler.IST).Format(time.DateOnly)
}

// stoppedToday reports whether this workspace's bot_stopped row for today is
// already written, so a stopped bot does not cost one insert per customer message.
func (n *Notifier) stoppedToday(ws string) bool {
	day := n.istDay()
	n.mu.Lock()
	defer n.mu.Unlock()
	return ws != "" && n.stoppedDay[ws] == day
}

func (n *Notifier) markStopped(ws string) {
	day := n.istDay()
	n.mu.Lock()
	defer n.mu.Unlock()
	for k, d := range n.stoppedDay {
		if d != day {
			delete(n.stoppedDay, k)
		}
	}
	n.stoppedDay[ws] = day
}

// ownerOf is WorkspaceOwner behind a cache.
func (n *Notifier) ownerOf(ctx context.Context, ws string) (string, error) {
	now := n.now()
	n.mu.Lock()
	o, ok := n.owners[ws]
	n.mu.Unlock()
	if ok && now.Sub(o.at) < ownerCacheTTL {
		return o.userID, nil
	}
	user, err := n.store.WorkspaceOwner(ctx, ws)
	if err != nil {
		return "", err
	}
	n.mu.Lock()
	n.owners[ws] = cachedOwner{userID: user, at: now}
	n.mu.Unlock()
	return user, nil
}

// InvalidateSettings drops the cached settings after the owner saved them.
func (n *Notifier) InvalidateSettings(userID string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	delete(n.settings, userID)
	n.mu.Unlock()
}

// Run drains the queue and runs the minute tick (quiet-hours summaries, the
// overflow push, retention) until ctx ends. Start it once through safego
// (s.goBackground). It sweeps unsent quiet rows of the last 24 h on start.
func (n *Notifier) Run(ctx context.Context) {
	if n == nil {
		return
	}
	t := time.NewTicker(tickInterval)
	defer t.Stop()
	n.safely("notify.tick", func() { n.Tick(ctx) })
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-n.queue:
			n.safely("notify.event", func() {
				ectx, cancel := context.WithTimeout(ctx, eventTimeout)
				defer cancel()
				n.Handle(ectx, e)
			})
		case <-t.C:
			n.safely("notify.tick", func() { n.Tick(ctx) })
		}
	}
}

func (n *Notifier) safely(name string, fn func()) {
	defer safego.Recover(n.log, name)
	fn()
}

func (n *Notifier) settingsFor(ctx context.Context, userID string) Settings {
	now := n.now()
	n.mu.Lock()
	c, ok := n.settings[userID]
	n.mu.Unlock()
	if ok && now.Sub(c.at) < settingsCacheTTL {
		return c.s
	}
	s, err := n.store.GetSettings(ctx, userID)
	if err != nil {
		n.log.Warn("notify: settings lookup failed, using defaults", "error", err)
		s = DefaultSettings()
	}
	n.mu.Lock()
	n.settings[userID] = cachedSettings{s: s, at: now}
	n.mu.Unlock()
	return s
}

// Handle processes one event synchronously (the worker calls it; tests too).
func (n *Notifier) Handle(ctx context.Context, e Event) {
	if n == nil {
		return
	}
	key := Classify(e)
	if key == "" {
		return
	}
	ws := n.workspaceOf(e)
	if ws == "" {
		n.log.Warn("notify: no workspace for bot", "event", key, "bot", e.BotID)
		return
	}
	if key == EventBotStopped && n.stoppedToday(ws) {
		return
	}
	user, err := n.ownerOf(ctx, ws)
	if err != nil {
		n.log.Warn("notify: no owner for workspace", "event", key, "workspace", ws, "error", err)
		return
	}
	st := n.settingsFor(ctx, user)
	if key == EventEveryMessage && !st.Wants(key) {
		return // off by default: no row per message
	}

	msg := n.message(ctx, key, ws, e, st.Preview)
	reason := n.holdReason(key, ws, user, e, st)
	row := Notification{WorkspaceID: ws, UserID: user, Event: key, BotID: e.BotID, WaID: e.WaID,
		Title: msg.Title, Body: msg.Body, URL: msg.URL, SuppressedReason: reason}
	if key == EventBotStopped {
		row.WaID = ""
	}
	id, inserted, err := n.store.InsertNotification(ctx, row)
	if err != nil {
		n.log.Error("notify: write failed", "event", key, "workspace", ws, "error", err)
		return
	}
	if key == EventBotStopped {
		n.markStopped(ws)
	}
	if !inserted {
		n.log.Info("notify: deduped", "event", key, "workspace", ws)
		return
	}
	if reason != "" {
		n.log.Info("notify: held", "event", key, "workspace", ws, "reason", reason)
		return
	}
	n.deliver(ctx, id, key, ws, user, msg, urgencyFor(key))
}

func (n *Notifier) message(ctx context.Context, key, ws string, e Event, preview string) Message {
	if key == EventBotStopped {
		return RenderBotStopped(e.StopReason)
	}
	name := ""
	if n.resolve != nil {
		name = n.resolve.CustomerName(ctx, ws, e.WaID)
	}
	return Render(key, e, name, preview)
}

// holdReason decides why an event must not push on its own ("" = push now).
// Quiet hours hold everything, orders included (founder, 2026-12-11); the
// throttle is consulted last so a held event does not use up the budget.
func (n *Notifier) holdReason(key, ws, user string, e Event, st Settings) string {
	now := n.now()
	switch {
	case !st.Wants(key):
		return ReasonDisabled
	case st.InQuiet(now):
		return ReasonQuiet
	case key != EventBotStopped && !n.throttle.Allow(now, ws, user, e.BotID+"\x00"+e.WaID, key != EventEveryMessage):
		return ReasonThrottled
	}
	return ""
}

func urgencyFor(key string) string {
	switch key {
	case EventEveryMessage, EventSummary:
		return webpush.UrgencyNormal
	}
	return webpush.UrgencyHigh
}
