package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/obs"
)

// defaultGeminiBase is the Generative Language API base (overridable in tests via
// the unexported baseURL field so the wire format can be asserted offline).
const defaultGeminiBase = "https://generativelanguage.googleapis.com/v1beta/models"

// visionMaxOutputTokens bounds a media-extraction response so a malformed model
// can't stream unbounded prose (founder token-frugality directive). Generous
// enough for the ~200-item catalogue cap of strict-JSON rows; a truncation just
// fails the JSON parse, which the scan caller retries once then fails cleanly
// (internal/importer extractScanItems). FLASH-ONLY constraint: on Pro models,
// THINKING tokens count against maxOutputTokens, so this bound would silently
// truncate output after paying for the media upload — do not call
// GenerateJSONFromMedia on a Pro instance without revisiting it.
const visionMaxOutputTokens = 16384

// Gemini implements Provider against Google's Generative Language API
// (generateContent). It uses the free-tier-eligible models such as
// gemini-2.5-flash. We call REST directly to keep dependencies minimal.
type Gemini struct {
	apiKey  string
	model   string
	baseURL string // "" => defaultGeminiBase; overridden in tests
	http    *http.Client
}

// NewGemini builds a Gemini provider. model defaults to gemini-2.5-flash.
func NewGemini(apiKey, model string) *Gemini {
	if model == "" {
		model = "gemini-2.5-flash"
	}
	return &Gemini{
		apiKey: apiKey,
		model:  model,
		// 90s upper bound: flash replies return in seconds; Pro (website builder) may
		// take longer because it thinks (see thinkingConfigFor).
		http: &http.Client{Timeout: 90 * time.Second},
	}
}

// thinkingConfigFor decides the model's "thinking" setting. Flash models support
// DISABLING thinking (budget 0) — we do that on the high-volume reply path for
// speed/cost. Pro REQUIRES thinking (the API rejects budget 0: "this model only
// works in thinking mode"), so we omit the config and let it use dynamic thinking.
func thinkingConfigFor(model string) *geminiThinking {
	if strings.Contains(strings.ToLower(model), "flash") {
		return &geminiThinking{ThinkingBudget: 0}
	}
	return nil
}

type geminiPart struct {
	Text       string        `json:"text,omitempty"`
	InlineData *geminiInline `json:"inline_data,omitempty"`
}

// geminiInline carries one base64 media attachment (image or PDF).
type geminiInline struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"` // standard base64 of the raw bytes
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"` // "user" or "model"
	Parts []geminiPart `json:"parts"`
}

type geminiThinking struct {
	ThinkingBudget int `json:"thinkingBudget"`
}

type geminiGenConfig struct {
	ResponseMIMEType string          `json:"responseMimeType,omitempty"`
	Temperature      *float64        `json:"temperature,omitempty"`
	ThinkingConfig   *geminiThinking `json:"thinkingConfig,omitempty"`
	MaxOutputTokens  int             `json:"maxOutputTokens,omitempty"`
}

// low temperature keeps replies factual/consistent (anti-hallucination).
func lowTemp() *float64 { t := 0.4; return &t }

type geminiRequest struct {
	SystemInstruction *geminiContent   `json:"system_instruction,omitempty"`
	Contents          []geminiContent  `json:"contents"`
	GenerationConfig  *geminiGenConfig `json:"generationConfig,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content geminiContent `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		TotalTokenCount int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Generate returns free-form text + tokens used.
func (g *Gemini) Generate(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	return g.generate(ctx, systemPrompt, history, userMessage, false)
}

// GenerateJSON constrains the response to JSON via responseMimeType.
func (g *Gemini) GenerateJSON(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	return g.generate(ctx, systemPrompt, history, userMessage, true)
}

func (g *Gemini) generate(ctx context.Context, systemPrompt string, history []Message, userMessage string, jsonMode bool) (string, int, error) {
	contents := make([]geminiContent, 0, len(history)+1)
	for _, m := range history {
		contents = append(contents, geminiContent{
			Role:  geminiRole(m.Role),
			Parts: []geminiPart{{Text: m.Text}},
		})
	}
	contents = append(contents, geminiContent{Role: "user", Parts: []geminiPart{{Text: userMessage}}})

	reqBody := geminiRequest{Contents: contents}
	if systemPrompt != "" {
		reqBody.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: systemPrompt}}}
	}
	// Thinking is disabled for flash (structured tasks, speed/cost) but left on
	// (dynamic) for Pro, which requires it — see thinkingConfigFor.
	reqBody.GenerationConfig = &geminiGenConfig{
		Temperature:    lowTemp(),
		ThinkingConfig: thinkingConfigFor(g.model),
	}
	if jsonMode {
		reqBody.GenerationConfig.ResponseMIMEType = "application/json"
	}
	return g.do(ctx, reqBody)
}

// GenerateJSONFromMedia implements VisionProvider: ONE request carrying the
// instruction plus every inline blob (batched — never one call per file), in
// JSON mode, with a bounded output. Media is base64-encoded on the wire. The
// request/response bodies (base64 photos + extracted prices) are EXEMPTED from
// the obs body-capture RoundTripper via WithoutBodyCapture, so the raw upload
// is never persisted to outbound_logs.
func (g *Gemini) GenerateJSONFromMedia(ctx context.Context, systemPrompt string, media []Blob, userMessage string) (string, int, error) {
	ctx = obs.WithoutBodyCapture(ctx)
	parts := make([]geminiPart, 0, len(media)+1)
	if userMessage != "" {
		parts = append(parts, geminiPart{Text: userMessage})
	}
	for _, m := range media {
		parts = append(parts, geminiPart{InlineData: &geminiInline{
			MimeType: m.MIME,
			Data:     base64.StdEncoding.EncodeToString(m.Bytes),
		}})
	}
	reqBody := geminiRequest{Contents: []geminiContent{{Role: "user", Parts: parts}}}
	if systemPrompt != "" {
		reqBody.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: systemPrompt}}}
	}
	reqBody.GenerationConfig = &geminiGenConfig{
		ResponseMIMEType: "application/json",
		Temperature:      lowTemp(),
		ThinkingConfig:   thinkingConfigFor(g.model),
		MaxOutputTokens:  visionMaxOutputTokens,
	}
	return g.do(ctx, reqBody)
}

func (g *Gemini) endpoint() string {
	base := g.baseURL
	if base == "" {
		base = defaultGeminiBase
	}
	return fmt.Sprintf("%s/%s:generateContent", base, g.model)
}

// do marshals, POSTs, and decodes one generateContent request — the shared wire
// plumbing + token accounting for both the text and media entry points.
func (g *Gemini) do(ctx context.Context, reqBody geminiRequest) (string, int, error) {
	buf, err := json.Marshal(reqBody)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint(), bytes.NewReader(buf))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.http.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	var out geminiResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", 0, fmt.Errorf("decode gemini response (status %d): %w", resp.StatusCode, err)
	}
	if out.Error != nil {
		return "", 0, fmt.Errorf("gemini error: %s", out.Error.Message)
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return "", 0, fmt.Errorf("gemini returned no content (status %d)", resp.StatusCode)
	}

	var sb []byte
	for _, p := range out.Candidates[0].Content.Parts {
		sb = append(sb, p.Text...)
	}
	return string(sb), out.UsageMetadata.TotalTokenCount, nil
}

func geminiRole(r Role) string {
	if r == RoleAssistant {
		return "model"
	}
	return "user"
}
