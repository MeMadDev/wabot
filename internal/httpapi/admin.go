package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// adminRoutes mounts the management API. Routes are split into two groups:
//   - /admin/*  — platform admin panel (no workspace filter, admin-only)
//   - everything else — workspace-scoped user routes (requireWorkspace applied)
func (s *Server) adminRoutes(r chi.Router) {
	r.Use(s.cors)
	r.Use(s.requireAuth)
	// Log /api calls with the caller's identity (runs after requireAuth so
	// email/owner/workspace are on the context). Part B.
	r.Use(s.obsAPI)
	r.Use(answerPreflight)

	// Platform admin (me = any auth, rest = admin only; no workspace filter).
	r.Route("/admin", s.platformAdminRoutes)

	// User-facing routes — every request is filtered to the caller's workspace.
	r.Group(func(r chi.Router) {
		r.Use(s.requireWorkspace)

		r.Get("/workspace", s.getWorkspace)
		r.Put("/workspace", s.updateWorkspace)

		// Per-product packaging (PRODUCTS_PLAN.md): the price book + the caller's
		// per-product entitlement states. The price book lives at /plans; /products
		// is the distinct shared product CATALOGUE (see below). These are two
		// different resources that happen to both concern "products" — do NOT merge
		// them onto one path (a past regression registered both on /products and the
		// catalogue silently won, so prices read as 0; see TEST.md §0).
		r.Get("/plans", s.getProducts)
		r.Get("/workspace/products", s.getWorkspaceProducts)
		r.Post("/workspace/products", s.addWorkspaceProducts)
		// Subscription go-live billing (platform Razorpay) — PRODUCTS_PLAN S4.
		r.Post("/billing/checkout", s.billingCheckout)
		r.Post("/billing/verify", s.billingVerify)
		r.Post("/billing/cancel", s.billingCancel)
		// WhatsApp message allowance (Phase 1): usage + buy 1,000-message packs.
		r.Get("/usage/whatsapp", s.getWhatsAppUsage)
		r.Get("/billing/overview", s.getBillingOverview)
		// Meera inside the CRM — read-only helper (assistant.go).
		r.Post("/assistant/chat", s.assistantChat)
		r.Post("/billing/messages/checkout", s.messagePackCheckout)
		r.Post("/billing/messages/verify", s.messagePackVerify)

		r.Get("/stats", s.dashboardStats)
		r.Get("/bots", s.listBots)
		r.Post("/bots", s.saveBot)
		r.Post("/bots/generate", s.generateBot)
		r.Post("/bots/improve-prompt", s.improvePrompt)
		r.Get("/bots/{id}", s.getBot)
		r.Put("/bots/{id}", s.saveBot)
		r.Delete("/bots/{id}", s.deleteBot)
		r.Post("/bots/{id}/message", s.testMessage)
		// #7 draft/publish config: behaviour (system_prompt + templates) is drafted.
		// Autosave never touches the live bot; publish validates then promotes +
		// reloads the registry; discard clears the draft. Name/number/connection are
		// NOT drafted (they save directly via PUT /bots/{id}).
		r.Put("/bots/{id}/draft", s.saveBotDraft)
		r.Post("/bots/{id}/publish", s.publishBotDraft)
		r.Post("/bots/{id}/discard", s.discardBotDraft)
		r.Get("/bots/{id}/conversations", s.listConversations)
		r.Get("/bots/{id}/conversations/{waId}", s.conversationMessages)
		r.Post("/bots/{id}/conversations/{waId}/reply", s.replyConversation)
		// Approved templates for a chat past the 24-hour window (conversation_templates.go).
		r.Get("/bots/{id}/conversations/{waId}/templates", s.conversationTemplates)
		r.Post("/bots/{id}/conversations/{waId}/template", s.sendConversationTemplate)
		// Staff send an image (JPEG/PNG ≤5MB) or a PDF (≤16MB) from the panel. Multipart;
		// everything is re-validated server-side (the client's type/size hints are UX only).
		r.Post("/bots/{id}/conversations/{waId}/media", s.replyConversationMedia)
		// Per-conversation bot pause (staff take-over): pause/resume the AI on one
		// thread without disabling the whole bot.
		r.Put("/bots/{id}/conversations/{waId}/pause", s.pauseConversation)
		// Mark a chat as dealt with: its open needs-reply events become handled.
		// Sends nothing, leaves the AI as it is; any channel.
		r.Post("/bots/{id}/conversations/{waId}/handled", s.markConversationHandled)
		r.Get("/bots/{id}/stats", s.botStats)
		r.Get("/bots/{id}/events", s.listEvents)
		r.Post("/bots/{id}/events/{eventId}/handle", s.handleEvent)
		s.knowledgeRoutes(r) // Teach your bot: /bots/{id}/knowledge* (knowledge.go)
		// Shared catalogue (Phase F.5): products are workspace-owned and power
		// every channel. These top-level routes are the single write path; the old
		// bot-scoped /bots/{id}/products aliases were retired (products-singleton).
		r.Get("/products", s.listProducts)
		r.Post("/products", s.saveProduct)
		r.Post("/products/bulk", s.bulkSaveProducts) // scan-review commit (products_bulk.go)
		r.Put("/products/{pid}", s.saveProduct)
		r.Delete("/products/{pid}", s.deleteProduct)

		// Product import — "bring your store with you" (website-v4 S1):
		// paste a Shopify URL / upload an export CSV → preview → confirm →
		// idempotent catalogue upsert. Handlers in imports.go.
		r.Post("/import", s.createImport)
		r.Post("/import/scan", s.createImportScan) // photo/PDF price-list scan (wa-launch #4)
		r.Get("/import/{id}", s.getImport)
		r.Post("/import/{id}/confirm", s.confirmImport)

		// Onboarding activation funnel (website-v4 S7): the milestone checklist +
		// one-time celebration ack. Emit points are server-side in the auth /
		// website / orders handlers; these two are read/ack only. Handlers in
		// activation.go.
		r.Get("/activation", s.getActivation)
		r.Post("/activation/ack", s.ackActivation)

		// Reviews pillar — Google reputation collection via QR (workspace-scoped).
		// Path is /reputation (NOT /reviews) to disambiguate from storefront product
		// star-ratings (/public/site/{slug}/reviews). The CRM sidebar label stays
		// "Reviews"; the API resource is "reputation".
		r.Get("/reputation/config", s.getReputationConfig)
		r.Put("/reputation/config", s.putReputationConfig)
		r.Post("/reputation/fetch-place", s.fetchPlace)
		r.Get("/reputation", s.listReputation)
		r.Put("/reputation/{id}/approve", s.setReputationApproved)
		r.Put("/reputation/{id}/handled", s.setReputationHandled)

		// Platform connections — connect an external store (WooCommerce now) and
		// import its catalogue into the shared products catalogue (slice 1: no
		// webhooks / no order-stock sync). Workspace-scoped.
		r.Get("/connections", s.getConnections)
		r.Post("/connections/woocommerce/connect", s.connectWooCommerce)
		r.Post("/connections/woocommerce/import", s.importWooCommerce)
		r.Post("/connections/woocommerce/sync-orders", s.syncWooCommerceOrders)
		r.Delete("/connections/woocommerce", s.disconnectWooCommerce)

		// Delivery (Shiprocket logistics aggregator) — SELF-SERVE on the Connector
		// hub, workspace-scoped. Every handler derives its workspace from
		// requireWorkspace (never the request body) and reads orders via
		// GetOrderInWorkspace. shipOrder is per-workspace rate-limited (shipRL)
		// because it books a real, paid courier shipment.
		r.Get("/delivery", s.getDeliveryAccount)
		r.Put("/delivery", s.saveDeliveryAccount)
		r.Delete("/delivery", s.deleteDeliveryAccount)
		r.Post("/delivery/regenerate-webhook", s.regenerateDeliveryWebhook)
		// "Approve & ship" an order via the connected courier (B1).
		r.Post("/orders/{id}/ship", s.shipOrder)

		// Payments — partner integration, ADMIN-ONLY in the initial phase. Remove
		// s.adminGate to open to all sellers later (one toggle —
		// PAYMENTS_DELIVERY_PLAN §B4).
		r.Group(func(r chi.Router) {
			r.Use(s.adminGate)
			r.Get("/payments", s.getPaymentAccount)
			r.Put("/payments", s.savePaymentAccount)
			r.Post("/payments/test", s.testPaymentAccount)
			r.Delete("/payments", s.deletePaymentAccount)
		})

		// Categories — the optional, ordered top layer for products.
		r.Get("/categories", s.listCategories)
		r.Post("/categories", s.createCategory)
		r.Put("/categories/reorder", s.reorderCategories)
		r.Put("/categories/{id}", s.renameCategory)
		r.Delete("/categories/{id}", s.deleteCategory)

		// Owner image uploads (product photos, website section images) — Supabase Storage.
		r.Post("/uploads", s.uploadImage)

		// Website builder (Phase G1) — workspace-scoped.
		s.websiteRoutes(r)

		// Marketing pillar (M0: contacts + opt-in + CSV import) — workspace-scoped.
		s.marketingRoutes(r)

		// Orders inbox (Phase G1.5) — workspace-scoped.
		r.Get("/orders", s.listOrders)
		r.Post("/orders", s.createStaffOrder) // staff records a negotiated order (lead→order)
		r.Post("/orders/preview", s.createPreviewOrder)
		r.Post("/orders/preview/quote", s.previewQuote)
		r.Post("/orders/preview/{id}/confirm", s.confirmPreviewOrder)
		r.Get("/orders/{id}", s.getOrder)
		r.Put("/orders/{id}/status", s.updateOrderStatus)

		// The Brain (Growth Intelligence Engine): the Daily Brief + per-business
		// agent tuning + acting on recommendations.
		r.Get("/brief", s.getBrief)
		r.Post("/brief/refresh", s.refreshBrief)
		r.Get("/intel/agents", s.getIntelAgents)
		r.Put("/intel/agents/{slug}", s.updateIntelAgent)
		r.Put("/intel/goals", s.updateIntelGoals)
		r.Put("/recommendations/{id}", s.updateRecommendation)
		r.Post("/recommendations/{id}/draft-template", s.draftRecommendationTemplate) // T2b: draft/reuse a template + draft campaign (the campaign lane)
		r.Post("/recommendations/{id}/send", s.sendRecommendation)                    // execute the inbox / billing / informational lanes

		// Unified Customers ("Customer 360"), driven by the persisted spine.
		r.Get("/customers", s.listCustomers)
		r.Get("/customers/{phone}", s.getCustomer)
		r.Put("/customers/{phone}", s.updateCustomer)
		r.Post("/customers/{phone}/merge", s.mergeCustomer)
		r.Post("/customers/{phone}/resubscribe", s.resubscribeCustomer)

		// WhatsApp Embedded Signup (one-click connect) — gated on META_* config.
		r.Get("/whatsapp/embedded-signup/config", s.embeddedSignupConfig)
		r.Post("/whatsapp/embedded-signup", s.embeddedSignup)

		// Instagram pillar (DEV-002) — gated on INSTAGRAM_* config. Read-only
		// status + OAuth connect (returns the authorize URL) + disconnect. The
		// callback + webhook are unauthenticated and live at the top level.
		r.Get("/instagram/status", s.instagramStatus)
		r.Get("/instagram/connect", s.instagramConnect)
		r.Post("/instagram/disconnect", s.instagramDisconnect)
		// Comment-to-DM funnels (H-7) — workspace-scoped CRUD; the UI (H-4) builds
		// to this pinned contract.
		r.Get("/instagram/funnels", s.instagramFunnelsList)
		r.Post("/instagram/funnels", s.instagramFunnelsUpsert)
		r.Delete("/instagram/funnels/{id}", s.instagramFunnelsDelete)

		// Pet shop vertical (petshop.go) — 404 unless the workspace runs it.
		r.Route("/pet", s.petRoutes)

		// Owner push notifications: settings, devices, the bell list (notifications.go).
		r.Route("/notifications", s.notificationRoutes)
	})
}

// adminGate restricts a route group to admin users — used for the payments
// partner integration during its initial, admin-only rollout (delivery is now
// self-serve). Removing `.Use(s.adminGate)` opens the group to all sellers.
func (s *Server) adminGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAdminFromCtx(r.Context()) {
			writeErr(w, http.StatusForbidden, errors.New("available to admins only during the initial phase"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireBotInWorkspace verifies the bot named in the {id} path param belongs to
// the caller's workspace AND its active mode, and returns its config. On a
// cross-workspace, other-mode or unknown id it writes 404 and returns ok=false
// (the handler must then return), so no endpoint can read or mutate another
// workspace's bot by guessing its id, and a Products-mode bot (its chats, leads,
// knowledge) stays out of Pets and the reverse. In dev mode (no workspace
// resolved — file store) it does an unscoped existence check.
func (s *Server) requireBotInWorkspace(w http.ResponseWriter, r *http.Request) (bot.BotConfig, bool) {
	id := chi.URLParam(r, "id")
	var cfg bot.BotConfig
	var err error
	if wsID := workspaceFromCtx(r.Context()); wsID != "" {
		cfg, err = s.store.GetInWorkspace(id, wsID)
		if err == nil && cfg.Vertical != modeFromCtx(r.Context()) {
			writeBotInOtherMode(w)
			return bot.BotConfig{}, false
		}
	} else {
		cfg, err = s.store.Get(id)
	}
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("bot not found"))
		return bot.BotConfig{}, false
	}
	return cfg, true
}

// codeBotInOtherMode: the bot is the caller's but belongs to the workspace's
// other mode. Unknown and other-workspace ids get a plain 404 with no code, so
// nothing leaks across workspaces.
const codeBotInOtherMode = "bot_in_other_mode"

func writeBotInOtherMode(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "bot not found", "code": codeBotInOtherMode})
}

// storedBotToken returns this bot's decrypted per-bot WhatsApp token, "" when
// it has none, the store has no token support (file/dev mode), or it can't be
// read (logged): the caller then refuses the number change.
func (s *Server) storedBotToken(botID string) string {
	ts, ok := s.store.(interface {
		BotAccessToken(string) (string, error)
	})
	if !ok {
		return ""
	}
	tok, err := ts.BotAccessToken(botID)
	if err != nil {
		s.log.Error("load stored bot token failed", "bot", botID, "error", err)
		return ""
	}
	return tok
}

// Products are the shared, workspace-owned catalogue (Phase F.5). Handlers
// prefer the workspace-scoped store methods; they fall back to the legacy
// bot-scoped query only when no workspace is resolved (file/dev mode), using the
// bot id from the path.
func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		writeJSON(w, http.StatusOK, []bot.Product{})
		return
	}
	// The catalogue is workspace-owned. No workspace (dev / no-auth) → nothing to
	// list; there is no bot-scoped catalogue any more (products-singleton).
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeJSON(w, http.StatusOK, []bot.Product{})
		return
	}
	list, err := ps.ListProductsByWorkspace(wsID, modeFromCtx(r.Context()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]productJSON, len(list))
	for i, p := range list {
		out[i] = productJSON{Product: p}
		if paise, ok := bot.ParsePricePaise(p.Price); ok {
			out[i].PricePaise = &paise
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// productJSON is a catalogue product plus its price in paise as the server
// reads it (bot.ParsePricePaise — the parser counter bills price lines with), so
// a client estimate matches the bill. Null = no usable price; "Free" = 0.
type productJSON struct {
	bot.Product
	PricePaise *int64 `json:"price_paise"`
}

func (s *Server) saveProduct(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("products require postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace in context"))
		return
	}
	var p bot.Product
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if pid := chi.URLParam(r, "pid"); pid != "" {
		p.ID, _ = strconv.ParseInt(pid, 10, 64)
	}
	// The external identity is set only by the connector sync (connections.go);
	// a client value would turn this save into an upsert on another row.
	p.ExternalSource, p.ExternalID = "", ""
	if strings.TrimSpace(p.Name) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	// Cap the private ai_notes to the same shared limit the bulk path enforces
	// (and the editor's "/600" counter) so neither write path can drift.
	if utf8.RuneCountInString(p.AINotes) > maxAINotesRunes {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("AI notes are too long (max %d characters)", maxAINotesRunes))
		return
	}
	p.Unit = stripUnsafeField(p.Unit)
	if utf8.RuneCountInString(p.Unit) > maxUnitRunes {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unit is too long (max %d characters)", maxUnitRunes))
		return
	}
	mode := modeFromCtx(r.Context())
	stored := ""
	if p.ID != 0 {
		if list, err := ps.ListProductsByWorkspace(wsID, mode); err == nil {
			for _, x := range list {
				if x.ID == p.ID {
					stored = x.ImageURL
					break
				}
			}
		}
	}
	if err := normalizeProductImages(&p, stored); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "invalid_image_url"})
		return
	}
	saved, err := ps.SaveProductInWorkspace(wsID, mode, p)
	if errors.Is(err, bot.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("product not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("products require postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace in context"))
		return
	}
	pid, err := strconv.ParseInt(chi.URLParam(r, "pid"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad product id"))
		return
	}
	if err := ps.DeleteProductInWorkspace(wsID, modeFromCtx(r.Context()), pid); errors.Is(err, bot.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("product not found"))
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// dashboardStats returns totals + recent activity scoped to the caller's
// workspace and active mode (or platform-wide in dev mode / when no workspace is
// in context).
func (s *Server) dashboardStats(w http.ResponseWriter, r *http.Request) {
	workspaceID := workspaceFromCtx(r.Context())

	// Prefer workspace-scoped reader when a workspace is resolved.
	if workspaceID != "" {
		if wsReader, ok := s.store.(bot.WorkspaceDashboardReader); ok {
			st, err := wsReader.AggregateStatsByWorkspace(workspaceID, modeFromCtx(r.Context()))
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			if st.Recent == nil {
				st.Recent = []bot.RecentConversation{}
			}
			writeJSON(w, http.StatusOK, st)
			return
		}
	}

	// Fallback: platform-wide (dev mode / FileStore).
	reader, ok := s.store.(bot.DashboardReader)
	if !ok {
		writeJSON(w, http.StatusOK, bot.DashboardStats{})
		return
	}
	st, err := reader.AggregateStats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if st.Recent == nil {
		st.Recent = []bot.RecentConversation{}
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) botStats(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeJSON(w, http.StatusOK, bot.BotStats{})
		return
	}
	st, err := reader.Stats(cfg.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// Broadcasts are a workspace-scoped campaign concern, not a bot-scoped one, so
	// they come from the marketing store (Postgres only). Absent in file/dev mode or
	// on a query error → the field stays 0; never fail the stats call over it.
	if cs, ok := s.marketingCampaignStore(); ok && cfg.WorkspaceID != "" {
		if n, err := cs.CountBroadcastsSent(cfg.WorkspaceID, cfg.Vertical); err == nil {
			st.Broadcasts = n
		}
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeJSON(w, http.StatusOK, []bot.Event{})
		return
	}
	evs, err := reader.Events(cfg.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if evs == nil {
		evs = []bot.Event{}
	}
	writeJSON(w, http.StatusOK, evs)
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("events require postgres"))
		return
	}
	eid, err := strconv.ParseInt(chi.URLParam(r, "eventId"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad event id"))
		return
	}
	if err := reader.HandleEvent(cfg.ID, eid); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handledMarker is the store's "close this chat's open events" write.
type handledMarker interface {
	MarkConversationHandled(botID, waID string) error
}

// markConversationHandled clears a chat's open needs-reply events without
// sending anything or pausing the AI. Idempotent: nothing open is still 204.
func (s *Server) markConversationHandled(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	m, ok := s.store.(handledMarker)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("events require postgres"))
		return
	}
	if err := m.MarkConversationHandled(cfg.ID, chi.URLParam(r, "waId")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// generateBotRL bounds AI bot generation per workspace (cost + abuse backstop).
// A real setup needs one or two tries; 8/hour leaves room to iterate.
var generateBotRL = newRateLimiter(8, time.Hour)

// generateBot scrapes a business URL and returns a DRAFT bot config (not saved)
// for the user to review and edit before creating. Products the AI found are NOT
// returned on the config (the Products page is the only catalogue write path) —
// they are seeded into an import-preview job and offered via found_products.
func (s *Server) generateBot(w http.ResponseWriter, r *http.Request) {
	// Each call scrapes a site and runs a large LLM generation; signup is open, so
	// cap it per workspace (falling back to client IP when unscoped in dev).
	key := workspaceFromCtx(r.Context())
	if key == "" {
		key = "ip:" + clientIP(r)
	}
	if !generateBotRL.allow(key) {
		writeErr(w, http.StatusTooManyRequests, errors.New("you've generated several bots recently — please wait a few minutes and try again"))
		return
	}
	if !s.reserveAI(w, workspaceFromCtx(r.Context()), bot.AIGenerateBot) {
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.URL) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("url is required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	cfg, err := s.processor.GenerateConfig(ctx, body.URL, modeFromCtx(r.Context()))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, s.buildGenerateResp(workspaceFromCtx(r.Context()), body.URL, cfg))
}

// renderMsg is a render-friendly view of an outbound.Message for the in-app
// test chat (the frontend renders bubbles from these fields).
type renderMsg struct {
	Type    string   `json:"type"`
	Text    string   `json:"text,omitempty"`    // text body / caption / interactive prompt
	Image   string   `json:"image,omitempty"`   // image link
	Options []string `json:"options,omitempty"` // button / list row titles
	Note    string   `json:"note,omitempty"`    // notify: staff summary
	Kind    string   `json:"kind,omitempty"`    // notify: order | enquiry
	Intent  string   `json:"intent,omitempty"`  // notify: none | low | medium | high
}

func renderMessages(msgs []outbound.Message) []renderMsg {
	out := make([]renderMsg, 0, len(msgs))
	for _, m := range msgs {
		rm := renderMsg{Type: string(m.Type)}
		switch m.Type {
		case outbound.TypeText:
			rm.Text = m.Body
		case outbound.TypeImage:
			rm.Image = m.ImageLink
			rm.Text = m.ImageCaption
		case outbound.TypeButtons:
			rm.Text = m.BodyText
			for _, b := range m.Buttons {
				rm.Options = append(rm.Options, b.Title)
			}
		case outbound.TypeList:
			rm.Text = m.BodyText
			for _, sec := range m.Sections {
				for _, row := range sec.Rows {
					rm.Options = append(rm.Options, row.Title)
				}
			}
		case outbound.TypeNotify:
			rm.Note = m.Note
			rm.Kind = m.Kind
			rm.Intent = m.Intent
		}
		out = append(out, rm)
	}
	return out
}

// testMessage runs the bot's reply engine in-app: no WhatsApp send, nothing
// persisted to the inbox. Verifies the bot belongs to the caller's workspace
// before running the reply so the endpoint doesn't expose other users' bots.
func (s *Server) testMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text        string `json:"text"`
		Interactive bool   `json:"interactive"` // true when the user tapped a button/list option
		// UseDraft (#7) selects which behaviour the test chat exercises: omitted or
		// true → the draft when one exists (you test what you're editing), false →
		// the published/live behaviour. Pointer so "unset" differs from explicit false.
		UseDraft *bool `json:"use_draft"`
		History  []struct {
			Role string `json:"role"` // "user" | "assistant"
			Text string `json:"text"`
		} `json:"history"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTestChatBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("text is required"))
		return
	}
	if len([]rune(body.Text)) > maxTestChatText {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("keep test messages under %d characters", maxTestChatText))
		return
	}
	// Verify the bot belongs to the caller's workspace before dispatching.
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	// AI cost guards: per-minute (workspace + IP), then the daily budget.
	wsID := workspaceFromCtx(r.Context())
	if !testChatRL.allow(wsID) || !testChatIPRL.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, errors.New("you're sending test messages very fast — please wait a moment"))
		return
	}
	if !s.reserveAI(w, wsID, bot.AITestChat) {
		return
	}
	body.History = trimTestHistory(body.History, func(h *struct {
		Role string `json:"role"`
		Text string `json:"text"`
	}) *string {
		return &h.Text
	})
	// Overlay the draft onto the loaded config so the test chat runs the unpublished
	// behaviour by default; use_draft=false forces the live/published version. This
	// only mutates the in-memory cfg for this request — nothing is persisted and the
	// running bot is never touched.
	if body.UseDraft == nil || *body.UseDraft {
		if d, err := s.store.GetBotWithDraft(cfg.ID, workspaceFromCtx(r.Context())); err == nil && d.HasDraft {
			cfg.SystemPrompt = d.DraftSystemPrompt
			cfg.Templates = d.DraftTemplates
		}
	}
	botID := cfg.ID
	prior := make([]llm.Message, 0, len(body.History))
	for _, h := range body.History {
		role := llm.RoleUser
		if h.Role == "assistant" {
			role = llm.RoleAssistant
		}
		prior = append(prior, llm.Message{Role: role, Text: h.Text})
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	// Drive the reply from the already-loaded, already-authorized config — not a
	// registry lookup — so the test chat never errors "bot not found" on a freshly
	// created bot or during a deploy (registry staleness). cfg is from requireBotInWorkspace.
	_ = botID
	msgs, err := s.processor.TestReplyFor(ctx, cfg, prior, body.Text, body.Interactive)
	if aiUnavailable(err) {
		s.log.Warn("test chat: ai unavailable", "workspace", wsID, "bot", cfg.ID, "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "Our AI is temporarily unavailable — your customers are getting a holding message. We're on it.",
			"code":  codeAIUnavailable,
		})
		return
	}
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": renderMessages(msgs)})
}

// maxBotDraftBody caps the #7 autosave request body (system prompt + templates),
// matching the website config draft cap — comfortably above any real prompt set.
const maxBotDraftBody = 64 << 10

// saveBotDraft autosaves the working prompt+templates to the bot's DRAFT (#7). The
// live/running bot is untouched and the registry is deliberately NOT reloaded — a
// draft is invisible to the live webhook until Publish. Only SmartSeller-reserved
// button/row ids are refused here; the WhatsApp limits are Publish's gate
// (autosave stores work-in-progress).
func (s *Server) saveBotDraft(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	var body struct {
		SystemPrompt string         `json:"system_prompt"`
		Templates    []bot.Template `json:"templates"`
	}
	// Cap the autosave body (prompt + templates) like the other authed writers —
	// 64 KiB matches the website config draft, well above a real prompt+template set.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBotDraftBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := bot.CheckReservedIDs(body.Templates); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SaveBotDraft(cfg.ID, workspaceFromCtx(r.Context()), body.SystemPrompt, body.Templates); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"has_draft": true})
}

// publishBotDraft validates the draft's templates against the WhatsApp limits (the
// exact check Save/buildRegistry run — a malformed draft is rejected 400, the live
// bot untouched), promotes draft→live, then reloads the registry so the running
// webhook picks up the new behaviour. NOT entitlement-gated.
func (s *Server) publishBotDraft(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	wsID := workspaceFromCtx(r.Context())
	draft, err := s.store.GetBotWithDraft(cfg.ID, wsID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if !draft.HasDraft {
		writeErr(w, http.StatusBadRequest, errors.New("no draft to publish"))
		return
	}
	// Validate the draft's templates against the WhatsApp limits, then promote the
	// EXACT validated value — not the draft column as it stands at UPDATE time — so a
	// racing PUT /draft can't slip an unvalidated template into the live pair.
	if err := bot.ValidateTemplates(draft.DraftTemplates); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.PublishBotDraft(cfg.ID, wsID, draft.DraftSystemPrompt, draft.DraftTemplates); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.registry.Reload(); err != nil {
		s.log.Error("registry reload after publish failed", "error", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	live, err := s.store.GetBotWithDraft(cfg.ID, wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.log.Info("bot draft published", "id", cfg.ID)
	writeJSON(w, http.StatusOK, live)
}

// discardBotDraft clears the bot's draft (#7). Idempotent — no draft is a 204 no-op.
// The live pair is untouched, so no registry reload is needed.
func (s *Server) discardBotDraft(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	if err := s.store.DiscardBotDraft(cfg.ID, workspaceFromCtx(r.Context())); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// replyConversation sends a staff-written message to a customer from the panel.
func (s *Server) replyConversation(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	waID := chi.URLParam(r, "waId")
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("text is required"))
		return
	}
	if s.refuseManualSend(w, cfg, waID) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.processor.ManualReply(ctx, cfg.SendFrom(), waID, body.Text); err != nil {
		// A web-widget visitor or Instagram DM thread has no WhatsApp reply path yet:
		// answer 409 with an honest, channel-accurate message (stable `code` for the
		// UI to switch on) instead of a misleading 502 from a Meta call we never made.
		if errors.Is(err, bot.ErrChannelNotReplyable) {
			writeChannelNotReplyable(w, waID)
			return
		}
		if errors.Is(err, bot.ErrWhatsAppNotConnected) {
			writeWhatsAppNotConnected(w)
			return
		}
		if errors.Is(err, bot.ErrBotAdminPaused) {
			writeBotPaused(w)
			return
		}
		if errors.Is(err, bot.ErrNoWorkspace) || errors.Is(err, bot.ErrSendWorkspaceMismatch) {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if writeSendGateErr(w, err) {
			return
		}
		// Human-readable send errors (no raw Graph JSON) — 24h-window etc. (H1).
		status, msg := friendlySendError(err, "message")
		writeJSON(w, status, map[string]string{"message": msg})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// maxMediaUpload bounds a media reply request body — the larger per-kind cap (16MB
// PDF) plus multipart slack; the exact per-kind limit is enforced once the kind is known.
const maxMediaUpload = maxDocUpload

// mediaReplyRL throttles staff media sends per workspace — same order of magnitude as
// the other authed multipart-upload endpoints (importScanRL, bulkProductsRL).
var mediaReplyRL = newRateLimiter(20, time.Minute)

// replyConversationMedia sends a staff-uploaded image (JPEG/PNG ≤5MB) or PDF (≤16MB)
// to a customer from the panel. Multipart: file + kind (image|document) + optional
// caption (images only — no document caption in v1). The bytes are validated + stored
// server-side (magic-byte sniff, real size cap) so a client hint can never widen the
// gate; the stored copy is then sent by link and persisted with its media columns, and
// the thread is handled + paused exactly like a text reply.
func (s *Server) replyConversationMedia(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	if s.uploads == nil || !s.uploads.Enabled() {
		writeErr(w, http.StatusNotImplemented, errorString("media sending is not configured"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	waID := chi.URLParam(r, "waId")

	if s.refuseManualSend(w, cfg, waID) {
		return
	}
	if !mediaReplyRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many media sends — try again in a minute"))
		return
	}

	// Refuse a non-WhatsApp peer (web widget / Instagram DM) BEFORE uploading anything,
	// so a file that can never be sent doesn't leave an orphaned object in storage.
	if !isWhatsAppReplyable(waID) {
		writeChannelNotReplyable(w, waID)
		return
	}
	if !bot.HasWhatsAppNumber(cfg.PhoneNumberID) {
		writeWhatsAppNotConnected(w)
		return
	}
	// Plan + allowance gate BEFORE storing the file, so a refused send leaves nothing behind.
	if err := s.checkWhatsAppSend(wsID, 1); err != nil && writeSendGateErr(w, err) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxMediaUpload+(1<<16))
	if err := r.ParseMultipartForm(maxMediaUpload); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("file too large (images up to 5MB, PDFs up to 16MB)"))
		return
	}
	kind := strings.TrimSpace(r.FormValue("kind"))
	caption := strings.TrimSpace(r.FormValue("caption"))
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("please choose a file to send"))
		return
	}
	defer file.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	var res uploadResult
	switch kind {
	case bot.MediaKindImage:
		if utf8.RuneCountInString(caption) > outbound.MaxCaption {
			writeErr(w, http.StatusBadRequest, errors.New("caption is too long"))
			return
		}
		data, ok := readCapped(w, file, maxUpload, errImageTooBig)
		if !ok {
			return
		}
		res, err = s.storeImageBytes(ctx, wsID, data, hdr.Filename)
	case bot.MediaKindDocument:
		caption = "" // no document caption in v1
		data, ok := readCapped(w, file, maxDocUpload, errDocTooBig)
		if !ok {
			return
		}
		res, err = s.storeDocumentBytes(ctx, wsID, data, hdr.Filename)
	default:
		writeErr(w, http.StatusBadRequest, errors.New("unsupported media type — send an image or a PDF"))
		return
	}
	if err != nil {
		s.writeStoreErr(w, wsID, err)
		return
	}

	if err := s.processor.ManualReplyMedia(ctx, cfg.SendFrom(), waID, kind, res.URL, res.Name, res.Size, res.Mime, caption); err != nil {
		if errors.Is(err, bot.ErrChannelNotReplyable) {
			writeChannelNotReplyable(w, waID) // defensive: the pre-upload check already caught this
			return
		}
		if errors.Is(err, bot.ErrWhatsAppNotConnected) {
			writeWhatsAppNotConnected(w)
			return
		}
		if errors.Is(err, bot.ErrBotAdminPaused) {
			writeBotPaused(w)
			return
		}
		if errors.Is(err, bot.ErrNoWorkspace) || errors.Is(err, bot.ErrSendWorkspaceMismatch) {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if writeSendGateErr(w, err) {
			return
		}
		status, msg := friendlySendError(err, "file")
		writeJSON(w, status, map[string]string{"message": msg})
		return
	}

	// Echo the stored message so the panel renders the bubble optimistically without a
	// refetch. Body carries the real caption (images) or "" (documents) — matching what
	// ManualReplyMedia persisted; the panel derives the preview from media_type + media_name.
	writeJSON(w, http.StatusOK, bot.StoredMessage{
		Direction: "out",
		Body:      caption,
		Status:    "sent",
		CreatedAt: time.Now().Format(time.RFC3339),
		MediaType: kind,
		MediaURL:  res.URL,
		MediaName: res.Name,
		MediaSize: res.Size,
		MediaMime: res.Mime,
	})
}

// isWhatsAppReplyable reports whether a conversation peer can be replied to over
// WhatsApp. Web-widget ("web:") and Instagram DM ("ig:") peers cannot — mirroring the
// prefix guard in bot.ManualReply / ManualReplyMedia.
func isWhatsAppReplyable(waID string) bool {
	return !strings.HasPrefix(waID, "web:") && !strings.HasPrefix(waID, "ig:")
}

// writeChannelNotReplyable answers 409 with the stable code + a channel-accurate
// message for a peer with no WhatsApp reply path. Shared by the text + media replies.
func writeChannelNotReplyable(w http.ResponseWriter, waID string) {
	msg := "This visitor chatted on your website widget — you can't reply here yet."
	if strings.HasPrefix(waID, "ig:") {
		msg = "This is an Instagram DM — you can't reply from here yet."
	}
	writeJSON(w, http.StatusConflict, map[string]string{"code": "channel_not_replyable", "message": msg})
}

// writeWhatsAppNotConnected answers 409 whatsapp_not_connected for a bot with no
// WhatsApp number: there is nothing to send from yet. The UI switches on the code to
// show a "Connect WhatsApp" link to the bot's Configuration page.
func writeWhatsAppNotConnected(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, map[string]string{
		"code":    "whatsapp_not_connected",
		"message": "Connect a WhatsApp number to reply from here",
	})
}

// readCapped reads at most max bytes from an uploaded file; if the file exceeds max it
// writes tooBig (413) and returns ok=false. Keeps the per-kind size gate in one place.
func readCapped(w http.ResponseWriter, file io.Reader, max int, tooBig error) ([]byte, bool) {
	data, err := io.ReadAll(io.LimitReader(file, int64(max)+1))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errUploadRead)
		return nil, false
	}
	if len(data) > max {
		writeErr(w, http.StatusRequestEntityTooLarge, tooBig)
		return nil, false
	}
	return data, true
}

// friendlySendError turns a WhatsApp send failure into a human status + message,
// never leaking raw Graph API JSON (backlog H1). The 24-hour service window is the
// common case: Meta rejects a free-form send outside it, which we surface clearly.
// noun names what was being sent ("message" for text, "file" for media) so the copy
// matches what staff actually did.
func friendlySendError(err error, noun string) (int, string) {
	e := strings.ToLower(err.Error())
	if strings.Contains(e, "131047") || strings.Contains(e, "24 hours") ||
		strings.Contains(e, "re-engagement") || strings.Contains(e, "outside the allowed window") {
		return http.StatusConflict, "This chat is outside WhatsApp's 24-hour reply window, so you can't send a " + noun + " right now — the customer needs to message you again first."
	}
	return http.StatusBadGateway, "Couldn't send the " + noun + " just now — please try again."
}

func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeJSON(w, http.StatusOK, []bot.ConversationSummary{})
		return
	}
	convos, err := reader.Conversations(cfg.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if convos == nil {
		convos = []bot.ConversationSummary{}
	}
	writeJSON(w, http.StatusOK, convos)
}

// conversationThread is the full thread for one contact plus the per-conversation
// pause state, so the panel header can render "AI paused" / a Resume control on a
// direct open (?wa= deep link) without a second request.
type conversationThread struct {
	Messages  []bot.StoredMessage `json:"messages"`
	BotPaused bool                `json:"bot_paused"`
	PausedAt  string              `json:"paused_at,omitempty"` // RFC3339 when the pause was set
}

func (s *Server) conversationMessages(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	waID := chi.URLParam(r, "waId")
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeJSON(w, http.StatusOK, conversationThread{Messages: []bot.StoredMessage{}})
		return
	}
	msgs, err := reader.ConversationMessages(cfg.ID, waID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if msgs == nil {
		msgs = []bot.StoredMessage{}
	}
	paused, since := s.processor.ConversationPaused(cfg.ID, waID)
	resp := conversationThread{Messages: msgs, BotPaused: paused}
	if !since.IsZero() {
		resp.PausedAt = since.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, resp)
}

// pauseConversation pauses (staff take-over) or resumes the AI on a single thread,
// leaving the rest of the bot live. A paused thread stays silent until staff resume
// it or it auto-resumes after the workspace's window (workspaces.pause_resume_minutes,
// set on PUT /api/workspace; default 12h). resume_minutes is accepted for forward
// compatibility (a per-pause override could layer on later) but is ignored today.
func (s *Server) pauseConversation(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.requireBotInWorkspace(w, r)
	if !ok {
		return
	}
	waID := chi.URLParam(r, "waId")
	var body struct {
		Paused        bool `json:"paused"`
		ResumeMinutes int  `json:"resume_minutes,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid body"))
		return
	}
	if err := s.processor.SetConversationPaused(cfg.ID, waID, body.Paused); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	paused, since := s.processor.ConversationPaused(cfg.ID, waID)
	resp := map[string]any{"bot_paused": paused}
	if !since.IsZero() {
		resp["paused_at"] = since.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) listBots(w http.ResponseWriter, r *http.Request) {
	workspaceID := workspaceFromCtx(r.Context())
	var bots []bot.BotConfig
	var err error
	if workspaceID != "" {
		bots, err = s.store.ListByWorkspace(workspaceID, modeFromCtx(r.Context()))
	} else {
		bots, err = s.store.List()
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if bots == nil {
		bots = []bot.BotConfig{}
	}
	writeJSON(w, http.StatusOK, bots)
}

func (s *Server) getBot(w http.ResponseWriter, r *http.Request) {
	// GetBotWithDraft returns the LIVE (published) system_prompt/templates PLUS the
	// draft fields + has_draft (#7). It scopes to the caller's workspace; an empty
	// wsID (dev / no-auth) is treated as unscoped at the store (draftScope), so this
	// never fails a uuid cast. Unknown/cross-workspace/other-mode id → 404.
	wsID := workspaceFromCtx(r.Context())
	cfg, err := s.store.GetBotWithDraft(chi.URLParam(r, "id"), wsID)
	if err == nil && wsID != "" && cfg.Vertical != modeFromCtx(r.Context()) {
		writeBotInOtherMode(w)
		return
	}
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("bot not found"))
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// uniqueBotID returns a globally-unique bot id derived from the name: the slug if
// free, else slug-2, slug-3, … (bot ids are a global primary key, so they must be
// unique across ALL workspaces — see saveBot).
func (s *Server) uniqueBotID(name string) string {
	base := bot.Slugify(name)
	if base == "" {
		base = "bot"
	}
	id := base
	for i := 2; i <= 100; i++ {
		if _, err := s.store.Get(id); err != nil {
			return id // not found → free
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano()%1000000)
}

func (s *Server) saveBot(w http.ResponseWriter, r *http.Request) {
	var cfg bot.BotConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// On PUT the id comes from the path. Verify the target bot already belongs to
	// the caller's workspace so one workspace can't overwrite another's bot by id.
	var storedPhoneNumberID string
	if id := chi.URLParam(r, "id"); id != "" {
		cfg.ID = id
		existing, ok := s.requireBotInWorkspace(w, r)
		if !ok {
			return
		}
		storedPhoneNumberID = existing.PhoneNumberID
		cfg.Vertical = existing.Vertical // a bot's mode never changes
		// #7 draft/publish: behaviour (system_prompt + templates) is drafted, never
		// changed by an operational save. Preserve the stored PUBLISHED values so an
		// edit to name/number/flags can never alter the live bot's behaviour — that
		// only happens through the draft → publish path.
		cfg.SystemPrompt = existing.SystemPrompt
		cfg.Templates = existing.Templates
	} else {
		// CREATE: assign a GLOBALLY-unique id. Bot ids are derived from the name
		// (a slug), so without this two workspaces that pick the same business name
		// would collide on the same id — the upsert would overwrite the other
		// workspace's bot and the creator would end up with no bot ("bot not found").
		cfg.ID = s.uniqueBotID(cfg.Name)
		// A new bot belongs to the active mode, resolved on the server; the
		// client cannot choose it.
		cfg.Vertical = modeFromCtx(r.Context())
	}

	// Ownership guard: binding a NEW/changed WhatsApp number with no ownership proof
	// would ride the shared global System-User token — a cross-tenant hijack shape
	// (squatting an unbound number, misrouting its inbound webhooks). One-click
	// Connect proves WABA ownership. Every other number change must prove control
	// of the NEW number: the pasted token, else this existing bot's stored token,
	// must read that number at Meta (checked below, after the go-live gate). No
	// usable token = refused. Leaves untouched: normal edits (same number).
	isCreate := chi.URLParam(r, "id") == ""
	numberChange := cfg.PhoneNumberID != "" && !strings.HasPrefix(cfg.PhoneNumberID, "REPLACE_") &&
		cfg.PhoneNumberID != storedPhoneNumberID
	proofToken := cfg.AccessToken
	if numberChange && proofToken == "" && !isCreate {
		proofToken = s.storedBotToken(cfg.ID)
	}
	if numberChange && proofToken == "" {
		writeErr(w, http.StatusBadRequest, errors.New("to change your WhatsApp number, use one-click Connect WhatsApp"))
		return
	}

	workspaceID := workspaceFromCtx(r.Context())
	// Go-live gate (PRODUCTS_PLAN): connecting/keeping a real WhatsApp number live
	// requires the WhatsApp product. Number-less (test-chat) bots are never gated.
	if cfg.PhoneNumberID != "" && !strings.HasPrefix(cfg.PhoneNumberID, "REPLACE_") {
		if !s.requireEntitlement(w, workspaceID, products.WhatsApp) {
			return
		}
	}
	if numberChange {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		err := whatsapp.VerifyTokenReadsNumber(ctx, cfg.PhoneNumberID, proofToken)
		cancel()
		if err != nil {
			s.log.Warn("bot number change refused: token cannot read the number", "bot", cfg.ID,
				"pasted_token", cfg.AccessToken != "", "error", err)
			writeErr(w, http.StatusBadRequest, whatsapp.ErrNumberNotVerified)
			return
		}
	}
	var saved bot.BotConfig
	var err error
	switch {
	case workspaceID == "":
		saved, err = s.store.Save(cfg)
	case isCreate:
		saved, err = s.createBotInWorkspace(cfg, workspaceID)
	default:
		saved, err = s.store.SaveInWorkspace(cfg, workspaceID)
	}
	if writeBotExists(w, err) {
		return
	}
	if errors.Is(err, bot.ErrBotIDTaken) || errors.Is(err, bot.ErrAdminPaused) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// A products array on the request body is deliberately INERT: the Products
	// page (+ the import review flow) is the ONLY catalogue write path. The old
	// seed-on-save here silently REPLACED the workspace's whole catalogue. Strip
	// it from the response too, so nothing product-shaped echoes back (ND3).
	saved.Products = nil
	if err := s.registry.Reload(); err != nil {
		// The config was written but the live registry failed to reload.
		s.log.Error("registry reload after save failed", "error", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.log.Info("bot saved", "id", saved.ID, "phone_number_id", saved.PhoneNumberID)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteBot(w http.ResponseWriter, r *http.Request) {
	workspaceID := workspaceFromCtx(r.Context())
	var err error
	if workspaceID != "" {
		// Only a bot of the active mode can be deleted from the CRM.
		if _, ok := s.requireBotInWorkspace(w, r); !ok {
			return
		}
		err = s.store.DeleteInWorkspace(chi.URLParam(r, "id"), workspaceID)
	} else {
		err = s.store.Delete(chi.URLParam(r, "id"))
	}
	if errors.Is(err, bot.ErrAdminPaused) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.registry.Reload(); err != nil {
		s.log.Error("registry reload after delete failed", "error", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// getWorkspace returns the current user's workspace (auto-created on first call).
func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request) {
	ownerID := ownerFromCtx(r.Context())
	if ownerID == "" {
		writeJSON(w, http.StatusOK, bot.Workspace{})
		return
	}
	ws, ok := s.store.(bot.WorkspaceStore)
	if !ok {
		writeJSON(w, http.StatusOK, bot.Workspace{})
		return
	}
	workspace, err := ws.GetOrCreateWorkspace(ownerID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, workspace)
}

// updateWorkspace saves settings for the current user's workspace (name, AI
// auto-resume window). An omitted field is left unchanged, so partial payloads
// can't blank other settings.
func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.store.(bot.WorkspaceStore)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("workspace requires postgres"))
		return
	}
	workspaceID := workspaceFromCtx(r.Context())
	if workspaceID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace in context"))
		return
	}
	var body struct {
		Name               *string `json:"name"`
		PauseResumeMinutes *int    `json:"pause_resume_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	workspace, err := ws.GetWorkspace(workspaceID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if body.Name != nil {
		workspace.Name = bot.CleanWorkspaceName(*body.Name)
	}
	if body.PauseResumeMinutes != nil {
		if v := *body.PauseResumeMinutes; v < bot.MinPauseResumeMinutes || v > bot.MaxPauseResumeMinutes {
			writeErr(w, http.StatusBadRequest, fmt.Errorf(
				"pause_resume_minutes must be between %d and %d (15 minutes to 7 days)",
				bot.MinPauseResumeMinutes, bot.MaxPauseResumeMinutes))
			return
		}
		workspace.PauseResumeMinutes = *body.PauseResumeMinutes
	}
	updated, err := ws.UpdateWorkspace(workspace)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// errorString is a fixed message written for the client. Contract: build one
// only from text this code chose (a literal, a constant, or a format of our own
// with values we control), never from err.Error(). The one exception is outside
// text meant for the owner, cleaned and clipped first (metaRejection: Meta's
// error_user_msg). It is the only error type writeErr shows in a 5xx body.
type errorString string

func (e errorString) Error() string { return string(e) }

// Generic 5xx bodies: what the client sees when the cause is not a deliberate
// message (errorString).
const (
	msgServerError   = "Something went wrong on our side. Please try again."
	msgUpstreamError = "We couldn't reach a service we depend on. Please try again in a moment."
)

// writeErr writes {"error": …}. A 5xx body carries err's text only when err is
// an errorString (a fixed message written for the client); any other error
// (driver, gateway, LLM, wrapped) is logged and replaced by a generic message,
// so SQLSTATEs, table names and provider bodies never reach a client.
func writeErr(w http.ResponseWriter, status int, err error) {
	if status >= http.StatusInternalServerError {
		if _, fixed := err.(errorString); !fixed {
			slog.Error("http: error response", "status", status, "error", err)
			err = errorString(msgServerError)
			if status == http.StatusBadGateway || status == http.StatusGatewayTimeout {
				err = errorString(msgUpstreamError)
			}
		}
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
