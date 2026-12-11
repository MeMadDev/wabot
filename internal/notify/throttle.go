package notify

import (
	"sync"
	"time"
)

// Tunables (plan §3.4). These are engineering limits, not product promises.
const (
	// ChatGap: at most one push per chat in this window; later events for the
	// same chat still land in the in-app list. An urgent event (anything but
	// "every message") still pushes when the chat's last push was not urgent.
	ChatGap = 2 * time.Minute
	// WorkspaceCap pushes per WorkspaceWindow; past it, events are held and
	// folded into one "N more customers are waiting" push per OverflowGap.
	WorkspaceCap    = 20
	WorkspaceWindow = time.Hour
	OverflowGap     = 15 * time.Minute
)

// Throttle is the in-memory push limiter. It is per process: one Render
// instance today; a second instance would double the limits, not break them.
type Throttle struct {
	mu       sync.Mutex
	lastChat map[string]chatPush       // chat key -> last push
	sent     map[string][]time.Time    // workspace -> push times inside the window
	overflow map[string]*overflowState // workspace -> held events
}

type chatPush struct {
	at     time.Time
	urgent bool
}

type overflowState struct {
	userID   string
	pending  int
	lastPush time.Time
}

// Overflow is one workspace's held count, due for an overflow push.
type Overflow struct {
	WorkspaceID string
	UserID      string
	Count       int
}

// NewThrottle returns an empty limiter.
func NewThrottle() *Throttle {
	return &Throttle{
		lastChat: map[string]chatPush{},
		sent:     map[string][]time.Time{},
		overflow: map[string]*overflowState{},
	}
}

// Allow decides whether an event for (workspace, chat) may push now and, when
// it may, records the push. chat == "" skips the per-chat check. urgent marks
// a needs-you event: a recent non-urgent push ("every message") never holds
// it back. A refusal from the workspace cap is counted toward the next
// overflow push.
func (t *Throttle) Allow(now time.Time, workspaceID, userID, chat string, urgent bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if chat != "" {
		if last, ok := t.lastChat[chat]; ok && now.Sub(last.at) < ChatGap && (last.urgent || !urgent) {
			return false
		}
	}
	window := t.pruneLocked(now, workspaceID)
	if len(window) >= WorkspaceCap {
		o := t.overflow[workspaceID]
		if o == nil {
			o = &overflowState{}
			t.overflow[workspaceID] = o
		}
		o.userID = userID
		o.pending++
		return false
	}
	t.sent[workspaceID] = append(window, now)
	if chat != "" {
		t.lastChat[chat] = chatPush{at: now, urgent: urgent}
	}
	return true
}

// DueOverflows returns the workspaces whose held count should go out as one
// overflow push now (at most one per OverflowGap each) and resets their count.
func (t *Throttle) DueOverflows(now time.Time) []Overflow {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Overflow
	for ws, o := range t.overflow {
		if o.pending == 0 || (!o.lastPush.IsZero() && now.Sub(o.lastPush) < OverflowGap) {
			continue
		}
		out = append(out, Overflow{WorkspaceID: ws, UserID: o.userID, Count: o.pending})
		o.pending = 0
		o.lastPush = now
	}
	return out
}

// Sweep drops state older than every window so the maps stay bounded.
func (t *Throttle) Sweep(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, last := range t.lastChat {
		if now.Sub(last.at) >= ChatGap {
			delete(t.lastChat, k)
		}
	}
	for ws := range t.sent {
		if len(t.pruneLocked(now, ws)) == 0 {
			delete(t.sent, ws)
		}
	}
	for ws, o := range t.overflow {
		if o.pending == 0 && now.Sub(o.lastPush) >= OverflowGap {
			delete(t.overflow, ws)
		}
	}
}

func (t *Throttle) pruneLocked(now time.Time, ws string) []time.Time {
	w := t.sent[ws]
	i := 0
	for i < len(w) && now.Sub(w[i]) >= WorkspaceWindow {
		i++
	}
	w = w[i:]
	t.sent[ws] = w
	return w
}
