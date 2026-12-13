package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/memaddev/wabot/internal/obs"
	"github.com/memaddev/wabot/internal/textcap"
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

	// Capture the request body + tee the response body (redacted, capped).
	var reqBody string
	var respCap *obs.CapWriter
	if s.captureBodies && !noBodyCapturePath(r.URL.Path) {
		reqBody = captureBody(r)
		respCap = &obs.CapWriter{}
		ww.Tee(respCap)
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
		UserAgent: textcap.Bytes(r.UserAgent(), maxUserAgentBytes),
		Source:    source,
		Body:      reqBody,
	}
	if respCap != nil {
		rec.RespBody = respCap.String() // redacted later in the background consumer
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

// noBodyCapturePath lists routes whose bodies are not stored: the log viewer
// (its responses are other rows' bodies), the admin users list (PII), and owner
// notifications (push subscriptions are device credentials; the bell holds
// customer names and messages), owner and admin side.
func noBodyCapturePath(path string) bool {
	return strings.HasPrefix(path, "/api/admin/logs/") || path == "/api/admin/users" ||
		strings.HasPrefix(path, "/api/admin/users/") ||
		path == "/api/notifications" || strings.HasPrefix(path, "/api/notifications/") ||
		adminNotificationsPath(path)
}

// adminNotificationsPath matches /api/admin/workspaces/{id}/notifications[/…].
func adminNotificationsPath(path string) bool {
	rest, ok := strings.CutPrefix(path, "/api/admin/workspaces/")
	if !ok {
		return false
	}
	_, tail, ok := strings.Cut(rest, "/")
	return ok && (tail == "notifications" || strings.HasPrefix(tail, "notifications/"))
}

// captureBody returns a copy of the first obs.BodyCap bytes of the request body
// for the log. The handler still reads the whole body: the captured prefix is
// put back in front of the unread remainder. Binary content-types are skipped.
func captureBody(r *http.Request) string {
	if r.Body == nil || r.Body == http.NoBody || !obs.CaptureContentType(r.Header.Get("Content-Type")) {
		return ""
	}
	prefix, err := io.ReadAll(io.LimitReader(r.Body, obs.BodyCap))
	r.Body = prefixedBody{Reader: io.MultiReader(bytes.NewReader(prefix), r.Body), Closer: r.Body}
	if err != nil {
		return ""
	}
	return obs.CapBody(prefix)
}

// prefixedBody replays a read prefix, then the rest of the original body; Close
// closes the original.
type prefixedBody struct {
	io.Reader
	io.Closer
}

// maxUserAgentBytes caps the stored User-Agent header.
const maxUserAgentBytes = 256
