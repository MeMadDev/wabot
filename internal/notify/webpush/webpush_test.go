package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := decodeB64(strings.Join(strings.Fields(s), ""))
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}
	return b
}

// RFC 8291 §5 / Appendix A, byte for byte.
func TestEncryptRFC8291Vector(t *testing.T) {
	asPriv, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt(asPriv,
		b64(t, "DGv6ra1nlYgDCS1FRnbzlw"),
		b64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		b64(t, "BTBZMqHH6r4Tts7J_aSIgg"),
		[]byte("When I grow up, I want to be a watermelon"))
	if err != nil {
		t.Fatal(err)
	}
	want := b64(t, `DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml
	   mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT
	   pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN`)
	if string(got) != string(want) {
		t.Fatalf("ciphertext mismatch\n got %s\nwant %s",
			base64.RawURLEncoding.EncodeToString(got), base64.RawURLEncoding.EncodeToString(want))
	}
}

// decryptAsUA is the receiver side of RFC 8291, used to round-trip Encrypt.
func decryptAsUA(t *testing.T, uaPriv *ecdh.PrivateKey, authSecret, msg []byte) []byte {
	t.Helper()
	salt, idlen := msg[:16], int(msg[20])
	if rs := binary.BigEndian.Uint32(msg[16:20]); rs != recordSize {
		t.Fatalf("rs = %d", rs)
	}
	asPub := msg[21 : 21+idlen]
	asKey, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := uaPriv.ECDH(asKey)
	prkKey, _ := hkdf.Extract(sha256.New, secret, authSecret)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(uaPriv.PublicKey().Bytes())+string(asPub), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	pt, err := gcm.Open(nil, nonce, msg[21+idlen:], nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if pt[len(pt)-1] != 0x02 {
		t.Fatalf("missing delimiter")
	}
	return pt[:len(pt)-1]
}

func newUA(t *testing.T) (*ecdh.PrivateKey, string, []byte, string) {
	t.Helper()
	priv, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	enc := base64.RawURLEncoding
	return priv, enc.EncodeToString(priv.PublicKey().Bytes()), auth, enc.EncodeToString(auth)
}

func TestEncryptRoundTripAndLimits(t *testing.T) {
	priv, p256dh, auth, authB64 := newUA(t)
	msg := []byte(`{"title":"Riya is waiting for a reply"}`)
	ct, err := Encrypt(p256dh, authB64, msg)
	if err != nil {
		t.Fatal(err)
	}
	if got := decryptAsUA(t, priv, auth, ct); string(got) != string(msg) {
		t.Fatalf("round trip = %q", got)
	}
	big := make([]byte, MaxPlaintext)
	ct, err = Encrypt(p256dh, authB64, big)
	if err != nil || len(ct) > recordSize {
		t.Fatalf("max plaintext: len=%d err=%v", len(ct), err)
	}
	if _, err := Encrypt(p256dh, authB64, make([]byte, MaxPlaintext+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize err = %v", err)
	}
	for _, c := range [][2]string{{"", authB64}, {p256dh, ""}, {"bm90LWEta2V5", authB64}, {p256dh, "c2hvcnQ"}} {
		if _, err := Encrypt(c[0], c[1], msg); !errors.Is(err, ErrBadKeys) {
			t.Errorf("Encrypt(%q,%q) err = %v, want ErrBadKeys", c[0], c[1], err)
		}
	}
}

func TestCheckEndpoint(t *testing.T) {
	allowed := []string{
		"https://fcm.googleapis.com/fcm/send/abc:APA91b",
		"https://web.push.apple.com/QGuQyavXut",
		"https://updates.push.services.mozilla.com/wpush/v2/gAAAA",
		"https://wns2-par02p.notify.windows.com/w/?token=BQYAAA",
		"https://FCM.googleapis.com:443/fcm/send/x",
	}
	for _, e := range allowed {
		if err := CheckEndpoint(e); err != nil {
			t.Errorf("CheckEndpoint(%q) = %v, want allowed", e, err)
		}
	}
	rejected := []string{
		"",
		"http://fcm.googleapis.com/fcm/send/x", // not https
		"https://127.0.0.1/push",               // loopback literal
		"https://10.0.0.5/push",                // private literal
		"https://169.254.169.254/latest/meta-data",       // metadata
		"https://[::1]/push",                             // v6 loopback
		"https://example.com/push",                       // unknown host
		"https://fcm.googleapis.com.evil.com/x",          // suffix trick
		"https://evilfcm.googleapis.com/x",               // not exact
		"https://push.apple.com/x",                       // bare suffix, no subdomain
		"https://notapple-push.apple.com.attacker.net/x", // suffix not at end
		"https://user:pw@fcm.googleapis.com/fcm/send/x",  // credentials
		"https://fcm.googleapis.com:8443/fcm/send/x",     // odd port
		"ftp://fcm.googleapis.com/x",
		"HTTPS://fcm.googleapis.com/fcm/send/x",                   // schema check is case-sensitive
		"Https://fcm.googleapis.com/fcm/send/x",                   // scheme
		"https://fcm.googleapis.com/" + strings.Repeat("a", 3000), // too long
	}
	for _, e := range rejected {
		if err := CheckEndpoint(e); !errors.Is(err, ErrEndpointNotAllowed) {
			t.Errorf("CheckEndpoint(%q) = %v, want ErrEndpointNotAllowed", e, err)
		}
	}
}

func testVAPID(t *testing.T) (*VAPID, *ecdsa.PrivateKey) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := k.PublicKey.Bytes()
	priv, _ := k.Bytes()
	enc := base64.RawURLEncoding
	v, err := ParseVAPID(enc.EncodeToString(pub), enc.EncodeToString(priv), "mailto:support@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return v, k
}

func TestParseVAPIDRejectsMismatch(t *testing.T) {
	v, _ := testVAPID(t)
	other, _ := testVAPID(t)
	k2 := base64.RawURLEncoding.EncodeToString(func() []byte { b, _ := other.key.Bytes(); return b }())
	if _, err := ParseVAPID(v.PublicKey(), k2, "mailto:a@b.c"); !errors.Is(err, ErrBadVAPID) {
		t.Fatalf("mismatched pair err = %v", err)
	}
	priv, _ := v.key.Bytes()
	if _, err := ParseVAPID(v.PublicKey(), base64.RawURLEncoding.EncodeToString(priv), "support@x"); !errors.Is(err, ErrBadVAPID) {
		t.Fatalf("bad subject err = %v", err)
	}
	if _, err := ParseVAPID("", "", "mailto:a@b.c"); !errors.Is(err, ErrBadVAPID) {
		t.Fatalf("empty keys err = %v", err)
	}
}

func TestVAPIDHeaderVerifies(t *testing.T) {
	v, k := testVAPID(t)
	now := time.Unix(1_800_000_000, 0)
	h, err := v.authorization("https://fcm.googleapis.com/fcm/send/abc", now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(strings.TrimPrefix(h, "vapid t="), ", k=", 2)
	if len(parts) != 2 || parts[1] != v.PublicKey() {
		t.Fatalf("header shape: %q", h)
	}
	seg := strings.Split(parts[0], ".")
	claimsJSON, _ := base64.RawURLEncoding.DecodeString(seg[1])
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	_ = json.Unmarshal(claimsJSON, &claims)
	if claims.Aud != "https://fcm.googleapis.com" || claims.Exp != now.Add(vapidTTL).Unix() || claims.Sub != "mailto:support@example.com" {
		t.Fatalf("claims = %+v", claims)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(seg[2])
	digest := sha256.Sum256([]byte(seg[0] + "." + seg[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if len(sig) != 64 || !ecdsa.Verify(&k.PublicKey, digest[:], r, s) {
		t.Fatal("JWT signature does not verify")
	}
}

func TestSendStatusMapping(t *testing.T) {
	v, _ := testVAPID(t)
	_, p256dh, _, auth := newUA(t)
	for _, tc := range []struct {
		code int
		want error
	}{{201, nil}, {404, ErrGone}, {410, ErrGone}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") || r.Header.Get("TTL") == "" {
				w.WriteHeader(400)
				return
			}
			w.WriteHeader(tc.code)
		}))
		s := &Sender{vapid: v, client: srv.Client(), now: time.Now, checkEndpoint: func(string) error { return nil }}
		err := s.Send(context.Background(), Subscription{Endpoint: srv.URL + "/push/x", P256dh: p256dh, Auth: auth}, []byte(`{}`), "high")
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: err = %v, want %v", tc.code, err, tc.want)
		}
		srv.Close()
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) }))
	defer srv.Close()
	s := &Sender{vapid: v, client: srv.Client(), now: time.Now, checkEndpoint: func(string) error { return nil }}
	var se *StatusError
	if err := s.Send(context.Background(), Subscription{Endpoint: srv.URL, P256dh: p256dh, Auth: auth}, nil, ""); !errors.As(err, &se) || se.Code != 429 {
		t.Fatalf("429 err = %v", err)
	}
}

// The production sender refuses an off-list endpoint before any network I/O,
// and the safehttp dial guard refuses a loopback peer even if a host slipped through.
func TestSendRefusesOffListAndLoopback(t *testing.T) {
	v, _ := testVAPID(t)
	_, p256dh, _, auth := newUA(t)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++; w.WriteHeader(201) }))
	defer srv.Close()
	s := NewSender(v)
	if err := s.Send(context.Background(), Subscription{Endpoint: srv.URL, P256dh: p256dh, Auth: auth}, nil, ""); !errors.Is(err, ErrEndpointNotAllowed) {
		t.Fatalf("off-list err = %v", err)
	}
	s.checkEndpoint = func(string) error { return nil }
	err := s.Send(context.Background(), Subscription{Endpoint: srv.URL, P256dh: p256dh, Auth: auth}, nil, "")
	if !errors.Is(err, ErrEndpointNotAllowed) || hits != 0 {
		t.Fatalf("loopback dial: err=%v hits=%d", err, hits)
	}
	if strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("error leaks endpoint: %v", err)
	}
}

// M1: registration accepts only an uncompressed on-curve P-256 point and a
// 16-byte auth secret.
func TestCheckKeys(t *testing.T) {
	_, p256dh, _, auth := newUA(t)
	if err := CheckKeys(p256dh, auth); err != nil {
		t.Fatalf("valid keys: %v", err)
	}
	pt, _ := decodeB64(p256dh)
	offCurve := append([]byte{}, pt...)
	offCurve[64] ^= 1
	compressed := append([]byte{0x02 | pt[64]&1}, pt[1:33]...)
	enc := base64.RawURLEncoding.EncodeToString
	for name, c := range map[string][2]string{
		"empty":          {"", auth},
		"not base64":     {"!!!", auth},
		"short point":    {enc(pt[:64]), auth},
		"off curve":      {enc(offCurve), auth},
		"compressed":     {enc(compressed), auth},
		"auth 15 bytes":  {p256dh, enc(make([]byte, 15))},
		"auth 17 bytes":  {p256dh, enc(make([]byte, 17))},
		"auth not b64":   {p256dh, "@@"},
		"legacy fixture": {"a2V5QQ", "YXV0aHNlY3JldA"},
	} {
		if err := CheckKeys(c[0], c[1]); !errors.Is(err, ErrBadKeys) {
			t.Errorf("%s: err = %v, want ErrBadKeys", name, err)
		}
	}
}

// An unreachable push service is ErrRequestFailed (never charged to the device
// by the notifier) and the error never names the endpoint.
func TestSendUnreachableIsRequestFailed(t *testing.T) {
	v, _ := testVAPID(t)
	_, p256dh, _, auth := newUA(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	url := srv.URL
	srv.Close()
	s := &Sender{vapid: v, client: http.DefaultClient, now: time.Now, checkEndpoint: func(string) error { return nil }}
	err := s.Send(context.Background(), Subscription{Endpoint: url + "/push/x", P256dh: p256dh, Auth: auth}, []byte(`{}`), "")
	if !errors.Is(err, ErrRequestFailed) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("err = %v", err)
	}
}
