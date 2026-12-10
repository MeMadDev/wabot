package bot

import (
	"context"
	"strings"
)

// Mode membership on the customer spine (migration 0062,
// customer_profile_verticals): one person per workspace, tagged with every mode
// they are a customer of. Lists in a mode show a person only if they have a row
// for it. Any path that creates or touches a profile IN a mode records it here:
// an inbound message → the bot's mode; a counter bill → Pets.

// queryExecer is a pool or a transaction (both run queries and statements).
type queryExecer interface {
	queryRower
	execer
}

// modeTagSQL tags the profile(s) selected by "from customer_profiles cp where
// <where>" with mode $2 and bumps last activity there. A profile that already
// existed before this transaction and has no membership row yet (Instagram,
// code from before S2b) was implicitly Products (profileInModeSQL), so tagging
// it with another mode also tags it Products (VerticalNone) in the same
// statement: it must not drop out of Products. A profile created in this transaction (first_seen_at = now()) is
// tagged with the mode only.
func modeTagSQL(where string) string {
	return `
		insert into customer_profile_verticals (workspace_id, customer_profile_id, vertical, last_activity_at)
		select cp.workspace_id, cp.id, m.v, now()
		  from customer_profiles cp
		  cross join (select $2::text as v union select '` + VerticalNone + `') m
		 where ` + where + `
		   and (m.v = $2::text
		        or (cp.first_seen_at < now()
		            and not exists (select 1 from customer_profile_verticals x where x.customer_profile_id = cp.id)))
		on conflict (customer_profile_id, vertical) do update set last_activity_at = now()`
}

// touchProfileVertical records that the profile is a customer of vertical and
// bumps its last activity there (modeTagSQL). Idempotent; db is the pool or the
// caller's transaction, so a profile and its mode commit together.
func touchProfileVertical(ctx context.Context, db execer, wsID, profileID, vertical string) error {
	if strings.TrimSpace(profileID) == "" {
		return nil
	}
	_, err := db.Exec(ctx, modeTagSQL(`cp.workspace_id = $1 and cp.id = $3::uuid`), wsID, vertical, profileID)
	return err
}

var _ profileModeResolver = (*PostgresStore)(nil)

// ResolveProfileInMode is ResolveProfile plus the mode tag in one transaction:
// a person first seen by a mode's bot or form is never, even briefly, a
// customer with no mode (who would list as Products).
func (s *PostgresStore) ResolveProfileInMode(wsID, rawPhone, email, name, channel, vertical string) (Profile, error) {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	p, err := resolveProfileTx(ctx, tx, wsID, rawPhone, email, name, channel)
	if err != nil {
		return Profile{}, err
	}
	if err := touchProfileVertical(ctx, tx, wsID, p.ID, vertical); err != nil {
		return Profile{}, err
	}
	return p, tx.Commit(ctx)
}

// profileInModeSQL is the list predicate "the profile (SQL expression profile)
// is a customer of the mode (SQL expression mode)": a membership row for it. A
// profile with no membership row at all counts as Products, the 0062 backfill
// rule, so a profile written by a path that does not tag yet (Instagram, code
// from before S2b) still lists where it did. Migration 0063's catch-up tags every
// such profile, after which the second branch matches nothing. profile must be
// table-qualified (mc.customer_profile_id, cp.id) or a bind: a bare column name
// would resolve to the subquery's own column and match every row.
func profileInModeSQL(profile, mode string) string {
	return `(exists (select 1 from customer_profile_verticals pm_in
	                  where pm_in.customer_profile_id = ` + profile + ` and pm_in.vertical = ` + mode + `)
	     or (` + mode + ` = '` + VerticalNone + `'
	         and not exists (select 1 from customer_profile_verticals pm_any
	                          where pm_any.customer_profile_id = ` + profile + `)))`
}

// tagProfilesByPhoneTx tags every profile of the workspace with one of phones
// with vertical (a CSV import into a mode). Set-based, one statement.
func tagProfilesByPhoneTx(ctx context.Context, db execer, wsID, vertical string, phones []string) error {
	if len(phones) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, modeTagSQL(`cp.workspace_id = $1 and cp.phone_normalized = any($3::text[])`), wsID, vertical, phones)
	return err
}
