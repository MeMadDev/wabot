package website

// Custom-CSS cage — declaration/value rules + leaf token helpers. This is the token-level half
// of the sanitizer (customcss.go holds the parser-driven traversal + selector scoping). Split out
// so each file stays a readable single concern; both are the same package. See customcss.go and
// docs/plans/WEBSITE_V4_S10_CODE_CAGE_SPEC.md.

import (
	"bytes"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// --- declarations ---

// emitDeclaration sanitizes one property:value declaration and, when safe, re-emits it. It
// drops legacy script sinks (behavior/-moz-binding/expression()/progid: filters), any value
// carrying a disallowed url() scheme, and any value with '<'/'>'. Kept animation/animation-name
// references are namespaced "ss-" to stay in sync with the renamed @keyframes.
func (s *cssScoper) emitDeclaration(prop string, vals []css.Token) {
	propLow := strings.ToLower(decodeCSS(prop))
	if forbiddenProps[propLow] {
		s.note("unsafe_property", "removed", "Removed code that tried to run in your CSS (not allowed for safety).", propLow)
		return
	}
	raw := tokensToString(vals)
	if strings.ContainsAny(raw, "<>") { // a '>' is HTML-inert but still dropped in VALUES for CSS well-formedness (a child combinator lives in the SELECTOR, which is preserved)
		s.note("angle_value", "removed", "Removed a value containing < or >.", "")
		return
	}
	if !valueSelfTerminates(vals) || endsOddBackslash(raw) {
		s.note("malformed_value", "removed", "Removed a malformed value.", "") // unclosed string/url or trailing escape → would drift on re-parse
		return
	}
	dec := strings.ToLower(decodeCSS(raw))
	if strings.Contains(dec, "expression(") {
		s.note("expression", "removed", "Removed code that tried to run in your CSS (not allowed for safety).", "")
		return
	}
	if (propLow == "filter" || propLow == "-ms-filter") && strings.Contains(dec, "progid:") {
		s.note("legacy_filter", "removed", "Removed a legacy IE filter.", "")
		return
	}
	if hasDisallowedURL(dec) {
		s.noteBadURL(dec)
		return
	}
	if hasDisallowedImageString(vals) { // MINOR-1: string-form image funcs (image-set/image/cross-fade/src) carry a URL with no url() token
		s.note("url_scheme", "removed", "Removed an unsafe image source (only https images are allowed).", "")
		return
	}
	s.out.WriteString(prop)
	s.out.WriteByte(':')
	s.out.WriteString(serializeValue(stripVendor(propLow), vals))
	s.out.WriteByte(';')
}

// emitCustomProperty applies the SAME url()/expression/'<>' checks to a --x definition (its
// value is opaque raw text, so var(--x) can smuggle a bad url() into a sink), then re-emits it.
func (s *cssScoper) emitCustomProperty(name string, vals []css.Token) {
	raw := ""
	if len(vals) > 0 {
		raw = strings.TrimSpace(string(vals[0].Data))
	}
	if strings.ContainsAny(raw, "<>") {
		s.note("angle_value", "removed", "Removed a value containing < or >.", "")
		return
	}
	if !customValueSelfTerminates(raw) || endsOddBackslash(raw) {
		s.note("malformed_value", "removed", "Removed a malformed custom property.", "")
		return
	}
	if dec := strings.ToLower(decodeCSS(raw)); strings.Contains(dec, "expression(") {
		s.note("expression", "removed", "Removed code that tried to run in your CSS (not allowed for safety).", "")
		return
	} else if hasDisallowedURL(dec) {
		s.noteBadURL(dec)
		return
	}
	s.out.WriteString(name)
	s.out.WriteByte(':')
	s.out.WriteString(raw)
	s.out.WriteByte(';')
}

// serializeValue concatenates a declaration's value tokens. For animation / animation-name it
// prefixes every non-keyword ident with "ss-" so references resolve to the namespaced
// @keyframes (idempotent — an already ss- ident is left alone).
func serializeValue(canonProp string, vals []css.Token) string {
	if canonProp != "animation" && canonProp != "animation-name" {
		return tokensToString(vals)
	}
	var b strings.Builder
	for _, t := range vals {
		if t.TokenType == css.IdentToken {
			n := strings.ToLower(decodeCSS(string(t.Data)))
			if !animationKeywords[n] && !strings.HasPrefix(n, "ss-") {
				b.WriteString("ss-")
			}
		}
		b.Write(t.Data)
	}
	return b.String()
}

// --- url / scheme checks ---

// hasDisallowedURL reports whether the decoded+lowercased value contains a url() whose scheme
// is not https: or data:image/* (the only two we allow, matching img-src 'self' https: data:).
// Operating on the DECODED value defeats escape/case/whitespace obfuscation (e.g. \75rl(…),
// URL( JAVASCRIPT:… )). It errs toward dropping (a literal "url(" inside a content string is a
// rare, harmless false positive — dropping is safe).
func hasDisallowedURL(dec string) bool {
	for i := 0; ; {
		j := strings.Index(dec[i:], "url(")
		if j < 0 {
			return false
		}
		start := i + j + len("url(")
		inside := dec[start:]
		if end := strings.IndexByte(inside, ')'); end >= 0 {
			inside = inside[:end]
		}
		if !schemeAllowed(inside) {
			return true
		}
		i = start
	}
}

// schemeAllowed reports whether an (already decoded+lowercased) url() argument targets an
// allowed scheme. Empty, relative, //, http:, javascript:, vbscript:, file:, data:<non-image>
// all fail closed.
func schemeAllowed(inside string) bool {
	inside = strings.TrimSpace(inside)
	inside = strings.Trim(inside, "\"'")
	inside = strings.TrimSpace(inside)
	return strings.HasPrefix(inside, "https://") || strings.HasPrefix(inside, "data:image/")
}

// noteBadURL records a dropped url() — distinguishing an active-code scheme (javascript:/vbscript:)
// from a merely-unsafe link, so the scariest case gets the clearest owner-facing message.
func (s *cssScoper) noteBadURL(dec string) {
	if strings.Contains(dec, "javascript:") || strings.Contains(dec, "vbscript:") {
		s.note("url_script", "removed", "Removed code that tried to run in your CSS (not allowed for safety).", "")
		return
	}
	s.note("url_scheme", "removed", "Removed an unsafe link in your CSS (only https images are allowed).", "")
}

// hasDisallowedImageString closes the string-form image functions (image-set/image/cross-fade/src)
// whose string args are URLs carrying NO url() token — the url() scan alone misses them
// (security-auditor MINOR-1). It engages ONLY when such a function is present in the value (so a
// legit `content:"http://…"` text string is never touched), then rejects any string token whose
// scheme isn't the allowed https:// / data:image/*. Token-based (no fragile string parsing).
func hasDisallowedImageString(vals []css.Token) bool {
	hasImgFn := false
	for _, t := range vals {
		if t.TokenType == css.FunctionToken {
			fn := stripVendor(strings.ToLower(decodeCSS(strings.TrimSuffix(string(t.Data), "("))))
			if fn == "image-set" || fn == "image" || fn == "cross-fade" || fn == "src" {
				hasImgFn = true
				break
			}
		}
	}
	if !hasImgFn {
		return false
	}
	for _, t := range vals {
		if t.TokenType == css.StringToken && !schemeAllowed(strings.ToLower(decodeCSS(string(t.Data)))) {
			return true
		}
	}
	return false
}

// --- shared token helpers + closed sets ---

// forbiddenProps are declaration properties dropped outright (IE HTC / Firefox XBL / script).
var forbiddenProps = map[string]bool{
	"behavior": true, "-moz-binding": true, "-o-link": true, "-o-link-source": true, "-ms-behavior": true,
}

// shadowPseudos are shadow-DOM-piercing pseudos; a selector using one (after a ':') is dropped.
var shadowPseudos = map[string]bool{"host": true, "host-context": true, "part": true, "slotted": true}

// animationKeywords are the reserved words in an animation / animation-name value — anything
// else is treated as a @keyframes name and namespaced "ss-".
var animationKeywords = map[string]bool{
	"none": true, "inherit": true, "initial": true, "unset": true, "revert": true, "revert-layer": true,
	"normal": true, "reverse": true, "alternate": true, "alternate-reverse": true,
	"forwards": true, "backwards": true, "both": true, "running": true, "paused": true, "infinite": true,
	"linear": true, "ease": true, "ease-in": true, "ease-out": true, "ease-in-out": true,
	"step-start": true, "step-end": true,
}

func tokensToString(toks []css.Token) string {
	var b strings.Builder
	for _, t := range toks {
		b.Write(t.Data)
	}
	return b.String()
}

// snippetOf renders a short, display-safe fragment of a token run for a note (so the owner can
// spot which rule was adjusted). cleanSnippet strips '<' (the sole breakout char — never shown)
// and caps the length; a note is JSON→React text (auto-escaped), so it can never be a sink.
func snippetOf(toks []css.Token) string { return cleanSnippet(tokensToString(toks)) }

func cleanSnippet(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "<", ""))
	if len(s) > 60 {
		s = s[:60] + "…"
	}
	return s
}

func trimWS(toks []css.Token) []css.Token {
	for len(toks) > 0 && toks[0].TokenType == css.WhitespaceToken {
		toks = toks[1:]
	}
	for len(toks) > 0 && toks[len(toks)-1].TokenType == css.WhitespaceToken {
		toks = toks[:len(toks)-1]
	}
	return toks
}

// splitSelectors splits a selector list on TOP-LEVEL commas (depth 0), so a comma inside
// :is()/[attr] never splits a selector.
func splitSelectors(toks []css.Token) [][]css.Token {
	var parts [][]css.Token
	depth, start := 0, 0
	for i, t := range toks {
		switch t.TokenType {
		case css.LeftParenthesisToken, css.LeftBracketToken, css.FunctionToken:
			depth++
		case css.RightParenthesisToken, css.RightBracketToken:
			if depth > 0 {
				depth--
			}
		case css.CommaToken:
			if depth == 0 {
				parts = append(parts, toks[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, toks[start:])
}

// valueSelfTerminates reports whether a declaration value "self-terminates" — i.e. re-serializing
// it can't absorb following bytes on a re-parse. The lexer is lenient at EOF (an unterminated
// "abc / url(abc / unbalanced ( becomes a String/URL/paren token rather than an error), so such a
// value, once re-embedded mid-stream, would swallow the trailing ";}" and drift. Requiring closed
// strings/urls AND balanced ()/[] (and no brace/comment) keeps SanitizeCSS idempotent + well-formed.
func valueSelfTerminates(vals []css.Token) bool {
	depth := 0
	for _, t := range vals {
		switch t.TokenType {
		case css.BadStringToken, css.BadURLToken:
			return false
		case css.StringToken:
			if !closedString(t.Data) {
				return false
			}
		case css.URLToken:
			if !endsUnescaped(t.Data, ')') {
				return false
			}
		case css.LeftParenthesisToken, css.FunctionToken, css.LeftBracketToken:
			depth++
		case css.RightParenthesisToken, css.RightBracketToken:
			if depth--; depth < 0 {
				return false
			}
		case css.LeftBraceToken, css.RightBraceToken:
			return false // a structural brace in a value re-parses as a block → never valid
		case css.CommentToken:
			return false // a '/*' would eat following bytes as a comment on re-parse
		}
	}
	return depth == 0
}

// customValueSelfTerminates is the custom-property counterpart: the value is opaque raw text,
// so we re-lex it and apply the same self-termination check.
func customValueSelfTerminates(raw string) bool {
	l := css.NewLexer(parse.NewInputBytes([]byte(raw)))
	depth := 0
	for {
		tt, data := l.Next()
		switch tt {
		case css.ErrorToken:
			return depth == 0
		case css.BadStringToken, css.BadURLToken:
			return false
		case css.StringToken:
			if !closedString(data) {
				return false
			}
		case css.URLToken:
			if !endsUnescaped(data, ')') {
				return false
			}
		case css.LeftParenthesisToken, css.FunctionToken, css.LeftBracketToken:
			depth++
		case css.RightParenthesisToken, css.RightBracketToken:
			if depth--; depth < 0 {
				return false
			}
		case css.LeftBraceToken, css.RightBraceToken:
			return false
		case css.CommentToken:
			return false
		}
	}
}

// closedString reports whether a string token ends with an UNESCAPED matching quote.
func closedString(d []byte) bool {
	if len(d) < 2 || (d[0] != '"' && d[0] != '\'') {
		return false
	}
	return endsUnescaped(d, d[0])
}

// endsUnescaped reports whether d ends with ch preceded by an even number of backslashes
// (so the terminator is not itself escaped).
func endsUnescaped(d []byte, ch byte) bool {
	if len(d) == 0 || d[len(d)-1] != ch {
		return false
	}
	n := 0
	for i := len(d) - 2; i >= 0 && d[i] == '\\'; i-- {
		n++
	}
	return n%2 == 0
}

// endsOddBackslash reports whether s ends with an odd run of backslashes — a trailing escape
// that would consume the ';' we append (merging declarations) on re-parse.
func endsOddBackslash(s string) bool {
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func hasLtToken(toks []css.Token) bool {
	for _, t := range toks {
		if bytes.IndexByte(t.Data, '<') >= 0 {
			return true
		}
	}
	return false
}

// hasAtKeyword reports whether a selector carries a literal '@' — an @-keyword token OR a bare
// '@' delimiter. Neither is valid in a selector, so the rule is dropped. This also keeps
// SanitizeCSS single-pass idempotent: were a bare '@' kept, escaping a following '>' to "\3e "
// would make "@\3e " re-parse as an at-keyword on the next pass and then drop — a drift. (A '@'
// inside a string, e.g. [title="a@b"], is a StringToken, not caught here, and is fine.)
func hasAtKeyword(toks []css.Token) bool {
	for _, t := range toks {
		if t.TokenType == css.AtKeywordToken {
			return true
		}
		if t.TokenType == css.DelimToken && len(t.Data) == 1 && t.Data[0] == '@' {
			return true
		}
	}
	return false
}

func hasShadowPseudo(toks []css.Token) bool {
	for i, t := range toks {
		if t.TokenType != css.ColonToken || i+1 >= len(toks) {
			continue
		}
		if nt := toks[i+1]; nt.TokenType == css.IdentToken || nt.TokenType == css.FunctionToken {
			if shadowPseudos[strings.ToLower(decodeCSS(strings.TrimSuffix(string(nt.Data), "(")))] {
				return true
			}
		}
	}
	return false
}

// canonicalAtName lowercases an at-rule name and strips a vendor prefix, so @-webkit-keyframes
// classifies as "keyframes".
func canonicalAtName(name string) string {
	n := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "@")
	return stripVendor(n)
}

// stripVendor removes a leading -vendor- prefix (e.g. -webkit-animation → animation).
func stripVendor(n string) string {
	if strings.HasPrefix(n, "-") {
		if j := strings.IndexByte(n[1:], '-'); j >= 0 {
			return n[j+2:]
		}
	}
	return n
}

// namespaceKeyframes prefixes a @keyframes name with "ss-" (idempotent) so merchant keyframes
// can never clobber storefront-owned animation names.
func namespaceKeyframes(name string) string {
	if name == "" || strings.HasPrefix(strings.ToLower(name), "ss-") {
		return name
	}
	return "ss-" + name
}

// neutralizeAngles escapes every '<' to its CSS escape so the serialized stylesheet can contain
// no markup — the load-bearing postcondition of the whole cage (§2.4). Only '<' is escaped: a
// '<style>' is an HTML RAWTEXT element terminated ONLY by the literal '</style' sequence, which
// begins with '<'; a lone '>' with no preceding '<' begins no markup construct and is inert raw
// text (security-auditor S10 ruling, 2026-07-08). Keeping '>' lets the CSS child combinator
// (`a > b`) and range media (`@media (width > 600px)`) work — values that contain '>' are still
// dropped upstream (emitDeclaration / emitCustomProperty) for CSS well-formedness, so only a
// real selector/prelude combinator '>' ever survives to here.
func neutralizeAngles(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	return strings.ReplaceAll(s, "<", `\3c `)
}

// decodeCSS resolves CSS escapes to their logical characters for SECURITY CHECKS ONLY (scheme /
// keyword / property matching) — the emitted output keeps the merchant's original bytes, so an
// escape like \3c never becomes a literal '<'. Hex escapes (\26, \00003c ) and identity escapes
// (\: \/) are handled per CSS Syntax L3.
func decodeCSS(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		i++ // consume backslash
		if i >= len(s) {
			break // trailing backslash
		}
		if isHexByte(s[i]) {
			cp, n := 0, 0
			for i < len(s) && n < 6 && isHexByte(s[i]) {
				cp = cp*16 + hexVal(s[i])
				i++
				n++
			}
			if i < len(s) && isWSByte(s[i]) {
				i++ // one optional trailing whitespace terminates a hex escape
			}
			if cp == 0 {
				cp = 0xFFFD
			}
			b.WriteRune(rune(cp))
			continue
		}
		b.WriteByte(s[i]) // identity escape
		i++
	}
	return b.String()
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	default:
		return int(c-'A') + 10
	}
}

func isWSByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
