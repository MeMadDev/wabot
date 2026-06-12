package customer

import (
	"testing"
	"time"
)

func TestPasswordHashRoundtrip(t *testing.T) {
	h, err := HashPassword("hunter2pass")
	if err != nil {
		t.Fatal(err)
	}
	if h == "" || !VerifyPassword("hunter2pass", h) {
		t.Fatal("valid password did not verify")
	}
	if VerifyPassword("wrongpass", h) {
		t.Fatal("wrong password verified")
	}
	// Same password hashes differently (random salt).
	h2, _ := HashPassword("hunter2pass")
	if h == h2 {
		t.Fatal("expected distinct salted hashes")
	}
	if VerifyPassword("x", "not-a-valid-hash") {
		t.Fatal("garbage hash verified")
	}
}

func TestSessionRoundtripAndIsolation(t *testing.T) {
	s := NewSessions("a-test-secret-of-sufficient-length")
	now := time.Unix(1_700_000_000, 0)
	tok := s.Issue("ws-A", "cust-1", now)

	ws, cust, ok := s.Verify(tok, now.Add(time.Hour))
	if !ok || ws != "ws-A" || cust != "cust-1" {
		t.Fatalf("verify failed: ws=%q cust=%q ok=%v", ws, cust, ok)
	}
	if _, _, ok := s.Verify(tok, now.Add(40*24*time.Hour)); ok {
		t.Fatal("expired token verified")
	}
	if _, _, ok := s.Verify(tok+"x", now.Add(time.Hour)); ok {
		t.Fatal("tampered token verified")
	}
	// A token signed with one secret must NOT verify under another (forgery /
	// cross-store key separation).
	other := NewSessions("a-completely-different-secret-value")
	if _, _, ok := other.Verify(tok, now.Add(time.Hour)); ok {
		t.Fatal("token verified under a different key")
	}
}

func TestValidEmail(t *testing.T) {
	for _, e := range []string{"a@b.co", "x.y@z.in"} {
		if !ValidEmail(e) {
			t.Errorf("expected valid: %q", e)
		}
	}
	for _, e := range []string{"", "no-at", "a@b", "@b.co", "a@"} {
		if ValidEmail(e) {
			t.Errorf("expected invalid: %q", e)
		}
	}
}
