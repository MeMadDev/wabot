package config

import (
	"strings"
	"testing"
)

func TestRenderRefusesWithoutAppSecret(t *testing.T) {
	setValidEnv(t)
	t.Setenv("RENDER", "true")
	t.Setenv("ADMIN_CORS_ORIGIN", "https://app.smartseller.in")
	t.Setenv("WHATSAPP_APP_SECRET", "")
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "WHATSAPP_APP_SECRET") {
		t.Fatalf("err = %v, want a WHATSAPP_APP_SECRET refusal", err)
	}
}

func TestRenderBootsWithSecretAndWithoutCORS(t *testing.T) {
	setValidEnv(t)
	t.Setenv("RENDER", "true")
	// An empty ADMIN_CORS_ORIGIN is an ERROR log on Render, not a refusal.
	if _, err := Load(); err != nil {
		t.Fatalf("Load on Render with the secret: %v", err)
	}
}

func TestLocalBootsWithoutAppSecret(t *testing.T) {
	setValidEnv(t)
	t.Setenv("WHATSAPP_APP_SECRET", "")
	if _, err := Load(); err != nil {
		t.Fatalf("local dev must still boot without the secret: %v", err)
	}
}
