package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// maxCorrectionAttempts bounds the self-correction loop: 1 initial generation +
// this many retries. Kept small so a misbehaving model can't stall a reply.
const maxCorrectionAttempts = 2

// generateValidated implements the two-layer pattern:
//
//	Layer 1 (generator): the LLM returns a JSON batch of typed messages.
//	Layer 2 (validator): we parse + validate against WhatsApp's limits (code).
//
// On failure we feed the exact error back to the generator and ask it to fix
// its output, up to maxCorrectionAttempts. If it never produces valid output we
// return an error and the caller sends a safe fallback.
func generateValidated(ctx context.Context, provider llm.Provider, log *slog.Logger, systemPrompt string, history []llm.Message, userMessage string) ([]outbound.Message, int, error) {
	system := systemPrompt + replyGuidance(time.Now()) + "\n\n" + outbound.FormatInstructions()

	// The correction turns are appended to history as the loop progresses, so
	// the model sees its own bad output and our critique.
	convo := append([]llm.Message(nil), history...)
	prompt := userMessage

	tokens := 0
	var lastErr error
	for attempt := 1; attempt <= maxCorrectionAttempts; attempt++ {
		raw, used, err := provider.GenerateJSON(ctx, system, convo, prompt)
		tokens += used
		if err != nil {
			return nil, tokens, fmt.Errorf("generate (attempt %d): %w", attempt, err)
		}

		msgs, perr := outbound.ParseMessages(raw)
		if perr == nil {
			outbound.Repair(msgs)
			if verr := validateAll(msgs); verr == nil {
				return msgs, tokens, nil // both layers passed
			} else {
				lastErr = verr
			}
		} else {
			lastErr = perr
		}

		log.Warn("reply failed validation, requesting correction",
			"attempt", attempt, "error", lastErr)

		if attempt < maxCorrectionAttempts {
			// Feed the bad attempt + critique back as a new turn.
			convo = append(convo,
				llm.Message{Role: llm.RoleAssistant, Text: raw},
			)
			prompt = fmt.Sprintf(
				"Your previous response was invalid: %s\nReturn ONLY corrected JSON that follows the OUTPUT FORMAT exactly.",
				lastErr,
			)
		}
	}

	return nil, tokens, fmt.Errorf("no valid reply after %d attempts: %w", maxCorrectionAttempts, lastErr)
}

// validateAll returns the combined validation errors across a batch, or nil.
func validateAll(msgs []outbound.Message) error {
	var problems []string
	for i, m := range msgs {
		if err := m.Validate(); err != nil {
			problems = append(problems, fmt.Sprintf("messages[%d] (%s): %v", i, m.Type, err))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}
