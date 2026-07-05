package website

// The YouTube + Instagram <iframe src> cages (S6 §0.1) — SECURITY-CRITICAL.
//
// These are STRICTLY STRONGER than the Maps host-allow-list (safeEmbedURL in
// registry_validate.go, which stays untouched). Instead of passing an attacker's URL
// through once its host is trusted, each normalizer:
//
//  1. parses the URL and requires https + a host on a tiny allow-list,
//  2. EXTRACTS a charset-constrained id / shortcode from the known URL forms,
//  3. and RECONSTRUCTS a fixed-template src from that id — never string-concatenating
//     raw input into the template.
//
// So the ONLY attacker-influenced bytes that can reach <iframe src> are the id itself,
// which must match a tight charset regex ([A-Za-z0-9_-]); everything else — host, port,
// path, query, fragment, %-encoding, dot-segments — is discarded by reconstruction.
// A bad host, a wrong-length id, any %-encoding in a path segment, or a non-https scheme
// all collapse to "" (no iframe renders). Adversarial coverage lives in embed_test.go.

import (
	"net/url"
	"regexp"
	"strings"
)

// Embed sub-types for Setting.Embed (routed from ValidateValue's KindEmbedURL case).
const (
	embedYouTube   = "youtube"
	embedInstagram = "instagram"
)

// Fixed reconstruction templates. The src an authored embed can produce is one of these
// with a validated id appended (YT: optional ?start=N) — or "". youtube-nocookie.com and
// www.instagram.com are the only two hosts that ever reach the storefront's frame-src.
const (
	youTubeEmbedBase   = "https://www.youtube-nocookie.com/embed/"
	instagramEmbedBase = "https://www.instagram.com/"
)

// youTubeEmbedHosts / instagramEmbedHosts are the INPUT host allow-lists. The normalizers
// enforce these directly (see the switch / equality below); the section defs also set them
// as Setting.AllowHosts purely as declarative defense-in-depth (the cage doesn't rely on
// AllowHosts for YT/IG). Keep the switch in safeYouTubeEmbed in sync — TestYouTubeEmbedHostsCovered guards it.
var (
	youTubeEmbedHosts   = []string{"youtube.com", "www.youtube.com", "m.youtube.com", "youtu.be", "www.youtube-nocookie.com"}
	instagramEmbedHosts = []string{"instagram.com", "www.instagram.com"}
)

// Charset cages. An id/shortcode is accepted ONLY if it is exactly these bytes — the
// anchors (^…$) mean any '/', '.', '%', ':', whitespace or control char fails, so no
// traversal or open-redirect payload can survive into the reconstructed src.
var (
	youTubeIDPattern          = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)  // YouTube video ids are 11 chars
	instagramShortcodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,24}$`) // IG media shortcodes
	digitsPattern             = regexp.MustCompile(`^[0-9]{1,6}$`)          // ?start=N seconds (bounded, digits-only)
)

// safeYouTubeEmbed maps a friendly YouTube URL (watch?v= / youtu.be/<id> / embed/<id> /
// shorts/<id>) to the fixed nocookie embed src, or "" when it can't extract a valid 11-char
// id from an allow-listed https host. An optional ?start=N is carried ONLY when a start=/t=
// query param is digits-only; every other query/path byte is discarded by reconstruction.
func safeYouTubeEmbed(raw string) string {
	u := parseHTTPSURL(raw)
	if u == nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	segs := escapedPathSegments(u)
	var id string
	switch host {
	case "youtu.be":
		if len(segs) >= 1 {
			id = segs[0] // youtu.be/<id>
		}
	case "youtube.com", "www.youtube.com", "m.youtube.com", "www.youtube-nocookie.com":
		switch {
		case len(segs) >= 1 && segs[0] == "watch":
			id = u.Query().Get("v") // watch?v=<id>
		case len(segs) >= 2 && (segs[0] == "embed" || segs[0] == "shorts"):
			id = segs[1] // embed/<id> · shorts/<id>
		}
	default:
		return "" // host not on the YouTube allow-list
	}
	if !youTubeIDPattern.MatchString(id) {
		return "" // id must be exactly 11 chars of [A-Za-z0-9_-] — else no iframe
	}
	src := youTubeEmbedBase + id
	if start := youTubeStart(u); start != "" {
		src += "?start=" + start
	}
	return src
}

// safeInstagramEmbed maps an Instagram post/reel/tv URL to the media-only /embed src
// (NOT /embed/captioned — our own caption setting supplies text), or "" when it can't
// extract a valid shortcode from an allow-listed https host. It scans for the first
// p|reel|tv segment and takes the NEXT segment as the shortcode, so both /p/<code> and
// /<user>/reel/<code> forms work; the kind + shortcode are the only bytes reconstructed.
func safeInstagramEmbed(raw string) string {
	u := parseHTTPSURL(raw)
	if u == nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "instagram.com" && host != "www.instagram.com" {
		return ""
	}
	segs := escapedPathSegments(u)
	var kind, code string
	for i := 0; i+1 < len(segs); i++ {
		if segs[i] == "p" || segs[i] == "reel" || segs[i] == "tv" {
			kind, code = segs[i], segs[i+1]
			break
		}
	}
	if kind == "" || !instagramShortcodePattern.MatchString(code) {
		return "" // no p|reel|tv segment, or the shortcode failed the charset cage
	}
	return instagramEmbedBase + kind + "/" + code + "/embed"
}

// youTubeStart returns a digits-only start offset (start= preferred, then t=) or "".
// Anything with a non-digit ("1m30s", "90s", an injected "1&autoplay=1") is rejected, so
// only [0-9] can follow "?start=" in the reconstructed src.
func youTubeStart(u *url.URL) string {
	q := u.Query()
	for _, key := range []string{"start", "t"} {
		if v := q.Get(key); digitsPattern.MatchString(v) {
			return v
		}
	}
	return ""
}

// parseHTTPSURL trims + parses raw, returning the URL only when it is a well-formed
// https URL with a host, else nil. This is the shared gate: no scheme other than https
// (blocks javascript:/data:/scheme-relative) and no host-less value reaches extraction.
func parseHTTPSURL(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil
	}
	return u
}

// escapedPathSegments splits the ENCODED path (EscapedPath, never the decoded Path) into
// non-empty segments. Using the escaped form means a %2f / %2e / %5c traversal keeps its
// '%' and fails the id/shortcode charset cage — the same "operate on bytes the browser
// can't renormalize" discipline the Maps cage uses.
func escapedPathSegments(u *url.URL) []string {
	p := strings.Trim(u.EscapedPath(), "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
