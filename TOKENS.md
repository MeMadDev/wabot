# Token strategy & cost — WA-BOT

How we keep LLM token usage (and therefore cost) low while keeping reply quality
high, and how per-bot cost is surfaced in the admin panel. Owned by the
"token-manager" concern; see [PRD.md](PRD.md) §4.8 for the analytics roadmap.

## Where tokens go

Every LLM reply sends, as **input**: the bot's behaviour prompt + the template
catalogue + the product catalogue + the recent conversation history; and
produces **output**: a small JSON batch of typed messages. Input dominates,
because the prompt + catalogues are re-sent on every turn.

## Levers in place

1. **Template-first (biggest saver).** `Processor.Reply` matches a canned
   template *before* calling the LLM (`bot.MatchTemplate`). A matched greeting /
   menu / FAQ costs **zero** tokens. Encourage templates for common intents.
2. **Two-layer generate→validate (no LLM judge).** Validation is deterministic
   Go code (`outbound.Validate`), not a second model call. The self-correction
   loop is bounded to 2 attempts, so a malformed reply costs at most one retry.
3. **Trimmed history window.** `historyLimit = 12` turns (`internal/bot/convo.go`).
   The window is re-sent every call, so this is the main per-reply input lever;
   12 keeps enough context for support/sales while the durable context lives in
   the prompt + catalogue.
4. **Bounded catalogue in the prompt.** `productInstructions` describes at most
   `maxCataloguePromptItems = 60` products and trims each description to ~200
   chars on one line. The *full* catalogue is still shown to customers via the
   server-built `{"type":"catalogue"}` list — that substitution is free (no LLM).
5. **Thinking disabled + low temperature.** Gemini `thinkingBudget = 0` and
   `temperature = 0.4` — fewer tokens, faster first token, less drift.
6. **Exact substitution for prices/catalogue.** The model emits a *reference*
   (`{"type":"product","name":...}`) and the server substitutes exact content,
   so the model never re-emits long product text (saves output + prevents
   hallucinated prices).

## Cost model (admin panel)

`bot_usage` tracks **total tokens** and **calls** per bot. The dashboard shows
both plus an **estimated USD cost**:

```
cost = total_tokens / 1_000_000 × CostPerMillionTokens
```

`CostPerMillionTokens` (`internal/bot/convo.go`) defaults to a blended
gemini-2.5-flash rate and is overridable at startup via `LLM_COST_PER_MTOK`.
It's a blended single rate (we store total tokens, not an input/output split),
so the figure is labelled **estimated** in the UI.

## Future levers (not yet done)

- **Track input/output tokens separately** for exact cost (providers currently
  return only the total; would touch the `llm.Provider` return shape).
- **Context caching.** The per-bot system prompt is identical across turns;
  Gemini implicit caching may already discount it, and explicit cached content
  could cut input cost materially for busy bots.
- **Per-bot token budget / circuit breaker** — required before any public,
  unauthenticated channel ships (PRD Phase E): cap daily tokens per bot via
  `bot_usage` and fall back to a canned message when exceeded.
- **Summarise old turns** instead of dropping them, if longer memory is needed
  without growing the window.
