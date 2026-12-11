// Package notify pings a business owner's phone when a customer needs them
// (docs/plans/MOBILE_APP_PLAN.md §3). Events come from the reply path as small
// values on a bounded queue (Notifier.Enqueue never blocks); a worker applies
// the owner's settings, quiet hours (Asia/Kolkata) and throttles, writes the
// in-app notifications row and sends Web Push (package webpush). Zero LLM
// tokens: every title and body is a template filled in code.
package notify

import "strings"

// Event keys: the notifications.event values (migration 0065).
const (
	EventWaiting      = "waiting"
	EventHotLead      = "hot_lead"
	EventOrder        = "order"
	EventComplaint    = "complaint"
	EventBotStopped   = "bot_stopped"
	EventEveryMessage = "every_message"
	EventSummary      = "summary"  // end-of-quiet-hours digest
	EventOverflow     = "overflow" // "N more customers are waiting"
	EventTest         = "test"     // owner's "Send a test notification"
)

// Sources an event can come from. Only real customer channels notify.
const (
	SourceWhatsApp  = "whatsapp"
	SourceInstagram = "instagram"
	SourceWeb       = "web"  // public chat link / site widget
	SourceTest      = "test" // the owner's own test chat: never notifies
)

// Flag kinds and intents as ConvoLog.Flag receives them (internal/bot).
const (
	flagOrder     = "order"
	flagComplaint = "complaint"
	intentHigh    = "high"
)

// Stop reasons for EventBotStopped.
const (
	StopLimitReached = "limit"    // monthly message limit used up
	StopNotLive      = "not_live" // plan not live / WhatsApp not paid or granted
)

// The owner's test chat (Processor.TestReply / TestReplyFor) never calls
// ConvoLog, so it produces no Flag and no event at all; SourceTest is a
// second guard for any caller that does pass a test-chat event.

// Event is one thing that happened on the reply path. The ConvoLog decorator
// (S2b) fills it from a Flag call; the Alerter fills a bot_stopped one.
type Event struct {
	// Key is set for events that are not a Flag: EventBotStopped,
	// EventEveryMessage. Empty = classify from Kind / Intent.
	Key         string
	BotID       string
	WorkspaceID string // optional; resolved from BotID when empty
	WaID        string // the customer's chat id (phone for WhatsApp)
	Kind        string // Flag kind: order | enquiry | complaint
	Intent      string // Flag intent: none | low | medium | high | ""
	Note        string // Flag note (staff summary); preview fallback
	Text        string // the customer's own message, when the caller has it
	Source      string // SourceWhatsApp | SourceInstagram | SourceWeb | SourceTest
	StopReason  string // StopLimitReached | StopNotLive (bot_stopped only)
}

// Classify maps an event to its notification key, or "" when it must never
// notify (the owner's test chat, an unknown key). A Flag maps as plan §3.3:
// order → order, complaint → complaint, intent high → hot_lead, anything else
// (unanswered, photo / voice note, fallback reply, paused chat written to) →
// waiting.
func Classify(e Event) string {
	if e.Source == SourceTest {
		return ""
	}
	switch e.Key {
	case EventBotStopped, EventEveryMessage:
		return e.Key
	case "":
	default:
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(e.Kind)) {
	case flagOrder:
		return EventOrder
	case flagComplaint:
		return EventComplaint
	}
	if strings.EqualFold(strings.TrimSpace(e.Intent), intentHigh) {
		return EventHotLead
	}
	return EventWaiting
}

// SourceFromPeer infers the channel from a chat id: the public widget uses
// "web:<session>" peers, Instagram "ig:<igsid>"; anything else is WhatsApp.
func SourceFromPeer(waID string) string {
	switch {
	case strings.HasPrefix(waID, "web:"):
		return SourceWeb
	case strings.HasPrefix(waID, "ig:"):
		return SourceInstagram
	}
	return SourceWhatsApp
}
