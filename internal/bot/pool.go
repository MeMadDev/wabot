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

// applyPoolDefaults sets production pool defaults unless the URL overrides them.
func applyPoolDefaults(cfg *pgxpool.Config, url string) {
	if !strings.Contains(url, "pool_max_conns") {
		cfg.MaxConns = defaultPoolMaxConns
	}
	if !strings.Contains(url, "pool_max_conn_idle_time") {
		// Release idle connections so a quiet night doesn't pin pooler slots.
		cfg.MaxConnIdleTime = 5 * time.Minute
	}
}
