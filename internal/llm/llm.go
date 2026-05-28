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
// behavior definition), prior history, and the latest user message.
type Provider interface {
	// Generate returns free-form text.
	Generate(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, error)
	// GenerateJSON returns a JSON string, instructing the model (via the
	// vendor's JSON mode) to emit only JSON. The expected shape is conveyed by
	// the system prompt; this just constrains the output to parseable JSON.
	GenerateJSON(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, error)
}
