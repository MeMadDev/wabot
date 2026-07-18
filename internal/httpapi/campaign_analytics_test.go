package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/marketing"
)

// analyticsTestStore satisfies bot.Store (via fakeStore) AND marketing.CampaignStore
// (via fakeCampaignStore) so the Server's type-asserts resolve like Postgres mode.
type analyticsTestStore struct {
	*fakeStore
	*fakeCampaignStore
}

func analyticsServer(cs *fakeCampaignStore) *Server {
	return &Server{
		store: &analyticsTestStore{fakeStore: &fakeStore{}, fakeCampaignStore: cs},
		log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// TestCampaignAnalytics exercises the frozen response shape, the tracked-from
// switch, foreign-campaign 404 (counts never queried), and file-mode 503.
func TestCampaignAnalytics(t *testing.T) {
	seed := func(created string) *fakeCampaignStore {
		cs := newFakeCampaignStore()
		cs.campaigns["c1"] = &marketing.Campaign{
			ID: "c1", WorkspaceID: "wsA", Status: marketing.CampaignDone,
			TotalCount: 120, SentCount: 118, DeliveredCount: 110, ReadCount: 74, FailedCount: 2,
			CreatedAt: created,
		}
		cs.replied, cs.leads = 19, 7
		return cs
	}

	decode := func(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v (body %s)", err, w.Body.String())
		}
		return got
	}

	t.Run("fully tracked campaign returns the frozen shape with null tracked-from", func(t *testing.T) {
		cs := seed("2026-07-19T10:00:00Z") // created AFTER attributionSince
		w := httptest.NewRecorder()
		analyticsServer(cs).campaignAnalytics(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("got %d, want 200 (body %s)", w.Code, w.Body.String())
		}
		got := decode(t, w)
		want := map[string]float64{"total": 120, "sent": 118, "delivered": 110, "read": 74, "failed": 2, "replied": 19, "leads": 7}
		for k, v := range want {
			if got[k] != any(v) {
				t.Errorf("%s = %v, want %v", k, got[k], v)
			}
		}
		tf, present := got["replies_tracked_from"]
		if !present || tf != nil {
			t.Errorf("replies_tracked_from = %v (present=%v), want an explicit null", tf, present)
		}
	})

	t.Run("pre-attribution campaign surfaces replies_tracked_from", func(t *testing.T) {
		cs := seed("2026-07-01T00:00:00Z") // created BEFORE attributionSince
		w := httptest.NewRecorder()
		analyticsServer(cs).campaignAnalytics(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", w.Code)
		}
		want := attributionSince.Format(time.RFC3339) // "2026-07-18T00:00:00Z"
		if got := decode(t, w)["replies_tracked_from"]; got != want {
			t.Errorf("replies_tracked_from = %v, want %q", got, want)
		}
	})

	t.Run("foreign campaign is 404 and the counts are never queried", func(t *testing.T) {
		cs := seed("2026-07-19T10:00:00Z")
		w := httptest.NewRecorder()
		analyticsServer(cs).campaignAnalytics(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsB", ""))
		if w.Code != http.StatusNotFound {
			t.Errorf("got %d, want 404", w.Code)
		}
		if cs.attribCalls != 0 {
			t.Errorf("CampaignAttributionCounts called %d times cross-workspace, want 0", cs.attribCalls)
		}
	})

	t.Run("file mode is 503 like the sibling campaign endpoints", func(t *testing.T) {
		w := httptest.NewRecorder()
		quietServer(&fakeStore{}).campaignAnalytics(w, reqWithParams("GET", map[string]string{"id": "c1"}, "wsA", ""))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("got %d, want 503", w.Code)
		}
	})
}
