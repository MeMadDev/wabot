package website

import (
	"regexp"
	"testing"
)

// Adversarial coverage for the YouTube + Instagram embed cages (S6 §0.1) — mirrors the
// Maps-cage rigor in TestValidateValue_EmbedURL_AllowList. The invariant these prove: the
// reconstructed src is ONLY a fixed template with a charset-caged id/shortcode, or "".

const ytID = "dQw4w9WgXcQ" // a canonical 11-char YouTube id

// ytTemplate / igTemplate are the ONLY shapes a non-empty result may take. The invariant
// test asserts every output matches one of these or is "".
var (
	ytTemplate = regexp.MustCompile(`^https://www\.youtube-nocookie\.com/embed/[A-Za-z0-9_-]{11}(\?start=[0-9]{1,6})?$`)
	igTemplate = regexp.MustCompile(`^https://www\.instagram\.com/(p|reel|tv)/[A-Za-z0-9_-]{1,24}/embed$`)
)

func TestSafeYouTubeEmbed(t *testing.T) {
	const base = "https://www.youtube-nocookie.com/embed/" + ytID
	cases := []struct{ in, want string }{
		// --- accepted friendly forms → the fixed nocookie template ---
		{"https://www.youtube.com/watch?v=" + ytID, base},
		{"https://youtube.com/watch?v=" + ytID, base},
		{"https://m.youtube.com/watch?v=" + ytID, base},
		{"https://youtu.be/" + ytID, base},
		{"https://www.youtube.com/embed/" + ytID, base},
		{"https://www.youtube.com/shorts/" + ytID, base},
		{"https://www.youtube-nocookie.com/embed/" + ytID, base}, // already-nocookie re-normalizes
		{"https://www.youtube.com/watch?v=" + ytID + "&feature=share", base}, // extra query dropped
		{"https://www.youtube.com/watch?v=" + ytID + "#@evil.com", base},     // fragment dropped
		{"https://www.youtube.com:8080/watch?v=" + ytID, base},              // port discarded on reconstruct
		{"https://www.youtube.com/embed/" + ytID + "/../evil", base},        // trailing traversal dropped (id extracted)
		// --- optional start, digits-only ---
		{"https://www.youtube.com/watch?v=" + ytID + "&t=90", base + "?start=90"},
		{"https://youtu.be/" + ytID + "?start=42", base + "?start=42"},
		{"https://www.youtube.com/watch?v=" + ytID + "&start=30&t=90", base + "?start=30"}, // start wins over t
		{"https://www.youtube.com/watch?v=" + ytID + "&t=1m30s", base},                     // non-digit start ignored
		{"https://www.youtube.com/watch?v=" + ytID + "&start=1%26autoplay%3D1", base},       // param injection into start → ignored
		{"https://www.youtube.com/watch?v=" + ytID + "&start=5%22%3E%3Cscript%3E", base},     // XSS-y start → ignored
		// --- rejected: host allow-list ---
		{"https://vimeo.com/123456", ""},
		{"https://youtube.com.evil.com/watch?v=" + ytID, ""},   // look-alike suffix host
		{"https://evil.youtube.com/watch?v=" + ytID, ""},       // arbitrary subdomain not on the list
		{"https://youtube.evil.com/watch?v=" + ytID, ""},       // host is evil.com
		{"https://xn--youtube-xyz.com/watch?v=" + ytID, ""},    // punycode look-alike
		{"https://youtubе.com/watch?v=" + ytID, ""},            // Cyrillic 'е' homoglyph host
		// --- rejected: scheme ---
		{"http://www.youtube.com/watch?v=" + ytID, ""},   // not https
		{"//youtube.com/watch?v=" + ytID, ""},            // scheme-relative
		{"javascript:alert(1)", ""},                      // javascript: scheme
		{"data:text/html,<script>alert(1)</script>", ""}, // data: scheme
		// --- rejected: bad/absent id ---
		{"https://youtu.be/abc", ""},               // too short
		{"https://youtu.be/" + ytID + "extra", ""}, // too long (>11)
		{"https://youtu.be/dQw4w9WgXc.", ""},       // bad char (.)
		{"https://youtu.be/dQw4w9%2FgXcQ", ""},     // %2f in segment → '%' fails charset
		{"https://youtu.be/../watch?v=" + ytID, ""}, // '..' segment (v ignored for youtu.be)
		{"https://www.youtube.com/embed/%2e%2e/%2e%2e/watch?v=" + ytID, ""}, // %-encoded traversal in id slot
		{`https://www.youtube.com/embed\` + ytID, ""},                        // raw backslash → not a clean segment
		{"https://www.youtube.com/watch", ""},                                // no v param
		{"https://www.youtube.com/watch?v=", ""},                             // empty v
		{"https://www.youtube.com/watch?v=../../evil", ""},                   // traversal in v
		{"https://www.youtube.com/v/" + ytID, ""},                            // unsupported old /v/ form
		{"", ""},
		{"not a url", ""},
	}
	for _, c := range cases {
		if got := safeYouTubeEmbed(c.in); got != c.want {
			t.Errorf("safeYouTubeEmbed(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSafeInstagramEmbed(t *testing.T) {
	cases := []struct{ in, want string }{
		// --- accepted forms → media-only /embed on www.instagram.com ---
		{"https://www.instagram.com/p/CabcdEFuvwx/", "https://www.instagram.com/p/CabcdEFuvwx/embed"},
		{"https://instagram.com/reel/Xyz123_ABC/", "https://www.instagram.com/reel/Xyz123_ABC/embed"}, // host → www
		{"https://www.instagram.com/tv/abcDEF/", "https://www.instagram.com/tv/abcDEF/embed"},
		{"https://www.instagram.com/somebrand/p/CabcdEFuvwx/", "https://www.instagram.com/p/CabcdEFuvwx/embed"}, // /<user>/p/<code>
		{"https://www.instagram.com/p/CabcdEFuvwx/?igshid=xyz", "https://www.instagram.com/p/CabcdEFuvwx/embed"}, // query dropped
		{"https://www.instagram.com/p/CabcdEFuvwx/related/junk", "https://www.instagram.com/p/CabcdEFuvwx/embed"}, // trailing dropped
		{"https://www.instagram.com/p/CabcdEFuvwx/embed/captioned", "https://www.instagram.com/p/CabcdEFuvwx/embed"}, // forced media-only
		// --- rejected: host allow-list ---
		{"https://instagr.am/p/CabcdEFuvwx/", ""},
		{"https://instagram.com.evil.com/p/CabcdEFuvwx/", ""}, // look-alike suffix host
		{"https://evil.instagram.com/p/CabcdEFuvwx/", ""},     // subdomain not on the list
		{"https://instagrаm.com/p/CabcdEFuvwx/", ""},          // Cyrillic 'а' homoglyph host
		// --- rejected: scheme ---
		{"http://www.instagram.com/p/CabcdEFuvwx/", ""},
		{"javascript:alert(1)", ""},
		{"//www.instagram.com/p/CabcdEFuvwx/", ""},
		// --- rejected: no shortcode / bad shortcode ---
		{"https://www.instagram.com/somebrand/", ""},                 // no p|reel|tv segment
		{"https://www.instagram.com/p/", ""},                         // p but no next segment
		{"https://www.instagram.com/P/CabcdEFuvwx/", ""},             // uppercase P is not a real IG kind
		{"https://www.instagram.com/p/abc.def/", ""},                 // '.' fails charset
		{"https://www.instagram.com/p/%2e%2e/", ""},                  // %-encoded traversal
		{"https://www.instagram.com/p/../../etc/passwd", ""},         // '..' shortcode
		{"https://www.instagram.com/p/abcdefghijklmnopqrstuvwxyz/", ""}, // 26 chars > 24
		{"", ""},
		{"not a url", ""},
	}
	for _, c := range cases {
		if got := safeInstagramEmbed(c.in); got != c.want {
			t.Errorf("safeInstagramEmbed(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestEmbed_ReconstructedSrcIsTemplateOnly is the master invariant: for a broad set of
// benign AND hostile inputs, every non-empty result is EXACTLY the fixed template (with a
// charset-caged id/shortcode) — never attacker path/query bytes. This is the property that
// makes the cage strictly stronger than a host allow-list.
func TestEmbed_ReconstructedSrcIsTemplateOnly(t *testing.T) {
	inputs := []string{
		"https://www.youtube.com/watch?v=" + ytID,
		"https://youtu.be/" + ytID + "?t=15",
		"https://www.youtube.com/embed/" + ytID + "/../../evil?q=https://attacker",
		"https://www.youtube.com/watch?v=" + ytID + "&start=9%22onerror%3Dalert(1)",
		"https://www.youtube.com.evil.com/watch?v=" + ytID,
		"javascript:alert(1)//youtube.com/embed/" + ytID,
		"https://www.instagram.com/p/CabcdEFuvwx/embed/captioned?x=1",
		"https://www.instagram.com/reel/Xyz_123-AB/../../etc",
		"https://instagram.com.evil.com/p/CabcdEFuvwx/",
		"https://www.instagram.com/p/CabcdEFuvwx/#javascript:alert(1)",
	}
	for _, in := range inputs {
		if got := safeYouTubeEmbed(in); got != "" && !ytTemplate.MatchString(got) {
			t.Errorf("YouTube leak: safeYouTubeEmbed(%q) = %q escaped the template", in, got)
		}
		if got := safeInstagramEmbed(in); got != "" && !igTemplate.MatchString(got) {
			t.Errorf("Instagram leak: safeInstagramEmbed(%q) = %q escaped the template", in, got)
		}
	}
}

// TestYouTubeEmbedHostsCovered guards drift between the youTubeEmbedHosts allow-list (used
// as Setting.AllowHosts) and the normalizer's own host switch: every listed host must yield
// a valid embed for a well-formed URL, and an unlisted host must not.
func TestYouTubeEmbedHostsCovered(t *testing.T) {
	for _, h := range youTubeEmbedHosts {
		url := "https://" + h + "/watch?v=" + ytID
		if h == "youtu.be" {
			url = "https://" + h + "/" + ytID
		}
		if got := safeYouTubeEmbed(url); !ytTemplate.MatchString(got) {
			t.Errorf("host %q on the allow-list did not yield a valid embed (got %q)", h, got)
		}
	}
	if got := safeYouTubeEmbed("https://notyoutube.com/watch?v=" + ytID); got != "" {
		t.Errorf("unlisted host must yield \"\", got %q", got)
	}
}

// TestInstagramEmbedHostsCovered is the IG counterpart.
func TestInstagramEmbedHostsCovered(t *testing.T) {
	for _, h := range instagramEmbedHosts {
		if got := safeInstagramEmbed("https://" + h + "/p/CabcdEFuvwx/"); !igTemplate.MatchString(got) {
			t.Errorf("host %q on the allow-list did not yield a valid embed (got %q)", h, got)
		}
	}
	if got := safeInstagramEmbed("https://notinstagram.com/p/CabcdEFuvwx/"); got != "" {
		t.Errorf("unlisted host must yield \"\", got %q", got)
	}
}

// TestValidateValue_EmbedRouting proves the ValidateValue wiring: an Embed:"youtube"/
// "instagram" setting routes to the reconstruct cage, and — critically — a plain Maps
// KindEmbedURL setting is UNCHANGED (still the host-allow-list path). Regression guard for
// "the Maps cage is untouched".
func TestValidateValue_EmbedRouting(t *testing.T) {
	yt := Setting{ID: "url", Kind: KindEmbedURL, Embed: embedYouTube, AllowHosts: youTubeEmbedHosts}
	if got, _ := yt.ValidateValue("https://youtu.be/" + ytID); got.(string) != "https://www.youtube-nocookie.com/embed/"+ytID {
		t.Errorf("youtube routing failed: %q", got)
	}
	if got, _ := yt.ValidateValue("https://www.google.com/maps/embed?pb=x"); got.(string) != "" {
		t.Errorf("a youtube setting must reject a maps url, got %q", got)
	}

	ig := Setting{ID: "url", Kind: KindEmbedURL, Embed: embedInstagram, AllowHosts: instagramEmbedHosts}
	if got, _ := ig.ValidateValue("https://www.instagram.com/p/CabcdEFuvwx/"); got.(string) != "https://www.instagram.com/p/CabcdEFuvwx/embed" {
		t.Errorf("instagram routing failed: %q", got)
	}

	// The Maps path (Embed=="") is byte-for-byte the S4 behaviour — a real Maps embed
	// survives and a youtube url is rejected by the Google allow-list.
	maps := Setting{ID: "map_embed", Kind: KindEmbedURL, AllowHosts: googleMapsEmbedHosts}
	if got, _ := maps.ValidateValue("https://www.google.com/maps/embed?pb=x"); got.(string) != "https://www.google.com/maps/embed?pb=x" {
		t.Errorf("maps cage regressed: %q", got)
	}
	if got, _ := maps.ValidateValue("https://youtu.be/" + ytID); got.(string) != "" {
		t.Errorf("maps setting must still reject a youtube url, got %q", got)
	}
}
