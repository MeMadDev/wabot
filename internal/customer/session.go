package customer

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Sessions issues + verifies stateless bearer tokens for storefront customers. A
// token binds {workspaceID, customerID, exp} and is HMAC-signed, so it can't be
// forged and is naturally scoped to ONE store: a token minted for store A fails the
// workspace check on store B. No DB lookup is needed to validate (the handler still
// re-checks that the token's workspace matches the slug's workspace — defence in
// depth against using a valid token on the wrong store).
type Sessions struct {
	key []byte
	ttl time.Duration
}

// NewSessions builds a session signer. A short/empty secret falls back to a random
// process key (sessions reset on restart — fine for dev; set CUSTOMER_SESSION_SECRET
// in prod so logins survive deploys).
func NewSessions(secret string) *Sessions {
	key := []byte(secret)
	if len(key) < 16 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	return &Sessions{key: key, ttl: 30 * 24 * time.Hour}
}

// Issue returns a signed token for a logged-in customer.
func (s *Sessions) Issue(workspaceID, customerID string, now time.Time) string {
	payload := fmt.Sprintf("%s|%s|%d", workspaceID, customerID, now.Add(s.ttl).Unix())
	b := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return b + "." + s.sign(b)
}

// Verify checks the signature + expiry and returns the bound workspace + customer.
func (s *Sessions) Verify(token string, now time.Time) (workspaceID, customerID string, ok bool) {
	dot := strings.IndexByte(token, '.')
	if dot <= 0 {
		return "", "", false
	}
	b, sig := token[:dot], token[dot+1:]
	if !hmac.Equal([]byte(sig), []byte(s.sign(b))) {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(b)
	if err != nil {
		return "", "", false
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 {
		return "", "", false
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || now.Unix() > exp {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (s *Sessions) sign(b string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(b))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
