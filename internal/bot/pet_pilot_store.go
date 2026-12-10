package bot

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/subjects"
)

// PetPilotCounts is a pet shop's adoption: in all, and what was added since a moment.
type PetPilotCounts struct {
	Customers        int // pet parents: a pet or a live counter bill (as ListPetParents)
	Pets             int // not archived
	RemindersYes     int // reminders consent currently granted
	RemindersStopped int // reminders consent currently revoked
}

// PetPilot is one workspace's pet shop footprint for the admin pilot view.
type PetPilot struct {
	Name     string
	Vertical string
	Total    PetPilotCounts
	Recent   PetPilotCounts // customers / pets created, consents captured, at or after since
}

// PetPilotSummary reads the workspace's name, vertical and pet shop counts in
// one query. An unknown or non-uuid workspace is ErrNotFound; a workspace that
// never used the pet tools reads all zeros.
func (s *PostgresStore) PetPilotSummary(ctx context.Context, wsID string, since time.Time) (PetPilot, error) {
	var p PetPilot
	err := s.pool.QueryRow(ctx, `
		with parents as (
		  select cp.created_at from customer_profiles cp
		   where cp.workspace_id = $1 and (
		         exists (select 1 from subjects s
		                  where s.workspace_id = $1 and s.customer_profile_id = cp.id)
		      or exists (select 1 from orders o
		                  where o.workspace_id = $1 and o.customer_profile_id = cp.id
		                    and o.source = $3 and o.status <> $4))),
		pets as (
		  select created_at from subjects where workspace_id = $1 and status <> $5),
		reminders as (
		  select status, captured_at from contact_consents where workspace_id = $1 and category = $6)
		select w.name, w.vertical,
		       (select count(*) from parents), (select count(*) from parents where created_at >= $2),
		       (select count(*) from pets), (select count(*) from pets where created_at >= $2),
		       (select count(*) from reminders where status = $7),
		       (select count(*) from reminders where status = $7 and captured_at >= $2),
		       (select count(*) from reminders where status = $8),
		       (select count(*) from reminders where status = $8 and captured_at >= $2)
		  from workspaces w where w.id = $1`,
		wsID, since, petshop.OrderSource, petshop.OrderVoidStatus, string(subjects.StatusArchived),
		consent.CategoryReminders, string(consent.StatusGranted), string(consent.StatusRevoked)).
		Scan(&p.Name, &p.Vertical,
			&p.Total.Customers, &p.Recent.Customers, &p.Total.Pets, &p.Recent.Pets,
			&p.Total.RemindersYes, &p.Recent.RemindersYes, &p.Total.RemindersStopped, &p.Recent.RemindersStopped)
	if err != nil {
		return PetPilot{}, notFoundIfBadRef(err, ErrNotFound)
	}
	return p, nil
}
