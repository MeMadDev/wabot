// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// LLMProvider selects which model vendor generates replies.
type LLMProvider string

const (
	ProviderGemini LLMProvider = "gemini" // free tier available — default
	ProviderOpenAI LLMProvider = "openai" // paid only
)

// DefaultAppBaseURL is the production CRM origin. Customer-facing links the
// backend embeds in WhatsApp messages (e.g. the review-ask landing) are built on
// AppBaseURL, which falls back to this when APP_BASE_URL is unset.
const DefaultAppBaseURL = "https://app.smartseller.in"

// DefaultPublicBaseURL is the backend's own public origin (Render). It is where
// third parties (e.g. the Shiprocket courier webhook) POST callbacks — distinct
// from the CRM origin. PublicBaseURL falls back to this when PUBLIC_BASE_URL is
// unset, so the delivery webhook URL surfaced to owners is correct in production.
const DefaultPublicBaseURL = "https://wabot-2v0w.onrender.com"

// Config holds all process-level settings. In Phase 0 the WhatsApp token is a
// single test-number token; in Phase 1 tokens move per-number into the DB.
type Config struct {
	Port string

	// WhatsApp Cloud API
	VerifyToken string // arbitrary string we set in the Meta webhook config
	AppSecret   string // Meta app secret, used to verify X-Hub-Signature-256
	GraphToken  string // access token used to call the Graph API (send messages)
	MetaAppID   string // Meta App ID — resumable media upload + Embedded Signup (optional)
	// MetaConfigID is the Facebook Login for Business configuration id for WhatsApp
	// Embedded Signup (the one-click "Connect WhatsApp" popup). Empty => the
	// embedded-signup flow is hidden; manual token connect still works.
	MetaConfigID string

	// Instagram pillar (DEV-002). The IG-with-Instagram-Login OAuth + messaging.
	// Gated entirely on config: when the required creds are absent the connect
	// endpoints + the IG webhook are inert (mirrors Embedded Signup gating).
	//   - IGAppID: the Instagram app id (the app's "Instagram app ID", distinct
	//     from META_APP_ID; falls back to META_APP_ID when the same app is used).
	//   - IGAppSecret: signs the webhook signature + the code→token exchange.
	//     Falls back to WHATSAPP_APP_SECRET when IG lives on the same Meta app.
	//   - IGConfigID: optional Business-Login configuration id (configured login).
	//   - IGVerifyToken: the IG webhook verify-token challenge value.
	//   - IGRedirectURI: the OAuth redirect (must match the app dashboard exactly).
	//   - IGStateSecret: HMAC key signing the OAuth `state` (CSRF defense). Falls
	//     back to ENCRYPTION_KEY, then CUSTOMER_SESSION_SECRET, so it is never empty
	//     in a configured prod deploy.
	IGAppID       string
	IGAppSecret   string
	IGConfigID    string
	IGVerifyToken string
	IGRedirectURI string
	IGStateSecret string

	// LLM
	Provider    LLMProvider
	GeminiKey   string
	GeminiModel string // high-volume reply model (WhatsApp bot) — default flash
	OpenAIKey   string
	OpenAIModel string
	// WebsiteModel is the Gemini model for the website builder. Default flash
	// (fast, verified, picks products well); set WEBSITE_LLM_MODEL=gemini-2.5-pro
	// to opt into Pro's stronger copy (slower — it thinks). (V-3.)
	WebsiteModel string
	// IntelSmartModel is the Gemini model for the Brain's smart tier (the Daily
	// Brief's judgment-heavy agents + synthesis). Default Pro per founder decision
	// (BRAIN_V2_PLAN §2.2 / §10 flag 1) — deliberately decoupled from WebsiteModel
	// so the Brain's tier never rides the website builder's model choice.
	IntelSmartModel string
	// WebsiteCritique gates the website generation self-critique pass (AI-2 kill
	// switch, WEBSITE_AI_V2 §4.2): WEBSITE_CRITIQUE=off disables the second LLM
	// call (generation falls back to the one-shot AI-1 path); default on.
	WebsiteCritique bool

	// Where per-bot config folders live (file-based config / import source).
	BotsDir string

	// DatabaseURL, when set, switches storage to Postgres (Supabase). Empty =>
	// file-backed storage under BotsDir.
	DatabaseURL string

	// LogsDatabaseURL (LOGS_DATABASE_URL, optional) logs in as the dedicated
	// Ask-AI role that can read only the log tables (RUNBOOK "Ask-AI logs
	// login"). Empty => Ask-AI is off unless LogsRoleFallback. A credential:
	// never log it.
	LogsDatabaseURL string

	// LogsRoleFallback (LOGS_ROLE_FALLBACK=dev) is the explicit local-dev opt-in
	// to run Ask-AI with no LOGS_DATABASE_URL, as SET LOCAL ROLE logs_reader on
	// the main pool, which a query can undo. Refused on Render. Off => Ask-AI
	// answers 503 without the dedicated logs pool.
	LogsRoleFallback bool

	// SupabaseURL (e.g. https://<ref>.supabase.co) requires a valid Supabase
	// Auth JWT on the management API (/api/*), verified against the project's
	// JWKS (asymmetric ES256). Load fails when it is empty unless AuthDisabled.
	SupabaseURL string

	// AuthDisabled (AUTH_DISABLED=dev) is the explicit local-dev opt-in to run
	// with SUPABASE_URL unset, i.e. with /api and /api/admin OPEN. Refused on
	// Render (RENDER is set there) so a production deploy can never boot open.
	AuthDisabled bool

	// OnRender is true on Render (RENDER is set there): the production profile.
	OnRender bool

	// AdminOrigin is the CORS origin allowed to call the management API
	// (the config UI). Empty means allow any origin ("*") — fine for local dev.
	AdminOrigin string

	// Supabase Storage (owner image uploads — product photos, section images).
	// SupabaseServiceKey is the service-role key (server-only, never sent to the
	// client). Empty => uploads disabled (the endpoint reports "not configured").
	SupabaseServiceKey string
	StorageBucket      string // public-read bucket name (default "uploads")

	// CustomerSessionSecret signs storefront customer-account session cookies
	// (HMAC). Empty => a process-random key is used (sessions reset on restart —
	// fine for dev; set it in prod so logins survive deploys).
	CustomerSessionSecret string

	// GooglePlacesKey enables the Reviews pillar's Google Places enrichment
	// (auto-fill business name/category + real-review tone hints). Empty => the
	// enrichment is a no-op; the pillar still works on manually-entered details.
	GooglePlacesKey string

	// Platform Razorpay keys for SmartSeller SUBSCRIPTION billing (PRODUCTS_PLAN S4)
	// — distinct from the per-merchant storefront Razorpay. Empty => the go-live
	// checkout is disabled (the rest of the app is unaffected).
	RazorpayKeyID     string
	RazorpayKeySecret string
	// RazorpayWebhookSecret verifies the platform billing webhook signature
	// (Razorpay Dashboard → Webhooks). Empty => the webhook endpoint is disabled.
	RazorpayWebhookSecret string

	// MarketingRatePaise is the assumed per-message marketing-template fee (paise)
	// used to estimate Smart Send savings. Unset/invalid/≤0 => the server applies
	// marketing.DefaultMarketingRatePaise. Set MARKETING_MSG_RATE_PAISE to override.
	MarketingRatePaise int

	// AppBaseURL is the public CRM origin used in customer-facing links the
	// backend sends over WhatsApp (review-ask landing, etc.). No trailing slash.
	AppBaseURL string

	// PublicBaseURL is the backend's own public origin, used to build the courier
	// (Shiprocket) webhook URL shown to owners. No trailing slash. Defaults to
	// DefaultPublicBaseURL when PUBLIC_BASE_URL is unset.
	PublicBaseURL string

	// DeliveryProvider selects the courier aggregator adapter (default shiprocket).
	// Unknown values fall back to the default adapter (delivery.New).
	DeliveryProvider string

	// InboundConcurrency caps how many inbound webhook messages are processed at
	// once (each may call the LLM + DB). A burst queues instead of exhausting the
	// DB pool or the LLM rate limit. Set INBOUND_CONCURRENCY; ≤0 => the default.
	InboundConcurrency int

	// EnforceWhatsAppPlan turns on the go-live gate: real WhatsApp messages flow only
	// for workspaces with an active (paid or admin-granted) WhatsApp plan and
	// messages left this month. WHATSAPP_ENFORCE_PLAN=off is the emergency kill
	// switch (sends are still counted). Default on.
	EnforceWhatsAppPlan bool

	// SchedulerEnabled runs the scheduled-message worker (pet shop reminders,
	// internal/scheduler). SCHEDULER_ENABLED=off is the kill switch. Default on —
	// it only ever sends for workspaces with a vertical, so it is inert otherwise.
	SchedulerEnabled bool

	// Owner push notifications (docs/plans/MOBILE_APP_PLAN.md §3.5). On by
	// default; dormant until the VAPID key pair + subject are set and parse
	// (internal/notify validates them; never logged). NOTIFY_ENABLED=off is the
	// kill switch.
	NotifyEnabled   bool
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string
}

// DefaultInboundConcurrency is the inbound-message concurrency cap when
// INBOUND_CONCURRENCY is unset. Sized for the Phase 1 target (~100 businesses)
// against a 10-connection DB pool and Gemini's paid-tier request rate.
const DefaultInboundConcurrency = 16

// Load reads configuration from the environment, applying defaults and
// validating that required values are present.
func Load() (Config, error) {
	c := Config{
		Port:         getenv("PORT", "8080"),
		VerifyToken:  os.Getenv("WHATSAPP_VERIFY_TOKEN"),
		AppSecret:    os.Getenv("WHATSAPP_APP_SECRET"),
		GraphToken:   os.Getenv("WHATSAPP_GRAPH_TOKEN"),
		MetaAppID:    os.Getenv("META_APP_ID"),
		MetaConfigID: os.Getenv("META_CONFIG_ID"),

		// Instagram (DEV-002). IG app id falls back to META_APP_ID; the IG app
		// secret falls back to WHATSAPP_APP_SECRET (same Meta app). The state
		// secret falls back to ENCRYPTION_KEY then CUSTOMER_SESSION_SECRET.
		IGAppID:         getenv("INSTAGRAM_APP_ID", os.Getenv("META_APP_ID")),
		IGAppSecret:     getenv("INSTAGRAM_APP_SECRET", os.Getenv("WHATSAPP_APP_SECRET")),
		IGConfigID:      os.Getenv("INSTAGRAM_CONFIG_ID"),
		IGVerifyToken:   os.Getenv("INSTAGRAM_VERIFY_TOKEN"),
		IGRedirectURI:   strings.TrimSpace(os.Getenv("INSTAGRAM_REDIRECT_URI")),
		IGStateSecret:   firstNonEmpty(os.Getenv("INSTAGRAM_STATE_SECRET"), os.Getenv("ENCRYPTION_KEY"), os.Getenv("CUSTOMER_SESSION_SECRET")),
		Provider:        LLMProvider(strings.ToLower(getenv("LLM_PROVIDER", string(ProviderGemini)))),
		GeminiKey:       os.Getenv("GEMINI_API_KEY"),
		GeminiModel:     getenv("GEMINI_MODEL", "gemini-2.5-flash"),
		OpenAIKey:       os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:     getenv("OPENAI_MODEL", "gpt-4o-mini"),
		WebsiteModel:    getenv("WEBSITE_LLM_MODEL", "gemini-2.5-flash"),
		IntelSmartModel: getenv("INTEL_SMART_MODEL", "gemini-2.5-pro"),
		WebsiteCritique: !strings.EqualFold(strings.TrimSpace(os.Getenv("WEBSITE_CRITIQUE")), "off"),
		BotsDir:         getenv("BOTS_DIR", "bots"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		LogsDatabaseURL: strings.TrimSpace(os.Getenv("LOGS_DATABASE_URL")),
		OnRender:        os.Getenv("RENDER") != "",
		SupabaseURL:     strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		AdminOrigin:     os.Getenv("ADMIN_CORS_ORIGIN"),

		SupabaseServiceKey:    os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		StorageBucket:         getenv("SUPABASE_STORAGE_BUCKET", "uploads"),
		CustomerSessionSecret: os.Getenv("CUSTOMER_SESSION_SECRET"),
		GooglePlacesKey:       os.Getenv("GOOGLE_PLACES_API_KEY"),
		// Trim whitespace — env values pasted into Render/dashboards often carry a
		// stray space/newline, which silently makes Razorpay auth fail (401).
		RazorpayKeyID:         strings.TrimSpace(os.Getenv("RAZORPAY_KEY_ID")),
		RazorpayKeySecret:     strings.TrimSpace(os.Getenv("RAZORPAY_KEY_SECRET")),
		RazorpayWebhookSecret: strings.TrimSpace(os.Getenv("RAZORPAY_WEBHOOK_SECRET")),
		MarketingRatePaise:    getenvInt("MARKETING_MSG_RATE_PAISE", 0), // ≤0 => server default
		AppBaseURL:            strings.TrimRight(getenv("APP_BASE_URL", DefaultAppBaseURL), "/"),
		PublicBaseURL:         strings.TrimRight(getenv("PUBLIC_BASE_URL", DefaultPublicBaseURL), "/"),
		DeliveryProvider:      getenv("DELIVERY_PROVIDER", "shiprocket"),
		InboundConcurrency:    getenvInt("INBOUND_CONCURRENCY", DefaultInboundConcurrency),
		EnforceWhatsAppPlan:   !strings.EqualFold(strings.TrimSpace(os.Getenv("WHATSAPP_ENFORCE_PLAN")), "off"),
		SchedulerEnabled:      !strings.EqualFold(strings.TrimSpace(os.Getenv("SCHEDULER_ENABLED")), "off"),
		NotifyEnabled:         !strings.EqualFold(strings.TrimSpace(os.Getenv("NOTIFY_ENABLED")), "off"),
		VAPIDPublicKey:        strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:       strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		VAPIDSubject:          strings.TrimSpace(os.Getenv("VAPID_SUBJECT")),
	}
	if c.InboundConcurrency <= 0 {
		c.InboundConcurrency = DefaultInboundConcurrency
	}
	if err := c.resolveAuthMode(); err != nil {
		return Config{}, err
	}
	if err := c.resolveLogsRoleFallback(); err != nil {
		return Config{}, err
	}
	if err := c.checkRenderProfile(); err != nil {
		return Config{}, err
	}

	var missing []string
	if c.VerifyToken == "" {
		missing = append(missing, "WHATSAPP_VERIFY_TOKEN")
	}
	if c.GraphToken == "" {
		missing = append(missing, "WHATSAPP_GRAPH_TOKEN")
	}

	switch c.Provider {
	case ProviderGemini:
		if c.GeminiKey == "" {
			missing = append(missing, "GEMINI_API_KEY")
		}
	case ProviderOpenAI:
		if c.OpenAIKey == "" {
			missing = append(missing, "OPENAI_API_KEY")
		}
	default:
		return Config{}, fmt.Errorf("invalid LLM_PROVIDER %q (use %q or %q)", c.Provider, ProviderGemini, ProviderOpenAI)
	}

	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required env vars: %v", missing)
	}
	return c, nil
}

// AuthDisabledValue is the only AUTH_DISABLED value that opts out of API auth.
const AuthDisabledValue = "dev"

// resolveAuthMode fails closed: with no SUPABASE_URL the server would serve
// every /api and /api/admin route unauthenticated, so that needs the explicit
// AUTH_DISABLED=dev opt-in, which is itself refused on Render.
func (c *Config) resolveAuthMode() error {
	optIn := strings.TrimSpace(os.Getenv("AUTH_DISABLED"))
	if c.SupabaseURL != "" {
		return nil // auth on; AUTH_DISABLED is ignored
	}
	if optIn != AuthDisabledValue {
		return fmt.Errorf("SUPABASE_URL is not set: refusing to start with the management API unauthenticated " +
			"(set SUPABASE_URL, or AUTH_DISABLED=dev for local development only)")
	}
	if os.Getenv("RENDER") != "" {
		return fmt.Errorf("AUTH_DISABLED=dev is not allowed on Render: set SUPABASE_URL")
	}
	c.AuthDisabled = true
	return nil
}

// LogsRoleFallbackValue is the only LOGS_ROLE_FALLBACK value that turns the
// Ask-AI SET ROLE fallback on.
const LogsRoleFallbackValue = "dev"

// resolveLogsRoleFallback reads the LOGS_ROLE_FALLBACK=dev opt-in; any other
// non-empty value, or the opt-in on Render, refuses to boot.
func (c *Config) resolveLogsRoleFallback() error {
	v := strings.TrimSpace(os.Getenv("LOGS_ROLE_FALLBACK"))
	switch {
	case v == "":
		return nil
	case v != LogsRoleFallbackValue:
		return fmt.Errorf("LOGS_ROLE_FALLBACK must be %q or unset", LogsRoleFallbackValue)
	case os.Getenv("RENDER") != "":
		return fmt.Errorf("LOGS_ROLE_FALLBACK=dev is not allowed on Render: set LOGS_DATABASE_URL")
	}
	c.LogsRoleFallback = true
	return nil
}

// checkRenderProfile holds the production (Render) boot profile. Without
// WHATSAPP_APP_SECRET no webhook signature verifies, so the server refuses to
// start. An empty ADMIN_CORS_ORIGIN means "Access-Control-Allow-Origin: *": logged
// as an ERROR, not refused, because production answered "*" on 2026-12-11, so a
// refusal would stop the live deploy until the variable is set on Render.
func (c *Config) checkRenderProfile() error {
	if os.Getenv("RENDER") == "" {
		return nil // local development keeps its defaults
	}
	if strings.TrimSpace(c.AppSecret) == "" {
		return fmt.Errorf("WHATSAPP_APP_SECRET is not set: refusing to start on Render without webhook signature verification")
	}
	if strings.TrimSpace(c.AdminOrigin) == "" {
		slog.Error("ADMIN_CORS_ORIGIN is not set on Render: the API answers Access-Control-Allow-Origin * " +
			"(set it to the CRM origin, e.g. https://app.smartseller.in)")
	}
	return nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// getenvInt reads an integer env var, returning def when unset or unparseable
// (never panics — a bad value degrades to the default rather than crashing boot).
func getenvInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// firstNonEmpty returns the first non-empty value, or "".
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// InstagramEnabled reports whether the Instagram pillar is configured. When false
// the connect endpoints + the IG webhook short-circuit to disabled (the whole
// feature is inert), exactly like Embedded Signup. Requires the app id, app secret
// (for signature + token exchange), redirect URI, and the webhook verify token.
func (c Config) InstagramEnabled() bool {
	return c.IGAppID != "" && c.IGAppSecret != "" && c.IGRedirectURI != "" && c.IGVerifyToken != ""
}
