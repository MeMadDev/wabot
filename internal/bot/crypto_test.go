package bot

import "testing"

func TestEncryptSecret_RoundTripAndSafety(t *testing.T) {
	// no key configured → refuses to encrypt (never store plaintext)
	encKey = nil
	if _, err := encryptSecret("EAAG...token"); err == nil {
		t.Fatal("expected error encrypting without a key")
	}

	if err := SetEncryptionKey("0123456789abcdef0123456789abcdef"); err != nil { // 32 raw bytes
		t.Fatalf("SetEncryptionKey: %v", err)
	}
	defer func() { encKey = nil }()

	secret := "EAAWphPXlive-token-😀-₹"
	enc, err := encryptSecret(secret)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if enc == secret || enc == "" {
		t.Fatal("ciphertext must differ from plaintext and be non-empty")
	}
	got, err := decryptSecret(enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != secret {
		t.Errorf("round-trip mismatch: got %q want %q", got, secret)
	}

	// GCM uses a random nonce, so the same plaintext encrypts differently.
	enc2, _ := encryptSecret(secret)
	if enc2 == enc {
		t.Error("two encryptions of the same secret should differ (random nonce)")
	}
}

func TestSetEncryptionKey_Formats(t *testing.T) {
	defer func() { encKey = nil }()
	// hex (64 chars = 32 bytes)
	if err := SetEncryptionKey("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"); err != nil || !EncryptionEnabled() {
		t.Errorf("hex key should be accepted: %v", err)
	}
	// wrong length → error
	if err := SetEncryptionKey("tooshort"); err == nil {
		t.Error("short key should be rejected")
	}
	// empty disables
	_ = SetEncryptionKey("")
	if EncryptionEnabled() {
		t.Error("empty key should disable encryption")
	}
}
