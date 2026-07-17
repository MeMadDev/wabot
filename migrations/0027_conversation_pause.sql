-- 0027_conversation_pause.sql — per-conversation bot pause (wa-golive-blockers item 2).
--
-- Staff need to take over a single WhatsApp conversation without disabling the
-- whole bot: while a human is handling one customer, the AI must stop auto-
-- replying on THAT thread only. The staff-inbox flag already lives per
-- (bot_id, wa_id) in conversation_state, so the pause switch belongs on the same
-- row — no new table, no new identity, just two columns on the existing spine.
--
-- bot_paused  — true while a human owns the thread; the processor checks this
--               before drafting/sending an AI reply for (bot_id, wa_id).
-- paused_at   — when the pause was set (nullable; NULL = never paused). Lets the
--               UI show "paused 5m ago" and enables a future auto-resume sweep.
--
-- Defaults keep every pre-existing conversation_state row unpaused (bot_paused
-- false, paused_at NULL) — no backfill, no behaviour change for live threads.
-- NOT NULL DEFAULT false keeps the Go scan a plain bool; paused_at stays
-- nullable on purpose (there is no meaningful "paused time" for a live thread).
--
-- No index: the pause flag is only ever read for a single known (bot_id, wa_id)
-- via the primary key — never scanned as a standalone predicate.
--
-- Additive + idempotent (add column if not exists): safe to re-run on the
-- populated live DB and picked up on a fresh DB because every migration file
-- runs in filename order on boot, so 0027 always applies after 0001 creates
-- conversation_state.

alter table conversation_state
  add column if not exists bot_paused boolean not null default false,
  add column if not exists paused_at  timestamptz;
