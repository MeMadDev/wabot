package bot

import (
	"time"

	"github.com/memaddev/wabot/internal/llm"
)

// ConvoLog records the conversation and supplies recent history to the LLM.
// Two implementations exist: an in-memory one (file mode) and a Postgres-backed
// one (persists messages and dedupes inbound deliveries).
type ConvoLog interface {
	// RecordInbound stores a user message on the given channel ("whatsapp"|"web").
	// It returns false if waMessageID was already seen (a Meta retry) so the
	// caller can skip re-processing. campaignID is the last-touch marketing
	// campaign attributed to this message ("" = none); only the Postgres store
	// persists it (the on-conflict dedup means a retry can never double-stamp).
	RecordInbound(botID, waID, body, waMessageID, channel, campaignID string) (isNew bool)
	// RecordOutbound stores a message we sent on the given channel, tagged with
	// its WhatsApp id so later delivery/read status updates can be matched to it.
	RecordOutbound(botID, waID, body, waMessageID, channel string)
	// RecordOutboundMedia stores an outbound media message (staff sent an image or
	// PDF from the inbox). It persists the same columns as RecordOutbound plus the
	// media metadata (kind is "image"|"document", url is our stored public copy,
	// name is the filename, size is bytes, mime is the content type). body is a
	// short placeholder (e.g. "📎 report.pdf") so readers that ignore the media
	// columns still show something.
	RecordOutboundMedia(botID, waID, body, waMessageID, channel, mediaType, mediaURL, mediaName, mediaMime string, mediaSize int64)
	// UpdateStatus records sent|delivered|read|failed for a sent message; reason
	// carries Meta's failure explanation (empty unless status == "failed").
	UpdateStatus(waMessageID, status, reason string)
	// Flag records an order/enquiry event for staff (kind is "order" or
	// "enquiry"), shown in the dashboard. intent is the buying-intent signal
	// (none|low|medium|high, "" = unclassified) used to rank enquiries.
	// campaignID attributes the event to the marketing campaign whose inbound
	// message produced it ("" = none).
	Flag(botID, waID, kind, note, intent, campaignID string)
	// SetHandled marks a conversation's open events handled (e.g. after a staff
	// member replies).
	SetHandled(botID, waID string)
	// IsPaused returns the staff-pause snapshot for this (bot, contact) thread —
	// paused flag, when the pause was set, and the workspace's auto-resume window
	// — in one lookup (a single query on the reply path). Postgres-backed; file
	// mode always returns not-paused with the default window. An error must be
	// treated as not-paused by the caller so a lookup failure never blocks a live
	// reply.
	IsPaused(botID, waID string) (PauseState, error)
	// SetPaused pauses (true) or resumes (false) the bot for one (bot, contact)
	// thread. It UPSERTs the conversation_state row so a thread with no prior row
	// can still be paused. Postgres-backed; a no-op in file mode.
	SetPaused(botID, waID string, paused bool) error
	// AddUsage adds LLM tokens used to the bot's running total.
	AddUsage(botID string, tokens int)
	// History returns recent turns for (botID, waID), oldest first.
	History(botID, waID string) []llm.Message
}

// historyLimit bounds how many recent turns the LLM sees per conversation.
// This is the dominant lever on per-reply INPUT tokens: the whole window is
// re-sent on every call. 12 turns (~6 exchanges) keeps enough context for a
// support/sales chat while cutting tokens vs. a larger window. The bot's
// behaviour prompt + template/product catalogue carry the durable context, so
// trimming old chatter costs little quality.
const historyLimit = 12

// CostPerMillionTokens is the blended ₹/1M-tokens rate used to ESTIMATE a bot's
// LLM cost from its total token count (set from LLM_COST_PER_MTOK at startup;
// default approximates gemini-2.5-flash blended input+output in INR). Total
// tokens are tracked (not split), so the cost is an estimate, shown as such.
var CostPerMillionTokens = 15.0

// PauseState is one thread's staff-pause snapshot plus the owning workspace's
// auto-resume window, fetched together so the reply path pays a single query.
type PauseState struct {
	Paused bool      // staff paused the AI on this thread
	Since  time.Time // when the pause was set (zero when not paused)
	// ResumeMinutes is the workspace's pause_resume_minutes setting. Consumers
	// must treat <=0 as DefaultPauseResumeMinutes (live-path safety: a degraded
	// value can shorten nothing and never blocks a reply).
	ResumeMinutes int
}

// StoredMessage is one persisted message (for the dashboard conversation view).
type StoredMessage struct {
	Direction   string `json:"direction"` // "in" | "out"
	Body        string `json:"body"`
	Status      string `json:"status,omitempty"`       // outbound: sent|delivered|read|failed
	ErrorReason string `json:"error_reason,omitempty"` // why a failed message failed (Meta)
	CreatedAt   string `json:"created_at"`
	// Media (staff-sent image/PDF). MediaType is ""|"image"|"document"; "" means a
	// plain text message and the fields below are empty (unchanged behaviour).
	MediaType string `json:"media_type,omitempty"`
	MediaURL  string `json:"media_url,omitempty"`  // our stored public copy of the file
	MediaName string `json:"media_name,omitempty"` // original filename (document card)
	MediaSize int64  `json:"media_size,omitempty"` // bytes (for "PDF · 1.2 MB")
	MediaMime string `json:"media_mime,omitempty"` // e.g. image/jpeg, application/pdf
}

// ConversationSummary is one contact's thread for a bot (dashboard list).
type ConversationSummary struct {
	WaID string `json:"wa_id"`
	// Name is the contact's spine customer_profiles.name (WhatsApp push name,
	// order/import/review data — whichever was recorded first), "" when unknown.
	Name           string `json:"name,omitempty"`
	LastMessage    string `json:"last_message"`
	LastAt         string `json:"last_at"`
	Count          int    `json:"count"`
	NeedsAttention bool   `json:"needs_attention"`     // flagged order/enquiry awaiting staff
	Note           string `json:"note,omitempty"`      // summary of why it's flagged
	BotPaused      bool   `json:"bot_paused"`          // staff paused the AI on this thread
	PausedAt       string `json:"paused_at,omitempty"` // RFC3339 when the pause was set
	// Media of the LAST message (empty for a text last-message, so the list shows
	// last_message as today). The list derives a "📷 Photo"/"📄 file.pdf" preview from
	// these instead of a placeholder body.
	MediaType string `json:"media_type,omitempty"` // ""|image|document
	MediaName string `json:"media_name,omitempty"` // filename (document card)
}

// Event is an order or enquiry surfaced for staff.
type Event struct {
	ID   int64  `json:"id"`
	WaID string `json:"wa_id"`
	// Name is the contact's spine customer_profiles.name, "" when unknown.
	Name    string `json:"name,omitempty"`
	Kind    string `json:"kind"` // order | enquiry | complaint
	Summary string `json:"summary"`
	Intent  string `json:"intent,omitempty"` // none|low|medium|high ("" = unclassified)
	Status  string `json:"status"`           // new | handled
	// OrderID links the event to the orders-table row it produced (lead→order
	// conversion, migration 0032). Nil for events with no recorded order.
	OrderID   *string `json:"order_id,omitempty"`
	CreatedAt string  `json:"created_at"`
}

// BotStats are the dashboard overview counters for a bot.
type BotStats struct {
	Conversations int     `json:"conversations"`
	Orders        int     `json:"orders"`
	Enquiries     int     `json:"enquiries"`
	NeedsReply    int     `json:"needs_reply"` // conversations waiting — see metrics.go
	HotLeads      int     `json:"hot_leads"`   // open high-intent events — see metrics.go
	Tokens        int     `json:"tokens"`
	Calls         int     `json:"calls"`           // number of LLM calls
	Cost          float64 `json:"cost"`            // estimated ₹ (tokens × CostPerMillionTokens)
	Broadcasts    int     `json:"broadcasts_sent"` // WhatsApp campaign messages sent (workspace-scoped)
}

// ConversationReader exposes stored conversations + events + stats for the
// dashboard. Only the Postgres store implements it; file mode has none.
type ConversationReader interface {
	Conversations(botID string) ([]ConversationSummary, error)
	ConversationMessages(botID, waID string) ([]StoredMessage, error)
	Events(botID string) ([]Event, error)
	HandleEvent(botID string, eventID int64) error
	Stats(botID string) (BotStats, error)
}

// RecentConversation is one row of the dashboard's cross-bot recent activity.
type RecentConversation struct {
	BotID          string `json:"bot_id"`
	WaID           string `json:"wa_id"`
	LastMessage    string `json:"last_message"`
	LastAt         string `json:"last_at"`
	NeedsAttention bool   `json:"needs_attention"`
	// Name is the customer profile name (seeded from the WhatsApp push name), ""
	// when unknown — the UI then shows a masked phone, never the bare number.
	Name string `json:"name,omitempty"`
}

// DashboardStats are platform-wide totals shown on the main dashboard.
type DashboardStats struct {
	Bots           int `json:"bots"`
	ActiveBots     int `json:"active_bots"`
	Conversations  int `json:"conversations"`
	Products       int `json:"products"`
	Orders         int `json:"orders"`          // WhatsApp bot-flagged order events
	CommerceOrders int `json:"commerce_orders"` // real storefront/checkout orders (web + WhatsApp) from the orders table
	Enquiries      int `json:"enquiries"`
	NeedsReply     int `json:"needs_reply"` // conversations waiting — see metrics.go
	// OpenWhatsAppOrders counts open (unhandled) WhatsApp order/booking events the
	// bot flagged — they live in Leads, not the orders table.
	OpenWhatsAppOrders int `json:"open_whatsapp_orders"`
	// HotLeads counts open (status='new') events with intent='high' — the same
	// predicate the Leads page's "hot" filter uses.
	HotLeads int                  `json:"hot_leads"`
	Tokens   int                  `json:"tokens"`
	Cost     float64              `json:"cost"` // estimated ₹
	Recent   []RecentConversation `json:"recent"`
}

// DashboardReader supplies the cross-bot aggregate stats. Only the Postgres
// store implements it; file mode has none.
type DashboardReader interface {
	AggregateStats() (DashboardStats, error)
}

// PublicDailyMessageCap bounds public (unauthenticated) messages per bot per day
// — a durable circuit breaker against runaway LLM cost on the link/widget.
const PublicDailyMessageCap = 500

// PublicUsageStore tracks/limits the public channel's daily usage per bot. Only
// the Postgres store implements it.
type PublicUsageStore interface {
	// ReservePublicSlot ATOMICALLY counts one public message for today and returns
	// the new running count. The caller refuses (no LLM call) when the returned
	// count exceeds PublicDailyMessageCap — doing the increment first closes the
	// check-then-act race that would otherwise let concurrent requests overshoot.
	ReservePublicSlot(botID string) (count int, err error)
	// AddPublicTokens adds token usage for today (recorded after the reply).
	AddPublicTokens(botID string, tokens int)
}
