package obs

import (
	"context"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// multibyte characters the logs carry most: rupee, em dash, Devanagari, a
// two-byte Latin letter and a four-byte emoji.
var straddlers = []string{"₹", "—", "न", "é", "😀"}

// TestCapBodyCutsOnRuneBoundary puts each character across the cap at every
// byte offset: the stored copy must stay valid UTF-8, within the cap, and keep
// every character that fits whole.
func TestCapBodyCutsOnRuneBoundary(t *testing.T) {
	for _, ch := range straddlers {
		for lead := 1; lead < len(ch); lead++ {
			pad := strings.Repeat("a", BodyCap-lead)
			body := pad + ch + strings.Repeat(ch, 50)
			got := CapBody([]byte(body))
			if !utf8.ValidString(got) {
				t.Fatalf("%q lead %d: stored body is not valid UTF-8 (tail % x)", ch, lead, got[len(got)-4:])
			}
			if len(got) > BodyCap {
				t.Fatalf("%q lead %d: %d bytes, over the %d cap", ch, lead, len(got), BodyCap)
			}
			if got != pad {
				t.Fatalf("%q lead %d: got %d bytes, want the %d-byte prefix before the cut character", ch, lead, len(got), len(pad))
			}
		}
		// A character ending exactly at the cap is kept.
		pad := strings.Repeat("a", BodyCap-len(ch))
		if got := CapBody([]byte(pad + ch + "tail")); got != pad+ch {
			t.Fatalf("%q ending at the cap: got %d bytes, want %d", ch, len(got), BodyCap)
		}
	}
	// Devanagari text all the way through: the cut still lands on a boundary.
	hindi := strings.Repeat("नमस्ते ₹२४९ — ", 2000)
	got := CapBody([]byte(hindi))
	if !utf8.ValidString(got) || len(got) > BodyCap || len(got) < BodyCap-utf8.UTFMax+1 {
		t.Fatalf("Devanagari body: valid=%v len=%d", utf8.ValidString(got), len(got))
	}
	if !strings.HasPrefix(hindi, got) {
		t.Fatal("Devanagari body: stored copy is not a prefix of the body")
	}
}

// TestCapBodyExactCapEndingMidRune: captureBody (internal/httpapi) hands in
// exactly BodyCap bytes, so the half character sits at the very end of the input.
func TestCapBodyExactCapEndingMidRune(t *testing.T) {
	for _, ch := range straddlers {
		for lead := 1; lead < len(ch); lead++ {
			pad := strings.Repeat("a", BodyCap-lead)
			in := []byte(pad + ch[:lead])
			if len(in) != BodyCap {
				t.Fatalf("fixture is %d bytes", len(in))
			}
			if got := CapBody(in); got != pad {
				t.Fatalf("%q lead %d: got %d bytes ending % x, want the %d-byte prefix", ch, lead, len(got), got[len(got)-2:], len(pad))
			}
		}
	}
	if got := CapBody(nil); got != "" {
		t.Fatalf("empty body: %q", got)
	}
}

// TestStorableText: bytes Postgres rejects (invalid UTF-8, NUL) are replaced or
// dropped, valid text is untouched, and the result is never longer.
func TestStorableText(t *testing.T) {
	cases := map[string]string{
		"₹249 — नमस्ते":       "₹249 — नमस्ते",
		"ok \x00 bad":         "ok  bad",
		"bad \xe2\x82 end":    "bad ? end",
		"\xff\xfe\xfd tail":   "? tail",
		"graph said \xe2\x82": "graph said ?",
	}
	for in, want := range cases {
		got := storableText(in)
		if got != want || len(got) > len(in) {
			t.Errorf("storableText(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCapWriterDropsCutRune: a response teed in chunks that split a character at
// the cap is stored without the half character.
func TestCapWriterDropsCutRune(t *testing.T) {
	for _, ch := range straddlers {
		for lead := 1; lead < len(ch); lead++ {
			var c CapWriter
			pad := strings.Repeat("a", BodyCap-lead)
			_, _ = c.Write([]byte(pad))
			_, _ = c.Write([]byte(ch[:2]))
			_, _ = c.Write([]byte(ch[2:] + "more text"))
			if got := c.String(); got != pad {
				t.Fatalf("%q lead %d: got %d bytes (valid=%v), want %d", ch, lead, len(got), utf8.ValidString(got), len(pad))
			}
		}
	}
	var c CapWriter
	_, _ = c.Write([]byte("short ₹249"))
	if got := c.String(); got != "short ₹249" {
		t.Fatalf("short body changed: %q", got)
	}
}

// bad is a client-controlled value Postgres rejects: a cut "₹" and a NUL.
const bad = "ab\xe2\x82\x00"

// fillStrings sets every string field of the struct *p to v.
func fillStrings(p any, v string) {
	e := reflect.ValueOf(p).Elem()
	for i := 0; i < e.NumField(); i++ {
		if e.Field(i).Kind() == reflect.String {
			e.Field(i).SetString(v)
		}
	}
}

// unstorable lists the string fields of *p that Postgres would reject.
func unstorable(p any) []string {
	e := reflect.ValueOf(p).Elem()
	var out []string
	for i := 0; i < e.NumField(); i++ {
		if f := e.Field(i); f.Kind() == reflect.String && (!utf8.ValidString(f.String()) || strings.ContainsRune(f.String(), 0)) {
			out = append(out, e.Type().Field(i).Name)
		}
	}
	return out
}

// TestCleanCoversEveryStringColumn: clean() leaves no string field of any log
// type unstorable, including fields added later.
func TestCleanCoversEveryStringColumn(t *testing.T) {
	var r RequestLog
	var o OutboundLog
	var a AICallLog
	fillStrings(&r, bad)
	fillStrings(&o, bad)
	fillStrings(&a, bad)
	r.clean()
	o.clean()
	a.clean()
	for name, p := range map[string]any{"RequestLog": &r, "OutboundLog": &o, "AICallLog": &a} {
		if left := unstorable(p); len(left) > 0 {
			t.Errorf("%s.clean() left %v unstorable", name, left)
		}
	}
}

// allStore collects one flushed batch of each stream.
type allStore struct {
	reqs chan []RequestLog
	outs chan []OutboundLog
	ais  chan []AICallLog
}

func (s *allStore) InsertRequestLogs(_ context.Context, r []RequestLog) error {
	s.reqs <- r
	return nil
}
func (s *allStore) InsertOutboundLogs(_ context.Context, r []OutboundLog) error {
	s.outs <- r
	return nil
}
func (s *allStore) InsertAICallLogs(_ context.Context, r []AICallLog) error {
	s.ais <- r
	return nil
}

// TestWriterCleansRowsBeforeFlush: a bad X-Request-Id / X-Forwarded-For (and a
// provider error cut by bytes) on all three log types is cleaned before the
// batch insert, and the readable part is kept.
func TestWriterCleansRowsBeforeFlush(t *testing.T) {
	store := &allStore{reqs: make(chan []RequestLog, 1), outs: make(chan []OutboundLog, 1), ais: make(chan []AICallLog, 1)}
	w := NewWriter(store, slog.New(slog.NewTextHandler(io.Discard, nil)), 8)
	w.WriteRequest(RequestLog{RequestID: bad, IP: "1.2.3.4\xff", Body: "₹\x00", Path: "/x\xff"})
	w.WriteOutbound(OutboundLog{RequestID: bad, Error: "graph said \xe2\x82", ReqBody: "₹\x00", Path: "/x\xff"})
	w.WriteAI(AICallLog{RequestID: bad, Error: "gemini \xe2\x82"})

	timeout := time.After(3 * time.Second)
	var r RequestLog
	var o OutboundLog
	var a AICallLog
	for got := 0; got < 3; got++ {
		select {
		case rows := <-store.reqs:
			r = rows[0]
		case rows := <-store.outs:
			o = rows[0]
		case rows := <-store.ais:
			a = rows[0]
		case <-timeout:
			t.Fatal("not all three streams flushed")
		}
	}
	checks := []struct{ name, got, want string }{
		{"request id", r.RequestID, "ab?"},
		{"request ip", r.IP, "1.2.3.4?"},
		{"request body", r.Body, "₹"},
		{"request path", r.Path, "/x?"},
		{"outbound id", o.RequestID, "ab?"},
		{"outbound error", o.Error, "graph said ?"},
		{"outbound body", o.ReqBody, "₹"},
		{"outbound path", o.Path, "/x?"},
		{"ai id", a.RequestID, "ab?"},
		{"ai error", a.Error, "gemini ?"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

// TestCapBodyStorableInPostgres runs the real failure: Postgres rejected a body
// cut inside "₹" ("invalid byte sequence for encoding UTF8: 0xe2"), and a bad
// X-Request-Id the same way. Needs DATABASE_URL on a disposable test database.
func TestCapBodyStorableInPostgres(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `create temp table capbody_probe (body text)`); err != nil {
		t.Fatal(err)
	}
	body := []byte(strings.Repeat("a", BodyCap-1) + "₹249")

	if _, err := conn.Exec(ctx, `insert into capbody_probe values ($1)`, string(body[:BodyCap])); err == nil ||
		!strings.Contains(err.Error(), "0xe2") {
		t.Fatalf("a byte cut should be rejected by Postgres, got %v", err)
	}
	if _, err := conn.Exec(ctx, `insert into capbody_probe values ($1)`, CapBody(body)); err != nil {
		t.Fatalf("CapBody output rejected: %v", err)
	}
	r := RequestLog{RequestID: bad, IP: bad}
	r.clean()
	if _, err := conn.Exec(ctx, `insert into capbody_probe values ($1), ($2)`, r.RequestID, r.IP); err != nil {
		t.Fatalf("cleaned request id rejected: %v", err)
	}
}
