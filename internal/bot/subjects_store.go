package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
)

// PostgresStore implements subjects.Store (migration 0051). Every statement is
// scoped by workspace_id, and the composite profile FK makes it impossible for a
// subject to belong to another workspace's customer.

var _ subjects.Store = (*PostgresStore)(nil)

const subjectColumns = `id::text, workspace_id::text, customer_profile_id::text, kind, name,
	species, breed, coalesce(to_char(birthday, 'YYYY-MM-DD'), ''), status, attrs::text,
	created_at, updated_at`

func scanSubject(row pgx.Row) (subjects.Subject, error) {
	var sub subjects.Subject
	var attrs, status string
	err := row.Scan(&sub.ID, &sub.WorkspaceID, &sub.CustomerProfileID, &sub.Kind, &sub.Name,
		&sub.Species, &sub.Breed, &sub.Birthday, &status, &attrs, &sub.CreatedAt, &sub.UpdatedAt)
	sub.Attrs = json.RawMessage(attrs)
	sub.Status = subjects.Status(status)
	return sub, err
}

// cleanSubject trims + validates the owner-editable fields; returns attrs as JSON text.
func cleanSubject(sub *subjects.Subject) (string, error) {
	sub.Name = strings.TrimSpace(sub.Name)
	sub.Species = strings.TrimSpace(sub.Species)
	sub.Breed = strings.TrimSpace(sub.Breed)
	sub.Birthday = strings.TrimSpace(sub.Birthday)
	if sub.Name == "" {
		return "", fmt.Errorf("%w: name is required", subjects.ErrInvalid)
	}
	if utf8.RuneCountInString(sub.Name) > subjects.MaxNameRunes || utf8.RuneCountInString(sub.Breed) > subjects.MaxNameRunes {
		return "", fmt.Errorf("%w: name and breed can be at most %d characters", subjects.ErrInvalid, subjects.MaxNameRunes)
	}
	if len(sub.Attrs) > subjects.MaxAttrsBytes {
		return "", fmt.Errorf("%w: attrs is too large (max %d bytes)", subjects.ErrInvalid, subjects.MaxAttrsBytes)
	}
	if sub.Birthday != "" {
		if _, err := time.Parse("2006-01-02", sub.Birthday); err != nil {
			return "", fmt.Errorf("%w: birthday must be YYYY-MM-DD", subjects.ErrInvalid)
		}
	}
	if len(sub.Attrs) == 0 {
		return "{}", nil
	}
	var obj map[string]any
	if err := json.Unmarshal(sub.Attrs, &obj); err != nil || obj == nil {
		return "", fmt.Errorf("%w: attrs must be a JSON object", subjects.ErrInvalid)
	}
	return string(sub.Attrs), nil
}

func (s *PostgresStore) CreateSubject(ctx context.Context, wsID string, sub subjects.Subject) (subjects.Subject, error) {
	return insertSubject(ctx, s.pool, wsID, sub)
}

// CreateSubjectForPhone adds a subject to the customer with this phone, creating
// the customer (named customerName; an existing name is never overwritten) in the
// same transaction — so concurrent first pets for a new number both succeed and
// a rejected pet leaves no customer behind. ErrNoPhone for an unusable phone.
func (s *PostgresStore) CreateSubjectForPhone(ctx context.Context, wsID, phone, customerName string, sub subjects.Subject) (subjects.Subject, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return subjects.Subject{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	p, err := resolveProfileTx(ctx, tx, wsID, phone, "", customerName, "")
	if err != nil {
		return subjects.Subject{}, err
	}
	sub.CustomerProfileID = p.ID
	out, err := insertSubject(ctx, tx, wsID, sub)
	if err != nil {
		return subjects.Subject{}, err
	}
	return out, tx.Commit(ctx)
}

func insertSubject(ctx context.Context, db queryExecer, wsID string, sub subjects.Subject) (subjects.Subject, error) {
	attrs, err := cleanSubject(&sub)
	if err != nil {
		return subjects.Subject{}, err
	}
	if sub.Kind = strings.TrimSpace(sub.Kind); sub.Kind == "" {
		sub.Kind = subjects.KindPet
	}
	if sub.Status == "" {
		sub.Status = subjects.StatusActive
	}
	if !sub.Status.Valid() {
		return subjects.Subject{}, fmt.Errorf("%w: status %q", subjects.ErrInvalid, sub.Status)
	}
	out, err := scanSubject(db.QueryRow(ctx, `
		insert into subjects (workspace_id, customer_profile_id, kind, name, species, breed,
		                      birthday, status, attrs)
		values ($1, $2, $3, $4, $5, $6, nullif($7, '')::date, $8, $9::jsonb)
		returning `+subjectColumns,
		wsID, sub.CustomerProfileID, sub.Kind, sub.Name, sub.Species, sub.Breed, sub.Birthday,
		string(sub.Status), attrs))
	if err != nil {
		return subjects.Subject{}, notFoundIfBadRef(err, subjects.ErrNotFound)
	}
	// A pet's owner is a customer of Pets mode (customer_profile_verticals).
	if out.Kind == subjects.KindPet {
		if err := touchProfileVertical(ctx, db, wsID, out.CustomerProfileID, VerticalPetShop); err != nil {
			return subjects.Subject{}, err
		}
	}
	return out, nil
}

func (s *PostgresStore) GetSubject(ctx context.Context, wsID, id string) (subjects.Subject, error) {
	out, err := scanSubject(s.pool.QueryRow(ctx,
		`select `+subjectColumns+` from subjects where workspace_id=$1 and id=$2`, wsID, id))
	if err != nil {
		return subjects.Subject{}, notFoundIfBadRef(err, subjects.ErrNotFound)
	}
	return out, nil
}

func (s *PostgresStore) ListSubjectsByProfile(ctx context.Context, wsID, profileID string) ([]subjects.Subject, error) {
	rows, err := s.pool.Query(ctx, `
		select `+subjectColumns+` from subjects
		 where workspace_id=$1 and customer_profile_id=$2
		 order by (status <> 'active'), lower(name), id`, wsID, profileID)
	if err != nil {
		return nil, notFoundIfBadRef(err, subjects.ErrNotFound)
	}
	defer rows.Close()
	out := []subjects.Subject{}
	for rows.Next() {
		sub, err := scanSubject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpdateSubject(ctx context.Context, wsID string, sub subjects.Subject) (subjects.Subject, error) {
	attrs, err := cleanSubject(&sub)
	if err != nil {
		return subjects.Subject{}, err
	}
	out, err := scanSubject(s.pool.QueryRow(ctx, `
		update subjects
		   set name=$3, species=$4, breed=$5, birthday=nullif($6, '')::date, attrs=$7::jsonb
		 where workspace_id=$1 and id=$2
		returning `+subjectColumns,
		wsID, sub.ID, sub.Name, sub.Species, sub.Breed, sub.Birthday, attrs))
	if err != nil {
		return subjects.Subject{}, notFoundIfBadRef(err, subjects.ErrNotFound)
	}
	return out, nil
}

// SetSubjectStatus is the only status writer. Leaving active (in_memory or
// archived) cancels every OPEN scheduled message for that subject in the same
// transaction, so a passed-away pet can never get another reminder even if the
// caller forgets. Other subjects of the same customer are unaffected. (The
// worker still re-checks subject status at send time.)
func (s *PostgresStore) SetSubjectStatus(ctx context.Context, wsID, id string, st subjects.Status) (int, error) {
	if !st.Valid() {
		return 0, fmt.Errorf("%w: status %q", subjects.ErrInvalid, st)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	tag, err := tx.Exec(ctx, `update subjects set status=$3 where workspace_id=$1 and id=$2`, wsID, id, string(st))
	if err != nil {
		return 0, notFoundIfBadRef(err, subjects.ErrNotFound)
	}
	if tag.RowsAffected() == 0 {
		return 0, subjects.ErrNotFound
	}
	n := 0
	if st != subjects.StatusActive {
		if n, err = cancelOpen(ctx, tx, `workspace_id=$2 and subject_id=$3`, scheduler.ReasonSubjectInactive, wsID, id); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit(ctx)
}

func (s *PostgresStore) DeleteSubject(ctx context.Context, wsID, id string) error {
	tag, err := s.pool.Exec(ctx, `delete from subjects where workspace_id=$1 and id=$2`, wsID, id)
	if err != nil {
		return notFoundIfBadRef(err, subjects.ErrNotFound)
	}
	if tag.RowsAffected() == 0 {
		return subjects.ErrNotFound
	}
	return nil
}
