package scheduler

import (
	"testing"
	"time"
)

func ist(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, IST)
}

func TestNextAllowed(t *testing.T) {
	sunday := time.Sunday
	closedSun := SendWindow{OpenMinute: 600, CloseMinute: 1200, ClosedDay: &sunday}
	// 2026-12-05 is a Saturday, 2026-12-06 a Sunday, 2026-12-07 a Monday.
	cases := []struct {
		name string
		w    SendWindow
		at   time.Time
		want time.Time
	}{
		{"before open → same-day open", DefaultSendWindow(), ist(2026, 12, 7, 9, 0), ist(2026, 12, 7, 10, 0)},
		{"inside → unchanged", DefaultSendWindow(), ist(2026, 12, 7, 12, 34), ist(2026, 12, 7, 12, 34)},
		{"exactly open → unchanged", DefaultSendWindow(), ist(2026, 12, 7, 10, 0), ist(2026, 12, 7, 10, 0)},
		{"exactly close → next day open", DefaultSendWindow(), ist(2026, 12, 7, 20, 0), ist(2026, 12, 8, 10, 0)},
		{"late night → next day open", DefaultSendWindow(), ist(2026, 12, 7, 23, 59), ist(2026, 12, 8, 10, 0)},
		{"UTC evening is next IST day", DefaultSendWindow(),
			time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC), // 00:30 IST on the 8th
			ist(2026, 12, 8, 10, 0)},
		{"UTC morning inside IST window", DefaultSendWindow(),
			time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC), // 10:30 IST
			time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)},
		{"saturday night skips closed sunday", closedSun, ist(2026, 12, 5, 21, 0), ist(2026, 12, 7, 10, 0)},
		{"closed day inside hours → next open day", closedSun, ist(2026, 12, 6, 11, 0), ist(2026, 12, 7, 10, 0)},
		{"closed day early morning → next open day", closedSun, ist(2026, 12, 6, 6, 0), ist(2026, 12, 7, 10, 0)},
		{"open day before closed day unaffected", closedSun, ist(2026, 12, 5, 15, 0), ist(2026, 12, 5, 15, 0)},
		{"invalid window falls back to default", SendWindow{OpenMinute: 900, CloseMinute: 600},
			ist(2026, 12, 7, 8, 0), ist(2026, 12, 7, 10, 0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.w.NextAllowed(c.at); !got.Equal(c.want) {
				t.Fatalf("NextAllowed(%s) = %s, want %s", c.at, got.In(IST), c.want.In(IST))
			}
		})
	}
}

func TestSendWindowValidate(t *testing.T) {
	bad := time.Weekday(7)
	for _, w := range []SendWindow{
		{OpenMinute: -1, CloseMinute: 600},
		{OpenMinute: 600, CloseMinute: 1441},
		{OpenMinute: 600, CloseMinute: 600},
		{OpenMinute: 1200, CloseMinute: 600},
		{OpenMinute: 600, CloseMinute: 1200, ClosedDay: &bad},
		{}, // zero value is not a window
	} {
		if w.Validate() == nil {
			t.Errorf("Validate(%+v) = nil, want error", w)
		}
	}
	if err := DefaultSendWindow().Validate(); err != nil {
		t.Fatalf("default window invalid: %v", err)
	}
	full := SendWindow{OpenMinute: 0, CloseMinute: 1440}
	if err := full.Validate(); err != nil {
		t.Fatalf("all-day window invalid: %v", err)
	}
}
