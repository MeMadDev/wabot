package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTestChatRejectsOversizedMessage(t *testing.T) {
	s := &Server{}
	raw, _ := json.Marshal(map[string]string{"text": strings.Repeat("a", maxTestChatText+1)})
	w := httptest.NewRecorder()
	s.testMessage(w, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("oversized test message: %d, want 400", w.Code)
	}
}

func TestTrimTestHistory(t *testing.T) {
	type turn struct{ Text string }
	h := make([]turn, 30)
	for i := range h {
		h[i].Text = strings.Repeat("x", 5000)
	}
	h[29].Text = "newest"
	got := trimTestHistory(h, func(t *turn) *string { return &t.Text })
	if len(got) != maxTestChatHistory || got[len(got)-1].Text != "newest" {
		t.Fatalf("kept %d turns (last %q), want the newest %d", len(got), got[len(got)-1].Text, maxTestChatHistory)
	}
	if len(got[0].Text) != maxTestChatTurn {
		t.Fatalf("turn not capped: %d chars", len(got[0].Text))
	}
}
