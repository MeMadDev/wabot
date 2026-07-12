package intel

import (
	"context"
	"errors"
	"time"
)

// The regeneration guard (BRAIN_V2_PLAN §3.4). Brief generation costs real tokens
// (~15–20k per run), and two paths can trigger it: the stale-morning regen on
// GET /api/brief and the owner's POST /api/brief/refresh. Both go through
// GenerateBriefGuarded so (a) two morning tabs collapse into ONE generation
// (per-workspace singleflight) and (b) generations for a workspace are at least
// regenThrottle apart (bounds token spend). Time is injected via Engine.now for tests.

// ErrThrottled means a brief for this workspace was generated moments ago; callers
// should serve the latest persisted brief instead of regenerating.
var ErrThrottled = errors.New("brief was generated moments ago — serving the latest one")

// regenThrottle is the minimum gap between successful generations per workspace.
const regenThrottle = 60 * time.Second

// draftThrottle is the minimum gap between token-burning message drafts per workspace.
// Drafts are single fast-model calls (cheap), so the gap is short — enough to stop a
// held-down button from spamming the model, not to obstruct a normal review/edit/redraft.
const draftThrottle = 5 * time.Second

// flight is one in-progress generation; followers wait on done and share the result.
type flight struct {
	done  chan struct{}
	brief *Brief
	err   error
}

// BriefStale reports whether a brief generated at t belongs to a previous
// Asia/Kolkata calendar day (founder decision 3: owners never see yesterday's
// brief). Uses the IST day boundary, not UTC — a brief from 11 PM IST is stale at
// 6 AM IST even though both are the same UTC day.
func (e *Engine) BriefStale(generatedAt time.Time) bool {
	ny, nm, nd := e.now().In(istZone).Date()
	gy, gm, gd := generatedAt.In(istZone).Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, istZone)
	genDay := time.Date(gy, gm, gd, 0, 0, 0, 0, istZone)
	return genDay.Before(today)
}

// GenerateBriefGuarded is GenerateBrief behind the per-workspace singleflight +
// throttle. Concurrent callers for the same workspace share one generation; a call
// within regenThrottle of the last SUCCESSFUL generation returns ErrThrottled (a
// failed generation does not arm the throttle, so retries stay possible).
func (e *Engine) GenerateBriefGuarded(ctx context.Context, wsID string) (*Brief, error) {
	e.mu.Lock()
	if f, ok := e.inflight[wsID]; ok {
		e.mu.Unlock()
		select {
		case <-f.done:
			return f.brief, f.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if last, ok := e.lastGen[wsID]; ok && e.now().Sub(last) < regenThrottle {
		e.mu.Unlock()
		return nil, ErrThrottled
	}
	f := &flight{done: make(chan struct{})}
	e.inflight[wsID] = f
	e.mu.Unlock()

	f.brief, f.err = e.GenerateBrief(ctx, wsID)

	e.mu.Lock()
	delete(e.inflight, wsID)
	if f.err == nil {
		e.lastGen[wsID] = e.now()
	}
	e.mu.Unlock()
	close(f.done)
	return f.brief, f.err
}

// DraftMessageGuarded wraps DraftMessage behind the same per-workspace throttle the
// brief guard uses (reusing e.mu / e.now / ErrThrottled) so an authed owner can't spam
// token-burning draft calls (BRAIN_V2_PLAN §7.2 abuse bound). Within draftThrottle of
// the last SUCCESSFUL draft for a workspace it returns ErrThrottled — callers fall back
// to the stored draft instead of regenerating. A failed draft does not arm the throttle.
func (e *Engine) DraftMessageGuarded(ctx context.Context, wsID, capabilityID, businessName, goal string) (string, error) {
	e.mu.Lock()
	if last, ok := e.lastDraft[wsID]; ok && e.now().Sub(last) < draftThrottle {
		e.mu.Unlock()
		return "", ErrThrottled
	}
	e.mu.Unlock()

	msg, err := e.DraftMessage(ctx, capabilityID, businessName, goal)
	if err != nil {
		return "", err
	}
	e.mu.Lock()
	e.lastDraft[wsID] = e.now()
	e.mu.Unlock()
	return msg, nil
}
