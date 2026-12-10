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

// touchProfileVertical records that the profile is a customer of vertical and
// bumps its last activity there. Idempotent; db is the pool or the caller's
// transaction (a counter bill tags its customer atomically with the bill).
func touchProfileVertical(ctx context.Context, db execer, wsID, profileID, vertical string) error {
	if strings.TrimSpace(profileID) == "" {
		return nil
	}
	_, err := db.Exec(ctx, `
		insert into customer_profile_verticals (workspace_id, customer_profile_id, vertical, last_activity_at)
		values ($1, $2, $3, now())
		on conflict (customer_profile_id, vertical) do update set last_activity_at = now()`,
		wsID, profileID, vertical)
	return err
}

// TouchProfileVertical is touchProfileVertical on the pool (the inbound path).
func (s *PostgresStore) TouchProfileVertical(wsID, profileID, vertical string) error {
	return touchProfileVertical(context.Background(), s.pool, wsID, profileID, vertical)
}
