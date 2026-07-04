package bot

import (
	"context"
	"time"
)

// Workspace is the top-level tenant boundary. Every Supabase user gets one
// workspace (1:1 now; relaxed to 1:many for teams/agencies in a future phase).
// Bots, products, events, and messages all belong to a workspace via the bot
// chain — only bots carry workspace_id directly; everything else joins through it.
type Workspace struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"owner_id"`
	Name      string    `json:"name"`
	Plan      string    `json:"plan"` // free_trial | starter | growth | pro
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// WorkspaceStore is the persistence contract for workspace management.
// Implemented by PostgresStore; FileStore has no real workspace support (dev
// mode — just ignores the workspace dimension).
type WorkspaceStore interface {
	// GetOrCreateWorkspace returns the workspace for ownerID, creating a
	// free-trial workspace if none exists yet. Safe to call on every request.
	GetOrCreateWorkspace(ownerID string) (Workspace, error)

	// GetWorkspace fetches by workspace ID.
	GetWorkspace(id string) (Workspace, error)

	// UpdateWorkspace saves name/plan changes and returns the updated record.
	UpdateWorkspace(ws Workspace) (Workspace, error)

	// ListWorkspaces returns all workspaces (platform admin only).
	ListWorkspaces() ([]Workspace, error)
}

// WorkspaceDashboardReader returns aggregate stats scoped to one workspace.
// Complements DashboardReader (platform-wide) for the per-user dashboard.
type WorkspaceDashboardReader interface {
	AggregateStatsByWorkspace(workspaceID string) (DashboardStats, error)
}

// AdminWorkspaceDetail is a rich workspace view for the platform admin panel:
// owner identity + all bots + computed channel connection statuses.
type AdminWorkspaceDetail struct {
	ID             string      `json:"id"`
	OwnerID        string      `json:"owner_id"`
	OwnerEmail     string      `json:"owner_email"`
	Name           string      `json:"name"`
	Plan           string      `json:"plan"`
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
}

// AdminWorkspaceStore exposes the admin-only workspace listing.
type AdminWorkspaceStore interface {
	ListAdminWorkspaces(ctx context.Context) ([]AdminWorkspaceDetail, error)
}
