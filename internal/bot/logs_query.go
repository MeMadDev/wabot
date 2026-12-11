package bot

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The admin Ask-AI read-only runner: a validated, generated SELECT over the log
// tables, run as a role that can read only those tables.

// QueryResult is the generic shape returned by the Ask-AI read-only runner.
type QueryResult struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

// LogsReaderRole is the database role (migration 0066) a generated log query
// runs as: SELECT on the three log tables and nothing else.
const LogsReaderRole = "logs_reader"

// ErrLogsReaderUnavailable means the query could not switch to LogsReaderRole
// (role missing or not granted). Callers refuse the query: running it as the
// app user would read every table.
var ErrLogsReaderUnavailable = errors.New("logs_reader role unavailable")

// ErrLogsLoginTooBroad means the LOGS_DATABASE_URL login can read a table
// outside the logs (it was checked on bots), so the pool is not used.
var ErrLogsLoginTooBroad = errors.New("logs login can read the bots table: refused")

// logsPoolMaxConns caps the dedicated Ask-AI pool: one admin asks at a time.
const logsPoolMaxConns = 2

// logsQueryTimeout is the statement timeout of every generated log query.
const logsQueryTimeout = "SET LOCAL statement_timeout = 5000"

// OpenLogsPool opens the small pool that logs in as the dedicated Ask-AI role
// (LOGS_DATABASE_URL, RUNBOOK "Ask-AI logs login"). Errors never carry the URL.
func OpenLogsPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("parse logs database url: invalid connection string")
	}
	applyPoolDefaults(cfg, url)
	cfg.MaxConns = logsPoolMaxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open logs pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping logs pool: %w", err)
	}
	if err := checkLogsLogin(pingCtx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// checkLogsLogin refuses a login that can read bots: through it a generated
// query could read every table the login can.
func checkLogsLogin(ctx context.Context, pool *pgxpool.Pool) error {
	var broad bool
	if err := pool.QueryRow(ctx, `select has_table_privilege(current_user, 'public.bots', 'select')`).Scan(&broad); err != nil {
		return fmt.Errorf("check logs login privileges: %w", err)
	}
	if broad {
		return ErrLogsLoginTooBroad
	}
	return nil
}

// UseLogsPool routes RunReadOnlyLogQuery through p, a pool that logs in as a
// role which can read only the log tables. The caller owns p and closes it.
// A nil p goes back to the main pool.
func (s *PostgresStore) UseLogsPool(p *pgxpool.Pool) { s.logsPool.Store(p) }

// AllowLogsRoleFallback lets RunReadOnlyLogQuery run without the dedicated
// pool, as SET LOCAL ROLE LogsReaderRole on the main pool. Off by default: a
// query can undo that role with set_config('role', ...), so only local
// development turns it on (the server passes config.LogsRoleFallback,
// LOGS_ROLE_FALLBACK=dev, which is refused on Render).
func (s *PostgresStore) AllowLogsRoleFallback(on bool) { s.logsRoleFallback.Store(on) }

// RunReadOnlyLogQuery executes a single validated SELECT in a READ ONLY
// transaction with a short statement timeout, and returns the rows generically.
// The caller (httpapi) validates the SQL. With a dedicated logs pool the
// session itself is the restricted role, so nothing inside the query can regain
// more rights. Without one the query is refused (ErrLogsReaderUnavailable)
// unless AllowLogsRoleFallback is on (local development): then it runs as SET
// LOCAL ROLE LogsReaderRole, which a query can undo with set_config('role',
// ...), so there only the validator guards it.
func (s *PostgresStore) RunReadOnlyLogQuery(ctx context.Context, sql string) (QueryResult, error) {
	if lp := s.logsPool.Load(); lp != nil {
		return runLogQuery(ctx, lp, sql, false)
	}
	if !s.logsRoleFallback.Load() {
		return QueryResult{}, fmt.Errorf("%w: no dedicated logs pool (LOGS_DATABASE_URL)", ErrLogsReaderUnavailable)
	}
	return runLogQuery(ctx, s.pool, sql, true)
}

func runLogQuery(ctx context.Context, pool *pgxpool.Pool, sql string, setRole bool) (QueryResult, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return QueryResult{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, logsQueryTimeout); err != nil {
		return QueryResult{}, err
	}
	if setRole {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+LogsReaderRole); err != nil {
			return QueryResult{}, fmt.Errorf("%w: %v", ErrLogsReaderUnavailable, err)
		}
	}
	rows, err := tx.Query(ctx, sql)
	if err != nil {
		return QueryResult{}, fmt.Errorf("run query: %w", err)
	}
	defer rows.Close()

	var res QueryResult
	for _, fd := range rows.FieldDescriptions() {
		res.Columns = append(res.Columns, string(fd.Name))
	}
	const maxRows = 1000
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return QueryResult{}, err
		}
		res.Rows = append(res.Rows, vals)
		if len(res.Rows) >= maxRows {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, err
	}
	if res.Columns == nil {
		res.Columns = []string{}
	}
	if res.Rows == nil {
		res.Rows = [][]any{}
	}
	return res, nil
}
