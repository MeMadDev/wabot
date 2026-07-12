package intel

import (
	"testing"
	"time"
)

func ist(y int, m time.Month, d, hh int) time.Time {
	return time.Date(y, m, d, hh, 0, 0, 0, istZone)
}

// daysByName flattens Upcoming's result for lookup (festival name → days away).
func daysByName(fs []Festival) map[string]int {
	out := map[string]int{}
	for _, f := range fs {
		out[f.Name] = f.DaysAway
	}
	return out
}

func TestFestivalCalendarValid(t *testing.T) {
	if len(festivalCalendar) == 0 {
		t.Fatal("festival calendar is empty")
	}
	var prev time.Time
	for _, f := range festivalCalendar {
		d, err := time.ParseInLocation(festivalDate, f.date, istZone)
		if err != nil {
			t.Fatalf("bad date %q for %s: %v", f.date, f.name, err)
		}
		if d.Year() < 2026 || d.Year() > 2027 {
			t.Errorf("%s (%s) is outside the 2026–2027 table", f.name, f.date)
		}
		if d.Before(prev) {
			t.Errorf("calendar not sorted ascending at %s (%s)", f.name, f.date)
		}
		prev = d
	}
}

func TestUpcomingDiwaliWindow(t *testing.T) {
	// 2026-10-25: Karva Chauth, the Nov wedding window, Diwali and Bhai Dooj are
	// all inside the 21-day lookahead; Christmas is not.
	fs := Upcoming(ist(2026, time.October, 25, 12), festivalLookahead)
	got := daysByName(fs)
	for name, want := range map[string]int{
		"Karva Chauth":                    4,
		"Wedding season (Nov to mid-Dec)": 7,
		"Diwali":                          14,
		"Bhai Dooj":                       16,
	} {
		if d, ok := got[name]; !ok || d != want {
			t.Errorf("%s: days_away = %d (present=%v), want %d", name, d, ok, want)
		}
	}
	if _, ok := got["Christmas"]; ok {
		t.Error("Christmas (61 days away) must be outside the 21-day window")
	}
	if _, ok := got["Dussehra"]; ok {
		t.Error("Dussehra (already passed) must not be returned")
	}
	for i := 1; i < len(fs); i++ {
		if fs[i].DaysAway < fs[i-1].DaysAway {
			t.Fatalf("results not sorted soonest-first: %+v", fs)
		}
	}
}

func TestUpcomingWindowEdges(t *testing.T) {
	// 2026-09-29: Dussehra is EXACTLY 21 days away (inclusive edge); Diwali is 40
	// days away (the §7.4 "brief 40 days before Diwali doesn't mention it" trap).
	got := daysByName(Upcoming(ist(2026, time.September, 29, 9), festivalLookahead))
	if d, ok := got["Dussehra"]; !ok || d != 21 {
		t.Errorf("Dussehra on the inclusive window edge: days_away=%d present=%v, want 21", d, ok)
	}
	if d, ok := got["Navratri begins"]; !ok || d != 12 {
		t.Errorf("Navratri begins: days_away=%d present=%v, want 12", d, ok)
	}
	if _, ok := got["Diwali"]; ok {
		t.Error("Diwali (40 days away) must be outside the 21-day window")
	}

	// The festival day itself counts as 0 for the whole IST day.
	got = daysByName(Upcoming(ist(2026, time.November, 8, 23), festivalLookahead))
	if d, ok := got["Diwali"]; !ok || d != 0 {
		t.Errorf("Diwali on the day: days_away=%d present=%v, want 0", d, ok)
	}

	// IST day boundary, not UTC: 2026-11-08 20:00 UTC is already 01:30 IST on
	// Nov 9 in India — Diwali has passed there.
	got = daysByName(Upcoming(time.Date(2026, time.November, 8, 20, 0, 0, 0, time.UTC), festivalLookahead))
	if _, ok := got["Diwali"]; ok {
		t.Error("Diwali must drop out once the IST day has passed, even mid-UTC-day")
	}
}

func TestUpcomingYearRollover(t *testing.T) {
	// Late December 2026 looks across the year boundary into January 2027.
	got := daysByName(Upcoming(ist(2026, time.December, 28, 10), festivalLookahead))
	for name, want := range map[string]int{
		"Makar Sankranti":                 18,
		"Pongal":                          18,
		"Wedding season (mid-Jan to Feb)": 18,
	} {
		if d, ok := got[name]; !ok || d != want {
			t.Errorf("%s across the year rollover: days_away=%d present=%v, want %d", name, d, ok, want)
		}
	}
	if _, ok := got["Christmas"]; ok {
		t.Error("Christmas 2026 has passed and 2027's is far — must be absent")
	}
}
