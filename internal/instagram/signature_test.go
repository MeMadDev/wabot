package instagram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignature(t *testing.T) {
	secret := "app-secret"
	body := []byte(`{"object":"instagram","entry":[]}`)
	good := sign(secret, body)

	if !VerifySignature(secret, body, good) {
		t.Errorf("valid signature rejected")
	}
	if VerifySignature(secret, body, "sha256=deadbeef") {
		t.Errorf("bad signature accepted")
	}
	if VerifySignature(secret, body, good[len("sha256="):]) {
		t.Errorf("signature without sha256= prefix accepted")
	}
	if VerifySignature(secret, []byte("tampered"), good) {
		t.Errorf("signature accepted over a different body")
	}
	// Empty secret must REJECT — we never compute an HMAC over an empty key and
	// accept it (security: defense-in-depth; the route is also gated by Enabled()).
	if VerifySignature("", body, "anything") {
		t.Errorf("empty secret should be rejected, not accepted")
	}
	if VerifySignature("", body, good) {
		t.Errorf("empty secret should be rejected even with a real-looking signature")
	}
	// Empty/missing signature header must REJECT even with a configured secret.
	if VerifySignature(secret, body, "") {
		t.Errorf("empty signature header should be rejected")
	}
}
