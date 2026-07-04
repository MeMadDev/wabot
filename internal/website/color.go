package website

// CSS-injection defense for authored colours. Every scheme role colour and the legacy
// primary/accent are concatenated into a CSS `background` shorthand / custom property on
// the storefront, so a stored value like `#fff), url(https://attacker/beacon.png` would
// render a valid 2-layer background and beacon every visitor's IP from the trusted store.
// The editor UI can't be trusted (a raw PUT bypasses it), so Validate() must strip any
// value that isn't a PURE colour token to a safe default. safeColor is that cage; it is
// applied to all 7 scheme roles (scheme.go sanitizeColors) + legacy primary/accent.

import "strings"

// safeColor returns c UNCHANGED when it is a strict colour token (a #rgb/#rrggbb hex or
// a well-formed rgb()/rgba()), else the fallback. Returning the original on success keeps
// an already-valid legacy colour byte-identical (it is never rewritten); only an unsafe
// value is replaced — so no injection char (`)`, `url(`, `;`, `/*`, whitespace splits)
// can survive into the rendered CSS.
func safeColor(c, fallback string) string {
	if isSafeColor(c) {
		return c
	}
	return fallback
}

// isSafeColor reports whether c is a colour token safe to concatenate into CSS: a hex
// colour or an rgb()/rgba() whose inner text is purely numeric punctuation. Anything
// else (letters outside the function name, parens, semicolons, comment or url() syntax)
// is rejected — those are the only ways to break out of a CSS value.
func isSafeColor(c string) bool {
	c = strings.TrimSpace(c)
	if c == "" {
		return false
	}
	return isHexColor(c) || isRGBFunc(c)
}

// isHexColor accepts #rgb or #rrggbb (the forms schemes + looks use). Hex digits alone
// can never carry an injection payload.
func isHexColor(c string) bool {
	if !strings.HasPrefix(c, "#") {
		return false
	}
	h := c[1:]
	if len(h) != 3 && len(h) != 6 {
		return false
	}
	for _, r := range h {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

// isRGBFunc accepts rgb(...)/rgba(...) whose body contains ONLY digits, dots, commas,
// percent signs and spaces — so a closing paren followed by `, url(...)`, a `;`, a `/*`
// comment or any letter cannot pass. Requires ≥2 commas (a real 3/4-component colour),
// rejecting empty/degenerate `rgb()`.
func isRGBFunc(c string) bool {
	lc := strings.ToLower(c)
	var inner string
	switch {
	case strings.HasPrefix(lc, "rgba(") && strings.HasSuffix(c, ")"):
		inner = c[len("rgba(") : len(c)-1]
	case strings.HasPrefix(lc, "rgb(") && strings.HasSuffix(c, ")"):
		inner = c[len("rgb(") : len(c)-1]
	default:
		return false
	}
	for _, r := range inner {
		if !(r >= '0' && r <= '9') && r != '.' && r != ',' && r != '%' && r != ' ' {
			return false
		}
	}
	return strings.Count(inner, ",") >= 2
}

// sanitizeColors clamps every one of a scheme's 7 role colours to a safe token, each
// falling back to that role's synthesized default when unsafe. Runs BEFORE clampContrast
// (scheme.go) so the contrast maths sees real colours. A scheme authored entirely with
// valid hex/rgba is unchanged (the curated looks pass untouched); only an injection
// attempt is scrubbed. The border role legitimately uses rgba(), which isRGBFunc allows.
func (s *Scheme) sanitizeColors() {
	s.Background = safeColor(s.Background, synthBackground)
	s.Heading = safeColor(s.Heading, synthHeading)
	s.Text = safeColor(s.Text, synthText)
	s.Button = safeColor(s.Button, defaultPrimary)
	s.OnButton = safeColor(s.OnButton, synthOnButton)
	s.Accent = safeColor(s.Accent, defaultAccent)
	s.Border = safeColor(s.Border, synthBorder)
}
