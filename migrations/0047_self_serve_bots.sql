-- 0047 — self-serve bots + complaint intent cleanup. Additive + idempotent.
--
-- bots.self_serve: the bot's sale completes on its own (a signup/payment link),
-- so the owner-control reply rules ("the team will confirm", "never say
-- available") are skipped. Meera (smartseller-assistant) sells SmartSeller plans
-- via the signup/billing link, so it is self-serve; every other bot keeps the
-- rules (default false). Not writable over the API.

alter table bots add column if not exists self_serve boolean not null default false;

update bots set self_serve = true where id = 'smartseller-assistant' and not self_serve;

-- A complaint is never a hot lead: Flag now stores intent 'none' for complaints;
-- clear the intent on complaints recorded before that.
update events set intent = 'none' where kind = 'complaint' and intent is distinct from 'none';
