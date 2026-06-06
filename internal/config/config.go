// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
)

// LLMProvider selects which model vendor generates replies.
type LLMProvider string

const (
	ProviderGemini LLMProvider = "gemini" // free tier available — default
	ProviderOpenAI LLMProvider = "openai" // paid only
)

// Config holds all process-level settings. In Phase 0 the WhatsApp token is a
// single test-number token; in Phase 1 tokens move per-number into the DB.
type Config struct {
	Port string

	// WhatsApp Cloud API
	VerifyToken string // arbitrary string we set in the Meta webhook config
	AppSecret   string // Meta app secret, used to verify X-Hub-Signature-256
	GraphToken  string // access token used to call the Graph API (send messages)

	// LLM
	Provider    LLMProvider
	GeminiKey   string
	GeminiModel string
	OpenAIKey   string
	OpenAIModel string

	// Where per-bot config folders live (file-based config / import source).
	BotsDir string

	// DatabaseURL, when set, switches storage to Postgres (Supabase). Empty =>
	// file-backed storage under BotsDir.
	DatabaseURL string

	// SupabaseURL (e.g. https://<ref>.supabase.co), when set, requires a valid
	// Supabase Auth JWT on the management API (/api/*), verified against the
	// project's JWKS (asymmetric ES256). Empty => API is open (dev; warns).
	SupabaseURL string

	// AdminOrigin is the CORS origin allowed to call the management API
	// (the config UI). Empty means allow any origin ("*") — fine for local dev.
	AdminOrigin string

	// AdminEmails is a comma-separated list of Supabase user emails that have
	// platform-admin access (see /api/admin/* routes). Empty = no admin access.
	AdminEmails []string

	// SupabaseServiceKey is the service_role key from Supabase → Project Settings
	// → API. Required to list/update users from the platform admin panel.
	SupabaseServiceKey string
}

// Load reads configuration from the environment, applying defaults and
// validating that required values are present.
func Load() (Config, error) {
	c := Config{
		Port:        getenv("PORT", "8080"),
		VerifyToken: os.Getenv("WHATSAPP_VERIFY_TOKEN"),
		AppSecret:   os.Getenv("WHATSAPP_APP_SECRET"),
		GraphToken:  os.Getenv("WHATSAPP_GRAPH_TOKEN"),
		Provider:    LLMProvider(strings.ToLower(getenv("LLM_PROVIDER", string(ProviderGemini)))),
		GeminiKey:   os.Getenv("GEMINI_API_KEY"),
		GeminiModel: getenv("GEMINI_MODEL", "gemini-2.5-flash"),
		OpenAIKey:   os.Getenv("OPENAI_API_KEY"),
		OpenAIModel: getenv("OPENAI_MODEL", "gpt-4o-mini"),
		BotsDir:     getenv("BOTS_DIR", "bots"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		SupabaseURL:        strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		AdminOrigin:        os.Getenv("ADMIN_CORS_ORIGIN"),
		SupabaseServiceKey: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
	}
	if raw := os.Getenv("ADMIN_EMAILS"); raw != "" {
		for _, e := range strings.Split(raw, ",") {
			if e = strings.TrimSpace(strings.ToLower(e)); e != "" {
				c.AdminEmails = append(c.AdminEmails, e)
			}
		}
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

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
