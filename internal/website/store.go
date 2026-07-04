package website

// Site is one workspace's PUBLISHED website (one per workspace in v1, D6). Config
// is the live config the public storefront renders; Slug is set on first publish;
// Published gates the public storefront. Reads upgrade Config on-read (§8.2).
type Site struct {
	WorkspaceID string `json:"workspace_id"`
	Slug        string `json:"slug"`
	Template    string `json:"template"`
	Config      Config `json:"config"`
	Published   bool   `json:"published"`
	UpdatedAt   string `json:"updated_at"`
	Exists      bool   `json:"exists"` // false => the workspace has no site yet
}

// EditableSite is what the authed editor reads (GET /api/website): the WORKING
// config — the draft if one is open, else the published config — upgraded-on-read
// to ConfigVersion, plus the draft/publish status the editor badges. Distinct from
// Site so the public storefront never sees draft state.
type EditableSite struct {
	WorkspaceID   string `json:"workspace_id"`
	Slug          string `json:"slug"`
	Template      string `json:"template"`       // the working config's template
	Config        Config `json:"config"`         // draft ?? published, upgraded-on-read
	Published     bool   `json:"published"`      // is the live site public
	HasDraft      bool   `json:"has_draft"`      // unpublished edits exist (draft_config not null)
	ConfigVersion int    `json:"config_version"` // schema version of the returned config (always current)
	PublishedAt   string `json:"published_at,omitempty"`
	UpdatedAt     string `json:"updated_at"`
	Exists        bool   `json:"exists"` // false => the workspace has no site yet
}

// Version is a stored config snapshot (a publish or an autosave) backing the
// version history + one-click restore. GetVersion populates Config (upgraded);
// ListVersions returns metadata only (Config omitted) to keep the list small.
type Version struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`           // VersionPublish | VersionAutosave
	ConfigVersion int    `json:"config_version"` // schema version OF this snapshot
	Config        Config `json:"config,omitempty"`
	CreatedAt     string `json:"created_at"`
}

// Snapshot kinds + retention window (§7.4, app-enforced — no DB cron/trigger).
const (
	VersionPublish  = "publish"
	VersionAutosave = "autosave"
	// MaxPublishVersions / MaxAutosaveVersions bound per-workspace history so
	// website_versions can't grow unbounded (db-architect MUST). With retention
	// enforced, per-workspace volume stays in the tens of rows.
	MaxPublishVersions  = 20
	MaxAutosaveVersions = 20
)

// VersionsToPrune returns the ids of snapshots to delete so that at most
// keepPublish publish + keepAutosave autosave snapshots remain per workspace.
// Input MUST be newest-first (as ListVersions returns). Pure + deterministic —
// the single source of truth for retention, wired by the store's PruneVersions.
func VersionsToPrune(versions []Version, keepPublish, keepAutosave int) []string {
	var del []string
	pub, auto := 0, 0
	for _, v := range versions {
		switch v.Kind {
		case VersionPublish:
			pub++
			if pub > keepPublish {
				del = append(del, v.ID)
			}
		case VersionAutosave:
			auto++
			if auto > keepAutosave {
				del = append(del, v.ID)
			}
		}
	}
	return del
}

// Store is the persistence contract for websites. bot.PostgresStore implements it
// (bot imports website — one direction, no cycle). The httpapi layer type-asserts
// the bot store to this interface, mirroring how ProductStore is used. File mode
// does not implement it (website needs Postgres).
//
// EDITING MODEL (WEBSITE_V4_PLAN §8.2/§8.5, migration 0017):
//   - config       = the LIVE published site (what the public storefront renders).
//   - draft_config = the editor's working copy (null = no unpublished edits).
//   - Edits write the DRAFT; Publish atomically promotes draft→config + snapshots.
//   - Restore writes a snapshot into the DRAFT, never the live column directly.
type Store interface {
	// GetByWorkspace returns the workspace's LIVE published site (Config upgraded
	// on-read). Exists=false (no error) when the workspace has no site yet.
	GetByWorkspace(workspaceID string) (Site, error)
	// GetEditable returns the editor's working site: the draft if one is open, else
	// the published config, upgraded-on-read to ConfigVersion. Exists=false when the
	// workspace has no site yet.
	GetEditable(workspaceID string) (EditableSite, error)
	// SaveDraft upserts cfg into draft_config (+ template metadata). It NEVER touches
	// the live config; the first-ever save seeds the live column so nothing is null,
	// but the site stays unpublished until Publish.
	SaveDraft(workspaceID, template string, cfg Config) (EditableSite, error)
	// AppendAutosave writes cfg to draft_config AND appends a kind='autosave'
	// snapshot, then prunes to the retention window.
	AppendAutosave(workspaceID, template string, cfg Config) (EditableSite, error)
	// PublishDraft atomically (ONE transaction) promotes cfg — the already
	// re-validated draft — to live: config := cfg, published := true, slug assigned
	// if empty, config_version := ConfigVersion, published_at := now(),
	// draft_config := null, and appends a kind='publish' snapshot. The caller has
	// re-validated cfg against the current catalogue (no dangling product ids live).
	PublishDraft(workspaceID, slug string, cfg Config) (EditableSite, error)
	// Unpublish takes the site offline (keeps config + slug + draft + history).
	Unpublish(workspaceID string) error
	// DeleteSite removes the workspace's website_config row (start over). History in
	// website_versions is intentionally KEPT (recovery survives a config recreate).
	DeleteSite(workspaceID string) error
	// SlugTaken reports whether a slug is already used by ANOTHER workspace.
	SlugTaken(slug, exceptWorkspaceID string) (bool, error)
	// GetPublishedBySlug returns a published site for the public SSR renderer
	// (Config upgraded on-read). Exists=false when no published site has that slug.
	GetPublishedBySlug(slug string) (Site, error)
	// ListVersions returns recent snapshots (newest first), metadata only, capped.
	ListVersions(workspaceID string, limit int) ([]Version, error)
	// GetVersion returns one snapshot's full (upgraded-on-read) config, WORKSPACE
	// SCOPED: exists=false when the id doesn't belong to the workspace — no
	// cross-tenant reads.
	GetVersion(workspaceID, versionID string) (Version, bool, error)
	// PruneVersions enforces retention (keep the newest keepPublish publish +
	// keepAutosave autosave snapshots per workspace).
	PruneVersions(workspaceID string, keepPublish, keepAutosave int) error
}
