package bot

import (
	"errors"
	"time"
)

// WhatsApp message allowance (Phase 1 pricing, founder 2026-11-21): a live
// workspace includes IncludedMonthlyMessages real WhatsApp messages per calendar
// month; more come in packs of MessagePackSize for MessagePackPricePaise. At the
// limit, real sends STOP until a pack is added (bought, or comped by an admin).
// Testing (in-app Test chat) never sends real messages and is always free.
const (
	IncludedMonthlyMessages = 10000
	MessagePackSize         = 1000
	MessagePackPricePaise   = 10000 // ₹100
	MaxPacksPerPurchase     = 50
)

// EnforceWhatsAppPlan is the kill switch for the plan + allowance gate
// (WHATSAPP_ENFORCE_PLAN=off disables it; set once at boot). When off, sends are
// still counted, just never refused.
var EnforceWhatsAppPlan = true

var (
	// ErrWhatsAppNotLive: the workspace hasn't paid for (or been granted) WhatsApp,
	// so no real message may be sent — testing only.
	ErrWhatsAppNotLive = errors.New("WhatsApp isn't live on this account yet — go live to message real customers")
	// ErrMessageLimitReached: this month's messages are used up.
	ErrMessageLimitReached = errors.New("this month's WhatsApp messages are used up — add a message pack to keep replying")
)

// Allowance is a workspace's WhatsApp sending position for the current month.
type Allowance struct {
	Live     bool   `json:"live"`     // a products.Satisfies(whatsapp) row is active / in grace
	Used     int    `json:"used"`     // real messages sent this month
	Included int    `json:"included"` // the plan's monthly allowance
	Extra    int    `json:"extra"`    // packs bought / comped this month
	Month    string `json:"month"`    // YYYY-MM (Asia/Kolkata)
}

// Limit is the total messages allowed this month.
func (a Allowance) Limit() int { return a.Included + a.Extra }

// Remaining is how many more messages may be sent this month (never negative).
func (a Allowance) Remaining() int { return max(a.Limit()-a.Used, 0) }

// Check reports whether n more real messages may be sent now.
func (a Allowance) Check(n int) error {
	if !EnforceWhatsAppPlan {
		return nil
	}
	if !a.Live {
		return ErrWhatsAppNotLive
	}
	if a.Used+n > a.Limit() {
		return ErrMessageLimitReached
	}
	return nil
}

// SendQuota reads and records a workspace's WhatsApp allowance. PostgresStore
// implements it; file mode has none (sends are then unmetered).
type SendQuota interface {
	WhatsAppAllowance(wsID string) (Allowance, error)
	RecordWhatsAppSends(wsID string, n int) error
}

// ist is India Standard Time. A fixed zone (no DST in India), so it works on the
// Alpine production image, which ships no tzdata.
var ist = time.FixedZone("IST", 5*3600+30*60)

// usageMonth is the first day of t's calendar month in IST — the allowance period.
func usageMonth(t time.Time) time.Time {
	t = t.In(ist)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}
