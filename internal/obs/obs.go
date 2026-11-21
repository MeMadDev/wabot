// Package obs is the observability layer (ADMIN_TASKS_LOGGING_PLAN.md Part B):
// it defines the log record types, an async non-blocking Writer that batches
// rows to a Store, context helpers for correlation, and an http.RoundTripper
// that logs every outbound third-party call. It is a leaf package (imports only
// the stdlib) so both internal/llm and internal/bot can depend on it without a
// cycle.
package obs

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/safego"
)

// ── Log record types ──────────────────────────────────────────────────────────

// RequestLog is one inbound HTTP request (API call or webhook).
type RequestLog struct {
	ID          int64     `json:"id"`
	TS          time.Time `json:"ts"`
	RequestID   string    `json:"request_id"`
	Kind        string    `json:"kind"` // api | webhook | public
	Method      string    `json:"method"`
	Path        string    `json:"path"`
	Status      int       `json:"status"`
	LatencyMS   int       `json:"latency_ms"`
	BytesOut    int       `json:"bytes_out"`
	IP          string    `json:"ip"`
	UserAgent   string    `json:"user_agent"`
	Email       string    `json:"email"`
	OwnerID     string    `json:"owner_id"`
	WorkspaceID string    `json:"workspace_id"`
	Source      string    `json:"source"` // webhook source: meta|razorpay|...
	Error       string    `json:"error"`
	Body        string    `json:"body"`          // inbound request body (redacted, capped)
	RespBody    string    `json:"response_body"` // our response body (redacted, capped)
}

// OutboundLog is one outbound third-party HTTP call.
type OutboundLog struct {
	ID        int64     `json:"id"`
	TS        time.Time `json:"ts"`
	RequestID string    `json:"request_id"`
	Provider  string    `json:"provider"`
	Host      string    `json:"host"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Status    int       `json:"status"`
	LatencyMS int       `json:"latency_ms"`
	Error     string    `json:"error"`
	ReqBody   string    `json:"request_body"`  // what we sent (redacted, capped)
	RespBody  string    `json:"response_body"` // what they returned (redacted, capped)
}

// AICallLog is one LLM call (per-call detail; complements aggregate bot_usage).
type AICallLog struct {
	ID           int64     `json:"id"`
	TS           time.Time `json:"ts"`
	RequestID    string    `json:"request_id"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
	Purpose      string    `json:"purpose"`
	BotID        string    `json:"bot_id"`
	WorkspaceID  string    `json:"workspace_id"`
	PromptTokens int       `json:"prompt_tokens"`
	OutputTokens int       `json:"output_tokens"`
	TotalTokens  int       `json:"total_tokens"`
	CostMicros   int64     `json:"cost_micros"`
	LatencyMS    int       `json:"latency_ms"`
	Success      bool      `json:"success"`
	Error        string    `json:"error"`
}

// Store persists batches of log rows. Implemented by bot.PostgresStore.
type Store interface {
	InsertRequestLogs(ctx context.Context, rows []RequestLog) error
	InsertOutboundLogs(ctx context.Context, rows []OutboundLog) error
	InsertAICallLogs(ctx context.Context, rows []AICallLog) error
}

// ── Context helpers (correlation + AI metadata) ─────────────────────────────────

type ctxKey int

const (
	ctxRequestID ctxKey = iota
	ctxAIMeta
	ctxNoBodyCapture
)

// AIMeta carries per-call AI metadata through the context so the logging
// decorator can attribute a call to a purpose/bot/workspace.
type AIMeta struct {
	Purpose     string
	BotID       string
	WorkspaceID string
}

// WithRequestID tags the context with the inbound request id for correlation.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxRequestID, id)
}

// RequestIDFrom reads the correlation id (empty if unset).
func RequestIDFrom(ctx context.Context) string {
	if v, ok := ctx.Value(ctxRequestID).(string); ok {
		return v
	}
	return ""
}

// WithAIMeta tags the context so AI calls made under it are attributed.
func WithAIMeta(ctx context.Context, m AIMeta) context.Context {
	return context.WithValue(ctx, ctxAIMeta, m)
}

// AIMetaFrom reads AI metadata (zero value if unset).
func AIMetaFrom(ctx context.Context) AIMeta {
	if v, ok := ctx.Value(ctxAIMeta).(AIMeta); ok {
		return v
	}
	return AIMeta{}
}

// WithoutBodyCapture marks an outbound request so the RoundTripper stores
// NEITHER its request nor response body (and skips the re-buffering read
// entirely). Used for calls whose bodies carry data we must never persist —
// e.g. the catalogue-scan vision request (base64 photos + extracted prices).
func WithoutBodyCapture(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxNoBodyCapture, true)
}

// bodyCaptureSuppressed reports whether WithoutBodyCapture tagged this context.
func bodyCaptureSuppressed(ctx context.Context) bool {
	v, _ := ctx.Value(ctxNoBodyCapture).(bool)
	return v
}

// ── Async writer ────────────────────────────────────────────────────────────────

// Writer buffers log rows and flushes them to the Store in batches from a single
// background goroutine, so logging never blocks the request/send hot path. A full
// buffer drops rows (and counts the drop) rather than blocking.
type Writer struct {
	store   Store
	log     *slog.Logger
	reqCh   chan RequestLog
	outCh   chan OutboundLog
	aiCh    chan AICallLog
	dropped int64
}

// NewWriter starts the background flusher. bufSize is the per-stream channel size.
func NewWriter(store Store, log *slog.Logger, bufSize int) *Writer {
	if bufSize <= 0 {
		bufSize = 1024
	}
	w := &Writer{
		store: store,
		log:   log,
		reqCh: make(chan RequestLog, bufSize),
		outCh: make(chan OutboundLog, bufSize),
		aiCh:  make(chan AICallLog, bufSize),
	}
	go func() {
		defer safego.Recover(log, "obs log writer")
		w.run()
	}()
	return w
}

// WriteRequest enqueues an inbound request row (non-blocking).
func (w *Writer) WriteRequest(r RequestLog) {
	if w == nil {
		return
	}
	select {
	case w.reqCh <- r:
	default:
		w.dropped++
	}
}

// WriteOutbound enqueues an outbound call row (non-blocking).
func (w *Writer) WriteOutbound(o OutboundLog) {
	if w == nil {
		return
	}
	select {
	case w.outCh <- o:
	default:
		w.dropped++
	}
}

// WriteAI enqueues an AI call row (non-blocking).
func (w *Writer) WriteAI(a AICallLog) {
	if w == nil {
		return
	}
	select {
	case w.aiCh <- a:
	default:
		w.dropped++
	}
}

func (w *Writer) run() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var reqs []RequestLog
	var outs []OutboundLog
	var ais []AICallLog
	const maxBatch = 200

	flush := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if len(reqs) > 0 {
			// Redact here (background), not on the request hot path.
			for i := range reqs {
				reqs[i].Body = Redact(reqs[i].Body)
				reqs[i].RespBody = Redact(reqs[i].RespBody)
			}
			if err := w.store.InsertRequestLogs(ctx, reqs); err != nil {
				w.log.Warn("flush request logs", "error", err, "rows", len(reqs))
			}
			reqs = reqs[:0]
		}
		if len(outs) > 0 {
			for i := range outs {
				outs[i].ReqBody = Redact(outs[i].ReqBody)
				outs[i].RespBody = Redact(outs[i].RespBody)
			}
			if err := w.store.InsertOutboundLogs(ctx, outs); err != nil {
				w.log.Warn("flush outbound logs", "error", err, "rows", len(outs))
			}
			outs = outs[:0]
		}
		if len(ais) > 0 {
			if err := w.store.InsertAICallLogs(ctx, ais); err != nil {
				w.log.Warn("flush ai logs", "error", err, "rows", len(ais))
			}
			ais = ais[:0]
		}
	}

	for {
		select {
		case r := <-w.reqCh:
			reqs = append(reqs, r)
			if len(reqs) >= maxBatch {
				flush()
			}
		case o := <-w.outCh:
			outs = append(outs, o)
			if len(outs) >= maxBatch {
				flush()
			}
		case a := <-w.aiCh:
			ais = append(ais, a)
			if len(ais) >= maxBatch {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

// ── Body capture helpers (shared by inbound middleware + outbound RoundTripper) ──

// BodyCap is the max stored size of any captured request/response body. The full
// body is still read (so it can be forwarded); only the STORED copy is truncated.
const BodyCap = 8 * 1024

// secretRe masks values of obviously-sensitive JSON keys so stored bodies never
// leak credentials (tokens, secrets, passwords, signatures, api keys).
var secretRe = regexp.MustCompile(`(?i)"([^"]*(?:token|secret|password|signature|api[_-]?key|authorization)[^"]*)"\s*:\s*"[^"]*"`)

// Redact masks sensitive values in a (likely JSON) body string.
func Redact(s string) string {
	return secretRe.ReplaceAllString(s, `"$1":"[redacted]"`)
}

// CapBody truncates to BodyCap. Redaction is deliberately NOT done here — it runs
// later in the background consumer (Writer.run), keeping the request hot path to
// just a slice + enqueue. Returns "" for empty input.
func CapBody(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b) > BodyCap {
		b = b[:BodyCap]
	}
	return string(b)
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
// a response without buffering the whole thing). Writes never fail.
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
func (c *CapWriter) String() string { return c.buf.String() }

// ── Outbound RoundTripper ────────────────────────────────────────────────────────

// RoundTripper wraps a base transport and logs every outbound call to the Writer.
// Install it once on http.DefaultTransport in main so all packages that build a
// client with a nil Transport are instrumented without code changes.
type RoundTripper struct {
	base          http.RoundTripper
	w             *Writer
	captureBodies bool
}

// NewRoundTripper wraps base (defaults to http.DefaultTransport) with logging.
// When captureBodies is true, the request + response bodies are stored (capped,
// redacted, binary content-types skipped).
func NewRoundTripper(base http.RoundTripper, w *Writer, captureBodies bool) *RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &RoundTripper{base: base, w: w, captureBodies: captureBodies}
}

func (rt *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	rec := OutboundLog{
		TS:        start,
		RequestID: RequestIDFrom(req.Context()),
		Provider:  providerForHost(req.URL.Host),
		Host:      req.URL.Host,
		Method:    req.Method,
		Path:      req.URL.Path,
	}

	// Some calls forbid body capture entirely (WithoutBodyCapture) — skip even the
	// re-buffering read so a large body (e.g. base64 scan photos) isn't slurped
	// into memory just to be discarded.
	capture := rt.captureBodies && !bodyCaptureSuppressed(req.Context())

	// Capture the request body (read fully so we can forward it, store a capped copy).
	if capture && req.Body != nil && CaptureContentType(req.Header.Get("Content-Type")) {
		if raw, err := io.ReadAll(req.Body); err == nil {
			_ = req.Body.Close()
			req.Body = io.NopCloser(bytes.NewReader(raw))
			req.ContentLength = int64(len(raw))
			req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
			rec.ReqBody = CapBody(raw)
		}
	}

	resp, err := rt.base.RoundTrip(req)
	rec.LatencyMS = int(time.Since(start).Milliseconds())
	if err != nil {
		rec.Error = err.Error()
	} else {
		rec.Status = resp.StatusCode
		// Capture the response body — read fully + restore so the caller still parses it.
		if capture && resp.Body != nil && CaptureContentType(resp.Header.Get("Content-Type")) {
			if raw, rerr := io.ReadAll(resp.Body); rerr == nil {
				_ = resp.Body.Close()
				resp.Body = io.NopCloser(bytes.NewReader(raw))
				rec.RespBody = CapBody(raw)
			}
		}
	}
	rt.w.WriteOutbound(rec)
	return resp, err
}

// providerForHost maps a hostname to a friendly provider label for grouping.
func providerForHost(host string) string {
	h := strings.ToLower(host)
	switch {
	case strings.Contains(h, "graph.facebook"):
		return "whatsapp"
	case strings.Contains(h, "generativelanguage.googleapis"):
		return "gemini"
	case strings.Contains(h, "api.openai"):
		return "openai"
	case strings.Contains(h, "razorpay"):
		return "razorpay"
	case strings.Contains(h, "cashfree"):
		return "cashfree"
	case strings.Contains(h, "shiprocket"):
		return "shiprocket"
	case strings.Contains(h, "nimbuspost"):
		return "nimbuspost"
	case strings.Contains(h, "maps.googleapis") || strings.Contains(h, "places.googleapis"):
		return "google_places"
	case strings.Contains(h, "supabase"):
		return "supabase"
	default:
		return h
	}
}
