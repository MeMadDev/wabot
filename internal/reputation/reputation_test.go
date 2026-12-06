package reputation

import (
	"strings"
	"testing"
)

// The rating no longer gates the destination — routing by rating is illegal
// (review gating violates Google policy). The destination is the customer's
// explicit choice, validated to exactly one of the two allowed values.
func TestValidRoute(t *testing.T) {
	for _, s := range []string{RouteGoogle, RouteFeedback} {
		if !ValidRoute(s) {
			t.Errorf("ValidRoute(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "GOOGLE", "private", "5", "yelp", "google "} {
		if ValidRoute(s) {
			t.Errorf("ValidRoute(%q) = true, want false", s)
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

// The legacy intercept_threshold knob is no longer part of ConfigInput (routing by
// rating is illegal), so Normalise must not require or default it. It still fills the
// connector + language defaults.
func TestNormaliseDefaults(t *testing.T) {
	in := ConfigInput{}
	in.Normalise()
	if in.Connector != "manual" {
		t.Errorf("connector default: %q", in.Connector)
	}
	if in.Language != "English" {
		t.Errorf("language default: %q", in.Language)
	}
}

// A rating of 0 means "no stars given" (private feedback with no star tap) and must
// be PRESERVED by Normalise, never forced up to 1 (that fabricates a rating).
func TestResponseNormalisePreservesZeroRating(t *testing.T) {
	r := Response{Rating: 0, Route: RouteFeedback, Feedback: "Nobody replied to me."}
	r.Normalise()
	if r.Rating != 0 {
		t.Errorf("rating 0 not preserved: got %d", r.Rating)
	}
	// Out-of-range still clamps down.
	over := Response{Rating: 9}
	over.Normalise()
	if over.Rating != 5 {
		t.Errorf("rating >5 not clamped: got %d", over.Rating)
	}
	neg := Response{Rating: -3}
	neg.Normalise()
	if neg.Rating != 0 {
		t.Errorf("negative rating not clamped to 0: got %d", neg.Rating)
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
	// nil provider → deterministic fallback, 6 options, 0 tokens.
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

// A low rating must produce HONEST, critical fallback drafts — never glowing ones.
// This is the anti-deception guarantee for the offline safety net.
func TestFallbackReviewsHonestByRating(t *testing.T) {
	glowing := []string{"highly recommend", "brilliant", "couldn't be happier", "great quality", "loved"}
	low := fallbackReviewsForRating("clothing_store boutique", "Indian Blocks Print", 2, 6)
	if len(low) == 0 {
		t.Fatal("no low-rating fallback produced")
	}
	joined := strings.ToLower(strings.Join(low, " "))
	for _, m := range glowing {
		if strings.Contains(joined, m) {
			t.Errorf("2-star fallback must not read glowing, found %q in %v", m, low)
		}
	}
	if !strings.Contains(joined, "disappointed") && !strings.Contains(joined, "wouldn't") &&
		!strings.Contains(joined, "fell short") && !strings.Contains(joined, "not impressed") {
		t.Errorf("2-star fallback should read critical: %v", low)
	}
	// A middling 3 reads mixed, not scathing and not glowing.
	mid := fallbackReviewsForRating("", "Some Cafe", 3, 6)
	if len(mid) == 0 || !strings.Contains(strings.ToLower(strings.Join(mid, " ")), "okay") &&
		!strings.Contains(strings.ToLower(strings.Join(mid, " ")), "mixed") {
		t.Errorf("3-star fallback should read mixed: %v", mid)
	}
	// A high rating stays positive + type-aware.
	if high := fallbackReviewsForRating("clothing_store boutique", "Indian Blocks Print", 5, 6); len(high) != 6 {
		t.Fatalf("high-rating fallback: got %d", len(high))
	}
}

func TestValidRating(t *testing.T) {
	for n := 0; n <= MaxRating; n++ {
		if !ValidRating(n) {
			t.Errorf("ValidRating(%d) = false, want true", n)
		}
	}
	for _, n := range []int{-1, 6, 99} {
		if ValidRating(n) {
			t.Errorf("ValidRating(%d) = true, want false", n)
		}
	}
}

// No star given (rating 0) drafts in a neutral, mixed tone — never a glowing one.
func TestSuggestZeroRatingNeutral(t *testing.T) {
	out, _ := Suggest(nil, nil, SuggestParams{BusinessName: "Some Cafe", Rating: 0}) //nolint:staticcheck // nil ctx ok in test
	want := fallbackReviewsForRating("", "Some Cafe", neutralRating, wantOptions)
	if strings.Join(out, "|") != strings.Join(want, "|") {
		t.Errorf("rating 0 drafts = %v, want the neutral (%d★) set %v", out, neutralRating, want)
	}
}
