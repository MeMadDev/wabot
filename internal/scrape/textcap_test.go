package scrape

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// A Hindi page longer than maxText is cut before the character that straddles
// the cap, so the text handed to the LLM stays valid UTF-8.
func TestSiteCapsTextOnCharacter(t *testing.T) {
	page := strings.Repeat("a", maxText-1) + strings.Repeat("न", 100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><p>` + page + `</p></body></html>`))
	}))
	defer srv.Close()
	res, err := Site(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(res.Text) {
		t.Fatalf("text is not valid UTF-8 (tail % x)", res.Text[len(res.Text)-3:])
	}
	if res.Text != strings.Repeat("a", maxText-1) {
		t.Fatalf("text = %d bytes, want the %d ASCII bytes before the cut letter", len(res.Text), maxText-1)
	}
}
