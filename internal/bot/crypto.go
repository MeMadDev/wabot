package bot

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
)

// encKey is the AES-256 key used to encrypt per-bot secrets (WhatsApp tokens) at
// rest. Empty => encryption disabled and SetBotToken refuses to store a secret,
// so a token is never written in plaintext.
var encKey []byte

// SetEncryptionKey configures the at-rest secret key from ENCRYPTION_KEY. Accepts
// a 32-byte key as hex (64 chars), standard base64, or 32 raw bytes. An empty
// value disables secret storage (the global WhatsApp token still works).
func SetEncryptionKey(s string) error {
	if s == "" {
		encKey = nil
		return nil
	}
	if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
		encKey = b
		return nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		encKey = b
		return nil
	}
	if len(s) == 32 {
		encKey = []byte(s)
		return nil
	}
	return errors.New("ENCRYPTION_KEY must be a 32-byte key (hex, base64, or raw)")
}

// EncryptionEnabled reports whether a valid key is configured.
func EncryptionEnabled() bool { return len(encKey) == 32 }

// errNoKey is returned when a secret operation is attempted without a key.
var errNoKey = errors.New("encryption key not configured (set ENCRYPTION_KEY) to store a WhatsApp token")

// encryptSecret returns base64(nonce || ciphertext) using AES-256-GCM.
func encryptSecret(plain string) (string, error) {
	if !EncryptionEnabled() {
		return "", errNoKey
	}
	gcm, err := newGCM()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

// decryptSecret reverses encryptSecret.
func decryptSecret(enc string) (string, error) {
	if !EncryptionEnabled() {
		return "", errNoKey
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	gcm, err := newGCM()
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func newGCM() (cipher.AEAD, error) {
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
