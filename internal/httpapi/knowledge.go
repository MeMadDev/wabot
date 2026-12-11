package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/knowledge"
)

// "Teach your bot" API (migration 0045) — workspace-scoped under /api/bots/{id}:
//
//	GET    /knowledge                          → {facts, questions, checklist, max_facts, open_questions, questions_full}
//	POST   /knowledge/facts                    {question, answer, topic_key?} → fact
//	PUT    /knowledge/facts/{fid}              {question, answer, topic_key?} → fact
//	DELETE /knowledge/facts/{fid}
//	POST   /knowledge/questions/{qid}/answer   {answer, question?} → fact (question resolved)
//	POST   /knowledge/questions/{qid}/dismiss
//	PUT    /knowledge/business-type            {business_type} (409 when the bot's mode sets it)
//
// Facts apply to the live bot immediately (no draft step): each is a small,
// explicit owner-typed entry, read fresh on every reply like the catalogue.

const maxKnowledgeBody = 8 << 10

var errBusinessTypeLocked = errors.New("this bot's business type is set by its mode")

// businessTypeStore is the bots.business_type accessor (PostgresStore).
type businessTypeStore interface {
	BotBusinessType(wsID, botID string) (string, error)
	SetBotBusinessType(wsID, botID, industry string) error
}

// workspace reads the workspace by id; ok=false when the store can't say.
func (s *Server) workspace(wsID string) (bot.Workspace, bool) {
	ws, ok := s.store.(interface {
		GetWorkspace(id string) (bot.Workspace, error)
	})
	if !ok {
		return bot.Workspace{}, false
	}
	w, err := ws.GetWorkspace(wsID)
	if err != nil {
		return bot.Workspace{}, false
	}
	return w, true
}

// verticalIndustry is the checklist a bot's mode implies ("" for Products
// mode): a Pets bot gets the pet-shop checklist without picking it. The bot's
// own mode, never the workspace's active one (a Products bot stays generic
// while the workspace shows Pets).
func verticalIndustry(vertical string) string {
	if vertical == bot.VerticalPetShop {
		return knowledge.IndustryPetShop
	}
	return ""
}

// checklistFor is the bot's "common details" checklist: the bot mode's type
// (locked), else the owner-picked one, else one guessed from the bot. The Teach page and
// Meera's teach tool both read it, so they always agree.
func (s *Server) checklistFor(wsID string, b bot.BotConfig, facts []knowledge.Fact) knowledge.Checklist {
	chosen := ""
	if bt, ok := s.store.(businessTypeStore); ok {
		chosen, _ = bt.BotBusinessType(wsID, b.ID)
	}
	return knowledge.BuildChecklistWithDefault(chosen, verticalIndustry(b.Vertical), b.Name, b.SystemPrompt, facts)
}

func (s *Server) knowledgeRoutes(r chi.Router) {
	r.Get("/bots/{id}/knowledge", s.getKnowledge)
	r.Post("/bots/{id}/knowledge/facts", s.saveKnowledgeFact)
	r.Put("/bots/{id}/knowledge/facts/{fid}", s.saveKnowledgeFact)
	r.Delete("/bots/{id}/knowledge/facts/{fid}", s.deleteKnowledgeFact)
	r.Post("/bots/{id}/knowledge/questions/{qid}/answer", s.answerKnowledgeQuestion)
	r.Post("/bots/{id}/knowledge/questions/{qid}/dismiss", s.dismissKnowledgeQuestion)
	r.Put("/bots/{id}/knowledge/business-type", s.setKnowledgeBusinessType)
}

// knowledgeCtx resolves the store + a bot in the caller's workspace and active
// mode, writing the error response itself when either is missing (ok=false →
// handler returns).
func (s *Server) knowledgeCtx(w http.ResponseWriter, r *http.Request) (knowledge.Store, string, bot.BotConfig, bool) {
	ks, ok := s.store.(knowledge.Store)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("teach your bot requires postgres"))
		return nil, "", bot.BotConfig{}, false
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return nil, "", bot.BotConfig{}, false
	}
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return nil, "", bot.BotConfig{}, false
	}
	return ks, wsID, cfg, true
}

func (s *Server) getKnowledge(w http.ResponseWriter, r *http.Request) {
	ks, wsID, cfg, ok := s.knowledgeCtx(w, r)
	if !ok {
		return
	}
	facts, err := ks.ListFacts(wsID, cfg.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	questions, err := ks.ListUnanswered(wsID, cfg.ID, knowledge.StatusOpen, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	openCount, err := ks.OpenUnansweredCount(wsID, cfg.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"facts":          facts,
		"questions":      questions,
		"checklist":      s.checklistFor(wsID, cfg, facts),
		"max_facts":      knowledge.MaxFacts,
		"open_questions": openCount,
		// New questions stop being captured at the cap — the CRM asks the owner
		// to answer or dismiss some.
		"questions_full": openCount >= knowledge.MaxOpenQuestions,
	})
}

// decodeFact reads + sanitizes + validates a fact body (writes 400 on failure).
func decodeFact(w http.ResponseWriter, r *http.Request) (knowledge.Fact, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxKnowledgeBody)
	var f knowledge.Fact
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return f, false
	}
	f.Question = stripUnsafeField(f.Question)
	f.Answer = stripUnsafeField(f.Answer)
	f.TopicKey = stripUnsafeField(f.TopicKey)
	f, err := knowledge.CleanFact(f)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return f, false
	}
	return f, true
}

func writeKnowledgeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, knowledge.ErrNotFound):
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	case errors.Is(err, knowledge.ErrTooManyFacts):
		writeErr(w, http.StatusConflict, err)
	default:
		writeErr(w, http.StatusInternalServerError, err)
	}
}

func pathInt(r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return v, err == nil && v > 0
}

func (s *Server) saveKnowledgeFact(w http.ResponseWriter, r *http.Request) {
	ks, wsID, cfg, ok := s.knowledgeCtx(w, r)
	if !ok {
		return
	}
	f, ok := decodeFact(w, r)
	if !ok {
		return
	}
	f.ID = 0
	if chi.URLParam(r, "fid") != "" {
		id, ok := pathInt(r, "fid")
		if !ok {
			writeErr(w, http.StatusBadRequest, errors.New("invalid id"))
			return
		}
		f.ID = id
	}
	saved, err := ks.SaveFact(wsID, cfg.ID, f)
	if err != nil {
		writeKnowledgeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteKnowledgeFact(w http.ResponseWriter, r *http.Request) {
	ks, wsID, cfg, ok := s.knowledgeCtx(w, r)
	if !ok {
		return
	}
	id, ok := pathInt(r, "fid")
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("invalid id"))
		return
	}
	if err := ks.DeleteFact(wsID, cfg.ID, id); err != nil {
		writeKnowledgeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) answerKnowledgeQuestion(w http.ResponseWriter, r *http.Request) {
	ks, wsID, cfg, ok := s.knowledgeCtx(w, r)
	if !ok {
		return
	}
	qid, ok := pathInt(r, "qid")
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("invalid id"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxKnowledgeBody)
	var body knowledge.Fact
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
		return
	}
	body.Question = stripUnsafeField(body.Question)
	if strings.TrimSpace(body.Question) == "" {
		// No detail name sent: fall back to a cleaned, capped form of the question.
		q, err := ks.GetUnanswered(wsID, cfg.ID, qid)
		if err != nil {
			writeKnowledgeErr(w, err)
			return
		}
		body.Question = knowledge.DefaultFactName(stripUnsafeField(q.Question))
	}
	body.Answer = stripUnsafeField(body.Answer)
	body.TopicKey = stripUnsafeField(body.TopicKey)
	f, err := knowledge.CleanFact(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := ks.AnswerQuestion(wsID, cfg.ID, qid, f)
	if err != nil {
		writeKnowledgeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) dismissKnowledgeQuestion(w http.ResponseWriter, r *http.Request) {
	ks, wsID, cfg, ok := s.knowledgeCtx(w, r)
	if !ok {
		return
	}
	qid, ok := pathInt(r, "qid")
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("invalid id"))
		return
	}
	if err := ks.SetQuestionStatus(wsID, cfg.ID, qid, knowledge.StatusDismissed); err != nil {
		writeKnowledgeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setKnowledgeBusinessType(w http.ResponseWriter, r *http.Request) {
	_, wsID, cfg, ok := s.knowledgeCtx(w, r)
	if !ok {
		return
	}
	bt, ok := s.store.(businessTypeStore)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("requires postgres"))
		return
	}
	if verticalIndustry(cfg.Vertical) != "" {
		writeErr(w, http.StatusConflict, errBusinessTypeLocked)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxKnowledgeBody)
	var body struct {
		BusinessType string `json:"business_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !knowledge.ValidIndustry(body.BusinessType) {
		writeErr(w, http.StatusBadRequest, errors.New("pick a business type from the list"))
		return
	}
	if err := bt.SetBotBusinessType(wsID, cfg.ID, body.BusinessType); err != nil {
		writeKnowledgeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
