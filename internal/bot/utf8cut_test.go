package bot

import (
	"context"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// hindiReview is ~2.5 KB of Devanagari (3 bytes a letter); the test checks the
// 1000-byte cap lands inside a letter. The author's 80-byte cap lands one byte
// into "न".
var (
	hindiReview = strings.Repeat("बहुत अच्छा सामान, जल्दी डिलीवरी। ", 30)
	hindiAuthor = strings.Repeat("a", maxReviewAuthorBytes-1) + "नेहा"
)

func TestCleanCategoryNameCutsOnCharacter(t *testing.T) {
	pad := strings.Repeat("a", maxCategoryNameBytes-1)
	if got := cleanCategoryName("  " + pad + "₹ wala  "); got != pad {
		t.Fatalf("got %q, want the %d-byte prefix before ₹", got, len(pad))
	}
	ascii := strings.Repeat("x", maxCategoryNameBytes+10)
	if got := cleanCategoryName(ascii); got != ascii[:maxCategoryNameBytes] {
		t.Fatalf("ASCII cut changed: %q", got)
	}
}

// The customer journey: a Hindi review longer than the cap is saved, not
// rejected by Postgres ("invalid byte sequence for encoding UTF8").
func TestCreateReviewHindiStored(t *testing.T) {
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
	var ws string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-hindi-review') returning id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `delete from workspaces where id=$1`, ws) })
	var pid int64
	if err := s.pool.QueryRow(ctx,
		`insert into products (workspace_id, name, price, active) values ($1, 'कुर्ता', '₹799', true) returning id`, ws).Scan(&pid); err != nil {
		t.Fatal(err)
	}

	if len(hindiReview) <= maxReviewBodyBytes || utf8.RuneStart(hindiReview[maxReviewBodyBytes]) {
		t.Fatal("fixture must put the body cap inside a Devanagari letter")
	}
	got, err := s.CreateReview(ws, Review{ProductID: pid, Author: hindiAuthor, Rating: 5, Body: hindiReview})
	if err != nil {
		t.Fatalf("Hindi review rejected: %v", err)
	}
	list, err := s.ListReviews(ws, pid)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v; want the one review", list, err)
	}
	r := list[0]
	if r.ID != got.ID || !utf8.ValidString(r.Body) || !utf8.ValidString(r.Author) {
		t.Fatalf("stored review not valid UTF-8: %+v", r)
	}
	if len(r.Body) > maxReviewBodyBytes || len(r.Body) < maxReviewBodyBytes-utf8.UTFMax || !strings.HasPrefix(hindiReview, r.Body) {
		t.Fatalf("body = %d bytes, want the longest whole-character prefix within %d", len(r.Body), maxReviewBodyBytes)
	}
	if r.Author != hindiAuthor[:maxReviewAuthorBytes-1] {
		t.Fatalf("author = %q, want the ASCII prefix before the cut letter", r.Author)
	}

	c, err := s.CreateCategory(ws, VerticalPetShop, strings.Repeat("a", maxCategoryNameBytes-2)+"खाना")
	if err != nil {
		t.Fatalf("Hindi category rejected: %v", err)
	}
	if !utf8.ValidString(c.Name) || len(c.Name) != maxCategoryNameBytes-2 {
		t.Fatalf("category name = %q", c.Name)
	}
}
