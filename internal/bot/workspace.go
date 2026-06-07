package bot

import "time"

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
