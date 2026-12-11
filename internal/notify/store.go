package notify

import (
	"context"
	"errors"
	"time"
)

// Suppressed reasons (notifications.suppressed_reason, migration 0065).
const (
	ReasonQuiet     = "quiet"
	ReasonThrottled = "throttled"
	ReasonDisabled  = "disabled"
	ReasonNoDevice  = "no_device"
	ReasonFailed    = "failed"
)

// ChannelWebPush is the only push_subscriptions.channel in v1.
const ChannelWebPush = "webpush"

var (
	// ErrNotFound: no such row in this workspace (also for a malformed id).
	ErrNotFound = errors.New("notify: not found")
	// ErrEndpointTaken: the endpoint is registered to another owner and the
	// caller could not prove it holds that subscription (keys differ).
	ErrEndpointTaken = errors.New("notify: device registered to another account")
	// ErrWorkspaceMismatch: a write named a workspace that does not own the row.
	ErrWorkspaceMismatch = errors.New("notify: row belongs to another workspace")
)

// Subscription is one device (push_subscriptions row). Endpoint and keys are
// never sent back to the CRM (json "-").
type Subscription struct {
	ID            string     `json:"id"`
	WorkspaceID   string     `json:"-"`
	UserID        string     `json:"-"`
	Channel       string     `json:"channel"`
	Endpoint      string     `json:"-"`
	P256dh        string     `json:"-"`
	Auth          string     `json:"-"`
	DeviceLabel   string     `json:"device_label"`
	CreatedAt     time.Time  `json:"created_at"`
	LastSuccessAt *time.Time `json:"last_success_at"`
	FailCount     int        `json:"fail_count"`
	DisabledAt    *time.Time `json:"disabled_at"`
}

// Notification is one notifications row.
type Notification struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"-"`
	UserID           string     `json:"-"`
	Event            string     `json:"event"`
	BotID            string     `json:"bot_id,omitempty"`
	WaID             string     `json:"wa_id,omitempty"`
	Title            string     `json:"title"`
	Body             string     `json:"body"`
	URL              string     `json:"url"`
	CreatedAt        time.Time  `json:"created_at"`
	PushedAt         *time.Time `json:"pushed_at"`
	SuppressedReason string     `json:"suppressed_reason,omitempty"`
	ReadAt           *time.Time `json:"read_at"`
}

// Pending is an unpushed quiet-hours row awaiting the end-of-window summary.
type Pending struct {
	ID          string
	WorkspaceID string
	UserID      string
}

// Store is what the Notifier worker needs. PGStore implements it (plus the
// owner/admin API methods S2b's handlers call).
type Store interface {
	WorkspaceOwner(ctx context.Context, workspaceID string) (string, error)
	GetSettings(ctx context.Context, userID string) (Settings, error)
	InsertNotification(ctx context.Context, n Notification) (id string, inserted bool, err error)
	SetDelivery(ctx context.Context, id, suppressedReason string) error
	LiveSubscriptions(ctx context.Context, userID string) ([]Subscription, error)
	MarkSendSuccess(ctx context.Context, id string) error
	MarkSendFailure(ctx context.Context, id string, gone bool) (disabled bool, err error)
	QuietPending(ctx context.Context, since time.Time) ([]Pending, error)
	InsertSummary(ctx context.Context, n Notification, foldIDs []string) (id string, err error)
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

// MaxDevices is how many devices one owner keeps; registering one more evicts
// the oldest (bounds a stolen session's fan-out and the table).
const MaxDevices = 10

// MaxFailures disables a device after this many failures in a row (plan §3.4).
const MaxFailures = 3

// Retention is how long notifications rows are kept (personal data).
const Retention = 30 * 24 * time.Hour
