package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/textcap"
)

const (
	maxPublicInputLen = 1000     // cap a single public message
	maxPublicChatBody = 16 << 10 // the JSON envelope: text (escaped, up to 6× its bytes) + session
)

// publicCapReply answers a widget visitor once the bot's daily cap is reached,
// in the language of the visitor's message.
var publicCapReply = langdetect.Copy{
	langdetect.English:  "Sorry, this assistant is taking a break (daily limit reached). Please try again later. 🙏",
	langdetect.Hinglish: "Sorry, yeh assistant abhi break par hai (aaj ki limit poori ho gayi). Thodi der baad phir try kijiye. 🙏",
	langdetect.Hindi:    "माफ़ कीजिए, यह असिस्टेंट अभी ब्रेक पर है (आज की लिमिट पूरी हो गई)। कृपया थोड़ी देर बाद फिर कोशिश करें। 🙏",
}

// publicRL bounds public requests per client IP (best-effort; the client IP can
// be obscured behind proxies). publicBotRL bounds requests PER BOT, which can't
// be spoofed (the bot id is the URL path) and is the real cost backstop together
// with the durable daily cap.
var (
	publicRL    = newRateLimiter(30, time.Minute)
	publicBotRL = newRateLimiter(20, time.Minute)
)

// publicRoutes mounts the UNAUTHENTICATED public chat surface (shareable link +
// website widget). It has its OWN permissive CORS and is NOT behind requireAuth.
// Every guardrail (per-bot enable flag, rate limit, daily cap, input cap) lives
// here so an open LLM endpoint can't be abused.
func (s *Server) publicRoutes(r chi.Router) {
	r.Use(s.publicCORS)
	r.Use(answerPreflight)
	r.Get("/bots/{id}", s.publicBotInfo)
	r.Post("/chat/{id}", s.publicChat)
	// Public price book for the marketing site (live, admin-editable prices).
	// Unauthenticated by design (public data, no login on the site) but rate-limited
	// + cached — see publicPlans.
	r.Get("/plans", s.publicPlans)
	// Platform subscription billing webhook (Razorpay order.paid → activate product).
	// Authoritative confirmation independent of the browser. Signature-verified.
	r.Post("/billing/webhook", s.billingWebhook)
	// Published storefront for the public SSR renderer (read-only, rate-limited).
	r.Get("/site/{slug}", s.publicSite)
	// S9 multi-page: one product's detail for the SSR product page (/product/<handle>).
	r.Get("/site/{slug}/product/{handle}", s.publicProductPage)
	// Storefront commerce (Phase G1.5): order → pay → confirm → status.
	r.Post("/site/{slug}/quote", s.publicQuote)
	r.Post("/site/{slug}/order", s.publicCreateOrder)
	r.Post("/site/{slug}/pay/{ref}", s.publicStartPayment)
	r.Post("/site/{slug}/pay/{ref}/confirm", s.publicConfirmPayment)
	r.Get("/site/{slug}/order/{ref}", s.publicOrderStatus)
	// Razorpay server-to-server payment webhook (per-merchant, signature-verified).
	r.Post("/site/{slug}/razorpay/webhook", s.razorpayWebhook)
	// Reviews & ratings (Tier 2).
	r.Get("/site/{slug}/reviews", s.publicListReviews)
	r.Post("/site/{slug}/reviews", s.publicCreateReview)
	// Reviews pillar — Google reputation landing (id = workspace id).
	r.Get("/review/{id}", s.publicReviewLanding)
	r.Post("/review/{id}/suggest", s.publicReviewSuggest)
	r.Post("/review/{id}/submit", s.publicReviewSubmit)
	// Per-store customer accounts (Phase W-E) — bearer-token (X-Customer-Token) auth.
	r.Post("/site/{slug}/account/signup", s.customerSignup)
	r.Post("/site/{slug}/account/login", s.customerLogin)
	r.Get("/site/{slug}/account", s.customerMe)
	r.Put("/site/{slug}/account/profile", s.customerUpdateProfile)
	r.Post("/site/{slug}/account/addresses", s.customerAddAddress)
	r.Delete("/site/{slug}/account/addresses/{addressID}", s.customerDeleteAddress)
}

// publicCORS allows any origin (so the widget works on customer sites) but never
// credentials. It is mounted ONLY on /public — the authed /api CORS stays locked.
func (s *Server) publicCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Customer-Token")
		w.Header().Set("Access-Control-Max-Age", "86400")
		next.ServeHTTP(w, r)
	})
}

// publicBotInfo returns the minimal info the public chat UI needs (name only) —
// never the prompt, products, or config. 404 if the bot isn't public.
func (s *Server) publicBotInfo(w http.ResponseWriter, r *http.Request) {
	b := s.registry.ByID(chi.URLParam(r, "id"))
	if b == nil || !b.PublicEnabled {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": b.Name})
}

// publicChat handles one message from the public link/widget.
func (s *Server) publicChat(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	b := s.registry.ByID(id)
	if b == nil || !b.PublicEnabled {
		writeErr(w, http.StatusNotFound, errors.New("not found")) // don't reveal disabled bots
		return
	}
	// Per-IP (best-effort) AND per-bot (spoof-proof) rate limits.
	if !publicRL.allow(clientIP(r)) || !publicBotRL.allow(id) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please slow down"))
		return
	}

	var body struct {
		Text    string `json:"text"`
		Session string `json:"session"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPublicChatBody)).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(w, http.StatusRequestEntityTooLarge, errors.New("message too long"))
			return
		}
		writeErr(w, http.StatusBadRequest, errors.New("text is required"))
		return
	}
	body.Text = textcap.Bytes(body.Text, maxPublicInputLen)

	session := body.Session
	if !validSessionID(session) {
		session = newSessionID()
	}

	// Durable per-bot daily cap (circuit breaker): reserve a slot ATOMICALLY
	// before any LLM work; if it's over the cap, reply politely and don't call
	// the model. This closes the check-then-act race under concurrency.
	if us, ok := s.store.(bot.PublicUsageStore); ok {
		if n, err := us.ReservePublicSlot(id); err == nil && n > bot.PublicDailyMessageCap {
			writeJSON(w, http.StatusOK, map[string]any{
				"session":  session,
				"messages": []renderMsg{{Type: "text", Text: publicCapReply.In(langdetect.Detect(body.Text))}},
			})
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	msgs, tokens := s.processor.PublicReply(ctx, b, session, body.Text)
	if us, ok := s.store.(bot.PublicUsageStore); ok {
		us.AddPublicTokens(id, tokens)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"session":  session,
		"messages": renderMessages(msgs),
	})
}

// clientIP returns a best-effort client IP for per-IP rate limiting. It uses the
// RIGHT-most X-Forwarded-For entry (the hop added by the trusted proxy in front
// of us) rather than the left-most, which a client can spoof. This is only
// best-effort — the per-bot rate limit + daily cap are the spoof-proof backstops.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// maxSessionIDLen caps a visitor-supplied session id: it becomes the chat id
// ("web:<session>") in the inbox, notifications and deep links.
const maxSessionIDLen = 64

// validSessionID accepts 1-64 characters of [A-Za-z0-9_-]; anything else gets
// a fresh server-made id.
func validSessionID(s string) bool {
	if s == "" || len(s) > maxSessionIDLen {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// newSessionID returns an opaque random session id for a web visitor.
func newSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
