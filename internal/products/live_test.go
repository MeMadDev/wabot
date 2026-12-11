package products

import (
	"testing"
	"time"
)

// TestLiveAt mirrors liveEntitlementSQL case by case.
func TestLiveAt(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	cases := []struct {
		name   string
		state  State
		period string
		end    *time.Time
		want   bool
	}{
		{"expired trial", StateActive, PeriodTrial, &past, false},
		{"trial ending exactly now", StateActive, PeriodTrial, &now, false},
		{"running trial", StateActive, PeriodTrial, &future, true},
		{"trial with no end", StateActive, PeriodTrial, nil, true},
		{"monthly past end", StateActive, PeriodMonthly, &past, true},
		{"no-term grant", StateActive, "", nil, true},
		{"past_due monthly past end", StatePastDue, PeriodMonthly, &past, true},
		{"past_due expired trial", StatePastDue, PeriodTrial, &past, false},
		{"canceled running trial", StateCanceled, PeriodTrial, &future, false},
		{"test state", StateTest, "", nil, false},
		{"none", "", "", nil, false},
	}
	for _, c := range cases {
		if got := LiveAt(c.state, c.period, c.end, now); got != c.want {
			t.Errorf("%s: LiveAt = %v, want %v", c.name, got, c.want)
		}
		e := Entitlement{SKU: WhatsApp, State: c.state, Period: c.period}
		if c.end != nil {
			e.CurrentPeriodEnd = c.end.Format(time.RFC3339)
		}
		if got := e.LiveAt(now); got != c.want {
			t.Errorf("%s: Entitlement.LiveAt = %v, want %v", c.name, got, c.want)
		}
	}
	bad := Entitlement{SKU: WhatsApp, State: StateActive, Period: PeriodTrial, CurrentPeriodEnd: "not-a-time"}
	if bad.LiveAt(now) {
		t.Error("an unreadable trial end must not keep the trial live")
	}
}
