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

	"github.com/memaddev/wabot/internal/llm"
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

create table if not exists messages (
    id            bigserial primary key,
    bot_id        text        not null,
    wa_id         text        not null,           -- the contact (user)
    direction     text        not null,           -- 'in' | 'out'
    body          text        not null default '',
    wa_message_id text,                            -- WhatsApp id (inbound dedup)
    created_at    timestamptz not null default now()
);
alter table messages add column if not exists status text;  -- outbound: sent|delivered|read|failed
-- inbound dedup: a retried delivery has the same wa_message_id
create unique index if not exists messages_inbound_wamid
    on messages (wa_message_id) where direction = 'in' and wa_message_id is not null;
-- outbound status lookups by wamid
create index if not exists messages_out_wamid
    on messages (wa_message_id) where direction = 'out' and wa_message_id is not null;
create index if not exists messages_bot_wa_time on messages (bot_id, wa_id, created_at);

create table if not exists conversation_state (
    bot_id     text        not null,
    wa_id      text        not null,
    needs_attention boolean not null default false,
    note       text        not null default '',
    updated_at timestamptz not null default now(),
    primary key (bot_id, wa_id)
);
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

// --- ConvoLog (message persistence + inbound dedup) ---

// RecordInbound stores a user message; returns false if wa_message_id was
// already recorded (a Meta retry), so the caller skips re-processing.
func (s *PostgresStore) RecordInbound(botID, waID, body, waMessageID string) bool {
	ctx := context.Background()
	if waMessageID != "" {
		tag, err := s.pool.Exec(ctx,
			`insert into messages (bot_id,wa_id,direction,body,wa_message_id)
			 values ($1,$2,'in',$3,$4) on conflict do nothing`,
			botID, waID, body, waMessageID)
		if err != nil {
			return true // on error, don't drop the message
		}
		return tag.RowsAffected() == 1 // 0 => duplicate (conflict)
	}
	_, _ = s.pool.Exec(ctx,
		`insert into messages (bot_id,wa_id,direction,body) values ($1,$2,'in',$3)`,
		botID, waID, body)
	return true
}

// RecordOutbound stores a message we sent, tagged with its wamid + initial
// status so delivery/read updates can be matched to it.
func (s *PostgresStore) RecordOutbound(botID, waID, body, waMessageID string) {
	_, _ = s.pool.Exec(context.Background(),
		`insert into messages (bot_id,wa_id,direction,body,wa_message_id,status)
		 values ($1,$2,'out',$3,nullif($4,''),'sent')`,
		botID, waID, body, waMessageID)
}

// statusRank orders statuses so we never downgrade (e.g. a late "delivered"
// after "read" is ignored).
var statusRank = map[string]int{"sent": 1, "delivered": 2, "read": 3, "failed": 3}

// UpdateStatus advances the status of a sent message (matched by wamid),
// never moving backwards.
func (s *PostgresStore) UpdateStatus(waMessageID, status string) {
	if waMessageID == "" || status == "" {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update messages set status=$2
		 where wa_message_id=$1 and direction='out'
		   and coalesce($3,0) >= coalesce((select case status
		        when 'sent' then 1 when 'delivered' then 2 when 'read' then 3 when 'failed' then 3 else 0 end), 0)`,
		waMessageID, status, statusRank[status])
}

// Flag marks a conversation as needing staff attention with a note.
func (s *PostgresStore) Flag(botID, waID, note string) {
	_, _ = s.pool.Exec(context.Background(),
		`insert into conversation_state (bot_id,wa_id,needs_attention,note,updated_at)
		 values ($1,$2,true,$3,now())
		 on conflict (bot_id,wa_id) do update set needs_attention=true, note=$3, updated_at=now()`,
		botID, waID, note)
}

// SetHandled clears the attention flag for a conversation.
func (s *PostgresStore) SetHandled(botID, waID string) {
	_, _ = s.pool.Exec(context.Background(),
		`insert into conversation_state (bot_id,wa_id,needs_attention,updated_at)
		 values ($1,$2,false,now())
		 on conflict (bot_id,wa_id) do update set needs_attention=false, updated_at=now()`,
		botID, waID)
}

// History returns the most recent turns for (botID, waID), oldest first.
func (s *PostgresStore) History(botID, waID string) []llm.Message {
	rows, err := s.pool.Query(context.Background(),
		`select direction, body from (
		    select direction, body, created_at, id from messages
		    where bot_id=$1 and wa_id=$2 order by created_at desc, id desc limit $3
		 ) t order by created_at asc, id asc`,
		botID, waID, historyLimit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []llm.Message
	for rows.Next() {
		var dir, body string
		if rows.Scan(&dir, &body) != nil {
			continue
		}
		role := llm.RoleUser
		if dir == "out" {
			role = llm.RoleAssistant
		}
		out = append(out, llm.Message{Role: role, Text: body})
	}
	return out
}

// Conversations lists each contact's thread for a bot (most recent first).
func (s *PostgresStore) Conversations(botID string) ([]ConversationSummary, error) {
	rows, err := s.pool.Query(context.Background(),
		`select m.wa_id, count(*) as cnt, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=$1 and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    coalesce(cs.needs_attention,false), coalesce(cs.note,'')
		 from messages m
		 left join conversation_state cs on cs.bot_id=m.bot_id and cs.wa_id=m.wa_id
		 where m.bot_id=$1
		 group by m.wa_id, cs.needs_attention, cs.note
		 order by coalesce(cs.needs_attention,false) desc, last_at desc`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConversationSummary
	for rows.Next() {
		var c ConversationSummary
		var lastAt time.Time
		if err := rows.Scan(&c.WaID, &c.Count, &lastAt, &c.LastMessage, &c.NeedsAttention, &c.Note); err != nil {
			return nil, err
		}
		c.LastAt = lastAt.Format(time.RFC3339)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ConversationMessages returns the full thread for one contact (oldest first).
func (s *PostgresStore) ConversationMessages(botID, waID string) ([]StoredMessage, error) {
	rows, err := s.pool.Query(context.Background(),
		`select direction, body, coalesce(status,''), created_at from messages
		 where bot_id=$1 and wa_id=$2 order by created_at asc, id asc limit 500`,
		botID, waID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredMessage
	for rows.Next() {
		var m StoredMessage
		var at time.Time
		if err := rows.Scan(&m.Direction, &m.Body, &m.Status, &at); err != nil {
			return nil, err
		}
		m.CreatedAt = at.Format(time.RFC3339)
		out = append(out, m)
	}
	return out, rows.Err()
}
