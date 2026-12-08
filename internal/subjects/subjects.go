// Package subjects holds the subject types and Store contract (migration 0051,
// PETSHOP_PLAN §4). A subject is what a customer's purchases or visits are FOR —
// a pet now, a patient or member later (Kind). It always hangs off the unified
// customer spine (customer_profiles) and never carries its own phone or identity,
// so there is still exactly one profile per person.
//
// Leaf package (types + interface only); the Postgres implementation lives in
// internal/bot (subjects_store.go), mirroring internal/reputation.
package subjects

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Status is a subject's lifecycle state (CHECK in migration 0051).
type Status string

const (
	StatusActive   Status = "active"
	StatusInMemory Status = "in_memory" // passed away: reminders cancelled, history kept
	StatusArchived Status = "archived"  // hidden; history kept
)

// Valid reports whether st is a known status.
func (st Status) Valid() bool {
	return st == StatusActive || st == StatusInMemory || st == StatusArchived
}

// KindPet is the only kind in v1.
const KindPet = "pet"

// Field caps (the store refuses longer ones with ErrInvalid).
const (
	MaxNameRunes  = 80      // name and breed
	MaxAttrsBytes = 4 << 10 // the free-form attrs JSON object
)

var (
	// ErrNotFound: no such subject in the workspace, or the customer profile is
	// not in the workspace. Fail closed.
	ErrNotFound = errors.New("subjects: not found")
	// ErrInvalid: a required field is missing or malformed.
	ErrInvalid = errors.New("subjects: invalid subject")
)

// Subject is one row of subjects.
type Subject struct {
	ID                string          `json:"id"`
	WorkspaceID       string          `json:"workspace_id"`
	CustomerProfileID string          `json:"customer_profile_id"`
	Kind              string          `json:"kind"`
	Name              string          `json:"name"`
	Species           string          `json:"species"`
	Breed             string          `json:"breed"`
	Birthday          string          `json:"birthday,omitempty"` // YYYY-MM-DD, or empty
	Status            Status          `json:"status"`
	Attrs             json.RawMessage `json:"attrs"` // JSON object
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// Store is the subjects persistence contract. Every method is workspace-scoped.
type Store interface {
	// CreateSubject adds a subject for a customer of wsID (empty Kind = pet,
	// empty Status = active).
	CreateSubject(ctx context.Context, wsID string, s Subject) (Subject, error)
	GetSubject(ctx context.Context, wsID, id string) (Subject, error)
	// ListSubjectsByProfile: a customer's subjects, active first, then by name.
	ListSubjectsByProfile(ctx context.Context, wsID, profileID string) ([]Subject, error)
	// UpdateSubject edits name/species/breed/birthday/attrs only — never kind,
	// owner or status.
	UpdateSubject(ctx context.Context, wsID string, s Subject) (Subject, error)
	// SetSubjectStatus is the ONLY status writer. Leaving active cancels the
	// subject's open scheduled messages in the same transaction; returns how many.
	SetSubjectStatus(ctx context.Context, wsID, id string, st Status) (int, error)
	// DeleteSubject hard-deletes (its queued messages cascade). Prefer archiving.
	DeleteSubject(ctx context.Context, wsID, id string) error
}
