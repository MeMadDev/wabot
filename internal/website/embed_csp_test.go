package website

import (
	"os"
	"strings"
	"testing"
)

// TestStorefrontCSPCoversEmbedHosts is the durable embed tripwire (S10 §3): every host the embed
// cage can emit to an <iframe src> MUST remain in the storefront CSP frame-src, so a future CSP
// edit can't silently strip a host the cage still allows (which would break a live embed). The
// cage's OUTPUT hosts are frozen (youtube-nocookie / instagram / the three Google-Maps hosts —
// reconstruct/allow-listed in embed.go + registry_validate.go); the CSP lives in
// web/next.config.ts. Keep this in lock-step with those two.
func TestStorefrontCSPCoversEmbedHosts(t *testing.T) {
	// The only hosts a curated embed can reach the iframe with (spec §3 host table). If the cage
	// ever gains an output host, add it here AND to the storefront frame-src.
	required := []string{
		"https://www.youtube-nocookie.com", // safeYouTubeEmbed → youTubeEmbedBase
		"https://www.instagram.com",        // safeInstagramEmbed → instagramEmbedBase
		"https://www.google.com",           // Google-Maps cage (safeEmbedURL + isGoogleMapsPath)
		"https://maps.google.com",
		"https://google.com",
	}
	const cspFile = "../../web/next.config.ts"
	raw, err := os.ReadFile(cspFile)
	if err != nil {
		t.Skipf("cannot read %s (web/ not in this checkout): %v", cspFile, err)
	}
	frameSrc := frameSrcDirective(string(raw))
	if frameSrc == "" {
		t.Fatalf("no frame-src directive found in %s — the storefront CSP must define one", cspFile)
	}
	for _, host := range required {
		if !strings.Contains(frameSrc, host) {
			t.Errorf("storefront CSP frame-src is missing embed host %q (edit %s to re-add it, or the live embed breaks)\n  frame-src: %s",
				host, cspFile, frameSrc)
		}
	}
}

// frameSrcDirective extracts the frame-src directive value from the next.config.ts CSP array
// entry (the QUOTED "frame-src https://… https://…" string, not the doc comment), or "" if absent.
func frameSrcDirective(src string) string {
	i := strings.Index(src, `"frame-src`)
	if i < 0 {
		return ""
	}
	rest := src[i+1:] // skip the opening quote so the next quote is the directive's close
	if end := strings.IndexByte(rest, '"'); end >= 0 {
		return rest[:end]
	}
	return rest
}
