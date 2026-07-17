package importer

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// HTML → plain text is DETERMINISTIC (never the LLM's job): Shopify body_html /
// CSV descriptions become readable text with line breaks and bullets preserved,
// capped at a fixed length. Regex-based like internal/scrape (no DOM dep).

// Field caps. descriptionCapRunes matches the product editor's 1000-char
// convention; short fields are capped tighter so a hostile products.json can't
// ship a multi-MB name/category under the 10 MB page cap (research §7 / audit).
const (
	descriptionCapRunes = 1000
	maxNameRunes        = 200
	maxCategoryRunes    = 100
	maxLabelRunes       = 80
)

var (
	// Block-level closers and <br> become newlines; list items become bullets.
	reBreak    = regexp.MustCompile(`(?i)<br\s*/?>`)
	reListItem = regexp.MustCompile(`(?i)<li[^>]*>`)
	reBlockEnd = regexp.MustCompile(`(?i)</(p|div|li|ul|ol|h[1-6]|tr|table|blockquote|section)>`)
	reAnyTag   = regexp.MustCompile(`(?s)<[^>]*>`)
	reNumEnt   = regexp.MustCompile(`&#(x?[0-9a-fA-F]+);`)
	reSpaces2  = regexp.MustCompile(`[ \t]{2,}`)
	reBlank3   = regexp.MustCompile(`\n{3,}`)
	reLineWS   = regexp.MustCompile(`[ \t]*\n[ \t]*`)
	rePunctGap = regexp.MustCompile(`[ \t]+([,.;:!?)])`) // "<b>x</b>," → "x ," → "x,"

	htmlEntities = strings.NewReplacer(
		"&nbsp;", " ", "&amp;", "&", "&quot;", `"`, "&#39;", "'", "&apos;", "'",
		"&lt;", "<", "&gt;", ">", "&rsquo;", "'", "&lsquo;", "'",
		"&rdquo;", `"`, "&ldquo;", `"`, "&ndash;", "–", "&mdash;", "—", "&hellip;", "…",
	)
)

// HTMLToText strips markup keeping structure readable: <li> → "• ", block ends
// and <br> → newlines, entities decoded, whitespace collapsed, capped at
// capRunes (rune-safe). truncated reports whether the cap cut content. Any
// residual angle bracket / control char is dropped (dropUnsafeRunes) so the
// description can never carry a `</script` breakout into the storefront JSON-LD.
func HTMLToText(html string, capRunes int) (text string, truncated bool) {
	s := reBreak.ReplaceAllString(html, "\n")
	s = reListItem.ReplaceAllString(s, "\n• ")
	s = reBlockEnd.ReplaceAllString(s, "\n")
	s = reAnyTag.ReplaceAllString(s, " ")
	s = htmlEntities.Replace(s)
	s = reNumEnt.ReplaceAllStringFunc(s, decodeNumericEntity)
	s = dropUnsafeRunes(s, true) // strip residual <>, control chars (keep newlines)
	s = reSpaces2.ReplaceAllString(s, " ")
	s = rePunctGap.ReplaceAllString(s, "$1")
	s = reLineWS.ReplaceAllString(s, "\n")
	s = reBlank3.ReplaceAllString(s, "\n\n")
	s = strings.TrimSpace(s)

	runes := []rune(s)
	if capRunes > 0 && len(runes) > capRunes {
		return strings.TrimSpace(string(runes[:capRunes])), true
	}
	return s, false
}

// sanitizeText is the ONE cleaner for short imported text fields — product name,
// category, variant option/group labels — from BOTH the Shopify and CSV paths.
// It strips HTML tags, decodes entities, then hard-drops any residual angle
// brackets and control characters and flattens to a single line, capping length.
// This breaks the stored-XSS chain AT INGEST: these values later render into the
// public storefront's <script type="application/ld+json"> (JSON.stringify does
// NOT escape `<` or `</script>`), so a name like `</script><script>…` must never
// reach the DB with its brackets intact. It deliberately does NOT touch a leading
// =/+/-/@ (a spreadsheet-formula concern relevant only at a CSV-EXPORT sink,
// which does not exist here — deleting them mangles legitimate values like
// "-20% Off"; keep it non-destructive).
func sanitizeText(s string, capRunes int) string {
	s = reAnyTag.ReplaceAllString(s, " ")
	s = htmlEntities.Replace(s)
	s = reNumEnt.ReplaceAllStringFunc(s, decodeNumericEntity)
	s = dropUnsafeRunes(s, false) // strip <>, controls; flatten newlines to spaces
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); capRunes > 0 && len(r) > capRunes {
		s = strings.TrimSpace(string(r[:capRunes]))
	}
	return s
}

// SanitizeLabel cleans a short untrusted string (e.g. a raw price surfaced inside
// a warning MESSAGE) to the same standard as imported name/category fields, so a
// caller in another package can build warnings without leaking a `</script>`
// breakout. Same rule as sanitizeText, at the label cap.
func SanitizeLabel(s string) string { return sanitizeText(s, maxLabelRunes) }

// sanitizeURL cleans an untrusted source URL (a product permalink or image src)
// before it is STORED (products.source_url) or handed to the re-host fetcher. It
// keeps only well-formed absolute http/https URLs — javascript:, data:, mailto:,
// scheme-relative and garbage all collapse to "". This is defense-in-depth: the
// re-host path already runs image URLs through the SafeClient (scheme + SSRF
// checks), and source_url is provenance we never auto-navigate; but a stored URL
// can surface in the admin UI, so it must never carry an executable scheme. The
// SafeClient remains the load-bearing SSRF control — this only rejects obviously
// unusable/hostile values early. maxURLLen bounds a pathological source string.
func sanitizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLen {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}

// dropUnsafeRunes removes markup-critical and control characters: angle brackets
// (`<`/`>`) are deleted outright so no tag or `</script>` can survive into
// downstream JSON-LD/HTML, and control characters (incl. the JS line/paragraph
// separators U+2028/U+2029) become spaces. When keepStructure is true, newlines
// and tabs are preserved (for the description body); otherwise they collapse to
// spaces (for single-line short fields).
func dropUnsafeRunes(s string, keepStructure bool) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '<' || r == '>':
			return -1
		case r == '\n' || r == '\t':
			if keepStructure {
				return r
			}
			return ' '
		case r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029:
			return ' '
		default:
			return r
		}
	}, s)
}

// decodeNumericEntity turns &#8377; / &#x20B9; into their runes (₹ shows up as
// a numeric entity on plenty of Indian store pages).
func decodeNumericEntity(ent string) string {
	m := reNumEnt.FindStringSubmatch(ent)
	if m == nil {
		return ent
	}
	body := m[1]
	base := 10
	if strings.HasPrefix(body, "x") || strings.HasPrefix(body, "X") {
		base = 16
		body = body[1:]
	}
	n, err := strconv.ParseInt(body, base, 32)
	if err != nil || n <= 0 || n > 0x10FFFF {
		return ent
	}
	return string(rune(n))
}
