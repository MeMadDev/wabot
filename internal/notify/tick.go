package notify

import (
	"context"
	"errors"

	"github.com/memaddev/wabot/internal/notify/webpush"
)

var (
	// ErrNoDevice is returned by SendTest when the owner has no live device.
	ErrNoDevice = errors.New("notify: no device to send to")
	// ErrDisabled is returned by SendTest when notifications are switched off
	// platform-wide (NOTIFY_ENABLED, a nil Notifier).
	ErrDisabled = errors.New("notify: notifications are switched off")
)

// Tick runs the periodic work: one summary push per owner whose quiet window
// has ended, due overflow pushes, retention, throttle cleanup.
func (n *Notifier) Tick(ctx context.Context) {
	if n == nil {
		return
	}
	n.sendSummaries(ctx)
	n.sendOverflows(ctx)
	now := n.now()
	n.throttle.Sweep(now)
	n.mu.Lock()
	due := now.Sub(n.lastRetention) >= retentionEvery
	if due {
		n.lastRetention = now
	}
	n.mu.Unlock()
	if due {
		if d, err := n.store.DeleteOlderThan(ctx, now.Add(-Retention)); err != nil {
			n.log.Warn("notify: retention failed", "error", err)
		} else if d > 0 {
			n.log.Info("notify: retention", "deleted", d)
		}
	}
}

// sendSummaries folds each owner's quiet-held rows into one push once the
// owner is outside their quiet window. The held rows are stamped pushed_at
// (folded) whether or not a device accepted the summary; the summary row
// itself records no_device / failed, so nothing is retried every minute.
func (n *Notifier) sendSummaries(ctx context.Context) {
	now := n.now()
	pending, err := n.store.QuietPending(ctx, now.Add(-sweepWindow))
	if err != nil {
		n.log.Warn("notify: quiet sweep failed", "error", err)
		return
	}
	type group struct {
		ws  string
		ids []string
	}
	byUser := map[string]*group{}
	var order []string
	for _, p := range pending {
		g := byUser[p.UserID]
		if g == nil {
			g = &group{ws: p.WorkspaceID}
			byUser[p.UserID] = g
			order = append(order, p.UserID)
		}
		g.ids = append(g.ids, p.ID)
	}
	for _, user := range order {
		g := byUser[user]
		if n.settingsFor(ctx, user).InQuiet(now) {
			continue
		}
		msg := RenderSummary(len(g.ids))
		id, err := n.store.InsertSummary(ctx, Notification{WorkspaceID: g.ws, UserID: user,
			Event: EventSummary, Title: msg.Title, Body: msg.Body, URL: msg.URL}, g.ids)
		if err != nil {
			n.log.Warn("notify: summary write failed", "workspace", g.ws, "error", err)
			continue
		}
		n.deliver(ctx, id, EventSummary, g.ws, user, msg, urgencyFor(EventSummary))
	}
}

func (n *Notifier) sendOverflows(ctx context.Context) {
	for _, o := range n.throttle.DueOverflows(n.now()) {
		msg := RenderOverflow(o.Count)
		id, _, err := n.store.InsertNotification(ctx, Notification{WorkspaceID: o.WorkspaceID, UserID: o.UserID,
			Event: EventOverflow, Title: msg.Title, Body: msg.Body, URL: msg.URL})
		if err != nil {
			n.log.Warn("notify: overflow write failed", "workspace", o.WorkspaceID, "error", err)
			continue
		}
		n.deliver(ctx, id, EventOverflow, o.WorkspaceID, o.UserID, msg, urgencyFor(EventOverflow))
	}
}

// SendTest sends the owner's "Send a test notification" right now (ignores
// quiet hours and throttles; the owner asked for it). It returns how many
// devices accepted it; ErrNoDevice when there is none.
func (n *Notifier) SendTest(ctx context.Context, workspaceID string) (int, error) {
	if n == nil {
		return 0, ErrDisabled
	}
	user, err := n.ownerOf(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	msg := RenderTest()
	id, _, err := n.store.InsertNotification(ctx, Notification{WorkspaceID: workspaceID, UserID: user,
		Event: EventTest, Title: msg.Title, Body: msg.Body, URL: msg.URL})
	if err != nil {
		return 0, err
	}
	subs, err := n.store.LiveSubscriptions(ctx, user)
	if err != nil {
		return 0, err
	}
	if len(subs) == 0 {
		n.setDelivery(ctx, id, ReasonNoDevice)
		return 0, ErrNoDevice
	}
	return n.deliver(ctx, id, EventTest, workspaceID, user, msg, webpush.UrgencyHigh), nil
}
