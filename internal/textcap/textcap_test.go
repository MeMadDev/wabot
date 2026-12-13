package textcap

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The multibyte characters customers type most: rupee, em dash, a Devanagari
// letter and matra, a two-byte Latin letter and a four-byte emoji.
var straddlers = []string{"₹", "—", "न", "ी", "é", "😀"}

// Each character is placed across the cut at every byte offset: the result is
// valid UTF-8, within the budget, and keeps everything before the character.
func TestBytesNeverSplitsACharacter(t *testing.T) {
	const max = 40
	for _, ch := range straddlers {
		for lead := 1; lead < len(ch); lead++ {
			pad := strings.Repeat("a", max-lead)
			got := Bytes(pad+ch+"tail", max)
			if !utf8.ValidString(got) {
				t.Fatalf("%q lead %d: invalid UTF-8 % x", ch, lead, got)
			}
			if got != pad {
				t.Fatalf("%q lead %d: got %q, want the %d-byte prefix", ch, lead, got, len(pad))
			}
		}
		pad := strings.Repeat("a", max-len(ch))
		if got := Bytes(pad+ch+"tail", max); got != pad+ch {
			t.Fatalf("%q ending exactly at the cut: got %q, want it kept", ch, got)
		}
	}
}

func TestBytesAllHindi(t *testing.T) {
	s := strings.Repeat("बहुत अच्छा ", 50)
	for max := 0; max < 60; max++ {
		got := Bytes(s, max)
		if !utf8.ValidString(got) || len(got) > max || !strings.HasPrefix(s, got) {
			t.Fatalf("max %d: got %q (%d bytes)", max, got, len(got))
		}
		if max-len(got) >= utf8.UTFMax {
			t.Fatalf("max %d: cut %d bytes, more than one character", max, max-len(got))
		}
	}
}

func TestBytesASCIIUnchanged(t *testing.T) {
	s := "The quick brown fox jumps over the lazy dog"
	for max := 0; max <= len(s)+2; max++ {
		want := s
		if max < len(s) {
			want = s[:max]
		}
		if got := Bytes(s, max); got != want {
			t.Fatalf("max %d: got %q, want %q", max, got, want)
		}
	}
	if got := Bytes("abc", -1); got != "" {
		t.Fatalf("negative budget: got %q", got)
	}
}

func TestTrimPartial(t *testing.T) {
	rupee := []byte("₹")
	cases := []struct{ in, want string }{
		{"", ""},
		{"ab", "ab"},
		{"a₹", "a₹"},
		{"a" + string(rupee[:1]), "a"},
		{"a" + string(rupee[:2]), "a"},
		{"a😀"[:4], "a"},
		{"a\x80", "a\x80"}, // invalid before the cut: left for the caller's cleaning
	}
	for _, c := range cases {
		if got := string(TrimPartial([]byte(c.in))); got != c.want {
			t.Errorf("TrimPartial(% x) = % x, want % x", c.in, got, c.want)
		}
	}
}
