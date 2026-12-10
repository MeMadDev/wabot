package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/instagram"
	"github.com/memaddev/wabot/internal/outbound"
)

// Instagram webhook (DEV-002, ticket H-3). GET = the verify-token challenge
// (mirrors the WhatsApp GET verify); POST = inbound DMs → the SAME generic reply
// engine the WhatsApp path uses (Processor.HandleInbound), differing only in the
// transport `send` closure. Comments (entry[].changes) are H-7 — parsed but not
// acted on here. Gated: when the pillar is unconfigured both verbs 404.

// instagramWebhookRL bounds the IG webhook per source IP (Meta's egress). The real
// backstop is signature verification; this just blunts a flood. Reuses the public
// fixed-window limiter.
var instagramWebhookRL = newRateLimiter(120, time.Minute)

// igCommentChannel tags comment-to-DM rows in the messages table (dedup +
// inbox/audit). Distinct from the "instagram" DM channel so a comment id and a DM
// mid live in separate logical streams (they're different id spaces anyway).
const igCommentChannel = "instagram_comment"

// instagramVerify handles Meta's webhook verification handshake for IG (GET).
func (s *Server) instagramVerify(w http.ResponseWriter, r *http.Request) {
	if !s.ig.Enabled() {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	if q.Get("hub.mode") == "subscribe" && q.Get("hub.verify_token") == s.ig.VerifyToken {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(q.Get("hub.challenge")))
		return
	}
	http.Error(w, "verification failed", http.StatusForbidden)
}

// instagramReceive validates the signature, ACKs immediately, then processes DMs
// asynchronously (never block Meta's webhook). Mirrors the WhatsApp receive flow.
func (s *Server) instagramReceive(w http.ResponseWriter, r *http.Request) {
	if !s.instagramEnabled() {
		http.NotFound(w, r)
		return
	}
	if !instagramWebhookRL.allow(clientIP(r)) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}
	if !instagram.VerifySignature(s.ig.AppSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		s.log.Warn("invalid instagram webhook signature")
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	// ACK first so Meta never retries on our processing time.
	w.WriteHeader(http.StatusOK)

	dms, err := instagram.ParseInboundDMs(body)
	if err != nil {
		s.log.Error("parse instagram inbound failed", "error", err)
		return
	}
	for _, dm := range dms {
		dm := dm
		s.goInbound("instagram dm", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			s.handleInstagramDM(ctx, dm)
		})
	}

	// Comment events (entry[].changes, field=="comments") → comment-to-DM funnels
	// (H-7). Deterministic config (keyword → private reply), no LLM, 0 tokens.
	comments, cerr := instagram.ParseInboundComments(body)
	if cerr != nil {
		s.log.Error("parse instagram comments failed", "error", cerr)
		return
	}
	for _, c := range comments {
		c := c
		s.goInbound("instagram comment", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			s.handleInstagramComment(ctx, c)
		})
	}
}

// handleInstagramComment runs the comment-to-DM funnel for one inbound comment:
// route to the workspace, skip our own comments (loop guard), dedup by comment id,
// match the workspace's enabled funnels (first/oldest keyword substring match
// wins), and on a hit send the funnel's response as a private reply (a DM to the
// commenter). Pure config — no LLM call. Decoupled from HTTP (no http types).
func (s *Server) handleInstagramComment(ctx context.Context, c instagram.InboundComment) {
	st, ok := s.instagramStore()
	if !ok {
		return
	}
	conn, err := st.GetInstagramConnectionByAccountID(c.IGAccountID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Error("instagram: comment connection lookup failed", "error", err, "ig_account_id", c.IGAccountID)
		} else {
			s.log.Warn("instagram: comment on an unconnected account, ignoring", "ig_account_id", c.IGAccountID)
		}
		return
	}
	wsID := conn.WorkspaceID

	// Loop guard: skip comments WE posted (our own connected account replying on its
	// own media). Without this an auto-reply we leave as a comment could re-trigger.
	if c.FromIGSID != "" && c.FromIGSID == conn.IGAccountID {
		s.log.Info("instagram: skipping our own comment", "ig_account_id", c.IGAccountID, "comment_id", c.CommentID)
		return
	}

	// Resolve the workspace's bot (same v1 single-bot convention as the DM path) —
	// its id is the dedup/persistence key, matching how DM dedup records to messages.
	b, ok := s.instagramBotForWorkspace(wsID)
	if !ok {
		s.log.Warn("instagram: no bot for workspace, ignoring comment", "workspace", wsID)
		return
	}

	// Dedup by comment id (persisted, exactly like DM/WhatsApp retry dedup). A
	// redelivered comment returns false here and is dropped — never replied twice.
	if !st.RecordInbound(b.ID, c.FromIGSID, c.Text, c.CommentID, igCommentChannel, "") {
		s.log.Info("instagram: duplicate comment, skipping", "workspace", wsID, "comment_id", c.CommentID)
		return
	}

	// Match the workspace's ENABLED funnels: case-insensitive substring of keyword
	// in the comment text; first match wins (oldest funnel — ListInstagramFunnels
	// orders by created_at). No match → nothing to do.
	funnels, ferr := st.ListInstagramFunnels(ctx, wsID)
	if ferr != nil {
		s.log.Error("instagram: list funnels failed", "error", ferr, "workspace", wsID)
		return
	}
	f, matched := bot.MatchFunnel(funnels, c.Text)
	if !matched {
		return
	}

	// Send the private reply (a DM to the commenter, addressed by comment id). The
	// 7-day comment private-reply window is enforced by Meta — we send standard and
	// log a rejection rather than pre-checking the window (noted in the hand-back).
	token, terr := s.igTokenForSend(ctx, st, wsID)
	if terr != nil {
		s.log.Error("instagram: comment reply token failed", "error", terr, "workspace", wsID)
		return
	}
	mid, serr := s.igClient.SendPrivateReply(ctx, conn.IGAccountID, c.CommentID, token, f.Response)
	if serr != nil {
		s.log.Error("instagram: private reply send failed", "error", serr, "workspace", wsID, "comment_id", c.CommentID)
		return
	}
	st.RecordOutbound(b.ID, c.FromIGSID, f.Response, mid, igCommentChannel)
	s.log.Info("instagram: comment-to-DM private reply sent",
		"workspace", wsID, "comment_id", c.CommentID, "keyword", f.Keyword, "funnel_id", f.ID)
}

// handleInstagramDM routes one inbound DM to the right workspace's bot and runs the
// shared reply engine. It is decoupled from HTTP (no http types) so the inbound
// core stays queue-portable.
func (s *Server) handleInstagramDM(ctx context.Context, dm instagram.InboundDM) {
	st, ok := s.instagramStore()
	if !ok {
		return
	}
	conn, err := st.GetInstagramConnectionByAccountID(dm.IGAccountID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Error("instagram: lookup connection failed", "error", err, "ig_account_id", dm.IGAccountID)
		} else {
			s.log.Warn("instagram: DM for an unconnected account, ignoring", "ig_account_id", dm.IGAccountID)
		}
		return
	}
	wsID := conn.WorkspaceID

	// Resolve the workspace's bot to run the AI. v1: one IG per workspace → use the
	// workspace's (single) bot. If a workspace has multiple bots we use the first
	// (deterministic order), which is the same convention resolveBotForConnect uses
	// for WhatsApp. Documented in the hand-back as a v1 simplification.
	b, ok := s.instagramBotForWorkspace(wsID)
	if !ok {
		s.log.Warn("instagram: no bot for workspace, ignoring DM", "workspace", wsID)
		return
	}

	// Non-text DMs (attachments/shares/story replies) carry no actionable text; we
	// skip them rather than feed an empty body to the LLM. (A friendly fallback can
	// come later.)
	if dm.NonText || dm.Text == "" {
		s.log.Info("instagram: non-text DM skipped", "workspace", wsID, "ig_account_id", dm.IGAccountID)
		return
	}

	// Resolve / create the phone-less customer profile for this IGSID (the spine).
	if _, perr := st.ResolveProfileByIGSID(ctx, wsID, dm.SenderIGSID, ""); perr != nil {
		// Non-fatal: the reply still goes out; only the spine link is skipped.
		s.log.Warn("instagram: resolve profile failed", "workspace", wsID, "error", perr)
	}

	// The transport seam: decrypt the token (refreshing near expiry) and send via
	// the IG client. We send with the standard RESPONSE type; the 24h-window POLICY
	// is enforced by Meta (an out-of-window send is rejected and logged here) — we
	// don't pre-detect the window in v1 (noted in the hand-back).
	send := func(ctx context.Context, m outbound.Message) (string, error) {
		token, terr := s.igTokenForSend(ctx, st, wsID)
		if terr != nil {
			return "", terr
		}
		return s.igClient.SendMessage(ctx, conn.IGAccountID, dm.SenderIGSID, token, m, instagram.SendMessageOpts{})
	}

	// The contact key that flows into RecordInbound/RecordOutbound is prefixed
	// "ig:" (mirroring the web: convention PublicReply uses) so the inbox can
	// count/label/deep-link IG DM threads. NOTE: this prefix must NOT leak into
	// the spine identity key — ResolveProfileByIGSID above takes the bare IGSID
	// (customer_identities.external_id) and the send closure targets the bare
	// dm.SenderIGSID. Only the conversation contact key gets the prefix.
	s.processor.HandleInbound(ctx, b, bot.Inbound{
		SenderID:  "ig:" + dm.SenderIGSID,
		Body:      dm.Text,
		MessageID: dm.MessageID,
	}, bot.ChannelInstagram, send)
}

// instagramBotForWorkspace returns the bot to run a workspace's IG conversation:
// the live in-memory registry copy when present (so config edits are picked up),
// else the workspace's first stored bot. Returns ok=false when the workspace has
// no bot.
func (s *Server) instagramBotForWorkspace(wsID string) (*bot.Bot, bool) {
	bots, err := s.store.ListByWorkspace(wsID, bot.VerticalNone)
	if err != nil || len(bots) == 0 {
		return nil, false
	}
	cfg := bots[0]
	// Prefer the registry's live copy (hot-reloaded config) when it has this id.
	if s.registry != nil {
		if b := s.registry.ByID(cfg.ID); b != nil {
			return b, true
		}
	}
	return cfg.ToBot(), true
}
