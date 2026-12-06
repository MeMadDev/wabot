-- 0051 — subjects (pet shop v1, PETSHOP_PLAN §4). Additive + idempotent.
--
-- A subject is the thing a customer's purchases/visits are FOR: a pet now, a
-- patient or a member later (kind). The human contact stays the unified customer
-- spine (customer_profiles) — a subject never carries its own phone/identity, so
-- there is still exactly ONE profile per person and many subjects hang off it
-- (MANIFESTO_ALIGNMENT §1.3).
--
-- Tenancy is enforced by the DATABASE, not only by code: the profile FK is the
-- composite (workspace_id, customer_profile_id) → customer_profiles(workspace_id,
-- id), so a subject can never point at another workspace's customer. That needs a
-- unique key on customer_profiles(workspace_id, id) (id is already unique, so this
-- index can never fail to build on live data).
--
-- The profile FK is ON DELETE NO ACTION (not cascade): a profile with pets must
-- never silently vanish with them — MergeProfiles re-points subjects to the kept
-- profile before it deletes the merged one. NO ACTION rather than RESTRICT
-- because NO ACTION is checked at END of statement, so deleting a whole
-- workspace (which cascades to both customer_profiles and subjects) still works;
-- RESTRICT would fire mid-cascade and block it.
--
-- status: active | in_memory (pet passed away — every reminder cancelled, history
-- kept) | archived (hidden). Rows are soft-retired, rarely deleted.
-- attrs: kind-specific extras (weight, coat, allergies …) — a JSON object.

set local lock_timeout = '5s'; -- touches live customer_profiles; see 0050

create unique index if not exists customer_profiles_ws_id_uniq
    on customer_profiles (workspace_id, id);

create table if not exists subjects (
    id                  uuid        primary key default gen_random_uuid(),
    workspace_id        uuid        not null references workspaces(id) on delete cascade,
    customer_profile_id uuid        not null,
    kind                text        not null default 'pet' check (kind <> ''),
    name                text        not null check (btrim(name) <> ''),
    species             text        not null default '',
    breed               text        not null default '',
    birthday            date,
    status              text        not null default 'active'
                        check (status in ('active', 'in_memory', 'archived')),
    attrs               jsonb       not null default '{}'::jsonb
                        check (jsonb_typeof(attrs) = 'object'),
    created_at          timestamptz not null default now(),
    updated_at          timestamptz not null default now(),
    constraint subjects_profile_fk foreign key (workspace_id, customer_profile_id)
        references customer_profiles (workspace_id, id) on delete no action
);
-- Target of the scheduled_messages subject FK (0053), which is the TRIPLE so a
-- queued message can only be about a pet of the SAME customer. Its leading
-- (workspace_id, customer_profile_id) columns also serve "this customer's pets"
-- and the profile FK's delete/update check — no separate index needed.
create unique index if not exists subjects_ws_profile_id_uniq
    on subjects (workspace_id, customer_profile_id, id);

drop trigger if exists subjects_set_updated_at on subjects;
create trigger subjects_set_updated_at before update on subjects
    for each row execute function set_updated_at();
