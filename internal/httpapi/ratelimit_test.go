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

// The consent ask's daily slot is refunded only when the question certainly
// never reached the customer; a transport error or timeout keeps it.
func TestConsentAskNotSent(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{bot.ErrWhatsAppNotLive, true},
		{fmt.Errorf("gate: %w", bot.ErrMessageLimitReached), true},
		{bot.ErrWhatsAppNotConnected, true},
		{whatsapp.NotSent(errors.New("send buttons failed (status 400): {}")), true},
		{errors.New("send buttons failed (status 500): {}"), false},
		{context.DeadlineExceeded, false},
		{errors.New("dial tcp: connection reset"), false},
	} {
		if got := consentAskNotSent(tc.err); got != tc.want {
			t.Errorf("consentAskNotSent(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
