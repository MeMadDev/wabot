package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Category is one entry in a workspace's ordered category list (the optional top
// organizing layer for products). Products reference a category by NAME.
type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// CategoryStore manages the per-workspace category list (Postgres only).
type CategoryStore interface {
	ListCategories(wsID string) ([]Category, error)
	CreateCategory(wsID, name string) (Category, error)
	RenameCategory(wsID, id, name string) error // also renames the name on all matching products
	DeleteCategory(wsID, id string) error       // also clears the name from matching products
	ReorderCategories(wsID string, ids []string) error
}

var _ CategoryStore = (*PostgresStore)(nil)

func cleanCategoryName(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

// ListCategories returns the workspace's categories in display order.
func (s *PostgresStore) ListCategories(wsID string) ([]Category, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, name, position from categories where workspace_id=$1 order by position, lower(name)`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Position); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCategory adds a category at the end of the list. Idempotent by name
// (case-insensitive) — re-creating an existing name returns the existing row.
func (s *PostgresStore) CreateCategory(wsID, name string) (Category, error) {
	name = cleanCategoryName(name)
	if name == "" {
		return Category{}, errors.New("category name is required")
	}
	var c Category
	err := s.pool.QueryRow(context.Background(),
		`insert into categories (workspace_id, name, position)
		 values ($1, $2, coalesce((select max(position)+1 from categories where workspace_id=$1), 0))
		 on conflict (workspace_id, lower(name)) do update set name = excluded.name
		 returning id::text, name, position`, wsID, name).Scan(&c.ID, &c.Name, &c.Position)
	return c, err
}

// RenameCategory renames a category and propagates the new name to every product
// that used the old name (one transaction).
func (s *PostgresStore) RenameCategory(wsID, id, name string) error {
	name = cleanCategoryName(name)
	if name == "" {
		return errors.New("category name is required")
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var oldName string
	if err := tx.QueryRow(ctx, `select name from categories where id=$1 and workspace_id=$2 for update`, id, wsID).Scan(&oldName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `update categories set name=$3 where id=$1 and workspace_id=$2`, id, wsID, name); err != nil {
		return err
	}
	if !strings.EqualFold(oldName, name) {
		if _, err := tx.Exec(ctx, `update products set category=$3 where workspace_id=$1 and category=$2`, wsID, oldName, name); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteCategory removes a category and clears its name from matching products
// (they become uncategorized).
func (s *PostgresStore) DeleteCategory(wsID, id string) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var name string
	if err := tx.QueryRow(ctx, `select name from categories where id=$1 and workspace_id=$2 for update`, id, wsID).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `delete from categories where id=$1 and workspace_id=$2`, id, wsID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update products set category='' where workspace_id=$1 and category=$2`, wsID, name); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ReorderCategories sets each category's position to its index in ids (categories
// not listed keep their relative order after the listed ones).
func (s *PostgresStore) ReorderCategories(wsID string, ids []string) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `update categories set position=$3 where id=$1 and workspace_id=$2`, id, wsID, i); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
