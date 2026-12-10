// Package scheduler is the generic outbound message queue (migration 0053,
// PETSHOP_PLAN §4): "send template X to this customer at time T under consent
// category C". It has NO vertical knowledge — pet refills, grooming reminders and
// (later) clinic recalls are all just rows with a kind, a category and a payload.
//
// This package holds the types, the Store contract and the Worker that drains the
// queue; the Postgres implementation lives in internal/bot (scheduler_store.go),
// mirroring reputation.Store.
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Status is a row's lifecycle state. Open = Pending | Deferred (claimable once
// due, and the only states a dedupe_key replaces).
type Status string

const (
	StatusPending   Status = "pending"
	StatusSending   Status = "sending" // claimed by a worker; outcome not yet recorded
	StatusSent      Status = "sent"
	StatusFailed    Status = "failed"
	StatusDeferred  Status = "deferred" // pushed to a later due_at (quiet hours, 131049 …)
	StatusCancelled Status = "cancelled"
)

// ErrNotFound: no row with that id in the workspace, or the row is not in the
// state the transition requires (e.g. MarkScheduledSent on a row that isn't 'sending'),
// or EnqueueScheduled referenced a customer/subject outside the workspace. Fail closed.
var ErrNotFound = errors.New("scheduler: not found")

// ErrInvalid: EnqueueScheduled was called without a required field.
var ErrInvalid = errors.New("scheduler: invalid message")

// Message is one row of scheduled_messages.
type Message struct {
	ID                string          `json:"id"`
	WorkspaceID       string          `json:"workspace_id"`
	CustomerProfileID string          `json:"customer_profile_id"`
	SubjectID         string          `json:"subject_id,omitempty"` // '' = not about a subject
	Vertical          string          `json:"vertical"`             // the mode whose number sends it (scheduled_messages.vertical)
	Kind              string          `json:"kind"`                 // e.g. refill_due
	Category          string          `json:"category"`             // consent category: receipt | reminders
	TemplateKey       string          `json:"template_key"`
	Payload           json.RawMessage `json:"payload"` // JSON object; template variables etc.
	DueAt             time.Time       `json:"due_at"`
	Status            Status          `json:"status"`
	DedupeKey         string          `json:"dedupe_key,omitempty"` // '' = no dedupe
	Attempts          int             `json:"attempts"`             // real send attempts to Meta
	LastError         string          `json:"last_error,omitempty"` // code + short fixed reason only, ≤ 200 chars (store truncates); never bodies/PII
	WAMessageID       string          `json:"wa_message_id,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	SentAt            *time.Time      `json:"sent_at,omitempty"`
}

// Store is the queue's persistence contract. Every method except ClaimDueScheduled and
// ReapStaleScheduled is workspace-scoped; those two are the worker's cross-workspace
// operations (the rows they return carry their WorkspaceID, and every follow-up
// Mark* call is scoped by it).
type Store interface {
	WorkerStore
	// EnqueueScheduled inserts a pending row. With a DedupeKey, an existing OPEN row
	// (pending|deferred) of the same (workspace, customer, key) is overwritten in
	// place — content, due_at, status→pending, attempts→0 — and its id is kept.
	EnqueueScheduled(ctx context.Context, m Message) (Message, error)
	// CancelScheduled* move OPEN rows to 'cancelled' (reason kept in last_error); rows
	// already sending/sent are untouched. CancelScheduledByCustomer cancels one
	// mode's rows (vertical) for the customer; category '' = every category. Each
	// returns the number cancelled.
	CancelScheduled(ctx context.Context, wsID, id, reason string) error
	CancelScheduledBySubject(ctx context.Context, wsID, subjectID, reason string) (int, error)
	CancelScheduledByCustomer(ctx context.Context, wsID, profileID, vertical, category, reason string) (int, error)
	// GetScheduled / ListScheduledByCustomer are reads for the UI and tests.
	GetScheduled(ctx context.Context, wsID, id string) (Message, error)
	ListScheduledByCustomer(ctx context.Context, wsID, profileID string, limit int) ([]Message, error)
}

// WorkerStore is the slice of the queue the worker drives.
type WorkerStore interface {
	// ClaimDueScheduled atomically moves up to limit open rows with due_at <= asOf to
	// 'sending' (FOR UPDATE SKIP LOCKED) and returns them, oldest due first. Two
	// concurrent claimers never receive the same row.
	ClaimDueScheduled(ctx context.Context, asOf time.Time, limit int) ([]Message, error)
	// ReapStaleScheduled fails rows stuck in 'sending' longer than olderThan (worker crashed
	// between claim and outcome). At-most-once (accepted): they are NOT re-sent,
	// since the send may have gone out. Returns how many rows were reaped.
	ReapStaleScheduled(ctx context.Context, olderThan time.Duration) (int, error)
	// MarkScheduled* record a claimed row's outcome; each requires status='sending'.
	// attempts counts real calls to Meta only: Sent always counts one; Failed and
	// Deferred count one only when attempted (a check that stopped the send before
	// Meta was called is not an attempt); Cancelled never does.
	MarkScheduledSent(ctx context.Context, wsID, id, waMessageID string) error
	MarkScheduledFailed(ctx context.Context, wsID, id, reason string, attempted bool) error
	// MarkScheduledDeferred re-opens the row at until — unless a newer open row of
	// the same customer already holds its dedupe key, in which case it is
	// cancelled as ReasonSuperseded instead.
	MarkScheduledDeferred(ctx context.Context, wsID, id string, until time.Time, reason string, attempted bool) error
	MarkScheduledCancelled(ctx context.Context, wsID, id, reason string) error
}
