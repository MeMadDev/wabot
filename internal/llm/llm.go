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
