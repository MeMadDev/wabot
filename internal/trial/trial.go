// Package trial is the free-trial request inbox and the admin-granted timed
// trial (PET_TRIAL_PLAN.md). A trial is one workspace_products row — state
// active, period products.PeriodTrial, current_period_end — so every existing
// entitlement gate applies unchanged; trial_requests only records who asked.
// Leaf package: bot.PostgresStore implements the persistence.
package trial

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Request statuses (trial_requests.status). One-way: open → approved | declined.
const (
	StatusOpen     = "open"
	StatusApproved = "approved"
	StatusDeclined = "declined"
)

// Limits on what an owner may submit and an admin may grant.
const (
	MaxShopNameRunes = 80
	MaxCityRunes     = 60
	MaxNoteRunes     = 500
	MinDays          = 1
	MaxDays          = 90
)

var (
	// ErrInvalid wraps a user-facing validation message.
	ErrInvalid = errors.New("invalid")
	// ErrRequestOpen: the workspace already has an open request for the product.
	ErrRequestOpen = errors.New("a trial request is already open")
	// ErrNotFound: no such workspace / open request.
	ErrNotFound = errors.New("not found")
	// ErrVerticalConflict: the workspace already runs a different business system.
	ErrVerticalConflict = errors.New("workspace runs a different business system")
	// ErrPaidPlan: the product is live on a paid or lifetime row, which a trial
	// must never replace.
	ErrPaidPlan = errors.New("product is live on a paid or lifetime plan")
)

// Request is one owner request for a free trial of a product.
type Request struct {
	ID            string
	WorkspaceID   string
	SKU           string
	ShopName      string
	City          string
	WhatsAppPhone string // normalised: 91 + ten digits
	Note          string
	RequestedBy   string // auth user id, "" = unknown
	Status        string
	CreatedAt     time.Time
}

// AdminRequest is a request as the platform admin's inbox lists it.
type AdminRequest struct {
	Request
	OwnerID    string
	OwnerEmail string
}

// Grant is the outcome of starting or extending a trial.
type Grant struct {
	EndsAt   time.Time
	Vertical string // the workspace's vertical after the grant
	// OwnWhatsApp: the workspace has a live WhatsApp plan of its own, apart from
	// the trial product (which otherwise covers WhatsApp for the trial).
	OwnWhatsApp bool
}

// Clean sanitises and validates an owner's submission in place: tags and
// control characters are stripped (cleanText), the phone is normalised and must
// be an Indian mobile.
func (r *Request) Clean() error {
	r.ShopName, r.City, r.Note = cleanText(r.ShopName), cleanText(r.City), cleanText(r.Note)
	switch n := utf8.RuneCountInString(r.ShopName); {
	case n == 0:
		return invalid("shop name is required")
	case n > MaxShopNameRunes:
		return invalid("shop name is too long (max %d characters)", MaxShopNameRunes)
	}
	switch n := utf8.RuneCountInString(r.City); {
	case n == 0:
		return invalid("city is required")
	case n > MaxCityRunes:
		return invalid("city is too long (max %d characters)", MaxCityRunes)
	}
	if utf8.RuneCountInString(r.Note) > MaxNoteRunes {
		return invalid("note is too long (max %d characters)", MaxNoteRunes)
	}
	r.WhatsAppPhone = marketing.NormalizePhone(r.WhatsAppPhone)
	if !petshop.ReceiptPhoneOK(r.WhatsAppPhone) {
		return invalid("enter a 10-digit Indian mobile number starting with 6-9")
	}
	return nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// cleanText tidies owner-typed text for storage (rendering escapes anyway).
// A "<" starts a tag unless the next character is whitespace or an ASCII digit
// ("5 < 6", "<3" stay text); a tag runs to the next ">" or, if none, the end
// and is dropped whole. Then whitespace becomes a space, other control
// characters go, runs of spaces collapse to one, and the ends are trimmed.
func cleanText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '<' || !startsTag(s[i+1:]) {
			b.WriteByte(s[i])
			continue
		}
		end := strings.IndexByte(s[i+1:], '>')
		if end < 0 {
			break
		}
		i += end + 1
	}
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, b.String())), " ")
}

func startsTag(rest string) bool {
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsSpace(r) && (r < '0' || r > '9')
}

// ValidDays reports whether days is a grantable trial length.
func ValidDays(days int) bool { return days >= MinDays && days <= MaxDays }

// EndsAt is when a trial of days granted at now ends: 23:59:59 India time on
// the day `days` after today, so the shop keeps the whole last day.
func EndsAt(now time.Time, days int) time.Time {
	n := now.In(scheduler.IST)
	return time.Date(n.Year(), n.Month(), n.Day()+days, 23, 59, 59, 0, scheduler.IST)
}
