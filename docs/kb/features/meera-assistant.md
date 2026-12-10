# Meera — the helper inside the CRM

verified: 2026-12-10 (files, route and test names checked in the code; not run)

Two things are called Meera. **This brief is the CRM helper.** The other is
`smartseller-assistant`, our own sales bot on WhatsApp and the site widget: an ordinary bot whose
config lives in the DB (never `cmd/syncbots` it; `docs/kb/STATE.md`).

## What it does, for whom
A read-only chat panel on every CRM page. It answers an owner's questions about their own
business ("how many messages have I used?", "any complaints?") and about how to use SmartSeller,
in the owner's language, with links to CRM pages. It changes nothing. Status: **live.**

## Journeys
**Customer:** never sees it.

**Owner**
1. Opens the panel on any CRM page (`web/components/MeeraAssistant.tsx`, mounted in
   `web/components/Chrome.tsx`) → `POST /api/assistant/chat`.
2. Gets an answer built from lookups of their own workspace (setup status, conversations,
   orders, broadcasts, the Daily Brief, unanswered questions, complaints: the `tool…` functions
   in `internal/httpapi/assistant.go`) plus the product knowledge in `internal/assistant/kb.md`
   (pet shops also get `internal/assistant/kb_pets.md`, *in flight*).
3. Follows a link to the page that does the thing. Links can only point at CRM pages.

**Operator**
1. Knows it is failing: AI health banner (`web/components/AIHealthBanner.tsx`), `/admin/logs` (AI tab).
2. NO SCREEN to change what Meera knows. `kb.md` is code: edit it, review, deploy. So when a
   screen, price story or plan changes, updating `kb.md` is part of that change.
3. NO SCREEN to change a workspace's daily AI budget (`bot.AIDailyLimit`, `internal/bot/ai_budget.go`).

## Data and endpoints
- `internal/assistant/assistant.go` (the loop, the prompt, language handling),
  `internal/httpapi/assistant.go` (the route and the workspace-bound tools).
- Usage counted in `ai_usage` (`migrations/0042_whatsapp_usage_billing.sql`).

## Truth sources
Plan prices reach Meera as `{{price.<sku>.<field>}}` tokens; the message allowance is typed in
`kb.md` (a known typed copy, `docs/kb/product/TRUTH_SOURCES.md` §2). The Pets pricing story must
match §3 there.

## Invariants
- Read-only: no tool writes anything.
- Every tool is bound to the caller's workspace; nothing from another workspace.
- Phone numbers are masked in tool output; customer text is framed as untrusted.
- Links are limited to CRM pages that exist (`docs/kb/product/SURFACES.md`).
- Never quotes an amount for Pets; never says a "Coming soon" product is available.
- Replies in the language of the question.
- "Is WhatsApp live?" goes through `products.Satisfies` (a Pets entitlement counts).

## Tests and evals
`internal/assistant/assistant_test.go`, `language_test.go`, `teach_link_test.go`;
`internal/httpapi/assistant_test.go` (`TestAssistantReadsOnlyOwnWorkspace`,
`TestAssistantPetShopFromWorkspace`). Live (needs a working `GEMINI_API_KEY`):
`GEMINI_API_KEY=… go test -run TestLiveMeera -v ./internal/assistant/`.

## Known gaps
- `kb.md` drifts when product copy changes without it (it did, on Pets pricing, 2026-12).
- Workspace-wide counts and a hard time / tool budget in code are open follow-ups (`docs/kb/STATE.md`).
