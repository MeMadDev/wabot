package config

import (
	"strings"
	"testing"
)

// setValidEnv sets the minimum environment for a successful gemini Load() and
// clears the optional/overridable vars so we can assert the documented defaults
// regardless of the host environment.
func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("WHATSAPP_VERIFY_TOKEN", "verify")
	t.Setenv("WHATSAPP_GRAPH_TOKEN", "graph")
	t.Setenv("WHATSAPP_APP_SECRET", "secret")
	t.Setenv("LLM_PROVIDER", "gemini")
	t.Setenv("GEMINI_API_KEY", "gkey")
	t.Setenv("SUPABASE_URL", "https://ref.supabase.co")
	for _, k := range []string{
		"PORT", "GEMINI_MODEL", "OPENAI_MODEL", "OPENAI_API_KEY",
		"WEBSITE_LLM_MODEL", "INTEL_SMART_MODEL",
		"BOTS_DIR", "DATABASE_URL", "ADMIN_CORS_ORIGIN", "AUTH_DISABLED", "RENDER", "LOGS_ROLE_FALLBACK",
		"META_APP_ID", "INSTAGRAM_APP_ID", "INSTAGRAM_APP_SECRET",
		"INSTAGRAM_CONFIG_ID", "INSTAGRAM_VERIFY_TOKEN", "INSTAGRAM_REDIRECT_URI",
		"INSTAGRAM_STATE_SECRET", "ENCRYPTION_KEY", "CUSTOMER_SESSION_SECRET",
	} {
		t.Setenv(k, "")
	}
}

func TestInstagramGating(t *testing.T) {
	t.Run("disabled with no IG env", func(t *testing.T) {
		setValidEnv(t)
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.InstagramEnabled() {
			t.Error("InstagramEnabled() should be false with no IG env")
		}
	})

	t.Run("enabled when all required IG env present", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("INSTAGRAM_APP_ID", "ig-app")
		t.Setenv("INSTAGRAM_APP_SECRET", "ig-secret")
		t.Setenv("INSTAGRAM_REDIRECT_URI", "https://api.example.com/instagram/callback")
		t.Setenv("INSTAGRAM_VERIFY_TOKEN", "vtok")
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if !c.InstagramEnabled() {
			t.Error("InstagramEnabled() should be true with full IG env")
		}
	})

	t.Run("app id + secret fall back to Meta/WhatsApp app", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("META_APP_ID", "shared-app")         // IG app id falls back to this
		t.Setenv("WHATSAPP_APP_SECRET", "shared-sec") // IG secret falls back to this
		t.Setenv("INSTAGRAM_REDIRECT_URI", "https://api.example.com/instagram/callback")
		t.Setenv("INSTAGRAM_VERIFY_TOKEN", "vtok")
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.IGAppID != "shared-app" {
			t.Errorf("IGAppID = %q, want fallback to META_APP_ID", c.IGAppID)
		}
		if c.IGAppSecret != "shared-sec" {
			t.Errorf("IGAppSecret = %q, want fallback to WHATSAPP_APP_SECRET", c.IGAppSecret)
		}
		if !c.InstagramEnabled() {
			t.Error("InstagramEnabled() should be true via fallbacks")
		}
	})

	t.Run("state secret falls back to ENCRYPTION_KEY", func(t *testing.T) {
		setValidEnv(t)
		t.Setenv("ENCRYPTION_KEY", "enc-key-value")
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.IGStateSecret != "enc-key-value" {
			t.Errorf("IGStateSecret = %q, want fallback to ENCRYPTION_KEY", c.IGStateSecret)
		}
	})
}

func TestLoadDefaults(t *testing.T) {
	setValidEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if c.Port != "8080" {
		t.Errorf("Port = %q, want 8080", c.Port)
	}
	if c.Provider != ProviderGemini {
		t.Errorf("Provider = %q, want %q", c.Provider, ProviderGemini)
	}
	if c.GeminiModel != "gemini-2.5-flash" {
		t.Errorf("GeminiModel = %q, want gemini-2.5-flash", c.GeminiModel)
	}
	if c.WebsiteModel != "gemini-2.5-flash" {
		t.Errorf("WebsiteModel = %q, want gemini-2.5-flash", c.WebsiteModel)
	}
	// The Brain's smart tier defaults to Pro (BRAIN_V2_PLAN founder decision 2),
	// independent of the website builder's model.
	if c.IntelSmartModel != "gemini-2.5-pro" {
		t.Errorf("IntelSmartModel = %q, want gemini-2.5-pro", c.IntelSmartModel)
	}
	if c.OpenAIModel != "gpt-4o-mini" {
		t.Errorf("OpenAIModel = %q, want gpt-4o-mini", c.OpenAIModel)
	}
	if c.BotsDir != "bots" {
		t.Errorf("BotsDir = %q, want bots", c.BotsDir)
	}
}

func TestLoadPortOverride(t *testing.T) {
	setValidEnv(t)
	t.Setenv("PORT", "9090")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if c.Port != "9090" {
		t.Errorf("Port = %q, want 9090", c.Port)
	}
}

func TestLoadMissingRequired(t *testing.T) {
	setValidEnv(t)
	t.Setenv("WHATSAPP_VERIFY_TOKEN", "")
	t.Setenv("WHATSAPP_GRAPH_TOKEN", "")
	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing required vars, got nil")
	}
	if !strings.Contains(err.Error(), "WHATSAPP_VERIFY_TOKEN") ||
		!strings.Contains(err.Error(), "WHATSAPP_GRAPH_TOKEN") {
		t.Errorf("error %q should name both missing vars", err)
	}
}

func TestLoadInvalidProvider(t *testing.T) {
	setValidEnv(t)
	t.Setenv("LLM_PROVIDER", "llama")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "invalid LLM_PROVIDER") {
		t.Fatalf("expected invalid provider error, got %v", err)
	}
}

func TestLoadProviderCaseInsensitive(t *testing.T) {
	setValidEnv(t)
	t.Setenv("LLM_PROVIDER", "GEMINI")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if c.Provider != ProviderGemini {
		t.Errorf("Provider = %q, want gemini (case-insensitive)", c.Provider)
	}
}

func TestLoadOpenAI(t *testing.T) {
	setValidEnv(t)
	t.Setenv("LLM_PROVIDER", "openai")
	t.Setenv("GEMINI_API_KEY", "") // not required when provider is openai
	t.Setenv("OPENAI_API_KEY", "okey")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if c.Provider != ProviderOpenAI {
		t.Errorf("Provider = %q, want openai", c.Provider)
	}
}

func TestLoadOpenAIMissingKey(t *testing.T) {
	setValidEnv(t)
	t.Setenv("LLM_PROVIDER", "openai")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("expected missing OPENAI_API_KEY error, got %v", err)
	}
}

func TestLoadSupabaseURLTrailingSlashTrimmed(t *testing.T) {
	setValidEnv(t)
	t.Setenv("SUPABASE_URL", "https://ref.supabase.co/")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if c.SupabaseURL != "https://ref.supabase.co" {
		t.Errorf("SupabaseURL = %q, want trailing slash trimmed", c.SupabaseURL)
	}
}

func TestLoadAuthFailsClosed(t *testing.T) {
	cases := []struct {
		name, supabase, optIn, render string
		wantErr, wantDisabled         bool
	}{
		{"supabase set", "https://ref.supabase.co", "", "", false, false},
		{"supabase set ignores opt-in", "https://ref.supabase.co", "dev", "", false, false},
		{"no supabase, no opt-in", "", "", "", true, false},
		{"no supabase, wrong opt-in value", "", "true", "", true, false},
		{"no supabase, dev opt-in", "", "dev", "", false, true},
		{"no supabase, dev opt-in on render", "", "dev", "true", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv("SUPABASE_URL", tc.supabase)
			t.Setenv("AUTH_DISABLED", tc.optIn)
			t.Setenv("RENDER", tc.render)
			c, err := Load()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tc.wantErr)
			}
			if c.AuthDisabled != tc.wantDisabled {
				t.Errorf("AuthDisabled = %v, want %v", c.AuthDisabled, tc.wantDisabled)
			}
		})
	}
}

// The Ask-AI SET ROLE fallback needs LOGS_ROLE_FALLBACK=dev and is refused on Render.
func TestLogsRoleFallbackOptIn(t *testing.T) {
	for _, tc := range []struct {
		name, value, render string
		wantErr, wantOn     bool
	}{
		{"unset", "", "", false, false},
		{"unset on render", "", "true", false, false},
		{"dev", "dev", "", false, true},
		{"other value", "true", "", true, false},
		{"dev on render", "dev", "true", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setValidEnv(t)
			if tc.render != "" {
				t.Setenv("ADMIN_CORS_ORIGIN", "https://app.example")
			}
			t.Setenv("LOGS_ROLE_FALLBACK", tc.value)
			t.Setenv("RENDER", tc.render)
			c, err := Load()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tc.wantErr)
			}
			if c.LogsRoleFallback != tc.wantOn {
				t.Errorf("LogsRoleFallback = %v, want %v", c.LogsRoleFallback, tc.wantOn)
			}
		})
	}
}

func TestInboundConcurrency(t *testing.T) {
	cases := []struct {
		env  string
		want int
	}{
		{"", DefaultInboundConcurrency},
		{"32", 32},
		{"0", DefaultInboundConcurrency},  // ≤0 is not "unbounded" — fall back
		{"-5", DefaultInboundConcurrency}, // ditto
		{"lots", DefaultInboundConcurrency},
	}
	for _, c := range cases {
		setValidEnv(t)
		t.Setenv("INBOUND_CONCURRENCY", c.env)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.InboundConcurrency != c.want {
			t.Errorf("INBOUND_CONCURRENCY=%q → %d, want %d", c.env, cfg.InboundConcurrency, c.want)
		}
	}
}
