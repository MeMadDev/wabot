package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openAIChatURL, bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.apiKey)

	resp, err := o.http.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", 0, fmt.Errorf("decode openai response (status %d): %w", resp.StatusCode, err)
	}
	if out.Error != nil {
		return "", 0, fmt.Errorf("openai error: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", 0, fmt.Errorf("openai returned no choices (status %d)", resp.StatusCode)
	}
	return out.Choices[0].Message.Content, out.Usage.TotalTokens, nil
}
