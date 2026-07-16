// Package llm defines a provider-agnostic interface for generating replies,
// so the concrete model vendor (OpenAI today) can be swapped without touching
// the bot logic.
package llm

import "context"

// Role identifies who produced a message in the conversation context.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one turn of conversation history passed to the model.
type Message struct {
	Role Role
	Text string
}

// Provider generates an assistant reply given a system prompt (the bot's
// behavior definition), prior history, and the latest user message. The second
// return value is the total tokens the call used (0 if unavailable).
type Provider interface {
	// Generate returns free-form text + tokens used.
	Generate(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error)
	// GenerateJSON returns a JSON string (vendor JSON mode) + tokens used.
	GenerateJSON(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error)
}

// Blob is one inline media attachment (an image or a PDF) sent to a multimodal
// model. Bytes are the RAW file bytes (the adapter base64-encodes them on the
// wire); MIME is the sniffed content type. Never logged.
type Blob struct {
	MIME  string
	Bytes []byte
}

// VisionProvider is the OPTIONAL multimodal capability. It is deliberately NOT
// part of Provider: only some vendors (Gemini) implement it, so widening the
// core interface would break OpenAI, the logging wrapper, and every test fake.
// Callers type-assert a Provider to VisionProvider and treat absence as
// unsupported — e.g. the catalogue-scan endpoint responds 501
// (internal/httpapi createImportScan).
type VisionProvider interface {
	// GenerateJSONFromMedia sends one prompt plus inline media and returns a JSON
	// string (vendor JSON mode) + tokens used. All media rides ONE request/one
	// call — batch, never one call per file.
	GenerateJSONFromMedia(ctx context.Context, systemPrompt string, media []Blob, userMessage string) (out string, tokens int, err error)
}
