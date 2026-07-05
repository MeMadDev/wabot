package website

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"
)

// Registry validation: the v2 settings-map validator (ValidateValue over every
// setting kind), preset checks, and the whole-registry consistency check. Kept
// separate from the registry DEFINITIONS (registry.go) so each file stays one
// concern. Legacy sections do NOT use ValidateValue — they validate via their flat
// Section fields (config.go, byte-identical) — but S4's richer types will, so this
// is proven now (registry_test.go).

// ImageValue is the stored shape of a KindImage setting: the hosted URL plus a
// focal point in [0,1] (stored per image from day one — §8.3; retrofitting is
// painful). A bare URL string upgrades to {url}.
type ImageValue struct {
	URL    string  `json:"url"`
	FocalX float64 `json:"focal_x,omitempty"`
	FocalY float64 `json:"focal_y,omitempty"`
}

// ValidateValue validates + normalizes one setting value against its kind and
// bounds, returning the cleaned value or an error. This is the v2 settings-map
// validator used by richer section types (S4) — the 7 legacy types validate via
// their flat Section fields for byte-identical output. Proven over every kind in
// registry_test.go, so an unknown kind or an out-of-bounds value is rejected.
func (st Setting) ValidateValue(v any) (any, error) {
	switch st.Kind {
	case KindText, KindTextarea, KindRichText:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected text", st.ID)
		}
		if st.MaxLen > 0 {
			return trim(s, st.MaxLen), nil
		}
		return strings.TrimSpace(s), nil
	case KindColorScheme:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected scheme id", st.ID)
		}
		return trim(s, 40), nil
	case KindURL:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected url", st.ID)
		}
		return safeImageURL(s), nil // http(s)-only; blocks javascript:/data: (shared with image)
	case KindEmbedURL:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected url", st.ID)
		}
		// Route by embed sub-type (S6 §0.1). The default "" path is the S4 Maps cage —
		// UNCHANGED. The YT/IG cages reconstruct a fixed-template src (embed.go).
		switch st.Embed {
		case embedYouTube:
			return safeYouTubeEmbed(s), nil
		case embedInstagram:
			return safeInstagramEmbed(s), nil
		default:
			return safeEmbedURL(s, st.AllowHosts), nil // https + host∈AllowHosts, else "" (Maps iframe cage)
		}
	case KindDate:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected date", st.ID)
		}
		return normalizeDate(s), nil // "" or a parseable yyyy-mm-dd, else "" (countdown integrity)
	case KindImage:
		return normalizeImageValue(v), nil
	case KindRange:
		f, ok := toFloat(v)
		if !ok {
			return nil, fmt.Errorf("%s: expected number", st.ID)
		}
		if f < st.Min {
			f = st.Min
		}
		if st.Max != 0 && f > st.Max {
			f = st.Max
		}
		return f, nil
	case KindSelect:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected option", st.ID)
		}
		for _, o := range st.Options {
			if o.Value == s {
				return s, nil
			}
		}
		return nil, fmt.Errorf("%s: %q is not an allowed option", st.ID, s)
	case KindCheckbox:
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("%s: expected true/false", st.ID)
		}
		return b, nil
	case KindProductList:
		ids := toInt64Slice(v)
		if st.MaxItems > 0 && len(ids) > st.MaxItems {
			ids = ids[:st.MaxItems]
		}
		return ids, nil
	default:
		return nil, fmt.Errorf("%s: unknown setting kind %q", st.ID, st.Kind)
	}
}

// validatePreset checks a preset's settings + blocks validate against its section
// schema (the add-section contract can never ship a broken default).
func (d SectionDef) validatePreset(p Preset) error {
	for id, v := range p.Settings {
		st, ok := d.setting(id)
		if !ok {
			return fmt.Errorf("preset %q: unknown setting %q", p.ID, id)
		}
		if _, err := st.ValidateValue(v); err != nil {
			return fmt.Errorf("preset %q: %w", p.ID, err)
		}
	}
	counts := map[string]int{}
	for _, b := range p.Blocks {
		bd, ok := d.blockDef(b.Type)
		if !ok {
			return fmt.Errorf("preset %q: unknown block %q", p.ID, b.Type)
		}
		counts[b.Type]++
		if bd.Max > 0 && counts[b.Type] > bd.Max {
			return fmt.Errorf("preset %q: too many %q blocks (max %d)", p.ID, b.Type, bd.Max)
		}
		for id, v := range b.Settings {
			st, ok := bd.setting(id)
			if !ok {
				return fmt.Errorf("preset %q block %q: unknown setting %q", p.ID, b.Type, id)
			}
			if _, err := st.ValidateValue(v); err != nil {
				return fmt.Errorf("preset %q block %q: %w", p.ID, b.Type, err)
			}
		}
	}
	return nil
}

// ValidateRegistry checks the whole registry is internally consistent: known
// setting kinds, positive block maxes, and at least one valid preset per section.
// A test calls it so a malformed registry fails CI and never ships.
func ValidateRegistry() error {
	for _, d := range sectionRegistry {
		if d.Type == "" {
			return fmt.Errorf("section with empty type")
		}
		for _, st := range d.Settings {
			if !validKind(st.Kind) {
				return fmt.Errorf("%s.%s: bad setting kind %q", d.Type, st.ID, st.Kind)
			}
		}
		for _, b := range d.Blocks {
			if b.Max <= 0 {
				return fmt.Errorf("%s block %s: max must be > 0", d.Type, b.Type)
			}
			for _, st := range b.Settings {
				if !validKind(st.Kind) {
					return fmt.Errorf("%s.%s.%s: bad setting kind %q", d.Type, b.Type, st.ID, st.Kind)
				}
			}
		}
		if len(d.Presets) == 0 {
			return fmt.Errorf("%s: needs >=1 preset (add-section contract)", d.Type)
		}
		for _, p := range d.Presets {
			if err := d.validatePreset(p); err != nil {
				return fmt.Errorf("%s: %w", d.Type, err)
			}
		}
	}
	return nil
}

// safeEmbedURL is the <iframe src> cage for KindEmbedURL: it keeps a value ONLY when
// it is an https URL whose host is in the allow-list, else returns "" (no iframe
// renders). S4's sole embed is the Google-Maps iframe, so for a Google host it also
// requires a canonical Maps path — a non-maps Google URL (or an open redirect on a
// trusted host) can't ride into the sink. This is the backend backstop; the
// security-auditor owns the final cage. A future embed (S6) passes its own hosts.
func safeEmbedURL(raw string, allowHosts []string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(allowHosts) == 0 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	allowed := false
	for _, h := range allowHosts {
		if host == strings.ToLower(strings.TrimSpace(h)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return ""
	}
	if isGoogleHost(host) && !isGoogleMapsPath(u) {
		return "" // a trusted Google host must be serving a canonical Maps path to embed
	}
	return raw
}

// isGoogleHost reports whether a host belongs to Google (exact match or a *.google.com
// subdomain) — the hook the Maps embed uses to also require a Maps path.
func isGoogleHost(host string) bool {
	return host == "google.com" || strings.HasSuffix(host, ".google.com")
}

// isGoogleMapsPath reports whether an already-Google-host URL targets the Maps subtree
// in a way the browser CANNOT renormalize elsewhere. The confirmed bypasses were
// `/maps/../url` and `/maps/..\url` — a valid "/maps" prefix that the browser folds to
// Google's `/url` open redirect INSIDE the map iframe. Rather than blacklist each
// dangerous character (dot-segments, %2e/%2f/%5c, backslash, tab/newline — every one a
// place Go's RFC-3986 parse and the browser's WHATWG parse can disagree and rebuild a
// traversal), require a strict character ALLOWLIST: legit Maps embed paths ("/maps",
// "/maps/embed…") contain only [A-Za-z0-9/_-], so anything with a `.`, `%`, `\`,
// whitespace, or control char is dropped — no character that can be re-folded survives.
func isGoogleMapsPath(u *url.URL) bool {
	p := u.Path
	if p == "" {
		return false
	}
	// EscapedPath (path only, never the query) must be strictly [A-Za-z0-9/_-].
	for _, r := range u.EscapedPath() {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '/' || r == '-' || r == '_':
		default:
			return false // '.', '%', '\\', space, control, anything else → renormalizable → drop
		}
	}
	// Belt-and-suspenders on "//" runs (path.Clean collapses them; the char filter already
	// bars the ".."/"." that would change a segment), then a BOUNDARY match so "/mapsevil"
	// can't ride the bare "/maps" prefix.
	cleaned := path.Clean(p)
	if cleaned != p && cleaned+"/" != p {
		return false
	}
	return cleaned == "/maps" || strings.HasPrefix(cleaned, "/maps/")
}

// normalizeDate keeps "" or a parseable ISO yyyy-mm-dd date, else "" — a bad date can't
// drive a live countdown, so it degrades to "no end date" rather than erroring.
func normalizeDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
}

// --- value coercion helpers (JSON decodes numbers as float64) ---

func normalizeImageValue(v any) ImageValue {
	switch t := v.(type) {
	case string:
		return ImageValue{URL: safeImageURL(t)}
	case ImageValue:
		return ImageValue{URL: safeImageURL(t.URL), FocalX: clamp01(t.FocalX), FocalY: clamp01(t.FocalY)}
	case map[string]any:
		iv := ImageValue{}
		if u, ok := t["url"].(string); ok {
			iv.URL = safeImageURL(u)
		}
		if f, ok := toFloat(t["focal_x"]); ok {
			iv.FocalX = clamp01(f)
		}
		if f, ok := toFloat(t["focal_y"]); ok {
			iv.FocalY = clamp01(f)
		}
		return iv
	}
	return ImageValue{}
}

func clamp01(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func toInt64Slice(v any) []int64 {
	switch t := v.(type) {
	case []int64:
		return t
	case []any:
		out := make([]int64, 0, len(t))
		for _, x := range t {
			if f, ok := toFloat(x); ok {
				out = append(out, int64(f))
			}
		}
		return out
	}
	return nil
}
