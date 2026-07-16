package obs

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

// capStore collects flushed outbound rows and signals on the first batch.
type capStore struct{ out chan []OutboundLog }

func (c *capStore) InsertRequestLogs(context.Context, []RequestLog) error   { return nil }
func (c *capStore) InsertAICallLogs(context.Context, []AICallLog) error     { return nil }
func (c *capStore) InsertOutboundLogs(_ context.Context, r []OutboundLog) error {
	c.out <- r
	return nil
}

// stubBase forwards nothing — returns a canned JSON response.
type stubBase struct{}

func (stubBase) RoundTrip(req *http.Request) (*http.Response, error) {
	// Drain the (possibly re-buffered) request body so nothing leaks resources.
	if req.Body != nil {
		_, _ = io.Copy(io.Discard, req.Body)
	}
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"reply":"secret-data"}`)),
	}, nil
}

func doReq(t *testing.T, rt *RoundTripper, ctx context.Context) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://generativelanguage.googleapis.com/v1beta/models/x:generateContent",
		strings.NewReader(`{"image":"BASE64-PHOTO-BYTES","price":"₹249"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	// Caller can still read the (restored) response body.
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}

// TestRoundTripBodyCaptureSuppression proves WithoutBodyCapture stops BOTH the
// request and response bodies from being stored — the invariant the catalogue
// scan relies on so base64 photos + extracted prices never reach outbound_logs.
func TestRoundTripBodyCaptureSuppression(t *testing.T) {
	store := &capStore{out: make(chan []OutboundLog, 4)}
	w := NewWriter(store, slog.New(slog.NewTextHandler(io.Discard, nil)), 8)
	rt := NewRoundTripper(stubBase{}, w, true) // captureBodies ON

	// (1) Normal call — bodies ARE captured.
	doReq(t, rt, context.Background())
	rows := waitRows(t, store)
	if rows[0].ReqBody == "" || rows[0].RespBody == "" {
		t.Fatalf("normal call should capture bodies, got req=%q resp=%q", rows[0].ReqBody, rows[0].RespBody)
	}

	// (2) Suppressed call — NEITHER body is stored.
	doReq(t, rt, WithoutBodyCapture(context.Background()))
	rows = waitRows(t, store)
	if rows[0].ReqBody != "" || rows[0].RespBody != "" {
		t.Fatalf("suppressed call must store no bodies, got req=%q resp=%q", rows[0].ReqBody, rows[0].RespBody)
	}
}

func waitRows(t *testing.T, s *capStore) []OutboundLog {
	t.Helper()
	select {
	case r := <-s.out:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("outbound row never flushed")
		return nil
	}
}
