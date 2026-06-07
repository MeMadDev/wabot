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
// site per workspace. The bot package imports website (one direction) so the
// store types live with the storage, and website stays a leaf (no bot import).
var _ website.Store = (*PostgresStore)(nil)

// GetByWorkspace returns the workspace's site (Exists=false when none yet).
func (s *PostgresStore) GetByWorkspace(workspaceID string) (website.Site, error) {
	row := s.pool.QueryRow(context.Background(),
		`select coalesce(slug,''), template, config, published, updated_at
		 from website_config where workspace_id=$1`, workspaceID)
	return scanSite(workspaceID, row)
}

// SaveSite upserts the config + template (publish state + slug untouched).
func (s *PostgresStore) SaveSite(workspaceID, template string, cfg website.Config) (website.Site, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return website.Site{}, err
	}
	_, err = s.pool.Exec(context.Background(),
		`insert into website_config (workspace_id, template, config)
		 values ($1,$2,$3)
		 on conflict (workspace_id) do update set
		   template=excluded.template, config=excluded.config`,
		workspaceID, template, raw)
	if err != nil {
		return website.Site{}, err
	}
	return s.GetByWorkspace(workspaceID)
}

// Publish marks the site live and assigns the slug when it has none yet. The
// caller has already validated + uniqueness-checked the slug.
func (s *PostgresStore) Publish(workspaceID, slug string) error {
	_, err := s.pool.Exec(context.Background(),
		`update website_config
		 set published=true, slug=coalesce(nullif(slug,''), $2)
		 where workspace_id=$1`, workspaceID, slug)
	return err
}

// Unpublish takes the site offline but keeps its config + slug.
func (s *PostgresStore) Unpublish(workspaceID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update website_config set published=false where workspace_id=$1`, workspaceID)
	return err
}

// DeleteSite removes the workspace's website entirely (used by "start over").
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

// GetPublishedBySlug returns a published site for the public SSR renderer.
func (s *PostgresStore) GetPublishedBySlug(slug string) (website.Site, error) {
	row := s.pool.QueryRow(context.Background(),
		`select workspace_id::text, coalesce(slug,''), template, config, published, updated_at
		 from website_config where slug=$1 and published=true`, slug)
	var site website.Site
	var raw []byte
	var at time.Time
	err := row.Scan(&site.WorkspaceID, &site.Slug, &site.Template, &raw, &site.Published, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return website.Site{Exists: false}, nil
	}
	if err != nil {
		return website.Site{}, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &site.Config)
	}
	site.UpdatedAt = at.Format(time.RFC3339)
	site.Exists = true
	return site, nil
}

// scanSite reads a workspace-scoped site row (without workspace_id in the SELECT,
// since the caller already knows it).
func scanSite(workspaceID string, row pgx.Row) (website.Site, error) {
	var site website.Site
	var raw []byte
	var at time.Time
	err := row.Scan(&site.Slug, &site.Template, &raw, &site.Published, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return website.Site{WorkspaceID: workspaceID, Exists: false}, nil
	}
	if err != nil {
		return website.Site{}, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &site.Config)
	}
	site.WorkspaceID = workspaceID
	site.UpdatedAt = at.Format(time.RFC3339)
	site.Exists = true
	return site, nil
}
