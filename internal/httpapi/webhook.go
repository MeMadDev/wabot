// Package httpapi wires the HTTP routes: the Meta webhook (verify + receive)
// and a health check.
package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"

	"github.com/memaddev/wabot/internal/activation"
	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/customer"
	"github.com/memaddev/wabot/internal/delivery"
	"github.com/memaddev/wabot/internal/devflow"
	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/instagram"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/notify"
	"github.com/memaddev/wabot/internal/obs"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/reputation"
	"github.com/memaddev/wabot/internal/safego"
	"github.com/memaddev/wabot/internal/storage"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Server holds dependencies for the HTTP handlers.
type Server struct {
	verifyToken          string
	appSecret            string
	processor            *bot.Processor
	store                bot.Store
	registry             *bot.Registry
	provider             llm.Provider        // for one-shot generations (website builder); nil-safe handlers guard
	assistantLLM         llm.Provider        // Meera's fast-tier model; nil → falls back to provider
	payments             payment.Provider    // storefront payments (dummy now, Razorpay later)
	billing              payment.Provider    // platform Razorpay for subscription go-live (nil => disabled)
	billingWebhookSecret string              // verifies the platform billing webhook signature ("" => disabled)
	uploads              storage.Uploader    // owner image uploads (Supabase Storage); Disabled when unconfigured
	places               *reputation.Places  // Reviews pillar: Google Places enrichment (no-op without a key)
	customerSessions     *customer.Sessions  // signs storefront customer bearer tokens (W-E)
	allowOrigins         []string            // CORS origins for the management UI (empty => "*")
	keyFunc              jwt.Keyfunc         // verifies Supabase JWTs; nil => API unauthenticated (dev)
	obslog               *obs.Writer         // async inbound/outbound/AI logger (nil => logging disabled)
	captureBodies        bool                // store inbound request + response bodies (redacted, capped)
	metaAppID            string              // Meta App ID for WhatsApp Embedded Signup ("" => disabled)
	metaConfigID         string              // FB-Login config_id for Embedded Signup ("" => disabled)
	ig                   InstagramConfig     // Instagram pillar config (DEV-002); zero value => disabled
	igClient             *instagram.Client   // IG messaging transport (nil => disabled)
	intel                *intel.Engine       // the Brain (Growth Intelligence Engine); nil => Brain disabled
	aiHealth             *llm.Health         // customer-reply AI outcomes for GET /api/admin/ai-health; nil => untracked
	aiHealthOther        *llm.Health         // website-builder / Brain model outcomes (reported separately); may be nil
	devflow              devflow.Store       // dev-flow / agent-ticketing read API (admin-only); nil => disabled
	importsvc            *importer.Service   // product import (website-v4 S1); nil => file mode, endpoints 503
	activation           *activation.Emitter // onboarding activation funnel (website-v4 S7); nil => file mode, no-op
	marketingRatePaise   int                 // assumed marketing-template fee for Smart Send savings (0 => default)
	appBaseURL           string              // public CRM origin for customer-facing links ("" => config.DefaultAppBaseURL)
	publicBaseURL        string              // backend's own public origin for the courier webhook URL ("" => config.DefaultPublicBaseURL)
	delivery             delivery.Provider   // courier (Shiprocket) adapter for "approve & ship" + webhook status map (nil => default)
	notifier             *notify.Notifier    // owner push (internal/notify); nil => notifications switched off
	notifyStore          *notify.PGStore     // owner notification settings/devices/list; nil => file mode, routes 503
	log                  *slog.Logger

	// Detached work (see background.go): inbound = webhook message processing
	// (capped at inboundLimit), bg = notifications/broadcasts/courier updates.
	tasksOnce    sync.Once
	inboundLimit int
	inbound      *safego.Group
	bg           *safego.Group
}

// SetPublicBaseURL records the backend's own public origin (PUBLIC_BASE_URL) used
// to build the courier webhook URL surfaced to owners. Empty falls back to the
// production default (see Server.deliveryWebhookURL).
func (s *Server) SetPublicBaseURL(u string) { s.publicBaseURL = u }

// SetDeliveryProvider attaches the courier aggregator adapter (Shiprocket).
// nil leaves the ship path + webhook using a lazily-built default (deliveryProvider).
func (s *Server) SetDeliveryProvider(p delivery.Provider) { s.delivery = p }

// SetAppBaseURL records the public CRM origin (APP_BASE_URL) used to build
// customer-facing links sent over WhatsApp. Empty falls back to the production
// default (see Server.appBase).
func (s *Server) SetAppBaseURL(u string) { s.appBaseURL = u }

// SetDevFlow attaches the dev-flow store backing the admin read API (developments +
// tickets + comments). Writes happen via the cmd/ticket CLI, not the API. nil leaves
// the read endpoints returning 503 (e.g. file mode / no DATABASE_URL).
func (s *Server) SetDevFlow(store devflow.Store) { s.devflow = store }

// SetAssistantProvider sets Meera's model (the fast reply tier). Unset, Meera uses
// the website-builder provider.
func (s *Server) SetAssistantProvider(p llm.Provider) { s.assistantLLM = p }

// SetIntelEngine attaches the Brain (Growth Intelligence Engine). nil leaves the
// Daily Brief + agent endpoints disabled (graceful in file mode / when no LLM).
func (s *Server) SetIntelEngine(e *intel.Engine) { s.intel = e }

// SetMetaConfig attaches the Meta App ID + Embedded-Signup config_id (one-click
// "Connect WhatsApp"). Empty values leave the embedded flow hidden; the app secret
// reused for the code→token exchange is the existing s.appSecret (WHATSAPP_APP_SECRET).
func (s *Server) SetMetaConfig(appID, configID string) {
	s.metaAppID = appID
	s.metaConfigID = configID
}

// SetInstagram attaches the Instagram pillar config + transport (DEV-002). When
// cfg.Enabled() is false the connect endpoints + the IG webhook short-circuit to
// disabled (the whole feature is inert). The token is never logged or returned.
func (s *Server) SetInstagram(cfg InstagramConfig, client *instagram.Client) {
	s.ig = cfg
	s.igClient = client
}

// SetObsLog attaches the observability writer (Logs & Analytics, Part B). Called
// from main after the store + writer are built; nil leaves logging off.
// captureBodies stores inbound request + response bodies (redacted, capped).
func (s *Server) SetObsLog(w *obs.Writer, captureBodies bool) {
	s.obslog = w
	s.captureBodies = captureBodies
}

// SetMarketingRate records the assumed per-message marketing-template fee (paise)
// used to estimate Smart Send savings. A non-positive value falls back to
// marketing.DefaultMarketingRatePaise (see marketingRate). Parsed once at construction.
func (s *Server) SetMarketingRate(paise int) { s.marketingRatePaise = paise }

// marketingRate returns the resolved marketing-template fee in paise, defaulting a
// missing/invalid configured value to marketing.DefaultMarketingRatePaise.
func (s *Server) marketingRate() int {
	if s.marketingRatePaise <= 0 {
		return marketing.DefaultMarketingRatePaise
	}
	return s.marketingRatePaise
}

// NewServer builds the HTTP server dependencies. keyFunc verifies Supabase Auth
// JWTs (from the project's JWKS); pass nil to leave the API open (dev only).
func NewServer(
	verifyToken, appSecret string,
	processor *bot.Processor,
	store bot.Store,
	registry *bot.Registry,
	provider llm.Provider,
	payments payment.Provider,
	billing payment.Provider,
	billingWebhookSecret string,
	uploads storage.Uploader,
	placesKey string,
	customerSessionSecret string,
	allowOrigin string,
	keyFunc jwt.Keyfunc,
	log *slog.Logger,
) *Server {
	s := &Server{
		verifyToken:          verifyToken,
		appSecret:            appSecret,
		processor:            processor,
		store:                store,
		registry:             registry,
		provider:             provider,
		payments:             payments,
		billing:              billing,
		billingWebhookSecret: billingWebhookSecret,
		uploads:              uploads,
		places:               reputation.NewPlaces(placesKey, log),
		customerSessions:     customer.NewSessions(customerSessionSecret),
		allowOrigins:         parseOrigins(allowOrigin),
		keyFunc:              keyFunc,
		log:                  log,
	}
	// Product import (website-v4 S1): available when the store persists jobs
	// (Postgres). provider powers the optional category/kind enhancement only.
	if ist, ok := store.(importer.Store); ok {
		s.importsvc = importer.New(ist, uploads, provider, log)
	}
	// Onboarding activation funnel (website-v4 S7): available on Postgres; a nil
	// Emitter (file/dev mode) makes every Emit a safe no-op.
	if ast, ok := store.(activation.Store); ok {
		s.activation = activation.NewEmitter(ast, log)
	}
	return s
}

// Router returns the configured chi router.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	// Observability: sets the correlation id on the context and logs inbound
	// webhooks/public calls. /api requests are logged with caller identity inside
	// adminRoutes (after auth). Logs & Analytics — ADMIN_TASKS_LOGGING_PLAN.md Part B.
	r.Use(s.obsBase)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.Get("/webhook", s.verify)
	r.Post("/webhook", s.receive)

	// Instagram pillar webhook (DEV-002). Always registered; the handlers
	// short-circuit to 404 when the feature is not configured, so an unconfigured
	// deploy exposes nothing. The WhatsApp /webhook path above is untouched.
	r.Get("/webhook/instagram", s.instagramVerify)
	r.Post("/webhook/instagram", s.instagramReceive)
	// Instagram OAuth callback (Meta redirects the BROWSER here — unauthenticated,
	// the signed state recovers + trusts the workspace). Registered at the top
	// level (not under /api) because no bearer token is present on the redirect.
	r.Get("/instagram/callback", s.instagramCallback)

	// Courier (Shiprocket) status webhook (WhatsApp pillar B1). Public + unauth
	// (a courier presents no bearer): the per-workspace webhook token in the
	// request verifies it, and the AWB in the payload maps to the workspace's
	// order. Inert (404) until a workspace connects a delivery account. Mirrors
	// the top-level /webhook/instagram registration.
	r.Post("/webhook/shiprocket", s.shiprocketWebhook)

	// Management API for the configuration UI (authed).
	r.Route("/api", s.adminRoutes)
	// Public, UNAUTHENTICATED chat (shareable link + widget) — guardrailed, own CORS.
	r.Route("/public", s.publicRoutes)
	return r
}

// verify handles Meta's webhook verification handshake (GET).
func (s *Server) verify(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("hub.mode") == "subscribe" && q.Get("hub.verify_token") == s.verifyToken {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(q.Get("hub.challenge")))
		return
	}
	http.Error(w, "verification failed", http.StatusForbidden)
}

// receive validates the signature, ACKs immediately, then processes messages
// asynchronously so we never block Meta's webhook (which would trigger retries
// and eventual endpoint disablement).
func (s *Server) receive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}

	if !whatsapp.VerifySignature(s.appSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		s.log.Warn("invalid webhook signature")
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	// ACK first.
	w.WriteHeader(http.StatusOK)

	msgs, err := whatsapp.ParseInbound(body)
	if err != nil {
		s.log.Error("parse inbound failed", "error", err)
		return
	}

	for _, m := range msgs {
		m := m
		s.goInbound("whatsapp inbound", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			s.processor.Handle(ctx, m)
		})
	}

	// Delivery/read status updates (sent → delivered → read/failed).
	if statuses, serr := whatsapp.ParseStatuses(body); serr == nil {
		campaigns, hasCampaigns := s.store.(marketing.CampaignStore)
		scheduled, hasScheduled := s.store.(scheduledFailureRecorder)
		for _, st := range statuses {
			s.processor.UpdateStatus(st.MessageID, st.Status, st.Reason)
			// A wamid may belong to a marketing campaign send; advance its status too
			// (no-op when the id is a normal bot message).
			if hasCampaigns {
				campaigns.UpdateCampaignSendByWAMID(st.MessageID, st.Status, st.Reason)
			}
			// Only failures matter to the scheduler (131049 retry-once), so every
			// other status costs no query.
			if hasScheduled && st.Status == "failed" {
				s.recordScheduledFailure(scheduled, st.MessageID, st.Reason)
			}
		}
	}
}

// scheduledFailureRecorder applies a failed delivery status to a scheduled
// (pet shop) message; PostgresStore implements it. A wamid that isn't a
// scheduled send matches nothing.
type scheduledFailureRecorder interface {
	RecordScheduledFailure(ctx context.Context, wamid, reason string) (bool, error)
}

func (s *Server) recordScheduledFailure(rec scheduledFailureRecorder, wamid, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := rec.RecordScheduledFailure(ctx, wamid, reason); err != nil {
		s.log.Warn("scheduled message failure status not recorded", "error", err)
	}
}
