package notify

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"

	"github.com/memaddev/wabot/internal/notify/webpush"
	"github.com/memaddev/wabot/internal/safego"
)

// deliver pushes msg to the owner's live devices and records the outcome on
// the notifications row. It returns how many devices accepted it.
func (n *Notifier) deliver(ctx context.Context, rowID, key, ws, user string, msg Message, urgency string) int {
	subs, err := n.store.LiveSubscriptions(ctx, user)
	if err != nil {
		n.log.Error("notify: device lookup failed", "event", key, "workspace", ws, "error", err)
		n.setDelivery(ctx, rowID, ReasonFailed)
		return 0
	}
	if len(subs) == 0 {
		n.setDelivery(ctx, rowID, ReasonNoDevice)
		n.log.Info("notify: no device", "event", key, "workspace", ws)
		return 0
	}
	ok, err := n.pushAll(ctx, key, ws, subs, msg, urgency)
	if err != nil || ok == 0 {
		n.setDelivery(ctx, rowID, ReasonFailed)
		return 0
	}
	n.setDelivery(ctx, rowID, "")
	return ok
}

// pushAll sends msg to every device, sendParallel at a time, all under one
// sendWait deadline, and records each device's outcome. It returns how many
// accepted it; an error only for a payload problem, which is ours, never the
// device's (no device is charged). A device still queued when the deadline
// expires fails with a timeout, which is never charged (deviceFault).
func (n *Notifier) pushAll(ctx context.Context, key, ws string, subs []Subscription, msg Message, urgency string) (int, error) {
	payload, err := msg.Payload()
	if err != nil {
		n.log.Error("notify: payload rejected", "event", key, "workspace", ws, "error", err)
		return 0, err
	}
	sctx, cancel := context.WithTimeout(ctx, n.sendWait)
	defer cancel()
	var ok atomic.Int64
	g := safego.NewGroup(n.log, sendParallel)
	for _, sub := range subs {
		g.Go("notify.push", func() {
			err := n.push.Send(sctx, webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}, payload, urgency)
			if err == nil {
				ok.Add(1)
			}
			n.recordSend(ctx, key, ws, sub.ID, err)
		})
	}
	_ = g.Wait(context.Background()) // every Send is bounded by sctx
	if c := ok.Load(); c > 0 {
		n.log.Info("notify: pushed", "event", key, "workspace", ws, "devices", c)
	}
	return int(ok.Load()), nil
}

// recordSend stores one device's outcome: success clears its failure streak;
// only a permanent failure (deviceFault) is charged to the device.
func (n *Notifier) recordSend(ctx context.Context, key, ws, deviceID string, err error) {
	if err == nil {
		if mErr := n.store.MarkSendSuccess(ctx, deviceID); mErr != nil {
			n.log.Warn("notify: mark success failed", "device", deviceID, "error", mErr)
		}
		return
	}
	gone, counts := deviceFault(err)
	disabled := false
	if counts {
		var mErr error
		if disabled, mErr = n.store.MarkSendFailure(ctx, deviceID, gone); mErr != nil {
			n.log.Warn("notify: mark failure failed", "device", deviceID, "error", mErr)
		}
	}
	n.log.Warn("notify: push failed", "event", key, "workspace", ws, "device", deviceID, "error", err, "counted", counts, "disabled", disabled)
}

// permanentRejection is the push-service answers that say this device's
// subscription cannot be delivered to as it stands (founder, 2026-12-11): 400
// malformed for this subscription, 401/403 VAPID or topic refused for it
// (Apple 403, FCM 403 key mismatch), 413 over this service's size limit. Each
// counts toward MaxFailures. Every other code (5xx, 429, WNS 406 throttle,
// 408, unknown) is transient or unknown and never charged.
var permanentRejection = map[int]bool{
	http.StatusBadRequest:            true,
	http.StatusUnauthorized:          true,
	http.StatusForbidden:             true,
	http.StatusRequestEntityTooLarge: true,
}

// deviceFault classifies a send error. gone: the device is dead now (404/410,
// or its stored endpoint / keys are unusable), disable at once. counts: the
// failure goes toward MaxFailures; only gone and permanentRejection do. An
// unreachable host (ErrRequestFailed: DNS, connect, TLS), a timeout (including
// the shared fan-out deadline expiring before a queued device was tried), a
// shutdown cancellation and payload-side errors (too large, signing) are never
// the device's fault and never charged.
func deviceFault(err error) (gone, counts bool) {
	if errors.Is(err, webpush.ErrGone) || errors.Is(err, webpush.ErrEndpointNotAllowed) || errors.Is(err, webpush.ErrBadKeys) {
		return true, true
	}
	var se *webpush.StatusError
	if errors.As(err, &se) {
		return false, permanentRejection[se.Code]
	}
	return false, false
}

func (n *Notifier) setDelivery(ctx context.Context, id, reason string) {
	if err := n.store.SetDelivery(ctx, id, reason); err != nil {
		n.log.Warn("notify: record delivery failed", "error", err)
	}
}
