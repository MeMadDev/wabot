package bot

import (
	"context"
	"encoding/json"
	"time"

	"github.com/memaddev/wabot/internal/marketing"
)

// PostgresStore implements marketing.Store — the Marketing pillar's contact
// audience (M0). Kept in its own file so postgres.go stays focused (TEAM R2).
var _ marketing.Store = (*PostgresStore)(nil)

const marketingContactCols = `id::text, workspace_id::text, phone, name, opt_in_status, opt_in_source,
	tags, attributes, last_contacted_at, created_at, updated_at`

// scanMarketingContact reads one contact row in marketingContactCols order.
func scanMarketingContact(row interface{ Scan(...any) error }) (marketing.Contact, error) {
	var c marketing.Contact
	var tags, attrs []byte
	var last *time.Time
	var created, updated time.Time
	if err := row.Scan(&c.ID, &c.WorkspaceID, &c.Phone, &c.Name, &c.OptInStatus, &c.OptInSource,
		&tags, &attrs, &last, &created, &updated); err != nil {
		return marketing.Contact{}, err
	}
	if len(tags) > 0 {
		_ = json.Unmarshal(tags, &c.Tags)
	}
	if len(attrs) > 0 {
		_ = json.Unmarshal(attrs, &c.Attributes)
	}
	if last != nil {
		c.LastContactedAt = last.Format(time.RFC3339)
	}
	c.CreatedAt = created.Format(time.RFC3339)
	c.UpdatedAt = updated.Format(time.RFC3339)
	return c, nil
}

// ListMarketingContacts returns the workspace's contacts, newest first.
func (s *PostgresStore) ListMarketingContacts(wsID string) ([]marketing.Contact, error) {
	rows, err := s.pool.Query(context.Background(),
		`select `+marketingContactCols+` from marketing_contacts where workspace_id=$1 order by created_at desc`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []marketing.Contact
	for rows.Next() {
		c, err := scanMarketingContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpsertMarketingContact inserts or updates one contact (manual edit / single add).
// On a matching (workspace, phone) it honours the passed opt-in status — this is
// the explicit-control path, distinct from import which never re-opts-in an
// opted-out contact. Phone must already be normalized by the caller.
func (s *PostgresStore) UpsertMarketingContact(wsID string, c marketing.Contact) (marketing.Contact, error) {
	row := s.pool.QueryRow(context.Background(),
		`insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source, tags, attributes)
		 values ($1,$2,$3,$4,$5,$6,$7)
		 on conflict (workspace_id, phone) do update set
		   name=excluded.name, opt_in_status=excluded.opt_in_status,
		   opt_in_source=excluded.opt_in_source, tags=excluded.tags, attributes=excluded.attributes
		 returning `+marketingContactCols,
		wsID, c.Phone, c.Name, string(c.OptInStatus), c.OptInSource,
		marshalJSONArray(c.Tags), marshalJSONObject(c.Attributes))
	return scanMarketingContact(row)
}

// DeleteMarketingContact removes one contact (workspace-scoped — a foreign id is a
// no-op, never another workspace's row).
func (s *PostgresStore) DeleteMarketingContact(wsID, id string) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from marketing_contacts where id=$1 and workspace_id=$2`, id, wsID)
	return err
}

// ImportMarketingContacts batch-upserts a CSV import inside one transaction. New
// phones are added; existing ones are updated — but an already opted_out contact is
// NEVER flipped back by an import (compliance: a re-upload must not resurrect a
// withdrawn consent; MARKETING_PLAN §8). Returns add/update counts.
func (s *PostgresStore) ImportMarketingContacts(wsID string, contacts []marketing.Contact) (marketing.ImportResult, error) {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return marketing.ImportResult{}, err
	}
	defer tx.Rollback(ctx)

	var res marketing.ImportResult
	for _, c := range contacts {
		var inserted bool
		err := tx.QueryRow(ctx,
			`insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source, tags, attributes)
			 values ($1,$2,$3,$4,$5,$6,$7)
			 on conflict (workspace_id, phone) do update set
			   name=excluded.name,
			   -- preserve an existing opt-out; otherwise take the imported status
			   opt_in_status = case when marketing_contacts.opt_in_status='opted_out'
			                        then 'opted_out' else excluded.opt_in_status end,
			   opt_in_source=excluded.opt_in_source, tags=excluded.tags, attributes=excluded.attributes
			 returning (xmax = 0)`, // xmax=0 ⇒ a fresh insert, not an update
			wsID, c.Phone, c.Name, string(c.OptInStatus), c.OptInSource,
			marshalJSONArray(c.Tags), marshalJSONObject(c.Attributes)).Scan(&inserted)
		if err != nil {
			return marketing.ImportResult{}, err
		}
		if inserted {
			res.Added++
		} else {
			res.Updated++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return marketing.ImportResult{}, err
	}
	return res, nil
}

// marshalJSONArray serialises a string slice to JSONB ("[]" when empty/nil).
func marshalJSONArray(in []string) []byte {
	if in == nil {
		in = []string{}
	}
	b, err := json.Marshal(in)
	if err != nil {
		return []byte("[]")
	}
	return b
}

// marshalJSONObject serialises a string map to JSONB ("{}" when empty/nil).
func marshalJSONObject(in map[string]string) []byte {
	if in == nil {
		in = map[string]string{}
	}
	b, err := json.Marshal(in)
	if err != nil {
		return []byte("{}")
	}
	return b
}
