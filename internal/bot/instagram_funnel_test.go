package bot

import (
	"context"
	"errors"
	"testing"
)

// TestUpsertInstagramFunnelValidation proves the keyword/response non-empty rule
// is enforced BEFORE any DB access (the validation short-circuits with a nil pool,
// so the empty cases never reach the pool — exactly what guards a bad write). The
// valid case is exercised end-to-end in the integration-style tests against a real
// store; here we only assert the pure validation contract.
func TestUpsertInstagramFunnelValidation(t *testing.T) {
	s := &PostgresStore{} // nil pool: a valid funnel would panic on insert, but the
	// empty cases must return ErrEmptyFunnel before touching it.
	cases := map[string]InstagramFunnel{
		"empty keyword":      {Keyword: "", Response: "hi"},
		"empty response":     {Keyword: "price", Response: ""},
		"whitespace keyword": {Keyword: "   ", Response: "hi"},
		"both empty":         {Keyword: "", Response: ""},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := s.UpsertInstagramFunnel(context.Background(), "ws1", f)
			if !errors.Is(err, ErrEmptyFunnel) {
				t.Fatalf("UpsertInstagramFunnel(%+v) err = %v, want ErrEmptyFunnel", f, err)
			}
		})
	}
}

// TestUpsertInstagramFunnelLengthCap proves keyword > 100 / response > 1000 chars
// is rejected with ErrFunnelTooLong BEFORE any DB access (nil pool short-circuits),
// while values exactly at the caps are NOT rejected for length (they reach the pool
// and would panic on the nil insert — so we only assert the over-cap rejections).
func TestUpsertInstagramFunnelLengthCap(t *testing.T) {
	s := &PostgresStore{} // nil pool: over-cap cases short-circuit before insert.
	long := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = 'a'
		}
		return string(b)
	}
	cases := map[string]InstagramFunnel{
		"keyword over 100":  {Keyword: long(101), Response: "hi"},
		"response over 1000": {Keyword: "price", Response: long(1001)},
		"both over cap":      {Keyword: long(101), Response: long(1001)},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := s.UpsertInstagramFunnel(context.Background(), "ws1", f)
			if !errors.Is(err, ErrFunnelTooLong) {
				t.Fatalf("UpsertInstagramFunnel(len kw=%d resp=%d) err = %v, want ErrFunnelTooLong",
					len(f.Keyword), len(f.Response), err)
			}
		})
	}
}

// TestMatchFunnel covers the comment-to-DM match rule (H-7): case-insensitive
// substring of an ENABLED funnel's keyword in the comment text, first (oldest)
// match wins, disabled + blank-keyword funnels are skipped, no match returns false.
func TestMatchFunnel(t *testing.T) {
	funnels := []InstagramFunnel{
		{ID: "1", Keyword: "PRICE", Response: "DM sent: price list", Enabled: true},
		{ID: "2", Keyword: "link", Response: "here is the link", Enabled: true},
		{ID: "3", Keyword: "sale", Response: "sale reply", Enabled: false}, // disabled
		{ID: "4", Keyword: "", Response: "should never fire", Enabled: true}, // blank keyword
	}

	cases := []struct {
		name     string
		text     string
		wantID   string // "" => no match
		wantResp string
	}{
		{"exact lowercase", "price", "1", "DM sent: price list"},
		{"case-insensitive", "What's the PRICE??", "1", "DM sent: price list"},
		{"substring", "send me the link please", "2", "here is the link"},
		{"disabled funnel never matches", "is this on sale?", "", ""},
		{"blank keyword never matches", "random words", "", ""},
		{"no keyword present", "nice photo", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, ok := MatchFunnel(funnels, c.text)
			if c.wantID == "" {
				if ok {
					t.Fatalf("MatchFunnel(%q) matched %q, want no match", c.text, f.ID)
				}
				return
			}
			if !ok {
				t.Fatalf("MatchFunnel(%q) no match, want %q", c.text, c.wantID)
			}
			if f.ID != c.wantID || f.Response != c.wantResp {
				t.Fatalf("MatchFunnel(%q) = (%q,%q), want (%q,%q)", c.text, f.ID, f.Response, c.wantID, c.wantResp)
			}
		})
	}
}

// TestMatchFunnelFirstWins proves that when two enabled funnels both match, the
// FIRST in slice order wins (ListInstagramFunnels orders by created_at, so the
// oldest funnel wins — a stable, documented rule).
func TestMatchFunnelFirstWins(t *testing.T) {
	funnels := []InstagramFunnel{
		{ID: "older", Keyword: "info", Response: "from older", Enabled: true},
		{ID: "newer", Keyword: "info", Response: "from newer", Enabled: true},
	}
	f, ok := MatchFunnel(funnels, "more info?")
	if !ok || f.ID != "older" {
		t.Fatalf("first-wins: got %+v ok=%v, want id=older", f, ok)
	}
}

// TestMatchFunnelEmpty: no funnels → never matches (and never panics on nil).
func TestMatchFunnelEmpty(t *testing.T) {
	if _, ok := MatchFunnel(nil, "anything"); ok {
		t.Fatal("nil funnels matched")
	}
}
