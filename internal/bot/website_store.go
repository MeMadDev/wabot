package bot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/website"
)

// PostgresStore implements website.Store so the website builder can persist one
// site per workspace with a draft/publish split + version history (v4 S2). The bot
// package imports website (one direction) so the store types live with the
// storage, and website stays a leaf (no bot import).
var _ website.Store = (*PostgresStore)(nil)

// upsertDraftSQL writes the working config into draft_config WITHOUT touching the
// live config. On first insert it seeds config := draft (and tags config_version)
// so the NOT NULL live column is satisfied; the site stays unpublished until
// Publish. On conflict it updates ONLY draft_config — the live config, template
// column, and config_version keep tracking the last PUBLISHED state.
const upsertDraftSQL = `
	insert into website_config (workspace_id, template, config, draft_config, config_version)
	values ($1,$2,$3,$3,$4)
	on conflict (workspace_id) do update set draft_config = excluded.draft_config`

// insertVersionSQL appends one append-only snapshot to the history.
const insertVersionSQL = `
	insert into website_versions (workspace_id, config, config_version, kind)
	values ($1,$2,$3,$4)`

// GetByWorkspace returns the workspace's LIVE published site (Exists=false when
// none yet). Config is upgraded-on-read to the current schema version.
func (s *PostgresStore) GetByWorkspace(workspaceID string) (website.Site, error) {
	row := s.pool.QueryRow(context.Background(),
		`select coalesce(slug,''), template, config, published, config_version, updated_at
		 from website_config where workspace_id=$1`, workspaceID)
	return scanSite(workspaceID, row)
}

// GetEditable returns the editor's working site: the draft if one is open, else
// the published config, upgraded-on-read. HasDraft distinguishes the two so the
// editor can badge Live vs unpublished changes.
func (s *PostgresStore) GetEditable(workspaceID string) (website.EditableSite, error) {
	row := s.pool.QueryRow(context.Background(),
		`select coalesce(slug,''), config, draft_config, published, config_version, published_at, updated_at
		 from website_config where workspace_id=$1`, workspaceID)
	var slug string
	var configRaw, draftRaw []byte
	var published bool
	var configVersion int
	var publishedAt *time.Time
	var updatedAt time.Time
	err := row.Scan(&slug, &configRaw, &draftRaw, &published, &configVersion, &publishedAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return website.EditableSite{WorkspaceID: workspaceID, Exists: false}, nil
	}
	if err != nil {
		return website.EditableSite{}, err
	}

	es := website.EditableSite{
		WorkspaceID:   workspaceID,
		Slug:          slug,
		Published:     published,
		ConfigVersion: website.ConfigVersion, // the returned config is always upgraded to current
		UpdatedAt:     updatedAt.Format(time.RFC3339),
		Exists:        true,
	}
	if publishedAt != nil {
		es.PublishedAt = publishedAt.Format(time.RFC3339)
	}

	// A draft is "open" when draft_config is a real object (not SQL NULL / json null).
	hasDraft := len(draftRaw) > 0 && string(draftRaw) != "null"
	es.HasDraft = hasDraft
	var cfg website.Config
	if hasDraft {
		_ = json.Unmarshal(draftRaw, &cfg)
		// The draft is always written by current code at ConfigVersion → identity
		// upgrade. (A draft that outlived a schema bump would need a draft-version
		// column; deferred until upgrades stop being identity — see upgrade.go.)
		cfg = website.UpgradeConfig(cfg, website.ConfigVersion)
	} else {
		if len(configRaw) > 0 {
			_ = json.Unmarshal(configRaw, &cfg)
		}
		cfg = website.UpgradeConfig(cfg, configVersion)
	}
	es.Config = cfg
	es.Template = cfg.Template
	return es, nil
}

// SaveDraft upserts the working config into draft_config (never the live config).
func (s *PostgresStore) SaveDraft(workspaceID, template string, cfg website.Config) (website.EditableSite, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return website.EditableSite{}, err
	}
	if _, err := s.pool.Exec(context.Background(), upsertDraftSQL,
		workspaceID, template, raw, website.ConfigVersion); err != nil {
		return website.EditableSite{}, err
	}
	return s.GetEditable(workspaceID)
}

// AppendAutosave writes the draft AND appends a kind='autosave' snapshot in one
// transaction, then prunes to the retention window (best-effort).
func (s *PostgresStore) AppendAutosave(workspaceID, template string, cfg website.Config) (website.EditableSite, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return website.EditableSite{}, err
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return website.EditableSite{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, upsertDraftSQL, workspaceID, template, raw, website.ConfigVersion); err != nil {
		return website.EditableSite{}, err
	}
	if _, err := tx.Exec(ctx, insertVersionSQL, workspaceID, raw, website.ConfigVersion, website.VersionAutosave); err != nil {
		return website.EditableSite{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return website.EditableSite{}, err
	}
	// Retention is best-effort: a prune hiccup must never fail the save (history
	// self-heals on the next append).
	_ = s.PruneVersions(workspaceID, website.MaxPublishVersions, website.MaxAutosaveVersions)
	return s.GetEditable(workspaceID)
}

// PublishDraft atomically promotes the (already re-validated) draft to live and
// snapshots it — ONE transaction, so config, published, slug, config_version,
// published_at, the cleared draft, and the publish snapshot move together.
func (s *PostgresStore) PublishDraft(workspaceID, slug string, cfg website.Config) (website.EditableSite, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return website.EditableSite{}, err
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return website.EditableSite{}, err
	}
	defer tx.Rollback(ctx)
	// Upsert so a never-saved workspace can still publish. Slug is first-assign only
	// (an existing non-empty slug is kept), matching the pre-v4 publish behaviour.
	if _, err := tx.Exec(ctx, `
		insert into website_config
		    (workspace_id, template, config, draft_config, config_version, published, slug, published_at)
		values ($1,$2,$3,null,$4,true,$5,now())
		on conflict (workspace_id) do update set
		    template       = excluded.template,
		    config         = excluded.config,
		    draft_config   = null,
		    config_version = excluded.config_version,
		    published      = true,
		    slug           = coalesce(nullif(website_config.slug,''), excluded.slug),
		    published_at   = now()`,
		workspaceID, cfg.Template, raw, website.ConfigVersion, slug); err != nil {
		return website.EditableSite{}, err
	}
	if _, err := tx.Exec(ctx, insertVersionSQL, workspaceID, raw, website.ConfigVersion, website.VersionPublish); err != nil {
		return website.EditableSite{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return website.EditableSite{}, err
	}
	_ = s.PruneVersions(workspaceID, website.MaxPublishVersions, website.MaxAutosaveVersions)
	return s.GetEditable(workspaceID)
}

// Unpublish takes the site offline but keeps its config, slug, draft, and history.
func (s *PostgresStore) Unpublish(workspaceID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update website_config set published=false where workspace_id=$1`, workspaceID)
	return err
}

// DeleteSite removes the workspace's website_config row (used by "start over").
// website_versions history is intentionally KEPT so a config recreate can recover.
func (s *PostgresStore) DeleteSite(workspaceID string) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from website_config where workspace_id=$1`, workspaceID)
	return err
}

// SlugTaken reports whether another workspace already uses the slug.
func (s *PostgresStore) SlugTaken(slug, exceptWorkspaceID string) (bool, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`select count(*) from website_config where slug=$1 and workspace_id<>$2`,
		slug, exceptWorkspaceID).Scan(&n)
	return n > 0, err
}

// GetPublishedBySlug returns a published site for the public SSR renderer, Config
// upgraded-on-read (byte-identical for legacy configs — the compat gate).
func (s *PostgresStore) GetPublishedBySlug(slug string) (website.Site, error) {
	row := s.pool.QueryRow(context.Background(),
		`select workspace_id::text, coalesce(slug,''), template, config, published, config_version, updated_at
		 from website_config where slug=$1 and published=true`, slug)
	var site website.Site
	var raw []byte
	var configVersion int
	var at time.Time
	err := row.Scan(&site.WorkspaceID, &site.Slug, &site.Template, &raw, &site.Published, &configVersion, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return website.Site{Exists: false}, nil
	}
	if err != nil {
		return website.Site{}, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &site.Config)
	}
	site.Config = website.UpgradeConfig(site.Config, configVersion)
	site.UpdatedAt = at.Format(time.RFC3339)
	site.Exists = true
	return site, nil
}

// ListVersions returns recent snapshots (newest first), metadata only.
func (s *PostgresStore) ListVersions(workspaceID string, limit int) ([]website.Version, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(context.Background(),
		`select id::text, kind, config_version, created_at
		 from website_versions where workspace_id=$1 order by created_at desc limit $2`,
		workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []website.Version
	for rows.Next() {
		var v website.Version
		var at time.Time
		if err := rows.Scan(&v.ID, &v.Kind, &v.ConfigVersion, &at); err != nil {
			return nil, err
		}
		v.CreatedAt = at.Format(time.RFC3339)
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVersion returns one snapshot's full config, WORKSPACE SCOPED (exists=false
// when the id doesn't belong to the workspace — no cross-tenant reads). The
// snapshot's config is upgraded-on-read from its own config_version. Comparing
// id::text tolerates a malformed id (no match → not found, never a 500).
func (s *PostgresStore) GetVersion(workspaceID, versionID string) (website.Version, bool, error) {
	row := s.pool.QueryRow(context.Background(),
		`select id::text, kind, config_version, config, created_at
		 from website_versions where id::text=$1 and workspace_id=$2`, versionID, workspaceID)
	var v website.Version
	var raw []byte
	var at time.Time
	err := row.Scan(&v.ID, &v.Kind, &v.ConfigVersion, &raw, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return website.Version{}, false, nil
	}
	if err != nil {
		return website.Version{}, false, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &v.Config)
	}
	v.Config = website.UpgradeConfig(v.Config, v.ConfigVersion)
	v.CreatedAt = at.Format(time.RFC3339)
	return v, true, nil
}

// PruneVersions enforces retention: it loads the workspace's snapshots (tens of
// rows, per the retention design), computes which to drop via the pure
// website.VersionsToPrune, and deletes them. Single source of truth for the rule.
func (s *PostgresStore) PruneVersions(workspaceID string, keepPublish, keepAutosave int) error {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, kind, config_version, created_at
		 from website_versions where workspace_id=$1 order by created_at desc`, workspaceID)
	if err != nil {
		return err
	}
	var versions []website.Version
	for rows.Next() {
		var v website.Version
		var at time.Time
		if err := rows.Scan(&v.ID, &v.Kind, &v.ConfigVersion, &at); err != nil {
			rows.Close()
			return err
		}
		versions = append(versions, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	del := website.VersionsToPrune(versions, keepPublish, keepAutosave)
	if len(del) == 0 {
		return nil
	}
	_, err = s.pool.Exec(context.Background(),
		`delete from website_versions where workspace_id=$1 and id::text = any($2)`,
		workspaceID, del)
	return err
}

// scanSite reads a workspace-scoped LIVE site row and upgrades its config on-read.
func scanSite(workspaceID string, row pgx.Row) (website.Site, error) {
	var site website.Site
	var raw []byte
	var configVersion int
	var at time.Time
	err := row.Scan(&site.Slug, &site.Template, &raw, &site.Published, &configVersion, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return website.Site{WorkspaceID: workspaceID, Exists: false}, nil
	}
	if err != nil {
		return website.Site{}, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &site.Config)
	}
	site.Config = website.UpgradeConfig(site.Config, configVersion)
	site.WorkspaceID = workspaceID
	site.UpdatedAt = at.Format(time.RFC3339)
	site.Exists = true
	return site, nil
}
