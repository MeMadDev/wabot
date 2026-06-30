package instagram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// captureServer returns an httptest server that records the last request body +
// path + auth header, and a client wired to it.
func captureServer(t *testing.T) (*Client, *capturedReq, func()) {
	t.Helper()
	cap := &capturedReq{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.path = r.URL.Path
		cap.auth = r.Header.Get("Authorization")
		cap.body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"recipient_id":"IGSID_USER","message_id":"mid.sent.123"}`))
	}))
	c := NewClientWithHTTP("default-token", srv.Client())
	// Point the client at the test server by overriding the package endpoint
	// indirectly: we can't reassign consts, so the test exercises post() via a
	// client whose http.Client targets srv. We rewrite the URL host via a
	// RoundTripper redirect.
	c.http = &http.Client{Transport: redirectTo(srv.URL)}
	return c, cap, srv.Close
}

type capturedReq struct {
	path string
	auth string
	body []byte
}

// redirectTo rewrites every outbound request to the given base host, preserving
// the path — so the real graph.instagram.com URL is sent to the test server.
type rt struct{ base string }

func redirectTo(base string) http.RoundTripper { return &rt{base: base} }

func (t *rt) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := req.URL.Parse(t.base)
	req.URL.Scheme = u.Scheme
	req.URL.Host = u.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestSendMessage_Text(t *testing.T) {
	c, cap, done := captureServer(t)
	defer done()

	id, err := c.SendMessage(context.Background(), "ig-acct-1", "IGSID_USER", "tok", outbound.Text("hello there"), SendMessageOpts{})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if id != "mid.sent.123" {
		t.Errorf("want returned message id, got %q", id)
	}
	if cap.auth != "Bearer tok" {
		t.Errorf("want per-call token in auth header, got %q", cap.auth)
	}
	if !strings.Contains(cap.path, "/ig-acct-1/messages") {
		t.Errorf("want messages endpoint for the account, got %q", cap.path)
	}

	var got sendBody
	if err := json.Unmarshal(cap.body, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if got.Recipient.ID != "IGSID_USER" {
		t.Errorf("bad recipient: %+v", got.Recipient)
	}
	if got.Message.Text != "hello there" {
		t.Errorf("bad text: %q", got.Message.Text)
	}
	if len(got.Message.QuickReplies) != 0 {
		t.Errorf("text message should carry no quick replies")
	}
	if got.MessagingType != defaultMessagingType {
		t.Errorf("want default messaging type, got %q", got.MessagingType)
	}
}

func TestSendMessage_ButtonsToQuickReplies(t *testing.T) {
	c, cap, done := captureServer(t)
	defer done()

	msg := outbound.Message{
		Type:     outbound.TypeButtons,
		BodyText: "Pick one",
		Buttons: []outbound.Button{
			{ID: "yes", Title: "Yes please"},
			{ID: "no", Title: "No thanks"},
		},
	}
	if _, err := c.SendMessage(context.Background(), "ig-acct-1", "IGSID_USER", "", msg, SendMessageOpts{}); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	// Empty per-call token falls back to the client default.
	if cap.auth != "Bearer default-token" {
		t.Errorf("want default token fallback, got %q", cap.auth)
	}

	var got sendBody
	if err := json.Unmarshal(cap.body, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if got.Message.Text != "Pick one" {
		t.Errorf("bad body text: %q", got.Message.Text)
	}
	if len(got.Message.QuickReplies) != 2 {
		t.Fatalf("want 2 quick replies, got %d", len(got.Message.QuickReplies))
	}
	qr := got.Message.QuickReplies[0]
	if qr.ContentType != "text" || qr.Title != "Yes please" || qr.Payload != "yes" {
		t.Errorf("bad quick reply mapping: %+v", qr)
	}
}

func TestSendMessage_ListDegradesToText(t *testing.T) {
	c, cap, done := captureServer(t)
	defer done()

	msg := outbound.Message{
		Type:     outbound.TypeList,
		BodyText: "Our menu",
		ListCTA:  "View",
		Sections: []outbound.Section{{
			Title: "Mains",
			Rows: []outbound.Row{
				{ID: "r1", Title: "Paneer", Description: "₹200"},
				{ID: "r2", Title: "Dal"},
			},
		}},
	}
	if _, err := c.SendMessage(context.Background(), "ig-acct-1", "IGSID_USER", "tok", msg, SendMessageOpts{}); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	var got sendBody
	if err := json.Unmarshal(cap.body, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if len(got.Message.QuickReplies) != 0 {
		t.Errorf("list degrade must not produce quick replies")
	}
	text := got.Message.Text
	for _, want := range []string{"Our menu", "Mains", "1. Paneer — ₹200", "2. Dal"} {
		if !strings.Contains(text, want) {
			t.Errorf("degraded list text missing %q; got:\n%s", want, text)
		}
	}
}

func TestSendMessage_ButtonsOverflowDegradesToText(t *testing.T) {
	// More than IG's quick-reply cap → numbered text list, no quick replies.
	btns := make([]outbound.Button, maxQuickReplies+1)
	for i := range btns {
		btns[i] = outbound.Button{ID: string(rune('a' + i)), Title: "Opt"}
	}
	im := mapToIGMessage(outbound.Message{Type: outbound.TypeButtons, BodyText: "Choose", Buttons: btns})
	if len(im.QuickReplies) != 0 {
		t.Errorf("overflow buttons should degrade, not emit quick replies")
	}
	if !strings.Contains(im.Text, "Choose") || !strings.Contains(im.Text, "1. Opt") {
		t.Errorf("overflow degrade text wrong: %q", im.Text)
	}
}

func TestSendPrivateReply_PayloadShape(t *testing.T) {
	c, cap, done := captureServer(t)
	defer done()

	if _, err := c.SendPrivateReply(context.Background(), "ig-acct-1", "comment-99", "tok", "Thanks! DM sent."); err != nil {
		t.Fatalf("SendPrivateReply: %v", err)
	}
	var got struct {
		Recipient struct {
			CommentID string `json:"comment_id"`
		} `json:"recipient"`
		Message struct {
			Text string `json:"text"`
		} `json:"message"`
	}
	if err := json.Unmarshal(cap.body, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if got.Recipient.CommentID != "comment-99" {
		t.Errorf("want recipient.comment_id, got %+v", got.Recipient)
	}
	if got.Message.Text != "Thanks! DM sent." {
		t.Errorf("bad private reply text: %q", got.Message.Text)
	}
}
