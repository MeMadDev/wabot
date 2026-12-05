package httpapi

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/memaddev/wabot/internal/bot"
)

// maxProductImages bounds a product gallery (the editor never needs more).
const maxProductImages = 12

// validImageURL reports whether s is an absolute http(s) URL with a host — the only
// shape the storefront, Test chat and WhatsApp card sender can load.
func validImageURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" &&
		!strings.ContainsAny(s, " \t\r\n\"'<>")
}

// normalizeProductImages makes a product's photos consistent on the owner write
// path: gallery entries are trimmed (blanks dropped) and must be http(s) URLs, and
// image_url (the primary thumbnail) is DERIVED from the gallery — images[0], or ""
// when the owner removed every photo — so removing the last photo really removes it.
// A legacy caller that omits "images" entirely (nil) keeps its single image_url,
// which is validated the same way. storedImageURL is the product's current
// image_url ("" for a new product): an empty gallery that still sends that same
// image_url is a client that never loaded the gallery (a legacy image_url-only
// product, e.g. synced from a store), not a removal — the photo is kept. The
// returned error is client-safe.
func normalizeProductImages(p *bot.Product, storedImageURL string) error {
	p.ImageURL = strings.TrimSpace(p.ImageURL)
	if p.Images == nil {
		if p.ImageURL != "" && !validImageURL(p.ImageURL) {
			return fmt.Errorf("photo link must start with http:// or https:// (got %q)", truncateForErr(p.ImageURL))
		}
		return nil
	}
	imgs := make([]string, 0, len(p.Images))
	for _, raw := range p.Images {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		if !validImageURL(u) {
			return fmt.Errorf("photo link must start with http:// or https:// (got %q)", truncateForErr(u))
		}
		imgs = append(imgs, u)
	}
	if len(imgs) > maxProductImages {
		return fmt.Errorf("too many photos (max %d)", maxProductImages)
	}
	if len(imgs) == 0 && p.ImageURL != "" && p.ImageURL == strings.TrimSpace(storedImageURL) {
		p.Images = []string{p.ImageURL}
		return nil
	}
	p.Images = imgs
	p.ImageURL = ""
	if len(imgs) > 0 {
		p.ImageURL = imgs[0]
	}
	return nil
}

func truncateForErr(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}
