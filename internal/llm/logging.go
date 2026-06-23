package llm

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/obs"
)

// AISink receives per-call AI logs (implemented by *obs.Writer).
type AISink interface {
	WriteAI(obs.AICallLog)
}

// LoggingProvider wraps a Provider and records every call to the AISink with
// tokens, cost, latency and success — feeding the Logs & Analytics section
// (ADMIN_TASKS_LOGGING_PLAN.md Part B). Purpose/bot/workspace are read from the
// context (obs.AIMeta) when callers set them. Pass-through when sink is nil.
type LoggingProvider struct {
	inner       Provider
	sink        AISink
	provider    string  // "gemini" | "openai"
	model       string
	costPerMTok float64 // ₹ per 1M tokens (for cost_micros)
}

// NewLogging wraps inner so its calls are logged. If sink is nil, returns inner
// unchanged (no overhead).
func NewLogging(inner Provider, sink AISink, provider, model string, costPerMTok float64) Provider {
	if sink == nil {
		return inner
	}
	return &LoggingProvider{inner: inner, sink: sink, provider: provider, model: model, costPerMTok: costPerMTok}
}

func (p *LoggingProvider) Generate(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	start := time.Now()
	text, tokens, err := p.inner.Generate(ctx, systemPrompt, history, userMessage)
	p.record(ctx, tokens, start, err)
	return text, tokens, err
}

func (p *LoggingProvider) GenerateJSON(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	start := time.Now()
	text, tokens, err := p.inner.GenerateJSON(ctx, systemPrompt, history, userMessage)
	p.record(ctx, tokens, start, err)
	return text, tokens, err
}

func (p *LoggingProvider) record(ctx context.Context, tokens int, start time.Time, err error) {
	meta := obs.AIMetaFrom(ctx)
	rec := obs.AICallLog{
		TS:          start,
		RequestID:   obs.RequestIDFrom(ctx),
		Provider:    p.provider,
		Model:       p.model,
		Purpose:     meta.Purpose,
		BotID:       meta.BotID,
		WorkspaceID: meta.WorkspaceID,
		TotalTokens: tokens,
		CostMicros:  int64(float64(tokens) * p.costPerMTok),
		LatencyMS:   int(time.Since(start).Milliseconds()),
		Success:     err == nil,
	}
	if err != nil {
		rec.Error = err.Error()
	}
	p.sink.WriteAI(rec)
}
