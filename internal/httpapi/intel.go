package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/intel"
)

// intelStore is the persistence surface the Brain's HTTP handlers need (beyond what
// the engine itself uses). Implemented by bot.PostgresStore; nil/absent in file mode.
type intelStore interface {
	ListAgents() ([]intel.Agent, error)
	UpdateAgent(a intel.Agent) error
	UpsertAgentOverride(wsID string, o intel.Override) error
	SetWorkspaceGoals(wsID, goals string) error
	LatestBrief(wsID string) (*intel.Brief, error)
	SetRecommendationStatus(wsID, id, status string) error
	GetRecommendation(wsID, id string) (intel.Recommendation, error)
	ResolveAudience(wsID, capabilityID string) ([]intel.CustomerBrief, error)
	SaveRecommendationDraft(wsID, id, message string, audienceCount int) error
	WorkspaceMeta(wsID string) (string, string)
}

func (s *Server) intelStore() (intelStore, bool) {
	st, ok := s.store.(intelStore)
	return st, ok
}

// GET /api/brief — the Daily Business Brief. Returns the latest persisted brief; if
// none exists yet, generates one on-demand (and persists it).
func (s *Server) getBrief(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok || s.intel == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	brief, err := st.LatestBrief(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if brief == nil {
		brief, err = s.intel.GenerateBrief(r.Context(), wsID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, brief)
}

// POST /api/brief/refresh — regenerate the brief now.
func (s *Server) refreshBrief(w http.ResponseWriter, r *http.Request) {
	if s.intel == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("the intelligence engine is not configured"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace"))
		return
	}
	brief, err := s.intel.GenerateBrief(r.Context(), wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, brief)
}

// GET /api/intel/agents — the EFFECTIVE roster for this business (global templates ⊕
// the workspace's overrides), so the owner sees + tunes their own team.
func (s *Server) getIntelAgents(w http.ResponseWriter, r *http.Request) {
	if s.intel == nil {
		writeJSON(w, http.StatusOK, []intel.Agent{})
		return
	}
	wsID := workspaceFromCtx(r.Context())
	agents, err := s.intel.EffectiveAgents(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if agents == nil {
		agents = []intel.Agent{}
	}
	writeJSON(w, http.StatusOK, agents)
}

// PUT /api/intel/agents/{slug} — per-business override of an agent (skill/goal/enabled).
// A null skill_prompt/enabled clears that override (inherit the global default).
func (s *Server) updateIntelAgent(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("intelligence requires the database backend"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	slug := chi.URLParam(r, "slug")
	if wsID == "" || slug == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or agent"))
		return
	}
	var body struct {
		SkillPrompt *string `json:"skill_prompt"`
		Enabled     *bool   `json:"enabled"`
		Goal        string  `json:"goal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if err := st.UpsertAgentOverride(wsID, intel.Override{
		AgentSlug: slug, SkillPrompt: body.SkillPrompt, Enabled: body.Enabled, Goal: body.Goal,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// PUT /api/intel/goals — the business's overall growth goal (fed to every agent).
func (s *Server) updateIntelGoals(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("intelligence requires the database backend"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace"))
		return
	}
	var body struct {
		Goals string `json:"goals"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if err := st.SetWorkspaceGoals(wsID, body.Goals); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// PUT /api/recommendations/{id} — act on a recommendation (approve/dismiss/executed).
func (s *Server) updateRecommendation(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("intelligence requires the database backend"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if wsID == "" || id == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or id"))
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	switch body.Status {
	case "approved", "dismissed", "executed", "suggested":
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid status"))
		return
	}
	if err := st.SetRecommendationStatus(wsID, id, body.Status); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/recommendations/{id}/draft — approve a recommendation AND prepare it to
// send: draft a plain-language message + resolve the exact audience from the spine.
// Returns the draft for the owner to review/edit/send.
func (s *Server) draftRecommendation(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok || s.intel == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("the intelligence engine is not configured"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if wsID == "" || id == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or id"))
		return
	}
	rec, err := st.GetRecommendation(wsID, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("recommendation not found"))
		return
	}
	audience, _ := st.ResolveAudience(wsID, rec.CapabilityID)
	bizName, goal := st.WorkspaceMeta(wsID)
	msg, err := s.intel.DraftMessage(r.Context(), rec.CapabilityID, bizName, goal)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("could not draft a message: %w", err))
		return
	}
	_ = st.SaveRecommendationDraft(wsID, id, msg, len(audience))

	sample := make([]string, 0, 5)
	for _, c := range audience {
		if len(sample) >= 5 {
			break
		}
		name := c.Name
		if name == "" {
			name = c.Phone
		}
		sample = append(sample, name)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"capability_id":   rec.CapabilityID,
		"message":         msg,
		"audience_count":  len(audience),
		"audience_sample": sample,
	})
}

// --- Admin: the global agent roster (default skills) ---

// GET /api/admin/agents — list the global agent templates.
func (s *Server) adminListAgents(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeJSON(w, http.StatusOK, []intel.Agent{})
		return
	}
	agents, err := st.ListAgents()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if agents == nil {
		agents = []intel.Agent{}
	}
	writeJSON(w, http.StatusOK, agents)
}

// GET /api/admin/capabilities — the catalog of actions agents may recommend +
// the data sources they can read. Guides skill editing.
func (s *Server) adminCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"capabilities": intel.Registry,
		"data_scopes":  intel.DataScopes,
	})
}

// GET /api/admin/workspaces/{wsID}/agents — the EFFECTIVE roster for a specific
// business (global templates ⊕ its overrides). Admin per-business tuning.
func (s *Server) adminWorkspaceAgents(w http.ResponseWriter, r *http.Request) {
	if s.intel == nil {
		writeJSON(w, http.StatusOK, []intel.Agent{})
		return
	}
	wsID := chi.URLParam(r, "wsID")
	agents, err := s.intel.EffectiveAgents(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if agents == nil {
		agents = []intel.Agent{}
	}
	writeJSON(w, http.StatusOK, agents)
}

// PUT /api/admin/workspaces/{wsID}/agents/{slug} — set a business's override of an
// agent (skill/goal/enabled). null skill/enabled inherits the global default.
func (s *Server) adminSetWorkspaceAgent(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("intelligence requires the database backend"))
		return
	}
	wsID := chi.URLParam(r, "wsID")
	slug := chi.URLParam(r, "slug")
	var body struct {
		SkillPrompt *string `json:"skill_prompt"`
		Enabled     *bool   `json:"enabled"`
		Goal        string  `json:"goal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if err := st.UpsertAgentOverride(wsID, intel.Override{
		AgentSlug: slug, SkillPrompt: body.SkillPrompt, Enabled: body.Enabled, Goal: body.Goal,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// PUT /api/admin/workspaces/{wsID}/goals — set a business's overall growth goal.
func (s *Server) adminSetWorkspaceGoals(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("intelligence requires the database backend"))
		return
	}
	wsID := chi.URLParam(r, "wsID")
	var body struct {
		Goals string `json:"goals"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if err := st.SetWorkspaceGoals(wsID, body.Goals); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// PUT /api/admin/agents/{slug} — edit a global agent template (default skill, tier…).
func (s *Server) adminUpdateAgent(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("intelligence requires the database backend"))
		return
	}
	var a intel.Agent
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	a.Slug = chi.URLParam(r, "slug")
	if a.ModelTier != "smart" {
		a.ModelTier = "fast"
	}
	if err := st.UpdateAgent(a); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
