package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// schemaSQL mirrors migrations/0001_init.sql. Kept here so the server can run it
// at startup (idempotent). The migrations/ file is the canonical copy for
// manual/tooling runs.
const schemaSQL = `
create table if not exists bots (
    id              text primary key,
    name            text        not null,
    phone_number_id text        not null unique,
    model           text        not null default '',
    disabled        boolean     not null default false,
    system_prompt   text        not null default '',
    templates       jsonb       not null default '[]'::jsonb,
    tenant_id       uuid,
    created_at      timestamptz not null default now(),
    updated_at      timestamptz not null default now()
);
create or replace function set_updated_at() returns trigger as $$
begin new.updated_at = now(); return new; end;
$$ language plpgsql;
drop trigger if exists bots_set_updated_at on bots;
create trigger bots_set_updated_at before update on bots
    for each row execute function set_updated_at();
`

// PostgresStore persists bots in Postgres (Supabase). Templates live in a JSONB
// column, so the round-trip matches BotConfig exactly.
type PostgresStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore opens a connection pool and verifies connectivity.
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

// Migrate applies the schema (idempotent).
func (s *PostgresStore) Migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, schemaSQL)
	return err
}

// Close releases the pool.
func (s *PostgresStore) Close() { s.pool.Close() }

func (s *PostgresStore) List() ([]BotConfig, error) {
	ctx := context.Background()
	rows, err := s.pool.Query(ctx,
		`select id,name,phone_number_id,model,disabled,system_prompt,templates from bots order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []BotConfig
	for rows.Next() {
		cfg, err := scanBot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *PostgresStore) Get(id string) (BotConfig, error) {
	if !validID.MatchString(id) {
		return BotConfig{}, fmt.Errorf("invalid bot id %q", id)
	}
	row := s.pool.QueryRow(context.Background(),
		`select id,name,phone_number_id,model,disabled,system_prompt,templates from bots where id=$1`, id)
	cfg, err := scanBot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BotConfig{}, fmt.Errorf("bot %q not found", id)
	}
	return cfg, err
}

func (s *PostgresStore) Save(cfg BotConfig) (BotConfig, error) {
	if err := validateConfig(&cfg); err != nil {
		return BotConfig{}, err
	}
	tpl, err := json.Marshal(cfg.Templates)
	if err != nil {
		return BotConfig{}, err
	}
	_, err = s.pool.Exec(context.Background(),
		`insert into bots (id,name,phone_number_id,model,disabled,system_prompt,templates)
		 values ($1,$2,$3,$4,$5,$6,$7)
		 on conflict (id) do update set
		   name=excluded.name, phone_number_id=excluded.phone_number_id,
		   model=excluded.model, disabled=excluded.disabled,
		   system_prompt=excluded.system_prompt, templates=excluded.templates`,
		cfg.ID, cfg.Name, cfg.PhoneNumberID, cfg.Model, cfg.Disabled, cfg.SystemPrompt, tpl)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return BotConfig{}, fmt.Errorf("phone_number_id %q already used by another bot", cfg.PhoneNumberID)
		}
		return BotConfig{}, err
	}
	return cfg, nil
}

func (s *PostgresStore) Delete(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	_, err := s.pool.Exec(context.Background(), `delete from bots where id=$1`, id)
	return err
}

// scanBot reads a row (from Query or QueryRow) into a BotConfig.
func scanBot(row pgx.Row) (BotConfig, error) {
	var cfg BotConfig
	var tpl []byte
	if err := row.Scan(&cfg.ID, &cfg.Name, &cfg.PhoneNumberID, &cfg.Model, &cfg.Disabled, &cfg.SystemPrompt, &tpl); err != nil {
		return BotConfig{}, err
	}
	if len(tpl) > 0 {
		if err := json.Unmarshal(tpl, &cfg.Templates); err != nil {
			return BotConfig{}, fmt.Errorf("decode templates for %q: %w", cfg.ID, err)
		}
	}
	return cfg, nil
}
