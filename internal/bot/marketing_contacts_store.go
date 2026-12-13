package bot

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// contactOptedOut is true for a row carrying the legacy all-mode opt-out.
const contactOptedOut = `(marketing_contacts.opt_in_status = 'opted_out')`

// contactStatusKept is true when a save or import leaves the stored consent as
// it is: an opt-out is never lifted here (the row is shared by every mode, so
// lifting it would re-subscribe the person everywhere; only ResubscribeInMode
// does that, narrowed to one mode), "unknown" means "not stated" and never
// lowers a stored opted_in, and an unchanged status keeps its source.
const contactStatusKept = `(` + contactOptedOut + ` or excluded.opt_in_status in ('` +
	string(marketing.OptInUnknown) + `', marketing_contacts.opt_in_status))`

// contactMergeSQL is the ON CONFLICT update shared by a save and an import: a
// name only when given (cleared when $11, a save's null name, is true),
// attributes per contactAttrsSQL, consent per contactStatusKept. tagsSQL is the
// tags expression.
func contactMergeSQL(tagsSQL string) string {
	return `insert into marketing_contacts (workspace_id, phone, name, opt_in_status, opt_in_source, tags, attributes)
		 values ($1,$2,$3,$4,$5,$6,$7)
		 on conflict (workspace_id, phone) do update set
		   name = case when $11::boolean then '' when excluded.name <> '' then excluded.name else marketing_contacts.name end,
		   opt_in_status = case when ` + contactStatusKept + ` then marketing_contacts.opt_in_status else excluded.opt_in_status end,
		   opt_in_source = case when ` + contactStatusKept + ` then marketing_contacts.opt_in_source else excluded.opt_in_source end,
		   tags = ` + tagsSQL + `,
		   attributes = ` + contactAttrsSQL
}

// contactAttrsSQL merges attributes: the stored object minus the keys in $9
// (deleted by a save), then a sent value wins for a stored key, and new keys
// (in byte order, as Go's sort.Strings) fill only the slots left under $10
// (marketing.MaxAttrPerRow).
const contactAttrsSQL = `(with base as (select coalesce(marketing_contacts.attributes, '{}'::jsonb) - $9::text[] as b)
		   select base.b || coalesce((select jsonb_object_agg(n.key, n.value) from (
		            select e.key, e.value from jsonb_each(excluded.attributes) e where base.b ? e.key
		            union all
		            (select e.key, e.value from jsonb_each(excluded.attributes) e where not (base.b ? e.key)
		              order by e.key collate "C"
		              limit greatest($10::int - (select count(*) from jsonb_object_keys(base.b)), 0))) n), '{}'::jsonb)
		     from base)`

// upsertTagsSQL: $8 true (the request sent tags, even empty) replaces them;
// false keeps the stored tags.
const upsertTagsSQL = `case when $8::boolean then excluded.tags else marketing_contacts.tags end`

// importTagsSQL adds the imported tags to the stored ones: first-seen order,
// exact duplicates dropped, at most $8 tags.
const importTagsSQL = `(select coalesce(jsonb_agg(u.t order by u.first), '[]'::jsonb)
		     from (select e.t, min(e.n) as first
		             from jsonb_array_elements_text(coalesce(marketing_contacts.tags, '[]'::jsonb) || excluded.tags)
		                  with ordinality as e(t, n)
		            group by e.t order by min(e.n) limit $8::int) u)`

// UpsertMarketingContact inserts or updates one contact (manual edit / single
// add). On a matching (workspace, phone) it merges (contactMergeSQL): nil Tags
// keeps the stored tags, a non-nil slice replaces them; an explicit opted_in or
// opted_out applies, but an opt-out is never lifted. The customer is tagged
// with the mode. Phone must already be normalized. RemoveAttributes deletes keys
// and ClearName empties the name, on any row (a STOP-locked one included):
// neither touches consent. A sent or cleared name is the owner's edit, so it
// also becomes the customer profile's name (setProfileName).
func (s *PostgresStore) UpsertMarketingContact(wsID, vertical string, c marketing.Contact) (marketing.Contact, error) {
	ctx := context.Background()
	row := s.pool.QueryRow(ctx,
		contactMergeSQL(upsertTagsSQL)+` returning `+marketingContactCols,
		wsID, c.Phone, c.Name, string(c.OptInStatus), c.OptInSource,
		marshalJSONArray(c.Tags), marshalJSONObject(c.Attributes), c.Tags != nil,
		removeKeys(c.RemoveAttributes), marketing.MaxAttrPerRow, c.ClearName)
	saved, err := scanMarketingContact(row)
	if err != nil {
		return saved, err
	}
	// Unified spine: link this contact to the one customer profile (best-effort).
	s.linkContactProfile(wsID, vertical, saved.ID, saved.Phone, saved.Name)
	if c.Name != "" || c.ClearName {
		if err := s.setProfileName(ctx, wsID, saved.Phone, saved.Name); err != nil {
			return saved, err
		}
	}
	return saved, nil
}

// setProfileName gives the workspace's profile for phone the owner's name for
// the contact, so the Customers page shows what the owner typed.
func (s *PostgresStore) setProfileName(ctx context.Context, wsID, phone, name string) error {
	_, err := s.pool.Exec(ctx,
		`update customer_profiles set name=$3, updated_at=now()
		  where workspace_id=$1 and phone_normalized=$2 and name is distinct from $3`, wsID, phone, name)
	return err
}

var _ marketing.ContactLookup = (*PostgresStore)(nil)

// FindMarketingContact is the mode's contact for one normalized phone (an
// exact match), as ListMarketingContacts shows it: 0 or 1 contacts.
func (s *PostgresStore) FindMarketingContact(wsID, vertical, phone string) ([]marketing.Contact, error) {
	ctx := context.Background()
	out, err := scanContacts(s.pool.Query(ctx,
		`select `+marketingContactCols+` from marketing_contacts
		  where workspace_id=$1 and phone=$3 and `+profileInModeSQL("marketing_contacts.customer_profile_id", "$2"),
		wsID, vertical, phone))
	if err != nil {
		return nil, err
	}
	return s.withModeOptOuts(ctx, wsID, vertical, out)
}

// ImportMarketingContacts batch-upserts a CSV import inside one transaction. New
// phones are added; existing ones merge (contactMergeSQL) and their imported
// tags are ADDED to the stored ones. An opted_out contact is never flipped back
// (compliance: a re-upload must not resurrect a withdrawn consent;
// MARKETING_PLAN §8) and an un-attested import never lowers an opted_in. Every
// imported customer is tagged with the mode. Returns add/update counts and the
// new details an existing contact could not take (FullContacts/FullDetails).
func (s *PostgresStore) ImportMarketingContacts(wsID, vertical string, contacts []marketing.Contact) (marketing.ImportResult, error) {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return marketing.ImportResult{}, err
	}
	defer tx.Rollback(ctx)

	var res marketing.ImportResult
	phones := make([]string, 0, len(contacts))
	// xmax=0 ⇒ a fresh insert, not an update; dropped = sent keys the row lacks.
	q := contactMergeSQL(importTagsSQL) + ` returning (xmax = 0),
		(select count(*) from jsonb_object_keys($7::jsonb) k where not (marketing_contacts.attributes ? k))`
	for _, c := range contacts {
		phones = append(phones, c.Phone)
		var inserted bool
		var dropped int
		err := tx.QueryRow(ctx, q,
			wsID, c.Phone, c.Name, string(c.OptInStatus), c.OptInSource,
			marshalJSONArray(c.Tags), marshalJSONObject(c.Attributes), marketing.MaxTags,
			[]string{}, marketing.MaxAttrPerRow, false).Scan(&inserted, &dropped)
		if err != nil {
			return marketing.ImportResult{}, err
		}
		if inserted {
			res.Added++
		} else {
			res.Updated++
		}
		if dropped > 0 {
			res.FullContacts++
			res.FullDetails += dropped
		}
	}
	// Unified spine: fold the whole batch into customer_profiles inside the SAME
	// transaction — the batch analogue of linkContactProfile. Without this, CSV-
	// imported contacts stayed invisible to the Customers panel until a backfill.
	if err := linkImportedProfilesTx(ctx, tx, wsID); err != nil {
		return marketing.ImportResult{}, err
	}
	if err := tagProfilesByPhoneTx(ctx, tx, wsID, vertical, phones); err != nil {
		return marketing.ImportResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return marketing.ImportResult{}, err
	}
	return res, nil
}

// removeKeys is a non-nil text[] parameter ("no keys" binds as '{}', not null).
func removeKeys(keys []string) []string {
	if keys == nil {
		return []string{}
	}
	return keys
}

// linkImportedProfilesTx links a workspace's marketing contacts to the unified
// customer spine, SET-BASED (three statements, not per-row — an import can be
// 50k rows): (1) create missing customer_profiles for unlinked contacts,
// (2) stamp customer_profile_id on those contacts, (3) merge into pre-existing
// profiles (add the 'marketing' channel, fill an empty name). Merge semantics
// mirror applyProfileMerge: a name only fills an empty profile name, never
// overwrites. Idempotent and self-healing — it also repairs older unlinked rows.
func linkImportedProfilesTx(ctx context.Context, tx pgx.Tx, wsID string) error {
	// 1. New people → new spine rows. Contact phones are already normalized by
	// marketing.CleanContact (same NormalizePhone as ResolveProfile), so the
	// (workspace, phone_normalized) unique index dedups; concurrent races fold
	// into "do nothing" and are stamped by step 2.
	if _, err := tx.Exec(ctx, `
		insert into customer_profiles (workspace_id, phone_normalized, name, channels, last_activity_at)
		select mc.workspace_id, mc.phone, mc.name, '{marketing}'::text[], now()
		  from marketing_contacts mc
		 where mc.workspace_id=$1 and mc.customer_profile_id is null
		on conflict do nothing`, wsID); err != nil {
		return err
	}
	// 2. Stamp the FK on every still-unlinked contact.
	if _, err := tx.Exec(ctx, `
		update marketing_contacts mc set customer_profile_id = cp.id
		  from customer_profiles cp
		 where mc.workspace_id=$1 and mc.customer_profile_id is null
		   and cp.workspace_id = mc.workspace_id and cp.phone_normalized = mc.phone`, wsID); err != nil {
		return err
	}
	// 3. Merge into profiles that already existed (e.g. a WhatsApp customer who is
	// now also in the audience): add the channel once, fill an empty name only.
	_, err := tx.Exec(ctx, `
		update customer_profiles cp set
		   channels = case when 'marketing' = any(cp.channels) then cp.channels
		                   else cp.channels || '{marketing}'::text[] end,
		   name = case when cp.name = '' then mc.name else cp.name end,
		   last_activity_at = now()
		  from marketing_contacts mc
		 where mc.workspace_id=$1 and cp.workspace_id=$1 and mc.customer_profile_id = cp.id
		   and ((cp.name = '' and mc.name <> '') or not ('marketing' = any(cp.channels)))`, wsID)
	return err
}
