package bot

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PaymentAccount is a workspace's payment-gateway connection as shown to the
// owner — secrets are NEVER included (write-only over the API). Connected reports
// whether a key secret is stored.
type PaymentAccount struct {
	Provider  string `json:"provider"`
	KeyID     string `json:"key_id"`
	Enabled   bool   `json:"enabled"`
	Connected bool   `json:"connected"`
}

// PaymentCredentials is the decrypted, server-side view used to talk to the
// gateway and verify webhooks. Never serialized to the frontend.
type PaymentCredentials struct {
	Provider      string
	KeyID         string
	KeySecret     string
	WebhookSecret string
	Enabled       bool
}

// PaymentAccountStore persists per-workspace gateway connections (Postgres only).
type PaymentAccountStore interface {
	GetPaymentAccount(wsID string) (PaymentAccount, error)        // owner view (no secrets)
	GetPaymentCredentials(wsID string) (PaymentCredentials, bool) // server-side, decrypted; ok=false if none/disabled-resolvable
	SavePaymentAccount(wsID string, in PaymentAccountInput) error
	DeletePaymentAccount(wsID string) error
}

// PaymentAccountInput is an upsert from the owner. Empty KeySecret/WebhookSecret
// mean "keep the stored one" (so the owner needn't re-enter secrets to toggle).
type PaymentAccountInput struct {
	Provider      string
	KeyID         string
	KeySecret     string
	WebhookSecret string
	Enabled       bool
}

var _ PaymentAccountStore = (*PostgresStore)(nil)

// GetPaymentAccount returns the owner-facing view (no secrets).
func (s *PostgresStore) GetPaymentAccount(wsID string) (PaymentAccount, error) {
	var a PaymentAccount
	var secretEnc string
	err := s.pool.QueryRow(context.Background(),
		`select provider, key_id, key_secret_enc, enabled from payment_accounts where workspace_id=$1`, wsID).
		Scan(&a.Provider, &a.KeyID, &secretEnc, &a.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentAccount{Provider: "razorpay"}, nil // not connected yet
	}
	if err != nil {
		return PaymentAccount{}, err
	}
	a.Connected = secretEnc != ""
	return a, nil
}

// GetPaymentCredentials returns the decrypted credentials for server use. ok is
// true whenever a key id + decryptable secret exist (the Enabled flag is carried
// on the result so callers decide: the live resolver requires Enabled; the
// "test connection" path validates keys before they're enabled).
func (s *PostgresStore) GetPaymentCredentials(wsID string) (PaymentCredentials, bool) {
	var c PaymentCredentials
	var secretEnc, webhookEnc string
	err := s.pool.QueryRow(context.Background(),
		`select provider, key_id, key_secret_enc, webhook_secret_enc, enabled from payment_accounts where workspace_id=$1`, wsID).
		Scan(&c.Provider, &c.KeyID, &secretEnc, &webhookEnc, &c.Enabled)
	if err != nil {
		return PaymentCredentials{}, false
	}
	if c.KeyID == "" || secretEnc == "" {
		return PaymentCredentials{}, false
	}
	secret, err := decryptSecret(secretEnc)
	if err != nil {
		return PaymentCredentials{}, false
	}
	c.KeySecret = secret
	if webhookEnc != "" {
		if wh, err := decryptSecret(webhookEnc); err == nil {
			c.WebhookSecret = wh
		}
	}
	return c, true
}

// SavePaymentAccount upserts the connection, encrypting any provided secrets.
// Empty secrets keep the stored values (so the owner can flip Enable without
// re-typing). Storing a secret requires ENCRYPTION_KEY (EncryptionEnabled).
func (s *PostgresStore) SavePaymentAccount(wsID string, in PaymentAccountInput) error {
	provider := strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = "razorpay"
	}
	// Load existing encrypted secrets so blanks are preserved.
	var curSecret, curWebhook string
	_ = s.pool.QueryRow(context.Background(),
		`select key_secret_enc, webhook_secret_enc from payment_accounts where workspace_id=$1`, wsID).
		Scan(&curSecret, &curWebhook)

	secretEnc, webhookEnc := curSecret, curWebhook
	if strings.TrimSpace(in.KeySecret) != "" {
		enc, err := encryptSecret(strings.TrimSpace(in.KeySecret))
		if err != nil {
			return err
		}
		secretEnc = enc
	}
	if strings.TrimSpace(in.WebhookSecret) != "" {
		enc, err := encryptSecret(strings.TrimSpace(in.WebhookSecret))
		if err != nil {
			return err
		}
		webhookEnc = enc
	}
	_, err := s.pool.Exec(context.Background(),
		`insert into payment_accounts (workspace_id, provider, key_id, key_secret_enc, webhook_secret_enc, enabled, updated_at)
		 values ($1,$2,$3,$4,$5,$6,$7)
		 on conflict (workspace_id) do update set
		   provider=excluded.provider, key_id=excluded.key_id,
		   key_secret_enc=excluded.key_secret_enc, webhook_secret_enc=excluded.webhook_secret_enc,
		   enabled=excluded.enabled, updated_at=excluded.updated_at`,
		wsID, provider, strings.TrimSpace(in.KeyID), secretEnc, webhookEnc, in.Enabled, time.Now())
	return err
}

// DeletePaymentAccount disconnects the gateway (back to sandbox).
func (s *PostgresStore) DeletePaymentAccount(wsID string) error {
	_, err := s.pool.Exec(context.Background(), `delete from payment_accounts where workspace_id=$1`, wsID)
	return err
}
