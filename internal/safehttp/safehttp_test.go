package safehttp

import (
	"net"
	"strings"
	"testing"
)

func TestIsBlockedIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		// Blocked ranges.
		{"127.0.0.1", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true}, // AWS/GCP cloud metadata
		{"0.0.0.0", true},
		{"224.0.0.1", true}, // multicast
		{"::1", true},       // IPv6 loopback
		{"fc00::1", true},   // IPv6 ULA
		{"fe80::1", true},   // IPv6 link-local
		{"::ffff:127.0.0.1", true}, // IPv4-mapped loopback

		// CGNAT / RFC 6598 (FIX 2) — incl. Alibaba Cloud metadata.
		{"100.64.0.0", true},
		{"100.100.100.200", true}, // Alibaba Cloud metadata
		{"100.127.255.255", true},

		// Public addresses stay allowed (100.63/100.128 are outside 100.64/10).
		{"93.184.216.34", false},
		{"8.8.8.8", false},
		{"100.63.255.255", false},
		{"100.128.0.0", false},
		{"2606:2800:220:1::1", false},
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("bad test IP %q", c.ip)
		}
		if got := IsBlockedIP(ip); got != c.want {
			t.Errorf("IsBlockedIP(%s) = %v, want %v", c.ip, got, c.want)
		}
	}
	if !IsBlockedIP(nil) {
		t.Error("IsBlockedIP(nil) = false, want true")
	}
}

func TestReadAtMost(t *testing.T) {
	data, exceeded, err := ReadAtMost(strings.NewReader("hello"), 10)
	if err != nil || exceeded || string(data) != "hello" {
		t.Fatalf("under cap: got %q exceeded=%v err=%v", data, exceeded, err)
	}
	data, exceeded, err = ReadAtMost(strings.NewReader("hello world"), 5)
	if err != nil || !exceeded || string(data) != "hello" {
		t.Fatalf("over cap: got %q exceeded=%v err=%v", data, exceeded, err)
	}
}
