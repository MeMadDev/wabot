package bot

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/products"
)

// MaxWorkspaceNameRunes caps the business name (it is printed in customer
// messages: order updates, pet shop receipts).
const MaxWorkspaceNameRunes = 80

// CleanWorkspaceName is a business name as stored: control and format
// characters (newlines, bidi overrides, zero-width marks) removed, whitespace
// collapsed, capped at MaxWorkspaceNameRunes. Links and numbers are kept — a
// receipt strips those itself (petshop.ReceiptShopName).
func CleanWorkspaceName(s string) string {
	s = strings.Join(strings.Fields(outbound.StripControl(s)), " ")
	if r := []rune(s); len(r) > MaxWorkspaceNameRunes {
		s = strings.TrimSpace(string(r[:MaxWorkspaceNameRunes]))
	}
	return s
}

// Workspace is the top-level tenant boundary. Every Supabase user gets one
// workspace (1:1 now; relaxed to 1:many for teams/agencies in a future phase).
// Bots, products, events, and messages all belong to a workspace via the bot
// chain — only bots carry workspace_id directly; everything else joins through it.
type Workspace struct {
	ID      string `json:"id"`
	OwnerID string `json:"owner_id"`
	Name    string `json:"name"`
	Plan    string `json:"plan"` // free_trial | starter | growth | pro
	// PauseResumeMinutes is the AI auto-resume window: after staff take over a
	// WhatsApp thread the bot stays silent this many minutes, then resumes. It is
	// read at expiry-check time, so changing it applies to already-paused threads.
	PauseResumeMinutes int `json:"pause_resume_minutes"`
	// Vertical is the business system the workspace runs (migration 0050):
	// VerticalNone ("") = the generic product, exactly today's behaviour. Read-only
	// here — SetWorkspaceVertical (admin) and AdoptWorkspaceVertical (self-serve,
	// set-if-empty) are the ONLY writers (UpdateWorkspace ignores it).
	Vertical  string    `json:"vertical"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Verticals. knownVerticals mirrors the CHECK in migration 0050 — adding one
// needs both a new migration and an entry here.
const (
	VerticalNone    = ""
	VerticalPetShop = "pet_shop"
)

var knownVerticals = map[string]bool{VerticalNone: true, VerticalPetShop: true}

// IsKnownVertical reports whether v is an allowed workspaces.vertical value.
func IsKnownVertical(v string) bool { return knownVerticals[v] }

// KnownVerticals lists every mode ("" first), for the few cross-mode readers
// (the profile backfill) that must look at all of them.
func KnownVerticals() []string {
	out := make([]string, 0, len(knownVerticals))
	for v := range knownVerticals {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// verticalSKUs maps each vertical to the price-book product that entitles it.
var verticalSKUs = map[string]products.SKU{VerticalPetShop: products.PetShop}

// VerticalSKU returns the product SKU that entitles vertical (ok=false for none).
func VerticalSKU(vertical string) (products.SKU, bool) {
	sku, ok := verticalSKUs[vertical]
	return sku, ok
}

// ErrUnknownVertical: SetWorkspaceVertical got a value outside the known set.
var ErrUnknownVertical = errors.New("unknown vertical")

// Workspace.PauseResumeMinutes policy. The DB CHECK (migration 0028) only guards
// the stable invariant (>0); these tunable product bounds are enforced in code on
// PUT /api/workspace so changing them never needs a migration.
const (
	// DefaultPauseResumeMinutes (12h) matches the pre-0028 fixed pauseTimeout and
	// the column default; it is also the fallback whenever the workspace value
	// can't be read (file mode, lookup error) so a store failure never changes
	// live-bot behaviour.
	DefaultPauseResumeMinutes = 720
	MinPauseResumeMinutes     = 15
	MaxPauseResumeMinutes     = 10080 // 7 days
)

// WorkspaceStore is the persistence contract for workspace management.
// Implemented by PostgresStore; FileStore has no real workspace support (dev
// mode — just ignores the workspace dimension).
type WorkspaceStore interface {
	// GetOrCreateWorkspace returns the workspace for ownerID, creating a
	// free-trial workspace if none exists yet. Safe to call on every request.
	GetOrCreateWorkspace(ownerID string) (Workspace, error)

	// GetWorkspace fetches by workspace ID.
	GetWorkspace(id string) (Workspace, error)

	// UpdateWorkspace saves name/plan/pause-window changes and returns the
	// updated record. PauseResumeMinutes must be >0 (the DB CHECK rejects 0, so a
	// caller passing an unpopulated Workspace fails loudly instead of corrupting
	// the setting) — read-modify-write from GetWorkspace.
	UpdateWorkspace(ws Workspace) (Workspace, error)

	// ListWorkspaces returns all workspaces (platform admin only).
	ListWorkspaces() ([]Workspace, error)
}

// WorkspaceDashboardReader returns aggregate stats scoped to one workspace.
// Complements DashboardReader (platform-wide) for the per-user dashboard.
type WorkspaceDashboardReader interface {
	AggregateStatsByWorkspace(workspaceID, vertical string) (DashboardStats, error)
}

// AdminWorkspaceDetail is a rich workspace view for the platform admin panel:
// owner identity + all bots + computed channel connection statuses.
type AdminWorkspaceDetail struct {
	ID             string      `json:"id"`
	OwnerID        string      `json:"owner_id"`
	OwnerEmail     string      `json:"owner_email"`
	Name           string      `json:"name"`
	Plan           string      `json:"plan"`
	Vertical       string      `json:"vertical"` // VerticalNone ("") or e.g. VerticalPetShop
	CreatedAt      time.Time   `json:"created_at"`
	Bots           []BotConfig `json:"bots"`
	BotCount       int         `json:"bot_count"`
	ActiveBotCount int         `json:"active_bot_count"`
	// WhatsApp channel status for this workspace:
	//   "active"        — at least one enabled bot with a WhatsApp number set
	//   "inactive"      — has bots with a WhatsApp number but all are disabled
	//   "not_connected" — no bots have a WhatsApp number at all
	WhatsAppStatus string `json:"whatsapp_status"`
	// Website is live (not_connected | draft | active); Instagram/Marketing are
	// future pillars.
	WebsiteStatus   string `json:"website_status"`   // not_connected | draft | active
	InstagramStatus string `json:"instagram_status"` // not_connected | active (derived from instagram_connections)
	MarketingStatus string `json:"marketing_status"` // always "premium"

	// Access and activity (ADMIN_UX_AUDIT B1), filled by addAdminAccess.
	Entitlements []AdminEntitlement `json:"entitlements"`
	// WhatsAppLive: real WhatsApp messages may flow (the go-live rule: a live
	// row for any products.Satisfies(whatsapp) SKU). Usage.Blocked still stops
	// replies at the limit.
	WhatsAppLive bool       `json:"whatsapp_live"`
	Usage        AdminUsage `json:"usage"`
	// LastActiveAt is the later of the last inbound customer message and the
	// owner's last sign-in; nil when neither ever happened.
	LastActiveAt      *time.Time         `json:"last_active_at"`
	OwnerLastSignInAt *time.Time         `json:"owner_last_sign_in_at"`
	LastInboundAt     *time.Time         `json:"last_inbound_at"`
	BoundNumbers      []AdminBoundNumber `json:"bound_numbers"`
	// LiveNumbers are the dialable numbers that answer customers right now:
	// bound, not disabled, WhatsApp live and not at the message limit.
	LiveNumbers []string `json:"live_numbers"`
}

// AdminEntitlement is one workspace_products row as the admin lists it.
type AdminEntitlement struct {
	SKU    string `json:"sku"`
	State  string `json:"state"`
	Period string `json:"period"`
	// EndsAt is current_period_end; nil = no end date.
	EndsAt            *time.Time `json:"ends_at"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
	// Source: EntitlementSourcePaid | EntitlementSourceTrial | EntitlementSourceAdmin,
	// or "" for a self-seeded pillar still in test (nothing granted yet).
	Source string `json:"source"`
}

// AdminEntitlement.Source values.
const (
	EntitlementSourcePaid  = "paid"  // a Razorpay subscription or order is linked
	EntitlementSourceTrial = "trial" // period = products.PeriodTrial
	EntitlementSourceAdmin = "admin" // granted with no payment behind it
)

// AdminUsage is the workspace's WhatsApp allowance this IST month.
type AdminUsage struct {
	Month    string `json:"month"` // YYYY-MM
	Used     int    `json:"used"`
	Included int    `json:"included"`
	Extra    int    `json:"extra"`
	Limit    int    `json:"limit"`
	// Blocked: the go-live gate refuses the next send because the limit is used up.
	Blocked bool `json:"blocked"`
}

// AdminBoundNumber is one bot bound to a WhatsApp number.
type AdminBoundNumber struct {
	BotID          string `json:"bot_id"`
	BotName        string `json:"bot_name"`
	Vertical       string `json:"vertical"` // the bot's mode: "" Products, "pet_shop" Pets
	PhoneNumberID  string `json:"phone_number_id"`
	WhatsAppNumber string `json:"whatsapp_number"` // dialable, "" when not recorded
	Disabled       bool   `json:"disabled"`        // the owner turned the bot off
	AdminPaused    bool   `json:"admin_paused"`    // a platform admin paused the bot
}

// AdminWorkspaceStore exposes the admin-only workspace listing.
type AdminWorkspaceStore interface {
	ListAdminWorkspaces(ctx context.Context) ([]AdminWorkspaceDetail, error)
}

// AdminAttentionStore builds the operator's "needs you" list (B2).
type AdminAttentionStore interface {
	AdminAttention(ctx context.Context) ([]AttentionItem, error)
}

// BotDisabler pauses or resumes any bot, across workspaces (platform admin, B3).
// ErrNotFound for an unknown id.
type BotDisabler interface {
	SetBotDisabled(ctx context.Context, id string, disabled bool) (BotConfig, error)
}
