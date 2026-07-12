package httpapi

import (
	"testing"
	"time"
)

// TestParseScheduledAt covers the storefront booking-time parse/validation that
// gates what reaches bot.Order.ScheduledAt: bookings only, ISO-8601 WITH offset,
// future-dated, stored as UTC; everything else stays nil (untimed) or is rejected.
func TestParseScheduledAt(t *testing.T) {
	future := time.Now().Add(48 * time.Hour).Format(time.RFC3339)
	past := time.Now().Add(-48 * time.Hour).Format(time.RFC3339)

	t.Run("product order ignores any time", func(t *testing.T) {
		got, err := parseScheduledAt(future, "order")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got != nil {
			t.Errorf("product order must stay untimed, got %v", got)
		}
	})

	t.Run("empty booking stays untimed", func(t *testing.T) {
		got, err := parseScheduledAt("", "booking")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got != nil {
			t.Errorf("empty scheduled_at must be nil (untimed), got %v", got)
		}
	})

	t.Run("whitespace-only booking stays untimed", func(t *testing.T) {
		got, err := parseScheduledAt("   ", "booking")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got != nil {
			t.Errorf("whitespace scheduled_at must be nil (untimed), got %v", got)
		}
	})

	t.Run("valid future booking parses to UTC instant", func(t *testing.T) {
		// 2:30 PM IST → 09:00 UTC (the exact case the migration warns about).
		got, err := parseScheduledAt("2999-07-15T14:30:00+05:30", "booking")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got == nil {
			t.Fatal("expected a non-nil time")
		}
		if got.Location() != time.UTC {
			t.Errorf("must be stored as UTC, got location %v", got.Location())
		}
		want := time.Date(2999, 7, 15, 9, 0, 0, 0, time.UTC)
		if !got.Equal(want) {
			t.Errorf("instant = %v, want %v", got.UTC(), want)
		}
	})

	t.Run("malformed date rejected", func(t *testing.T) {
		if _, err := parseScheduledAt("next tuesday", "booking"); err == nil {
			t.Error("expected an error for a malformed date")
		}
	})

	t.Run("date without offset rejected", func(t *testing.T) {
		// RFC3339 requires an offset (or Z); a naive local time must not slip through.
		if _, err := parseScheduledAt("2999-07-15T14:30:00", "booking"); err == nil {
			t.Error("expected an error for a date-time missing its timezone offset")
		}
	})

	t.Run("date-only rejected", func(t *testing.T) {
		if _, err := parseScheduledAt("2999-07-15", "booking"); err == nil {
			t.Error("expected an error for a date without a time-of-day")
		}
	})

	t.Run("past date rejected", func(t *testing.T) {
		if _, err := parseScheduledAt(past, "booking"); err == nil {
			t.Error("expected an error for a past booking time")
		}
	})
}
