package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Gemini implements Provider against Google's Generative Language API
// (generateContent). It uses the free-tier-eligible models such as
// gemini-2.5-flash. We call REST directly to keep dependencies minimal.
type Gemini struct {
	apiKey string
	model  string
	http   *http.Client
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
	Text string `json:"text"`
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

	buf, err := json.Marshal(reqBody)
	if err != nil {
		return "", 0, err
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", g.model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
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
