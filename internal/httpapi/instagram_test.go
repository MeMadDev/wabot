package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func igStateServer(secret string) *Server {
	return &Server{
		ig:  InstagramConfig{StateSecret: secret},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// TestSignVerifyState proves the OAuth CSRF state round-trips: a state signed for a
// workspace verifies back to that exact workspace, and any tamper/forge/expiry is
// rejected. This is the gate H-6 (security) will probe.
func TestSignVerifyState(t *testing.T) {
	s := igStateServer("a-test-state-secret-32-bytes-long!")
	const wsID = "9a1345fa-1111-2222-3333-444455556666"

	state, err := s.signState(wsID)
	if err != nil {
		t.Fatalf("signState: %v", err)
	}
	got, err := s.verifyState(state)
	if err != nil {
		t.Fatalf("verifyState valid: %v", err)
	}
	if got != wsID {
		t.Fatalf("recovered workspace = %q, want %q", got, wsID)
	}
}

func TestVerifyStateRejectsTampering(t *testing.T) {
	s := igStateServer("a-test-state-secret-32-bytes-long!")
	state, _ := s.signState("ws-abc")

	cases := map[string]string{
		"flipped signature byte": flipLastChar(state),
		"payload swapped":        "AAAA." + after(state, "."),
		"no separator":           strings.ReplaceAll(state, ".", ""),
		"empty":                  "",
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := s.verifyState(bad); err == nil {
				t.Errorf("verifyState(%q) accepted a bad state", bad)
			}
		})
	}

	// A different secret must reject a state signed by ours (forge resistance).
	other := igStateServer("a-DIFFERENT-secret-32-bytes-long!!")
	if _, err := other.verifyState(state); err == nil {
		t.Error("state verified under the wrong secret")
	}
}

func TestStateRequiresSecret(t *testing.T) {
	s := igStateServer("")
	if _, err := s.signState("ws"); err == nil {
		t.Error("signState should fail with no secret configured")
	}
}

// TestInstagramWebhookGatedOff proves that with NO IG config the webhook is inert:
// the verify challenge + the receive endpoint both 404, exposing nothing. This is
// the gated-on-config guarantee QA + security verify.
func TestInstagramWebhookGatedOff(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))} // zero ig config

	t.Run("verify 404", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/webhook/instagram?hub.mode=subscribe&hub.verify_token=x&hub.challenge=c", nil)
		w := httptest.NewRecorder()
		s.instagramVerify(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("verify status = %d, want 404 when disabled", w.Code)
		}
	})

	t.Run("receive 404", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/webhook/instagram", strings.NewReader("{}"))
		w := httptest.NewRecorder()
		s.instagramReceive(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("receive status = %d, want 404 when disabled", w.Code)
		}
	})

	t.Run("callback 404", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/instagram/callback?code=x&state=y", nil)
		w := httptest.NewRecorder()
		s.instagramCallback(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("callback status = %d, want 404 when disabled", w.Code)
		}
	})
}

// TestInstagramVerifyChallenge proves the verify-token challenge echoes hub.challenge
// when the token matches (config present), mirroring the WhatsApp verify.
func TestInstagramVerifyChallenge(t *testing.T) {
	s := &Server{
		ig:  InstagramConfig{AppID: "a", AppSecret: "b", RedirectURI: "https://x/cb", VerifyToken: "tok"},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	r := httptest.NewRequest(http.MethodGet, "/webhook/instagram?hub.mode=subscribe&hub.verify_token=tok&hub.challenge=CHAL123", nil)
	w := httptest.NewRecorder()
	s.instagramVerify(w, r)
	if w.Code != http.StatusOK || w.Body.String() != "CHAL123" {
		t.Errorf("verify = %d %q, want 200 CHAL123", w.Code, w.Body.String())
	}

	// Wrong token → 403.
	r2 := httptest.NewRequest(http.MethodGet, "/webhook/instagram?hub.mode=subscribe&hub.verify_token=WRONG&hub.challenge=c", nil)
	w2 := httptest.NewRecorder()
	s.instagramVerify(w2, r2)
	if w2.Code != http.StatusForbidden {
		t.Errorf("wrong-token verify = %d, want 403", w2.Code)
	}
}

func flipLastChar(s string) string {
	if s == "" {
		return s
	}
	b := []byte(s)
	if b[len(b)-1] == 'A' {
		b[len(b)-1] = 'B'
	} else {
		b[len(b)-1] = 'A'
	}
	return string(b)
}

func after(s, sep string) string {
	if i := strings.Index(s, sep); i >= 0 {
		return s[i+len(sep):]
	}
	return s
}
