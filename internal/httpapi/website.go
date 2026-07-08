package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/activation"
	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/reputation"
	"github.com/memaddev/wabot/internal/scrape"
	"github.com/memaddev/wabot/internal/website"
)

// websiteGenRL bounds generation PER WORKSPACE (authed, but one generation is a
// bot-gen-sized LLM call, so we still rate-limit to keep cost bounded).
var websiteGenRL = newRateLimiter(10, time.Minute)

// websiteWriteRL bounds the workspace-scoped website WRITE routes (save/autosave/
// publish/restore). Autosave is frequent, so it is far looser than websiteGenRL —
// but it caps runaway write amplification (each draft write = a capped-size row
// write + a version insert + a prune). 120/min ≈ 2 writes/sec/workspace.
var websiteWriteRL = newRateLimiter(120, time.Minute)

// websiteAssistRL bounds the AI chat-to-edit assistant (S8) PER WORKSPACE. Each call is a
// bot-gen-sized LLM call, so it is capped tight (10/min/workspace) to bound cost/abuse.
var websiteAssistRL = newRateLimiter(10, time.Minute)

// websiteCSSRL bounds the S10 custom-CSS preview/lint endpoint PER WORKSPACE. The editor calls
// it debounced on keystrokes, so it is looser than the LLM routes but still capped (30/min/ws).
var websiteCSSRL = newRateLimiter(30, time.Minute)

const (
	maxWebsiteDescription = 4000
	// maxDraftBodyBytes caps save/autosave request bodies so an oversized body
	// can't exhaust memory BEFORE the 256KB config cap runs in Validate. Comfortably
	// above 256KB for JSON overhead.
	maxDraftBodyBytes = 512 << 10 // 512 KiB
	// maxWebsiteReqBody caps the small website request bodies (generate/publish/
	// restore): generous for a description + URL, tiny for a slug / version id.
	maxWebsiteReqBody = 64 << 10 // 64 KiB
)

// websiteRoutes are registered inside the authed, workspace-scoped group.
func (s *Server) websiteRoutes(r chi.Router) {
	r.Get("/website", s.getWebsite)
	r.Get("/website/registry", s.getWebsiteRegistry)
	r.Get("/website/templates", s.websiteTemplates)
	r.Post("/website/generate", s.generateWebsite)
	r.Post("/website/assist", s.assistWebsite)   // AI chat-to-edit (S8): typed ops → Validate
	r.Post("/website/css/preview", s.previewCSS) // S10 custom-CSS sanitize preview (0 tokens)
	r.Put("/website", s.saveWebsite)             // writes DRAFT (v4 S2) — no longer straight to live
	r.Post("/website/autosave", s.autosaveWebsite)
	r.Post("/website/publish", s.publishWebsite) // atomic promote draft→live + snapshot
	r.Post("/website/unpublish", s.unpublishWebsite)
	r.Get("/website/versions", s.listWebsiteVersions)
	r.Post("/website/restore", s.restoreWebsiteVersion)
	r.Delete("/website", s.deleteWebsite)
}

// getWebsiteRegistry serves the section registry (single source of truth) so the
// editor can build settings panels + the add-section drawer. Pure, 0 tokens, no
// secrets; authed (inside the workspace-scoped group) but the payload is static.
func (s *Server) getWebsiteRegistry(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "private, max-age=300")
	writeJSON(w, http.StatusOK, website.Registry())
}

// websiteStore returns the website.Store if the backend supports it (Postgres).
func (s *Server) websiteStore() (website.Store, bool) {
	ws, ok := s.store.(website.Store)
	return ws, ok
}

// allowWebsiteWrite applies the per-workspace write limiter; on trip it writes 429
// and returns false (the caller returns).
func (s *Server) allowWebsiteWrite(w http.ResponseWriter, wsID string) bool {
	if !websiteWriteRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many changes, please slow down"))
		return false
	}
	return true
}

// decodeWebsiteBody wraps r.Body in a MaxBytesReader — so an oversized body can't
// exhaust memory before validation runs — and decodes JSON into dst. On overflow
// it writes 413, on a malformed body 400, and returns ok=false (callers just
// return). Mirrors the repo-wide MaxBytesReader pattern.
func decodeWebsiteBody(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, errors.New("request body too large"))
		} else {
			writeErr(w, http.StatusBadRequest, err)
		}
		return false
	}
	return true
}

// websiteTemplates returns the static template + theme metadata (no LLM, no auth
// secrets) so the wizard can render the gallery + swatches.
func (s *Server) websiteTemplates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"templates": website.Templates,
		"themes":    website.ThemePresets,
	})
}

// getWebsite returns the workspace's EDITABLE site: the draft if one is open, else
// the published config, upgraded-on-read (or {exists:false}). This is the editor's
// read — the public storefront reads the live config via a separate path
// (publicSite → GetPublishedBySlug), so unpublished edits never leak.
func (s *Server) getWebsite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	site, err := ws.GetEditable(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, site)
}

type generateWebsiteReq struct {
	BusinessName string        `json:"business_name"`
	Template     string        `json:"template"`
	Theme        website.Theme `json:"theme"`
	Description  string        `json:"description"`
	URL          string        `json:"url"`
}

// generateWebsite runs the ONE content-only LLM call → a draft Config. It does
// NOT save (the wizard drops the draft into the editor; the user saves on edit).
func (s *Server) generateWebsite(w http.ResponseWriter, r *http.Request) {
	if s.provider == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("generation unavailable"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !websiteGenRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many generations, please wait a moment"))
		return
	}

	var body generateWebsiteReq
	if !decodeWebsiteBody(w, r, maxWebsiteReqBody, &body) {
		return
	}
	tmpl, ok := website.TemplateByID(body.Template)
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("unknown template"))
		return
	}
	if len(body.Description) > maxWebsiteDescription {
		body.Description = body.Description[:maxWebsiteDescription]
	}

	// Use the owner's real catalogue if they have one; otherwise seed theme-matched
	// sample products (web images) so the generated site never looks empty (A5). We
	// only seed when the catalogue is TRULY empty (all products, not just active) so
	// we never delete the owner's inactive items.
	refs := s.workspaceProductRefs(wsID)
	if len(refs) == 0 {
		if ps, ok := s.store.(bot.ProductStore); ok {
			if all, err := ps.ListProductsByWorkspace(wsID); err == nil && len(all) == 0 {
				samples := bot.SampleProductsFor(tmpl.BusinessType)
				if len(samples) > 0 {
					if err := ps.ReplaceProductsInWorkspace(wsID, samples); err == nil {
						refs = s.workspaceProductRefs(wsID) // reload — samples now have ids
						s.log.Info("seeded sample products", "workspace", wsID, "type", tmpl.BusinessType, "count", len(samples))
					} else {
						s.log.Warn("seed sample products failed", "workspace", wsID, "error", err)
					}
				}
			}
		}
	}

	in := website.GenerateInput{
		BusinessName: strings.TrimSpace(body.BusinessName),
		Template:     body.Template,
		Theme:        body.Theme,
		Description:  body.Description,
		Products:     refs,
	}

	// Optional: read an existing site (reuses internal/scrape — no new code).
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if u := strings.TrimSpace(body.URL); u != "" {
		if site, err := scrape.Site(ctx, u); err == nil {
			in.Scraped = site
		} else {
			s.log.Warn("website generate: scrape failed", "url", u, "error", err)
		}
	}

	cfg, tokens, err := website.Generate(ctx, s.provider, in)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.log.Info("website generated", "workspace", wsID, "template", body.Template, "tokens", tokens,
		"sections", len(cfg.Sections))
	// Activation funnel (S7): a draft was generated (the AI path). Fires for both
	// import-first and scratch — the wizard runs this before dropping into the editor.
	s.activation.Emit(wsID, activation.DraftGenerated)
	writeJSON(w, http.StatusOK, cfg)
}

// assistWebsiteReq is the AI chat-to-edit request (S8). The CURRENT draft config travels in
// the body (state lives in the config, not a chat log); scope is an optional focus hint;
// prev_question carries a prior clarify so a follow-up answer has context.
type assistWebsiteReq struct {
	Instruction  string               `json:"instruction"`
	Scope        *website.AssistScope `json:"scope"`
	Template     string               `json:"template"`
	Config       website.Config       `json:"config"`
	PrevQuestion string               `json:"prev_question"`
}

// assistEnvelope flattens the discriminated AssistResult and adds the tokens used.
type assistEnvelope struct {
	website.AssistResult
	Tokens int `json:"tokens"`
}

// assistWebsite runs ONE AI chat-to-edit turn: the model emits typed ops, the server applies
// them and runs the same Validate a human edit runs, and returns a 4-status result (applied /
// clarify / suggest / refused). It does NOT save or publish — the frontend feeds an applied
// config into its undo stack and persists via the existing draft/autosave path.
func (s *Server) assistWebsite(w http.ResponseWriter, r *http.Request) {
	if s.provider == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("assistant unavailable"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !websiteAssistRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please wait a moment"))
		return
	}
	var body assistWebsiteReq
	if !decodeWebsiteBody(w, r, maxDraftBodyBytes, &body) {
		return
	}
	if body.Template != "" {
		body.Config.Template = body.Template
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res, tokens, err := website.Assist(ctx, s.provider, website.AssistInput{
		Instruction:  body.Instruction,
		Scope:        body.Scope,
		Current:      body.Config,
		Products:     s.workspaceProductRefs(wsID), // for set_products context + the catalogue cage
		PrevQuestion: body.PrevQuestion,
	})
	if err != nil {
		writeErr(w, assistErrStatus(err), err)
		return
	}
	s.log.Info("website assist", "workspace", wsID, "status", res.Status, "tokens", tokens)
	writeJSON(w, http.StatusOK, assistEnvelope{AssistResult: res, Tokens: tokens})
}

// assistErrStatus maps an assist error to HTTP status: a caller/input error is 400; anything
// else (a provider/LLM failure) is a 502. An unusable model output is NOT an error here — it
// comes back as a StatusRefused result (HTTP 200), so the UI always gets a clean status.
func assistErrStatus(err error) int {
	if errors.Is(err, website.ErrAssistInput) {
		return http.StatusBadRequest
	}
	return http.StatusBadGateway
}

type cssPreviewReq struct {
	CSS string `json:"css"`
}

// cssPreviewResp mirrors the SanitizeCSS contract for the editor's live preview + "we adjusted N
// things" honesty card. bytes is the SUBMITTED size (for the N/50KB counter); limit is the cap;
// error is set ONLY on a hard reject (over the size/rule/nesting caps).
type cssPreviewResp struct {
	Sanitized string            `json:"sanitized"`
	Notes     []website.CSSNote `json:"notes"`
	Bytes     int               `json:"bytes"`
	Limit     int               `json:"limit"`
	Error     string            `json:"error,omitempty"`
}

// previewCSS sanitizes merchant custom CSS with the EXACT SAME server sanitizer that runs inside
// Config.Validate on save/publish — never a client mirror — so the editor's preview always equals
// what publishes. 0 tokens (deterministic Go), no LLM. A per-rule drop returns 200 with the
// scoped output + notes; a hard reject (over the 50KB/rule/nesting caps) returns 200 with the
// friendly error + limit so the UI can show "over the 50 KB limit" inline (not a failed request).
func (s *Server) previewCSS(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !websiteCSSRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests, please slow down"))
		return
	}
	var body cssPreviewReq
	if !decodeWebsiteBody(w, r, maxWebsiteReqBody, &body) {
		return
	}
	sanitized, notes, err := website.SanitizeCSS(body.CSS)
	if notes == nil {
		notes = []website.CSSNote{}
	}
	resp := cssPreviewResp{Sanitized: sanitized, Notes: notes, Bytes: len(body.CSS), Limit: website.CustomCSSByteLimit()}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// emitDraftOrEdit records the activation milestone for a draft write: the FIRST
// draft-creating write is draft_generated (the scratch path; an AI generate fires
// it directly), any subsequent write is first_edit. "A draft already existed" is
// the process-local Has(draft_generated) signal — best-effort by design (it
// self-heals one save after a restart), so no extra DB read on the hot autosave path.
func (s *Server) emitDraftOrEdit(wsID string) {
	if s.activation.Has(wsID, activation.DraftGenerated) {
		s.activation.Emit(wsID, activation.FirstEdit)
	} else {
		s.activation.Emit(wsID, activation.DraftGenerated)
	}
}

type saveWebsiteReq struct {
	Template string         `json:"template"`
	Config   website.Config `json:"config"`
}

// decodeValidDraft decodes + validates a save/autosave body into a renderable
// config. It writes an error response and returns ok=false on failure. Validation
// filters product ids against the CURRENT catalogue and enforces the size cap, so
// a draft can never carry a deleted product or an unknown section/template.
func (s *Server) decodeValidDraft(w http.ResponseWriter, r *http.Request, wsID string) (website.Config, bool) {
	var body saveWebsiteReq
	if !decodeWebsiteBody(w, r, maxDraftBodyBytes, &body) {
		return website.Config{}, false
	}
	if body.Template != "" {
		body.Config.Template = body.Template
	}
	validIDs := s.workspaceProductIDSet(wsID)
	if err := body.Config.Validate(website.TemplateExists, validIDs); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return website.Config{}, false
	}
	return body.Config, true
}

// saveWebsite persists the (edited) config into the DRAFT — a pure 0-token write.
// CRITICAL behaviour change (v4 S2): this NO LONGER writes the live config the
// storefront renders; the owner promotes a draft to live via POST /website/publish.
func (s *Server) saveWebsite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !s.allowWebsiteWrite(w, wsID) {
		return
	}
	cfg, ok := s.decodeValidDraft(w, r, wsID)
	if !ok {
		return
	}
	site, err := ws.SaveDraft(wsID, cfg.Template, cfg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.emitDraftOrEdit(wsID)
	writeJSON(w, http.StatusOK, site)
}

// autosaveWebsite writes the draft AND appends a kind='autosave' snapshot (pruned
// to the retention window), so periodic autosaves feed the version history without
// unbounded growth. Same 0-token draft write as saveWebsite, plus the snapshot.
func (s *Server) autosaveWebsite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !s.allowWebsiteWrite(w, wsID) {
		return
	}
	cfg, ok := s.decodeValidDraft(w, r, wsID)
	if !ok {
		return
	}
	site, err := ws.AppendAutosave(wsID, cfg.Template, cfg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.emitDraftOrEdit(wsID)
	writeJSON(w, http.StatusOK, site)
}

type publishWebsiteReq struct {
	Slug string `json:"slug"`
}

// websiteErrStatus maps the website package's orchestration errors to HTTP status.
// Sentinels get specific codes; an ErrInvalidConfig (wrapped Validate failure) is
// a 400; anything else is a store/internal error (500).
func websiteErrStatus(err error) int {
	switch {
	case errors.Is(err, website.ErrNoSite), errors.Is(err, website.ErrBadSlug),
		errors.Is(err, website.ErrInvalidConfig):
		return http.StatusBadRequest
	case errors.Is(err, website.ErrSlugTaken):
		return http.StatusConflict
	case errors.Is(err, website.ErrVersionNotFound):
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

// publishWebsite promotes the draft to live (atomic) behind the go-live gate. The
// orchestration (slug resolution, catalogue re-validation, atomic promote) lives
// in website.PublishSite; this handler only gates + maps errors.
func (s *Server) publishWebsite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !s.allowWebsiteWrite(w, wsID) {
		return
	}
	// Go-live gate (PRODUCTS_PLAN): publishing requires the Website product.
	if !s.requireEntitlement(w, wsID, products.Website) {
		return
	}
	// Body is optional ({slug?}); cap it for memory safety and tolerate absence.
	r.Body = http.MaxBytesReader(w, r.Body, maxWebsiteReqBody)
	var body publishWebsiteReq
	_ = json.NewDecoder(r.Body).Decode(&body)

	updated, err := website.PublishSite(ws, wsID, body.Slug, s.workspaceProductIDSet(wsID))
	if err != nil {
		writeErr(w, websiteErrStatus(err), err)
		return
	}
	// Activation funnel (S7): the storefront is live — a celebrated milestone.
	s.activation.Emit(wsID, activation.Published)
	writeJSON(w, http.StatusOK, updated)
}

// listWebsiteVersions returns the version history (newest first, metadata only).
func (s *Server) listWebsiteVersions(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	versions, err := ws.ListVersions(wsID, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if versions == nil {
		versions = []website.Version{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

type restoreWebsiteReq struct {
	VersionID string `json:"version_id"`
}

// restoreWebsiteVersion restores a snapshot into the DRAFT (never live). The
// workspace-scoped read + draft write live in website.RestoreVersion.
func (s *Server) restoreWebsiteVersion(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !s.allowWebsiteWrite(w, wsID) {
		return
	}
	var body restoreWebsiteReq
	if !decodeWebsiteBody(w, r, maxWebsiteReqBody, &body) {
		return
	}
	if strings.TrimSpace(body.VersionID) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("version_id is required"))
		return
	}
	es, err := website.RestoreVersion(ws, wsID, body.VersionID)
	if err != nil {
		writeErr(w, websiteErrStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, es)
}

// deleteWebsite removes the workspace's website entirely so the owner can start
// over with a different template.
func (s *Server) deleteWebsite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if err := ws.DeleteSite(wsID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unpublishWebsite takes the site offline (config kept).
func (s *Server) unpublishWebsite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("website requires postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if err := ws.Unpublish(wsID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- public storefront ---

// publicSite serves a published site's config for the SSR renderer. Read-only,
// rate-limited, no LLM (0 tokens, no prompt-injection surface from visitors).
func (s *Server) publicSite(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !website.ValidSlug(slug) {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	if !publicSiteRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}

	// Load the workspace catalogue ONCE, then derive: the product cards the sections
	// reference (Home + every S9 page + the product-template appends) — each carrying
	// its derived /product/<handle> handle — and every ACTIVE product's handle (for
	// product-page links + the sitemap). One read feeds both.
	catalogue := s.workspaceCatalogue(site.WorkspaceID)
	products := withHandles(referencedProducts(site.Config, catalogue))
	productHandles := activeHandles(catalogue)
	// Per-product rating aggregates (avg + count) so cards can show stars without
	// a round-trip per product. Best-effort — never blocks the page.
	var ratings map[int64]bot.ProductRating
	if rs, ok := s.reviewStore(); ok {
		ratings, _ = rs.RatingsByWorkspace(site.WorkspaceID)
	}
	// Ordered category names so the storefront groups/filters in the owner's order.
	var categories []string
	if cs, ok := s.categoryStore(); ok {
		if cats, err := cs.ListCategories(site.WorkspaceID); err == nil {
			for _, c := range cats {
				categories = append(categories, c.Name)
			}
		}
	}
	// Reviews pillar (opt-in): approved high-star Google-review texts shown as
	// storefront testimonials when the owner enabled "show on website".
	testimonials := s.publishedTestimonials(site.WorkspaceID)
	// S4 renderer flags (additive; existing storefront ignores unknown fields):
	//   reviewsSummary — the honest avg★ + count for the google-reviews section,
	//     computed from the approved reviews actually shown (never a Google total the
	//     visitor can't see).
	//   razorpaySecure — whether the store is Razorpay-connected, so the trust-strip
	//     "razorpay_secure" badge renders only when the claim is true.
	reviewsSummary := reviewsSummaryOf(testimonials)
	razorpaySecure := s.razorpayConnected(site.WorkspaceID)
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{
		"slug":     site.Slug,
		"template": site.Template,
		"config":   site.Config.PublicView(), // strips private coupon codes; carries S9 pages
		"products": products,
		// productHandles: every ACTIVE product's /product/<handle> handle, so the SSR
		// sitemap can enumerate product pages (config.pages carries the page handles).
		"productHandles": productHandles,
		// productTemplate: the RESOLVED product-page template (defaults applied when the
		// owner set none) — the frontend renders /product/<handle> from this, not the raw
		// config.product_template (which may be null).
		"productTemplate": site.Config.ResolvedProductTemplate(),
		"ratings":         ratings,
		"categories":      categories,
		"testimonials":    testimonials,
		"reviewsSummary":  reviewsSummary,
		"razorpaySecure":  razorpaySecure,
	})
}

// reviewsSummaryOf returns the honest {avg, count} over the approved reviews actually
// shown (S4 google-reviews §2), or nil when there are none — so the summary can never
// claim more than the visitor can see.
func reviewsSummaryOf(reviews []reputation.Response) map[string]any {
	if len(reviews) == 0 {
		return nil
	}
	sum := 0
	for _, r := range reviews {
		sum += r.Rating
	}
	return map[string]any{"avg": float64(sum) / float64(len(reviews)), "count": len(reviews)}
}

// razorpayConnected reports whether a workspace has its own Razorpay account connected
// + enabled (the truth behind the trust-strip "razorpay_secure" badge). Best-effort:
// any store gap → false (never claim a security we can't prove).
func (s *Server) razorpayConnected(wsID string) bool {
	ps, ok := s.paymentAccountStore()
	if !ok || wsID == "" {
		return false
	}
	c, ok := ps.GetPaymentCredentials(wsID)
	return ok && c.Enabled && c.Provider == "razorpay"
}

var publicSiteRL = newRateLimiter(120, time.Minute)

// storefrontProduct is a catalogue product plus its derived product-page handle
// (Slugify(name)+"-"+id). Embedding bot.Product means the JSON is a strict SUPERSET of
// the product shape (all fields promoted) + "handle", so the existing storefront reads
// it unchanged and gains a link target for /product/<handle>.
type storefrontProduct struct {
	bot.Product
	Handle string `json:"handle"`
}

// workspaceCatalogue loads a workspace's FULL product catalogue (all products), or nil
// when the store can't serve products / on error. One read; callers derive what they need.
func (s *Server) workspaceCatalogue(wsID string) []bot.Product {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		return nil
	}
	all, err := ps.ListProductsByWorkspace(wsID)
	if err != nil {
		return nil
	}
	return all
}

// referencedProducts returns the ACTIVE products a config's sections reference — across
// Home AND every S9 page AND the product-template appends — deduped, order preserved
// (Home first). This is what the storefront renders inline; a product not referenced by
// any section is still reachable at its own /product/<handle>. For a legacy single-page
// config this is byte-identical to the old Home-only resolution.
func referencedProducts(cfg website.Config, all []bot.Product) []bot.Product {
	byID := make(map[int64]bot.Product, len(all))
	for _, p := range all {
		byID[p.ID] = p
	}
	seen := map[int64]bool{}
	out := []bot.Product{}
	collect := func(sections []website.Section) {
		for _, sec := range sections {
			for _, id := range sec.ProductIDs {
				if seen[id] {
					continue
				}
				if p, ok := byID[id]; ok && p.Active {
					out = append(out, p)
					seen[id] = true
				}
			}
		}
	}
	collect(cfg.Sections)
	for _, pg := range cfg.Pages {
		collect(pg.Sections)
	}
	if cfg.ProductTemplate != nil {
		collect(cfg.ProductTemplate.Sections)
	}
	return out
}

// withHandles wraps products with their derived product-page handle.
func withHandles(ps []bot.Product) []storefrontProduct {
	out := make([]storefrontProduct, 0, len(ps))
	for _, p := range ps {
		out = append(out, storefrontProduct{Product: p, Handle: website.ProductHandle(p.Name, p.ID)})
	}
	return out
}

// activeHandles returns every ACTIVE product's /product/<handle> handle (for the SSR
// sitemap + product links). Always non-nil so the JSON is [] not null.
func activeHandles(all []bot.Product) []string {
	out := []string{}
	for _, p := range all {
		if p.Active {
			out = append(out, website.ProductHandle(p.Name, p.ID))
		}
	}
	return out
}

// publicProductPage serves ONE product's detail for the SSR product page
// (GET /public/site/{slug}/product/{handle}). Read-only, rate-limited, 0 LLM. The
// handle's TRAILING id resolves the product (rename-safe — the slug prefix is ignored);
// an inactive/missing product is 404 (the SSR renders noindex). The response carries the
// canonical handle so the SSR can 301 to /product/<canonicalHandle> when the slug prefix
// drifted after a rename. Price/availability come from the LIVE catalogue at request time
// (never the config), so a product page is never stale.
func (s *Server) publicProductPage(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	if !website.ValidSlug(slug) {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	if !publicSiteRL.allow(slug) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many requests"))
		return
	}
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	id, ok := website.ParseProductHandle(chi.URLParam(r, "handle"))
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	catalogue := s.workspaceCatalogue(site.WorkspaceID)
	var product bot.Product
	found := false
	for _, p := range catalogue {
		if p.ID == id {
			product, found = p, true
			break
		}
	}
	if !found || !product.Active {
		writeErr(w, http.StatusNotFound, errors.New("not found")) // inactive/missing → 404 (noindex)
		return
	}
	// Reviews + aggregate rating (best-effort — never blocks the page). The aggregate is
	// computed from the FULL set (accurate count/avg), then the returned list is capped so a
	// product with thousands of reviews can't bloat the public payload.
	var reviews []bot.Review
	if rs, ok := s.reviewStore(); ok {
		reviews, _ = rs.ListReviews(site.WorkspaceID, id)
	}
	if reviews == nil {
		reviews = []bot.Review{}
	}
	rating := aggregateRating(reviews)
	if len(reviews) > maxProductReviews {
		reviews = reviews[:maxProductReviews]
	}
	canonical := website.ProductHandle(product.Name, product.ID)
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{
		"slug":    site.Slug,
		"product": storefrontProduct{Product: product, Handle: canonical},
		// canonicalHandle lets the SSR 301 to /product/<canonicalHandle> when the request
		// handle's slug prefix no longer matches the product's current name.
		"canonicalHandle": canonical,
		"related":         withHandles(relatedProducts(catalogue, product, maxRelatedProducts)),
		"rating":          rating,
		"reviews":         reviews,
	})
}

// maxRelatedProducts caps the "you may also like" row on a product page (S9 §1).
const maxRelatedProducts = 8

// maxProductReviews caps how many individual reviews the public product endpoint returns
// (the aggregate rating is still computed from the full set) — bounds the payload size.
const maxProductReviews = 100

// relatedProducts picks up to max products for p: same-category first, then any others to
// fill; active only, never p itself. Deterministic (catalogue order within each group).
func relatedProducts(all []bot.Product, p bot.Product, max int) []bot.Product {
	cat := strings.TrimSpace(p.Category)
	var same, rest []bot.Product
	for _, x := range all {
		if x.ID == p.ID || !x.Active {
			continue
		}
		if cat != "" && strings.EqualFold(strings.TrimSpace(x.Category), cat) {
			same = append(same, x)
		} else {
			rest = append(rest, x)
		}
	}
	out := append(same, rest...)
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// workspaceProductRefs maps the workspace catalogue → website.ProductRef for
// generation (the LLM only sees id/name/category/price/description).
func (s *Server) workspaceProductRefs(wsID string) []website.ProductRef {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		return nil
	}
	all, err := ps.ListProductsByWorkspace(wsID)
	if err != nil {
		return nil
	}
	refs := make([]website.ProductRef, 0, len(all))
	for _, p := range all {
		if !p.Active {
			continue
		}
		refs = append(refs, website.ProductRef{
			ID: p.ID, Name: p.Name, Category: p.Category, Price: p.Price, Description: p.Description, Kind: p.Kind,
		})
	}
	return refs
}

// workspaceProductIDSet is the set of active product ids, for validating saves.
func (s *Server) workspaceProductIDSet(wsID string) map[int64]bool {
	ids := map[int64]bool{}
	for _, p := range s.workspaceProductRefs(wsID) {
		ids[p.ID] = true
	}
	return ids
}
