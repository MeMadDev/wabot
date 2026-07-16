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
// unchanged (no overhead). When inner is a VisionProvider the returned wrapper
// ALSO satisfies VisionProvider (forwarding + logging the media call) — so a
// caller's `provider.(VisionProvider)` type-assert keeps working through the
// wrapper and vision cost is never silently dropped. When inner is NOT a
// VisionProvider the plain wrapper is returned, the assert fails, and callers
// treat vision as unsupported (the scan endpoint responds 501).
func NewLogging(inner Provider, sink AISink, provider, model string, costPerMTok float64) Provider {
	if sink == nil {
		return inner
	}
	base := &LoggingProvider{inner: inner, sink: sink, provider: provider, model: model, costPerMTok: costPerMTok}
	if v, ok := inner.(VisionProvider); ok {
		return &loggingVisionProvider{LoggingProvider: base, vision: v}
	}
	return base
}

// loggingVisionProvider is the logging wrapper for a vision-capable inner
// provider. It embeds *LoggingProvider (so it satisfies Provider) and adds the
// forwarded, cost-logged media call.
type loggingVisionProvider struct {
	*LoggingProvider
	vision VisionProvider // inner, asserted once at construction
}

func (p *loggingVisionProvider) GenerateJSONFromMedia(ctx context.Context, systemPrompt string, media []Blob, userMessage string) (string, int, error) {
	start := time.Now()
	text, tokens, err := p.vision.GenerateJSONFromMedia(ctx, systemPrompt, media, userMessage)
	p.record(ctx, tokens, start, err)
	return text, tokens, err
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
