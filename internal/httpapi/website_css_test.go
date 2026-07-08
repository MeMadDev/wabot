package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/website"
)

// previewCSS uses no Server fields — it delegates to the (exhaustively-tested) website.SanitizeCSS
// — so these exercise the handler's contract: workspace gate, response shape, and the hard-reject
// error surfacing. The request carries a workspace in context (as requireWorkspace would set it).
func postCSSPreview(t *testing.T, wsID, css string) (*httptest.ResponseRecorder, cssPreviewResp) {
	t.Helper()
	body, _ := json.Marshal(cssPreviewReq{CSS: css})
	r := httptest.NewRequest(http.MethodPost, "/api/website/css/preview", strings.NewReader(string(body)))
	if wsID != "" {
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, wsID))
	}
	w := httptest.NewRecorder()
	(&Server{}).previewCSS(w, r)
	var resp cssPreviewResp
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w, resp
}

func TestPreviewCSS_SanitizesAndScopes(t *testing.T) {
	w, resp := postCSSPreview(t, "ws-preview-1", `body{color:red;background:url(javascript:alert(1))}`)
	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}
	if resp.Sanitized != `#ss-store{color:red;}` {
		t.Errorf("sanitized mismatch: %q", resp.Sanitized)
	}
	if len(resp.Notes) == 0 {
		t.Error("expected a note for the dropped url(javascript:)")
	}
	if resp.Limit != website.CustomCSSByteLimit() {
		t.Errorf("limit = %d, want %d", resp.Limit, website.CustomCSSByteLimit())
	}
	if resp.Bytes == 0 {
		t.Error("bytes should reflect the submitted CSS size")
	}
	if resp.Error != "" {
		t.Errorf("no hard-reject expected, got error %q", resp.Error)
	}
}

func TestPreviewCSS_OverCapReturnsError(t *testing.T) {
	// Between 50 KiB and the 64 KiB body cap: passes the body reader, fails SanitizeCSS.
	w, resp := postCSSPreview(t, "ws-preview-2", strings.Repeat("a", 51*1024)+"{color:red}")
	if w.Code != http.StatusOK {
		t.Fatalf("want 200 (error surfaced in body, not a failed request), got %d", w.Code)
	}
	if resp.Error == "" {
		t.Error("over-cap CSS must surface a friendly error in the response")
	}
	if resp.Limit != website.CustomCSSByteLimit() {
		t.Error("over-cap response must still carry the limit so the UI can show it")
	}
}

func TestPreviewCSS_RequiresWorkspace(t *testing.T) {
	w, _ := postCSSPreview(t, "", `a{color:red}`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("no workspace must be 400, got %d", w.Code)
	}
}
