package petshop

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/scheduler"
)

// Receipt abuse caps per IST day: the bill is always saved, only its receipt is
// skipped past these. Enforced atomically by the bill's store transaction.
const (
	ReceiptDailyCap      = 500
	ReceiptPerPhoneDaily = 5
)

// Why a bill's receipt was not queued (receipt.reason when status=not_queued,
// stored on the bill — PET_API.md "Bills"). The cap reasons are applied by the
// store under its lock; the rest by the bill handler before the insert.
const (
	ReceiptSkipCap          = "receipt_cap"
	ReceiptSkipThrottle     = "phone_throttle"
	ReceiptSkipNotLive      = "pet_shop_not_live"
	ReceiptSkipWANotLive    = "whatsapp_not_live"
	ReceiptSkipQuota        = "quota_exhausted"
	ReceiptSkipOptedOut     = "opted_out"
	ReceiptSkipNotConnected = "whatsapp_not_connected"
	ReceiptSkipNoTemplate   = "template_not_approved"
	ReceiptSkipPhone        = "not_indian_mobile"
	ReceiptSkipShopName     = "shop_name_missing"
)

// ReceiptCapReason applies the daily receipt caps to today's counts so far
// ("" = under both caps).
func ReceiptCapReason(workspaceToday, phoneToday int) string {
	switch {
	case workspaceToday >= ReceiptDailyCap:
		return ReceiptSkipCap
	case phoneToday >= ReceiptPerPhoneDaily:
		return ReceiptSkipThrottle
	}
	return ""
}

// DayStart is the start of t's day in India time (the caps' and Today's "day").
func DayStart(t time.Time) time.Time {
	t = t.In(scheduler.IST)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, scheduler.IST)
}

// Receipt states shown to the counter (bill.receipt.status).
const (
	ReceiptNotQueued = "not_queued"
	ReceiptQueued    = "queued"
	ReceiptSending   = "sending"
	ReceiptSent      = "sent"
	ReceiptDelayed   = "delayed" // deferred: retried shortly, last_error says why
	ReceiptFailed    = "failed"
	ReceiptCancelled = "cancelled"
)

// receiptStates maps a queue row's status onto the counter's receipt state; the
// single definition behind both ReceiptState and ReceiptMissedStatuses.
var receiptStates = map[scheduler.Status]string{
	scheduler.StatusPending:   ReceiptQueued,
	scheduler.StatusSending:   ReceiptSending,
	scheduler.StatusSent:      ReceiptSent,
	scheduler.StatusDeferred:  ReceiptDelayed,
	scheduler.StatusFailed:    ReceiptFailed,
	scheduler.StatusCancelled: ReceiptCancelled,
}

// ReceiptState is the counter's receipt state for a queue row status.
func ReceiptState(st scheduler.Status) string {
	if s, ok := receiptStates[st]; ok {
		return s
	}
	return ReceiptCancelled
}

// ReceiptOnItsWay reports whether a receipt in this counter state will still go
// out without anyone acting (queued, sending) or already went (sent). Every other
// state — not queued, delayed, failed, cancelled — counts in Today's
// "receipts didn't go out".
func ReceiptOnItsWay(state string) bool {
	return state == ReceiptQueued || state == ReceiptSending || state == ReceiptSent
}

// ReceiptMissedStatuses are the queue statuses whose receipt is not on its way
// (the SQL side of ReceiptOnItsWay; a bill with no receipt row counts as well).
func ReceiptMissedStatuses() []string {
	var out []string
	for st, state := range receiptStates {
		if !ReceiptOnItsWay(state) {
			out = append(out, string(st))
		}
	}
	slices.Sort(out)
	return out
}

// ReceiptPhoneOK reports whether a normalized phone can get a receipt: an Indian
// mobile (91 + ten digits starting 6–9). The pilot shops are Indian; anything
// else is saved with the bill but gets no WhatsApp receipt.
func ReceiptPhoneOK(phone string) bool {
	if len(phone) != 12 || !strings.HasPrefix(phone, "91") || strings.IndexByte("6789", phone[2]) < 0 {
		return false
	}
	for _, r := range phone {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// MaxShopNameRunes caps the shop name printed as the receipt's {{1}}.
const MaxShopNameRunes = 60

// ReceiptShopName is the shop name as printed on a receipt and in the consent
// question: the same stripping as item names (control characters, links, bare
// domains, @handles, phone-like numbers) and capped. "" when nothing printable is
// left — a receipt is then not queued (shop_name_missing) rather than sent with
// a made-up name.
func ReceiptShopName(name string) string {
	s := stripContactText(name)
	if utf8.RuneCountInString(s) > MaxShopNameRunes {
		s = strings.TrimSpace(string([]rune(s)[:MaxShopNameRunes]))
	}
	return s
}
