# Token, cost & latency strategy — WA-BOT

How we keep LLM token usage (and therefore cost) low **and replies fast** while
keeping quality high, and how per-bot cost is surfaced in the admin panel. Owned
by the AI/token engineer; see [PRD.md](PRD.md) §4.8 for the analytics roadmap.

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

## Latency — keep replies fast (AI engineer)

Latency is a first-class product concern: a slow bot feels broken. The reply path
is built to be fast and to **use AI layers sparingly** — every extra LLM call is
seconds of wall-clock the customer waits.

1. **Template-first = zero latency.** A matched template skips the LLM entirely
   (`Processor.Reply`). The fastest reply is the one that never calls the model —
   add templates for common intents.
2. **One round-trip on the happy path.** A valid reply is a single LLM call
   (~1–3s on gemini-2.5-flash, measured ~2.2s in prod). The `ms` field on the
   "replied" log records per-reply latency for monitoring.
3. **Bounded self-correction.** The generate→validate loop retries at most once
   (`maxCorrectionAttempts = 2`); a retry is the main avoidable latency spike, so
   the format contract is kept crisp to maximise first-try success. **Do not add
   an LLM-as-judge / extra reasoning layer on the hot path** — validation is
   deterministic Go code, not a second model call.
4. **Thinking off + low temp.** `thinkingBudget = 0` avoids slow first-token
   latency; `temperature = 0.4` keeps output focused (fewer retries).
5. **Lean prompts.** Trimmed history (12) + capped catalogue (60) mean less input
   to process per call — faster *and* cheaper.
6. **Hard ceiling.** The async worker bounds a reply at 45s (`webhook.go`); a hung
   model fails to the safe fallback rather than hanging forever.
7. **Cold start is the #1 real-world latency.** Render free tier sleeps after
   ~15 min idle, so the first message cold-starts in ~30–60s. Mitigate by pointing
   an uptime monitor (UptimeRobot / cron-job.org) at **`GET /healthz`** every
   ~10 min to keep the instance warm, or move off the free tier. This dwarfs all
   in-process optimisations for an idle bot.

**Rule of thumb for the AI engineer:** prefer a template over a call, one call
over two, and a deterministic fix over a round-trip. Measure with the `ms` log.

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
