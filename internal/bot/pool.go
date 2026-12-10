package bot

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultPoolMaxConns is the main store's connection cap when DATABASE_URL does
// not set pool_max_conns. pgx's own default is max(4, NumCPU), which on a small
// Render instance is 4 — too few for 16 concurrent inbound messages plus the
// CRM. 10 stays inside Supabase's session-pooler limit (default 15 per user)
// alongside the dev-flow store's small pool. Tune per environment with
// ?pool_max_conns=N on the URL (e.g. higher on RDS).
const defaultPoolMaxConns = 10

const (
	// defaultPoolIdleTime releases idle connections so a quiet night doesn't pin
	// pooler slots.
	defaultPoolIdleTime = 5 * time.Minute
	// defaultConnectTimeout bounds each dial + TLS + auth attempt per pooler
	// address. Store calls mostly run on context.Background(), so without it a
	// blackholed address would hang the request until the kernel gives up.
	defaultConnectTimeout = 10 * time.Second
	// defaultPingTimeout bounds the liveness ping pgx sends when it hands out a
	// connection idle for over a second. A half-open TCP connection then costs
	// this long before pgx drops it and tries another, instead of minutes.
	defaultPingTimeout = 5 * time.Second
)

// applyPoolDefaults sets production pool defaults unless the URL overrides them.
func applyPoolDefaults(cfg *pgxpool.Config, url string) {
	if !strings.Contains(url, "pool_max_conns") {
		cfg.MaxConns = defaultPoolMaxConns
	}
	if !strings.Contains(url, "pool_max_conn_idle_time") {
		cfg.MaxConnIdleTime = defaultPoolIdleTime
	}
	if !strings.Contains(url, "connect_timeout") {
		cfg.ConnConfig.ConnectTimeout = defaultConnectTimeout
	}
	cfg.PingTimeout = defaultPingTimeout
}
