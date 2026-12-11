package bot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
	"github.com/memaddev/wabot/migrations"
)

// PostgresStore persists bots in Postgres (Supabase). Templates live in a JSONB
// column, so the round-trip matches BotConfig exactly.
type PostgresStore struct {
	pool *pgxpool.Pool
	// tx, when set, is the transaction the methods that read through db()
	// run on (inTx); pool is then nil.
	tx pgx.Tx
	// applySlots caps plan applies holding a connection at once (one
	// transaction each, possibly across slow gateway calls), so they never
	// take the whole pool: planApplySlots(MaxConns).
	applySlots chan struct{}
	// logsPool is the dedicated Ask-AI logs pool (UseLogsPool); nil = none.
	logsPool atomic.Pointer[pgxpool.Pool]
	// logsRoleFallback: Ask-AI may run on the main pool as SET ROLE (local dev).
	logsRoleFallback atomic.Bool
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore opens a connection pool and verifies connectivity.
func NewPostgresStore(ctx context.Context, url string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse postgres url: %w", err)
	}
	applyPoolDefaults(cfg, url)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool, applySlots: make(chan struct{}, planApplySlots(cfg.MaxConns))}, nil
}

// Pool is the store's connection pool, for packages that keep their own tables
// on the same database (internal/notify): one pool per process on the free tier.
func (s *PostgresStore) Pool() *pgxpool.Pool { return s.pool }

// Migrate applies the schema from the embedded migration files in order
// (idempotent). The migrations package is the single source of truth for the
// schema (ARCHITECTURE_AUDIT.md §1) — there is no hand-mirrored constant.
func (s *PostgresStore) Migrate(ctx context.Context) error {
	steps, err := migrations.All()
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	// schema_migrations records which files (by name + content hash) have run, so
	// unchanged migrations are skipped on boot instead of re-executed every time
	// (ARCHITECTURE_AUDIT.md / EXECUTION_PLAN Q1). The files stay idempotent, so an
	// EDITED migration (new hash) safely re-runs; an unchanged one is a fast no-op.
	if _, err := s.pool.Exec(ctx, `create table if not exists schema_migrations (
	    name       text        primary key,
	    sha256     text        not null,
	    applied_at timestamptz not null default now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	// One read for every recorded hash: a per-file check costs one pooler round
	// trip each, which a cold boot on Render pays before it can serve.
	applied, err := s.appliedMigrations(ctx)
	if err != nil {
		return err
	}
	for _, m := range steps {
		sum := sha256.Sum256([]byte(m.SQL))
		hash := hex.EncodeToString(sum[:])
		if applied[m.Name] == hash {
			continue
		}
		if _, err := s.pool.Exec(ctx, m.SQL); err != nil {
			return fmt.Errorf("migration %s: %w", m.Name, err)
		}
		if _, err := s.pool.Exec(ctx,
			`insert into schema_migrations (name, sha256) values ($1, $2)
			 on conflict (name) do update set sha256=excluded.sha256, applied_at=now()`,
			m.Name, hash); err != nil {
			return fmt.Errorf("record migration %s: %w", m.Name, err)
		}
	}
	return nil
}

// appliedMigrations maps each recorded migration name to its content hash.
func (s *PostgresStore) appliedMigrations(ctx context.Context) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `select name, sha256 from schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var name, hash string
		if err := rows.Scan(&name, &hash); err != nil {
			return nil, fmt.Errorf("read schema_migrations: %w", err)
		}
		m[name] = hash
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	return m, nil
}

// Close releases the pool.
func (s *PostgresStore) Close() { s.pool.Close() }

func (s *PostgresStore) List() ([]BotConfig, error) {
	ctx := context.Background()
	rows, err := s.pool.Query(ctx,
		`select `+botColumns+` from bots order by id`)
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
		`select `+botColumns+` from bots where id=$1`, id)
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
	// Encrypt a newly-provided WhatsApp token; an empty token leaves the stored
	// one untouched (coalesce below), so editing other fields never wipes it.
	var encToken string
	if cfg.AccessToken != "" {
		encToken, err = encryptSecret(cfg.AccessToken)
		if err != nil {
			return BotConfig{}, err
		}
	}
	// Store NULL (not '') for a number-less bot so the partial unique index lets
	// many of them coexist; nullif maps the empty string to NULL.
	tag, err := s.pool.Exec(context.Background(),
		`insert into bots (id,name,phone_number_id,model,disabled,system_prompt,templates,access_token,public_enabled,whatsapp_number)
		 values ($1,$2,nullif($3,''),$4,$5,$6,$7,nullif($8,''),$9,nullif($10,''))
		 on conflict (id) do update set
		   name=excluded.name, phone_number_id=excluded.phone_number_id,
		   model=excluded.model, disabled=excluded.disabled,
		   system_prompt=excluded.system_prompt, templates=excluded.templates,
		   access_token=coalesce(nullif($8,''), bots.access_token),
		   public_enabled=excluded.public_enabled,
		   whatsapp_number=nullif($10,'')
		 where `+keepPausedNumberSQL,
		cfg.ID, cfg.Name, cfg.PhoneNumberID, cfg.Model, cfg.Disabled, cfg.SystemPrompt, tpl, encToken, cfg.PublicEnabled, cfg.WhatsAppNumber)
	if err != nil {
		return BotConfig{}, numberTaken(err)
	}
	if tag.RowsAffected() == 0 {
		return BotConfig{}, ErrAdminPaused
	}
	// Never echo the secret back; reflect connection state instead.
	if cfg.AccessToken != "" {
		cfg.WhatsAppConnected = true
	}
	cfg.AccessToken = ""
	return cfg, nil
}

// BotAccessToken returns the decrypted per-bot WhatsApp token, or "" if the bot
// has none (caller falls back to the global token).
func (s *PostgresStore) BotAccessToken(botID string) (string, error) {
	var enc *string
	err := s.pool.QueryRow(context.Background(),
		`select access_token from bots where id=$1`, botID).Scan(&enc)
	if errors.Is(err, pgx.ErrNoRows) || enc == nil || *enc == "" {
		return "", nil // no token → caller uses the global token
	}
	if err != nil {
		return "", err // real DB error: surface it so the caller logs + falls back
	}
	return decryptSecret(*enc)
}

func (s *PostgresStore) Delete(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	return s.deleteBotUnlessPaused(`id=$1`, id)
}

// ── Workspace-scoped bot CRUD ─────────────────────────────────────────────────

// ListByWorkspace returns the workspace's bots in one mode (bots.vertical).
func (s *PostgresStore) ListByWorkspace(wsID, vertical string) ([]BotConfig, error) {
	ctx := context.Background()
	rows, err := s.pool.Query(ctx,
		`select `+botColumns+`
		 from bots where workspace_id=$1 and vertical=$2 order by id`, wsID, vertical)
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

// GetInWorkspace returns a bot only when it belongs to the given workspace.
func (s *PostgresStore) GetInWorkspace(id, wsID string) (BotConfig, error) {
	if !validID.MatchString(id) {
		return BotConfig{}, fmt.Errorf("invalid bot id %q", id)
	}
	row := s.pool.QueryRow(context.Background(),
		`select `+botColumns+`
		 from bots where id=$1 and workspace_id=$2`, id, wsID)
	cfg, err := scanBot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BotConfig{}, fmt.Errorf("bot %q not found", id)
	}
	return cfg, err
}

// SaveInWorkspace validates, persists a bot, and ties it to a workspace.
// On conflict the workspace_id is only set when the row had none (backfill path).
// cfg.Vertical is stamped on insert only: a bot belongs to one mode for life, so
// an update never changes bots.vertical. An existing id is updated only when it is
// this workspace's bot in the same mode; any other match writes nothing and
// returns ErrBotIDTaken (never a silent success). An admin-paused bot keeps its
// number: a change (clearing included) writes nothing and returns ErrAdminPaused.
func (s *PostgresStore) SaveInWorkspace(cfg BotConfig, wsID string) (BotConfig, error) {
	saved, err := s.writeBot(cfg, wsID, `
		 on conflict (id) do update set
		   name=excluded.name, phone_number_id=excluded.phone_number_id,
		   model=excluded.model, disabled=excluded.disabled,
		   system_prompt=excluded.system_prompt, templates=excluded.templates,
		   access_token=coalesce(nullif($8,''), bots.access_token),
		   public_enabled=excluded.public_enabled,
		   whatsapp_number=nullif($10,''),
		   workspace_id=coalesce(bots.workspace_id, excluded.workspace_id)
		 where (bots.workspace_id is null or bots.workspace_id = $11) and bots.vertical = $12
		   and `+keepPausedNumberSQL)
	if errors.Is(err, ErrBotIDTaken) {
		if paused, perr := s.pausedNumberChange(cfg.ID, wsID, cfg.Vertical, cfg.PhoneNumberID); perr != nil {
			return BotConfig{}, perr
		} else if paused {
			return BotConfig{}, ErrAdminPaused
		}
	}
	return saved, err
}

// BotVerticalForNumber returns the mode of this workspace's bot bound to
// phoneNumberID (found=false when none).
func (s *PostgresStore) BotVerticalForNumber(wsID, phoneNumberID string) (string, bool, error) {
	var v string
	err := s.pool.QueryRow(context.Background(),
		`select vertical from bots where workspace_id=$1 and phone_number_id=$2`, wsID, phoneNumberID).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// DeleteInWorkspace deletes a bot only when it belongs to the given workspace.
func (s *PostgresStore) DeleteInWorkspace(id, wsID string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	return s.deleteBotUnlessPaused(`id=$1 and workspace_id=$2`, id, wsID)
}

// ── WorkspaceStore implementation ─────────────────────────────────────────────

func (s *PostgresStore) GetOrCreateWorkspace(ownerID string) (Workspace, error) {
	var ws Workspace
	err := s.pool.QueryRow(context.Background(), `
		insert into workspaces (owner_id, name, plan)
		values ($1, '', 'free_trial')
		on conflict (owner_id) do update set owner_id = excluded.owner_id
		returning id, owner_id, name, plan, pause_resume_minutes, vertical, created_at, updated_at
	`, ownerID).Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.PauseResumeMinutes, &ws.Vertical, &ws.CreatedAt, &ws.UpdatedAt)
	return ws, err
}

func (s *PostgresStore) GetWorkspace(id string) (Workspace, error) {
	var ws Workspace
	err := s.pool.QueryRow(context.Background(),
		`select id, owner_id, name, plan, pause_resume_minutes, vertical, created_at, updated_at from workspaces where id=$1`, id).
		Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.PauseResumeMinutes, &ws.Vertical, &ws.CreatedAt, &ws.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Workspace{}, fmt.Errorf("workspace %q not found", id)
	}
	return ws, err
}

func (s *PostgresStore) UpdateWorkspace(ws Workspace) (Workspace, error) {
	err := s.pool.QueryRow(context.Background(), `
		update workspaces set name=$2, plan=$3, pause_resume_minutes=$4
		where id=$1
		returning id, owner_id, name, plan, pause_resume_minutes, vertical, created_at, updated_at
	`, ws.ID, ws.Name, ws.Plan, ws.PauseResumeMinutes).
		Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.PauseResumeMinutes, &ws.Vertical, &ws.CreatedAt, &ws.UpdatedAt)
	return ws, err
}

// SetWorkspaceVertical sets (or clears, with VerticalNone) the workspace's
// vertical (the admin path; AdoptWorkspaceVertical is the self-serve one). A missing workspace is
// ErrNotFound; a value outside the known set is ErrUnknownVertical.
func (s *PostgresStore) SetWorkspaceVertical(ctx context.Context, wsID, vertical string) error {
	vertical = strings.TrimSpace(vertical)
	if !IsKnownVertical(vertical) {
		return fmt.Errorf("%w: %q", ErrUnknownVertical, vertical)
	}
	tag, err := s.pool.Exec(ctx, `update workspaces set vertical=$2 where id=$1`, wsID, vertical)
	if err != nil {
		return notFoundIfBadRef(err, ErrNotFound)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AdoptWorkspaceVertical sets the vertical only while the workspace has none,
// and returns the workspace's vertical afterwards: a vertical already set (this
// one or another) is never overwritten, and none is ever cleared here — the
// self-serve "turn on" path; SetWorkspaceVertical stays the admin path. The
// conditional UPDATE makes concurrent calls safe. A missing workspace is
// ErrNotFound; VerticalNone or an unknown value is ErrUnknownVertical; a
// workspace with Products-mode data (productsDataSQL) is ErrHasProductsData.
//
// Accepted race (security review m6): the guard is one UPDATE under READ
// COMMITTED, so a Products bot, product or order created concurrently while the
// workspace is still in Products mode can commit just after the check and end up hidden behind
// Pets. Impact is limited to the owner's own data being hidden (nothing lost or
// leaked) and the admin can switch the mode back. productsDataSQL deliberately
// ignores Products contacts and campaigns: they alone do not block the switch.
func (s *PostgresStore) AdoptWorkspaceVertical(ctx context.Context, wsID, vertical string) (string, error) {
	if vertical == VerticalNone || !IsKnownVertical(vertical) {
		return "", fmt.Errorf("%w: %q", ErrUnknownVertical, vertical)
	}
	tag, err := s.pool.Exec(ctx, `update workspaces set vertical=$2 where id=$1 and vertical='' and not `+productsDataSQL, wsID, vertical)
	if err != nil {
		return "", notFoundIfBadRef(err, ErrNotFound)
	}
	if tag.RowsAffected() == 1 {
		return vertical, nil
	}
	var cur string
	if err := s.pool.QueryRow(ctx, `select vertical from workspaces where id=$1`, wsID).Scan(&cur); err != nil {
		return "", notFoundIfBadRef(err, ErrNotFound)
	}
	if cur == VerticalNone {
		return "", ErrHasProductsData
	}
	return cur, nil
}

func (s *PostgresStore) ListWorkspaces() ([]Workspace, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id, owner_id, name, plan, pause_resume_minutes, vertical, created_at, updated_at from workspaces order by created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workspace
	for rows.Next() {
		var ws Workspace
		if err := rows.Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.PauseResumeMinutes, &ws.Vertical, &ws.CreatedAt, &ws.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// ── Admin workspace listing ───────────────────────────────────────────────────

// ListAdminWorkspaces returns all workspaces with their owner email, bots,
// and computed channel statuses. Used exclusively by the platform admin panel.
func (s *PostgresStore) ListAdminWorkspaces(ctx context.Context) ([]AdminWorkspaceDetail, error) {
	return listAdminWorkspaces(ctx, s.pool, time.Now())
}

// listAdminWorkspaces runs a fixed number of queries on q, whatever the
// workspace count (no per-row lookups).
func listAdminWorkspaces(ctx context.Context, q adminQuerier, now time.Time) ([]AdminWorkspaceDetail, error) {
	// 1. All workspaces + owner email.
	wsRows, err := q.Query(ctx, `
		SELECT w.id, w.owner_id, u.email, w.name, w.plan, w.vertical, w.created_at
		FROM workspaces w
		JOIN auth.users u ON u.id = w.owner_id
		ORDER BY w.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer wsRows.Close()

	var details []AdminWorkspaceDetail
	wsIndex := map[string]int{} // workspace id → slice index
	for wsRows.Next() {
		var d AdminWorkspaceDetail
		if err := wsRows.Scan(&d.ID, &d.OwnerID, &d.OwnerEmail, &d.Name, &d.Plan, &d.Vertical, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.WebsiteStatus = "not_connected"   // updated below from website_config
		d.InstagramStatus = "not_connected" // updated below from instagram_connections
		d.MarketingStatus = "premium"
		wsIndex[d.ID] = len(details)
		details = append(details, d)
	}
	if err := wsRows.Err(); err != nil {
		return nil, err
	}

	// Website status per workspace (Website pillar is live): a published site →
	// "active", an unpublished draft → "draft", none → "not_connected".
	if siteRows, err := q.Query(ctx, `select workspace_id::text, published from website_config`); err == nil {
		for siteRows.Next() {
			var wsid string
			var published bool
			if siteRows.Scan(&wsid, &published) == nil {
				if idx, ok := wsIndex[wsid]; ok {
					if published {
						details[idx].WebsiteStatus = "active"
					} else {
						details[idx].WebsiteStatus = "draft"
					}
				}
			}
		}
		siteRows.Close()
	}

	// Instagram status per workspace (Instagram pillar is live): a connection row
	// with a bound account id in active state → "active", otherwise "not_connected".
	if igRows, err := q.Query(ctx, `select workspace_id::text, ig_account_id, status from instagram_connections`); err == nil {
		for igRows.Next() {
			var wsid, igAccountID, status string
			if igRows.Scan(&wsid, &igAccountID, &status) == nil {
				if idx, ok := wsIndex[wsid]; ok && igAccountID != "" && status == "active" {
					details[idx].InstagramStatus = "active"
				}
			}
		}
		igRows.Close()
	}

	// 2. All bots (workspace_id included via scanBot).
	botRows, err := q.Query(ctx,
		`select `+botColumns+`
		 from bots order by id`)
	if err != nil {
		return nil, fmt.Errorf("list bots for workspaces: %w", err)
	}
	defer botRows.Close()

	for botRows.Next() {
		b, err := scanBot(botRows)
		if err != nil {
			return nil, err
		}
		idx, ok := wsIndex[b.WorkspaceID]
		if !ok {
			continue // bot not yet assigned to a workspace (pre-migration)
		}
		details[idx].Bots = append(details[idx].Bots, b)
	}
	if err := botRows.Err(); err != nil {
		return nil, err
	}

	// 3. Compute per-workspace counters + channel statuses.
	for i := range details {
		bots := details[i].Bots
		details[i].BotCount = len(bots)
		if details[i].Bots == nil {
			details[i].Bots = []BotConfig{}
		}

		hasActiveWA := false    // phone set AND bot not silenced
		hasConnectedWA := false // phone set (any state)
		activeCount := 0
		for _, b := range bots {
			if !b.Silenced() {
				activeCount++
			}
			if b.PhoneNumberID != "" {
				hasConnectedWA = true
				if !b.Silenced() {
					hasActiveWA = true
				}
			}
		}
		details[i].ActiveBotCount = activeCount

		switch {
		case hasActiveWA:
			details[i].WhatsAppStatus = "active"
		case hasConnectedWA:
			details[i].WhatsAppStatus = "inactive"
		default:
			details[i].WhatsAppStatus = "not_connected"
		}
	}

	if err := addAdminAccess(ctx, q, details, wsIndex, now); err != nil {
		return nil, err
	}
	return details, nil
}

// ── Workspace-scoped dashboard stats ─────────────────────────────────────────

// AggregateStatsByWorkspace returns totals + recent activity scoped to one mode of
// a workspace: its bots (and through them chats, leads, tokens), orders and products.
func (s *PostgresStore) AggregateStatsByWorkspace(wsID, vertical string) (DashboardStats, error) {
	ctx := context.Background()
	var st DashboardStats

	_ = s.pool.QueryRow(ctx,
		`select count(*), count(*) filter (where not disabled and not admin_paused) from bots where workspace_id=$1 and vertical=$2`, wsID, vertical).
		Scan(&st.Bots, &st.ActiveBots)

	_ = s.pool.QueryRow(ctx,
		`select count(distinct (m.bot_id, m.wa_id))
		 from messages m join bots b on b.id=m.bot_id
		 where b.workspace_id=$1 and b.vertical=$2`, wsID, vertical).Scan(&st.Conversations)

	_ = s.pool.QueryRow(ctx,
		`select
		   count(*) filter (where e.kind='order'),
		   count(*) filter (where e.kind='enquiry'),
		   count(*) filter (where `+hotLeadsFilter+`)
		 from events e join bots b on b.id=e.bot_id
		 where b.workspace_id=$1 and b.vertical=$2`, wsID, vertical).
		Scan(&st.Orders, &st.Enquiries, &st.HotLeads)
	// Needs reply = conversations waiting (metrics.go), not open events.
	_ = s.pool.QueryRow(ctx, needsReplySQL+` and b.workspace_id=$1 and b.vertical=$2`, wsID, vertical).Scan(&st.NeedsReply)
	// Open WhatsApp order/booking events (bot-flagged, not yet handled) — shown next
	// to storefront orders so the Orders card never says "all confirmed" while a
	// WhatsApp booking is waiting.
	_ = s.pool.QueryRow(ctx,
		`select count(*) from events e join bots b on b.id=e.bot_id
		 where b.workspace_id=$1 and b.vertical=$2 and e.kind='order' and e.status='new'`, wsID, vertical).Scan(&st.OpenWhatsAppOrders)

	// Commerce orders (storefront checkout — web + WhatsApp) for this workspace.
	// Counts ALL orders so the dashboard matches the /orders page exactly.
	_ = s.pool.QueryRow(ctx,
		`select count(*) from orders where workspace_id=$1 and vertical=$2`, wsID, vertical).Scan(&st.CommerceOrders)

	_ = s.pool.QueryRow(ctx,
		`select coalesce(sum(bu.tokens),0)
		 from bot_usage bu join bots b on b.id=bu.bot_id
		 where b.workspace_id=$1 and b.vertical=$2`, wsID, vertical).Scan(&st.Tokens)

	// Products are workspace-owned (re-parented off bots). Count by workspace_id;
	// the old join on the now-dead products.bot_id returned 0 (dashboard bug).
	_ = s.pool.QueryRow(ctx,
		`select count(*) from products where workspace_id=$1 and vertical=$2 and active`, wsID, vertical).Scan(&st.Products)

	st.Cost = float64(st.Tokens) / 1_000_000 * CostPerMillionTokens

	// Recent activity carries the customer's name (the customer profile, which the
	// inbound path fills from the WhatsApp push name) so the dashboard never has
	// to show a bare phone number.
	rows, err := s.pool.Query(ctx, `
		select m.bot_id, m.wa_id, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=m.bot_id and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    exists(select 1 from events e where e.bot_id=m.bot_id and e.wa_id=m.wa_id and e.status='new') as needs_attention,
		    coalesce(cp.name, '') as customer_name
		 from messages m
		 join bots b on b.id=m.bot_id
		 left join customer_profiles cp on cp.workspace_id = b.workspace_id and cp.phone_normalized = m.wa_id
		 where b.workspace_id=$1 and b.vertical=$2 and m.channel <> 'instagram_comment'
		 group by m.bot_id, m.wa_id, cp.name
		 order by needs_attention desc, last_at desc
		 limit 10`, wsID, vertical)
	if err != nil {
		return st, nil
	}
	defer rows.Close()
	for rows.Next() {
		var rc RecentConversation
		var at time.Time
		if err := rows.Scan(&rc.BotID, &rc.WaID, &at, &rc.LastMessage, &rc.NeedsAttention, &rc.Name); err != nil {
			continue
		}
		rc.LastAt = at.Format(time.RFC3339)
		st.Recent = append(st.Recent, rc)
	}
	return st, nil
}

// scanBot reads a row (from Query or QueryRow) into a BotConfig.
// The SELECT must produce columns in this exact order:
//
//	id, name, phone_number_id, model, disabled, system_prompt, templates,
//	whatsapp_connected (bool expr), public_enabled, whatsapp_number, workspace_id,
//	self_serve, vertical, admin_paused
//
// botColumns is that list; every bot SELECT uses it.
const botColumns = `id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,(access_token is not null or phone_number_id is not null),public_enabled,coalesce(whatsapp_number,''),coalesce(workspace_id::text,''),self_serve,vertical,admin_paused`

func scanBot(row pgx.Row) (BotConfig, error) {
	var cfg BotConfig
	var tpl []byte
	if err := row.Scan(&cfg.ID, &cfg.Name, &cfg.PhoneNumberID, &cfg.Model, &cfg.Disabled,
		&cfg.SystemPrompt, &tpl, &cfg.WhatsAppConnected, &cfg.PublicEnabled, &cfg.WhatsAppNumber, &cfg.WorkspaceID, &cfg.SelfServe, &cfg.Vertical, &cfg.AdminPaused); err != nil {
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
// already recorded (a Meta retry), so the caller skips re-processing. The
// campaign stamp rides the same INSERT (one round trip); on-conflict dedup means
// a retry can never double-stamp.
func (s *PostgresStore) RecordInbound(botID, waID, body, waMessageID, channel, campaignID string) bool {
	ctx := context.Background()
	if waMessageID != "" {
		tag, err := s.pool.Exec(ctx,
			`insert into messages (bot_id,wa_id,direction,body,wa_message_id,channel,campaign_id)
			 values ($1,$2,'in',$3,$4,$5,nullif($6,'')::uuid) on conflict do nothing`,
			botID, waID, body, waMessageID, channel, campaignID)
		if err != nil {
			return true // on error, don't drop the message
		}
		return tag.RowsAffected() == 1 // 0 => duplicate (conflict)
	}
	_, _ = s.pool.Exec(ctx,
		`insert into messages (bot_id,wa_id,direction,body,channel,campaign_id)
		 values ($1,$2,'in',$3,$4,nullif($5,'')::uuid)`,
		botID, waID, body, channel, campaignID)
	return true
}

// LinkConversationProfile stamps every not-yet-linked message in a bot's
// conversation with the customer's profile (same statement as the backfill).
// Uses messages_bot_wa_time; after first contact it normally touches 0 rows
// because outbound rows stamp themselves (profileForMessage).
func (s *PostgresStore) LinkConversationProfile(botID, waID, profileID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update messages set customer_profile_id=$1
		 where bot_id=$2 and wa_id=$3 and customer_profile_id is null`,
		profileID, botID, waID)
	return err
}

// profileForMessage is the SQL expression that resolves a message's customer
// profile at insert time: the profile in the bot's workspace whose normalized
// phone matches. Parameters: $1 = bot id, and the placeholder passed in = the
// normalized phone ("" for web/Instagram threads, which then stays NULL).
func profileForMessage(phoneParam string) string {
	return `(select cp.id from customer_profiles cp join bots b on b.workspace_id = cp.workspace_id
	          where b.id = $1 and cp.phone_normalized = nullif(` + phoneParam + `,'') limit 1)`
}

// RecordOutbound stores a message we sent, tagged with its wamid + initial
// status so delivery/read updates can be matched to it, and linked to the
// customer's profile when one exists.
func (s *PostgresStore) RecordOutbound(botID, waID, body, waMessageID, channel string) {
	if _, err := s.pool.Exec(context.Background(),
		`insert into messages (bot_id,wa_id,direction,body,wa_message_id,status,channel,customer_profile_id)
		 values ($1,$2,'out',$3,nullif($4,''),'sent',$5,`+profileForMessage("$6")+`)`,
		botID, waID, body, waMessageID, channel, normalizedPeer(waID, channel)); err != nil {
		slog.Error("record outbound message failed", "bot", botID, "error", err)
	}
}

// normalizedPeer is the spine phone key for a WhatsApp peer, "" otherwise (web
// widget sessions and Instagram IGSIDs are not phone numbers).
func normalizedPeer(waID, channel string) string {
	if channel != ChannelWhatsApp {
		return ""
	}
	return marketing.NormalizePhone(waID)
}

// RecordOutboundMedia stores an outbound media message (staff sent an image or
// PDF), persisting the media columns (0036) alongside the standard fields so the
// thread renders a real image/document bubble that survives a reload.
func (s *PostgresStore) RecordOutboundMedia(botID, waID, body, waMessageID, channel, mediaType, mediaURL, mediaName, mediaMime string, mediaSize int64) {
	if _, err := s.pool.Exec(context.Background(),
		`insert into messages (bot_id,wa_id,direction,body,wa_message_id,status,channel,
		   media_type,media_url,media_name,media_size,media_mime,customer_profile_id)
		 values ($1,$2,'out',$3,nullif($4,''),'sent',$5,$6,$7,$8,$9,$10,`+profileForMessage("$11")+`)`,
		botID, waID, body, waMessageID, channel, mediaType, mediaURL, mediaName, mediaSize, mediaMime,
		normalizedPeer(waID, channel)); err != nil {
		slog.Error("record outbound media message failed", "bot", botID, "error", err)
	}
}

// ReservePublicSlot atomically increments today's public message count and
// returns the new value (so an over-cap request is rejected before the LLM).
func (s *PostgresStore) ReservePublicSlot(botID string) (int, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`insert into public_usage (bot_id,day,msgs) values ($1,current_date,1)
		 on conflict (bot_id,day) do update set msgs=public_usage.msgs+1
		 returning msgs`, botID).Scan(&n)
	return n, err
}

// AddPublicTokens adds today's public token usage (after the reply).
func (s *PostgresStore) AddPublicTokens(botID string, tokens int) {
	if tokens <= 0 {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update public_usage set tokens=tokens+$2 where bot_id=$1 and day=current_date`,
		botID, tokens)
}

// statusRank orders statuses so we never downgrade (e.g. a late "delivered"
// after "read" is ignored).
var statusRank = map[string]int{"sent": 1, "delivered": 2, "read": 3, "failed": 3}

// UpdateStatus advances the status of a sent message (matched by wamid),
// never moving backwards.
func (s *PostgresStore) UpdateStatus(waMessageID, status, reason string) {
	if waMessageID == "" || status == "" {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update messages set status=$2,
		   error_reason = case when $2='failed' then nullif($4,'') else error_reason end
		 where wa_message_id=$1 and direction='out'
		   and coalesce($3,0) >= coalesce((select case status
		        when 'sent' then 1 when 'delivered' then 2 when 'read' then 3 when 'failed' then 3 else 0 end), 0)`,
		waMessageID, status, statusRank[status], reason)
}

// eventKind maps a notify kind to a stored events.kind: order, complaint, or
// enquiry for anything else (events.kind is free text with no CHECK constraint,
// so this is the write-boundary allow-list).
func eventKind(kind string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch kind {
	case "order", outbound.NotifyComplaint:
		return kind
	default:
		return "enquiry"
	}
}

// Flag records an order/enquiry/complaint event for staff attention. intent is persisted
// only when it is a canonical value (defence at the write boundary — the parser
// already normalises, but manual callers shouldn't be able to store junk).
//
// Enquiries (and, separately, complaints) are deduped one-open-per-contact: rather than insert a fresh row for
// every off-topic/unclear turn (three "who is founder?"-style messages produced
// three leads live), an existing OPEN (status='new') enquiry for (bot_id, wa_id)
// is UPDATED in place — the newest note wins, intent keeps the HIGHER of old/new,
// a campaign is adopted only if the row had none, and created_at is bumped so the
// merged lead resurfaces at the top of the inbox. Orders never dedupe (each is a
// distinct transaction). The UPDATE ... RETURNING keeps the merge a single
// round-trip and closes the check-then-act race on that path; a true miss falls
// through to the insert.
func (s *PostgresStore) Flag(botID, waID, kind, note, intent, campaignID string) {
	kind = eventKind(kind)
	intent = outbound.NormalizeIntent(intent)
	if kind == outbound.NotifyComplaint {
		intent = "none" // a complaint is never a hot lead
	}
	if kind != "order" {
		var id int64
		err := s.pool.QueryRow(context.Background(),
			`update events set
			     summary = $3,
			     intent = case
			         when (case intent when 'high' then 3 when 'medium' then 2 when 'low' then 1 else 0 end)
			              >= (case $4 when 'high' then 3 when 'medium' then 2 when 'low' then 1 else 0 end)
			         then intent else $4 end,
			     campaign_id = coalesce(campaign_id, nullif($5,'')::uuid),
			     created_at = now()
			 where id = (
			     select id from events
			     where bot_id=$1 and wa_id=$2 and kind=$6 and status='new'
			     order by created_at desc
			     limit 1
			 )
			 returning id`,
			botID, waID, note, intent, campaignID, kind).Scan(&id)
		if err == nil {
			return // merged into the existing open enquiry/complaint
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return // real error: don't double-write by falling through to insert
		}
		// None open of this kind for this contact — fall through and insert a fresh one.
	}
	_, _ = s.pool.Exec(context.Background(),
		`insert into events (bot_id,wa_id,kind,summary,intent,campaign_id)
		 values ($1,$2,$3,$4,$5,nullif($6,'')::uuid)`,
		botID, waID, kind, note, intent, campaignID)
}

// MarkConversationHandled marks all open events for a conversation as handled.
// Nothing open is not an error.
func (s *PostgresStore) MarkConversationHandled(botID, waID string) error {
	_, err := s.pool.Exec(context.Background(),
		`update events set status='handled' where bot_id=$1 and wa_id=$2 and status='new'`,
		botID, waID)
	return err
}

// SetHandled is the fire-and-forget form for the send path: a failure is logged,
// never surfaced, since the message already left.
func (s *PostgresStore) SetHandled(botID, waID string) {
	if err := s.MarkConversationHandled(botID, waID); err != nil {
		slog.Error("mark conversation handled failed", "bot", botID, "error", err)
	}
}

// IsPaused returns the staff-pause snapshot for this thread plus the workspace's
// auto-resume window, joined through the bot on primary keys so the reply path
// stays a single round trip. Both joins are LEFT joins because bots.workspace_id
// is NULLABLE (boot-seed creates workspace-less bots from the bots/ files): a
// pause must be honoured regardless of workspace — an inner join would drop the
// paused row and the AI would reply over a human takeover. With no workspace the
// window coalesces to the default. A missing conversation_state row means "never
// paused" (returned as not-paused, no error) so a fresh thread reads cleanly.
func (s *PostgresStore) IsPaused(botID, waID string) (PauseState, error) {
	var st PauseState
	var pausedAt *time.Time
	err := s.pool.QueryRow(context.Background(),
		`select cs.bot_paused, cs.paused_at, coalesce(w.pause_resume_minutes, $3)
		 from conversation_state cs
		 left join bots b on b.id = cs.bot_id
		 left join workspaces w on w.id = b.workspace_id
		 where cs.bot_id=$1 and cs.wa_id=$2`,
		botID, waID, DefaultPauseResumeMinutes).Scan(&st.Paused, &pausedAt, &st.ResumeMinutes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PauseState{ResumeMinutes: DefaultPauseResumeMinutes}, nil
		}
		return PauseState{}, err
	}
	if pausedAt != nil {
		st.Since = *pausedAt
	}
	return st, nil
}

// SetPaused pauses/resumes the bot for one thread, upserting on (bot_id, wa_id) so
// a thread with no prior conversation_state row can still be paused. paused_at is
// stamped now() on pause and cleared on resume.
func (s *PostgresStore) SetPaused(botID, waID string, paused bool) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into conversation_state (bot_id, wa_id, bot_paused, paused_at, updated_at)
		 values ($1, $2, $3, case when $3 then now() else null end, now())
		 on conflict (bot_id, wa_id) do update set
		     bot_paused = excluded.bot_paused,
		     paused_at  = case when excluded.bot_paused then now() else null end,
		     updated_at = now()`,
		botID, waID, paused)
	return err
}

// Events lists recent orders/enquiries for a bot. Open events rank first, and
// within them higher buying-intent first (hot leads at the top), then newest.
func (s *PostgresStore) Events(botID string) ([]Event, error) {
	// See Conversations for why this joins customer_profiles on the bot's own
	// workspace_id + the wa_id directly, never via messages.customer_profile_id.
	rows, err := s.pool.Query(context.Background(),
		`select e.id, e.wa_id, e.kind, e.summary, e.intent, e.status, e.order_id::text, e.created_at,
		    coalesce(cp.name, '') as customer_name
		 from events e
		 left join bots b on b.id = e.bot_id
		 left join customer_profiles cp on cp.workspace_id = b.workspace_id and cp.phone_normalized = e.wa_id
		 where e.bot_id=$1
		 order by (e.status='new') desc,
		          case e.intent when 'high' then 3 when 'medium' then 2 when 'low' then 1 else 0 end desc,
		          e.created_at desc
		 limit 200`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var at time.Time
		if err := rows.Scan(&e.ID, &e.WaID, &e.Kind, &e.Summary, &e.Intent, &e.Status, &e.OrderID, &at, &e.Name); err != nil {
			return nil, err
		}
		e.CreatedAt = at.Format(time.RFC3339)
		out = append(out, e)
	}
	return out, rows.Err()
}

// HandleEvent marks one event handled.
func (s *PostgresStore) HandleEvent(botID string, eventID int64) error {
	_, err := s.pool.Exec(context.Background(),
		`update events set status='handled' where bot_id=$1 and id=$2`, botID, eventID)
	return err
}

// Stats returns the dashboard overview counters (tokens added in a later phase).
func (s *PostgresStore) Stats(botID string) (BotStats, error) {
	var st BotStats
	ctx := context.Background()
	_ = s.pool.QueryRow(ctx,
		`select count(distinct wa_id) from messages where bot_id=$1`, botID).Scan(&st.Conversations)
	_ = s.pool.QueryRow(ctx,
		`select
		   count(*) filter (where e.kind='order'),
		   count(*) filter (where e.kind='enquiry'),
		   count(*) filter (where `+hotLeadsFilter+`)
		 from events e where e.bot_id=$1`, botID).Scan(&st.Orders, &st.Enquiries, &st.HotLeads)
	_ = s.pool.QueryRow(ctx, needsReplySQL+` and e.bot_id=$1`, botID).Scan(&st.NeedsReply)
	_ = s.pool.QueryRow(ctx,
		`select coalesce(tokens,0), coalesce(calls,0) from bot_usage where bot_id=$1`, botID).Scan(&st.Tokens, &st.Calls)
	st.Cost = float64(st.Tokens) / 1_000_000 * CostPerMillionTokens
	return st, nil
}

// AggregateStats returns platform-wide totals + recent activity for the main
// dashboard, in a handful of cheap queries.
func (s *PostgresStore) AggregateStats() (DashboardStats, error) {
	ctx := context.Background()
	var st DashboardStats
	_ = s.pool.QueryRow(ctx,
		`select count(*), count(*) filter (where not disabled and not admin_paused) from bots`).Scan(&st.Bots, &st.ActiveBots)
	_ = s.pool.QueryRow(ctx,
		`select count(distinct (bot_id, wa_id)) from messages`).Scan(&st.Conversations)
	_ = s.pool.QueryRow(ctx,
		`select
		   count(*) filter (where kind='order'),
		   count(*) filter (where kind='enquiry')
		 from events`).Scan(&st.Orders, &st.Enquiries)
	_ = s.pool.QueryRow(ctx, needsReplySQL).Scan(&st.NeedsReply)
	_ = s.pool.QueryRow(ctx, `select count(*) from orders`).Scan(&st.CommerceOrders)
	_ = s.pool.QueryRow(ctx, `select coalesce(sum(tokens),0) from bot_usage`).Scan(&st.Tokens)
	_ = s.pool.QueryRow(ctx, `select count(*) from products where active`).Scan(&st.Products)
	st.Cost = float64(st.Tokens) / 1_000_000 * CostPerMillionTokens

	rows, err := s.pool.Query(ctx,
		`select m.bot_id, m.wa_id, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=m.bot_id and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    exists(select 1 from events e where e.bot_id=m.bot_id and e.wa_id=m.wa_id and e.status='new') as needs_attention
		 from messages m
		 group by m.bot_id, m.wa_id
		 order by needs_attention desc, last_at desc
		 limit 10`)
	if err != nil {
		return st, nil // totals are still useful even if recent fails
	}
	defer rows.Close()
	for rows.Next() {
		var r RecentConversation
		var at time.Time
		if err := rows.Scan(&r.BotID, &r.WaID, &at, &r.LastMessage, &r.NeedsAttention); err != nil {
			continue
		}
		r.LastAt = at.Format(time.RFC3339)
		st.Recent = append(st.Recent, r)
	}
	return st, nil
}

// AddUsage increments the bot's token + call counters.
func (s *PostgresStore) AddUsage(botID string, tokens int) {
	_, _ = s.pool.Exec(context.Background(),
		`insert into bot_usage (bot_id,tokens,calls,updated_at) values ($1,$2,1,now())
		 on conflict (bot_id) do update set tokens=bot_usage.tokens+$2, calls=bot_usage.calls+1, updated_at=now()`,
		botID, tokens)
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
	// The customer_profiles join is scoped to the bot's own workspace (never via
	// messages.customer_profile_id, which is only ever stamped by the one-time
	// backfill and goes stale for anything inserted since) and matched on the
	// normalized phone directly — a WhatsApp wa_id is already in the same digits
	// form ResolveProfile stores, so no re-normalization is needed here. A
	// web/instagram wa_id simply matches no row (LEFT JOIN), same as today.
	rows, err := s.pool.Query(context.Background(),
		`select m.wa_id, count(*) as cnt, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=$1 and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    coalesce((select media_type from messages m2 where m2.bot_id=$1 and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1),'') as last_media_type,
		    coalesce((select media_name from messages m2 where m2.bot_id=$1 and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1),'') as last_media_name,
		    exists(select 1 from events e where e.bot_id=$1 and e.wa_id=m.wa_id and e.status='new') as needs_attention,
		    coalesce((select summary from events e where e.bot_id=$1 and e.wa_id=m.wa_id and e.status='new'
		              order by created_at desc limit 1),'') as note,
		    coalesce(cs.bot_paused, false) as bot_paused, cs.paused_at,
		    coalesce(cp.name, '') as customer_name
		 from messages m
		 left join conversation_state cs on cs.bot_id=$1 and cs.wa_id=m.wa_id
		 left join bots b on b.id = m.bot_id
		 left join customer_profiles cp on cp.workspace_id = b.workspace_id and cp.phone_normalized = m.wa_id
		 where m.bot_id=$1 and m.channel <> 'instagram_comment'
		 group by m.wa_id, cs.bot_paused, cs.paused_at, cp.name
		 order by needs_attention desc, last_at desc`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConversationSummary
	for rows.Next() {
		var c ConversationSummary
		var lastAt time.Time
		var pausedAt *time.Time
		if err := rows.Scan(&c.WaID, &c.Count, &lastAt, &c.LastMessage, &c.MediaType, &c.MediaName, &c.NeedsAttention, &c.Note, &c.BotPaused, &pausedAt, &c.Name); err != nil {
			return nil, err
		}
		c.LastAt = lastAt.Format(time.RFC3339)
		if pausedAt != nil {
			c.PausedAt = pausedAt.Format(time.RFC3339)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ConversationMessages returns the full thread for one contact (oldest first).
func (s *PostgresStore) ConversationMessages(botID, waID string) ([]StoredMessage, error) {
	rows, err := s.pool.Query(context.Background(),
		`select direction, body, coalesce(status,''), coalesce(error_reason,''), created_at,
		   coalesce(media_type,''), coalesce(media_url,''), coalesce(media_name,''),
		   coalesce(media_size,0), coalesce(media_mime,'')
		 from messages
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
		if err := rows.Scan(&m.Direction, &m.Body, &m.Status, &m.ErrorReason, &at,
			&m.MediaType, &m.MediaURL, &m.MediaName, &m.MediaSize, &m.MediaMime); err != nil {
			return nil, err
		}
		m.CreatedAt = at.Format(time.RFC3339)
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- products ---

func (s *PostgresStore) ListProducts(botID string) ([]Product, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants,ai_notes,unit
		 from products where bot_id=$1 order by position, id`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProducts(rows)
}

// scanProducts reads product rows in the column order:
// id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants,ai_notes,unit
func scanProducts(rows pgx.Rows) ([]Product, error) {
	var out []Product
	for rows.Next() {
		var p Product
		var imgs, variants []byte
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.ImageURL, &p.BuyURL, &p.Category, &p.Position, &p.Active, &p.Kind, &imgs, &p.Details, &p.MRP, &p.Stock, &variants, &p.AINotes, &p.Unit); err != nil {
			return nil, err
		}
		if len(imgs) > 0 {
			_ = json.Unmarshal(imgs, &p.Images)
		}
		if len(variants) > 0 {
			_ = json.Unmarshal(variants, &p.Variants)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// marshalImages serialises a product's gallery to JSONB ("[]" when empty).
func marshalImages(imgs []string) []byte {
	if len(imgs) == 0 {
		return []byte("[]")
	}
	b, err := json.Marshal(imgs)
	if err != nil {
		return []byte("[]")
	}
	return b
}

// marshalVariants serialises a product's option group to JSONB ("{}" when empty).
func marshalVariants(v VariantGroup) []byte {
	if len(v.Options) == 0 {
		return []byte("{}")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// ── Workspace-scoped products (the shared catalogue, Phase F.5) ──────────────

// ListProductsByWorkspace returns one mode's catalogue in the workspace. This is
// the source every channel (WhatsApp, Website, …) reads from.
func (s *PostgresStore) ListProductsByWorkspace(wsID, vertical string) ([]Product, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants,ai_notes,unit
		 from products where workspace_id=$1 and vertical=$2 order by position, id`, wsID, vertical)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProducts(rows)
}

// SaveProductInWorkspace inserts/updates a product in one mode's catalogue.
// Workspace-owned rows carry no bot_id (it stays NULL). An insert is stamped with
// vertical; an update only matches a product already in that mode (else
// ErrNotFound), so a product never moves between modes.
func (s *PostgresStore) SaveProductInWorkspace(wsID, vertical string, p Product) (Product, error) {
	ctx := context.Background()
	if p.ID == 0 && strings.TrimSpace(p.ExternalSource) != "" {
		// Idempotent re-import: upsert on the external identity so a second import
		// of the same source product updates its row instead of duplicating it. On
		// conflict we refresh only the source-derived fields and leave owner-set
		// state (active, position, ai_notes, buy_url) untouched.
		err := s.pool.QueryRow(ctx,
			`insert into products (workspace_id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants,ai_notes,external_source,external_id,unit,vertical)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
			 on conflict (workspace_id, external_source, external_id) where external_source <> ''
			 do update set name=excluded.name, description=excluded.description, price=excluded.price,
			   image_url=excluded.image_url, category=excluded.category, kind=excluded.kind,
			   images=excluded.images, mrp=excluded.mrp, stock=excluded.stock
			 where products.vertical = excluded.vertical
			 returning id`,
			wsID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants), p.AINotes, p.ExternalSource, p.ExternalID, p.Unit, vertical).Scan(&p.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			// The external key is unique per workspace: the row lives in the other mode.
			return Product{}, ErrProductInOtherMode
		}
		return p, err
	}
	if p.ID == 0 {
		var err error
		p.ID, err = insertProduct(ctx, s.pool, wsID, vertical, p)
		return p, err
	}
	// Scope the update to the workspace so user B can never edit user A's product.
	tag, err := s.pool.Exec(ctx,
		`update products set name=$3,description=$4,price=$5,image_url=$6,buy_url=$7,category=$8,position=$9,active=$10,kind=$11,images=$12,details=$13,mrp=$14,stock=$15,variants=$16,ai_notes=$17,unit=$18
		 where workspace_id=$1 and id=$2 and vertical=$19`,
		wsID, p.ID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants), p.AINotes, p.Unit, vertical)
	if err != nil {
		return Product{}, err
	}
	if tag.RowsAffected() == 0 {
		return Product{}, ErrNotFound // not in this workspace's mode → fail closed
	}
	return p, nil
}

// insertProduct adds a new product to one mode's catalogue; db is the pool or the
// caller's transaction (a counter bill adds its quick items atomically with the bill).
func insertProduct(ctx context.Context, db queryRower, wsID, vertical string, p Product) (int64, error) {
	var id int64
	err := db.QueryRow(ctx,
		`insert into products (workspace_id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants,ai_notes,unit,vertical)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18) returning id`,
		wsID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants), p.AINotes, p.Unit, vertical).Scan(&id)
	return id, err
}

// DeleteProductInWorkspace removes a product only when it belongs to the
// workspace and the given mode.
func (s *PostgresStore) DeleteProductInWorkspace(wsID, vertical string, id int64) error {
	tag, err := s.pool.Exec(context.Background(),
		`delete from products where workspace_id=$1 and id=$2 and vertical=$3`, wsID, id, vertical)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound // not in this workspace → fail closed
	}
	return nil
}

// ── Platform admin — read from auth.users directly (same Supabase project) ──

// AuthUser is a view of a Supabase auth.users row for the admin panel.
type AuthUser struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	CreatedAt    time.Time  `json:"created_at"`
	LastSignInAt *time.Time `json:"last_sign_in_at,omitempty"`
	Plan         string     `json:"plan"`
	Notes        string     `json:"notes"`
	WorkspaceID  string     `json:"workspace_id,omitempty"` // set once 0006 migration has run
	// Vertical is the workspace's business system ("" = generic, or no workspace yet).
	Vertical string `json:"vertical"`
	// PetTools is the workspace's pet_shop entitlement state ("" = none).
	PetTools string `json:"pet_tools"`
	// SignupVertical is the vertical the user signed up for (the signup site's
	// user metadata), "" unless it is a known vertical. It shows a pets-site
	// signup before their first login creates the workspace.
	SignupVertical string `json:"signup_vertical"`
	// PetTrialEndsAt is the end (RFC3339) of the workspace's pet_shop free
	// trial, running or ended; "" when its pet tools are not a trial.
	PetTrialEndsAt string `json:"pet_trial_ends_at"`
	// PetRequestAt is when the workspace's open pet_shop trial request was
	// filed (RFC3339); "" when none is open.
	PetRequestAt string `json:"pet_request_at"`
}

// ListAuthUsers returns all rows from auth.users joined with workspaces, the
// workspace's pet_shop entitlement and its open pet_shop trial request (one
// query, no per-row lookups; each join matches at most one row).
// Plan is read from workspaces.plan when available (source of truth after 0006),
// falling back to raw_user_meta_data for users without a workspace yet.
func (s *PostgresStore) ListAuthUsers(ctx context.Context) ([]AuthUser, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id::text, u.email,
		       u.created_at, u.last_sign_in_at,
		       coalesce(w.plan, u.raw_user_meta_data->>'plan', '')  AS plan,
		       coalesce(u.raw_user_meta_data->>'notes', '')          AS notes,
		       coalesce(w.id::text, '')                              AS workspace_id,
		       coalesce(w.vertical, '')                              AS vertical,
		       coalesce(pt.state, '')                                AS pet_tools,
		       coalesce(u.raw_user_meta_data->>'vertical', '')       AS signup_vertical,
		       CASE WHEN pt.period = $2 THEN pt.current_period_end END AS pet_trial_ends_at,
		       tr.created_at                                         AS pet_request_at
		FROM auth.users u
		LEFT JOIN public.workspaces w ON w.owner_id = u.id::uuid
		LEFT JOIN public.workspace_products pt ON pt.workspace_id = w.id AND pt.sku = $1
		LEFT JOIN public.trial_requests tr ON tr.workspace_id = w.id AND tr.sku = $1 AND tr.status = $3
		ORDER BY u.created_at DESC
	`, string(products.PetShop), products.PeriodTrial, trial.StatusOpen)
	if err != nil {
		return nil, fmt.Errorf("list auth users: %w", err)
	}
	defer rows.Close()

	var users []AuthUser
	for rows.Next() {
		var u AuthUser
		var trialEnds, requestAt *time.Time
		if err := rows.Scan(&u.ID, &u.Email, &u.CreatedAt, &u.LastSignInAt, &u.Plan, &u.Notes, &u.WorkspaceID,
			&u.Vertical, &u.PetTools, &u.SignupVertical, &trialEnds, &requestAt); err != nil {
			return nil, err
		}
		u.PetTrialEndsAt, u.PetRequestAt = rfc3339OrEmpty(trialEnds), rfc3339OrEmpty(requestAt)
		if u.Plan == "" {
			u.Plan = "Free Trial"
		}
		u.SignupVertical = signupVertical(u.SignupVertical)
		users = append(users, u)
	}
	return users, rows.Err()
}

func rfc3339OrEmpty(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// signupVertical allow-lists the user-written signup metadata value: only a
// known, non-empty vertical is passed on.
func signupVertical(raw string) string {
	if raw != VerticalNone && IsKnownVertical(raw) {
		return raw
	}
	return VerticalNone
}

// UpdateAuthUserPlan writes plan to workspaces.plan (source of truth after
// migration 0006) and keeps raw_user_meta_data in sync as a fallback for the
// 2-week transition period (per open question 3 in WORKSPACE_PLAN.md).
func (s *PostgresStore) UpdateAuthUserPlan(ctx context.Context, uid, plan, notes string) error {
	// Keep raw_user_meta_data in sync (fallback during transition).
	meta, _ := json.Marshal(map[string]string{"plan": plan, "notes": notes})
	if _, err := s.pool.Exec(ctx, `
		UPDATE auth.users
		SET raw_user_meta_data = raw_user_meta_data || $1::jsonb
		WHERE id = $2::uuid
	`, string(meta), uid); err != nil {
		return err
	}
	// Update workspaces.plan (primary source of truth).
	_, err := s.pool.Exec(ctx,
		`UPDATE workspaces SET plan=$2 WHERE owner_id=$1::uuid`, uid, plan)
	return err
}
