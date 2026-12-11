package bot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/obs"
)

// This file implements obs.Store (batch inserts) plus the admin query/stats/prune
// methods for the Logs & Analytics section (ADMIN_TASKS_LOGGING_PLAN.md Part B).

var _ obs.Store = (*PostgresStore)(nil)

// nullIfEmpty stores NULL instead of ” so empty bodies don't waste a row's space.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ── Batch inserts (called by the async obs.Writer) ──────────────────────────────

func (s *PostgresStore) InsertRequestLogs(ctx context.Context, rows []obs.RequestLog) error {
	if len(rows) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, r := range rows {
		b.Queue(`INSERT INTO request_logs
			(ts, request_id, kind, method, path, status, latency_ms, bytes_out, ip, user_agent, email, owner_id, workspace_id, source, error, body, response_body)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
			r.TS, r.RequestID, r.Kind, r.Method, r.Path, r.Status, r.LatencyMS, r.BytesOut,
			r.IP, r.UserAgent, r.Email, r.OwnerID, r.WorkspaceID, r.Source, r.Error,
			nullIfEmpty(r.Body), nullIfEmpty(r.RespBody))
	}
	return s.sendBatch(ctx, b, len(rows), "request logs")
}

func (s *PostgresStore) InsertOutboundLogs(ctx context.Context, rows []obs.OutboundLog) error {
	if len(rows) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, r := range rows {
		b.Queue(`INSERT INTO outbound_logs
			(ts, request_id, provider, host, method, path, status, latency_ms, error, request_body, response_body)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			r.TS, r.RequestID, r.Provider, r.Host, r.Method, r.Path, r.Status, r.LatencyMS, r.Error,
			nullIfEmpty(r.ReqBody), nullIfEmpty(r.RespBody))
	}
	return s.sendBatch(ctx, b, len(rows), "outbound logs")
}

func (s *PostgresStore) InsertAICallLogs(ctx context.Context, rows []obs.AICallLog) error {
	if len(rows) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, r := range rows {
		b.Queue(`INSERT INTO ai_call_logs
			(ts, request_id, provider, model, purpose, bot_id, workspace_id, prompt_tokens, output_tokens, total_tokens, cost_micros, latency_ms, success, error)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			r.TS, r.RequestID, r.Provider, r.Model, r.Purpose, r.BotID, r.WorkspaceID,
			r.PromptTokens, r.OutputTokens, r.TotalTokens, r.CostMicros, r.LatencyMS, r.Success, r.Error)
	}
	return s.sendBatch(ctx, b, len(rows), "ai logs")
}

func (s *PostgresStore) sendBatch(ctx context.Context, b *pgx.Batch, n int, label string) error {
	br := s.pool.SendBatch(ctx, b)
	defer br.Close()
	for i := 0; i < n; i++ {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("insert %s: %w", label, err)
		}
	}
	return nil
}

// ── Queries (admin tables) ──────────────────────────────────────────────────────

const maxLogRows = 500

func clampLimit(limit int) int {
	if limit <= 0 || limit > maxLogRows {
		return maxLogRows
	}
	return limit
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// statusClause returns a status WHERE fragment for a class: 2xx/3xx/4xx/5xx,
// "error" (>=400, plus status 0 for outbound), "success" (<400, status>0). "" = no filter.
func statusClause(class string, includeZeroErr bool) string {
	switch class {
	case "2xx":
		return " AND status BETWEEN 200 AND 299"
	case "3xx":
		return " AND status BETWEEN 300 AND 399"
	case "4xx":
		return " AND status BETWEEN 400 AND 499"
	case "5xx":
		return " AND status >= 500"
	case "error":
		if includeZeroErr {
			return " AND (status = 0 OR status >= 400)"
		}
		return " AND status >= 400"
	case "success":
		return " AND status >= 200 AND status < 400"
	default:
		return ""
	}
}

// QueryRequestLogs returns a page of inbound rows + the total matching count.
// kind filters api|webhook|public ("" = all); statusClass filters by status class;
// q is a path/email substring; limit/offset paginate.
func (s *PostgresStore) QueryRequestLogs(ctx context.Context, kind, statusClass, q string, limit, offset int) ([]obs.RequestLog, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	if kind != "" {
		args = append(args, kind)
		where += fmt.Sprintf(" AND kind=$%d", len(args))
	}
	where += statusClause(statusClass, false)
	if q != "" {
		args = append(args, "%"+q+"%")
		where += fmt.Sprintf(" AND (path ILIKE $%d OR email ILIKE $%d)", len(args), len(args))
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM request_logs "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count request logs: %w", err)
	}

	args = append(args, clampLimit(limit), maxInt(offset, 0))
	sql := `SELECT id, ts, request_id, kind, method, path, status, latency_ms, bytes_out, ip,
	               user_agent, email, owner_id, workspace_id, source, error,
	               coalesce(body,''), coalesce(response_body,'')
	        FROM request_logs ` + where +
		fmt.Sprintf(" ORDER BY ts DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query request logs: %w", err)
	}
	defer rows.Close()
	var out []obs.RequestLog
	for rows.Next() {
		var r obs.RequestLog
		if err := rows.Scan(&r.ID, &r.TS, &r.RequestID, &r.Kind, &r.Method, &r.Path, &r.Status,
			&r.LatencyMS, &r.BytesOut, &r.IP, &r.UserAgent, &r.Email, &r.OwnerID, &r.WorkspaceID,
			&r.Source, &r.Error, &r.Body, &r.RespBody); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// QueryOutboundLogs returns a page of outbound calls + the total. provider "" = all.
func (s *PostgresStore) QueryOutboundLogs(ctx context.Context, provider, statusClass string, limit, offset int) ([]obs.OutboundLog, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	if provider != "" {
		args = append(args, provider)
		where += fmt.Sprintf(" AND provider=$%d", len(args))
	}
	where += statusClause(statusClass, true)

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM outbound_logs "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count outbound logs: %w", err)
	}

	args = append(args, clampLimit(limit), maxInt(offset, 0))
	sql := `SELECT id, ts, request_id, provider, host, method, path, status, latency_ms, error,
	               coalesce(request_body,''), coalesce(response_body,'')
	        FROM outbound_logs ` + where +
		fmt.Sprintf(" ORDER BY ts DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query outbound logs: %w", err)
	}
	defer rows.Close()
	var out []obs.OutboundLog
	for rows.Next() {
		var r obs.OutboundLog
		if err := rows.Scan(&r.ID, &r.TS, &r.RequestID, &r.Provider, &r.Host, &r.Method,
			&r.Path, &r.Status, &r.LatencyMS, &r.Error, &r.ReqBody, &r.RespBody); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// QueryAICalls returns a page of AI/LLM calls + the total. success: ""=all|"ok"|"fail".
func (s *PostgresStore) QueryAICalls(ctx context.Context, success string, limit, offset int) ([]obs.AICallLog, int, error) {
	where := "WHERE 1=1"
	switch success {
	case "ok":
		where += " AND success = true"
	case "fail":
		where += " AND success = false"
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM ai_call_logs "+where).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count ai logs: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, ts, request_id, provider, model, purpose, bot_id, workspace_id,
		       prompt_tokens, output_tokens, total_tokens, cost_micros, latency_ms, success, error
		FROM ai_call_logs `+where+` ORDER BY ts DESC LIMIT $1 OFFSET $2`, clampLimit(limit), maxInt(offset, 0))
	if err != nil {
		return nil, 0, fmt.Errorf("query ai logs: %w", err)
	}
	defer rows.Close()
	var out []obs.AICallLog
	for rows.Next() {
		var r obs.AICallLog
		if err := rows.Scan(&r.ID, &r.TS, &r.RequestID, &r.Provider, &r.Model, &r.Purpose,
			&r.BotID, &r.WorkspaceID, &r.PromptTokens, &r.OutputTokens, &r.TotalTokens,
			&r.CostMicros, &r.LatencyMS, &r.Success, &r.Error); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// ── Stats (for the Overview charts) ─────────────────────────────────────────────

// LogStats aggregates the last `hours` window into headline numbers, hourly time
// series, and top breakdowns — everything the Overview tab charts.
type LogStats struct {
	WindowHours   int `json:"window_hours"`
	Requests      int `json:"requests"`
	RequestErrors int `json:"request_errors"`
	Webhooks      int `json:"webhooks"`
	Outbound      int `json:"outbound"`
	OutboundErr   int `json:"outbound_errors"`
	// WhatsAppErr counts failed calls to the WhatsApp provider in the last 24 h,
	// whatever the window (outbound_errors counts every provider).
	WhatsAppErr   int          `json:"whatsapp_errors"`
	AICalls       int          `json:"ai_calls"`
	AITokens      int64        `json:"ai_tokens"`
	AICostMicros  int64        `json:"ai_cost_micros"`
	RequestSeries []TimeBucket `json:"request_series"` // hourly: total + errors
	AISeries      []TimeBucket `json:"ai_series"`      // hourly: tokens
	TopPaths      []CountRow   `json:"top_paths"`
	ByProvider    []CountRow   `json:"by_provider"`
	BySource      []CountRow   `json:"by_source"`
	ByModel       []CountRow   `json:"by_model"`
}

// TimeBucket is one hourly point. Value2 is the secondary metric (errors/—).
type TimeBucket struct {
	Hour   string `json:"hour"`
	Value  int64  `json:"value"`
	Value2 int64  `json:"value2"`
}

// CountRow is one labelled count (top-N breakdown).
type CountRow struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// whatsAppProvider is the outbound_logs.provider of WhatsApp Cloud API calls
// (obs.providerForHost).
const whatsAppProvider = "whatsapp"

func (s *PostgresStore) LogStats(ctx context.Context, hours int) (LogStats, error) {
	if hours <= 0 {
		hours = 24
	}
	st := LogStats{WindowHours: hours}
	win := fmt.Sprintf("now() - interval '%d hours'", hours)

	// Headline request + webhook counts.
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE status >= 400),
		       count(*) FILTER (WHERE kind = 'webhook')
		FROM request_logs WHERE ts >= `+win).
		Scan(&st.Requests, &st.RequestErrors, &st.Webhooks); err != nil {
		return st, fmt.Errorf("request stats: %w", err)
	}
	// Outbound.
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE ts >= `+win+`),
		       count(*) FILTER (WHERE ts >= `+win+` AND (status = 0 OR status >= 400)),
		       count(*) FILTER (WHERE ts >= now() - interval '24 hours' AND provider = $1 AND (status = 0 OR status >= 400))
		FROM outbound_logs WHERE ts >= least(`+win+`, now() - interval '24 hours')`, whatsAppProvider).
		Scan(&st.Outbound, &st.OutboundErr, &st.WhatsAppErr); err != nil {
		return st, fmt.Errorf("outbound stats: %w", err)
	}
	// AI.
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*), coalesce(sum(total_tokens),0), coalesce(sum(cost_micros),0)
		FROM ai_call_logs WHERE ts >= `+win).
		Scan(&st.AICalls, &st.AITokens, &st.AICostMicros); err != nil {
		return st, fmt.Errorf("ai stats: %w", err)
	}

	var err error
	if st.RequestSeries, err = s.hourlySeries(ctx, `
		SELECT date_trunc('hour', ts) h, count(*), count(*) FILTER (WHERE status >= 400)
		FROM request_logs WHERE ts >= `+win+` GROUP BY h ORDER BY h`); err != nil {
		return st, err
	}
	if st.AISeries, err = s.hourlySeries(ctx, `
		SELECT date_trunc('hour', ts) h, coalesce(sum(total_tokens),0), 0
		FROM ai_call_logs WHERE ts >= `+win+` GROUP BY h ORDER BY h`); err != nil {
		return st, err
	}
	if st.TopPaths, err = s.topCounts(ctx, `
		SELECT path, count(*) c FROM request_logs WHERE ts >= `+win+`
		GROUP BY path ORDER BY c DESC LIMIT 10`); err != nil {
		return st, err
	}
	if st.ByProvider, err = s.topCounts(ctx, `
		SELECT provider, count(*) c FROM outbound_logs WHERE ts >= `+win+`
		GROUP BY provider ORDER BY c DESC LIMIT 10`); err != nil {
		return st, err
	}
	if st.BySource, err = s.topCounts(ctx, `
		SELECT source, count(*) c FROM request_logs WHERE ts >= `+win+` AND kind='webhook'
		GROUP BY source ORDER BY c DESC LIMIT 10`); err != nil {
		return st, err
	}
	if st.ByModel, err = s.topCounts(ctx, `
		SELECT model, count(*) c FROM ai_call_logs WHERE ts >= `+win+`
		GROUP BY model ORDER BY c DESC LIMIT 10`); err != nil {
		return st, err
	}
	// Never return JSON null for the arrays — the charts map over them.
	if st.RequestSeries == nil {
		st.RequestSeries = []TimeBucket{}
	}
	if st.AISeries == nil {
		st.AISeries = []TimeBucket{}
	}
	if st.TopPaths == nil {
		st.TopPaths = []CountRow{}
	}
	if st.ByProvider == nil {
		st.ByProvider = []CountRow{}
	}
	if st.BySource == nil {
		st.BySource = []CountRow{}
	}
	if st.ByModel == nil {
		st.ByModel = []CountRow{}
	}
	return st, nil
}

func (s *PostgresStore) hourlySeries(ctx context.Context, sql string) ([]TimeBucket, error) {
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("series: %w", err)
	}
	defer rows.Close()
	var out []TimeBucket
	for rows.Next() {
		var b TimeBucket
		var hour time.Time
		if err := rows.Scan(&hour, &b.Value, &b.Value2); err != nil {
			return nil, err
		}
		b.Hour = hour.UTC().Format(time.RFC3339)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *PostgresStore) topCounts(ctx context.Context, sql string) ([]CountRow, error) {
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("counts: %w", err)
	}
	defer rows.Close()
	var out []CountRow
	for rows.Next() {
		var c CountRow
		if err := rows.Scan(&c.Label, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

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

// logsNeedDedicatedPool reports that only the dedicated logs pool may run a
// generated query: on Render the SET ROLE fallback is refused, because a query
// can undo it with set_config('role', ...). Local and dev keep the fallback.
func logsNeedDedicatedPool() bool {
	return os.Getenv("RENDER") != ""
}

// logsPoolMaxConns caps the dedicated Ask-AI pool: one admin asks at a time.
const logsPoolMaxConns = 2

// logsQueryTimeout is the statement timeout of every generated log query.
const logsQueryTimeout = "SET LOCAL statement_timeout = 5000"

// logsPools holds the dedicated Ask-AI pool per store (UseLogsPool). It lives
// beside the store rather than in it because the query path is the only user.
var logsPools sync.Map // *PostgresStore -> *pgxpool.Pool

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
func (s *PostgresStore) UseLogsPool(p *pgxpool.Pool) {
	if p == nil {
		logsPools.Delete(s)
		return
	}
	logsPools.Store(s, p)
}

func (s *PostgresStore) logsPool() *pgxpool.Pool {
	if p, ok := logsPools.Load(s); ok {
		return p.(*pgxpool.Pool)
	}
	return nil
}

// RunReadOnlyLogQuery executes a single validated SELECT in a READ ONLY
// transaction with a short statement timeout, and returns the rows generically.
// The caller (httpapi) validates the SQL. With a dedicated logs pool the
// session itself is the restricted role, so nothing inside the query can regain
// more rights. Without one, on Render the query is refused
// (ErrLogsReaderUnavailable); locally it falls back to SET LOCAL ROLE
// LogsReaderRole, which a query can undo with set_config('role', ...), so there
// only the validator guards it.
func (s *PostgresStore) RunReadOnlyLogQuery(ctx context.Context, sql string) (QueryResult, error) {
	if lp := s.logsPool(); lp != nil {
		return runLogQuery(ctx, lp, sql, false)
	}
	if logsNeedDedicatedPool() {
		return QueryResult{}, fmt.Errorf("%w: no dedicated logs pool (LOGS_DATABASE_URL) on Render", ErrLogsReaderUnavailable)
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

// PruneLogs deletes rows older than keepDays from all three log tables. Run on a
// schedule (default 30 days). Always keeps error rows? No — uniform retention.
func (s *PostgresStore) PruneLogs(ctx context.Context, keepDays int) error {
	if keepDays <= 0 {
		keepDays = 30
	}
	cutoff := fmt.Sprintf("now() - interval '%d days'", keepDays)
	for _, tbl := range []string{"request_logs", "outbound_logs", "ai_call_logs"} {
		if _, err := s.pool.Exec(ctx, "DELETE FROM "+tbl+" WHERE ts < "+cutoff); err != nil {
			return fmt.Errorf("prune %s: %w", tbl, err)
		}
	}
	return nil
}
