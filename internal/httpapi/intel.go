package httpapi

import (
	"encoding/json"
	"errors"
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
	SaveRecommendationDraft(wsID, id, message string) error
	WorkspaceMeta(wsID string) (string, string)
	// CountOptedInAmong counts how many of phones are opted-in marketing contacts —
	// the send-eligible slice of a resolved audience, surfaced on the draft response
	// (read-only; the send path re-derives the same count via TagAudienceContacts).
	CountOptedInAmong(wsID string, phones []string) (int, error)

	// Execution + outcome attribution (BRAIN_V2_PLAN §5.2/§5.3), used by intel_exec.go.
	GetRecommendationExecution(wsID, id string) (intel.RecExecution, error)
	// LinkRecommendationCampaign atomically links a draft campaign and returns the
	// EFFECTIVE campaign_id the rec points at (the concurrent winner's on a lost race).
	LinkRecommendationCampaign(wsID, id string, aud intel.RecAudience) (string, error)
	MarkRecommendationExecuted(wsID, id string) error
	TagAudienceContacts(wsID string, phones []string, tag string) (matched, optedIn int, err error)
	OutcomeProof(wsID string) (intel.Proof, error)
}

// attachProof adds the 7-day outcome proof strip to a brief for the API response
// (BRAIN_V2_PLAN §5.3). Best-effort — a proof error never fails the brief; a nil
// brief is a no-op. The S2 dashboard hides the strip when actions_7d == 0.
func attachProof(st intelStore, wsID string, brief *intel.Brief) {
	if brief == nil {
		return
	}
	if proof, err := st.OutcomeProof(wsID); err == nil {
		brief.Proof = &proof
	}
}

func (s *Server) intelStore() (intelStore, bool) {
	st, ok := s.store.(intelStore)
	return st, ok
}

// GET /api/brief — the Daily Business Brief. Returns the latest persisted brief;
// generates one when none exists OR when the latest is from a previous Asia/Kolkata
// calendar day (BRAIN_V2_PLAN §3.4 — owners never see yesterday's brief). Generation
// is singleflighted + throttled per workspace in the engine (shared with refresh).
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
	if brief == nil || s.intel.BriefStale(brief.GeneratedAt) {
		fresh, gerr := s.intel.GenerateBriefGuarded(r.Context(), wsID)
		switch {
		case gerr == nil:
			brief = fresh
		case errors.Is(gerr, intel.ErrThrottled):
			// Another tab generated moments ago — re-read so we serve ITS brief,
			// not the one from before it started.
			if b, lerr := st.LatestBrief(wsID); lerr == nil && b != nil {
				brief = b
			}
		case brief != nil:
			// Regen failed but we still have yesterday's brief: serve it rather than
			// blank the dashboard; the owner can retry via refresh.
			s.log.Warn("stale brief regeneration failed", "workspace", wsID, "error", gerr)
		default:
			writeErr(w, http.StatusInternalServerError, gerr)
			return
		}
	}
	attachProof(st, wsID, brief)
	writeJSON(w, http.StatusOK, brief)
}

// POST /api/brief/refresh — regenerate the brief now. Throttled per workspace
// (≥60s between generations, shared with the GET-stale path): a throttled call
// returns the latest persisted brief instead of burning tokens.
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
	brief, err := s.intel.GenerateBriefGuarded(r.Context(), wsID)
	if errors.Is(err, intel.ErrThrottled) {
		if st, ok := s.intelStore(); ok {
			if b, lerr := st.LatestBrief(wsID); lerr == nil && b != nil {
				attachProof(st, wsID, b)
				writeJSON(w, http.StatusOK, b)
				return
			}
		}
		writeErr(w, http.StatusTooManyRequests, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if st, ok := s.intelStore(); ok {
		attachProof(st, wsID, brief)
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
	// Throttled per workspace: a rapid re-draft reuses the last saved draft instead of
	// burning tokens on another fast-model call.
	msg, err := s.intel.DraftMessageGuarded(r.Context(), wsID, rec.CapabilityID, bizName, goal)
	if errors.Is(err, intel.ErrThrottled) {
		if ex, gerr := st.GetRecommendationExecution(wsID, id); gerr == nil && ex.DraftMessage != "" {
			msg = ex.DraftMessage
		} else {
			writeErr(w, http.StatusTooManyRequests, fmt.Errorf("please wait a moment before drafting again"))
			return
		}
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("could not draft a message: %w", err))
		return
	}
	_ = st.SaveRecommendationDraft(wsID, id, msg)

	// A ≤5-NAME sample (never a phone — §7.2) + the server-side phones for the opted-in count.
	sample := audienceNames(audience)
	phones := audiencePhones(audience)
	// opted_in_count: the send-eligible slice of the audience (same count the /send
	// campaign lane surfaces), so the frontend can show it before the owner sends.
	optedIn, _ := st.CountOptedInAmong(wsID, phones)
	writeJSON(w, http.StatusOK, map[string]any{
		"capability_id":   rec.CapabilityID,
		"message":         msg,
		"audience_count":  len(audience),
		"opted_in_count":  optedIn,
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
