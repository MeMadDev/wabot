package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/storage"
)

// fakeUploader is an in-memory storage.Uploader that records the last Upload so a
// test can assert the content type + bytes handed to storage.
type fakeUploader struct {
	enabled bool
	lastCT  string
	lastWS  string
	lastLen int
}

func (f *fakeUploader) Enabled() bool { return f.enabled }
func (f *fakeUploader) Upload(_ context.Context, wsID, _, ct string, data []byte) (string, error) {
	f.lastWS, f.lastCT, f.lastLen = wsID, ct, len(data)
	return "https://cdn.example/" + wsID + "/stored", nil
}

// mediaServer builds a Server on a temp FileStore with one WhatsApp bot ("b1") and a
// real Processor. The Processor short-circuits web:/ig: peers before any send, so the
// nil transport deps are safe for these offline tests.
func mediaServer(t *testing.T, up storage.Uploader) *Server {
	t.Helper()
	fs := bot.NewFileStore(t.TempDir())
	if _, err := fs.Save(bot.BotConfig{ID: "b1", Name: "Bot", PhoneNumberID: "pn1"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	proc := bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, log)
	return &Server{store: fs, processor: proc, uploads: up, log: log}
}

// mediaReq builds a multipart media-reply request with chi params + a resolved
// workspace id. An empty filename omits the file part.
func mediaReq(wsID string, params map[string]string, kind, caption, filename string, content []byte) *http.Request {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if kind != "" {
		_ = mw.WriteField("kind", kind)
	}
	if caption != "" {
		_ = mw.WriteField("caption", caption)
	}
	if filename != "" {
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(content)
	}
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rctx)
	if wsID != "" {
		ctx = context.WithValue(ctx, ctxKeyWorkspace, wsID)
	}
	return r.WithContext(ctx)
}

var pdfBytes = []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF")

// A cross-workspace media send is stopped by requireBotInWorkspace (404) before any
// upload or send — the authz gate is the same one the text reply uses.
func TestReplyConversationMedia_Authz(t *testing.T) {
	s := quietServer(&fakeStore{}) // bot "a1" belongs to workspace "wsA"
	w := httptest.NewRecorder()
	r := mediaReq("wsB", map[string]string{"id": "a1", "waId": "919000000000"}, "document", "", "menu.pdf", pdfBytes)
	s.replyConversationMedia(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for a cross-workspace bot", w.Code)
	}
}

// The per-workspace limiter closes the abuse hole on repeated staff media sends —
// mirrors TestScanEndpointAcceptsAndRateLimits' pattern for the same rateLimiter type.
// A dedicated workspace key avoids tripping on other tests' calls in this file. Uses
// a file that fails the magic-byte sniff (415) so requests never reach a real send —
// the limiter check runs before that validation, so it's still exercised each call.
func TestReplyConversationMedia_RateLimit(t *testing.T) {
	up := &fakeUploader{enabled: true}
	s := mediaServer(t, up)
	for i := 0; i < 25; i++ {
		w := httptest.NewRecorder()
		r := mediaReq("ws-media-rl", map[string]string{"id": "b1", "waId": "919000000000"}, "document", "", "evil.pdf", []byte("not a pdf"))
		s.replyConversationMedia(w, r)
		if w.Code == http.StatusTooManyRequests {
			return // limiter engaged
		}
	}
	t.Fatal("rate limiter never engaged after 25 media sends in one window")
}

// With storage unconfigured the endpoint reports 501 (graceful degradation), never a crash.
func TestReplyConversationMedia_NotConfigured(t *testing.T) {
	s := mediaServer(t, &fakeUploader{enabled: false})
	w := httptest.NewRecorder()
	r := mediaReq("ws1", map[string]string{"id": "b1", "waId": "919000000000"}, "document", "", "menu.pdf", pdfBytes)
	s.replyConversationMedia(w, r)
	if w.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501", w.Code)
	}
}

// A file claiming to be a document but not starting with the PDF magic is rejected
// (415) — the magic-byte sniff, not the client's hint, is the gate.
func TestReplyConversationMedia_RejectsNonPDF(t *testing.T) {
	up := &fakeUploader{enabled: true}
	s := mediaServer(t, up)
	w := httptest.NewRecorder()
	r := mediaReq("ws1", map[string]string{"id": "b1", "waId": "919000000000"}, "document", "", "evil.pdf", []byte("<html><script>alert(1)</script>"))
	s.replyConversationMedia(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415 for a non-PDF", w.Code)
	}
	if up.lastLen != 0 {
		t.Errorf("a non-PDF must never reach storage (uploaded %d bytes)", up.lastLen)
	}
}

func TestReplyConversationMedia_UnsupportedKind(t *testing.T) {
	s := mediaServer(t, &fakeUploader{enabled: true})
	w := httptest.NewRecorder()
	r := mediaReq("ws1", map[string]string{"id": "b1", "waId": "919000000000"}, "sticker", "", "x.bin", []byte("data"))
	s.replyConversationMedia(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an unsupported kind", w.Code)
	}
}

func TestReplyConversationMedia_ImageCaptionTooLong(t *testing.T) {
	s := mediaServer(t, &fakeUploader{enabled: true})
	w := httptest.NewRecorder()
	caption := strings.Repeat("x", 1025) // > MaxCaption (1024)
	r := mediaReq("ws1", map[string]string{"id": "b1", "waId": "919000000000"}, "image", caption, "p.jpg", []byte("data"))
	s.replyConversationMedia(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an over-long caption", w.Code)
	}
}

// An image over the 5MB cap is rejected (413) even though the request body sits under
// the 16MB document ceiling — the per-kind size gate re-enforces after the kind is known.
func TestReplyConversationMedia_ImageOversize(t *testing.T) {
	s := mediaServer(t, &fakeUploader{enabled: true})
	big := make([]byte, (5<<20)+1024)
	w := httptest.NewRecorder()
	r := mediaReq("ws1", map[string]string{"id": "b1", "waId": "919000000000"}, "image", "", "big.jpg", big)
	s.replyConversationMedia(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 for an oversize image", w.Code)
	}
}

// A web-widget peer has no WhatsApp reply path, so the endpoint returns 409
// channel_not_replyable BEFORE uploading anything — no orphaned object is stored (D2).
func TestReplyConversationMedia_WebPeer_409_NoUpload(t *testing.T) {
	up := &fakeUploader{enabled: true}
	s := mediaServer(t, up)
	w := httptest.NewRecorder()
	r := mediaReq("ws1", map[string]string{"id": "b1", "waId": "web:sess-1"}, "document", "", "menu.pdf", pdfBytes)
	s.replyConversationMedia(w, r)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 for a web peer", w.Code)
	}
	if up.lastLen != 0 {
		t.Errorf("a non-replyable peer must not upload (stored %d bytes → orphan)", up.lastLen)
	}
	var body struct{ Code, Message string }
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != "channel_not_replyable" {
		t.Errorf("code = %q, want channel_not_replyable", body.Code)
	}
}

// storeDocumentBytes accepts a real PDF (stored as application/pdf) and rejects
// anything else — the security-critical content check.
func TestStoreDocumentBytes(t *testing.T) {
	up := &fakeUploader{enabled: true}
	s := mediaServer(t, up)

	res, err := s.storeDocumentBytes(context.Background(), "ws1", pdfBytes, "Price List.pdf")
	if err != nil {
		t.Fatalf("valid PDF rejected: %v", err)
	}
	if res.Mime != "application/pdf" || up.lastCT != "application/pdf" {
		t.Errorf("content-type = %q/%q, want application/pdf", res.Mime, up.lastCT)
	}
	if res.Size != int64(len(pdfBytes)) {
		t.Errorf("size = %d, want %d", res.Size, len(pdfBytes))
	}

	if _, err := s.storeDocumentBytes(context.Background(), "ws1", []byte("PK\x03\x04 zip not pdf"), "a.pdf"); err != errDocType {
		t.Errorf("non-PDF error = %v, want errDocType", err)
	}
}

func TestSanitizeFilename(t *testing.T) {
	// Invisible controls built from rune values (kept out of the source as literals):
	// RIGHT-TO-LEFT OVERRIDE, ZERO WIDTH SPACE, BOM/ZWNBSP, and the bidi isolates.
	rtlo := string(rune(0x202e))
	zwsp := string(rune(0x200b))
	bom := string(rune(0xfeff))
	lri, pdi := string(rune(0x2066)), string(rune(0x2069))
	cases := []struct{ in, want string }{
		{"menu.pdf", "menu.pdf"},
		{"../../etc/passwd", "passwd"},
		{`a\b\c.pdf`, "c.pdf"},
		{"foo\x00bar.pdf", "foobar.pdf"},
		{"..", ""},
		{"   spaced.pdf  ", "spaced.pdf"},
		{"in" + rtlo + "visible.pdf", "invisible.pdf"}, // bidi-override spoof
		{"a" + zwsp + "b" + bom + ".pdf", "ab.pdf"},    // ZWSP + BOM format chars
		{"x" + lri + pdi + ".pdf", "x.pdf"},            // bidi isolates
	}
	for _, c := range cases {
		if got := sanitizeFilename(c.in); got != c.want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Long names are bounded so they can't overflow the WhatsApp filename field.
	if got := sanitizeFilename(strings.Repeat("a", 500) + ".pdf"); len([]rune(got)) > 240 {
		t.Errorf("sanitised filename length = %d, want <= 240", len([]rune(got)))
	}
}
