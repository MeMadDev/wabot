// Package storage handles owner image uploads (product photos, section images) to
// Supabase Storage. It's a small infra adapter behind an interface so the rest of
// the app never imports an SDK — mirroring the llm.Provider / payment.Provider
// instinct. When not configured, Disabled is returned and the upload endpoint
// reports "not configured" (graceful degradation, no crash).
package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

// Uploader stores image bytes under a workspace-scoped path and returns a public
// URL. Implementations: Supabase (prod) and Disabled (not configured).
type Uploader interface {
	Enabled() bool
	Upload(ctx context.Context, workspaceID, filename, contentType string, data []byte) (string, error)
}

// Disabled is the no-op uploader used when storage isn't configured.
type Disabled struct{}

func (Disabled) Enabled() bool { return false }
func (Disabled) Upload(context.Context, string, string, string, []byte) (string, error) {
	return "", fmt.Errorf("image uploads are not configured")
}

// Supabase uploads to a Supabase Storage bucket via its REST API using the
// service-role key (server-only — never sent to the client). The bucket must be
// public-read so the storefront can render the returned URLs (or we'd issue signed
// URLs — a later option).
type Supabase struct {
	baseURL    string // https://<ref>.supabase.co
	bucket     string
	serviceKey string
	client     *http.Client
}

// NewSupabase returns a Supabase uploader, or Disabled if base URL / service key
// are missing (so misconfiguration degrades gracefully instead of crashing boot).
func NewSupabase(baseURL, bucket, serviceKey string) Uploader {
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" || serviceKey == "" {
		return Disabled{}
	}
	if bucket == "" {
		bucket = "uploads"
	}
	return &Supabase{baseURL: baseURL, bucket: bucket, serviceKey: serviceKey, client: &http.Client{Timeout: 30 * time.Second}}
}

func (s *Supabase) Enabled() bool { return true }

// Upload stores data at <workspaceID>/<random>.<ext> (workspace-scoped path → one
// store's media can't collide with or address another's) and returns the public URL.
func (s *Supabase) Upload(ctx context.Context, workspaceID, filename, contentType string, data []byte) (string, error) {
	ext := strings.ToLower(path.Ext(filename))
	if ext == "" || len(ext) > 5 {
		ext = extFromType(contentType)
	}
	name, err := randName()
	if err != nil {
		return "", err
	}
	// workspaceID is server-derived (from the JWT) — safe path segment.
	objPath := fmt.Sprintf("%s/%s%s", workspaceID, name, ext)
	putURL := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.baseURL, s.bucket, objPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, putURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "true")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("supabase storage upload failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", s.baseURL, s.bucket, objPath), nil
}

func randName() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func extFromType(ct string) string {
	switch ct {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "application/pdf":
		return ".pdf"
	default:
		return ".jpg"
	}
}
