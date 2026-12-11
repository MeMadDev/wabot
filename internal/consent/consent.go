// Package consent holds per-category messaging consent types and the Store
// contract (migration 0054, PETSHOP_PLAN §3). One row = the CURRENT state for
// (workspace, customer, category); no row = never asked = NOT granted.
//
// Send-time rules the scheduler worker applies (PM decisions, 2026-12-07):
//   - CategoryReminders needs a granted row AND no WhatsApp opt-out for the
//     message's mode.
//   - CategoryReceipt needs NO consent row: the customer handing over their
//     number at the counter for the bill is the basis. A reminders STOP does not
//     block receipts (PETSHOP_PLAN §2); a WhatsApp opt-out for the mode does: a
//     STOP typed to that mode's number (contact_opt_outs, founder 2026-12-10) or
//     a legacy all-mode opt-out from before modes existed (marketing_contacts
//     opted_out, or a CategoryWhatsApp revoke). bot.OptedOutOfMode checks all.
//
// Leaf package (types + interface only); the Postgres implementation lives in
// internal/bot (consent_store.go), mirroring internal/reputation.
package consent

import (
	"context"
	"errors"
	"time"
)

// Status is the consent state (CHECK in migration 0054).
type Status string

const (
	StatusGranted Status = "granted"
	StatusRevoked Status = "revoked"
)

// Categories (open text in the DB; these are the v1 values).
const (
	CategoryReceipt   = "receipt"
	CategoryReminders = "reminders"
	// CategoryWhatsApp is the customer's full WhatsApp opt-out (a typed STOP),
	// kept here as well as in marketing_contacts: only a stop_keyword /
	// customer_tap source may write it back to granted, so no staff edit of
	// the contact list can undo it. Never granted by staff.
	CategoryWhatsApp = "whatsapp"
)

// Source is how a consent state was captured. Allow-listed in code.
type Source string

const (
	// SourceCustomerTap: the customer's own "Yes, remind me" / "Stop reminders"
	// tap — the founder-decided basis for reminders (PETSHOP_PLAN §7.2).
	SourceCustomerTap Source = "customer_tap"
	// SourceCounterVerbal: staff recorded a verbal yes at the counter (interim,
	// until the customer replies once and can tap).
	SourceCounterVerbal Source = "counter_verbal"
	// SourceStopKeyword: the customer typed STOP / "band karo".
	SourceStopKeyword Source = "stop_keyword"
	// SourceOwner: the owner changed it from the CRM.
	SourceOwner Source = "owner"
	// SourceCustomerStart: the customer texted START after a STOP, which turned
	// back on the reminders consent that STOP had turned off (founder
	// 2026-12-11). Written only by the START handler's store (bot
	// ClearModeOptOut), never through SetConsent, so it is not in Known.
	SourceCustomerStart Source = "customer_start"
)

// Known reports whether src is an allowed SetConsent source.
func (src Source) Known() bool {
	switch src {
	case SourceCustomerTap, SourceCounterVerbal, SourceStopKeyword, SourceOwner:
		return true
	}
	return false
}

var (
	// ErrNotFound: the customer profile is not in the workspace.
	ErrNotFound = errors.New("consent: not found")
	// ErrInvalid: missing field, unknown status or unknown source.
	ErrInvalid = errors.New("consent: invalid")
	// ErrLocked: the customer revoked this category themselves; only their own
	// tap (SourceCustomerTap) can grant it again — never staff or the owner.
	ErrLocked = errors.New("consent: revoked by the customer; only the customer can re-grant")
)

// Consent is one row of contact_consents.
type Consent struct {
	WorkspaceID       string    `json:"workspace_id"`
	CustomerProfileID string    `json:"customer_profile_id"`
	Category          string    `json:"category"`
	Status            Status    `json:"status"`
	Source            Source    `json:"source"`
	CapturedBy        string    `json:"captured_by,omitempty"` // staff user id, or empty
	CapturedAt        time.Time `json:"captured_at"`
}

// Store is the consent persistence contract. Every method is workspace-scoped.
type Store interface {
	// GetConsent: found=false (no error) when the customer was never asked.
	GetConsent(ctx context.Context, wsID, profileID, category string) (c Consent, found bool, err error)
	// HasConsent: true only for a granted row.
	HasConsent(ctx context.Context, wsID, profileID, category string) (bool, error)
	ListConsents(ctx context.Context, wsID, profileID string) ([]Consent, error)
	// SetConsent upserts the current state. A revoke also cancels the customer's
	// open scheduled messages of that category (same transaction) and returns how
	// many. Re-granting a customer's own revoke from a non-customer source is ErrLocked.
	SetConsent(ctx context.Context, c Consent) (Consent, int, error)
}
