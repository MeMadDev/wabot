package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/textcap"
)

// Category is one entry in a workspace mode's ordered category list (the optional top
// organizing layer for products). Products reference a category by NAME.
type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// CategoryStore manages each mode's category list in a workspace (Postgres
// only). vertical is the mode ("" = Products, "pet_shop" = Pets); a category and
// the products it names live in one mode, and no call reaches the other mode's.
type CategoryStore interface {
	ListCategories(wsID, vertical string) ([]Category, error)
	CreateCategory(wsID, vertical, name string) (Category, error)
	RenameCategory(wsID, vertical, id, name string) error // also renames the name on the mode's matching products
	DeleteCategory(wsID, vertical, id string) error       // also clears the name from the mode's matching products
	ReorderCategories(wsID, vertical string, ids []string) error
}

// ErrCategoryNameTaken: another category of the same mode already has this name
// (a rename onto it). Since migration 0063 dropped the workspace-wide unique
// (categories_ws_name_uniq), the same name in another mode is allowed.
var ErrCategoryNameTaken = errors.New("a category with this name already exists")

var _ CategoryStore = (*PostgresStore)(nil)

// maxCategoryNameBytes caps a category name (cut on a character boundary).
const maxCategoryNameBytes = 60

func cleanCategoryName(s string) string {
	return textcap.Bytes(strings.TrimSpace(s), maxCategoryNameBytes)
}

// ListCategories returns one mode's categories in display order.
func (s *PostgresStore) ListCategories(wsID, vertical string) ([]Category, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, name, position from categories where workspace_id=$1 and vertical=$2
		 order by position, lower(name)`, wsID, vertical)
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

// CreateCategory adds a category at the end of the mode's list. Idempotent by
// name within the mode (case-insensitive): re-creating an existing name returns
// the existing row. The arbiter is the per-mode unique index (0062,
// categories_ws_vertical_name_uniq), so a name held by the OTHER mode is never
// returned or renamed: it is a separate category of that mode (0063 dropped the
// old workspace-wide unique). A unique violation is reported as ErrCategoryNameTaken.
func (s *PostgresStore) CreateCategory(wsID, vertical, name string) (Category, error) {
	name = cleanCategoryName(name)
	if name == "" {
		return Category{}, errors.New("category name is required")
	}
	var c Category
	err := s.pool.QueryRow(context.Background(),
		`insert into categories (workspace_id, vertical, name, position)
		 values ($1, $2, $3, coalesce((select max(position)+1 from categories where workspace_id=$1 and vertical=$2), 0))
		 on conflict (workspace_id, vertical, lower(name)) do update set name = excluded.name
		 returning id::text, name, position`, wsID, vertical, name).Scan(&c.ID, &c.Name, &c.Position)
	if isUniqueViolation(err) {
		return Category{}, ErrCategoryNameTaken
	}
	return c, err
}

// RenameCategory renames a category and propagates the new name to every product
// of the same mode that used the old name (one transaction).
func (s *PostgresStore) RenameCategory(wsID, vertical, id, name string) error {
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
	if err := tx.QueryRow(ctx, `select name from categories where id=$1 and workspace_id=$2 and vertical=$3 for update`, id, wsID, vertical).Scan(&oldName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `update categories set name=$3 where id=$1 and workspace_id=$2`, id, wsID, name); err != nil {
		if isUniqueViolation(err) {
			return ErrCategoryNameTaken
		}
		return err
	}
	if !strings.EqualFold(oldName, name) {
		if _, err := tx.Exec(ctx, `update products set category=$3 where workspace_id=$1 and vertical=$4 and category=$2`, wsID, oldName, name, vertical); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteCategory removes a category and clears its name from the mode's matching
// products (they become uncategorized).
func (s *PostgresStore) DeleteCategory(wsID, vertical, id string) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var name string
	if err := tx.QueryRow(ctx, `select name from categories where id=$1 and workspace_id=$2 and vertical=$3 for update`, id, wsID, vertical).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `delete from categories where id=$1 and workspace_id=$2`, id, wsID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update products set category='' where workspace_id=$1 and vertical=$3 and category=$2`, wsID, name, vertical); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ReorderCategories sets each category's position to its index in ids (categories
// not listed keep their relative order after the listed ones). An id from the
// other mode is ignored.
func (s *PostgresStore) ReorderCategories(wsID, vertical string, ids []string) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `update categories set position=$3 where id=$1 and workspace_id=$2 and vertical=$4`, id, wsID, i, vertical); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
