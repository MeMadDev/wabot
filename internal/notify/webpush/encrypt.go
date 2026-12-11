// Package webpush sends Web Push messages with the stdlib only: message
// encryption per RFC 8291 (aes128gcm, RFC 8188) and VAPID authentication per
// RFC 8292 (ES256 JWT). Endpoints are accepted only on known push-service hosts
// (CheckEndpoint) and requests go through internal/safehttp, because the
// endpoint is a URL a browser handed us and the server POSTs to it.
package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	// recordSize is the aes128gcm record size advertised in the header. One record
	// carries the whole message, so it only has to exceed the padded ciphertext.
	recordSize = 4096
	saltLen    = 16
	authLen    = 16
	keyLen     = 65 // uncompressed P-256 point
	// MaxPlaintext keeps the encrypted body under the 4096-byte limit push
	// services enforce: 86-byte header + 16-byte GCM tag + 1 delimiter byte.
	MaxPlaintext = recordSize - 86 - 16 - 1
)

// ErrBadKeys is returned when a subscription's p256dh or auth value is malformed.
var ErrBadKeys = errors.New("webpush: invalid subscription keys")

// ErrTooLarge is returned when the plaintext does not fit one push message.
var ErrTooLarge = errors.New("webpush: payload too large")

// CheckKeys reports whether a subscription's keys are usable: p256dh an
// uncompressed point on P-256, auth a 16-byte secret (both base64url).
func CheckKeys(p256dh, auth string) error {
	_, _, err := decodeKeys(p256dh, auth)
	return err
}

func decodeKeys(p256dh, auth string) (uaPublic, authSecret []byte, err error) {
	uaPublic, err = decodeB64(p256dh)
	if err != nil || len(uaPublic) != keyLen {
		return nil, nil, ErrBadKeys
	}
	if _, err := ecdh.P256().NewPublicKey(uaPublic); err != nil {
		return nil, nil, ErrBadKeys
	}
	authSecret, err = decodeB64(auth)
	if err != nil || len(authSecret) != authLen {
		return nil, nil, ErrBadKeys
	}
	return uaPublic, authSecret, nil
}

// Encrypt encrypts plaintext for one subscription (aes128gcm, RFC 8291). p256dh
// and auth are the base64url values the browser's PushSubscription reports.
func Encrypt(p256dh, auth string, plaintext []byte) ([]byte, error) {
	uaPublic, authSecret, err := decodeKeys(p256dh, auth)
	if err != nil {
		return nil, err
	}
	asPrivate, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("webpush: ephemeral key: %w", err)
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("webpush: salt: %w", err)
	}
	return encrypt(asPrivate, salt, uaPublic, authSecret, plaintext)
}

// encrypt is Encrypt with the sender key and salt supplied, so the RFC 8291
// test vector can be reproduced exactly.
func encrypt(asPrivate *ecdh.PrivateKey, salt, uaPublic, authSecret, plaintext []byte) ([]byte, error) {
	if len(plaintext) > MaxPlaintext {
		return nil, ErrTooLarge
	}
	uaKey, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, ErrBadKeys
	}
	ecdhSecret, err := asPrivate.ECDH(uaKey)
	if err != nil {
		return nil, ErrBadKeys
	}
	asPublic := asPrivate.PublicKey().Bytes()

	prkKey, err := hkdf.Extract(sha256.New, ecdhSecret, authSecret)
	if err != nil {
		return nil, err
	}
	keyInfo := "WebPush: info\x00" + string(uaPublic) + string(asPublic)
	ikm, err := hkdf.Expand(sha256.New, prkKey, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	header := make([]byte, 0, saltLen+4+1+len(asPublic))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, byte(len(asPublic)))
	header = append(header, asPublic...)

	record := make([]byte, 0, len(plaintext)+1)
	record = append(record, plaintext...)
	record = append(record, 0x02) // last-record padding delimiter
	return gcm.Seal(header, nonce, record, nil), nil
}

// decodeB64 accepts base64url with or without padding (browsers send unpadded;
// some libraries pad), and tolerates standard-alphabet input.
func decodeB64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	s = strings.NewReplacer("+", "-", "/", "_").Replace(s)
	return base64.RawURLEncoding.DecodeString(s)
}
