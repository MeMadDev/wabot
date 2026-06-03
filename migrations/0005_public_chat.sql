-- Phase E: public chat (shareable link + website widget).
--
-- A bot can expose a PUBLIC, unauthenticated chat — but only when the owner
-- turns it on (public_enabled, default false). Web visitors are a new channel;
-- messages.channel tags whatsapp vs web so the inbox can distinguish them.
-- public_usage is a durable per-bot/day circuit breaker so an unauthenticated
-- endpoint can't run up unbounded LLM cost.
--
-- Idempotent; mirrored in the embedded schemaSQL (internal/bot/postgres.go).

alter table bots add column if not exists public_enabled boolean not null default false;
alter table messages add column if not exists channel text not null default 'whatsapp';

create table if not exists public_usage (
    bot_id text   not null,
    day    date   not null,
    msgs   bigint not null default 0,
    tokens bigint not null default 0,
    primary key (bot_id, day)
);
