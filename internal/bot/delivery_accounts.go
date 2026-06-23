package bot

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// DeliveryAccount is a workspace's logistics connection as shown to the owner —
// credentials are NEVER included (write-only). Connected reports whether
// credentials are stored. Pickup is non-secret sender details.
type DeliveryAccount struct {
	Provider  string            `json:"provider"`
	Enabled   bool              `json:"enabled"`
	Connected bool              `json:"connected"`
	Pickup    map[string]string `json:"pickup,omitempty"`
}

// DeliveryCredentials is the decrypted, server-side view used to talk to the
// aggregator. Credentials are provider-specific (email/password/token/api_key).
type DeliveryCredentials struct {
	Provider    string
	Credentials map[string]string
	Pickup      map[string]string
	Enabled     bool
}

// DeliveryAccountInput is an upsert from the owner. Empty Credentials means "keep
// the stored ones" (so the owner can toggle Enable without re-entering secrets).
type DeliveryAccountInput struct {
	Provider    string
	Credentials map[string]string
	Pickup      map[string]string
	Enabled     bool
}

// DeliveryAccountStore persists per-workspace logistics connections (Postgres only).
type DeliveryAccountStore interface {
	GetDeliveryAccount(wsID string) (DeliveryAccount, error)
	GetDeliveryCredentials(wsID string) (DeliveryCredentials, bool)
	SaveDeliveryAccount(wsID string, in DeliveryAccountInput) error
	DeleteDeliveryAccount(wsID string) error
}

var _ DeliveryAccountStore = (*PostgresStore)(nil)

// GetDeliveryAccount returns the owner-facing view (no secrets).
func (s *PostgresStore) GetDeliveryAccount(wsID string) (DeliveryAccount, error) {
	var a DeliveryAccount
	var credEnc string
	var pickup []byte
	err := s.pool.QueryRow(context.Background(),
		`select provider, credentials_enc, pickup, enabled from delivery_accounts where workspace_id=$1`, wsID).
		Scan(&a.Provider, &credEnc, &pickup, &a.Enabled)
	if err != nil {
		// no row yet (or any read error) → default unconnected view
		return DeliveryAccount{Provider: "shiprocket"}, nil
	}
	a.Connected = credEnc != ""
	if len(pickup) > 0 {
		_ = json.Unmarshal(pickup, &a.Pickup)
	}
	return a, nil
}

// GetDeliveryCredentials returns decrypted credentials for server use. The Enabled
// flag is carried on the result; the live ship path requires Enabled, the "test"
// path validates before enabling.
func (s *PostgresStore) GetDeliveryCredentials(wsID string) (DeliveryCredentials, bool) {
	var c DeliveryCredentials
	var credEnc string
	var pickup []byte
	err := s.pool.QueryRow(context.Background(),
		`select provider, credentials_enc, pickup, enabled from delivery_accounts where workspace_id=$1`, wsID).
		Scan(&c.Provider, &credEnc, &pickup, &c.Enabled)
	if err != nil || credEnc == "" {
		return DeliveryCredentials{}, false
	}
	plain, err := decryptSecret(credEnc)
	if err != nil {
		return DeliveryCredentials{}, false
	}
	_ = json.Unmarshal([]byte(plain), &c.Credentials)
	if len(pickup) > 0 {
		_ = json.Unmarshal(pickup, &c.Pickup)
	}
	return c, true
}

// SaveDeliveryAccount upserts the connection, encrypting credentials when provided
// (blank keeps the stored ones). Requires ENCRYPTION_KEY to store new credentials.
func (s *PostgresStore) SaveDeliveryAccount(wsID string, in DeliveryAccountInput) error {
	provider := strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = "shiprocket"
	}
	var curCred string
	var curPickup []byte
	_ = s.pool.QueryRow(context.Background(),
		`select credentials_enc, pickup from delivery_accounts where workspace_id=$1`, wsID).Scan(&curCred, &curPickup)

	credEnc := curCred
	if len(in.Credentials) > 0 {
		b, _ := json.Marshal(in.Credentials)
		enc, err := encryptSecret(string(b))
		if err != nil {
			return err
		}
		credEnc = enc
	}
	pickup := curPickup
	if in.Pickup != nil {
		pickup, _ = json.Marshal(in.Pickup)
	}
	if len(pickup) == 0 {
		pickup = []byte("{}")
	}
	_, err := s.pool.Exec(context.Background(),
		`insert into delivery_accounts (workspace_id, provider, credentials_enc, pickup, enabled, updated_at)
		 values ($1,$2,$3,$4,$5,$6)
		 on conflict (workspace_id) do update set
		   provider=excluded.provider, credentials_enc=excluded.credentials_enc,
		   pickup=excluded.pickup, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		wsID, provider, credEnc, pickup, in.Enabled, time.Now())
	return err
}

// DeleteDeliveryAccount disconnects the logistics provider.
func (s *PostgresStore) DeleteDeliveryAccount(wsID string) error {
	_, err := s.pool.Exec(context.Background(), `delete from delivery_accounts where workspace_id=$1`, wsID)
	return err
}
