package notify

import (
	"errors"
	"time"

	"github.com/memaddev/wabot/internal/scheduler"
)

// Preview modes (D3).
const (
	PreviewFull     = "full"      // customer name + first line of their message
	PreviewNameOnly = "name_only" // customer name only (shared phones)
)

// Founder defaults (docs/kb/decisions/LOG.md 2026-12-11, plan §0 D2–D4); the
// same values are the column defaults in migration 0065.
const (
	DefaultQuietStart = 22 * 60 // 22:00 IST
	DefaultQuietEnd   = 8 * 60  // 08:00 IST
	minutesPerDay     = 24 * 60
)

// Settings is one owner's notification preferences (notification_settings).
type Settings struct {
	UserID       string    `json:"-"`
	WorkspaceID  string    `json:"-"`
	Waiting      bool      `json:"waiting"`
	HotLead      bool      `json:"hot_lead"`
	Order        bool      `json:"order"`
	Complaint    bool      `json:"complaint"`
	BotStopped   bool      `json:"bot_stopped"`
	EveryMessage bool      `json:"every_message"`
	Preview      string    `json:"preview"`
	QuietEnabled bool      `json:"quiet_enabled"`
	QuietStart   int       `json:"quiet_start"` // minutes from midnight IST
	QuietEnd     int       `json:"quiet_end"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// DefaultSettings is what an owner with no settings row gets.
func DefaultSettings() Settings {
	return Settings{
		Waiting: true, HotLead: true, Order: true, Complaint: true, BotStopped: true,
		EveryMessage: false,
		Preview:      PreviewFull,
		QuietEnabled: true, QuietStart: DefaultQuietStart, QuietEnd: DefaultQuietEnd,
	}
}

// ErrInvalidSettings is returned by Validate.
var ErrInvalidSettings = errors.New("notify: invalid settings")

// Validate checks the values the API may write.
func (s Settings) Validate() error {
	if s.Preview != PreviewFull && s.Preview != PreviewNameOnly {
		return ErrInvalidSettings
	}
	if s.QuietStart < 0 || s.QuietStart >= minutesPerDay || s.QuietEnd < 0 || s.QuietEnd >= minutesPerDay {
		return ErrInvalidSettings
	}
	return nil
}

// Wants reports whether the owner turned this event on. Summary, overflow and
// test pings follow from events already allowed, so they are always on.
func (s Settings) Wants(event string) bool {
	switch event {
	case EventWaiting:
		return s.Waiting
	case EventHotLead:
		return s.HotLead
	case EventOrder:
		return s.Order
	case EventComplaint:
		return s.Complaint
	case EventBotStopped:
		return s.BotStopped
	case EventEveryMessage:
		return s.EveryMessage
	case EventSummary, EventOverflow, EventTest:
		return true
	}
	return false
}

// InQuiet reports whether t falls inside the owner's quiet window, in IST
// (scheduler.IST, the same shop clock the send windows use).
// start > end crosses midnight (22:00–08:00); start == end is an empty window.
func (s Settings) InQuiet(t time.Time) bool {
	if !s.QuietEnabled || s.QuietStart == s.QuietEnd {
		return false
	}
	lt := t.In(scheduler.IST)
	m := lt.Hour()*60 + lt.Minute()
	if s.QuietStart < s.QuietEnd {
		return m >= s.QuietStart && m < s.QuietEnd
	}
	return m >= s.QuietStart || m < s.QuietEnd
}
