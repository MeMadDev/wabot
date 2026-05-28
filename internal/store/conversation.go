// Package store holds conversation state. Phase 0 keeps the last N turns per
// contact in memory; Phase 1 replaces this with a Postgres-backed store while
// preserving the same method set.
package store

import (
	"sync"

	"github.com/logyai/wabot/internal/llm"
)

// ConversationStore keeps a bounded rolling history per contact (keyed by the
// WhatsApp id, "wa_id").
type ConversationStore struct {
	mu      sync.Mutex
	maxTurn int
	history map[string][]llm.Message
}

// NewConversationStore creates an in-memory store retaining maxTurns messages
// per contact.
func NewConversationStore(maxTurns int) *ConversationStore {
	if maxTurns <= 0 {
		maxTurns = 20
	}
	return &ConversationStore{
		maxTurn: maxTurns,
		history: make(map[string][]llm.Message),
	}
}

// History returns a copy of the stored turns for a contact.
func (s *ConversationStore) History(waID string) []llm.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.history[waID]
	out := make([]llm.Message, len(src))
	copy(out, src)
	return out
}

// Append records a message and trims to the retention window.
func (s *ConversationStore) Append(waID string, role llm.Role, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := append(s.history[waID], llm.Message{Role: role, Text: text})
	if len(h) > s.maxTurn {
		h = h[len(h)-s.maxTurn:]
	}
	s.history[waID] = h
}
