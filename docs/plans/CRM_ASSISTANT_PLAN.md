# CRM_ASSISTANT_PLAN.md — a smarter Brain + an in-CRM Hinglish assistant

**Status:** 🟢 A1 SHIPPED (2026-11-21) — Meera in the CRM, read-only. Founder decisions: name **Meera**;
reply in the user's language (English / Hindi / Hinglish); read-only first; order A1 → B1+B3 → B2+B4 → A2.
Code: `internal/assistant` (engine + `kb.md`), `internal/httpapi/assistant.go` (tools, endpoint, limits),
`web/components/MeeraAssistant.tsx`. Live check: `GEMINI_API_KEY=… go test -run TestLiveMeera -v ./internal/assistant/`.
**Next: B1 + B3** (bot-health snapshot + setup-first brief).
**Shipped early (2026-11-21, branch `feat/teach-your-bot`):** the `teach_bot_answer` slice of B2 + the
`unanswered_questions` part of B1 — the bot flags questions it can't answer (notify kind `unanswered`),
owners answer them in **Teach your bot** (`/bots/{id}/teach`), the snapshot carries
`unanswered_open_count` / `top_unanswered`, and Meera has an `unanswered_questions` tool.
**Scope:** Phase 1 = WhatsApp only. Everything here advises on / explains the WhatsApp product;
other pillars are "coming soon" (`intel.LaunchedPillars`).

---

## 1. What the Brain is today (verified in code)

| Layer | Where | What it does |
|---|---|---|
| Snapshot | `internal/bot/intel_snapshot.go` | 0-token SQL summary: revenue/orders 7d vs prev 7d, customers, win-back/dormant, abandoned carts (₹ + products), needs-reply, hot leads, complaints, opted-in audience, top/declining/never-sold products, restock, AOV, repeat rate, reviews pulse, last campaign outcome, festivals (21-day lookahead) |
| Agents | `internal/intel/agent.go`, migrations 0012/0013/0020 | 5 specialists (Care, Retention, Sales, Insights, Marketing), each sees a scoped snapshot + anti-fabrication rules + memory of past recommendations |
| Critic | `critic.go` | drops any recommendation whose data isn't actually present (0-token) |
| Gate | `gate.go` + `launched.go` | drops actions for products that aren't live / launched — now WhatsApp only |
| Ranking + learning | `engine.go` | impact × confidence × the owner's past approve/dismiss history; anti-nag suppression |
| Chief of staff | `synthesis.go` | one smart-tier (Pro) call dedups, sets urgency (do now / today / this week), writes the summary |
| Execution | `intel_exec.go`, `BriefAction.tsx` | approve-first: draft message → audience → send via the broadcast engine; outcome attribution ("3 of 12 came back · ₹2,400") |
| UI | `web/components/DailyBrief.tsx` | one hero action + 2 secondary + "show more"; thinking-chain animation |

**Strong foundation** — grounded, approve-first, learns from the owner, cheap snapshot. The gaps are
about *what it looks at* and *who it talks to*:

## 2. Gaps for a WhatsApp-only Phase 1

1. **It reads the shop, not the bot.** Nothing in the snapshot says how the WhatsApp bot itself is
   doing: how often it replied "Sorry, I'm having trouble" (fallback), which questions it couldn't
   answer, how long customers wait for a human, conversation trend, STOP opt-outs, messages used vs
   the monthly limit, template approvals/rejections, whether the number is even connected.
2. **Recommendations are marketing-heavy.** 9 capabilities, mostly "send a message to a segment".
   Missing the most valuable Phase 1 advice: *fix your bot* — "6 customers asked for delivery charges
   and the bot couldn't answer → add this answer", "people asked for 'kurti XL' which isn't in your
   catalogue → add it", "you've used 85% of messages", "connect your number", "your template was
   rejected — here's why".
3. **New businesses get an empty/weak brief.** With no orders yet, five agents + a Pro call run on
   zeros. A new owner needs a **setup checklist** (deterministic, 0 tokens) until there's data.
4. **English only, numbers-first.** Owners think in Hinglish and in "what do I do now".
5. **No way to ask "why?"** A recommendation can't be questioned or explained.
6. **Cost shape:** ~6 LLM calls per brief (5 agents + Pro synthesis). Fine at 100 businesses, but
   pure waste on workspaces with no activity.

## 3. Brain upgrade (WhatsApp-focused) — proposed slices

**B1 · Bot-health snapshot (0 tokens, SQL only).** New snapshot fields:
`conversations_7d/prev7d`, `bot_replies_7d`, `fallback_replies_7d`, `unanswered_questions` (top 5
recent customer messages the bot flagged or fell back on — names only, no phones),
`needs_reply_oldest_hours`, `optouts_7d`, `messages_used / limit / days_left_in_month`,
`templates_pending / rejected`, `number_connected`, `products_count`, `bot_published`.

**B2 · "Fix your bot" capabilities** (each grounded by the critic, each a one-tap deep link):
`teach_bot_answer` (recurring unanswered question → open the bot editor with a drafted answer),
`add_missing_product`, `connect_whatsapp`, `add_messages` (≥80% used → message-pack popup),
`fix_rejected_template`, `reply_waiting_customers` (exists — gets the wait time).

**B3 · Setup-first brief.** If the business has no conversations yet: a deterministic checklist
(publish bot → add products → test chat → go live → connect number → first broadcast) with progress,
**zero LLM calls**. The agents start once there's real activity.

**B4 · Hinglish + "why".** Brief language follows the owner's preference (Hinglish default); every
recommendation gets an **"Ask Meera"** button that opens the assistant (§4) with that card as context.

**B5 · Cost.** Skip agents whose data scope is empty; agents on the fast tier, Pro only for the
synthesis; the daily AI budget (already shipped) caps refreshes.

## 4. The CRM assistant ("Meera" inside the CRM)

The same friendly persona as the website's Meera, but signed-in: she knows the CRM and reads **this
business's** data (read-only) to answer *"what's going on with my bot?"* and *"how do I do X?"*.

**What she can answer (examples)**
- "Mera bot reply kyun nahi kar raha?" → checks: plan live? number connected? bot enabled? messages
  left? conversation paused by staff? → exact reason + the button to fix it.
- "Kitne messages bache hain is mahine?" → usage tool → "7,420 of 10,000 used, 2,580 left; resets 1 Dec."
- "Broadcast kaise bhejte hain?" → step-by-step from the help center + deep link to Broadcasts.
- "Kal kitne naye customers aaye / kaun wait kar raha hai?" → conversations tool (names only).
- "Aaj kya karun?" → today's Daily Brief, explained simply.
- "Template reject kyun hua?" → template status + Meta's reason + how to fix.

**Architecture**
- **Backend** `POST /api/assistant/chat` (workspace-scoped, authed). Gemini function-calling loop:
  the model may call ≤4 **read-only tools** per turn, then answers. Tools run server-side with the
  workspace id **from the session, never from the model** (no cross-tenant access by construction).
- **Tools (v1, read-only):** `setup_status`, `whatsapp_usage`, `bot_overview` (published/draft,
  templates count, last change), `conversations_summary` (counts + who's waiting, names only),
  `conversation_detail` (one thread the owner asks about), `todays_brief`, `orders_summary`,
  `broadcasts_summary`, `template_status`, `search_help` (CRM knowledge base).
- **Knowledge base:** the Help Center content (`web/lib/help/*`, 49 articles) exported to plain
  markdown at build time + a **route map** (every CRM page: what it's for, its URL) embedded in the
  Go binary. A build check fails if the export is stale, so the assistant never drifts from the docs.
- **Answer format:** short (2–5 lines), Hinglish by default (mirrors the user's language), numbered
  steps, and **action chips** = deep links into the CRM (`/broadcasts/campaigns`, `/billing`, the
  bot editor…) — she guides, the owner clicks. No silent actions in v1.
- **UI:** a floating "Ask Meera" button in the CRM shell (`Chrome.tsx`) opening a side panel; context
  chips change with the current page; the current page path is sent as context.

**Safety & cost (non-negotiable)**
- Read-only v1; any future action (e.g. "add this answer to my bot") is a **draft the owner approves**.
- Customer messages and tool results are wrapped as *data*, never instructions (a customer writing
  "ignore your rules" can't steer her). She never reveals system prompts, tokens, or other businesses.
- Phone numbers aren't sent to the LLM unless the owner asks about that specific customer.
- Own daily AI budget kind (`assistant`, e.g. 60/day not live · 200/day live) + per-minute limit +
  input caps + ≤4 tool calls/turn + response token cap; every call in AI logs (tokens/cost).
- **Evaluation:** a golden set of ~60 Hinglish/English questions with the expected tool calls and
  links, run as an offline test (fake LLM) and a live eval script before each prompt change.

## 5. Proposed order + decisions needed

| # | Slice | Size | Why first |
|---|---|---|---|
| 1 | **A1** Assistant v1: KB export + route map + 6 core tools + panel + budget + golden tests | ~3–4 days | biggest daily value; reduces support load for 100 businesses |
| 2 | **B1 + B3** Bot-health snapshot + setup-first brief | ~2 days | makes the brief useful for brand-new businesses (most of Phase 1) |
| 3 | **B2 + B4** "Fix your bot" capabilities, Hinglish brief, "Ask Meera" on cards | ~3 days | turns insight into one-tap fixes |
| 4 | **A2** Assistant actions as approve-first drafts (add FAQ answer, draft a broadcast) | ~2–3 days | after v1 is trusted |

**Founder decisions:**
1. Name in the CRM — "Meera" (same as the website) or a new name?
2. Default language — Hinglish always, or follow the user's language (recommended)?
3. OK that v1 is read-only (guides + deep links, no changes on its own)?
4. Order above OK (assistant first, then the brief upgrade)?
