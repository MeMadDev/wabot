package website

// Custom-CSS cage (S10) — the parser-driven traversal + selector scoping. Merchant CSS is DATA
// that restyles a sandboxed container, never code that runs. This is the ONLY trust boundary: it
// TOKENIZES the merchant's CSS with a real CSS-Syntax-L3 tokenizer (never substring-blacklists —
// that is the parser-differential anti-pattern embed.go warns against), SCOPES every selector
// under "#ss-store", DROPS every construct that can fetch/execute/exfiltrate, and RE-SERIALIZES
// from the parsed tree — so the only bytes that reach the page are style declarations the parser
// understood and the cage approved. The token-level value rules + leaf helpers live in
// customcss_value.go. See docs/plans/WEBSITE_V4_S10_CODE_CAGE_SPEC.md.
//
// Guarantees (fuzz-asserted in customcss_test.go): the output contains NO '<' for ANY input (the
// sole '</style>' breakout char — a lone '>' is inert RAWTEXT, so child combinators are kept); no
// @import/@charset/@namespace/@font-face survive; every top-level rule's selectors begin with
// "#ss-store"; the output re-parses cleanly; and SanitizeCSS is IDEMPOTENT (sanitize∘sanitize ==
// sanitize).

import (
	"fmt"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// StoreScopeID is the SINGLE Go↔TS coupling: the sanitizer prefixes every selector with
// "#"+StoreScopeID and the storefront renderer sets id="ss-store" on the storefront root
// <div> (SiteRenderer StoreChrome). The TSX literal MUST equal this string. Drift fails
// CLOSED — if the ids don't match the scoped CSS simply doesn't apply (never fail-open).
const StoreScopeID = "ss-store"

// scopeSelector is the id-selector form emitted in front of every scoped rule.
const scopeSelector = "#" + StoreScopeID

// Caps (§2.5). All fit under the 256 KiB config cap. maxCustomCSSBytes is checked on the RAW
// input first (hard reject over). Rule/nesting-depth overflow is a hard reject too; excess
// comma-selectors are dropped (clamp, not reject).
const (
	maxCustomCSSBytes     = 50 << 10 // 50 KiB on the raw input — hard reject over
	maxCSSRules           = 2000     // total style rules incl. those nested in at-rules
	maxSelectorsPerRule   = 32       // comma-separated selectors per rule — excess dropped
	maxAtRuleNestingDepth = 3        // e.g. @media > @supports > @container — deeper rejected
)

// CustomCSSByteLimit is maxCustomCSSBytes exported for the preview handler's response (so the
// editor can show the "N / 50 KB" counter and the over-limit message).
func CustomCSSByteLimit() int { return maxCustomCSSBytes }

// CSSNote is one human-facing adjustment the sanitizer made, for the editor's "we adjusted N
// things for safety" honesty card. Its JSON matches the frontend CssNote type EXACTLY. Notes are
// de-duplicated by Code (Count carries how many times it happened), so three @imports collapse to
// one note with Count:3 instead of under-reporting.
type CSSNote struct {
	Code     string `json:"code"`              // stable slug (e.g. "font_import", "child ok" n/a, "url_scheme")
	Severity string `json:"severity"`          // "removed" | "rescoped" | "skipped" | "info"
	Message  string `json:"message"`           // owner-facing, specific
	Snippet  string `json:"snippet,omitempty"` // the offending selector/value fragment (<-stripped, capped)
	Count    int    `json:"count,omitempty"`   // how many times this happened (≥1)
}

// SanitizeCSS parses raw merchant CSS, scopes every selector under "#"+StoreScopeID, drops
// forbidden at-rules/declarations/url-schemes, neutralizes '<' (the only breakout char), and
// re-serializes from the parse tree. Deterministic; no LLM; no network.
//
//	safe  — scoped, breakout-free CSS ("" when input is empty/all-dropped)
//	notes — structured CSSNotes for the editor's honesty card
//	err   — ONLY on hard-reject: raw > maxCustomCSSBytes, or > rule/nesting caps
func SanitizeCSS(raw string) (safe string, notes []CSSNote, err error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil, nil
	}
	if len(raw) > maxCustomCSSBytes { // the 50 KiB cap applies to the RAW input only
		return "", nil, fmt.Errorf("custom CSS is too large (%dKB, max %dKB) — please shorten it",
			len(raw)/1024, maxCustomCSSBytes/1024)
	}
	safe, notes, err = sanitizeOnce(raw)
	if err != nil {
		return "", nil, err
	}
	// Converge to a fixed point. The '<' neutralization (§2.4) escapes to "\3c ", whose
	// significant trailing space can shift a token boundary when it lands at a re-parse edge.
	// A couple of extra passes settle that. Termination is guaranteed: pass 1 removes EVERY
	// literal '<' so no later pass can re-introduce one, and each pass only drops/settles
	// (monotone) — so this stabilizes fast and SanitizeCSS(x) is always a true fixed point
	// (⇒ SanitizeCSS∘SanitizeCSS == SanitizeCSS). Notes come from pass 1 (what the merchant's
	// input lost); later passes settle escapes only.
	for i := 0; i < 8; i++ {
		next, _, err2 := sanitizeOnce(safe)
		if err2 != nil {
			return "", nil, err2
		}
		if next == safe {
			break
		}
		safe = next
	}
	return safe, notes, nil
}

// sanitizeOnce runs one tokenize→scope→re-serialize pass (the rule/nesting caps apply here; the
// raw-size cap is enforced once by SanitizeCSS on the original input).
func sanitizeOnce(in string) (string, []CSSNote, error) {
	s := &cssScoper{
		p:       css.NewParser(parse.NewInputBytes([]byte(in)), false),
		noteIdx: map[string]int{},
		// iterCap bounds the total grammar events so a pathological/looping input can never
		// hang the sanitizer; normal CSS is orders of magnitude under it.
		iterCap: 8*len(in) + 10000,
	}
	s.process(0, false, true)
	if s.reject != nil {
		return "", nil, s.reject
	}
	// The '</style>' breakout guard, layer 2 (§2.4): unconditionally neutralize every residual
	// '<' so no </style> can appear — belt-and-suspenders on top of the token-level drops. This
	// also makes the same <style> safe to render in the editor preview on the privileged
	// app.smartseller.in origin. Only '<' is escaped (a lone '>' is inert in RAWTEXT), so child
	// combinators `a > b` and range media survive; value-level '>' was already dropped upstream.
	return strings.TrimSpace(neutralizeAngles(s.out.String())), s.notes, nil
}

// cssScoper carries the streaming re-serialization state. The parser is a grammar-event
// stream (Begin/End pairs denote nesting); we walk it with recursive descent and emit
// sanitized bytes in stream order, ALWAYS closing every block we open so a parser desync can
// never unbalance the output (only ever produce inert CSS, never markup).
type cssScoper struct {
	p       *css.Parser
	out     strings.Builder
	notes   []CSSNote
	noteIdx map[string]int // note Code → index in notes (dedup + Count)
	rules   int
	iters   int
	iterCap int
	done    bool  // underlying reader exhausted (EOF/read error)
	reject  error // hard-reject (size/rule/nesting cap) — discards all output
}

// note records ONE adjustment for the honesty card. It de-dups by code: a repeat increments the
// existing note's Count (so N @imports → one note, Count N) rather than adding a blank duplicate.
func (s *cssScoper) note(code, severity, message, snippet string) {
	if i, ok := s.noteIdx[code]; ok {
		s.notes[i].Count++
		return
	}
	s.noteIdx[code] = len(s.notes)
	s.notes = append(s.notes, CSSNote{Code: code, Severity: severity, Message: message, Snippet: cleanSnippet(snippet), Count: 1})
}

// tick advances the iteration guard, returning false when the cap is hit (hard reject).
func (s *cssScoper) tick() bool {
	s.iters++
	if s.iters > s.iterCap {
		s.reject = fmt.Errorf("custom CSS could not be processed — please simplify it")
		return false
	}
	return true
}

// process reads a rule LIST (the top level, an @media/@supports/@container/@layer body, or a
// @keyframes body) until its terminating End grammar (or EOF at the top level). inKeyframes
// suppresses selector scoping for the inner keyframe stops (0%, from, to). top=true is the
// stylesheet root, where a recoverable parse error is resynced past rather than unwound.
func (s *cssScoper) process(depth int, inKeyframes, top bool) {
	for {
		if s.done || s.reject != nil {
			return
		}
		if !s.tick() {
			return
		}
		gt, _, data := s.p.Next()
		switch gt {
		case css.ErrorGrammar:
			if !s.p.HasParseError() {
				s.done = true // EOF / read error
				return
			}
			if top {
				continue // recoverable → resync to the next top-level rule (keep the rest)
			}
			return // recoverable inside a block → let the parent continue
		case css.EndAtRuleGrammar, css.EndRulesetGrammar:
			return // this level's terminator
		case css.BeginRulesetGrammar:
			s.handleRuleset(depth, inKeyframes)
		case css.BeginAtRuleGrammar:
			s.handleAtRule(depth, string(data), inKeyframes)
		case css.AtRuleGrammar:
			s.handleNoBlockAtRule(string(data))
		default:
			continue // Comment / CDO-CDC token / stray declaration at list level → drop
		}
	}
}

// handleRuleset scopes one style rule's selector and re-emits it wrapping its sanitized
// declaration body. A rule whose selectors ALL drop (shadow-DOM piercing, '<', scope escape)
// emits nothing; its body is consumed silently.
func (s *cssScoper) handleRuleset(depth int, inKeyframes bool) {
	s.rules++
	if s.rules > maxCSSRules {
		s.reject = fmt.Errorf("custom CSS has too many rules (max %d) — please simplify it", maxCSSRules)
		return
	}
	sel := s.p.Values()
	var scoped string
	keep := true
	if inKeyframes {
		scoped = strings.TrimSpace(tokensToString(sel)) // keyframe stop (0%/from/to) — never scoped
		keep = scoped != ""
	} else {
		scoped, keep = s.scopeSelectorList(sel)
	}
	if keep {
		s.out.WriteString(scoped)
		s.out.WriteByte('{')
		s.rulesetBody(true)
		s.out.WriteByte('}')
		s.out.WriteByte('\n')
	} else {
		s.rulesetBody(false)
	}
}

// rulesetBody consumes a style rule's declaration list until EndRulesetGrammar, emitting each
// kept declaration when keep is true. Nested rules / at-rules (CSS nesting) are DROPPED in v1
// (safe + bounded). A recoverable parse error means the parser dropped a malformed/unsafe
// declaration (e.g. a BadURL from url(javascript:…)) — we note it and keep reading the rule.
func (s *cssScoper) rulesetBody(keep bool) {
	for {
		if s.done || s.reject != nil {
			return
		}
		if !s.tick() {
			return
		}
		gt, _, data := s.p.Next()
		switch gt {
		case css.ErrorGrammar:
			if !s.p.HasParseError() {
				s.done = true
				return
			}
			if keep {
				// The classic url(javascript:alert(1)) payload tokenizes as a BadURL (parens
				// inside), landing here rather than emitDeclaration — so detect the active-code
				// scheme in the errored value to give the scariest case its clearest message.
				if dec := strings.ToLower(decodeCSS(tokensToString(s.p.Values()))); strings.Contains(dec, "javascript:") || strings.Contains(dec, "vbscript:") {
					s.note("url_script", "removed", "Removed code that tried to run in your CSS (not allowed for safety).", "")
				} else {
					s.note("bad_value", "removed", "Removed an unsafe or malformed value.", "")
				}
			}
			continue
		case css.EndRulesetGrammar:
			return
		case css.DeclarationGrammar:
			if keep {
				s.emitDeclaration(string(data), s.p.Values())
			}
		case css.CustomPropertyGrammar:
			if keep {
				s.emitCustomProperty(string(data), s.p.Values())
			}
		case css.BeginRulesetGrammar:
			if keep {
				s.note("nesting_unsupported", "skipped", "Removed a nested rule (CSS nesting isn't supported yet).", "")
			}
			s.skipBlock()
		case css.BeginAtRuleGrammar:
			if keep {
				s.note("nested_atrule", "skipped", "Removed a nested at-rule.", "")
			}
			s.skipBlock()
		default:
			continue
		}
	}
}

// handleAtRule handles a block at-rule ("@name … { … }"). @media/@supports/@container/@layer
// are KEPT and recursed (inner selectors scoped, nesting-depth capped); @keyframes is KEPT
// with its name namespaced "ss-"; everything else (@font-face/@page/@document/@apply/unknown)
// is DROPPED whole. We always emit the matching close brace after the recursion so the output
// stays balanced regardless of parser state.
func (s *cssScoper) handleAtRule(depth int, name string, inKeyframes bool) {
	switch canon := canonicalAtName(name); canon {
	case "media", "supports", "container", "layer":
		if depth+1 > maxAtRuleNestingDepth {
			s.reject = fmt.Errorf("custom CSS is nested too deeply (max %d levels) — please simplify it", maxAtRuleNestingDepth)
			return
		}
		s.out.WriteString(name)
		if prelude := strings.TrimSpace(tokensToString(s.p.Values())); prelude != "" {
			s.out.WriteByte(' ')
			s.out.WriteString(prelude)
		}
		s.out.WriteByte('{')
		s.process(depth+1, false, false)
		s.out.WriteString("}\n")
	case "keyframes":
		if depth+1 > maxAtRuleNestingDepth {
			s.reject = fmt.Errorf("custom CSS is nested too deeply (max %d levels) — please simplify it", maxAtRuleNestingDepth)
			return
		}
		s.out.WriteString(name)
		s.out.WriteByte(' ')
		s.out.WriteString(namespaceKeyframes(strings.TrimSpace(tokensToString(s.p.Values()))))
		s.out.WriteByte('{')
		s.process(depth+1, true, false) // inner keyframe stops are NOT scoped
		s.out.WriteString("}\n")
	default:
		s.noteAtRuleDropped(canon)
		s.skipBlock()
	}
}

// noteAtRuleDropped records a dropped at-rule. @import / @font-face point the owner at the curated
// Theme font picker (the common "I tried to load a font" case); other at-rules get a per-name note.
func (s *cssScoper) noteAtRuleDropped(canon string) {
	if canon == "import" || canon == "font-face" {
		s.note("font_import", "removed", "Removed @"+canon+" — to use a custom font, choose one in Theme → Fonts.", "")
		return
	}
	s.note("at_"+canon, "removed", "Removed @"+canon+" (not supported for safety).", "")
}

// handleNoBlockAtRule handles a statement at-rule ("@name …;"). Only "@layer <names>;" (layer
// ordering — no selectors, no url) is kept; @import/@charset/@namespace/unknown are DROPPED.
func (s *cssScoper) handleNoBlockAtRule(name string) {
	if canonicalAtName(name) == "layer" {
		s.out.WriteString(name)
		if prelude := strings.TrimSpace(tokensToString(s.p.Values())); prelude != "" {
			s.out.WriteByte(' ')
			s.out.WriteString(prelude)
		}
		s.out.WriteString(";\n")
		return
	}
	s.noteAtRuleDropped(canonicalAtName(name))
}

// skipBlock consumes a balanced block (called right after its Begin* grammar was read, so the
// brace depth starts at 1) WITHOUT emitting — used to drop @font-face/@page/CSS-nesting bodies.
func (s *cssScoper) skipBlock() {
	depth := 1
	for depth > 0 {
		if s.done || s.reject != nil {
			return
		}
		if !s.tick() {
			return
		}
		switch gt, _, _ := s.p.Next(); gt {
		case css.BeginRulesetGrammar, css.BeginAtRuleGrammar:
			depth++
		case css.EndRulesetGrammar, css.EndAtRuleGrammar:
			depth--
		case css.ErrorGrammar:
			if !s.p.HasParseError() {
				s.done = true
				return
			}
		}
	}
}

// --- selector scoping ---

// scopeSelectorList splits a rule's selector list at the token level (never on the ',' byte),
// scopes every complex selector under #ss-store, and re-joins. Returns keep=false when every
// selector dropped (so the whole rule is skipped). Excess selectors past the cap are dropped.
func (s *cssScoper) scopeSelectorList(sel []css.Token) (string, bool) {
	parts := splitSelectors(sel)
	if len(parts) > maxSelectorsPerRule {
		parts = parts[:maxSelectorsPerRule]
		s.note("selector_cap", "info", "Kept the first 32 selectors in a rule.", "")
	}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if scoped, ok := s.scopeComplex(part); ok {
			out = append(out, scoped)
		}
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, ","), true
}

// scopeComplex scopes ONE complex selector. It drops (ok=false) a selector that contains '<'
// (never valid — a </style> breakout attempt), pierces the shadow DOM (:host/::part/…), or —
// after scoping — could still escape the store subtree via a sibling combinator on the root.
// Otherwise it remaps a leading html/body/:root to #ss-store, or prefixes "#ss-store " as a
// descendant, and re-serializes from tokens (a stray '}' can never survive to close our scope).
func (s *cssScoper) scopeComplex(toks []css.Token) (string, bool) {
	toks = trimWS(toks)
	if len(toks) == 0 {
		return "", false
	}
	if hasLtToken(toks) || hasAtKeyword(toks) {
		s.note("invalid_selector", "removed", "Removed an invalid selector.", snippetOf(toks))
		return "", false
	}
	if hasShadowPseudo(toks) {
		s.note("shadow_selector", "removed", "Removed a shadow-DOM selector (:host / ::part).", snippetOf(toks))
		return "", false
	}
	if isRootRemap(toks) {
		s.note("rescoped_root", "rescoped", "Scoped body / html / :root to your storefront.", "")
	}
	scoped := applyScope(toks)
	if escapesScope(scoped) {
		s.note("scope_escape", "skipped", "Removed a selector that could reach outside your store.", snippetOf(toks))
		return "", false
	}
	return tokensToString(scoped), true
}

// isRootRemap reports whether the FIRST compound of a trimmed selector is html/body/:root — the
// case applyScope remaps to #ss-store (so we can surface a "rescoped" note; matches applyScope).
func isRootRemap(toks []css.Token) bool {
	if len(toks) == 0 {
		return false
	}
	first := toks[0]
	if first.TokenType == css.ColonToken && len(toks) >= 2 &&
		toks[1].TokenType == css.IdentToken && strings.EqualFold(decodeCSS(string(toks[1].Data)), "root") {
		return true
	}
	if first.TokenType == css.IdentToken {
		if n := strings.ToLower(decodeCSS(string(first.Data))); n == "html" || n == "body" {
			return true
		}
	}
	return false
}

// hashToken / wsToken are the synthetic tokens the scoper injects (a real #ss-store id token
// and a descendant-combinator space) so the scoped selector is analysed + serialized uniformly.
func hashToken() css.Token { return css.Token{TokenType: css.HashToken, Data: []byte(scopeSelector)} }
func wsToken() css.Token   { return css.Token{TokenType: css.WhitespaceToken, Data: []byte(" ")} }

// applyScope rewrites a trimmed complex selector so it is rooted at #ss-store. A selector
// already led by #ss-store is left as-is (idempotency); a leading html/body/:root is REMAPPED
// to #ss-store (so body{…} styles the store root, never the real document/CRM body); anything
// else — including a bare '*' — is PREFIXED with a descendant "#ss-store " (which is always
// escape-safe, since everything after a descendant combinator stays inside the subtree).
func applyScope(toks []css.Token) []css.Token {
	first := toks[0]
	if first.TokenType == css.HashToken && string(first.Data) == scopeSelector {
		return toks // already scoped
	}
	if first.TokenType == css.ColonToken && len(toks) >= 2 &&
		toks[1].TokenType == css.IdentToken && strings.EqualFold(decodeCSS(string(toks[1].Data)), "root") {
		return append([]css.Token{hashToken()}, toks[2:]...) // :root → #ss-store
	}
	if first.TokenType == css.IdentToken {
		if n := strings.ToLower(decodeCSS(string(first.Data))); n == "html" || n == "body" {
			return append([]css.Token{hashToken()}, toks[1:]...) // html|body → #ss-store
		}
	}
	return append([]css.Token{hashToken(), wsToken()}, toks...) // descendant-prefix
}

// escapesScope reports whether a scoped selector could still match OUTSIDE #ss-store. The only
// way is a SIBLING combinator ('+'/'~') applied to the root compound (e.g. `body ~ x` → remapped
// `#ss-store ~ x`, or a prefixed `+x` → `#ss-store +x` — a leading combinator overrides the
// descendant space we inject, so the space is NOT a real descendant combinator). We therefore
// examine the FIRST combinator RUN after the root compound (CSS whitespace around an explicit
// combinator is insignificant): a descendant (space only) or child ('>') keeps every match
// inside the subtree — safe; any '+'/'~' in that run escapes. Attribute/functional '~'/'+'
// (inside []/()) are ignored via depth tracking.
func escapesScope(toks []css.Token) bool {
	depth := 0
	atCombinator := func(t css.Token) bool {
		if depth != 0 {
			return false
		}
		if t.TokenType == css.WhitespaceToken {
			return true
		}
		if t.TokenType == css.DelimToken && len(t.Data) == 1 {
			switch t.Data[0] {
			case '>', '+', '~':
				return true
			}
		}
		return false
	}
	step := func(t css.Token) {
		switch t.TokenType {
		case css.LeftParenthesisToken, css.LeftBracketToken, css.FunctionToken:
			depth++
		case css.RightParenthesisToken, css.RightBracketToken:
			if depth > 0 {
				depth--
			}
		}
	}
	i := 0
	for i < len(toks) && !atCombinator(toks[i]) { // skip the root compound
		step(toks[i])
		i++
	}
	for i < len(toks) && atCombinator(toks[i]) { // scan the first combinator run
		if t := toks[i]; t.TokenType == css.DelimToken && (t.Data[0] == '+' || t.Data[0] == '~') {
			return true
		}
		i++
	}
	return false
}
