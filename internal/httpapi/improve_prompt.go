package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/bot"
)

// improvePromptRL caps the LLM prompt-improvement endpoint per workspace (cost backstop).
var improvePromptRL = newRateLimiter(15, time.Minute)

const (
	maxImproveDraft  = 8000     // draft_prompt chars sent to the LLM
	maxImproveChange = 500      // change_request chars sent to the LLM
	maxImproveName   = 200      // business_name chars sent to the LLM
	maxImproveBody   = 32 << 10 // request-body cap (well above the field caps + JSON overhead)
)

// improvePromptResp is the FROZEN response contract the setup wizard + settings editor
// build against. In config mode SuggestedTemplates is always [] (prompt-only surface).
type improvePromptResp struct {
	ImprovedPrompt     string         `json:"improved_prompt"`
	SuggestedTemplates []bot.Template `json:"suggested_templates"`
	Summary            []string       `json:"summary"`
}

// improvePrompt runs the LLM prompt reframe/edit. It writes nothing. One endpoint,
// two modes (branch on change_request): empty → setup reframe (returns templates);
// present → config edit (templates forced empty). Mirrors generateBot's shape.
func (s *Server) improvePrompt(w http.ResponseWriter, r *http.Request) {
	if s.provider == nil {
		writeErr(w, http.StatusNotImplemented, errorString("prompt improvement unavailable"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !improvePromptRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please wait a moment"))
		return
	}
	if !s.reserveAI(w, wsID, bot.AIImprovePrompt) {
		return
	}

	var body struct {
		BusinessName  string `json:"business_name"`
		DraftPrompt   string `json:"draft_prompt"`
		ChangeRequest string `json:"change_request"`
	}
	// Cap the body before decoding so an oversized POST can't exhaust memory ahead
	// of the per-field caps below.
	r.Body = http.MaxBytesReader(w, r.Body, maxImproveBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, errors.New("request body too large"))
		} else {
			writeErr(w, http.StatusBadRequest, err)
		}
		return
	}
	body.BusinessName = strings.TrimSpace(body.BusinessName)
	body.DraftPrompt = strings.TrimSpace(body.DraftPrompt)
	body.ChangeRequest = strings.TrimSpace(body.ChangeRequest)
	if body.DraftPrompt == "" && body.ChangeRequest == "" {
		writeErr(w, http.StatusBadRequest, errors.New("draft_prompt or change_request is required"))
		return
	}
	// Server-cap every field that flows into the LLM (cost + prompt-injection surface).
	if len(body.BusinessName) > maxImproveName {
		body.BusinessName = body.BusinessName[:maxImproveName]
	}
	if len(body.DraftPrompt) > maxImproveDraft {
		body.DraftPrompt = body.DraftPrompt[:maxImproveDraft]
	}
	if len(body.ChangeRequest) > maxImproveChange {
		body.ChangeRequest = body.ChangeRequest[:maxImproveChange]
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res, err := bot.ImprovePrompt(ctx, s.provider, bot.ImproveInput{
		BusinessName:  body.BusinessName,
		DraftPrompt:   body.DraftPrompt,
		ChangeRequest: body.ChangeRequest,
		Vertical:      modeFromCtx(r.Context()),
	})
	if err != nil {
		// Don't echo the raw upstream LLM error (vendor/model/status) to the client;
		// the detail is captured server-side by the logging provider.
		s.log.Warn("improve prompt failed", "workspace", wsID, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("couldn't improve the prompt, please try again"))
		return
	}
	// Always emit well-formed arrays (never JSON null) for the frozen contract.
	tmpls := res.SuggestedTemplates
	if tmpls == nil {
		tmpls = []bot.Template{}
	}
	summary := res.Summary
	if summary == nil {
		summary = []string{}
	}
	writeJSON(w, http.StatusOK, improvePromptResp{
		ImprovedPrompt:     res.ImprovedPrompt,
		SuggestedTemplates: tmpls,
		Summary:            summary,
	})
}
