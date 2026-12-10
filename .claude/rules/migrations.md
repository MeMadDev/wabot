---
paths:
  - "migrations/**"
---

# Migration rules (`migrations/**`)

- `migrations/*.sql` is the single schema source: numbered, additive, idempotent files, embedded
  by `migrations/embed.go` and ALL applied in order on boot by `PostgresStore.Migrate`
  (`schema_migrations` records name + hash).
- **Never edit an applied file.** An edited file re-runs on the next boot. Add a new file.
- **Never edit `0043_phase1_golive_data.sql` or `0044_price_terms_meera_tokens.sql`** (one-time
  data migrations).
- **Two files share `0006`** (`0006_delivery_accounts.sql`, `0006_marketing_automations.sql`).
  Both apply. Leave their numbers as they are.
- **Taking a number:** read "Migrations" in `docs/kb/STATE.md`, then check committed files
  (`ls migrations/`) AND uncommitted ones (`git status --short migrations/`). Reserve the number
  on the ticket and in `STATE.md` before writing the file. Respect reserved numbers.
- **Safe on the live table:** no drop or recreate of a live row; a column that must become
  NOT NULL goes nullable → backfill → verify `count(*) where col is null = 0` → `SET NOT NULL`.
- **Types:** money is integer paise, never float. FKs on bot- or workspace-scoped tables use
  `ON DELETE CASCADE`; index every FK and every `(workspace_id, created_at)` style lookup.
- **Clean-boot check (db-architect):** boot the server (or run the DB-gated suite) against your
  own fresh database in `ss-testpg` (`docs/kb/code/RUN.md`) and paste the output. Never Supabase.
- **Who:** db-architect writes migrations; engineers ask for one on the ticket.
