package obs

import "strings"

// PhoneStyle picks how MaskPhone shows a phone number: only its last 4 digits
// are ever kept.
type PhoneStyle int

const (
	// PhoneLog is for log fields: "…3210"; fewer than 4 digits gives "…".
	PhoneLog PhoneStyle = iota
	// PhoneOwner is for owner-facing text (Meera): "•••• 3210"; fewer than 4
	// digits gives "customer".
	PhoneOwner
	// PhoneInPlace keeps the layout and masks every digit but the last 4 with
	// '*' ("+** ***** *3210"): used when redacting a phone inside free text.
	PhoneInPlace
)

// MaskPhone renders p in style, keeping only its last 4 digits. It does not
// decide whether p is a phone: callers pass one (redaction checks first).
func MaskPhone(p string, style PhoneStyle) string {
	if style == PhoneInPlace {
		return maskDigitsInPlace(p)
	}
	d := phoneDigits(p)
	tail := ""
	if len(d) >= 4 {
		tail = d[len(d)-4:]
	}
	switch style {
	case PhoneOwner:
		if tail == "" {
			return "customer"
		}
		return "•••• " + tail
	default:
		return "…" + tail
	}
}

// phoneDigits is s with every non-digit removed.
func phoneDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

func maskDigitsInPlace(s string) string {
	b := []byte(s)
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
	return string(b)
}
