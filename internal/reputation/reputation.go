// Package reputation is the Reviews pillar: it turns happy customers into Google
// reviews via a QR. A customer scans the QR, lands on a branded page, taps a star
// rating, and is either routed to Google (high stars, AI-drafted text) or into a
// private feedback channel that reaches the merchant in the CRM (low stars).
//
// It is a leaf package (like internal/website and internal/payment): it imports
// llm for AI suggestions but NEVER bot, so the storage layer (bot.PostgresStore)
// can implement reputation.Store without an import cycle.
//
// The Google connection is pluggable behind Connector — manual Place-ID / review-
// link entry ships now; Google OAuth (Business Profile API) slots in later behind
// the SAME interface, so the swap is one adapter, not a refactor (mirrors the
// payment.Provider decision).
package reputation

import (
	"errors"
	"net/url"
	"strings"
)

// Caps keep stored text and the AI prompt bounded.
const (
	maxBusinessName  = 120
	maxCategory      = 60
	maxReviewText    = 1000
	maxFeedback      = 2000
	maxContact       = 120
	maxGuidance      = 1500
	DefaultThreshold = 4 // ratings >= this are routed to Google; below go to private feedback
)

// writeReviewBase is the ONE place the Google deep-link format lives. If Google
// changes it, this is a one-line fix (REVIEWS_PLAN §5 risk mitigation).
const writeReviewBase = "https://search.google.com/local/writereview?placeid="

// Config is a workspace's reputation configuration. Every field is non-secret
// (a Place ID and review link are public), so the whole struct is safe to return
// to the owner; PublicView trims it to what the landing page needs.
type Config struct {
	Connector          string `json:"connector"` // manual | google_oauth (future)
	PlaceID            string `json:"place_id"`
	ReviewURL          string `json:"review_url"` // pasted link OR derived from place_id
	BusinessName       string `json:"business_name"`
	Category           string `json:"category"`
	InterceptThreshold int    `json:"intercept_threshold"` // 1..5; rating >= this ⇒ Google route
	Enabled            bool   `json:"enabled"`
	ShowOnWebsite      bool   `json:"show_on_website"`
	// Guidance is the owner's free-text description of the business and the kind of
	// reviews they want — fed into the AI prompt so suggestions fit the business.
	Guidance string `json:"guidance"`
	// Language is the language the AI writes suggestions in (e.g. English, Hinglish,
	// Hindi, Marathi). Defaults to English.
	Language  string `json:"language"`
	Scans     int64  `json:"scans"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// ConfigInput is an owner/admin upsert (no derived/metric fields).
type ConfigInput struct {
	Connector          string `json:"connector"`
	PlaceID            string `json:"place_id"`
	ReviewURL          string `json:"review_url"`
	BusinessName       string `json:"business_name"`
	Category           string `json:"category"`
	InterceptThreshold int    `json:"intercept_threshold"`
	Enabled            bool   `json:"enabled"`
	ShowOnWebsite      bool   `json:"show_on_website"`
	Guidance           string `json:"guidance"`
	Language           string `json:"language"`
}

// Normalise clamps/trims an input to safe, sane values before persistence.
func (in *ConfigInput) Normalise() {
	in.Connector = strings.TrimSpace(in.Connector)
	if in.Connector == "" {
		in.Connector = "manual"
	}
	in.PlaceID = strings.TrimSpace(in.PlaceID)
	in.ReviewURL = strings.TrimSpace(in.ReviewURL)
	in.BusinessName = trim(in.BusinessName, maxBusinessName)
	in.Category = trim(in.Category, maxCategory)
	in.Guidance = trim(in.Guidance, maxGuidance)
	in.Language = trim(in.Language, maxCategory)
	if in.Language == "" {
		in.Language = "English"
	}
	if in.InterceptThreshold < 1 || in.InterceptThreshold > 5 {
		in.InterceptThreshold = DefaultThreshold
	}
}

// PublicLanding is the minimal, safe payload the customer-facing landing page
// needs — it never exposes internal flags or counters.
type PublicLanding struct {
	BusinessName       string `json:"business_name"`
	Category           string `json:"category"`
	InterceptThreshold int    `json:"intercept_threshold"`
	ReviewURL          string `json:"review_url"` // the Google write-review deep link (public by nature)
	Enabled            bool   `json:"enabled"`
}

// Route returns "google" when the rating clears the intercept threshold, else
// "feedback". Decided server-side — never trusted from the client.
func (c Config) Route(rating int) string {
	t := c.InterceptThreshold
	if t < 1 || t > 5 {
		t = DefaultThreshold
	}
	if rating >= t {
		return "google"
	}
	return "feedback"
}

// Response is one rating submission from the landing page.
type Response struct {
	ID         string `json:"id"`
	Rating     int    `json:"rating"`
	Route      string `json:"route"` // google | feedback
	ReviewText string `json:"review_text,omitempty"`
	Feedback   string `json:"feedback,omitempty"`
	Contact    string `json:"contact,omitempty"`
	Approved   bool   `json:"approved"`
	Handled    bool   `json:"handled"`
	CreatedAt  string `json:"created_at"`
}

// Normalise clamps a response before persistence.
func (r *Response) Normalise() {
	if r.Rating < 1 {
		r.Rating = 1
	}
	if r.Rating > 5 {
		r.Rating = 5
	}
	r.ReviewText = trim(r.ReviewText, maxReviewText)
	r.Feedback = trim(r.Feedback, maxFeedback)
	r.Contact = trim(r.Contact, maxContact)
}

// Aggregate is the dashboard widget's numbers (REVIEWS_PLAN §12).
type Aggregate struct {
	Scans        int64   `json:"scans"`         // QR/page opens
	Responses    int     `json:"responses"`     // total rating submissions
	GoogleRouted int     `json:"google_routed"` // high-star → sent to Google
	Feedback     int     `json:"feedback"`      // low-star → private
	NeedsReply   int     `json:"needs_reply"`   // unhandled feedback
	AvgRating    float64 `json:"avg_rating"`
	Conversion   float64 `json:"conversion"` // google_routed / scans (0..1)
}

// Store persists reputation config + responses (Postgres only). Implemented by
// bot.PostgresStore (in internal/bot, to keep that store with its DB layer).
type Store interface {
	GetReputationConfig(wsID string) (Config, error) // zero-value Config when none
	SaveReputationConfig(wsID string, in ConfigInput) error
	IncrementReputationScans(wsID string) error
	CreateReputationResponse(wsID string, r Response) (Response, error)
	// ListReputationResponses returns responses newest-first; route "" = all.
	ListReputationResponses(wsID, route string, limit int) ([]Response, error)
	AggregateReputation(wsID string) (Aggregate, error)
	SetReputationApproved(wsID, id string, approved bool) error
	SetReputationHandled(wsID, id string, handled bool) error
	// ApprovedReviews returns approved high-star reviews (with text) for the
	// storefront testimonials section.
	ApprovedReviews(wsID string, limit int) ([]Response, error)
}

// Connector turns a Config into the customer-facing Google "write a review" deep
// link. Manual ships now; GoogleOAuth (Business Profile API) is a later adapter.
type Connector interface {
	Name() string
	WriteReviewURL(c Config) (string, error)
}

// NewConnector returns the connector for a name (default: manual).
func NewConnector(name string) Connector {
	switch strings.TrimSpace(name) {
	// case "google_oauth": return GoogleOAuth{} // REVIEWS_PLAN D1 phase 2
	default:
		return Manual{}
	}
}

// Manual builds the deep link from a pasted review link (preferred) or Place ID.
type Manual struct{}

func (Manual) Name() string { return "manual" }

func (Manual) WriteReviewURL(c Config) (string, error) {
	if u := strings.TrimSpace(c.ReviewURL); u != "" {
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return "", errors.New("review link must start with http(s)://")
		}
		return u, nil
	}
	if pid := strings.TrimSpace(c.PlaceID); pid != "" {
		return writeReviewBase + url.QueryEscape(pid), nil
	}
	return "", errors.New("connect Google first (paste a review link or Place ID)")
}

// WriteReviewURL is a convenience that resolves a config's connector and returns
// its deep link (empty string + error when the workspace isn't connected).
func WriteReviewURL(c Config) (string, error) {
	return NewConnector(c.Connector).WriteReviewURL(c)
}

func trim(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max]))
	}
	return s
}
