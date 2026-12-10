package petshop

import (
	"errors"
	"time"
)

// Settling a due bill: the customer pays a credit ("due") counter bill later
// (PET_API.md "Record a due bill as paid"). No message is ever sent for it.

var (
	// ErrBillCancelled: the bill was voided; it can't be paid.
	ErrBillCancelled = errors.New("this bill was cancelled")
	// ErrBillNotDue: the bill was paid at the counter (cash or UPI), never on due.
	ErrBillNotDue = errors.New("this bill was not on due")
)

// settleClockSkew is how far ahead of the server clock a client's paid_at may be.
const settleClockSkew = 5 * time.Minute

// SettleRequest is POST /api/pet/bills/{id}/payment.
type SettleRequest struct {
	Method Payment    `json:"method"`  // cash | upi
	PaidAt *time.Time `json:"paid_at"` // optional, RFC 3339; default now
}

// Normalize validates the request and returns when the money came in (now when
// paid_at is absent). That it is not before the bill is checked by the store.
func (r SettleRequest) Normalize(now time.Time) (time.Time, error) {
	if r.Method != PaymentCash && r.Method != PaymentUPI {
		return time.Time{}, invalid("method must be cash or upi")
	}
	if r.PaidAt == nil {
		return now, nil
	}
	if r.PaidAt.After(now.Add(settleClockSkew)) {
		return time.Time{}, invalid("paid_at can't be in the future")
	}
	return *r.PaidAt, nil
}

// ErrPaidBeforeBill (an ErrInvalid): paid_at is earlier than the bill itself.
var ErrPaidBeforeBill = invalid("paid_at can't be before the bill was made")
