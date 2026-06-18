package reputation

import (
	"strings"
	"testing"
)

func TestRoute(t *testing.T) {
	cases := []struct {
		threshold, rating int
		want              string
	}{
		{4, 5, "google"},
		{4, 4, "google"},
		{4, 3, "feedback"},
		{4, 1, "feedback"},
		{5, 4, "feedback"}, // stricter threshold
		{1, 1, "google"},   // everyone to Google
		{0, 3, "feedback"}, // invalid threshold falls back to default (4)
		{9, 4, "google"},   // invalid threshold falls back to default (4)
	}
	for _, c := range cases {
		got := Config{InterceptThreshold: c.threshold}.Route(c.rating)
		if got != c.want {
			t.Errorf("threshold=%d rating=%d: got %q want %q", c.threshold, c.rating, got, c.want)
		}
	}
}

func TestManualWriteReviewURL(t *testing.T) {
	m := Manual{}
	// Pasted review link wins.
	got, err := m.WriteReviewURL(Config{ReviewURL: "https://g.page/shop/review", PlaceID: "ABC"})
	if err != nil || got != "https://g.page/shop/review" {
		t.Fatalf("pasted link: got %q err %v", got, err)
	}
	// Else derive from Place ID.
	got, err = m.WriteReviewURL(Config{PlaceID: "ChIJ_test 123"})
	if err != nil {
		t.Fatalf("place id: err %v", err)
	}
	if want := writeReviewBase + "ChIJ_test+123"; got != want {
		t.Errorf("place id url: got %q want %q", got, want)
	}
	// Neither → error (not connected).
	if _, err := m.WriteReviewURL(Config{}); err == nil {
		t.Error("expected error when neither review_url nor place_id set")
	}
	// Non-http link rejected.
	if _, err := m.WriteReviewURL(Config{ReviewURL: "javascript:alert(1)"}); err == nil {
		t.Error("expected error for non-http review link")
	}
}

func TestNormaliseClampsThreshold(t *testing.T) {
	in := ConfigInput{InterceptThreshold: 99}
	in.Normalise()
	if in.InterceptThreshold != DefaultThreshold {
		t.Errorf("threshold not clamped: %d", in.InterceptThreshold)
	}
	if in.Connector != "manual" {
		t.Errorf("connector default: %q", in.Connector)
	}
}

func TestCriteriaFor(t *testing.T) {
	cases := []struct {
		hint, mustContain string
	}{
		{"hair_salon", "stylist"},
		{"salon", "stylist"},
		{"lodging hotel", "room comfort and cleanliness"},
		{"restaurant", "dish"},
		{"cafe coffee shop", "dish"},
		{"doctor clinic", "quality of care"},
		{"clothing_store boutique", "product quality"},
		{"car_repair garage", "quality of the work"},
		{"something_unmapped xyz", "the service"}, // default set
	}
	for _, c := range cases {
		dims := criteriaFor(c.hint)
		if len(dims) < 3 {
			t.Errorf("%q: too few dims %v", c.hint, dims)
		}
		found := false
		for _, d := range dims {
			if strings.Contains(d, c.mustContain) {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: expected a dim containing %q, got %v", c.hint, c.mustContain, dims)
		}
	}
}

func TestFallbackReviewsTypeAware(t *testing.T) {
	// Product business → should not read like a "visited a place" review.
	prod := fallbackReviews("clothing_store boutique", "Indian Blocks Print", 6)
	if len(prod) != 6 {
		t.Fatalf("product fallback: got %d", len(prod))
	}
	joined := strings.ToLower(strings.Join(prod, " "))
	if !strings.Contains(joined, "indian blocks print") {
		t.Error("fallback should mention the business name")
	}
	// Artist/creative type resolves to its own set (was missing before).
	art := fallbackReviews("photographer", "Lens Studio", 3)
	if len(art) != 3 || !strings.Contains(strings.ToLower(strings.Join(art, " ")), "lens studio") {
		t.Errorf("creative fallback unexpected: %v", art)
	}
	// Blank name still produces usable reviews.
	if got := fallbackReviews("", "", 6); len(got) != 6 {
		t.Errorf("blank-name fallback: got %d", len(got))
	}
}

func TestSuggestFallback(t *testing.T) {
	// nil provider → deterministic fallback, 3 options, 0 tokens.
	out, tok := Suggest(nil, nil, SuggestParams{BusinessName: "Glow Salon", Category: "salon", Rating: 5, Highlights: []string{"Balayage", "Haircut"}}) //nolint:staticcheck // nil ctx ok in test
	if tok != 0 || len(out) != 6 {
		t.Fatalf("fallback: got %d options, %d tokens", len(out), tok)
	}
	for _, s := range out {
		if s == "" {
			t.Error("empty fallback suggestion")
		}
	}
}
