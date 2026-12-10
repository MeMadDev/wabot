package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// Reviews are submitted from the public storefront — rate-limit per slug.
var publicReviewRL = newRateLimiter(20, time.Minute)

func (s *Server) reviewStore() (bot.ReviewStore, bool) {
	rs, ok := s.store.(bot.ReviewStore)
	return rs, ok
}

// productInWorkspace reports whether a product id belongs to a workspace's
// catalogue (so a review/rating can't be attached to an arbitrary product).
func (s *Server) productInWorkspace(wsID string, productID int64) bool {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		return false
	}
	catalogue, err := ps.ListProductsByWorkspace(wsID, bot.VerticalNone)
	if err != nil {
		return false
	}
	for _, p := range catalogue {
		if p.ID == productID {
			return true
		}
	}
	return false
}

type createReviewReq struct {
	ProductID int64  `json:"product_id"`
	Author    string `json:"author"`
	Rating    int    `json:"rating"`
	Body      string `json:"body"`
}

// publicCreateReview accepts a customer review for a product on a published store.
func (s *Server) publicCreateReview(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	rs, ok2 := s.reviewStore()
	if !ok || !ok2 {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !publicReviewRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil || !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	var body createReviewReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Rating < 1 || body.Rating > 5 {
		writeErr(w, http.StatusBadRequest, errors.New("rating must be 1–5"))
		return
	}
	if !s.productInWorkspace(site.WorkspaceID, body.ProductID) {
		writeErr(w, http.StatusBadRequest, errors.New("unknown product"))
		return
	}
	review, err := rs.CreateReview(site.WorkspaceID, bot.Review{
		ProductID: body.ProductID, Author: body.Author, Rating: body.Rating, Body: body.Body,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, review)
}

// publicListReviews returns a product's reviews + its aggregate rating.
func (s *Server) publicListReviews(w http.ResponseWriter, r *http.Request) {
	if !publicReviewRL.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please slow down"))
		return
	}
	ws, ok := s.websiteStore()
	rs, ok2 := s.reviewStore()
	if !ok || !ok2 {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil || !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	productID, _ := strconv.ParseInt(r.URL.Query().Get("product_id"), 10, 64)
	if productID == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("product_id required"))
		return
	}
	reviews, err := rs.ListReviews(site.WorkspaceID, productID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{"reviews": reviews, "rating": aggregateRating(reviews)})
}

// aggregateRating computes the avg + count over a product's reviews (empty ⇒ zero
// aggregate). Shared by the reviews list endpoint and the product-page endpoint.
func aggregateRating(reviews []bot.Review) bot.ProductRating {
	r := bot.ProductRating{Count: len(reviews)}
	if len(reviews) == 0 {
		return r
	}
	sum := 0
	for _, rv := range reviews {
		sum += rv.Rating
	}
	r.Avg = float64(sum) / float64(len(reviews))
	return r
}
