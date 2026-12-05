package httpapi

import (
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

func TestNormalizeProductImages(t *testing.T) {
	t.Run("removing the last photo clears image_url too", func(t *testing.T) {
		p := bot.Product{ImageURL: "https://x.com/old.jpg", Images: []string{}}
		if err := normalizeProductImages(&p, ""); err != nil {
			t.Fatal(err)
		}
		if p.ImageURL != "" || len(p.Images) != 0 {
			t.Errorf("got image_url=%q images=%v, want both empty", p.ImageURL, p.Images)
		}
	})
	t.Run("a legacy image_url-only product keeps its photo on an unrelated edit", func(t *testing.T) {
		// A client that never loaded the gallery sends images:[] + the unchanged image_url.
		p := bot.Product{ImageURL: "https://shop.com/synced.jpg", Images: []string{}}
		if err := normalizeProductImages(&p, "https://shop.com/synced.jpg"); err != nil {
			t.Fatal(err)
		}
		if p.ImageURL != "https://shop.com/synced.jpg" || len(p.Images) != 1 {
			t.Errorf("photo lost: image_url=%q images=%v", p.ImageURL, p.Images)
		}
		// Clearing image_url as well is a real removal.
		p = bot.Product{ImageURL: "", Images: []string{}}
		if err := normalizeProductImages(&p, "https://shop.com/synced.jpg"); err != nil || p.ImageURL != "" {
			t.Errorf("real removal kept the photo: %q (err %v)", p.ImageURL, err)
		}
	})
	t.Run("image_url is derived from the first gallery photo", func(t *testing.T) {
		p := bot.Product{ImageURL: "https://x.com/stale.jpg", Images: []string{"  ", " https://x.com/a.jpg ", "http://y.com/b.png"}}
		if err := normalizeProductImages(&p, ""); err != nil {
			t.Fatal(err)
		}
		if p.ImageURL != "https://x.com/a.jpg" || len(p.Images) != 2 {
			t.Errorf("got image_url=%q images=%v", p.ImageURL, p.Images)
		}
	})
	t.Run("a non-URL photo is rejected", func(t *testing.T) {
		for _, bad := range []string{"not-a-url", "javascript:alert(1)", "ftp://x.com/a.jpg", "https://", "/rel/path.jpg"} {
			p := bot.Product{Images: []string{bad}}
			if err := normalizeProductImages(&p, ""); err == nil {
				t.Errorf("%q accepted", bad)
			}
		}
	})
	t.Run("legacy caller without images keeps a valid image_url, rejects junk", func(t *testing.T) {
		p := bot.Product{ImageURL: "https://x.com/a.jpg"}
		if err := normalizeProductImages(&p, ""); err != nil || p.ImageURL != "https://x.com/a.jpg" {
			t.Errorf("valid legacy image_url: err=%v url=%q", err, p.ImageURL)
		}
		p = bot.Product{ImageURL: "not-a-url"}
		if err := normalizeProductImages(&p, ""); err == nil {
			t.Error("junk legacy image_url accepted")
		}
	})
}
