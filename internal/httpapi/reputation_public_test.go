package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/reputation"
)

// repTestStore satisfies bot.Store (via fakeStore) AND reputation.Store, so the
// public Reviews handlers can run end-to-end. It records the last response created
// so a test can assert what was persisted (e.g. a rating-0 private feedback).
type repTestStore struct {
	*fakeStore
	cfg      reputation.Config
	lastResp *reputation.Response
}

func (s *repTestStore) GetReputationConfig(string) (reputation.Config, error) { return s.cfg, nil }
func (s *repTestStore) SaveReputationConfig(string, reputation.ConfigInput) error {
	return nil
}
func (s *repTestStore) IncrementReputationScans(string) error { return nil }
func (s *repTestStore) CreateReputationResponse(_ string, r reputation.Response) (reputation.Response, error) {
	r.Normalise()
	r.ID = "resp1"
	s.lastResp = &r
	return r, nil
}
func (s *repTestStore) ListReputationResponses(string, string, int) ([]reputation.Response, error) {
	return nil, nil
}
func (s *repTestStore) AggregateReputation(string) (reputation.Aggregate, error) {
	return reputation.Aggregate{}, nil
}
func (s *repTestStore) SetReputationApproved(string, string, bool) error { return nil }
func (s *repTestStore) SetReputationHandled(string, string, bool) error  { return nil }
func (s *repTestStore) ApprovedReviews(string, int) ([]reputation.Response, error) {
	return nil, nil
}

func repServer(cfg reputation.Config) (*Server, *repTestStore) {
	st := &repTestStore{fakeStore: &fakeStore{}, cfg: cfg}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// No Places key → the suggest path stays offline; nil provider → deterministic
	// fallback drafts (0 tokens). Exactly the public flow minus the paid calls.
	return &Server{store: st, places: reputation.NewPlaces("", log), log: log}, st
}

func enabledCfg() reputation.Config {
	return reputation.Config{
		Connector: "manual", ReviewURL: "https://g.page/shop/review",
		BusinessName: "Sharma Salon", Category: "Beauty salon", Enabled: true, Language: "English",
	}
}

// COMPLIANCE: a private-feedback submission with NO star rating must be accepted and
// persisted (rating 0), never 400'd — an unhappy customer must be able to reach the
// owner without picking stars.
func TestPublicReviewSubmit_FeedbackNoRatingAccepted(t *testing.T) {
	s, st := repServer(enabledCfg())
	w := httptest.NewRecorder()
	body := `{"intent":"feedback","feedback":"The stylist was rude and nobody apologised."}`
	s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", body))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (feedback must not be rejected for a missing star)", w.Code)
	}
	if st.lastResp == nil {
		t.Fatal("feedback was not persisted — it was silently dropped")
	}
	if st.lastResp.Rating != 0 {
		t.Errorf("stored rating = %d, want 0 (no stars given)", st.lastResp.Rating)
	}
	if st.lastResp.Route != reputation.RouteFeedback || st.lastResp.Feedback == "" {
		t.Errorf("stored response = %+v, want the feedback text on the feedback route", *st.lastResp)
	}
}

// Feedback with neither a rating nor a message has no usable content → 400.
func TestPublicReviewSubmit_FeedbackEmptyRejected(t *testing.T) {
	s, st := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{"intent":"feedback"}`))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (no rating AND no message)", w.Code)
	}
	if st.lastResp != nil {
		t.Error("empty feedback should not persist anything")
	}
}

// The Google path still requires a star (that's what gets posted to Google).
func TestPublicReviewSubmit_GoogleNeedsRating(t *testing.T) {
	s, _ := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{"intent":"google","text":"Loved it"}`))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (Google review needs a star rating)", w.Code)
	}
}

// A normal happy Google submission (rating + text) succeeds and returns the deep link.
func TestPublicReviewSubmit_GoogleHappyPath(t *testing.T) {
	s, st := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{"intent":"google","rating":5,"text":"Great cut"}`))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got map[string]any
	_ = json.NewDecoder(w.Body).Decode(&got)
	if got["review_url"] != "https://g.page/shop/review" {
		t.Errorf("review_url = %v, want the deep link", got["review_url"])
	}
	if st.lastResp == nil || st.lastResp.Rating != 5 {
		t.Errorf("stored response = %+v, want a 5-star google response", st.lastResp)
	}
}

// The suggest path must NOT 400 on a missing/zero rating — the customer may open the
// Google path before tapping a star; it drafts in a neutral tone instead.
func TestPublicReviewSuggest_ZeroRatingOK(t *testing.T) {
	s, _ := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewSuggest(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{}`))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (rating 0/absent must not 400)", w.Code)
	}
	var got struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Suggestions) == 0 {
		t.Error("expected fallback suggestions for a rating-0 request")
	}
}

// An out-of-range rating (>5) is still rejected on both paths.
func TestPublicReviewSuggest_OutOfRangeRejected(t *testing.T) {
	s, _ := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewSuggest(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{"rating":9}`))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for rating 9", w.Code)
	}
}

// ANTI-GATING: a 1-star customer who chooses Google gets the same deep link as a
// 5-star one, and low ratings still get (honest) drafts.
func TestPublicReview_LowRatingNotGated(t *testing.T) {
	s, st := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{"intent":"google","rating":1,"text":"Waited an hour"}`))
	if w.Code != http.StatusOK {
		t.Fatalf("submit status = %d, want 200 (a low rating must reach Google)", w.Code)
	}
	var got map[string]any
	_ = json.NewDecoder(w.Body).Decode(&got)
	if got["route"] != reputation.RouteGoogle || got["review_url"] != "https://g.page/shop/review" {
		t.Errorf("response = %v, want the google route + deep link", got)
	}
	if st.lastResp == nil || st.lastResp.Route != reputation.RouteGoogle {
		t.Errorf("stored = %+v, want route google", st.lastResp)
	}

	w = httptest.NewRecorder()
	s.publicReviewSuggest(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", `{"rating":2}`))
	if w.Code != http.StatusOK {
		t.Fatalf("suggest status = %d, want 200 for a 2-star rating", w.Code)
	}
}

// The destination must be one of the two explicit intents — missing/unknown is 400,
// never silently inferred from the rating.
func TestPublicReviewSubmit_IntentRequired(t *testing.T) {
	for _, body := range []string{`{"rating":5,"text":"x"}`, `{"intent":"yelp","rating":5}`} {
		s, st := repServer(enabledCfg())
		w := httptest.NewRecorder()
		s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", body))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", body, w.Code)
		}
		if st.lastResp != nil {
			t.Errorf("%s: persisted a response without a valid intent", body)
		}
	}
}

// The public landing exposes exactly its four fields — never the legacy gating
// threshold or any internal flag.
func TestPublicReviewLanding_Fields(t *testing.T) {
	s, _ := repServer(enabledCfg())
	w := httptest.NewRecorder()
	s.publicReviewLanding(w, reqWithParams("GET", map[string]string{"id": "wsA"}, "", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got map[string]any
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := map[string]bool{"business_name": true, "category": true, "review_url": true, "enabled": true}
	for k := range got {
		if !want[k] {
			t.Errorf("landing exposes unexpected key %q", k)
		}
	}
	if len(got) != len(want) {
		t.Errorf("landing keys = %v, want %v", got, want)
	}
}

// Malformed or oversized bodies get a generic 400 — the raw decoder error is never
// echoed to an unauthenticated caller.
func TestPublicReview_BadBodyGeneric(t *testing.T) {
	big := `{"intent":"feedback","feedback":"` + strings.Repeat("x", maxPublicReviewBody) + `"}`
	for name, body := range map[string]string{"malformed": `{"rating":`, "oversized": big} {
		s, st := repServer(enabledCfg())
		w := httptest.NewRecorder()
		s.publicReviewSubmit(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", body))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s submit: status = %d, want 400", name, w.Code)
		}
		if !strings.Contains(w.Body.String(), errInvalidRequest.Error()) {
			t.Errorf("%s submit: body = %s, want the generic error", name, w.Body.String())
		}
		if st.lastResp != nil {
			t.Errorf("%s submit: persisted a response", name)
		}
		w = httptest.NewRecorder()
		s.publicReviewSuggest(w, reqWithParams("POST", map[string]string{"id": "wsA"}, "", body))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), errInvalidRequest.Error()) {
			t.Errorf("%s suggest: status = %d body = %s, want generic 400", name, w.Code, w.Body.String())
		}
	}
}
