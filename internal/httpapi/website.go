package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scrape"
	"github.com/memaddev/wabot/internal/website"
)

// websiteGenRL bounds generation PER WORKSPACE (authed, but one generation is a
// bot-gen-sized LLM call, so we still rate-limit to keep cost bounded).
var websiteGenRL = newRateLimiter(10, time.Minute)

const maxWebsiteDescription = 4000

// websiteRoutes are registered inside the authed, workspace-scoped group.
func (s *Server) websiteRoutes(r chi.Router) {
	r.Get("/website", s.getWebsite)
	r.Get("/website/templates", s.websiteTemplates)
	r.Post("/website/generate", s.generateWebsite)
	r.Put("/website", s.saveWebsite)
	r.Post("/website/publish", s.publishWebsite)
	r.Post("/website/unpublish", s.unpublishWebsite)
	r.Delete("/website", s.deleteWebsite)
}

// websiteStore returns the website.Store if the backend supports it (Postgres).
func (s *Server) websiteStore() (website.Store, bool) {
	ws, ok := s.store.(website.Store)
	return ws, ok
}

// websiteTemplates returns the static template + theme metadata (no LLM, no auth
// secrets) so the wizard can render the gallery + swatches.
func (s *Server) websiteTemplates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"templates": website.Templates,
		"themes":    website.ThemePresets,
	})
}

// getWebsite returns the workspace's current site (or {exists:false}).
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
	site, err := ws.GetByWorkspace(wsID)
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
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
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
	writeJSON(w, http.StatusOK, cfg)
}

type saveWebsiteReq struct {
	Template string         `json:"template"`
	Config   website.Config `json:"config"`
}

// saveWebsite persists the (edited) config — a pure 0-token write.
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
	var body saveWebsiteReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Template != "" {
		body.Config.Template = body.Template
	}
	// Validate against the catalogue so a saved site never references a deleted
	// product or an unknown section/template.
	validIDs := s.workspaceProductIDSet(wsID)
	if err := body.Config.Validate(website.TemplateExists, validIDs); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	site, err := ws.SaveSite(wsID, body.Config.Template, body.Config)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, site)
}

type publishWebsiteReq struct {
	Slug string `json:"slug"`
}

// publishWebsite ensures a valid, unique slug then marks the site live.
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
	// Go-live gate (PRODUCTS_PLAN): publishing requires the Website product.
	if !s.requireEntitlement(w, wsID, products.Website) {
		return
	}
	site, err := ws.GetByWorkspace(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !site.Exists {
		writeErr(w, http.StatusBadRequest, errors.New("build your site before publishing"))
		return
	}

	var body publishWebsiteReq
	_ = json.NewDecoder(r.Body).Decode(&body)

	// Determine the slug: an explicit choice, the existing slug, or one derived
	// from the business name.
	slug := strings.ToLower(strings.TrimSpace(body.Slug))
	if slug == "" {
		slug = site.Slug
	}
	if slug == "" {
		slug = website.Slugify(site.Config.Business.Name)
	}
	if !website.ValidSlug(slug) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid address: use 3-40 letters, numbers, or hyphens"))
		return
	}
	// Only check uniqueness when the slug is changing/new.
	if slug != site.Slug {
		taken, terr := ws.SlugTaken(slug, wsID)
		if terr != nil {
			writeErr(w, http.StatusInternalServerError, terr)
			return
		}
		if taken {
			writeErr(w, http.StatusConflict, errors.New("that address is taken, try another"))
			return
		}
	}
	if err := ws.Publish(wsID, slug); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updated, _ := ws.GetByWorkspace(wsID)
	writeJSON(w, http.StatusOK, updated)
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

	// Resolve referenced product ids → full product cards (exact prices/images
	// from the shared catalogue; the LLM never touched these).
	products := s.publishedProducts(site)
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
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, map[string]any{
		"slug":         site.Slug,
		"template":     site.Template,
		"config":       site.Config.PublicView(), // strips private coupon codes
		"products":     products,
		"ratings":      ratings,
		"categories":   categories,
		"testimonials": testimonials,
	})
}

var publicSiteRL = newRateLimiter(120, time.Minute)

// publishedProducts loads the workspace catalogue for a published site and
// returns only the products its sections reference (deduped, order preserved).
func (s *Server) publishedProducts(site website.Site) []bot.Product {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		return []bot.Product{}
	}
	all, err := ps.ListProductsByWorkspace(site.WorkspaceID)
	if err != nil {
		return []bot.Product{}
	}
	byID := make(map[int64]bot.Product, len(all))
	for _, p := range all {
		byID[p.ID] = p
	}
	seen := map[int64]bool{}
	out := []bot.Product{}
	for _, sec := range site.Config.Sections {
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
