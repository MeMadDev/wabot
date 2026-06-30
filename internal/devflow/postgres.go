package devflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a development/ticket id does not exist.
var ErrNotFound = errors.New("not found")

// ErrDuplicateSlug is returned by CreateDevelopment when the slug is already taken
// (developments.slug is UNIQUE).
var ErrDuplicateSlug = errors.New("a development with that slug already exists")

// ErrDependsNotFound is returned by CreateTicket when the supplied depends_on id does
// not reference an existing ticket (the FK constraint is violated). The CLI surfaces a
// clean message instead of the raw pg error, mirroring how ErrDuplicateSlug is handled.
var ErrDependsNotFound = errors.New("depends-on ticket not found")

// PostgresStore implements Store against the dev-flow tables (migration 0014). It is
// self-contained: it opens its own pgx pool from a DATABASE_URL, so cmd/ticket can use
// it without constructing the whole bot store. The HTTP read API reuses the same type.
type PostgresStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore opens a connection pool from the given URL and verifies
// connectivity. Mirrors bot.NewPostgresStore (R3: same connection pattern).
func NewPostgresStore(ctx context.Context, url string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

// Close releases the pool.
func (s *PostgresStore) Close() { s.pool.Close() }

// CreateDevelopment inserts a development and returns it with its generated id +
// timestamps. A duplicate slug surfaces ErrDuplicateSlug.
func (s *PostgresStore) CreateDevelopment(ctx context.Context, slug, title, desc string) (Development, error) {
	d := Development{Slug: slug, Title: title, Description: desc}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO developments (slug, title, description)
		VALUES ($1, $2, $3)
		RETURNING id::text, status, created_at, updated_at`,
		slug, title, desc,
	).Scan(&d.ID, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return Development{}, ErrDuplicateSlug
		}
		return Development{}, fmt.Errorf("create development: %w", err)
	}
	return d, nil
}

// ListDevelopments returns every development (newest first), without nested tickets.
func (s *PostgresStore) ListDevelopments(ctx context.Context) ([]Development, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, slug, title, description, status, created_at, updated_at
		FROM developments
		ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list developments: %w", err)
	}
	defer rows.Close()

	var out []Development
	for rows.Next() {
		var d Development
		if err := rows.Scan(&d.ID, &d.Slug, &d.Title, &d.Description, &d.Status,
			&d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DevelopmentBySlug resolves a slug to its development (no nested tickets). Returns
// ErrNotFound if the slug is unknown.
func (s *PostgresStore) DevelopmentBySlug(ctx context.Context, slug string) (Development, error) {
	var d Development
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, slug, title, description, status, created_at, updated_at
		FROM developments WHERE slug=$1`, slug,
	).Scan(&d.ID, &d.Slug, &d.Title, &d.Description, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Development{}, ErrNotFound
	}
	if err != nil {
		return Development{}, fmt.Errorf("development by slug: %w", err)
	}
	return d, nil
}

// GetDevelopment returns the development plus its tickets, each with its comments,
// nested. Returns ErrNotFound if the id is unknown.
func (s *PostgresStore) GetDevelopment(ctx context.Context, id string) (Development, error) {
	var d Development
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, slug, title, description, status, created_at, updated_at
		FROM developments WHERE id=$1::uuid`, id,
	).Scan(&d.ID, &d.Slug, &d.Title, &d.Description, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Development{}, ErrNotFound
	}
	if err != nil {
		return Development{}, fmt.Errorf("get development: %w", err)
	}

	tickets, err := s.ListTickets(ctx, d.ID)
	if err != nil {
		return Development{}, err
	}
	// Attach each ticket's comments.
	for i := range tickets {
		comments, err := s.listComments(ctx, tickets[i].ID)
		if err != nil {
			return Development{}, err
		}
		tickets[i].Comments = comments
	}
	d.Tickets = tickets
	return d, nil
}

// CreateTicket inserts a ticket and returns it with its generated id + timestamps.
// depends_on, when set, must reference an existing ticket (FK enforced by the DB).
func (s *PostgresStore) CreateTicket(ctx context.Context, t Ticket) (Ticket, error) {
	var dependsOn any
	if t.DependsOn != "" {
		dependsOn = t.DependsOn
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO dev_tickets
			(development_id, from_agent, to_agent, title, detail, status, stage, sort_order, depends_on)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, created_at, updated_at`,
		t.DevelopmentID, t.FromAgent, t.ToAgent, t.Title, t.Detail, t.Status, t.Stage, t.SortOrder, dependsOn,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation (bad depends_on)
			return Ticket{}, ErrDependsNotFound
		}
		return Ticket{}, fmt.Errorf("create ticket: %w", err)
	}
	return t, nil
}

// UpdateTicketStatus moves a ticket to a new status, stamping updated_at (there is no
// DB trigger). Returns ErrNotFound if the id does not exist.
func (s *PostgresStore) UpdateTicketStatus(ctx context.Context, id, status string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE dev_tickets SET status=$2, updated_at=now() WHERE id=$1::uuid`,
		id, status)
	if err != nil {
		return fmt.Errorf("update ticket status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReassignTicket moves a ticket to the development identified by targetDevSlug,
// stamping updated_at. Returns ErrNotFound if the slug is unknown or the ticket id
// does not exist. Mirrors UpdateTicketStatus (parameterized, 0-rows → ErrNotFound).
func (s *PostgresStore) ReassignTicket(ctx context.Context, ticketID, targetDevSlug string) error {
	dev, err := s.DevelopmentBySlug(ctx, targetDevSlug)
	if err != nil {
		return err // ErrNotFound (unknown slug) or a wrapped query error
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE dev_tickets SET development_id=$2::uuid, updated_at=now() WHERE id=$1::uuid`,
		ticketID, dev.ID)
	if err != nil {
		return fmt.Errorf("reassign ticket: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListTickets returns the tickets of a development, ordered for stable display.
func (s *PostgresStore) ListTickets(ctx context.Context, devID string) ([]Ticket, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, development_id::text, from_agent, to_agent, title, detail,
		       status, stage, sort_order, coalesce(depends_on::text,''), created_at, updated_at
		FROM dev_tickets
		WHERE development_id=$1::uuid`, devID)
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}
	defer rows.Close()

	var out []Ticket
	for rows.Next() {
		var t Ticket
		if err := rows.Scan(&t.ID, &t.DevelopmentID, &t.FromAgent, &t.ToAgent, &t.Title,
			&t.Detail, &t.Status, &t.Stage, &t.SortOrder, &t.DependsOn,
			&t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortTickets(out)
	return out, nil
}

// CreateComment appends a comment to a ticket's trail.
func (s *PostgresStore) CreateComment(ctx context.Context, ticketID, fromAgent, body string) (Comment, error) {
	c := Comment{TicketID: ticketID, FromAgent: fromAgent, Body: body}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO dev_ticket_comments (ticket_id, from_agent, body)
		VALUES ($1::uuid, $2, $3)
		RETURNING id::text, created_at`,
		ticketID, fromAgent, body,
	).Scan(&c.ID, &c.CreatedAt)
	if err != nil {
		return Comment{}, fmt.Errorf("create comment: %w", err)
	}
	return c, nil
}

// listComments returns a ticket's comments oldest-first (append-only trail).
func (s *PostgresStore) listComments(ctx context.Context, ticketID string) ([]Comment, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, ticket_id::text, from_agent, body, created_at
		FROM dev_ticket_comments
		WHERE ticket_id=$1::uuid
		ORDER BY created_at`, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()

	var out []Comment
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.TicketID, &c.FromAgent, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
