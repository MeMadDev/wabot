package bot

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/obs"
)

// whatsapp_errors counts failed WhatsApp calls of the last 24 h only;
// outbound_errors keeps counting every provider over the requested window.
func TestLogStatsWhatsAppErrors(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	const window = 48
	before, err := s.LogStats(ctx, window)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rows := []obs.OutboundLog{
		{TS: now, Provider: "whatsapp", Status: 500},
		{TS: now, Provider: "whatsapp", Status: 0, Error: "timeout"},
		{TS: now, Provider: "whatsapp", Status: 200},
		{TS: now, Provider: "gemini", Status: 503},
		{TS: now, Provider: "razorpay", Status: 400},
		{TS: now.Add(-30 * time.Hour), Provider: "whatsapp", Status: 500},
	}
	if err := s.InsertOutboundLogs(ctx, rows); err != nil {
		t.Fatal(err)
	}
	after, err := s.LogStats(ctx, window)
	if err != nil {
		t.Fatal(err)
	}
	if d := after.WhatsAppErr - before.WhatsAppErr; d != 2 {
		t.Errorf("whatsapp_errors grew by %d, want 2 (WhatsApp failures in the last 24 h only)", d)
	}
	if d := after.OutboundErr - before.OutboundErr; d != 5 {
		t.Errorf("outbound_errors grew by %d, want 5 (every provider, 48 h window)", d)
	}
	if d := after.Outbound - before.Outbound; d != len(rows) {
		t.Errorf("outbound grew by %d, want %d", d, len(rows))
	}
}
