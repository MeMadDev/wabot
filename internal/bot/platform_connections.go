package bot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/memaddev/wabot/internal/connections"
)

// PostgresStore implements connections.Store — per-workspace external-platform
// store connections (WooCommerce now). The store owns the crypto: credentials are
// AES-256-GCM encrypted (encryptSecret) before hitting platform_connections and
// are only ever decrypted server-side for an import. The owner-facing view never
// carries them.
var _ connections.Store = (*PostgresStore)(nil)

// storedCreds is the JSON blob encrypted into credentials_enc.
type storedCreds struct {
	ConsumerKey    string `json:"consumer_key"`
	ConsumerSecret string `json:"consumer_secret"`
}

// GetConnection returns the owner-facing view (no secrets); a zero-value
// Connection (with Platform set) when the workspace has no such connection.
func (s *PostgresStore) GetConnection(wsID, platform string) (connections.Connection, error) {
	c := connections.Connection{Platform: platform, Status: "disconnected"}
	var credEnc string
	err := s.pool.QueryRow(context.Background(),
		`select site_url, credentials_enc, status, last_validated_at, last_import_at
		   from platform_connections where workspace_id=$1 and platform=$2`, wsID, platform).
		Scan(&c.SiteURL, &credEnc, &c.Status, &c.LastValidatedAt, &c.LastImportAt)
	if err != nil {
		// No row (or any read error) → default disconnected view.
		return connections.Connection{Platform: platform, Status: "disconnected"}, nil
	}
	c.Connected = credEnc != ""
	return c, nil
}

// ListConnections returns every connection for the workspace (owner-facing view).
func (s *PostgresStore) ListConnections(wsID string) ([]connections.Connection, error) {
	rows, err := s.pool.Query(context.Background(),
		`select platform, site_url, credentials_enc, status, last_validated_at, last_import_at
		   from platform_connections where workspace_id=$1 order by platform`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []connections.Connection
	for rows.Next() {
		var c connections.Connection
		var credEnc string
		if err := rows.Scan(&c.Platform, &c.SiteURL, &credEnc, &c.Status, &c.LastValidatedAt, &c.LastImportAt); err != nil {
			return nil, err
		}
		c.Connected = credEnc != ""
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveConnection upserts the connection, encrypting the {consumer_key,
// consumer_secret} blob. Requires ENCRYPTION_KEY to store credentials.
func (s *PostgresStore) SaveConnection(wsID string, in connections.SaveInput) error {
	blob, _ := json.Marshal(storedCreds{ConsumerKey: in.ConsumerKey, ConsumerSecret: in.ConsumerSecret})
	credEnc, err := encryptSecret(string(blob))
	if err != nil {
		return err
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "connected"
	}
	var validatedAt *time.Time
	if in.Validated {
		now := time.Now()
		validatedAt = &now
	}
	_, err = s.pool.Exec(context.Background(),
		`insert into platform_connections (workspace_id, platform, site_url, credentials_enc, status, last_validated_at, updated_at)
		 values ($1,$2,$3,$4,$5,$6,now())
		 on conflict (workspace_id, platform) do update set
		   site_url=excluded.site_url, credentials_enc=excluded.credentials_enc,
		   status=excluded.status,
		   last_validated_at=coalesce(excluded.last_validated_at, platform_connections.last_validated_at),
		   updated_at=now()`,
		wsID, in.Platform, in.SiteURL, credEnc, status, validatedAt)
	return err
}

// GetCredentials returns decrypted credentials for a server-side import; false
// when the workspace isn't connected or the key is missing.
func (s *PostgresStore) GetCredentials(wsID, platform string) (connections.Credentials, bool) {
	var siteURL, credEnc string
	err := s.pool.QueryRow(context.Background(),
		`select site_url, credentials_enc from platform_connections where workspace_id=$1 and platform=$2`,
		wsID, platform).Scan(&siteURL, &credEnc)
	if err != nil || credEnc == "" {
		return connections.Credentials{}, false
	}
	plain, err := decryptSecret(credEnc)
	if err != nil {
		return connections.Credentials{}, false
	}
	var sc storedCreds
	if err := json.Unmarshal([]byte(plain), &sc); err != nil {
		return connections.Credentials{}, false
	}
	return connections.Credentials{
		WorkspaceID:    wsID,
		SiteURL:        siteURL,
		ConsumerKey:    sc.ConsumerKey,
		ConsumerSecret: sc.ConsumerSecret,
	}, true
}

// DeleteConnection disconnects the platform. Already-imported products are left
// in place (they are owned by the workspace catalogue now).
func (s *PostgresStore) DeleteConnection(wsID, platform string) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from platform_connections where workspace_id=$1 and platform=$2`, wsID, platform)
	return err
}

// MarkImported stamps last_import_at after a successful catalogue pull.
func (s *PostgresStore) MarkImported(wsID, platform string, at time.Time) error {
	_, err := s.pool.Exec(context.Background(),
		`update platform_connections set last_import_at=$3, updated_at=now()
		   where workspace_id=$1 and platform=$2`, wsID, platform, at)
	return err
}

// ImportedCount counts catalogue products already imported from a source platform.
func (s *PostgresStore) ImportedCount(wsID, source string) (int, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`select count(*) from products where workspace_id=$1 and external_source=$2`, wsID, source).Scan(&n)
	return n, err
}

// LastOrderSyncAt returns the order-sync poll cursor for a platform — the zero time
// when a sync has never run (no row, or a NULL cursor) so the first sync pulls all
// orders.
func (s *PostgresStore) LastOrderSyncAt(wsID, platform string) (time.Time, error) {
	var at *time.Time
	err := s.pool.QueryRow(context.Background(),
		`select last_order_sync_at from platform_connections where workspace_id=$1 and platform=$2`,
		wsID, platform).Scan(&at)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	if at == nil {
		return time.Time{}, nil
	}
	return *at, nil
}

// MarkOrderSynced advances the order-sync poll cursor to the newest order-modified
// timestamp seen in a successful sync.
func (s *PostgresStore) MarkOrderSynced(wsID, platform string, at time.Time) error {
	_, err := s.pool.Exec(context.Background(),
		`update platform_connections set last_order_sync_at=$3, updated_at=now()
		   where workspace_id=$1 and platform=$2`, wsID, platform, at)
	return err
}
