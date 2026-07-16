package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/memaddev/wabot/internal/obs"
)

// TestGeminiMediaRequestWire asserts the media call puts the instruction text
// first and each blob as an inline_data part carrying the correct base64 + mime —
// the exact wire shape Gemini expects (asserted offline against a stub server).
func TestGeminiMediaRequestWire(t *testing.T) {
	imgBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a}
	pdfBytes := []byte("%PDF-1.7 fake")

	var got geminiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("bad request json: %v", err)
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"items\":[]}"}]}}],"usageMetadata":{"totalTokenCount":123}}`))
	}))
	defer srv.Close()

	g := NewGemini("k", "gemini-2.5-flash")
	g.baseURL = srv.URL

	out, tokens, err := g.GenerateJSONFromMedia(context.Background(), "extract", []Blob{
		{MIME: "image/png", Bytes: imgBytes},
		{MIME: "application/pdf", Bytes: pdfBytes},
	}, "instruction")
	if err != nil {
		t.Fatalf("GenerateJSONFromMedia: %v", err)
	}
	if out != `{"items":[]}` {
		t.Errorf("out = %q", out)
	}
	if tokens != 123 {
		t.Errorf("tokens = %d, want 123 (token accounting must flow)", tokens)
	}

	// One user content; instruction text FIRST, then the two inline blobs.
	if len(got.Contents) != 1 {
		t.Fatalf("want 1 content, got %d", len(got.Contents))
	}
	parts := got.Contents[0].Parts
	if len(parts) != 3 {
		t.Fatalf("want 3 parts (text + 2 blobs), got %d", len(parts))
	}
	if parts[0].Text != "instruction" || parts[0].InlineData != nil {
		t.Errorf("part[0] should be the instruction text, got %+v", parts[0])
	}
	// Blob parts must have NO text field and carry base64 of the raw bytes.
	wantPNG := base64.StdEncoding.EncodeToString(imgBytes)
	if parts[1].Text != "" || parts[1].InlineData == nil ||
		parts[1].InlineData.MimeType != "image/png" || parts[1].InlineData.Data != wantPNG {
		t.Errorf("part[1] png inline_data wrong: %+v", parts[1])
	}
	wantPDF := base64.StdEncoding.EncodeToString(pdfBytes)
	if parts[2].InlineData == nil || parts[2].InlineData.MimeType != "application/pdf" ||
		parts[2].InlineData.Data != wantPDF {
		t.Errorf("part[2] pdf inline_data wrong: %+v", parts[2])
	}
	// JSON mode + bounded output must be requested.
	if got.GenerationConfig == nil || got.GenerationConfig.ResponseMIMEType != "application/json" {
		t.Errorf("want responseMimeType application/json, got %+v", got.GenerationConfig)
	}
	if got.GenerationConfig.MaxOutputTokens != visionMaxOutputTokens {
		t.Errorf("want bounded MaxOutputTokens %d, got %d", visionMaxOutputTokens, got.GenerationConfig.MaxOutputTokens)
	}
	// System instruction carried the prompt.
	if got.SystemInstruction == nil || len(got.SystemInstruction.Parts) != 1 || got.SystemInstruction.Parts[0].Text != "extract" {
		t.Errorf("system instruction wrong: %+v", got.SystemInstruction)
	}
}

// TestGeminiTextRequestWire pins the TEXT wire format the live reply path
// depends on — asserted through the same offline stub. In particular: the
// `Text ,omitempty` change must not drop non-empty history text, and
// maxOutputTokens must NOT appear on text calls (only the media path bounds it).
func TestGeminiTextRequestWire(t *testing.T) {
	var got geminiRequest
	var rawBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ = io.ReadAll(r.Body)
		if err := json.Unmarshal(rawBody, &got); err != nil {
			t.Errorf("bad request json: %v", err)
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"totalTokenCount":9}}`))
	}))
	defer srv.Close()

	g := NewGemini("k", "gemini-2.5-flash")
	g.baseURL = srv.URL

	history := []Message{
		{Role: RoleUser, Text: "hi"},
		{Role: RoleAssistant, Text: "hello!"},
	}
	if _, _, err := g.GenerateJSON(context.Background(), "sys", history, "latest"); err != nil {
		t.Fatalf("GenerateJSON: %v", err)
	}

	gc := got.GenerationConfig
	if gc == nil {
		t.Fatal("generationConfig missing")
	}
	// (a) flash disables thinking (budget 0 must serialize on the wire).
	if gc.ThinkingConfig == nil || gc.ThinkingConfig.ThinkingBudget != 0 {
		t.Errorf("flash must send thinkingBudget 0, got %+v", gc.ThinkingConfig)
	}
	if !bytes.Contains(rawBody, []byte(`"thinkingBudget":0`)) {
		t.Errorf("thinkingBudget:0 not on the wire: %s", rawBody)
	}
	// (b) anti-hallucination temperature.
	if gc.Temperature == nil || *gc.Temperature != 0.4 {
		t.Errorf("temperature = %v, want 0.4", gc.Temperature)
	}
	// (c) JSON mode requested.
	if gc.ResponseMIMEType != "application/json" {
		t.Errorf("responseMimeType = %q, want application/json", gc.ResponseMIMEType)
	}
	// (d) NO output bound on text calls — the live reply path must stay unbounded.
	if bytes.Contains(rawBody, []byte("maxOutputTokens")) {
		t.Errorf("maxOutputTokens must not serialize on text calls: %s", rawBody)
	}
	// (e) history parts carry non-empty text (pins the Text ,omitempty change).
	if len(got.Contents) != 3 {
		t.Fatalf("want 3 contents (2 history + latest), got %d", len(got.Contents))
	}
	wantTexts := []string{"hi", "hello!", "latest"}
	wantRoles := []string{"user", "model", "user"}
	for i, c := range got.Contents {
		if len(c.Parts) != 1 || c.Parts[0].Text != wantTexts[i] || c.Parts[0].InlineData != nil {
			t.Errorf("content[%d] parts wrong: %+v", i, c.Parts)
		}
		if c.Role != wantRoles[i] {
			t.Errorf("content[%d] role = %q, want %q", i, c.Role, wantRoles[i])
		}
	}

	// Non-JSON mode must NOT request a response MIME type.
	got = geminiRequest{}
	if _, _, err := g.Generate(context.Background(), "sys", nil, "plain"); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if got.GenerationConfig == nil || got.GenerationConfig.ResponseMIMEType != "" {
		t.Errorf("plain Generate must not set responseMimeType: %+v", got.GenerationConfig)
	}
}

// fakeSink records AI logs for the logging-wrapper tests.
type fakeSink struct{ logs []obs.AICallLog }

func (f *fakeSink) WriteAI(l obs.AICallLog) { f.logs = append(f.logs, l) }

// fakeTextProvider satisfies Provider but NOT VisionProvider.
type fakeTextProvider struct{}

func (fakeTextProvider) Generate(context.Context, string, []Message, string) (string, int, error) {
	return "", 0, nil
}
func (fakeTextProvider) GenerateJSON(context.Context, string, []Message, string) (string, int, error) {
	return "", 0, nil
}

// fakeVisionProvider satisfies both Provider and VisionProvider.
type fakeVisionProvider struct {
	fakeTextProvider
	gotMedia []Blob
}

func (f *fakeVisionProvider) GenerateJSONFromMedia(_ context.Context, _ string, media []Blob, _ string) (string, int, error) {
	f.gotMedia = media
	return `{"items":[]}`, 77, nil
}

// TestLoggingWrapperConditionalVision proves the wrapper only satisfies
// VisionProvider when its inner does, and that vision tokens are logged.
func TestLoggingWrapperConditionalVision(t *testing.T) {
	sink := &fakeSink{}

	// Non-vision inner → the wrapper must NOT satisfy VisionProvider (clean 501).
	textWrapped := NewLogging(fakeTextProvider{}, sink, "openai", "gpt", 1)
	if _, ok := textWrapped.(VisionProvider); ok {
		t.Fatal("logging wrapper over a non-vision provider must not satisfy VisionProvider")
	}

	// Vision inner → the wrapper must satisfy VisionProvider and log tokens.
	fv := &fakeVisionProvider{}
	visionWrapped := NewLogging(fv, sink, "gemini", "flash", 2)
	vp, ok := visionWrapped.(VisionProvider)
	if !ok {
		t.Fatal("logging wrapper over a vision provider must satisfy VisionProvider")
	}
	_, tokens, err := vp.GenerateJSONFromMedia(context.Background(), "sys", []Blob{{MIME: "image/png", Bytes: []byte("x")}}, "msg")
	if err != nil || tokens != 77 {
		t.Fatalf("forwarded call: tokens=%d err=%v", tokens, err)
	}
	if len(fv.gotMedia) != 1 {
		t.Fatalf("media not forwarded to inner: %+v", fv.gotMedia)
	}
	if len(sink.logs) != 1 || sink.logs[0].TotalTokens != 77 || !sink.logs[0].Success {
		t.Fatalf("vision cost not logged through the wrapper: %+v", sink.logs)
	}
}
