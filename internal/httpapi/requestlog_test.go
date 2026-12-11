package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/obs"
)

// The handler must read the whole body even past the 1 MB the old capture read.
func TestCaptureBodyPassesFullBodyThrough(t *testing.T) {
	big := bytes.Repeat([]byte("a"), (1<<20)+12345)
	r := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(big))
	r.Header.Set("Content-Type", "application/json")

	logged := captureBody(r)
	if len(logged) != obs.BodyCap {
		t.Errorf("logged %d bytes, want the %d-byte cap", len(logged), obs.BodyCap)
	}
	got, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, big) {
		t.Fatalf("handler read %d bytes, want %d", len(got), len(big))
	}
	if err := r.Body.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

type reqLogStore struct {
	mu   sync.Mutex
	rows []obs.RequestLog
}

func (s *reqLogStore) InsertRequestLogs(_ context.Context, r []obs.RequestLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows = append(s.rows, r...)
	return nil
}
func (s *reqLogStore) InsertOutboundLogs(context.Context, []obs.OutboundLog) error { return nil }
func (s *reqLogStore) InsertAICallLogs(context.Context, []obs.AICallLog) error     { return nil }

// Log-viewer and admin-users bodies are never stored; other routes still are.
func TestLogInboundSkipsSensitiveAdminBodies(t *testing.T) {
	store := &reqLogStore{}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{obslog: obs.NewWriter(store, quiet, 16), captureBodies: true, log: quiet}
	h := s.obsAPI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"email":"owner@example.com"}`))
	}))
	for _, p := range []string{"/api/admin/logs/requests", "/api/admin/users", "/api/admin/workspaces"} {
		r := httptest.NewRequest(http.MethodPost, p, bytes.NewReader([]byte(`{"q":"x"}`)))
		h.ServeHTTP(httptest.NewRecorder(), r)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		store.mu.Lock()
		n := len(store.rows)
		store.mu.Unlock()
		if n == 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(store.rows))
	}
	for _, row := range store.rows {
		stored := row.Body != "" || row.RespBody != ""
		if want := !noBodyCapturePath(row.Path); stored != want {
			t.Errorf("%s: bodies stored = %v, want %v", row.Path, stored, want)
		}
	}
}

// M2 / m1: push subscriptions and bell contents are never stored in the
// request log, owner or admin side; an ordinary route still is.
func TestLogInboundSkipsNotificationBodies(t *testing.T) {
	store := &reqLogStore{}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{obslog: obs.NewWriter(store, quiet, 16), captureBodies: true, log: quiet}
	h := s.obsAPI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"title":"New order from Riya","body":"2 red kurtas"}`))
	}))
	sub := `{"endpoint":"https://fcm.googleapis.com/fcm/send/SECRET-EP","keys":{"p256dh":"BPUB","auth":"AUTH"}}`
	skipped := []string{
		"/api/notifications", "/api/notifications/devices", "/api/notifications/settings",
		"/api/admin/workspaces/3f1c/notifications", "/api/admin/workspaces/3f1c/notifications/test",
		"/api/admin/workspaces/3f1c/notifications/devices",
	}
	kept := []string{"/api/bots", "/api/admin/workspaces/3f1c", "/api/admin/workspaces/3f1c/notificationsx"}
	for _, p := range append(append([]string{}, skipped...), kept...) {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, p, strings.NewReader(sub)))
	}
	total := len(skipped) + len(kept)
	deadline := time.Now().Add(5 * time.Second)
	for {
		store.mu.Lock()
		n := len(store.rows)
		store.mu.Unlock()
		if n == total || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.rows) != total {
		t.Fatalf("rows = %d, want %d", len(store.rows), total)
	}
	stored := map[string]bool{}
	for _, row := range store.rows {
		stored[row.Path] = row.Body != "" || row.RespBody != ""
		// Belt and braces: where a body is stored, the redactor drops the subscription.
		if strings.Contains(row.Body, "SECRET-EP") || strings.Contains(row.Body, "BPUB") {
			t.Errorf("%s: subscription stored: %s", row.Path, row.Body)
		}
	}
	for _, p := range skipped {
		if stored[p] {
			t.Errorf("%s: body stored", p)
		}
	}
	for _, p := range kept[:2] {
		if !stored[p] {
			t.Errorf("%s: body not stored (capture must stay on elsewhere)", p)
		}
	}
}
