package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/reputation"
)

// Reviews pillar (Google reputation via QR). The public landing is unauthenticated
// so every route is guarded: per-IP + per-workspace rate limits, with a tighter
// cap on the LLM-backed /suggest path (it costs tokens). The submission destination
// is the customer's explicit choice (google | feedback), validated server-side —
// never gated by the rating (anti review-gating).
var (
	repIPRL      = newRateLimiter(40, time.Minute) // per client IP (best-effort)
	repWSRL      = newRateLimiter(60, time.Minute) // per workspace (spoof-proof: in the URL)
	repSuggestRL = newRateLimiter(15, time.Minute) // per workspace, LLM path (cost backstop)
)

// maxPublicReviewBody caps a public review request body (the largest legit payload
// is ~3 KB: a review text + feedback + contact).
const maxPublicReviewBody = 16 << 10

// errInvalidRequest is the generic public-route answer for a malformed body — raw
// decoder errors are never echoed to an unauthenticated caller.
var errInvalidRequest = errors.New("invalid request")

func (s *Server) reputationStore() (reputation.Store, bool) {
	rs, ok := s.store.(reputation.Store)
	return rs, ok
}

// resolveLanding loads a workspace's config and fills the business-name default
// (Google listing via Places when available, else the workspace name), returning
// the public landing view + the resolved Google deep link. ok=false when the
// store/workspace is unavailable.
func (s *Server) resolveLanding(ctx context.Context, wsID string) (reputation.Config, reputation.PublicLanding, bool) {
	rs, ok := s.reputationStore()
	if !ok || wsID == "" {
		return reputation.Config{}, reputation.PublicLanding{}, false
	}
	cfg, err := rs.GetReputationConfig(wsID)
	if err != nil {
		return reputation.Config{}, reputation.PublicLanding{}, false
	}
	name := cfg.BusinessName
	if strings.TrimSpace(name) == "" && s.places.Enabled() && cfg.PlaceID != "" {
		if pl, ok := s.places.Details(ctx, cfg.PlaceID); ok {
			name = pl.Name
		}
	}
	if strings.TrimSpace(name) == "" {
		if wss, ok := s.store.(bot.WorkspaceStore); ok {
			if ws, err := wss.GetWorkspace(wsID); err == nil {
				name = ws.Name
			}
		}
	}
	reviewURL, _ := reputation.WriteReviewURL(cfg)
	return cfg, reputation.PublicLanding{
		BusinessName: name,
		Category:     cfg.Category,
		ReviewURL:    reviewURL,
		Enabled:      cfg.Enabled,
	}, true
}

// ───────────────────────── authed (workspace owner) ─────────────────────────

// getReputationConfig returns the owner's config + computed deep link + status.
func (s *Server) getReputationConfig(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	rs, ok := s.reputationStore()
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"config": reputation.Config{Connector: "manual"}})
		return
	}
	cfg, err := rs.GetReputationConfig(wsID)
	if err != nil {
		s.serverErr(w, "couldn't load the reviews settings", err)
		return
	}
	reviewURL, urlErr := reputation.WriteReviewURL(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"config":       cfg,
		"workspace_id": wsID,
		"review_url":   reviewURL,
		"connected":    urlErr == nil,
	})
}

// putReputationConfig saves the owner's config.
func (s *Server) putReputationConfig(w http.ResponseWriter, r *http.Request) {
	s.saveReputationConfigFor(w, r, workspaceFromCtx(r.Context()))
}

// saveReputationConfigFor is shared by the owner route and the admin override.
func (s *Server) saveReputationConfigFor(w http.ResponseWriter, r *http.Request, wsID string) {
	rs, ok := s.reputationStore()
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var in reputation.ConfigInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.Normalise()
	// Auto-fill business name/category from the Google listing (Places API) when
	// the owner gave a Place ID but left those blank — zero data entry.
	if s.places.Enabled() && in.PlaceID != "" && (in.BusinessName == "" || in.Category == "") {
		if pl, ok := s.places.Details(r.Context(), in.PlaceID); ok {
			if in.BusinessName == "" {
				in.BusinessName = pl.Name
			}
			if in.Category == "" {
				in.Category = pl.Category
			}
		}
	}
	// Enabling requires a usable connection (a review link or Place ID).
	if in.Enabled {
		if _, err := reputation.WriteReviewURL(reputation.Config{Connector: in.Connector, PlaceID: in.PlaceID, ReviewURL: in.ReviewURL}); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("add a Google review link or Place ID before enabling"))
			return
		}
		// Go-live gate (PRODUCTS_PLAN): activating the QR/landing requires the
		// Reviews product. Skipped for the admin override (admin can comp anyone).
		if !isAdminFromCtx(r.Context()) && !s.requireEntitlement(w, wsID, products.Reviews) {
			return
		}
	}
	if err := rs.SaveReputationConfig(wsID, in); err != nil {
		s.serverErr(w, "couldn't save the reviews settings", err)
		return
	}
	cfg, _ := rs.GetReputationConfig(wsID)
	reviewURL, urlErr := reputation.WriteReviewURL(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"config":       cfg,
		"workspace_id": wsID,
		"review_url":   reviewURL,
		"connected":    urlErr == nil,
	})
}

// listReputation returns the dashboard aggregate + responses (optionally by route).
func (s *Server) listReputation(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	rs, ok := s.reputationStore()
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"stats": reputation.Aggregate{}, "responses": []reputation.Response{}})
		return
	}
	agg, err := rs.AggregateReputation(wsID)
	if err != nil {
		s.serverErr(w, "couldn't load reviews", err)
		return
	}
	responses, err := rs.ListReputationResponses(wsID, r.URL.Query().Get("route"), 200)
	if err != nil {
		s.serverErr(w, "couldn't load reviews", err)
		return
	}
	if responses == nil {
		responses = []reputation.Response{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": agg, "responses": responses})
}

// setReputationApproved toggles a review's website approval.
func (s *Server) setReputationApproved(w http.ResponseWriter, r *http.Request) {
	s.toggleResponse(w, r, true)
}

// setReputationHandled marks a private feedback actioned.
func (s *Server) setReputationHandled(w http.ResponseWriter, r *http.Request) {
	s.toggleResponse(w, r, false)
}

func (s *Server) toggleResponse(w http.ResponseWriter, r *http.Request, approved bool) {
	wsID := workspaceFromCtx(r.Context())
	rs, ok := s.reputationStore()
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	id := chi.URLParam(r, "id")
	var body struct {
		Value bool `json:"value"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	var err error
	if approved {
		err = rs.SetReputationApproved(wsID, id, body.Value)
	} else {
		err = rs.SetReputationHandled(wsID, id, body.Value)
	}
	if err != nil {
		s.serverErr(w, "couldn't update the review", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fetchPlace validates a Place ID (or extracts one from a writereview URL) against
// Google and returns the business name + category to auto-fill the settings form.
func (s *Server) fetchPlace(w http.ResponseWriter, r *http.Request) {
	if !s.places.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "error": "Auto-fill isn't configured on the server yet. Fill the details manually."})
		return
	}
	var body struct {
		PlaceID   string `json:"place_id"`
		ReviewURL string `json:"review_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	pid := strings.TrimSpace(body.PlaceID)
	if pid == "" {
		pid = extractPlaceID(body.ReviewURL)
	}
	if pid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "error": "Add your Place ID to auto-fill (a short review link can't be looked up — use the Place ID finder)."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	pl, ok := s.places.Details(ctx, pid)
	if !ok || strings.TrimSpace(pl.Name) == "" {
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "error": "Couldn't find that on Google. Double-check the Place ID."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": true, "name": pl.Name, "category": pl.Category, "place_id": pid})
}

// extractPlaceID pulls a Place ID out of a Google review/maps URL when present
// (e.g. .../writereview?placeid=ChIJ…). Returns "" if none is embedded.
func extractPlaceID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	q := u.Query()
	for _, k := range []string{"placeid", "place_id", "placeId"} {
		if v := strings.TrimSpace(q.Get(k)); v != "" {
			return v
		}
	}
	return ""
}

// ───────────────────────── admin override (per client) ─────────────────────────

// adminGetReputation returns any workspace's config (platform admin).
func (s *Server) adminGetReputation(w http.ResponseWriter, r *http.Request) {
	rs, ok := s.reputationStore()
	wsID := chi.URLParam(r, "wsID")
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	if !s.adminWorkspaceFound(w, r, wsID) {
		return
	}
	cfg, err := rs.GetReputationConfig(wsID)
	if err != nil {
		s.serverErr(w, "couldn't load the reputation settings", err)
		return
	}
	reviewURL, urlErr := reputation.WriteReviewURL(cfg)
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "workspace_id": wsID, "review_url": reviewURL, "connected": urlErr == nil})
}

// adminSaveReputation lets a platform admin customise any client's config.
func (s *Server) adminSaveReputation(w http.ResponseWriter, r *http.Request) {
	wsID := chi.URLParam(r, "wsID")
	if !s.adminWorkspaceFound(w, r, wsID) {
		return
	}
	s.saveReputationConfigFor(w, r, wsID)
}

// publishedTestimonials returns owner-approved review texts for the
// storefront when the owner enabled "show on website" — else an empty slice
// (best-effort, never blocks the page).
func (s *Server) publishedTestimonials(wsID string) []reputation.Response {
	rs, ok := s.reputationStore()
	if !ok {
		return []reputation.Response{}
	}
	cfg, err := rs.GetReputationConfig(wsID)
	if err != nil || !cfg.ShowOnWebsite {
		return []reputation.Response{}
	}
	out, err := rs.ApprovedReviews(wsID, 12)
	if err != nil || out == nil {
		return []reputation.Response{}
	}
	return out
}

// catalogueHighlights returns a few product/service names from the workspace's
// shared catalogue so AI review suggestions feel specific ("loved the balayage").
// Empty when the workspace has no catalogue (Reviews-only users) — Suggest then
// falls back to name + category.
func (s *Server) catalogueHighlights(wsID string) []string {
	ps, ok := s.store.(bot.ProductStore)
	if !ok || wsID == "" {
		return nil
	}
	products, err := ps.ListProductsByWorkspace(wsID, bot.VerticalNone)
	if err != nil {
		return nil
	}
	var names []string
	for _, p := range products {
		if n := strings.TrimSpace(p.Name); n != "" {
			names = append(names, n)
		}
		if len(names) == 8 {
			break
		}
	}
	return names
}

// ───────────────────────── public landing (unauthenticated) ─────────────────────────

// publicReviewLanding returns what the customer-facing page needs and counts the
// scan. 404 when the workspace isn't found or the page isn't enabled (so a
// disabled/unknown id reveals nothing).
func (s *Server) publicReviewLanding(w http.ResponseWriter, r *http.Request) {
	wsID := chi.URLParam(r, "id")
	if !repIPRL.allow(clientIP(r)) || !repWSRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	_, landing, ok := s.resolveLanding(r.Context(), wsID)
	if !ok || !landing.Enabled {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	if rs, ok := s.reputationStore(); ok {
		_ = rs.IncrementReputationScans(wsID)
	}
	writeJSON(w, http.StatusOK, landing)
}

// publicReviewSuggest returns AI-drafted review options for ANY rating. The drafts
// honestly match the stars (a low rating yields a critical draft) — not gating.
func (s *Server) publicReviewSuggest(w http.ResponseWriter, r *http.Request) {
	wsID := chi.URLParam(r, "id")
	if !repIPRL.allow(clientIP(r)) || !repSuggestRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	cfg, landing, ok := s.resolveLanding(r.Context(), wsID)
	if !ok || !landing.Enabled {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	var body struct {
		Rating int `json:"rating"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPublicReviewBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errInvalidRequest)
		return
	}
	if !reputation.ValidRating(body.Rating) {
		writeErr(w, http.StatusBadRequest, errors.New("rating must be 0–5"))
		return
	}
	// Daily AI budget (public route: reserved only once the workspace resolved).
	// Also bounds the paid Google Places lookup below.
	if !s.reserveAI(w, wsID, bot.AIReviewSuggest) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	// Enrich from the Google listing (Places API) when configured: real-review
	// tone hints + name/category fallback for Reviews-only users (no catalogue).
	name, category := landing.BusinessName, cfg.Category
	var styleHints []string
	var businessType string
	if s.places.Enabled() && cfg.PlaceID != "" {
		if pl, ok := s.places.Details(ctx, cfg.PlaceID); ok {
			if strings.TrimSpace(name) == "" {
				name = pl.Name
			}
			if strings.TrimSpace(category) == "" {
				category = pl.Category
			}
			styleHints = pl.Reviews
			businessType = pl.Type
		}
	}
	suggestions, _ := reputation.Suggest(ctx, s.provider, reputation.SuggestParams{
		BusinessName: name,
		Category:     category,
		BusinessType: businessType,
		Rating:       body.Rating,
		Highlights:   s.catalogueHighlights(wsID),
		StyleHints:   styleHints,
		Guidance:     cfg.Guidance,
		Language:     cfg.Language,
	})
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": suggestions})
}

// publicReviewSubmit records a submission and returns the route (+ the Google deep
// link on the google path). The destination is the customer's explicit choice
// (intent), validated to google|feedback — never inferred from the rating.
func (s *Server) publicReviewSubmit(w http.ResponseWriter, r *http.Request) {
	wsID := chi.URLParam(r, "id")
	if !repIPRL.allow(clientIP(r)) || !repWSRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	rs, ok := s.reputationStore()
	_, landing, ok2 := s.resolveLanding(r.Context(), wsID)
	if !ok || !ok2 || !landing.Enabled {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	var body struct {
		Rating   int    `json:"rating"`
		Intent   string `json:"intent"`   // google | feedback — the customer's explicit choice
		Text     string `json:"text"`     // chosen/edited review text (google path)
		Feedback string `json:"feedback"` // private message (feedback path)
		Contact  string `json:"contact"`  // optional
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPublicReviewBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errInvalidRequest)
		return
	}
	if !reputation.ValidRating(body.Rating) {
		writeErr(w, http.StatusBadRequest, errors.New("rating must be 0–5"))
		return
	}
	route := strings.TrimSpace(body.Intent)
	if !reputation.ValidRoute(route) {
		writeErr(w, http.StatusBadRequest, errors.New("intent must be google or feedback"))
		return
	}
	resp := reputation.Response{Rating: body.Rating, Route: route, Contact: body.Contact}
	// A Google review posts the star, so it needs one. Private feedback must go
	// through without a star as long as there's a message — an unhappy customer
	// must always be able to reach the owner.
	if route == reputation.RouteGoogle {
		if body.Rating < 1 {
			writeErr(w, http.StatusBadRequest, errors.New("pick a star rating to post to Google"))
			return
		}
		resp.ReviewText = strings.TrimSpace(body.Text)
	} else {
		resp.Feedback = strings.TrimSpace(body.Feedback)
		if body.Rating < 1 && resp.Feedback == "" {
			writeErr(w, http.StatusBadRequest, errors.New("add a rating or a short message"))
			return
		}
	}
	if _, err := rs.CreateReputationResponse(wsID, resp); err != nil {
		s.serverErr(w, "couldn't save your response", err)
		return
	}
	out := map[string]any{"route": route}
	if route == reputation.RouteGoogle {
		out["review_url"] = landing.ReviewURL
	}
	writeJSON(w, http.StatusOK, out)
}
