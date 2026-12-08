// Package petshop is the pet shop vertical's domain layer (PETSHOP_PLAN, slice 2):
// counter-bill pricing, the receipt's template parameters, the curated WhatsApp
// template pack and the reminders-consent buttons. Pure code + data — no
// persistence (internal/bot), no HTTP (internal/httpapi) and never an LLM call.
package petshop

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

// UndoWindow is how long after creation a counter bill can still be voided. The
// counter screen shows an 8-second Undo; the extra seconds absorb network latency.
// The receipt is queued due at creation + UndoWindow, so the worker never sends it
// while an undo is still possible.
const UndoWindow = 10 * time.Second

// Receipt queue identity (scheduled_messages.kind / dedupe_key prefix).
const (
	ReceiptKind         = "counter_receipt"
	ReceiptDedupePrefix = "receipt:"
)

// ReceiptDedupeKey ties a queued receipt to its bill (one receipt per bill).
func ReceiptDedupeKey(orderID string) string { return ReceiptDedupePrefix + orderID }

// Order-row markers for a counter bill.
const (
	OrderSource = "counter"
	// OrderStatus: a counter sale is handed over on the spot. The order is created
	// directly in this state and every lifecycle stage is pre-claimed, so no
	// order-lifecycle WhatsApp message ever fires for it.
	OrderStatus     = "delivered"
	OrderVoidStatus = "cancelled"
)

// Payment is how the counter sale was settled.
type Payment string

const (
	PaymentCash Payment = "cash"
	PaymentUPI  Payment = "upi"
	PaymentDue  Payment = "due" // on credit: recorded unpaid
)

// Valid reports whether p is a known payment method.
func (p Payment) Valid() bool { return p == PaymentCash || p == PaymentUPI || p == PaymentDue }

// PaymentStatus maps the method onto orders.payment_status.
func (p Payment) PaymentStatus() string {
	if p == PaymentDue {
		return "unpaid"
	}
	return "paid"
}

// Pet species (PETSHOP_PLAN §1: dog / cat / other).
var species = map[string]bool{"dog": true, "cat": true, "other": true}

// ValidSpecies reports whether s is an allowed pet type ("" = not given).
func ValidSpecies(s string) bool { return s == "" || species[s] }

var (
	// ErrInvalid: a request field is missing or out of range (message is user-facing).
	ErrInvalid = errors.New("invalid")
	// ErrBillNotFound: no counter bill with that id in the workspace.
	ErrBillNotFound = errors.New("bill not found")
	// ErrPetNotFound: a bill line names a pet that is not an active pet of this customer.
	ErrPetNotFound = errors.New("pet not found for this customer")
	// ErrUndoExpired: the undo window passed, or the receipt is already being sent.
	ErrUndoExpired = errors.New("too late to undo this bill")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// NewID returns a random RFC 4122 v4 UUID. A bill's id is minted before its
// insert so the receipt (which quotes the bill number) rides the same transaction.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("petshop: crypto/rand failed: " + err.Error())
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Reminders-consent buttons. The ids are what WhatsApp returns on a tap; every
// pet id starts with ButtonPrefix so the inbound flow can skip all other taps
// with one prefix check (and no DB read).
const (
	ButtonPrefix     = outbound.PetIDPrefix // reserved: outbound.Validate refuses it elsewhere
	ButtonRemindYes  = ButtonPrefix + "remind:yes"
	ButtonRemindNo   = ButtonPrefix + "remind:no"
	ButtonRemindStop = ButtonPrefix + "remind:stop"
)

// ConsentTap is the consent change a pet button asks for.
type ConsentTap int

const (
	TapNone   ConsentTap = iota
	TapGrant             // "Yes, remind me"
	TapRevoke            // "No thanks" / "Stop reminders" — reminders only, bills keep sending
)

// ParseConsentTap maps a tapped button id onto a consent change.
func ParseConsentTap(id string) ConsentTap {
	switch id {
	case ButtonRemindYes:
		return TapGrant
	case ButtonRemindNo, ButtonRemindStop:
		return TapRevoke
	}
	return TapNone
}

// Fixed customer copy (no LLM). The ask is a separate in-window message, never
// part of the receipt template, so the receipt stays a plain utility message.
const (
	consentAskBody  = "Would you like %s to remind you here on WhatsApp when it's time to restock or for your pet's care? You can stop anytime."
	ConsentYesReply = "Done! We'll remind you when it's time. Tap \"Stop reminders\" on any reminder to stop."
	ConsentNoReply  = "Okay, no reminders. You'll still get your bills here."
	fallbackShop    = "our shop"
)

// ConsentAsk is the in-window "Want reminders?" question with the two buttons.
func ConsentAsk(shop string) outbound.Message {
	return outbound.PlatformButtons(fmt.Sprintf(consentAskBody, shopName(shop)),
		outbound.Button{ID: ButtonRemindYes, Title: "Yes, remind me"},
		outbound.Button{ID: ButtonRemindNo, Title: "No thanks"})
}

// ConsentReply is the fixed acknowledgement for a consent tap.
func ConsentReply(t ConsentTap) string {
	if t == TapGrant {
		return ConsentYesReply
	}
	return ConsentNoReply
}

func shopName(s string) string {
	if s = ReceiptShopName(s); s == "" {
		return fallbackShop
	}
	return s
}
