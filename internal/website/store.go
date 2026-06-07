package website

// Site is one workspace's website (one per workspace in v1, D6). Config is the
// stored WebsiteConfig; Slug is set on first publish; Published gates the public
// storefront.
type Site struct {
	WorkspaceID string `json:"workspace_id"`
	Slug        string `json:"slug"`
	Template    string `json:"template"`
	Config      Config `json:"config"`
	Published   bool   `json:"published"`
	UpdatedAt   string `json:"updated_at"`
	Exists      bool   `json:"exists"` // false => the workspace has no site yet
}

// Store is the persistence contract for websites. bot.PostgresStore implements
// it (bot imports website — one direction, no cycle). The httpapi layer
// type-asserts the bot store to this interface, mirroring how ProductStore is
// used. File mode does not implement it (website needs Postgres).
type Store interface {
	// GetByWorkspace returns the workspace's site. Exists=false (no error) when
	// the workspace has no site yet.
	GetByWorkspace(workspaceID string) (Site, error)
	// SaveSite upserts the config + template for a workspace (does not change
	// publish state or slug).
	SaveSite(workspaceID, template string, cfg Config) (Site, error)
	// Publish marks the site live, assigning the slug if not already set.
	Publish(workspaceID, slug string) error
	// Unpublish takes the site offline (keeps the config + slug).
	Unpublish(workspaceID string) error
	// DeleteSite removes the workspace's website entirely (start over).
	DeleteSite(workspaceID string) error
	// SlugTaken reports whether a slug is already used by ANOTHER workspace.
	SlugTaken(slug, exceptWorkspaceID string) (bool, error)
	// GetPublishedBySlug returns a published site for the public SSR renderer.
	// Exists=false (no error) when no published site has that slug.
	GetPublishedBySlug(slug string) (Site, error)
}
