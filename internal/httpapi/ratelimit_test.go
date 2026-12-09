package httpapi

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// A refunded slot (the consent ask whose send failed) can be used again; a
// release with nothing counted, or after the window, never adds credit.
func TestRateLimiterRelease(t *testing.T) {
	clock := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	rl := newRateLimiter(1, time.Hour)
	rl.now = func() time.Time { return clock }

	rl.release("k") // nothing counted yet
	if !rl.allow("k") || rl.allow("k") {
		t.Fatal("limit 1: first allowed, second refused")
	}
	rl.release("k")
	if !rl.allow("k") {
		t.Fatal("a released slot must be usable again")
	}
	if rl.allow("k") {
		t.Fatal("release refunds one slot, not the window")
	}
	rl.release("k")
	rl.release("k")
	if !rl.allow("k") || rl.allow("k") {
		t.Fatal("a double release must not credit beyond the limit")
	}
	clock = clock.Add(2 * time.Hour)
	rl.release("k")
	if !rl.allow("k") || rl.allow("k") {
		t.Fatal("a release after the window must not credit the next one")
	}
}

// A failed consent ask settles the day's slot: the plan gate and an unreachable
// Meta (transport error, timeout, 5xx) give it back so the counter's retry goes
// through; a definitive Meta refusal (4xx) keeps it.
func TestConsentAskFailed(t *testing.T) {
	for _, tc := range []struct {
		err   error
		freed bool
		msg   string
	}{
		{bot.ErrWhatsAppNotLive, true, bot.ErrWhatsAppNotLive.Error()},
		{fmt.Errorf("gate: %w", bot.ErrMessageLimitReached), true, bot.ErrMessageLimitReached.Error()},
		{bot.ErrWhatsAppNotConnected, true, bot.ErrWhatsAppNotConnected.Error()},
		{whatsapp.NotSent(errors.New("send buttons failed (status 400): {}")), false, petAskRefused},
		{errors.New("send buttons failed (status 500): {}"), true, petAskUnreachable},
		{context.DeadlineExceeded, true, petAskUnreachable},
		{errors.New("dial tcp: connection reset"), true, petAskUnreachable},
	} {
		rl := newRateLimiter(1, petAskEvery)
		if !rl.allow("k") {
			t.Fatal("first ask")
		}
		if msg := consentAskFailed(rl, "k", tc.err); msg != tc.msg {
			t.Errorf("consentAskFailed(%v) = %q, want %q", tc.err, msg, tc.msg)
		}
		if retry := rl.allow("k"); retry != tc.freed {
			t.Errorf("after %v: retry allowed = %v, want %v", tc.err, retry, tc.freed)
		}
	}
}
