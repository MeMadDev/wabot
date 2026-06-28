-- 0011_tenancy_not_null.sql — bring the schema SOURCE to production parity
-- (EXECUTION_PLAN Q2). In production bots.workspace_id and products.workspace_id are
-- NOT NULL, but the 0001 baseline left them nullable (reverse drift: a fresh rebuild
-- produced a weaker schema than prod). This enforces NOT NULL.
--
-- Deploy-safe: backfill any straggler products from their bot first, then set NOT NULL
-- ONLY when the column has no nulls (a guarded DO block) — so an unexpected null can
-- never crash the server on boot. Idempotent: re-setting NOT NULL is a no-op.

-- Defensive backfill (0001 already does this; repeating is harmless).
update products p set workspace_id = b.workspace_id
  from bots b where p.bot_id = b.id and p.workspace_id is null;

do $$
begin
  if not exists (select 1 from bots where workspace_id is null) then
    alter table bots alter column workspace_id set not null;
  end if;
  if not exists (select 1 from products where workspace_id is null) then
    alter table products alter column workspace_id set not null;
  end if;
end $$;
