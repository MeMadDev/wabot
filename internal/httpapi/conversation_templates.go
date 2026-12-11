package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// The 24-hour window in the inbox (PET_TEMPLATES_PLAN S2). Outside it WhatsApp
// accepts only approved templates, so free text and media are refused before
// any upload or send, and the chat offers the templates it can send instead.

// Stable codes the chat switches on (opted_out and rate_limited are the pet codes).
const (
	codeWindowClosed        = "window_closed"
	codeBotPaused           = "bot_paused"
	codeNoConversation      = "no_conversation"
	codeTemplateNotSendable = "template_not_sendable"
	codeParamsInvalid       = "params_invalid"
	codeMarketingLimit      = "marketing_limit"
	codeTemplateSendFailed  = "send_failed"
	codeInvalidRequest      = "invalid_request"
)

const (
	msgWindowClosed        = "This chat is past WhatsApp's 24-hour window. Send an approved template instead."
	msgWindowCheckFailed   = "Couldn't check this chat's reply window — please try again."
	msgBotPaused           = "SmartSeller has paused this bot, so messages can't be sent from it. Contact support."
	msgNoConversation      = "You can send a template only to a customer who has messaged this number."
	msgOptedOut            = "This customer sent STOP, so WhatsApp messages to them are off. They can send START to turn them back on."
	msgOptOutCheckFailed   = "Couldn't check this customer's WhatsApp preferences — please try again."
	msgTemplateNotSendable = "This template can't be sent from a chat. Pick an approved template from the list."
	msgMarketingLimit      = "WhatsApp held back this marketing message to limit how many this customer gets. Try again later, or send a utility template."
	msgTemplateSendFailed  = "Couldn't send the template just now — please try again."
	msgTemplateLookup      = "Couldn't load your templates — please try again."
	msgTemplateRateLimited = "Too many template sends — try again in a minute."
)

// maxTemplateSendBody bounds the POST body (a template id + a few short values).
const maxTemplateSendBody = 16 << 10

// templateSendRL throttles inbox template sends per workspace (each is a paid
// Meta message), like mediaReplyRL.
var templateSendRL = newRateLimiter(20, time.Minute)

// writeChatCode writes {"code","message"}: the chat's error shape.
func writeChatCode(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"code": code, "message": msg})
}

// chatInWindow reports whether waID's last inbound WhatsApp message to the bot's
// number is inside the 24-hour window (marketing.WindowStore.InWindowPhones, which
// keeps a 15-minute margin). No window capability (file mode) or no workspace =
// open, as before the guard.
func (s *Server) chatInWindow(cfg bot.BotConfig, waID string) (bool, error) {
	ws, ok := s.store.(marketing.WindowStore)
	if !ok || cfg.WorkspaceID == "" {
		return true, nil
	}
	in, err := ws.InWindowPhones(cfg.WorkspaceID, cfg.PhoneNumberID, []string{waID})
	if err != nil {
		return false, err
	}
	return in[waID], nil
}

// refuseManualSend writes the refusal and reports true when a free-form staff
// send must not happen: 409 bot_paused for an admin-paused bot, 409
// window_closed past the 24-hour window (500 when it can't be read).
// Non-WhatsApp peers and unconnected bots pass through to their own refusals.
func (s *Server) refuseManualSend(w http.ResponseWriter, cfg bot.BotConfig, waID string) bool {
	if !isWhatsAppReplyable(waID) || !bot.HasWhatsAppNumber(cfg.PhoneNumberID) {
		return false
	}
	if cfg.AdminPaused {
		writeChatCode(w, http.StatusConflict, codeBotPaused, msgBotPaused)
		return true
	}
	open, err := s.chatInWindow(cfg, waID)
	if err != nil {
		s.log.Error("reply window check failed", "bot", cfg.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString(msgWindowCheckFailed))
		return true
	}
	if !open {
		writeChatCode(w, http.StatusConflict, codeWindowClosed, msgWindowClosed)
		return true
	}
	return false
}

// writeBotPaused answers a send the processor refused for an admin pause.
func writeBotPaused(w http.ResponseWriter) {
	writeChatCode(w, http.StatusConflict, codeBotPaused, msgBotPaused)
}

type inboxTemplateVar struct {
	Index int `json:"index"`
	// Label is "{{n}}": owner templates store no variable names.
	Label  string `json:"label"`
	Sample string `json:"sample"`
}

type inboxTemplate struct {
	ID        string                     `json:"id"`
	Name      string                     `json:"name"`
	Category  string                     `json:"category"`
	Language  string                     `json:"language"`
	Header    string                     `json:"header"` // static text header, "" when none
	Body      string                     `json:"body"`
	Footer    string                     `json:"footer"`
	Buttons   []marketing.TemplateButton `json:"buttons"`
	Variables []inboxTemplateVar         `json:"variables"`
}

// inboxTemplates is what the chat shows when it needs a template. Pending and
// rejected count this mode's templates of a sendable shape in that review state.
type inboxTemplates struct {
	InWindow bool `json:"in_window"`
	OptedOut bool `json:"opted_out"`
	// OptedOutMessage is the sentence the chat shows when OptedOut ("" otherwise).
	OptedOutMessage string          `json:"opted_out_message,omitempty"`
	Connected       bool            `json:"connected"`
	Templates       []inboxTemplate `json:"templates"`
	Pending         int             `json:"pending"`
	Rejected        int             `json:"rejected"`
}

func toInboxTemplate(t marketing.Template) inboxTemplate {
	n := marketing.TemplateVariableCount(t.Body)
	vars := make([]inboxTemplateVar, n)
	for i := range vars {
		v := inboxTemplateVar{Index: i + 1, Label: fmt.Sprintf("{{%d}}", i+1)}
		if i < len(t.VariableSamples) {
			v.Sample = t.VariableSamples[i]
		}
		vars[i] = v
	}
	btns := t.Buttons
	if btns == nil {
		btns = []marketing.TemplateButton{}
	}
	header := ""
	if t.HeaderFormat == marketing.HeaderText {
		header = t.Header // InboxTemplateShape admits only a variable-free text header
	}
	return inboxTemplate{ID: t.ID, Name: t.Name, Category: t.Category, Language: t.Language,
		Header: header, Body: t.Body, Footer: t.Footer, Buttons: btns, Variables: vars}
}

// modeTemplates lists the bot's workspace's templates of its mode (no store or
// workspace = none). The send path lists too rather than GetMarketingTemplate:
// its untyped error can't tell "not found" (→ template_not_sendable) from a
// failed read (→ 500).
func (s *Server) modeTemplates(cfg bot.BotConfig) ([]marketing.Template, error) {
	ms, ok := s.marketingStore()
	if !ok || cfg.WorkspaceID == "" {
		return nil, nil
	}
	return ms.ListMarketingTemplates(cfg.WorkspaceID, cfg.Vertical)
}

// GET /api/bots/{id}/conversations/{waId}/templates
func (s *Server) conversationTemplates(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	waID := chi.URLParam(r, "waId")
	if !isWhatsAppReplyable(waID) {
		writeChannelNotReplyable(w, waID)
		return
	}
	out := inboxTemplates{Connected: bot.HasWhatsAppNumber(cfg.PhoneNumberID), Templates: []inboxTemplate{}}
	var err error
	if out.Connected {
		if out.InWindow, err = s.chatInWindow(cfg, waID); err != nil {
			s.log.Error("reply window check failed", "bot", cfg.ID, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString(msgWindowCheckFailed))
			return
		}
	}
	if out.OptedOut, err = s.processor.OptedOutOfMode(r.Context(), cfg.WorkspaceID, cfg.Vertical, waID); err != nil {
		s.log.Error("inbox opt-out check failed", "bot", cfg.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString(msgOptOutCheckFailed))
		return
	}
	if out.OptedOut {
		out.OptedOutMessage = msgOptedOut
	}
	tpls, err := s.modeTemplates(cfg)
	if err != nil {
		s.log.Error("list inbox templates failed", "bot", cfg.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString(msgTemplateLookup))
		return
	}
	for _, t := range tpls {
		if !marketing.InboxTemplateShape(t) {
			continue
		}
		switch t.MetaStatus {
		case marketing.TemplateApproved:
			out.Templates = append(out.Templates, toInboxTemplate(t))
		case marketing.TemplatePending:
			out.Pending++
		case marketing.TemplateRejected:
			out.Rejected++
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// hasConversation reports whether waID has messaged the bot (false when the
// store can't tell: a template never opens a conversation blind). ManualTemplate
// also refuses a waID that is not a canonical WhatsApp id.
func (s *Server) hasConversation(cfg bot.BotConfig, waID string) (bool, error) {
	ic, ok := s.store.(bot.InboundChecker)
	if !ok {
		return false, nil
	}
	return ic.HasInboundFrom(cfg.ID, waID)
}

// POST /api/bots/{id}/conversations/{waId}/template {"template_id","params"}
func (s *Server) sendConversationTemplate(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	waID := chi.URLParam(r, "waId")
	if !templateSendRL.allow(cfg.WorkspaceID) {
		writeChatCode(w, http.StatusTooManyRequests, petCodeRateLimited, msgTemplateRateLimited)
		return
	}
	var body struct {
		TemplateID string   `json:"template_id"`
		Params     []string `json:"params"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTemplateSendBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeChatCode(w, http.StatusBadRequest, codeInvalidRequest, "Invalid request.")
		return
	}
	send := bot.TemplateSend{BotID: cfg.ID, PhoneNumberID: cfg.PhoneNumberID, AdminPaused: cfg.AdminPaused,
		WorkspaceID: cfg.WorkspaceID, Vertical: cfg.Vertical, To: waID, Params: body.Params}
	if isWhatsAppReplyable(waID) && bot.HasWhatsAppNumber(cfg.PhoneNumberID) {
		var err error
		if send.HasConversation, err = s.hasConversation(cfg, waID); err != nil {
			s.log.Error("inbound lookup for inbox template failed", "bot", cfg.ID, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString(msgTemplateLookup))
			return
		}
		tpls, err := s.modeTemplates(cfg)
		if err != nil {
			s.log.Error("load template for inbox send failed", "bot", cfg.ID, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString(msgTemplateLookup))
			return
		}
		for i := range tpls {
			if body.TemplateID != "" && tpls[i].ID == body.TemplateID {
				send.Template = &tpls[i]
				break
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	text, err := s.processor.ManualTemplate(ctx, send)
	if err != nil {
		s.writeTemplateSendErr(w, cfg, waID, err)
		return
	}
	writeJSON(w, http.StatusOK, bot.StoredMessage{
		Direction: "out", Body: text, Status: "sent", CreatedAt: time.Now().Format(time.RFC3339),
	})
}

// writeTemplateSendErr maps a ManualTemplate refusal to its status and code.
func (s *Server) writeTemplateSendErr(w http.ResponseWriter, cfg bot.BotConfig, waID string, err error) {
	var pe *marketing.TemplateParamsError
	switch {
	case errors.Is(err, bot.ErrChannelNotReplyable):
		writeChannelNotReplyable(w, waID)
	case errors.Is(err, bot.ErrWhatsAppNotConnected):
		writeWhatsAppNotConnected(w)
	case errors.Is(err, bot.ErrBotAdminPaused):
		writeBotPaused(w)
	case errors.Is(err, bot.ErrNoConversation):
		writeChatCode(w, http.StatusConflict, codeNoConversation, msgNoConversation)
	case errors.Is(err, bot.ErrNoWorkspace):
		writeErr(w, http.StatusInternalServerError, err)
	case errors.Is(err, bot.ErrOptOutCheck):
		s.log.Error("inbox template opt-out check failed", "bot", cfg.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString(msgOptOutCheckFailed))
	case errors.Is(err, bot.ErrOptedOut):
		writeChatCode(w, http.StatusConflict, petCodeOptedOut, msgOptedOut)
	case errors.Is(err, bot.ErrTemplateNotSendable):
		writeChatCode(w, http.StatusConflict, codeTemplateNotSendable, msgTemplateNotSendable)
	case errors.As(err, &pe):
		writeChatCode(w, http.StatusBadRequest, codeParamsInvalid, "Check the values: "+pe.Reason+".")
	case writeSendGateErr(w, err):
	case errors.Is(err, bot.ErrMarketingLimit):
		writeChatCode(w, http.StatusConflict, codeMarketingLimit, msgMarketingLimit)
	default:
		s.log.Warn("inbox template send failed", "bot", cfg.ID, "error", err)
		writeChatCode(w, http.StatusBadGateway, codeTemplateSendFailed, msgTemplateSendFailed)
	}
}
