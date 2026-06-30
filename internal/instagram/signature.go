package instagram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// VerifySignature checks the X-Hub-Signature-256 header against the raw request
// body using the Meta app secret, with a constant-time compare. Instagram uses
// the same signature scheme as WhatsApp (HMAC-SHA256 over the raw body, hex
// digest, "sha256=" prefix). Returns true only when the secret is configured
// AND the signature is present and valid. An empty app secret or an empty/
// missing signature header always returns false — we never compute an HMAC over
// an empty key and accept it (defense-in-depth; the route is also gated by
// Enabled(), which requires the secret). The app secret is taken as a parameter
// so this package stays free of os.Getenv.
func VerifySignature(appSecret string, body []byte, signatureHeader string) bool {
	if appSecret == "" || signatureHeader == "" {
		return false
	}
	const prefix = "sha256="
	if !strings.HasPrefix(signatureHeader, prefix) {
		return false
	}
	want := strings.TrimPrefix(signatureHeader, prefix)

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	got := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(got), []byte(want))
}
