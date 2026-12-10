# Knowledge base — start here

**What we sell today:** SmartSeller is one platform that runs a small Indian business's growth.
In Phase 1 only **WhatsApp AI** is sold (an AI assistant on the business's own WhatsApp number,
with an inbox, broadcasts and order updates). **SmartSeller Pets**, a separate product for pet
shops, is in a pilot. Everything else is built and shown as "Coming soon". Current program and
what is in flight: [STATE.md](STATE.md).

## If your task touches X, read Y

| Task touches | Read |
|---|---|
| Anything | [STATE.md](STATE.md) — live, in flight, blocked, migration numbers, live bots |
| What a product is, who buys it, go-live rule | [product/PRODUCT.md](product/PRODUCT.md) |
| WhatsApp / Meta rules, Indian shop reality, legal lines | [product/DOMAIN.md](product/DOMAIN.md) |
| A term you do not know | [product/GLOSSARY.md](product/GLOSSARY.md) |
| A screen, a button, an admin control, "where does X get set?" | [product/SURFACES.md](product/SURFACES.md) |
| A price, plan name, message limit, product status, brand string | [product/TRUTH_SOURCES.md](product/TRUTH_SOURCES.md) |
| Where code lives, where a new thing goes | [code/MAP.md](code/MAP.md) |
| Build, test, run, test database, accounts, env names | [code/RUN.md](code/RUN.md) |
| Traps that have bitten | [code/GOTCHAS.md](code/GOTCHAS.md) |
| The WhatsApp bot (webhook → reply) | [features/whatsapp-bot.md](features/whatsapp-bot.md) |
| Plans, payment, message quota, go-live gate | [features/billing-quota.md](features/billing-quota.md) |
| Pet shops: counter bill, pets, reminders, trial | [features/pet-mode.md](features/pet-mode.md) |
| The admin panel (`/admin/*`) | [features/admin-panel.md](features/admin-panel.md) |
| Teach your bot (owner facts, unanswered questions) | [features/teach-your-bot.md](features/teach-your-bot.md) |
| Meera, the helper inside the CRM | [features/meera-assistant.md](features/meera-assistant.md) |
| What the founder decided, and what it replaced | [decisions/LOG.md](decisions/LOG.md) |
| Engineering standards R1–R8 | [../reference/TEAM.md](../reference/TEAM.md) |
| Pre-push checklist, route inventory | [../reference/TEST.md](../reference/TEST.md) |
| Deploy and setup procedures | [../reference/RUNBOOK.md](../reference/RUNBOOK.md) |
| Pet API contract | [../reference/PET_API.md](../reference/PET_API.md) |
| LLM cost rules | [../reference/TOKENS.md](../reference/TOKENS.md) |
| Vision and positioning (founder-owned) | [../../MANIFESTO.md](../../MANIFESTO.md) |

No brief yet for: broadcasts, onboarding/signup, website builder, reviews, Instagram, Brain,
connector. Use `code/MAP.md` and the code; add a brief from `features/_TEMPLATE.md` when you work there.

## Five rules for everyone (each has one home)

1. Report with evidence; a check that cannot run is BLOCKED, never passed → `.claude/skills/team-protocol/SKILL.md`
2. A feature is done only when its operator journey works on a real screen → `.claude/skills/operator-journey/SKILL.md`
3. Never touch the shared test DB container, `.env`, production data, or files you do not own → `team-protocol` §5 and [code/RUN.md](code/RUN.md)
4. Prices, plans and limits come from their source, never typed → [product/TRUTH_SOURCES.md](product/TRUTH_SOURCES.md)
5. One home per fact: change the owning file, link from everywhere else → `.claude/skills/kb-update/SKILL.md`

## Last verified against the code

| File | Verified | File | Verified |
|---|---|---|---|
| STATE.md | 2026-12-10 | code/MAP.md | 2026-12-10 |
| product/PRODUCT.md | 2026-12-10 | code/RUN.md | 2026-12-10 (test-DB commands not executed) |
| product/DOMAIN.md | 2026-12-10 (from docs, not from Meta) | code/GOTCHAS.md | 2026-12-10 |
| product/GLOSSARY.md | 2026-12-10 | features/*.md | 2026-12-10 (routes and files checked; flows not run) |
| product/SURFACES.md | 2026-12-10 | decisions/LOG.md | 2026-12-10 |
| product/TRUTH_SOURCES.md | 2026-12-10 | | |
