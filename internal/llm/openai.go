package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const openAIChatURL = "https://api.openai.com/v1/chat/completions"

// OpenAI implements Provider against the Chat Completions REST API. We call the
// REST endpoint directly (no SDK) to keep dependencies minimal and the wire
// format explicit.
type OpenAI struct {
	apiKey string
	model  string
	url    string // "" => openAIChatURL; overridden in tests
	http   *http.Client
}

// NewOpenAI builds an OpenAI provider. model defaults to gpt-4o-mini if empty.
func NewOpenAI(apiKey, model string) *OpenAI {
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &OpenAI{
		apiKey: apiKey,
		model:  model,
		http:   &http.Client{Timeout: 30 * time.Second},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"` // "json_object" for JSON mode
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"` // a string such as "insufficient_quota", or null
	} `json:"error"`
}

// Generate returns free-form text + tokens used.
func (o *OpenAI) Generate(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	return o.generate(ctx, systemPrompt, history, userMessage, false)
}

// GenerateJSON constrains the response to a JSON object via response_format.
func (o *OpenAI) GenerateJSON(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	return o.generate(ctx, systemPrompt, history, userMessage, true)
}

func (o *OpenAI) generate(ctx context.Context, systemPrompt string, history []Message, userMessage string, jsonMode bool) (string, int, error) {
	msgs := make([]chatMessage, 0, len(history)+2)
	msgs = append(msgs, chatMessage{Role: "system", Content: systemPrompt})
	for _, m := range history {
		msgs = append(msgs, chatMessage{Role: string(m.Role), Content: m.Text})
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: userMessage})

	reqBody := chatRequest{Model: o.model, Messages: msgs}
	if jsonMode {
		reqBody.ResponseFormat = &responseFormat{Type: "json_object"}
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", 0, err
	}

	url := o.url
	if url == "" {
		url = openAIChatURL
	}
	status, raw, err := postJSON(ctx, o.http, url, map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + o.apiKey,
	}, body)
	if err != nil {
		return "", 0, transportError(ctx, "openai", err)
	}
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		if status >= 300 {
			return "", 0, statusError("openai", status, snippet(raw))
		}
		return "", 0, fmt.Errorf("decode openai response (status %d): %w", status, err)
	}
	if out.Error != nil {
		msg := out.Error.Message
		// OpenAI's exhausted-credits message reads like a rate limit; only the
		// code/type says it is billing.
		if code, _ := out.Error.Code.(string); code == "insufficient_quota" || out.Error.Type == "insufficient_quota" {
			msg = "insufficient_quota: " + msg
		}
		return "", 0, statusError("openai", status, msg)
	}
	if len(out.Choices) == 0 {
		return "", 0, fmt.Errorf("openai returned no choices (status %d)", status)
	}
	return out.Choices[0].Message.Content, out.Usage.TotalTokens, nil
}
