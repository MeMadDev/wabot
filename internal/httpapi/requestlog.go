package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/memaddev/wabot/internal/obs"
)

// Inbound request logging (ADMIN_TASKS_LOGGING_PLAN.md Part B).
//
// obsBase runs globally (after RequestID): it stamps the correlation id on the
// context for outbound-call correlation, and logs webhooks + the public surface.
// It deliberately skips /api (logged with identity by obsAPI, after auth) and
// /healthz (noisy keep-alive pings).
//
// obsAPI runs inside adminRoutes after requireAuth, so it can attach the caller's
// email / owner / workspace to each /api row.

const webhookBodyCap = 8 * 1024 // 8 KB redacted-payload cap

func (s *Server) obsBase(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Stamp the correlation id so outbound calls made while handling this
		// request can be tied back to it.
		reqID := middleware.GetReqID(r.Context())
		r = r.WithContext(obs.WithRequestID(r.Context(), reqID))

		path := r.URL.Path
		if path == "/healthz" || strings.HasPrefix(path, "/api/") || path == "/api" {
			next.ServeHTTP(w, r) // healthz skipped; /api handled by obsAPI after auth
			return
		}
		s.logInbound(next, w, r, false)
	})
}

func (s *Server) obsAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.logInbound(next, w, r, true)
	})
}

// logInbound times the request, captures status/bytes (and a redacted body for
// webhooks), then enqueues a row. Never blocks the request.
func (s *Server) logInbound(next http.Handler, w http.ResponseWriter, r *http.Request, identity bool) {
	if s.obslog == nil {
		next.ServeHTTP(w, r)
		return
	}
	start := time.Now()
	ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

	kind, source := classify(r.URL.Path)

	var body string
	if kind == "webhook" {
		body = captureBody(r)
	}

	next.ServeHTTP(ww, r)

	rec := obs.RequestLog{
		TS:        start,
		RequestID: middleware.GetReqID(r.Context()),
		Kind:      kind,
		Method:    r.Method,
		Path:      r.URL.Path,
		Status:    ww.Status(),
		LatencyMS: int(time.Since(start).Milliseconds()),
		BytesOut:  ww.BytesWritten(),
		IP:        clientIP(r),
		UserAgent: trim(r.UserAgent(), 256),
		Source:    source,
		Body:      body,
	}
	if rec.Status == 0 {
		rec.Status = http.StatusOK // WrapResponseWriter reports 0 when WriteHeader wasn't called
	}
	if identity {
		rec.Kind = "api"
		rec.Email = emailFromCtx(r.Context())
		rec.OwnerID = ownerFromCtx(r.Context())
		rec.WorkspaceID = workspaceFromCtx(r.Context())
	}
	s.obslog.WriteRequest(rec)
}

// classify derives the log kind + webhook source from the path.
func classify(path string) (kind, source string) {
	switch {
	case path == "/webhook":
		return "webhook", "meta"
	case strings.Contains(path, "/webhook"):
		return "webhook", sourceFromPath(path)
	case strings.HasPrefix(path, "/public/"):
		return "public", ""
	default:
		return "public", ""
	}
}

func sourceFromPath(path string) string {
	p := strings.ToLower(path)
	switch {
	case strings.Contains(p, "razorpay"):
		return "razorpay"
	case strings.Contains(p, "cashfree"):
		return "cashfree"
	case strings.Contains(p, "shiprocket"):
		return "shiprocket"
	case strings.Contains(p, "nimbuspost"):
		return "nimbuspost"
	case strings.Contains(p, "billing"):
		return "billing"
	default:
		return "webhook"
	}
}

// captureBody reads the request body (so the handler still sees it), and returns
// a size-capped, redacted copy for the log.
func captureBody(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1 MB safety read
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw)) // restore for the handler
	if err != nil {
		return ""
	}
	b := raw
	if len(b) > webhookBodyCap {
		b = b[:webhookBodyCap]
	}
	return redactSecrets(string(b))
}

// redactSecrets masks values of obviously-sensitive JSON keys (token/secret/
// password/key/signature) so stored webhook payloads never leak credentials.
var secretRe = regexp.MustCompile(`(?i)"([^"]*(?:token|secret|password|signature|api[_-]?key|auth)[^"]*)"\s*:\s*"[^"]*"`)

func redactSecrets(s string) string {
	return secretRe.ReplaceAllString(s, `"$1":"[redacted]"`)
}

func trim(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
