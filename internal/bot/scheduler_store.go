package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/scheduler"
)

// PostgresStore implements scheduler.Store (migration 0053). Every statement but
// ClaimDueScheduled/ReapStaleScheduled (the worker's cross-workspace operations)
// is scoped by workspace_id; the composite FKs in 0051/0053 additionally make it
// impossible for a row to reference another workspace's customer, or a subject
// of a different customer.

var _ scheduler.Store = (*PostgresStore)(nil)

const schedColumns = `id::text, workspace_id::text, customer_profile_id::text,
	coalesce(subject_id::text, ''), kind, category, template_key, payload::text, due_at,
	status, coalesce(dedupe_key, ''), attempts, last_error, coalesce(wa_message_id, ''),
	created_at, updated_at, sent_at, vertical`

// openStatuses is the SQL predicate for claimable / dedupe-able rows. It MUST
// match the partial index predicates in 0053 (the ON CONFLICT arbiter is inferred
// from it).
const openStatuses = `status in ('pending', 'deferred')`

// newerOpenExists is true when ANOTHER open row of the same customer holds the
// dedupe key of the row aliased m — that row replaced m, so m must not re-open
// (it would also violate scheduled_messages_open_dedupe_uq). The single
// definition of "superseded"; the scope mirrors the unique index in 0053.
const newerOpenExists = `exists (select 1 from scheduled_messages o
	 where o.workspace_id = m.workspace_id and o.customer_profile_id = m.customer_profile_id
	   and o.dedupe_key = m.dedupe_key and o.id <> m.id and o.status in ('pending', 'deferred'))`

// maxLastError caps scheduled_messages.last_error. It holds one of the fixed
// scheduler.Reason* codes — never message bodies, template payloads or customer data.
const maxLastError = 200

// clipReason trims and caps a last_error reason at maxLastError runes.
func clipReason(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxLastError {
		return string(r[:maxLastError])
	}
	return s
}

func scanSched(row pgx.Row) (scheduler.Message, error) {
	var m scheduler.Message
	var payload, status string
	err := row.Scan(&m.ID, &m.WorkspaceID, &m.CustomerProfileID, &m.SubjectID, &m.Kind, &m.Category,
		&m.TemplateKey, &payload, &m.DueAt, &status, &m.DedupeKey, &m.Attempts, &m.LastError,
		&m.WAMessageID, &m.CreatedAt, &m.UpdatedAt, &m.SentAt, &m.Vertical)
	m.Payload = json.RawMessage(payload)
	m.Status = scheduler.Status(status)
	return m, err
}

func (s *PostgresStore) EnqueueScheduled(ctx context.Context, m scheduler.Message) (scheduler.Message, error) {
	return enqueueScheduled(ctx, s.pool, m)
}

func enqueueScheduled(ctx context.Context, db queryRower, m scheduler.Message) (scheduler.Message, error) {
	m.Kind, m.Category = strings.TrimSpace(m.Kind), strings.TrimSpace(m.Category)
	if m.WorkspaceID == "" || m.CustomerProfileID == "" || m.Kind == "" || m.Category == "" || m.DueAt.IsZero() {
		return scheduler.Message{}, fmt.Errorf("%w: workspace, customer, kind, category and due_at are required", scheduler.ErrInvalid)
	}
	payload := "{}"
	if len(m.Payload) > 0 {
		var obj map[string]any
		if err := json.Unmarshal(m.Payload, &obj); err != nil || obj == nil {
			return scheduler.Message{}, fmt.Errorf("%w: payload must be a JSON object", scheduler.ErrInvalid)
		}
		payload = string(m.Payload)
	}
	// One statement: plain insert, or — when an OPEN row holds the same dedupe key —
	// overwrite it in place (id kept; attempts reset: a new reminder is a new
	// message). A NULL key never conflicts. A row already 'sending' is outside the
	// arbiter index, so it is never mutated here.
	row := db.QueryRow(ctx, `
		insert into scheduled_messages
		       (workspace_id, customer_profile_id, subject_id, kind, category, template_key,
		        payload, due_at, dedupe_key)
		values ($1, $2, nullif($3, '')::uuid, $4, $5, $6, $7::jsonb, $8, nullif($9, ''))
		on conflict (workspace_id, customer_profile_id, dedupe_key)
		   where `+openStatuses+` and dedupe_key is not null
		do update set subject_id          = excluded.subject_id,
		              kind                = excluded.kind,
		              category            = excluded.category,
		              template_key        = excluded.template_key,
		              payload             = excluded.payload,
		              due_at              = excluded.due_at,
		              status              = 'pending',
		              attempts            = 0,
		              last_error          = '',
		              wa_message_id       = null,
		              sent_at             = null
		returning `+schedColumns,
		m.WorkspaceID, m.CustomerProfileID, m.SubjectID, m.Kind, m.Category, m.TemplateKey,
		payload, m.DueAt, m.DedupeKey)
	out, err := scanSched(row)
	if err != nil {
		// 23503 here = the customer is not in the workspace, or the subject is not
		// a subject of THIS customer (triple FK) — fail closed.
		return scheduler.Message{}, notFoundIfBadRef(err, scheduler.ErrNotFound)
	}
	return out, nil
}

func (s *PostgresStore) ClaimDueScheduled(ctx context.Context, asOf time.Time, limit int) ([]scheduler.Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	// A single statement is one transaction: the CTE locks the due rows (skipping
	// any another claimer holds) and the UPDATE flips them to 'sending' before the
	// locks release, so concurrent claimers get disjoint sets. The outer SELECT
	// orders the claimed batch oldest-due first.
	rows, err := s.pool.Query(ctx, `
		with due as (
		    select id from scheduled_messages
		     where `+openStatuses+` and due_at <= $1
		     order by due_at, id
		     limit $2
		     for update skip locked),
		claimed as (
		    update scheduled_messages m
		       set status = 'sending'
		      from due
		     where m.id = due.id
		    returning m.*)
		select `+schedColumns+` from claimed order by due_at, id`, asOf, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scheduler.Message
	for rows.Next() {
		m, err := scanSched(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// transition runs an UPDATE that must hit exactly one 'sending' row in wsID.
func (s *PostgresStore) transition(ctx context.Context, sql string, args ...any) error {
	tag, err := s.pool.Exec(ctx, sql, args...)
	if err != nil {
		return notFoundIfBadRef(err, scheduler.ErrNotFound)
	}
	if tag.RowsAffected() == 0 {
		return scheduler.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) MarkScheduledSent(ctx context.Context, wsID, id, waMessageID string) error {
	return s.transition(ctx, `
		update scheduled_messages
		   set status='sent', sent_at=now(), attempts=attempts+1, last_error='',
		       wa_message_id=nullif($3, '')
		 where workspace_id=$1 and id=$2 and status='sending'`, wsID, id, waMessageID)
}

func (s *PostgresStore) MarkScheduledFailed(ctx context.Context, wsID, id, reason string, attempted bool) error {
	return s.transition(ctx, `
		update scheduled_messages
		   set status='failed', last_error=$3,
		       attempts = attempts + case when $4::bool then 1 else 0 end
		 where workspace_id=$1 and id=$2 and status='sending'`, wsID, id, clipReason(reason), attempted)
}

func (s *PostgresStore) MarkScheduledDeferred(ctx context.Context, wsID, id string, until time.Time, reason string, attempted bool) error {
	err := s.transition(ctx, `
		update scheduled_messages m
		   set status     = case when `+newerOpenExists+` then 'cancelled' else 'deferred' end,
		       due_at     = case when `+newerOpenExists+` then m.due_at else $3 end,
		       last_error = case when `+newerOpenExists+` then $6 else $4 end,
		       attempts   = m.attempts + case when $5::bool then 1 else 0 end
		 where m.workspace_id=$1 and m.id=$2 and m.status='sending'`,
		wsID, id, until, clipReason(reason), attempted, scheduler.ReasonSuperseded)
	if isUniqueViolation(err) {
		// A newer row was enqueued between the check and the write.
		return s.MarkScheduledCancelled(ctx, wsID, id, scheduler.ReasonSuperseded)
	}
	return err
}

// MarkScheduledCancelled moves a claimed ('sending') row to 'cancelled' — a
// send-time check said don't send. No attempt is counted.
func (s *PostgresStore) MarkScheduledCancelled(ctx context.Context, wsID, id, reason string) error {
	return s.transition(ctx, `
		update scheduled_messages set status='cancelled', last_error=$3
		 where workspace_id=$1 and id=$2 and status='sending'`, wsID, id, clipReason(reason))
}

// ReapStaleScheduled relies on the scheduled_messages set_updated_at trigger
// (0053): the claim's UPDATE stamps updated_at = now(), so updated_at is the
// moment the row entered 'sending'.
func (s *PostgresStore) ReapStaleScheduled(ctx context.Context, olderThan time.Duration) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		update scheduled_messages
		   set status='failed', last_error=$2
		 where status='sending' and updated_at < now() - make_interval(secs => $1)`,
		olderThan.Seconds(), scheduler.ReasonInterrupted)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// cancelOpen is THE cancel path: it moves OPEN rows matching where to
// 'cancelled'. $1 is the reason; where's own placeholders start at $2 (args).
func cancelOpen(ctx context.Context, db execer, where, reason string, args ...any) (int, error) {
	tag, err := db.Exec(ctx, `
		update scheduled_messages set status='cancelled', last_error=$1
		 where (`+where+`) and `+openStatuses, append([]any{clipReason(reason)}, args...)...)
	if err != nil {
		return 0, notFoundIfBadRef(err, scheduler.ErrNotFound)
	}
	return int(tag.RowsAffected()), nil
}

func (s *PostgresStore) CancelScheduled(ctx context.Context, wsID, id, reason string) error {
	n, err := cancelOpen(ctx, s.pool, `workspace_id=$2 and id=$3`, reason, wsID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return scheduler.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) CancelScheduledBySubject(ctx context.Context, wsID, subjectID, reason string) (int, error) {
	return cancelOpen(ctx, s.pool, `workspace_id=$2 and subject_id=$3`, reason, wsID, subjectID)
}

func (s *PostgresStore) CancelScheduledByCustomer(ctx context.Context, wsID, profileID, vertical, category, reason string) (int, error) {
	return cancelOpen(ctx, s.pool, `workspace_id=$2 and customer_profile_id=$3 and vertical=$4 and ($5::text = '' or category=$5)`,
		reason, wsID, profileID, vertical, category)
}

func (s *PostgresStore) GetScheduled(ctx context.Context, wsID, id string) (scheduler.Message, error) {
	m, err := scanSched(s.pool.QueryRow(ctx,
		`select `+schedColumns+` from scheduled_messages where workspace_id=$1 and id=$2`, wsID, id))
	if err != nil {
		return scheduler.Message{}, notFoundIfBadRef(err, scheduler.ErrNotFound)
	}
	return m, nil
}

// ListScheduledByCustomer page size: the default, and the cap.
const (
	defaultScheduledList = 100
	maxScheduledList     = 500
)

func (s *PostgresStore) ListScheduledByCustomer(ctx context.Context, wsID, profileID string, limit int) ([]scheduler.Message, error) {
	if limit <= 0 || limit > maxScheduledList {
		limit = defaultScheduledList
	}
	rows, err := s.pool.Query(ctx, `
		select `+schedColumns+` from scheduled_messages
		 where workspace_id=$1 and customer_profile_id=$2
		 order by due_at desc, id limit $3`, wsID, profileID, limit)
	if err != nil {
		return nil, notFoundIfBadRef(err, scheduler.ErrNotFound)
	}
	defer rows.Close()
	out := []scheduler.Message{}
	for rows.Next() {
		m, err := scanSched(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
