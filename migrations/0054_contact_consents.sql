-- 0054 — contact_consents (pet shop v1, PETSHOP_PLAN §3/§4). Additive + idempotent.
--
-- Per-category messaging consent for one customer of one workspace: the CURRENT
-- state (granted | revoked) plus who/when/how it was captured. Categories are
-- generic text ('receipt', 'reminders', later 'offers'). No row = never asked =
-- NOT granted (fail closed).
--
-- Send-time rules (PM decisions — see internal/consent): 'reminders' needs a
-- granted row AND no full WhatsApp opt-out (marketing_contacts.opt_in_status =
-- 'opted_out'). 'receipt' needs NO row — handing over the number at the counter is
-- the basis; a reminders STOP never blocks receipts, only a full opt-out does.
--
-- Founder decision (PETSHOP_PLAN §7.2): reminders consent = the customer's own
-- "Yes, remind me" tap (source 'customer_tap'). 'counter_verbal' is the interim
-- source recorded at the counter until the customer replies once (§3). A revoke
-- by the customer (customer_tap / stop_keyword) can only be re-granted by the
-- customer's own tap — enforced in the store. Sources are allow-listed in code.
--
-- Latest-state only: a re-capture overwrites source/captured_at. An append-only
-- consent history (for a DPDP audit trail) would be a later, separate table.
--
-- Profile FK is ON DELETE NO ACTION (see 0051): MergeProfiles merges consents into
-- the kept profile (most restrictive wins) before deleting the merged one, so a
-- revoke can never be lost to a cascade. The PK's leading (workspace_id,
-- customer_profile_id) columns cover the FK check — no extra index.

create table if not exists contact_consents (
    workspace_id        uuid        not null references workspaces(id) on delete cascade,
    customer_profile_id uuid        not null,
    category            text        not null check (category <> ''),
    status              text        not null check (status in ('granted', 'revoked')),
    source              text        not null check (source <> ''),
    captured_by         text        not null default '',          -- staff user id at the counter, or ''
    captured_at         timestamptz not null default now(),
    created_at          timestamptz not null default now(),
    primary key (workspace_id, customer_profile_id, category),
    constraint contact_consents_profile_fk foreign key (workspace_id, customer_profile_id)
        references customer_profiles (workspace_id, id) on delete no action
);
