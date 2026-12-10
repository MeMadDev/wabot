package bot

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyPoolDefaults(t *testing.T) {
	const base = "postgres://u:p@localhost:5432/db"
	cases := []struct {
		name        string
		url         string
		wantMax     int32
		wantIdle    time.Duration
		wantConnect time.Duration
	}{
		{"defaults applied", base, defaultPoolMaxConns, defaultPoolIdleTime, defaultConnectTimeout},
		{"url max wins", base + "?pool_max_conns=25", 25, defaultPoolIdleTime, defaultConnectTimeout},
		{"url idle wins", base + "?pool_max_conn_idle_time=1m", defaultPoolMaxConns, time.Minute, defaultConnectTimeout},
		{"url connect timeout wins", base + "?connect_timeout=3", defaultPoolMaxConns, defaultPoolIdleTime, 3 * time.Second},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := pgxpool.ParseConfig(c.url)
			if err != nil {
				t.Fatal(err)
			}
			applyPoolDefaults(cfg, c.url)
			if cfg.MaxConns != c.wantMax {
				t.Errorf("MaxConns = %d, want %d", cfg.MaxConns, c.wantMax)
			}
			if cfg.MaxConnIdleTime != c.wantIdle {
				t.Errorf("MaxConnIdleTime = %v, want %v", cfg.MaxConnIdleTime, c.wantIdle)
			}
			if cfg.ConnConfig.ConnectTimeout != c.wantConnect {
				t.Errorf("ConnectTimeout = %v, want %v", cfg.ConnConfig.ConnectTimeout, c.wantConnect)
			}
			if cfg.PingTimeout != defaultPingTimeout {
				t.Errorf("PingTimeout = %v, want %v", cfg.PingTimeout, defaultPingTimeout)
			}
		})
	}
}
