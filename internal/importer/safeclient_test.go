package importer

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// allowTestServer whitelists the httptest server's exact host:port at the dial
// layer (httptest listens on 127.0.0.1, which the client rightly blocks).
func allowTestServer(c *SafeClient, srv *httptest.Server) {
	u, _ := url.Parse(srv.URL)
	c.allowHosts = map[string]bool{u.Host: true}
}

// Every range the plan names (plus the extras the client blocks) must be
// disallowed; public addresses must pass. This is the table the dial-time
// Control hook enforces on every connection, redirects included.
func TestIsDisallowedIP(t *testing.T) {
	blocked := []string{
		"10.0.0.1", "10.255.255.254", // 10/8
		"172.16.0.1", "172.31.255.1", // 172.16/12
		"192.168.1.1",            // 192.168/16
		"127.0.0.1", "127.8.9.1", // 127/8
		"169.254.169.254", "169.254.0.1", // link-local incl. cloud metadata
		"0.0.0.0", "0.1.2.3", // unspecified / "this network"
		"100.64.0.1", "100.127.255.254", // CGNAT
		"192.0.0.5",  // IETF protocol assignments
		"198.18.0.1", // benchmarking
		"255.255.255.255",
		"224.0.0.1",          // multicast
		"::1",                // v6 loopback
		"fc00::1", "fdff::1", // unique local (fc00::/7)
		"fe80::1",         // v6 link-local
		"::",              // v6 unspecified
		"::ffff:10.0.0.1", // IPv4-mapped v6 must not dodge the v4 rules
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
	}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("bad test ip %q", s)
		}
		if !isDisallowedIP(ip) {
			t.Errorf("isDisallowedIP(%s) = false, want blocked", s)
		}
	}
	allowed := []string{"8.8.8.8", "142.250.183.14", "104.16.0.1", "2606:4700::6810:1", "23.227.38.65"}
	for _, s := range allowed {
		if isDisallowedIP(net.ParseIP(s)) {
			t.Errorf("isDisallowedIP(%s) = true, want allowed", s)
		}
	}
}

func TestValidateURL(t *testing.T) {
	bad := []string{
		"ftp://example.com/x",                      // scheme allowlist
		"file:///etc/passwd",                       // scheme allowlist
		"gopher://example.com",                     // scheme allowlist
		"http://user:pass@example.com/",            // credentials in URL
		"http://10.0.0.1/products.json",            // private IP literal
		"http://127.0.0.1:8080/",                   // loopback literal
		"http://[::1]/",                            // v6 loopback literal
		"http://169.254.169.254/latest/meta-data/", // metadata
		"http://0x7f000001",                        // hex IP literals don't parse as hostnames we allow to private (resolved at dial anyway)
	}
	for _, s := range bad {
		u, err := url.Parse(s)
		if err != nil {
			continue // unparseable is blocked upstream
		}
		if s == "http://0x7f000001" {
			// Not an IP literal to net.ParseIP — passes URL validation but the
			// dial Control blocks whatever it resolves to. Documented behavior.
			continue
		}
		if err := ValidateURL(u); err == nil {
			t.Errorf("ValidateURL(%s) accepted", s)
		}
	}
	for _, s := range []string{"https://www.allbirds.com", "http://shop.example.in/products.json?limit=1"} {
		u, _ := url.Parse(s)
		if err := ValidateURL(u); err != nil {
			t.Errorf("ValidateURL(%s) rejected: %v", s, err)
		}
	}
}

// The dial-time hook must refuse loopback even when the URL was shaped as a
// hostname (httptest gives us a real listener; without the allow-list the
// client must refuse to connect to it).
func TestSafeClientBlocksLoopbackDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("request reached the server — dial control did not block")
	}))
	defer srv.Close()

	c := NewSafeClient(1<<20, nil) // NO allowHosts
	_, _, _, err := c.Get(context.Background(), srv.URL, importerUA)
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("loopback dial not blocked: %v", err)
	}
}

// A redirect hop to a blocked address must fail EVEN when the first hop was
// allowed — per-hop enforcement (the SSRF classic: public host 302 → internal).
func TestSafeClientBlocksRedirectToInternal(t *testing.T) {
	hops := []string{
		"http://127.0.0.1:1/steal",           // loopback, different port — not in allowHosts
		"http://169.254.169.254/latest/meta", // metadata
		"http://10.0.0.8/admin",              // RFC1918
	}
	for _, target := range hops {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target, http.StatusFound)
		}))
		c := NewSafeClient(1<<20, nil)
		allowTestServer(c, srv) // ONLY the first hop is allowed
		_, _, _, err := c.Get(context.Background(), srv.URL, importerUA)
		srv.Close()
		if err == nil {
			t.Errorf("redirect to %s was followed", target)
		}
	}
}

// Redirect loops stop at maxRedirects.
func TestSafeClientMaxRedirects(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/again", http.StatusFound)
	}))
	defer srv.Close()
	c := NewSafeClient(1<<20, nil)
	allowTestServer(c, srv)
	_, _, _, err := c.Get(context.Background(), srv.URL, importerUA)
	if err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("redirect loop not stopped: %v", err)
	}
}

// A redirect hop carrying credentials is refused.
func TestSafeClientBlocksCredentialRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://user:pass@example.com/")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	c := NewSafeClient(1<<20, nil)
	allowTestServer(c, srv)
	_, _, _, err := c.Get(context.Background(), srv.URL, importerUA)
	if err == nil {
		t.Fatal("credentialed redirect was followed")
	}
}

// Oversized bodies are cut off at the cap — a hostile server can't OOM the job.
func TestSafeClientBodyCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		big := strings.Repeat("x", 2048)
		for i := 0; i < 64; i++ { // 128 KB total
			_, _ = w.Write([]byte(big))
		}
	}))
	defer srv.Close()
	c := NewSafeClient(64<<10, nil) // 64 KB cap
	allowTestServer(c, srv)
	_, _, _, err := c.Get(context.Background(), srv.URL, importerUA)
	if err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("oversized body not rejected: %v", err)
	}
}

// The shared job budget exhausts across requests.
func TestSafeClientJobBudget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("y", 1000)))
	}))
	defer srv.Close()
	budget := newByteBudget(1500) // fits one response, not two
	c := NewSafeClient(1<<20, budget)
	allowTestServer(c, srv)
	if _, _, _, err := c.Get(context.Background(), srv.URL, importerUA); err != nil {
		t.Fatalf("first request should pass: %v", err)
	}
	if _, _, _, err := c.Get(context.Background(), srv.URL, importerUA); err == nil {
		t.Fatal("second request should exhaust the budget")
	}
}

// The honest User-Agent goes out by default (research ToS note), and no auth
// headers ever leave the client.
func TestSafeClientHonestUA(t *testing.T) {
	var gotUA, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	c := NewSafeClient(1<<20, nil)
	allowTestServer(c, srv)
	if _, _, _, err := c.Get(context.Background(), srv.URL, importerUA); err != nil {
		t.Fatalf("get: %v", err)
	}
	if gotUA != importerUA {
		t.Errorf("UA = %q, want %q", gotUA, importerUA)
	}
	if gotAuth != "" {
		t.Errorf("Authorization header leaked: %q", gotAuth)
	}
}
