package bot

import "github.com/memaddev/wabot/internal/llm"

// ConvoLog records the conversation and supplies recent history to the LLM.
// Two implementations exist: an in-memory one (file mode) and a Postgres-backed
// one (persists messages and dedupes inbound deliveries).
type ConvoLog interface {
	// RecordInbound stores a user message. It returns false if waMessageID was
	// already seen (a Meta retry) so the caller can skip re-processing.
	RecordInbound(botID, waID, body, waMessageID string) (isNew bool)
	// RecordOutbound stores a message we sent, tagged with its WhatsApp id so
	// later delivery/read status updates can be matched to it.
	RecordOutbound(botID, waID, body, waMessageID string)
	// UpdateStatus records sent|delivered|read|failed for a sent message.
	UpdateStatus(waMessageID, status string)
	// Flag marks a conversation as needing staff attention (e.g. an order or an
	// enquiry the bot escalated), with a short note shown in the dashboard.
	Flag(botID, waID, note string)
	// SetHandled clears the attention flag (e.g. after a staff member replies).
	SetHandled(botID, waID string)
	// History returns recent turns for (botID, waID), oldest first.
	History(botID, waID string) []llm.Message
}

// historyLimit bounds how many recent turns the LLM sees per conversation.
const historyLimit = 20

// StoredMessage is one persisted message (for the dashboard conversation view).
type StoredMessage struct {
	Direction string `json:"direction"` // "in" | "out"
	Body      string `json:"body"`
	Status    string `json:"status,omitempty"` // outbound: sent|delivered|read|failed
	CreatedAt string `json:"created_at"`
}

// ConversationSummary is one contact's thread for a bot (dashboard list).
type ConversationSummary struct {
	WaID           string `json:"wa_id"`
	LastMessage    string `json:"last_message"`
	LastAt         string `json:"last_at"`
	Count          int    `json:"count"`
	NeedsAttention bool   `json:"needs_attention"` // flagged order/enquiry awaiting staff
	Note           string `json:"note,omitempty"`  // summary of why it's flagged
}

// ConversationReader exposes stored conversations for the dashboard. Only the
// Postgres store implements it; file mode has no persisted history.
type ConversationReader interface {
	Conversations(botID string) ([]ConversationSummary, error)
	ConversationMessages(botID, waID string) ([]StoredMessage, error)
}
