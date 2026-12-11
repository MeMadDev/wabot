package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/instagram"
)

// Instagram pillar HTTP surface (DEV-002, ticket H-3): the OAuth connect + callback
// and the read-only status/disconnect endpoints. The webhook lives in
// instagram_webhook.go. Everything here is gated on InstagramConfig.Enabled() — with no IG
// env the connect endpoints return 404/disabled and the webhook is inert.

// InstagramConfig is the Instagram pillar's runtime config, copied from internal/config so
// this package stays free of os.Getenv (R1). The zero value is "disabled".
type InstagramConfig struct {
	AppID       string
	AppSecret   string // signs the webhook signature + the code→token exchange
	ConfigID    string // optional Business-Login configuration id
	VerifyToken string // webhook verify-token challenge
	RedirectURI string // OAuth redirect (must match the app dashboard)
	StateSecret string // HMAC key signing the OAuth state (CSRF defense)
}

// Enabled mirrors config.InstagramEnabled — the single gate for the whole pillar.
func (c InstagramConfig) Enabled() bool {
	return c.AppID != "" && c.AppSecret != "" && c.RedirectURI != "" && c.VerifyToken != ""
}

// igStore is the subset of PostgresStore the IG handlers need. Asserting an
// interface (rather than the concrete type) keeps the handlers testable and makes
// the file-mode/no-DB case a clean "disabled".
type igStore interface {
	UpsertInstagramConnection(ctx context.Context, wsID, igAccountID, displayName, plaintextToken string, expiresAt time.Time) error
	GetInstagramConnectionByWorkspace(wsID string) (bot.InstagramConnection, error)
	GetInstagramConnectionByAccountID(igAccountID string) (bot.InstagramConnection, error)
	InstagramAccessToken(wsID string) (string, time.Time, error)
	SetInstagramRefreshedToken(ctx context.Context, wsID, plaintextToken string, expiresAt time.Time) error
	DeleteInstagramConnection(ctx context.Context, wsID string) error
	ResolveProfileByIGSID(ctx context.Context, wsID, igsid, name string) (bot.Profile, error)

	// Comment-to-DM funnels (H-7).
	ListInstagramFunnels(ctx context.Context, wsID string) ([]bot.InstagramFunnel, error)
	UpsertInstagramFunnel(ctx context.Context, wsID string, f bot.InstagramFunnel) (bot.InstagramFunnel, error)
	DeleteInstagramFunnel(ctx context.Context, wsID, id string) error

	// Comment dedup (H-7): the SAME persisted dedup the DM/WhatsApp path uses —
	// RecordInbound returns false when the id (here the comment id) was already
	// recorded, so a redelivered comment is never replied to twice. campaignID is
	// always "" here (campaign attribution is WhatsApp-only). RecordOutbound
	// persists the private reply we sent (for the inbox + auditing).
	RecordInbound(botID, peerID, body, messageID, channel, campaignID string) bool
	RecordOutbound(botID, peerID, body, messageID, channel string)
}

// igStore returns the store as an igStore, or (nil,false) in file/dev mode.
func (s *Server) instagramStore() (igStore, bool) {
	st, ok := s.store.(igStore)
	return st, ok
}

// instagramEnabled reports whether the pillar is fully wired (config + a Postgres
// store that implements the IG methods + an encryption key for the token at rest).
func (s *Server) instagramEnabled() bool {
	if !s.ig.Enabled() || s.igClient == nil {
		return false
	}
	_, ok := s.instagramStore()
	return ok && bot.EncryptionEnabled()
}

// --- Signed state (CSRF defense). The OAuth state binds the workspace id + a
// random nonce + an expiry, HMAC-signed with the server secret. The callback
// recovers the workspace from a VALID signature only — a forged/edited state is
// rejected, so an attacker can't bind their IG account to someone else's workspace.

const igStateTTL = 15 * time.Minute

// signState returns "<payload>.<sig>" where payload = base64url(wsID|nonce|expiryUnix)
// and sig = base64url(HMAC-SHA256(payload)). Opaque + tamper-evident.
func (s *Server) signState(wsID string) (string, error) {
	if s.ig.StateSecret == "" {
		return "", errors.New("instagram: no state secret configured")
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	raw := fmt.Sprintf("%s|%s|%d", wsID, hex.EncodeToString(nonce), time.Now().Add(igStateTTL).Unix())
	payload := base64.RawURLEncoding.EncodeToString([]byte(raw))
	return payload + "." + s.stateSig(payload), nil
}

// verifyState checks the signature + expiry and returns the bound workspace id.
func (s *Server) verifyState(state string) (string, error) {
	if s.ig.StateSecret == "" {
		return "", errors.New("instagram: no state secret configured")
	}
	payload, sig, ok := strings.Cut(state, ".")
	if !ok {
		return "", errors.New("malformed state")
	}
	if !hmac.Equal([]byte(sig), []byte(s.stateSig(payload))) {
		return "", errors.New("bad state signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", errors.New("bad state payload")
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 {
		return "", errors.New("bad state shape")
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", errors.New("state expired")
	}
	if parts[0] == "" {
		return "", errors.New("empty workspace in state")
	}
	return parts[0], nil
}

func (s *Server) stateSig(payload string) string {
	mac := hmac.New(sha256.New, []byte(s.ig.StateSecret))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// --- Connect (authed) ---

// GET /api/instagram/status — read-only connection state (never the token).
// Response: {enabled, connected, handle?, expires_at?}.
func (s *Server) instagramStatus(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{"enabled": s.instagramEnabled(), "connected": false}
	if !s.instagramEnabled() {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	wsID := workspaceFromCtx(r.Context())
	st, _ := s.instagramStore()
	conn, err := st.GetInstagramConnectionByWorkspace(wsID)
	if err == nil && conn.HasToken {
		resp["connected"] = true
		resp["handle"] = conn.DisplayName
		if conn.TokenExpiresAt != nil {
			resp["expires_at"] = conn.TokenExpiresAt.UTC().Format(time.RFC3339)
		}
		if conn.Status != "" {
			resp["status"] = conn.Status
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// GET /api/instagram/connect — returns the IG authorize URL (with a signed state
// binding the caller's workspace). The frontend redirects the browser to it. We
// return JSON {url} rather than a 302 so the SPA controls the navigation.
func (s *Server) instagramConnect(w http.ResponseWriter, r *http.Request) {
	if !s.instagramEnabled() {
		writeErr(w, http.StatusNotImplemented, errInstagramDisabled)
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	state, err := s.signState(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	url := instagram.AuthorizeURL(s.ig.AppID, s.ig.RedirectURI, state, s.ig.ConfigID)
	writeJSON(w, http.StatusOK, map[string]any{"url": url})
}

// POST /api/instagram/disconnect — remove the workspace's IG creds.
func (s *Server) instagramDisconnect(w http.ResponseWriter, r *http.Request) {
	if !s.instagramEnabled() {
		writeErr(w, http.StatusNotImplemented, errInstagramDisabled)
		return
	}
	wsID := workspaceFromCtx(r.Context())
	st, _ := s.instagramStore()
	if err := st.DeleteInstagramConnection(r.Context(), wsID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Comment-to-DM funnels (H-7). Workspace-scoped CRUD under requireWorkspace.
// PINNED CONTRACT (H-4 builds the UI to exactly this):
//
//	GET    /api/instagram/funnels        → { "funnels": [ {id,keyword,response,enabled} ] }
//	POST   /api/instagram/funnels        body {id?,keyword,response,enabled} → { "id" }
//	DELETE /api/instagram/funnels/{id}    → { "ok": true }
//
// The funnel store does not require an IG connection or the encryption key, so
// these endpoints are gated only on s.ig.Enabled() + a Postgres store (a seller
// can author funnels before/independent of connecting). The webhook that ACTS on
// them is gated on the full instagramEnabled() (connection + token).

// GET /api/instagram/funnels — list this workspace's comment-to-DM funnels.
func (s *Server) instagramFunnelsList(w http.ResponseWriter, r *http.Request) {
	st, ok := s.instagramFunnelsAvailable(w)
	if !ok {
		return
	}
	wsID := workspaceFromCtx(r.Context())
	funnels, err := st.ListInstagramFunnels(r.Context(), wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if funnels == nil {
		funnels = []bot.InstagramFunnel{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"funnels": funnels})
}

// POST /api/instagram/funnels — create (empty id) or update (id set) a funnel.
func (s *Server) instagramFunnelsUpsert(w http.ResponseWriter, r *http.Request) {
	st, ok := s.instagramFunnelsAvailable(w)
	if !ok {
		return
	}
	var body bot.InstagramFunnel
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	wsID := workspaceFromCtx(r.Context())
	saved, err := st.UpsertInstagramFunnel(r.Context(), wsID, body)
	if err != nil {
		// Validation (empty keyword/response) → 400; a missing/foreign id on update
		// → 404; anything else → 500.
		switch {
		case errors.Is(err, bot.ErrEmptyFunnel), errors.Is(err, bot.ErrFunnelTooLong):
			writeErr(w, http.StatusBadRequest, err)
		case errors.Is(err, pgx.ErrNoRows):
			writeErr(w, http.StatusNotFound, errors.New("funnel not found"))
		default:
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": saved.ID})
}

// DELETE /api/instagram/funnels/{id} — remove a funnel (idempotent).
func (s *Server) instagramFunnelsDelete(w http.ResponseWriter, r *http.Request) {
	st, ok := s.instagramFunnelsAvailable(w)
	if !ok {
		return
	}
	wsID := workspaceFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if err := st.DeleteInstagramFunnel(r.Context(), wsID, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// instagramFunnelsAvailable gates the funnel endpoints (config + a Postgres store
// implementing the funnel methods) and returns the store. On failure it writes a
// 501 and returns ok=false.
func (s *Server) instagramFunnelsAvailable(w http.ResponseWriter) (igStore, bool) {
	if !s.ig.Enabled() {
		writeErr(w, http.StatusNotImplemented, errInstagramDisabled)
		return nil, false
	}
	st, ok := s.instagramStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errInstagramDisabled)
		return nil, false
	}
	return st, true
}

// --- Callback (unauthenticated; trust the SIGNED state) ---

// GET /instagram/callback — Meta redirects the browser here with ?code & ?state.
// We verify the state (recover the workspace), exchange the code for a long-lived
// token, fetch the account, encrypt + store it, then redirect to the CRM.
func (s *Server) instagramCallback(w http.ResponseWriter, r *http.Request) {
	if !s.instagramEnabled() {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	// User declined / Meta returned an error → bounce to the UI with a flag.
	if e := q.Get("error"); e != "" {
		s.log.Warn("instagram callback error", "error", e, "reason", q.Get("error_reason"))
		s.redirectIG(w, r, "error")
		return
	}
	state := q.Get("state")
	code := q.Get("code")
	wsID, err := s.verifyState(state)
	if err != nil {
		// A bad/forged/expired state is a security signal — log + reject, never
		// proceed (this is the CSRF gate H-6 will probe).
		s.log.Warn("instagram callback: invalid state", "error", err)
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}
	if code == "" {
		s.redirectIG(w, r, "error")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	// 1. code → short-lived token + IG user id.
	ex, err := instagram.ExchangeCode(ctx, s.ig.AppID, s.ig.AppSecret, s.ig.RedirectURI, code)
	if err != nil {
		s.log.Error("instagram code exchange failed", "error", err, "workspace", wsID)
		s.redirectIG(w, r, "error")
		return
	}
	// 2. short-lived → long-lived (60-day) token.
	llToken, expiresAt, err := instagram.ExchangeForLongLivedToken(ctx, s.ig.AppSecret, ex.AccessToken)
	if err != nil {
		s.log.Error("instagram long-lived exchange failed", "error", err, "workspace", wsID)
		s.redirectIG(w, r, "error")
		return
	}
	// 3. fetch the account id + username (handle) for routing + display.
	acct, err := instagram.FetchAccount(ctx, llToken)
	if err != nil {
		s.log.Error("instagram fetch account failed", "error", err, "workspace", wsID)
		s.redirectIG(w, r, "error")
		return
	}
	igAccountID := acct.ID
	if igAccountID == "" {
		igAccountID = ex.UserID // fall back to the id from the exchange
	}
	// 4. encrypt + persist. The token never leaves the server.
	st, _ := s.instagramStore()
	if err := st.UpsertInstagramConnection(ctx, wsID, igAccountID, acct.Username, llToken, expiresAt); err != nil {
		s.log.Error("instagram store connection failed", "error", err, "workspace", wsID)
		s.redirectIG(w, r, "error")
		return
	}
	s.log.Info("instagram connected", "workspace", wsID, "ig_account_id", igAccountID, "handle", acct.Username)
	s.redirectIG(w, r, "connected")
}

// redirectIG sends the browser back to the CRM /instagram page with a status flag.
// It derives the app origin from the redirect URI (same host the SPA is served on
// in prod) — or falls back to the request's referer/host.
func (s *Server) redirectIG(w http.ResponseWriter, r *http.Request, status string) {
	dest := igAppOrigin(s.ig.RedirectURI)
	q := "?connected=1"
	if status != "connected" {
		q = "?instagram=" + status
	}
	http.Redirect(w, r, dest+"/instagram"+q, http.StatusFound)
}

// igAppOrigin extracts scheme://host from the redirect URI so the post-OAuth
// redirect lands on the CRM. The redirect URI points at the API host
// (.../instagram/callback); the CRM is a separate origin in prod, so we honour an
// explicit app origin in the path only as a best-effort — production sets the CRM
// origin via the redirect's host when they share a domain, else the SPA handles
// the ?connected flag after a top-level redirect. Kept conservative: if parsing
// fails we return "" (a relative redirect), which still works same-origin.
func igAppOrigin(redirectURI string) string {
	// Strip the path; keep scheme://host.
	if i := strings.Index(redirectURI, "://"); i >= 0 {
		rest := redirectURI[i+3:]
		host := rest
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			host = rest[:j]
		}
		return redirectURI[:i+3] + host
	}
	return ""
}

var errInstagramDisabled = errorString("instagram is not configured (set INSTAGRAM_APP_ID, INSTAGRAM_APP_SECRET, INSTAGRAM_REDIRECT_URI, INSTAGRAM_VERIFY_TOKEN, ENCRYPTION_KEY)")

// igTokenForSend resolves a workspace's decrypted long-lived token, refreshing it
// on-read when it is within refreshWindow of expiry (a background scheduler can
// replace this later — noted in the hand-back). Returns the freshest token.
const igRefreshWindow = 7 * 24 * time.Hour

func (s *Server) igTokenForSend(ctx context.Context, st igStore, wsID string) (string, error) {
	tok, exp, err := st.InstagramAccessToken(wsID)
	if err != nil {
		return "", err
	}
	if !exp.IsZero() && time.Until(exp) < igRefreshWindow {
		newTok, newExp, rerr := instagram.RefreshLongLivedToken(ctx, tok)
		if rerr != nil {
			// Refresh failed — fall through and use the existing (still-valid) token.
			s.log.Warn("instagram token refresh failed (using existing)", "workspace", wsID, "error", rerr)
			return tok, nil
		}
		// Persist the new token best-effort; either way use it for this send.
		if serr := st.SetInstagramRefreshedToken(ctx, wsID, newTok, newExp); serr != nil {
			s.log.Warn("instagram token refresh: store failed (using new token)", "workspace", wsID, "error", serr)
		}
		return newTok, nil
	}
	return tok, nil
}
