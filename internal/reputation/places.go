package reputation

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Places enriches reputation suggestions from a merchant's Google Business
// Profile using the Google Places API (New) "Place Details" endpoint — the
// SUPPORTED, ToS-compliant way to read public listing data (we never scrape
// Google). Given the Place ID the owner already provides, it returns the business
// name, category, and a few real review excerpts used as tone references.
//
// It is OPTIONAL: without GOOGLE_PLACES_API_KEY it is a no-op (Enabled()==false)
// and the rest of the pillar works unchanged. Results are cached per Place ID so
// it costs ~one API call per merchant, not one per QR scan.
type Places struct {
	key    string
	client *http.Client
	log    *slog.Logger
	mu     sync.Mutex
	cache  map[string]placeEntry
}

type placeEntry struct {
	place   Place
	fetched time.Time
}

// Place is the slice of a Google listing we use.
type Place struct {
	Name     string
	Category string   // human label, e.g. "Hair salon"
	Type     string   // machine type, e.g. "hair_salon" (drives review criteria)
	Reviews  []string // short text excerpts of real reviews (tone reference)
}

const placesTTL = 24 * time.Hour

// NewPlaces builds a client. A blank key yields a disabled (no-op) client.
func NewPlaces(key string, log *slog.Logger) *Places {
	if log == nil {
		log = slog.Default()
	}
	return &Places{
		key:    strings.TrimSpace(key),
		client: &http.Client{Timeout: 8 * time.Second},
		log:    log,
		cache:  make(map[string]placeEntry),
	}
}

// Enabled reports whether a key is configured.
func (p *Places) Enabled() bool { return p != nil && p.key != "" }

// Details fetches (and caches) the listing for a Place ID. ok=false when disabled,
// the id is blank, or the call fails — callers treat that as "no enrichment".
func (p *Places) Details(ctx context.Context, placeID string) (Place, bool) {
	if !p.Enabled() {
		return Place{}, false
	}
	placeID = strings.TrimSpace(placeID)
	if placeID == "" {
		return Place{}, false
	}
	p.mu.Lock()
	if e, ok := p.cache[placeID]; ok && time.Since(e.fetched) < placesTTL {
		p.mu.Unlock()
		return e.place, true
	}
	p.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://places.googleapis.com/v1/places/"+placeID, nil)
	if err != nil {
		return Place{}, false
	}
	req.Header.Set("X-Goog-Api-Key", p.key)
	req.Header.Set("X-Goog-FieldMask", "displayName,primaryType,primaryTypeDisplayName,reviews")
	resp, err := p.client.Do(req)
	if err != nil {
		p.log.Warn("places details request failed", "place_id", placeID, "err", err)
		return Place{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// Surface the reason (403 = billing/API-not-enabled/key-restriction, 404 =
		// bad Place ID) so it's diagnosable from the server logs.
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 400))
		p.log.Warn("places details non-200", "place_id", placeID, "status", resp.StatusCode, "body", strings.TrimSpace(string(snippet)))
		return Place{}, false
	}
	var body struct {
		DisplayName            localizedText `json:"displayName"`
		PrimaryType            string        `json:"primaryType"`
		PrimaryTypeDisplayName localizedText `json:"primaryTypeDisplayName"`
		Reviews                []struct {
			Text localizedText `json:"text"`
		} `json:"reviews"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Place{}, false
	}
	place := Place{
		Name:     strings.TrimSpace(body.DisplayName.Text),
		Category: strings.TrimSpace(body.PrimaryTypeDisplayName.Text),
		Type:     strings.TrimSpace(body.PrimaryType),
	}
	for _, rv := range body.Reviews {
		if t := strings.TrimSpace(rv.Text.Text); t != "" {
			place.Reviews = append(place.Reviews, t)
		}
		if len(place.Reviews) == 5 {
			break
		}
	}
	p.mu.Lock()
	p.cache[placeID] = placeEntry{place: place, fetched: time.Now()}
	p.mu.Unlock()
	return place, true
}

type localizedText struct {
	Text string `json:"text"`
}
