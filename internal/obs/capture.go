package obs

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// Body capture helpers, shared by the inbound middleware and the outbound
// RoundTripper. They only cut; the Writer cleans every stored string (clean.go).

// BodyCap is the max stored size of any captured request/response body. The full
// body is still read (so it can be forwarded); only the STORED copy is truncated.
const BodyCap = 8 * 1024

// CapBody returns at most BodyCap bytes of b, never ending inside a UTF-8
// character. Redaction and cleaning are deliberately NOT done here — they run
// later in the background consumer (Writer.run), keeping the request hot path to
// just a slice + enqueue.
func CapBody(b []byte) string {
	return string(dropPartialRune(b[:min(len(b), BodyCap)]))
}

// dropPartialRune drops a UTF-8 character cut short at the end of b.
func dropPartialRune(b []byte) []byte {
	for i := len(b) - 1; i >= 0 && i > len(b)-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			break
		}
	}
	return b
}

// CaptureContentType reports whether a body of this content-type is worth storing
// (skip binary uploads/downloads — images, video, octet-stream, multipart).
func CaptureContentType(ct string) bool {
	ct = strings.ToLower(ct)
	if ct == "" {
		return true // many JSON posts omit it; capture and let the cap bound it
	}
	for _, skip := range []string{"multipart/form-data", "application/octet-stream", "image/", "video/", "audio/", "application/pdf", "application/zip"} {
		if strings.Contains(ct, skip) {
			return false
		}
	}
	return true
}

// CapWriter is an io.Writer that retains only the first BodyCap bytes (used to Tee
// a response without buffering the whole thing). Writes never fail. String drops
// a character cut at the cap, like CapBody.
type CapWriter struct{ buf bytes.Buffer }

func (c *CapWriter) Write(p []byte) (int, error) {
	if remaining := BodyCap - c.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			c.buf.Write(p[:remaining])
		} else {
			c.buf.Write(p)
		}
	}
	return len(p), nil // report full length so the real writer isn't shortchanged
}

func (c *CapWriter) String() string { return string(dropPartialRune(c.buf.Bytes())) }
