package obs

import (
	"net/url"
	"regexp"
	"strings"
)

// Redaction for stored request/response bodies. It runs in the background
// consumer (Writer.run), never on the request hot path.

const redacted = "[redacted]"

// sensitiveKeyParts mark a key as secret when they appear anywhere in it.
var sensitiveKeyParts = []string{
	"token", "secret", "password", "passwd", "signature", "authorization",
	"api_key", "api-key", "apikey", "consumer_key", "cookie", "credential",
}

// sensitiveKeysExact are secret only as the whole key: as substrings they would
// hit harmless keys ("country_code", "keyword", "shipping").
// endpoint / p256dh / auth / keys are a browser push subscription (a device
// credential), redacted wherever a body carries one.
var sensitiveKeysExact = map[string]bool{"code": true, "key": true, "otp": true, "pin": true, "cvv": true,
	"endpoint": true, "p256dh": true, "auth": true, "keys": true}

func sensitiveKey(k string) bool {
	k = strings.ToLower(strings.TrimSpace(k))
	if sensitiveKeysExact[k] {
		return true
	}
	for _, p := range sensitiveKeyParts {
		if strings.Contains(k, p) {
			return true
		}
	}
	return false
}

var (
	// "key": "string with \" escapes" | number | true | false | null
	jsonPairRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*:\s*("(?:[^"\\]|\\.)*"|-?\d[\d.eE+\-]*|true|false|null)`)
	// The same pair inside a JSON string that itself holds JSON: \"key\":\"value\".
	escapedPairRe = regexp.MustCompile(`\\"((?:[^"\\]|\\\\)*)\\"\s*:\s*(\\"(?:[^"\\]|\\\\)*\\"|-?\d[\d.eE+\-]*|true|false|null)`)
	// A sensitive key whose value is an array or object: the match ends at the
	// opening bracket; the value runs to its balancing bracket.
	jsonContainerRe    = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*:\s*[\[{]`)
	escapedContainerRe = regexp.MustCompile(`\\"((?:[^"\\]|\\\\)*)\\"\s*:\s*[\[{]`)
	// Phone-number candidates: 10+ digits, optionally after '+', with up to 3
	// separators (space, '-', '.', parentheses) between digits:
	// "+91 98765 43210", "98765  43210", "(987) 654-3210", "+91 (98765) 43210".
	phoneRunRe = regexp.MustCompile(`\+?\(?\d(?:[ .\-()]{0,3}\d){9,}`)
	digitRunRe = regexp.MustCompile(`\+?\d{10,}`)
)

// Redact masks sensitive values in a stored body: JSON pairs (string or scalar
// values, also JSON nested inside a string), form-urlencoded pairs, and phone
// numbers (all but the last 4 digits).
func Redact(s string) string {
	if s == "" {
		return s
	}
	s = redactContainers(s, jsonContainerRe, `"`+redacted+`"`, true)
	s = redactContainers(s, escapedContainerRe, `\"`+redacted+`\"`, false)
	s = redactPairs(s, jsonPairRe, `"`+redacted+`"`)
	s = redactPairs(s, escapedPairRe, `\"`+redacted+`\"`)
	if looksURLEncoded(s) {
		s = redactForm(s)
	}
	return maskPhones(s)
}

// redactPairs replaces the value (group 2) of every pair whose key (group 1) is sensitive.
func redactPairs(s string, re *regexp.Regexp, repl string) string {
	idx := re.FindAllStringSubmatchIndex(s, -1)
	if idx == nil {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range idx {
		if !sensitiveKey(s[m[2]:m[3]]) {
			continue
		}
		b.WriteString(s[last:m[4]])
		b.WriteString(repl)
		last = m[5]
	}
	b.WriteString(s[last:])
	return b.String()
}

// redactContainers replaces the whole array or object value of every sensitive
// key; brackets inside strings are skipped. quoted is true for plain JSON and
// false for JSON held inside a string, where every quote is written \".
// A value with no balancing bracket is redacted to the end of the body.
func redactContainers(s string, re *regexp.Regexp, repl string, quoted bool) string {
	var b strings.Builder
	last := 0
	for {
		m := re.FindStringSubmatchIndex(s[last:])
		if m == nil {
			break
		}
		keyStart, keyEnd, open := last+m[2], last+m[3], last+m[1]-1
		if !sensitiveKey(s[keyStart:keyEnd]) {
			b.WriteString(s[last : last+m[1]])
			last += m[1]
			continue
		}
		b.WriteString(s[last:open])
		b.WriteString(repl)
		last = containerEnd(s, open, quoted)
	}
	b.WriteString(s[last:])
	return b.String()
}

// containerEnd returns the index just past the bracket balancing s[open].
func containerEnd(s string, open int, quoted bool) int {
	depth, inStr := 0, false
	for i := open; i < len(s); i++ {
		c := s[i]
		if quoted {
			if inStr {
				if c == '\\' {
					i++
				} else if c == '"' {
					inStr = false
				}
				continue
			}
			if c == '"' {
				inStr = true
				continue
			}
		} else if c == '\\' && i+1 < len(s) {
			switch {
			case s[i+1] == '"':
				inStr = !inStr
				i++
			case s[i+1] == '\\' && inStr:
				// An inner escape (\\) escapes the next inner character, which is
				// itself written as \X (two bytes) or a plain byte.
				if i+2 < len(s) && s[i+2] == '\\' {
					i += 3
				} else {
					i += 2
				}
			default:
				i++
			}
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

// looksURLEncoded reports a form body: not JSON, and shaped like k=v(&k=v)*.
func looksURLEncoded(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" || t[0] == '{' || t[0] == '[' || strings.ContainsAny(t, " \n\"") {
		return false
	}
	return strings.Contains(t, "=")
}

func redactForm(s string) string {
	parts := strings.Split(s, "&")
	for i, p := range parts {
		k, _, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		dk, err := url.QueryUnescape(k)
		if err != nil {
			dk = k
		}
		if sensitiveKey(dk) {
			parts[i] = k + "=" + url.QueryEscape(redacted)
		}
	}
	return strings.Join(parts, "&")
}

// maskPhones keeps the last 4 digits of anything shaped like a phone number:
// an Indian mobile (10 digits from 6-9, with the 0 trunk or 91 prefix) or any
// +number, written plain or with separators. Unix timestamps (start with 1) and
// long ids stay readable. A separated run that is not a phone (two numbers next
// to each other) is checked again as plain digit runs.
func maskPhones(s string) string {
	return phoneRunRe.ReplaceAllStringFunc(s, func(m string) string {
		if out, ok := maskPhone(m); ok {
			return out
		}
		if !strings.ContainsAny(m, " .-()") {
			return m
		}
		return digitRunRe.ReplaceAllStringFunc(m, func(r string) string {
			out, _ := maskPhone(r)
			return out
		})
	})
}

// maskPhone masks every digit of m but the last 4 when m is a phone number.
func maskPhone(m string) (string, bool) {
	plus := strings.HasPrefix(m, "+")
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, m)
	isPhone := (len(digits) == 10 && digits[0] >= '6') ||
		(len(digits) == 11 && digits[0] == '0' && digits[1] >= '6') ||
		(len(digits) == 12 && strings.HasPrefix(digits, "91") && digits[2] >= '6') ||
		(plus && len(digits) >= 10 && len(digits) <= 15)
	if !isPhone {
		return m, false
	}
	b := []byte(m)
	keep := 4
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < '0' || b[i] > '9' {
			continue
		}
		if keep > 0 {
			keep--
			continue
		}
		b[i] = '*'
	}
	return string(b), true
}
