package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/instagram"
)

// igCommentStore is a self-contained fake for the comment-to-DM flow: it satisfies
// bot.Store (only ListByWorkspace is exercised) AND the igStore interface
// (connection lookup, token, funnels, dedup). It records the dedup ids it has seen
// so a redelivered comment is rejected, exactly like the real messages-table dedup.
type igCommentStore struct {
	wsID        string
	igAccountID string
	funnels     []bot.InstagramFunnel
	seen        map[string]bool // dedup keys (comment ids) already recorded
	outbound    []string        // bodies persisted via RecordOutbound
}

func newIGCommentStore(wsID, igAccountID string, funnels []bot.InstagramFunnel) *igCommentStore {
	return &igCommentStore{wsID: wsID, igAccountID: igAccountID, funnels: funnels, seen: map[string]bool{}}
}

// --- igStore ---

func (s *igCommentStore) GetInstagramConnectionByAccountID(id string) (bot.InstagramConnection, error) {
	if id == s.igAccountID {
		return bot.InstagramConnection{WorkspaceID: s.wsID, IGAccountID: s.igAccountID, HasToken: true}, nil
	}
	return bot.InstagramConnection{}, pgx.ErrNoRows
}
func (s *igCommentStore) GetInstagramConnectionByWorkspace(string) (bot.InstagramConnection, error) {
	return bot.InstagramConnection{}, pgx.ErrNoRows
}
func (s *igCommentStore) UpsertInstagramConnection(context.Context, string, string, string, string, time.Time) error {
	return nil
}
func (s *igCommentStore) InstagramAccessToken(string) (string, time.Time, error) {
	return "test-token", time.Now().Add(30 * 24 * time.Hour), nil
}
func (s *igCommentStore) SetInstagramRefreshedToken(context.Context, string, string, time.Time) error {
	return nil
}
func (s *igCommentStore) DeleteInstagramConnection(context.Context, string) error { return nil }
func (s *igCommentStore) ResolveProfileByIGSID(context.Context, string, string, string) (bot.Profile, error) {
	return bot.Profile{}, nil
}
func (s *igCommentStore) ListInstagramFunnels(context.Context, string) ([]bot.InstagramFunnel, error) {
	return s.funnels, nil
}
func (s *igCommentStore) UpsertInstagramFunnel(context.Context, string, bot.InstagramFunnel) (bot.InstagramFunnel, error) {
	return bot.InstagramFunnel{}, nil
}
func (s *igCommentStore) DeleteInstagramFunnel(context.Context, string, string) error { return nil }

func (s *igCommentStore) RecordInbound(_, _, _, messageID, _, _ string) bool {
	if s.seen[messageID] {
		return false // duplicate
	}
	s.seen[messageID] = true
	return true
}
func (s *igCommentStore) RecordOutbound(_, _, body, _, _ string) {
	s.outbound = append(s.outbound, body)
}
func (s *igCommentStore) RecordOutboundMedia(_, _, body, _, _, _, _, _, _ string, _ int64) {
	s.outbound = append(s.outbound, body)
}

// --- bot.Store (only ListByWorkspace matters; the rest satisfy the interface) ---

func (s *igCommentStore) ListByWorkspace(wsID, _ string) ([]bot.BotConfig, error) {
	if wsID == s.wsID {
		return []bot.BotConfig{{ID: "bot1", Name: "Test"}}, nil
	}
	return nil, nil
}
func (s *igCommentStore) GetInWorkspace(string, string) (bot.BotConfig, error) {
	return bot.BotConfig{}, pgx.ErrNoRows
}
func (s *igCommentStore) SaveInWorkspace(c bot.BotConfig, _ string) (bot.BotConfig, error) {
	return c, nil
}
func (s *igCommentStore) DeleteInWorkspace(string, string) error      { return nil }
func (s *igCommentStore) List() ([]bot.BotConfig, error)              { return nil, nil }
func (s *igCommentStore) Get(string) (bot.BotConfig, error)           { return bot.BotConfig{}, pgx.ErrNoRows }
func (s *igCommentStore) Save(c bot.BotConfig) (bot.BotConfig, error) { return c, nil }
func (s *igCommentStore) Delete(string) error                         { return nil }

// bot.Store draft/publish (#7) — not exercised by the IG comment tests.
func (s *igCommentStore) SaveBotDraft(string, string, string, []bot.Template) error    { return nil }
func (s *igCommentStore) PublishBotDraft(string, string, string, []bot.Template) error { return nil }
func (s *igCommentStore) DiscardBotDraft(string, string) error                         { return nil }
func (s *igCommentStore) GetBotWithDraft(string, string) (bot.BotConfig, error) {
	return bot.BotConfig{}, pgx.ErrNoRows
}

// igCommentTestServer builds a Server wired to the fake store + a real
// instagram.Client pointed at an httptest server that records the private-reply
// requests. Returns the server and a pointer to the captured private replies.
type capturedReply struct {
	CommentID string
	Text      string
}

func igCommentTestServer(t *testing.T, st *igCommentStore) (*Server, *[]capturedReply) {
	t.Helper()
	var got []capturedReply
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Recipient struct {
				CommentID string `json:"comment_id"`
			} `json:"recipient"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, capturedReply{CommentID: body.Recipient.CommentID, Text: body.Message.Text})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message_id":"mid-1"}`))
	}))
	t.Cleanup(ts.Close)

	// Redirect every IG Graph request to the test server, preserving the path
	// (mirrors the redirectTo RoundTripper in internal/instagram's own tests).
	client := instagram.NewClientWithHTTP("default-token", &http.Client{Transport: igRedirect(ts.URL)})

	s := &Server{
		store:    st,
		ig:       InstagramConfig{AppID: "a", AppSecret: "b", RedirectURI: "https://x/cb", VerifyToken: "t"},
		igClient: client,
		log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return s, &got
}

// igRedirect rewrites every outbound IG Graph request to the given base host,
// preserving the path, so the client hits our httptest server.
type igRT struct{ base string }

func igRedirect(base string) http.RoundTripper { return &igRT{base: base} }

func (t *igRT) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := req.URL.Parse(t.base)
	req.URL.Scheme = u.Scheme
	req.URL.Host = u.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestHandleInstagramComment(t *testing.T) {
	const ws, acct = "wsA", "ig-acct-1"
	funnels := []bot.InstagramFunnel{
		{ID: "f1", Keyword: "price", Response: "Here is our price list 💰", Enabled: true},
	}

	t.Run("keyword hit sends the funnel response as a private reply", func(t *testing.T) {
		st := newIGCommentStore(ws, acct, funnels)
		s, got := igCommentTestServer(t, st)
		s.handleInstagramComment(context.Background(), instagram.InboundComment{
			IGAccountID: acct, CommentID: "c1", FromIGSID: "fan-1", Text: "what's the PRICE?",
		})
		if len(*got) != 1 {
			t.Fatalf("private replies = %d, want 1", len(*got))
		}
		if (*got)[0].CommentID != "c1" || (*got)[0].Text != "Here is our price list 💰" {
			t.Fatalf("private reply = %+v, want comment c1 + the funnel response", (*got)[0])
		}
		if len(st.outbound) != 1 {
			t.Fatalf("RecordOutbound calls = %d, want 1", len(st.outbound))
		}
	})

	t.Run("no keyword match does nothing", func(t *testing.T) {
		st := newIGCommentStore(ws, acct, funnels)
		s, got := igCommentTestServer(t, st)
		s.handleInstagramComment(context.Background(), instagram.InboundComment{
			IGAccountID: acct, CommentID: "c2", FromIGSID: "fan-2", Text: "love this!",
		})
		if len(*got) != 0 {
			t.Fatalf("private replies = %d, want 0 (no match)", len(*got))
		}
	})

	t.Run("our own comment is skipped (loop guard)", func(t *testing.T) {
		st := newIGCommentStore(ws, acct, funnels)
		s, got := igCommentTestServer(t, st)
		s.handleInstagramComment(context.Background(), instagram.InboundComment{
			IGAccountID: acct, CommentID: "c3", FromIGSID: acct, Text: "price drop today",
		})
		if len(*got) != 0 {
			t.Fatalf("private replies = %d, want 0 (own comment)", len(*got))
		}
	})

	t.Run("dedup prevents a double reply on redelivery", func(t *testing.T) {
		st := newIGCommentStore(ws, acct, funnels)
		s, got := igCommentTestServer(t, st)
		c := instagram.InboundComment{IGAccountID: acct, CommentID: "c4", FromIGSID: "fan-4", Text: "price?"}
		s.handleInstagramComment(context.Background(), c)
		s.handleInstagramComment(context.Background(), c) // Meta redelivery
		if len(*got) != 1 {
			t.Fatalf("private replies = %d, want 1 (dedup blocks the second)", len(*got))
		}
	})

	t.Run("comment on an unconnected account is ignored", func(t *testing.T) {
		st := newIGCommentStore(ws, acct, funnels)
		s, got := igCommentTestServer(t, st)
		s.handleInstagramComment(context.Background(), instagram.InboundComment{
			IGAccountID: "some-other-account", CommentID: "c5", FromIGSID: "fan-5", Text: "price?",
		})
		if len(*got) != 0 {
			t.Fatalf("private replies = %d, want 0 (unconnected account)", len(*got))
		}
	})
}
