// Package customer is the per-store buyer account system (W-E). A customer belongs
// to ONE workspace (store): the same email on two stores is two independent
// accounts. This package is a leaf — it holds the domain types, password hashing
// (stdlib PBKDF2 — no external crypto dependency), and the Store interface; the
// Postgres implementation lives in internal/bot (which imports this package), and
// the HTTP layer issues HMAC bearer tokens (see session.go). Isolation is enforced
// everywhere by scoping every store call to a workspace id.
package customer

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
)

// Customer is a per-store buyer account. PasswordHash is never serialised to the
// client (json:"-").
type Customer struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspace_id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	PasswordHash string `json:"-"`
	CreatedAt    string `json:"created_at,omitempty"`
}

// Address is a saved delivery address for a customer.
type Address struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Address   string `json:"address"`
	IsDefault bool   `json:"is_default"`
}

// Store persists customers + addresses, ALWAYS scoped by workspace (the store). An
// implementation must never return a customer/address from another workspace — this
// is the cross-store isolation guarantee.
type Store interface {
	CreateCustomer(workspaceID, email, name, phone, passwordHash string) (Customer, error)
	CustomerByEmail(workspaceID, email string) (Customer, error) // ErrNotFound if absent
	CustomerByID(workspaceID, id string) (Customer, error)
	UpdateCustomerProfile(workspaceID, id, name, phone string) error
	ListAddresses(workspaceID, customerID string) ([]Address, error)
	AddAddress(workspaceID, customerID, label, address string) (Address, error)
	DeleteAddress(workspaceID, customerID, addressID string) error
}

// Sentinel errors. Login handlers must NOT reveal whether an email exists — map
// both ErrNotFound and a bad password to one generic "invalid credentials".
var (
	ErrNotFound   = fmt.Errorf("customer not found")
	ErrEmailTaken = fmt.Errorf("email already registered")
)

const (
	pbkdf2Iter = 100_000 // OWASP-ish work factor for PBKDF2-HMAC-SHA256
	pbkdf2Len  = 32
	saltLen    = 16
)

// HashPassword derives a PBKDF2-HMAC-SHA256 hash with a random salt, encoded as
// pbkdf2$<iter>$<saltB64>$<hashB64>. Stdlib only (crypto/pbkdf2, Go 1.24+).
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iter, pbkdf2Len)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iter,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk)), nil
}

// VerifyPassword reports whether password matches the stored hash (constant-time).
func VerifyPassword(password, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	var iter int
	if _, err := fmt.Sscanf(parts[1], "%d", &iter); err != nil || iter <= 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// NormalizeEmail lowercases + trims an email for storage/compare.
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ValidEmail is a light sanity check (not RFC-perfect — just blocks obvious junk).
func ValidEmail(s string) bool {
	s = strings.TrimSpace(s)
	at := strings.IndexByte(s, '@')
	return at > 0 && at < len(s)-1 && strings.IndexByte(s[at+1:], '.') >= 0 && len(s) <= 254
}
