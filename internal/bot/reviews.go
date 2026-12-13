package bot

import (
	"context"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/textcap"
)

// Review is one customer's rating (+ optional text) of a product. Reviews are
// workspace+product scoped and shown on the storefront product page.
type Review struct {
	ID        string `json:"id"`
	ProductID int64  `json:"product_id"`
	Author    string `json:"author"`
	Rating    int    `json:"rating"` // 1–5
	Body      string `json:"body,omitempty"`
	CreatedAt string `json:"created_at"`
}

// ProductRating is the aggregate shown on product cards (avg stars + count).
type ProductRating struct {
	Avg   float64 `json:"avg"`
	Count int     `json:"count"`
}

// ReviewStore is the review persistence surface (Postgres only).
type ReviewStore interface {
	CreateReview(wsID string, r Review) (Review, error)
	ListReviews(wsID string, productID int64) ([]Review, error)
	// RatingsByWorkspace returns per-product aggregates for the whole catalogue
	// (so the storefront can show stars on cards in one query).
	RatingsByWorkspace(wsID string) (map[int64]ProductRating, error)
}

// Stored review text budgets, in bytes (cut on a character boundary).
const (
	maxReviewAuthorBytes = 80
	maxReviewBodyBytes   = 1000
)

var _ ReviewStore = (*PostgresStore)(nil)

// CreateReview inserts a review (rating clamped to 1–5, text trimmed).
func (s *PostgresStore) CreateReview(wsID string, r Review) (Review, error) {
	if r.Rating < 1 {
		r.Rating = 1
	}
	if r.Rating > 5 {
		r.Rating = 5
	}
	r.Author = textcap.Bytes(strings.TrimSpace(r.Author), maxReviewAuthorBytes)
	r.Body = textcap.Bytes(strings.TrimSpace(r.Body), maxReviewBodyBytes)
	var at time.Time
	err := s.pool.QueryRow(context.Background(),
		`insert into reviews (workspace_id, product_id, author, rating, body)
		 values ($1,$2,$3,$4,$5) returning id, created_at`,
		wsID, r.ProductID, r.Author, r.Rating, r.Body).Scan(&r.ID, &at)
	if err != nil {
		return Review{}, err
	}
	r.CreatedAt = at.Format(time.RFC3339)
	return r, nil
}

// ListReviews returns a product's reviews, newest first (capped).
func (s *PostgresStore) ListReviews(wsID string, productID int64) ([]Review, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, product_id, author, rating, body, created_at
		 from reviews where workspace_id=$1 and product_id=$2 order by created_at desc limit 100`,
		wsID, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Review
	for rows.Next() {
		var r Review
		var at time.Time
		if err := rows.Scan(&r.ID, &r.ProductID, &r.Author, &r.Rating, &r.Body, &at); err != nil {
			return nil, err
		}
		r.CreatedAt = at.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}

// RatingsByWorkspace returns avg+count per product for the workspace catalogue.
func (s *PostgresStore) RatingsByWorkspace(wsID string) (map[int64]ProductRating, error) {
	rows, err := s.pool.Query(context.Background(),
		`select product_id, avg(rating)::float8, count(*)
		 from reviews where workspace_id=$1 group by product_id`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]ProductRating)
	for rows.Next() {
		var pid int64
		var avg float64
		var n int
		if err := rows.Scan(&pid, &avg, &n); err != nil {
			return nil, err
		}
		out[pid] = ProductRating{Avg: avg, Count: n}
	}
	return out, rows.Err()
}
