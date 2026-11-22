-- 0046 — Teach-your-bot hardening (review findings). Additive + idempotent.
--
-- 1. recent_peers: the last few distinct customers who asked an open question,
--    so ask_count counts distinct askers (not just "different from the last one").
-- 2. first_peer: who opened the row — rate-limits new questions per customer per
--    day (the public web widget is unauthenticated).
-- 3. Index on knowledge_id: the FK's ON DELETE SET NULL otherwise scans the table
--    on every fact delete.

alter table unanswered_questions add column if not exists recent_peers text[] not null default '{}';
alter table unanswered_questions add column if not exists first_peer   text   not null default '';

create index if not exists unanswered_questions_knowledge_idx
    on unanswered_questions (knowledge_id) where knowledge_id is not null;
create index if not exists unanswered_questions_peer_idx
    on unanswered_questions (bot_id, first_peer, first_asked_at);
