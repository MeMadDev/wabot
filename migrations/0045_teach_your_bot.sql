-- 0045 — "Teach your bot" (knowledge gaps). Additive + idempotent.
--
-- 1. bot_knowledge: the owner's per-bot business facts (Q → A), injected into the
--    bot's system prompt as authoritative facts. Applied directly (no draft step):
--    each fact is a small, explicit, owner-typed entry — like a product row.
-- 2. unanswered_questions: what customers asked that the bot could NOT answer
--    (it said "let me check with the team" instead of guessing). Deduped per bot
--    on a normalized question while open; count = how often it was asked.
-- 3. bots.business_type: the industry the checklist suggests details for.
-- 4. products.unit: optional pricing unit ("per night", "per kg"…) the bot quotes.

create table if not exists bot_knowledge (
    id           bigserial   primary key,
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    bot_id       text        not null references bots(id) on delete cascade,
    question     text        not null,
    answer       text        not null,
    topic_key    text        not null default '', -- industry checklist item it covers ('' = free-form)
    position     int         not null default 0,
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now()
);
create index if not exists bot_knowledge_bot_idx on bot_knowledge (bot_id, position, id);

create table if not exists unanswered_questions (
    id            bigserial   primary key,
    workspace_id  uuid        not null references workspaces(id) on delete cascade,
    bot_id        text        not null references bots(id) on delete cascade,
    question      text        not null,
    question_norm text        not null,
    ask_count     int         not null default 1,
    last_wa_id    text        not null default '', -- last customer who asked (never shown raw in the UI)
    last_channel  text        not null default '',
    first_asked_at timestamptz not null default now(),
    last_asked_at  timestamptz not null default now(),
    status        text        not null default 'open'
                  check (status in ('open', 'resolved', 'dismissed')),
    resolved_at   timestamptz,
    knowledge_id  bigint      references bot_knowledge(id) on delete set null
);
-- One OPEN row per (bot, normalized question): repeats bump ask_count. A resolved
-- or dismissed question asked again opens a fresh row (a real new signal).
create unique index if not exists unanswered_questions_open_uq
    on unanswered_questions (bot_id, question_norm) where status = 'open';
create index if not exists unanswered_questions_ws_idx
    on unanswered_questions (workspace_id, status, ask_count desc, last_asked_at desc);

alter table bots add column if not exists business_type text not null default '';
alter table products add column if not exists unit text not null default '';
