// Command server runs the WhatsApp AI bot Phase 0 backend: a webhook receiver
// that replies to inbound messages using per-bot templates and an LLM, plus a
// management API for the configuration UI.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/config"
	"github.com/memaddev/wabot/internal/delivery"
	"github.com/memaddev/wabot/internal/devflow"
	"github.com/memaddev/wabot/internal/httpapi"
	"github.com/memaddev/wabot/internal/instagram"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/obs"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/safego"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/storage"
	"github.com/memaddev/wabot/internal/store"
	"github.com/memaddev/wabot/internal/website"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// shutdownGrace is how long a SIGTERM (Render redeploy/scale-down) waits for
// in-flight requests and background tasks before exiting. Render allows 30s by
// default, so stay safely inside it.
const shutdownGrace = 25 * time.Second

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	// ctx is cancelled on SIGTERM/SIGINT: periodic jobs stop and the server drains.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "error", err)
		os.Exit(1)
	}

	// Optional: override the blended $/1M-token rate used to estimate per-bot
	// LLM cost in the dashboard (default suits gemini-2.5-flash).
	if v := os.Getenv("LLM_COST_PER_MTOK"); v != "" {
		if rate, perr := strconv.ParseFloat(v, 64); perr == nil {
			bot.CostPerMillionTokens = rate
		}
	}

	botStore, err := openStore(cfg, log)
	if err != nil {
		log.Error("open store", "error", err)
		os.Exit(1)
	}
	logsPool := openLogsPool(cfg, botStore, log)

	// Resume-after-restart (wa-golive-blockers item 5): a broadcast worker killed
	// mid-send leaves its campaign stuck in 'sending'. Flip those to 'partial' at
	// boot so the owner can resume them. This is safe under Render's single-instance
	// free tier — no other instance can still be sending, so any 'sending' seen here
	// is orphaned. MUST be revisited for multi-instance: scope the reset by an
	// owner/lease so a peer instance's in-flight campaign isn't reset out from under it.
	if cr, ok := botStore.(marketing.CampaignStore); ok {
		if n, rerr := cr.ReconcileStuckCampaigns(); rerr != nil {
			log.Warn("reconcile stuck campaigns", "error", rerr)
		} else if n > 0 {
			log.Info("reconciled stuck campaigns (sending→partial)", "count", n)
		}
	}

	reg, err := bot.LoadRegistry(botStore)
	if err != nil {
		log.Error("load bots", "error", err)
		os.Exit(1)
	}
	for _, b := range reg.Bots() {
		log.Info("loaded bot", "name", b.Name, "phone_number_id", b.PhoneNumberID, "templates", len(b.Templates))
	}

	// Observability (Logs & Analytics — ADMIN_TASKS_LOGGING_PLAN.md Part B): an
	// async batched logger over Postgres, plus an outbound RoundTripper that
	// instruments EVERY third-party HTTP call (clients with a nil Transport read
	// http.DefaultTransport per request, so wrapping it here covers them all).
	// Postgres-only; nil in file mode (logging then no-ops everywhere).
	var obslog *obs.Writer
	// Capture request/response bodies (redacted, capped) so the logs show what was
	// actually sent/received. Disable with LOG_CAPTURE_BODIES=0.
	captureBodies := os.Getenv("LOG_CAPTURE_BODIES") != "0"
	if pg, ok := botStore.(*bot.PostgresStore); ok {
		obslog = obs.NewWriter(pg, log, 2048)
		http.DefaultTransport = obs.NewRoundTripper(http.DefaultTransport, obslog, captureBodies)
		// 30-day retention: prune on boot then daily.
		go safego.Every(ctx, log, "prune logs", 24*time.Hour, func() {
			pctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := pg.PruneLogs(pctx, 30); err != nil {
				log.Warn("prune logs", "error", err)
			}
		})
		log.Info("observability logging", "enabled", true, "retention_days", 30)
	}

	var provider llm.Provider
	// websiteProvider powers the low-volume website builder + chat-to-edit;
	// intelSmartProvider powers the Brain's smart tier (INTEL_SMART_MODEL, default
	// Pro — decoupled from the website builder's model choice, BRAIN_V2_PLAN §10
	// flag 1). The high-volume WhatsApp bot stays on `provider` (flash) for cost.
	// Each provider is wrapped by the logging decorator so AI calls + tokens land
	// in ai_call_logs (no-op pass-through when obslog is nil).
	var websiteProvider, intelSmartProvider llm.Provider
	// assistantProvider powers Meera in the CRM: always the fast reply model
	// (GEMINI_MODEL, flash, thinking off) — never WEBSITE_LLM_MODEL, which may be Pro
	// (dynamic thinking ≈ 15–25 s per call × up to 4 calls in her tool loop). Its own
	// instance on otherHealth so Meera never trips the customer-reply alert/breaker.
	var assistantProvider llm.Provider
	// Health trackers feed the admin ai-health endpoint + the deduped "AI PROVIDER
	// UNAVAILABLE" alert, and each provider instance gets a circuit breaker that
	// fails fast after a hard error (credits/auth/model) instead of paying a round
	// trip per call. replyHealth covers the customer-reply provider only (it drives
	// the admin banner); otherHealth covers the website-builder / Brain models.
	replyHealth, otherHealth := llm.NewHealth(log), llm.NewHealth(log)
	wrap := func(inner llm.Provider, health *llm.Health, vendor, model string) llm.Provider {
		return llm.NewLogging(llm.NewGuarded(inner, health, model), obslog, vendor, model, bot.CostPerMillionTokens)
	}
	switch cfg.Provider {
	case config.ProviderOpenAI:
		provider = wrap(llm.NewOpenAI(cfg.OpenAIKey, cfg.OpenAIModel), replyHealth, "openai", cfg.OpenAIModel)
		websiteProvider = provider    // same vendor for the builder
		intelSmartProvider = provider // and for the Brain (no Gemini key to use)
		assistantProvider = wrap(llm.NewOpenAI(cfg.OpenAIKey, cfg.OpenAIModel), otherHealth, "openai", cfg.OpenAIModel)
		log.Info("llm provider", "provider", "openai", "model", cfg.OpenAIModel)
	default: // gemini
		provider = wrap(llm.NewGemini(cfg.GeminiKey, cfg.GeminiModel), replyHealth, "gemini", cfg.GeminiModel)
		websiteProvider = wrap(llm.NewGemini(cfg.GeminiKey, cfg.WebsiteModel), otherHealth, "gemini", cfg.WebsiteModel)
		intelSmartProvider = wrap(llm.NewGemini(cfg.GeminiKey, cfg.IntelSmartModel), otherHealth, "gemini", cfg.IntelSmartModel)
		assistantProvider = wrap(llm.NewGemini(cfg.GeminiKey, cfg.GeminiModel), otherHealth, "gemini", cfg.GeminiModel)
		log.Info("llm provider", "provider", "gemini", "model", cfg.GeminiModel, "website_model", cfg.WebsiteModel, "intel_smart_model", cfg.IntelSmartModel)
	}

	// AI-2 kill switch (WEBSITE_AI_V2 §4.2): the website generation self-critique
	// pass, set once at boot. WEBSITE_CRITIQUE=off → one-shot AI-1 generation only.
	website.CritiqueEnabled = cfg.WebsiteCritique
	if !cfg.WebsiteCritique {
		log.Info("website critique pass disabled (WEBSITE_CRITIQUE=off)")
	}

	sender := whatsapp.NewClient(cfg.GraphToken)
	sender.SetAppID(cfg.MetaAppID) // enables media-header template submits (resumable upload)

	// Conversation log: Postgres persists messages + dedupes inbound retries;
	// file mode keeps recent turns in memory.
	var convos bot.ConvoLog
	var products bot.ProductLister
	var tokens bot.TokenProvider
	var optOut marketing.OptOutStore
	var profiles bot.ProfileResolver
	pg, isPG := botStore.(*bot.PostgresStore)
	if isPG {
		convos = pg
		products = pg
		tokens = pg
		optOut = pg
		profiles = pg
		log.Info("conversation log", "backend", "postgres")
		// Entitlement lifecycle (PRODUCTS_PLAN S5): advance lapses on boot, then
		// hourly. active→past_due at period end, past_due→canceled after grace.
		// Lifetime grants (NULL period end — the grandfathered workspaces) never lapse.
		const graceDays = 7
		go safego.Every(ctx, log, "process entitlement lapses", time.Hour, func() {
			if err := pg.ProcessLapses(graceDays); err != nil {
				log.Warn("process lapses", "error", err)
			}
		})
	} else {
		convos = store.NewConversationStore(20)
		log.Info("conversation log", "backend", "memory")
	}

	// Owner push notifications: the conversation log gains the notify hook only
	// when the notifier is on; dormant until the VAPID keys are set.
	notifier, notifyStore := openNotifications(cfg, pg, reg, log)
	if notifier != nil {
		convos = notifyingConvos{PostgresStore: pg, n: notifier, log: log}
	}

	// Per-bot WhatsApp tokens are encrypted at rest with this key; without it,
	// bots fall back to the global token (and connecting a per-bot token errors).
	if err := bot.SetEncryptionKey(os.Getenv("ENCRYPTION_KEY")); err != nil {
		log.Error("encryption key", "error", err)
		os.Exit(1)
	}
	log.Info("per-bot token encryption", "enabled", bot.EncryptionEnabled())

	processor := bot.NewProcessor(reg, provider, sender, convos, products, tokens, optOut, profiles, log)
	if notifier != nil {
		processor.SetAlerter(botStoppedAlerter{n: notifier, log: log})
	}

	// Go-live gate: real WhatsApp messages only for live (paid / admin-granted)
	// workspaces with messages left this month. Test chat is never gated.
	bot.EnforceWhatsAppPlan = cfg.EnforceWhatsAppPlan
	if pg, ok := botStore.(*bot.PostgresStore); ok {
		processor.SetSendQuota(pg)
		processor.SetPriceSource(pg)    // {{price.*}} tokens (Meera) follow /admin/pricing
		processor.SetKnowledgeStore(pg) // Teach your bot: owner facts in the prompt + unanswered questions
		if !cfg.EnforceWhatsAppPlan {
			log.Warn("WHATSAPP PLAN GATE DISABLED (WHATSAPP_ENFORCE_PLAN=off) — every connected bot replies; usage still counted")
		} else if silent, err := pg.UnlivenedConnectedBots(); err != nil {
			log.Warn("could not list connected bots without a live plan", "error", err)
		} else if len(silent) > 0 {
			log.Warn("CONNECTED BOTS WITHOUT A LIVE WHATSAPP PLAN WILL NOT REPLY — grant them in /admin or set WHATSAPP_ENFORCE_PLAN=off",
				"bots", silent, "count", len(silent))
		}
		log.Info("whatsapp plan gate", "enforced", cfg.EnforceWhatsAppPlan,
			"included_monthly", bot.IncludedMonthlyMessages, "pack_size", bot.MessagePackSize)
	}

	// Scheduled-message worker (pet shop v1, internal/scheduler): every minute,
	// re-check consent / STOP / pet / vertical / quota / send window at send time,
	// then send the approved template. Never calls the LLM.
	pgSched, isPG := botStore.(*bot.PostgresStore)
	schedulerOn := isPG && cfg.SchedulerEnabled
	if schedulerOn {
		worker := scheduler.NewWorker(pgSched, bot.NewSchedulerEnv(pgSched), processor,
			scheduler.NewTemplateSender(pgSched, pgSched, sender), log, bot.VerticalPetShop)
		go safego.Every(ctx, log, "scheduled messages", scheduler.TickInterval, func() {
			worker.Tick(ctx)
		})
	}
	log.Info("scheduled-message worker", "enabled", schedulerOn)

	var keyFunc jwt.Keyfunc
	if cfg.AuthDisabled {
		log.Error("AUTH_DISABLED=dev: /api and /api/admin are UNAUTHENTICATED — local development only, never deploy this")
	} else {
		jwksURL := cfg.SupabaseURL + "/auth/v1/.well-known/jwks.json"
		kf, err := keyfunc.NewDefault([]string{jwksURL})
		if err != nil {
			log.Error("load supabase jwks", "url", jwksURL, "error", err)
			os.Exit(1)
		}
		keyFunc = kf.Keyfunc
		log.Info("management API authenticated via supabase jwks", "url", jwksURL)
	}
	// Storefront payments: pluggable provider (dummy sandbox now; Razorpay later
	// via PAYMENT_PROVIDER). Unknown values fall back to the sandbox.
	payProvider := payment.New(os.Getenv("PAYMENT_PROVIDER"))
	log.Info("payment provider", "provider", payProvider.Name())

	// Platform Razorpay for SmartSeller subscription go-live (PRODUCTS_PLAN S4) —
	// separate from storefront payments. Disabled when keys are unset.
	var billingProvider payment.Provider
	if cfg.RazorpayKeyID != "" && cfg.RazorpayKeySecret != "" {
		rp := payment.NewRazorpay(cfg.RazorpayKeyID, cfg.RazorpayKeySecret)
		billingProvider = rp
		// Validate the platform keys against Razorpay at boot so a wrong/mismatched
		// key (the #1 cause of a checkout 401) is obvious in the logs, not a surprise
		// to the first paying customer.
		vctx, vcancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := rp.Validate(vctx); err != nil {
			log.Error("RAZORPAY KEYS REJECTED — go-live checkout will 401; fix RAZORPAY_KEY_ID/SECRET",
				"key_id", cfg.RazorpayKeyID, "error", err)
		} else {
			log.Info("razorpay platform keys validated", "key_id", cfg.RazorpayKeyID)
		}
		vcancel()
	}
	log.Info("subscription billing", "enabled", billingProvider != nil)

	// Owner image uploads → Supabase Storage (Disabled if the service key is unset).
	uploader := storage.NewSupabase(cfg.SupabaseURL, cfg.StorageBucket, cfg.SupabaseServiceKey)
	log.Info("image uploads", "enabled", uploader.Enabled(), "bucket", cfg.StorageBucket)

	srv := httpapi.NewServer(cfg.VerifyToken, cfg.AppSecret, processor, botStore, reg, websiteProvider, payProvider, billingProvider, cfg.RazorpayWebhookSecret, uploader, cfg.GooglePlacesKey, cfg.CustomerSessionSecret, cfg.AdminOrigin, keyFunc, log)
	srv.SetObsLog(obslog, captureBodies)               // attach the inbound request logger (Part B)
	srv.SetAIHealth(replyHealth, otherHealth)          // GET /api/admin/ai-health
	srv.SetAssistantProvider(assistantProvider)        // Meera in the CRM (fast tier)
	srv.SetMetaConfig(cfg.MetaAppID, cfg.MetaConfigID) // WhatsApp Embedded Signup (one-click connect)
	srv.SetMarketingRate(cfg.MarketingRatePaise)       // Smart Send savings estimate rate
	srv.SetAppBaseURL(cfg.AppBaseURL)                  // customer-facing link origin (review-ask)
	srv.SetPublicBaseURL(cfg.PublicBaseURL)            // backend origin for the courier webhook URL
	// Courier aggregator (Shiprocket) for "approve & ship" + status webhook (B1).
	// Inert until a workspace connects a delivery account with real credentials.
	srv.SetDeliveryProvider(delivery.New(cfg.DeliveryProvider))
	srv.SetInboundConcurrency(cfg.InboundConcurrency)
	srv.SetNotifications(notifier, notifyStore)
	startNotifier(ctx, notifier, log)
	log.Info("inbound message concurrency", "limit", cfg.InboundConcurrency)
	log.Info("delivery provider", "provider", cfg.DeliveryProvider)
	// Instagram pillar (DEV-002): OAuth connect + DM webhook. Gated on config —
	// when the IG env is absent the connect endpoints + webhook are inert. The IG
	// client carries no default token (per-workspace tokens are passed per send).
	srv.SetInstagram(httpapi.InstagramConfig{
		AppID:       cfg.IGAppID,
		AppSecret:   cfg.IGAppSecret,
		ConfigID:    cfg.IGConfigID,
		VerifyToken: cfg.IGVerifyToken,
		RedirectURI: cfg.IGRedirectURI,
		StateSecret: cfg.IGStateSecret,
	}, instagram.NewClient(""))
	log.Info("instagram pillar", "enabled", cfg.InstagramEnabled())
	// The Brain (Growth Intelligence Engine): tiered models — fast (flash) for routine
	// extraction, smart (INTEL_SMART_MODEL, default Pro) for synthesis/judgment. Both
	// Gemini today; swappable to Claude per task later. Postgres-only (reads the spine).
	if pg, ok := botStore.(*bot.PostgresStore); ok {
		engine := intel.New(pg, intel.Models{Fast: provider, Smart: intelSmartProvider})
		srv.SetIntelEngine(engine)
		log.Info("intelligence engine", "enabled", true, "smart_model", cfg.IntelSmartModel)
	}
	// Dev-flow / agent-ticketing read API (DEV-001 T2) — admin-only. Its own pool
	// from the same DATABASE_URL; read-only over the API (writes via cmd/ticket).
	if cfg.DatabaseURL != "" {
		dfStore, err := devflow.NewPostgresStore(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Warn("dev-flow store disabled", "error", err)
		} else {
			srv.SetDevFlow(dfStore)
			log.Info("dev-flow read API", "enabled", true)
		}
	}
	log.Info("google places enrichment", "enabled", cfg.GooglePlacesKey != "")
	log.Info("whatsapp embedded signup", "enabled", cfg.MetaAppID != "" && cfg.AppSecret != "" && cfg.MetaConfigID != "")

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", "port", cfg.Port)
		serveErr <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		log.Error("server stopped", "error", err)
		os.Exit(1)
	case <-ctx.Done():
	}

	// Graceful shutdown: stop accepting requests, let in-flight handlers finish,
	// then wait for detached work (customer replies, order updates) to complete.
	log.Info("shutdown signal received; draining", "grace", shutdownGrace)
	sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := httpServer.Shutdown(sctx); err != nil {
		log.Warn("http shutdown incomplete", "error", err)
	}
	if err := srv.Drain(sctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Warn("drain background tasks", "error", err)
	} else if err != nil {
		log.Warn("shutdown grace expired with tasks still running (broadcasts resume via Resume)")
	}
	if logsPool != nil {
		logsPool.Close()
	}
	if pg, ok := botStore.(*bot.PostgresStore); ok {
		pg.Close()
	}
	log.Info("shutdown complete")
}

// openLogsPool gives Ask-AI its own pool that logs in as the log-only role when
// LOGS_DATABASE_URL is set. On failure it logs (never the URL) and returns nil:
// Ask-AI then answers 503, unless LOGS_ROLE_FALLBACK=dev (local dev only) keeps
// the SET ROLE logs_reader path.
func openLogsPool(cfg config.Config, store bot.Store, log *slog.Logger) *pgxpool.Pool {
	pg, ok := store.(*bot.PostgresStore)
	if ok {
		pg.AllowLogsRoleFallback(cfg.LogsRoleFallback)
	}
	if cfg.LogsDatabaseURL == "" || !ok {
		log.Info("ask-ai logs pool", "dedicated", false)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := bot.OpenLogsPool(ctx, cfg.LogsDatabaseURL)
	if err != nil {
		log.Error("ask-ai logs pool: LOGS_DATABASE_URL unusable; Ask-AI is off unless LOGS_ROLE_FALLBACK=dev", "error", err)
		return nil
	}
	pg.UseLogsPool(pool)
	log.Info("ask-ai logs pool", "dedicated", true)
	return pool
}

// openStore selects Postgres when DATABASE_URL is set (migrating the schema and
// seeding from the file bots if the DB is empty), otherwise file-backed storage.
func openStore(cfg config.Config, log *slog.Logger) (bot.Store, error) {
	if cfg.DatabaseURL == "" {
		log.Info("storage", "backend", "file", "dir", cfg.BotsDir)
		return bot.NewFileStore(cfg.BotsDir), nil
	}

	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := pg.Migrate(ctx); err != nil {
		return nil, err
	}
	// Seed the admin-editable price book from the Go defaults (idempotent; the
	// single source for the SEED values — PRODUCTS_PLAN.md).
	if err := pg.SeedPricing(products.Defaults); err != nil {
		log.Warn("seed product pricing failed", "error", err)
	}
	// Pre-load the admin task board from the roadmap (idempotent; only when empty).
	if err := pg.SeedTasksIfEmpty(ctx); err != nil {
		log.Warn("seed admin tasks failed", "error", err)
	}

	// Seed an empty database from the file bots so the first switch to Postgres
	// keeps existing bots.
	existing, err := pg.List()
	if err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		fs := bot.NewFileStore(cfg.BotsDir)
		fileBots, ferr := fs.List()
		if ferr == nil {
			for _, b := range fileBots {
				if _, serr := pg.Save(b); serr != nil {
					log.Warn("seed bot into postgres failed", "id", b.ID, "error", serr)
				} else {
					log.Info("seeded bot into postgres", "id", b.ID)
				}
			}
		}
	}
	log.Info("storage", "backend", "postgres")
	return pg, nil
}
