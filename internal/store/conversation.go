// Package store holds conversation state for file mode. It keeps the last N
// turns per (bot, contact) in memory and dedupes inbound WhatsApp message ids.
// The Postgres store provides the same behavior with persistence; both satisfy
// bot.ConvoLog.
package store

import (
	"sync"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/llm"
)

// ConversationStore is an in-memory bot.ConvoLog implementation.
type ConversationStore struct {
	mu        sync.Mutex
	maxTurn   int
	history   map[string][]llm.Message // key: botID|waID
	seen      map[string]bool          // dedup of inbound wa_message_id
	seenOrder []string                 // FIFO to cap the seen set
}

// NewConversationStore creates an in-memory store retaining maxTurns per contact.
func NewConversationStore(maxTurns int) *ConversationStore {
	if maxTurns <= 0 {
		maxTurns = 20
	}
	return &ConversationStore{
		maxTurn: maxTurns,
		history: make(map[string][]llm.Message),
		seen:    make(map[string]bool),
	}
}

func key(botID, waID string) string { return botID + "|" + waID }

// RecordInbound stores a user message; returns false if waMessageID was already
// seen (a Meta retry). The channel and campaign stamp are ignored in memory
// (file mode has no inbox or campaign analytics); Postgres persists them.
func (s *ConversationStore) RecordInbound(botID, waID, body, waMessageID, _, _ string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if waMessageID != "" {
		if s.seen[waMessageID] {
			return false
		}
		s.seen[waMessageID] = true
		s.seenOrder = append(s.seenOrder, waMessageID)
		if len(s.seenOrder) > 2000 { // cap memory
			old := s.seenOrder[0]
			s.seenOrder = s.seenOrder[1:]
			delete(s.seen, old)
		}
	}
	s.appendLocked(botID, waID, llm.RoleUser, body)
	return true
}

// RecordOutbound stores a message we sent. The wamid/status are ignored in
// memory (file mode has no conversation viewer); Postgres tracks them.
func (s *ConversationStore) RecordOutbound(botID, waID, body, _, _ string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLocked(botID, waID, llm.RoleAssistant, body)
}

// RecordOutboundMedia records an outbound media message; file mode keeps only the
// placeholder body in history (it has no inbox to render media). Postgres persists
// the media columns.
func (s *ConversationStore) RecordOutboundMedia(botID, waID, body, _, _, _, _, _, _ string, _ int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLocked(botID, waID, llm.RoleAssistant, body)
}

// UpdateStatus is a no-op in memory.
func (s *ConversationStore) UpdateStatus(_, _, _ string) {}

// Flag / SetHandled / AddUsage are no-ops in memory (file mode has no dashboard).
func (s *ConversationStore) Flag(_, _, _, _, _, _ string) {}
func (s *ConversationStore) SetHandled(_, _ string)       {}
func (s *ConversationStore) AddUsage(_ string, _ int)     {}

// IsPaused / SetPaused: per-conversation pause is a dashboard/staff-takeover
// feature backed by Postgres. File mode has no inbox, so a thread is never paused
// (with the default auto-resume window) and pausing is a no-op.
func (s *ConversationStore) IsPaused(_, _ string) (bot.PauseState, error) {
	return bot.PauseState{ResumeMinutes: bot.DefaultPauseResumeMinutes}, nil
}
func (s *ConversationStore) SetPaused(_, _ string, _ bool) error { return nil }

// History returns a copy of the stored turns for (botID, waID).
func (s *ConversationStore) History(botID, waID string) []llm.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.history[key(botID, waID)]
	out := make([]llm.Message, len(src))
	copy(out, src)
	return out
}

func (s *ConversationStore) appendLocked(botID, waID string, role llm.Role, text string) {
	k := key(botID, waID)
	h := append(s.history[k], llm.Message{Role: role, Text: text})
	if len(h) > s.maxTurn {
		h = h[len(h)-s.maxTurn:]
	}
	s.history[k] = h
}
