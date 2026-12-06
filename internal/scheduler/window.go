package scheduler

import (
	"errors"
	"time"
)

// IST is the shop-local clock for send windows. India has no DST, so a fixed
// offset is exact and needs no tzdata in the (alpine) runtime image.
var IST = time.FixedZone("IST", 5*3600+30*60)

// Default send window (PETSHOP_PLAN §7 "quiet hours 10:00–20:00", still an open
// founder default) and no closed day.
const (
	DefaultOpenMinute  = 10 * 60
	DefaultCloseMinute = 20 * 60
)

// ErrInvalidWindow: a send window outside 0..1440 minutes, open >= close, or a
// closed day outside Sunday..Saturday.
var ErrInvalidWindow = errors.New("scheduler: invalid send window")

// SendWindow is when a workspace's scheduled messages may go out, in IST:
// [OpenMinute, CloseMinute) minutes after midnight, never on ClosedDay. Overnight
// windows are deliberately unsupported — a shop never wants a 2 a.m. reminder.
type SendWindow struct {
	OpenMinute  int           `json:"open_minute"`
	CloseMinute int           `json:"close_minute"`
	ClosedDay   *time.Weekday `json:"closed_day,omitempty"` // nil = open every day
}

// DefaultSendWindow is used when a workspace never saved one.
func DefaultSendWindow() SendWindow {
	return SendWindow{OpenMinute: DefaultOpenMinute, CloseMinute: DefaultCloseMinute}
}

// Validate reports whether the window is usable.
func (w SendWindow) Validate() error {
	if w.OpenMinute < 0 || w.CloseMinute > 24*60 || w.OpenMinute >= w.CloseMinute {
		return ErrInvalidWindow
	}
	if w.ClosedDay != nil && (*w.ClosedDay < time.Sunday || *w.ClosedDay > time.Saturday) {
		return ErrInvalidWindow
	}
	return nil
}

// NextAllowed returns t itself when t falls inside the window, else the start of
// the next open slot. An invalid window falls back to the default.
func (w SendWindow) NextAllowed(t time.Time) time.Time {
	if w.Validate() != nil {
		w = DefaultSendWindow()
	}
	lt := t.In(IST)
	// At most one closed day a week, so an open day is always within 2 days; 8
	// bounds the loop regardless.
	for i := 0; i < 8; i++ {
		day := time.Date(lt.Year(), lt.Month(), lt.Day()+i, 0, 0, 0, 0, IST)
		if w.ClosedDay != nil && day.Weekday() == *w.ClosedDay {
			continue
		}
		open := day.Add(time.Duration(w.OpenMinute) * time.Minute)
		closeAt := day.Add(time.Duration(w.CloseMinute) * time.Minute)
		if i == 0 {
			if lt.Before(open) {
				return open
			}
			if lt.Before(closeAt) {
				return t
			}
			continue
		}
		return open
	}
	return t
}
