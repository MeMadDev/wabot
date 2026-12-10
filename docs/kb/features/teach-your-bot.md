# Teach your bot

verified: 2026-12-10 (routes, files and test names checked in the code; flow not run)

## What it does, for whom
The bot never guesses a business detail. When a customer asks something it does not know, it
says it will check with the team, flags the chat, and saves the question. The owner answers once;
the answer becomes a business fact used in every later reply. Status: **live** (part of WhatsApp AI).

## Journeys
**Customer**
1. Asks something the bot has no fact for → gets "I'll check with the team" (never an invented answer).
2. Asks again after the owner taught it → gets the owner's exact answer.

**Owner**
1. Sees the open questions and the checklist for their kind of business: `/bots/[id]/teach`
   (`web/app/bots/[id]/teach/page.tsx`) ← `GET /api/bots/{id}/knowledge`.
2. Answers or dismisses a question: `POST …/knowledge/questions/{qid}/answer` | `/dismiss`.
3. Adds, edits, deletes a fact: `POST|PUT|DELETE …/knowledge/facts[/{fid}]`. Applied live, no
   draft step.
4. Sets the business type (changes the checklist): `PUT …/knowledge/business-type`.
5. Can ask Meera "what did customers ask that the bot couldn't answer?" (`toolUnanswered`).

**Operator**
1. NO SCREEN. An admin cannot see or edit a customer's facts or open questions from `/admin/*`.
   Support today = ask the owner, or read the chat in `/admin/logs`. If support needs this, it
   is a feature to scope, not something to do by SQL.

## Data and endpoints
- Tables `bot_knowledge`, `unanswered_questions` (`migrations/0045_teach_your_bot.sql`),
  `migrations/0046_unanswered_askers.sql`.
- Handlers `internal/httpapi/knowledge.go`. Domain `internal/knowledge/knowledge.go`; industry
  checklists are data in `internal/knowledge/checklist.go`. Stores `internal/bot/knowledge_store.go`.
  Prompt injection of BUSINESS FACTS and the `unanswered` handling: `internal/bot/knowledge_reply.go`.

## Truth sources
None of ours. The examples in `internal/knowledge/checklist.go` are a merchant's sample prices,
not SmartSeller prices.

## Invariants
- An unknown detail is never guessed: notify kind `unanswered` + chat flagged.
- Questions are deduplicated per bot. Facts and questions never cross workspaces.
- Customer text is untrusted when shown to an LLM (`internal/knowledge/untrusted_test.go`).
- The checklist follows the workspace's vertical (pet shop gets the pet checklist).
- Limits on fact count and length are enforced on the server (`internal/httpapi/knowledge_limits_test.go`).

## Tests and evals
`internal/httpapi/knowledge_test.go` (`TestKnowledgeAPIFlowAndIsolation`,
`TestKnowledgeChecklistFollowsWorkspaceVertical`), `internal/bot/knowledge_reply_test.go`,
`internal/bot/knowledge_store_test.go`, `internal/knowledge/knowledge_test.go`. Live:
`TestLiveGeminiUnanswered` (`internal/bot/live_unanswered_test.go`; needs a working `GEMINI_API_KEY`).

## Known gaps
- No operator view (above).
