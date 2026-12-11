package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account"}`)
	mac := hmac.New(sha256.New, []byte("app-secret"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !VerifySignature("app-secret", body, good) {
		t.Error("valid signature rejected")
	}
	if VerifySignature("app-secret", []byte("tampered"), good) {
		t.Error("tampered body accepted")
	}
	if VerifySignature("app-secret", body, "") {
		t.Error("missing header accepted")
	}
	// No secret configured: fail closed, signed or not.
	if VerifySignature("", body, "") || VerifySignature("", body, good) {
		t.Error("empty app secret must reject every request")
	}
}
